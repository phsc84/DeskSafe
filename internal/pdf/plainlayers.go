package pdf

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// plainLayers makes every layer one that Ghostscript keeps, hidden or not: a part of a page's content that names a
// layer directly. It would show all others: drawings used in several places (forms), as watermarks are, and what
// depends on several layers (SF-73); and none of the pictures on a layer (SF-83).
func plainLayers(ctx context.Context, pc *model.Context) (changed bool, err error) {
	list, err := layersOf(pc)
	if err != nil {
		return false, err
	}
	if list == nil {
		pictures := unlisted(pc)
		for _, d := range pictures {
			delete(d, "OC")
		}
		return len(pictures) > 0, nil
	}
	l := &layerSet{Context: pc, off: map[int]bool{}, own: map[bool]types.IndirectRef{}}
	if err := l.read(list); err != nil {
		return false, err
	}
	numbers := make([]int, 0, len(pc.Table)) // of the objects now; more come
	for nr, x := range pc.Table {
		if x != nil && !x.Free && x.Object != nil {
			numbers = append(numbers, nr)
		}
	}
	slices.Sort(numbers)
	for _, nr := range numbers {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		x := pc.Table[nr]
		if err := l.plain(x.Object, 0); err != nil {
			return false, err
		}
		if sd, ok := x.Object.(types.StreamDict); ok {
			if x.Object, err = l.marked(sd); err != nil {
				return false, err
			}
		}
	}
	if err := l.valid(); err != nil {
		return false, err
	}
	if l.changed {
		l.write()
	}
	return l.changed, nil
}

// unlisted returns the pictures that name a layer in a document without a list of them, as programs leave it that
// take pages out of another one. Everything is seen then, but Ghostscript leaves the pictures out (SF-83).
func unlisted(pc *model.Context) (pictures []types.Dict) {
	if list, err := layersOf(pc); err != nil || list != nil {
		return nil
	}
	for _, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		if sd, ok := x.Object.(types.StreamDict); ok && sd.Dict["OC"] != nil && sd.Subtype() != nil && *sd.Subtype() == "Image" {
			pictures = append(pictures, sd.Dict)
		}
	}
	return pictures
}

// ScreenOrPrint reports whether a layer is meant only for the screen or only for printing. Ghostscript doesn't keep
// that: the new file has what is on the screen.
func ScreenOrPrint(pc *model.Context) bool {
	list, err := layersOf(pc)
	if err != nil {
		return true
	}
	state, err := pc.DereferenceDict(list["D"])
	return err != nil || state["AS"] != nil
}

// layerSet is the layers of a document, with their state when it is opened.
type layerSet struct {
	*model.Context
	list, state types.Dict // the catalog's OCProperties, and D in it
	groups      types.Array
	off         map[int]bool // by object number
	own         map[bool]types.IndirectRef
	changed     bool
}

func (l *layerSet) read(list types.Dict) (err error) {
	l.list = list
	if l.groups, err = l.DereferenceArray(list["OCGs"]); err != nil {
		return err
	}
	l.groups = slices.Clone(l.groups)
	if l.state, err = l.DereferenceDict(list["D"]); err != nil {
		return err
	}
	if l.state == nil {
		l.state = types.Dict{}
	}
	if base := l.state.NameEntry("BaseState"); base != nil && *base == "OFF" {
		l.set(l.groups, true)
	}
	for _, s := range []struct {
		key string
		off bool
	}{{"ON", false}, {"OFF", true}} {
		some, err := l.DereferenceArray(l.state[s.key])
		if err != nil {
			return err
		}
		l.set(some, s.off)
	}
	return l.onScreen()
}

func (l *layerSet) set(groups types.Array, off bool) {
	for _, o := range groups {
		if r, ok := o.(types.IndirectRef); ok {
			l.off[int(r.ObjectNumber)] = off
		}
	}
}

// onScreen applies what a layer says of itself for the screen, if the document asks for that: a stamp that is only
// printed. Ghostscript doesn't keep it.
func (l *layerSet) onScreen() error {
	events, err := l.DereferenceArray(l.state["AS"])
	if err != nil {
		return err
	}
	for _, o := range events {
		e, err := l.DereferenceDict(o)
		if err != nil {
			return err
		}
		about, err := l.DereferenceArray(e["Category"])
		if err != nil {
			return err
		}
		if event := e.NameEntry("Event"); event == nil || *event != "View" || !slices.Contains(about, types.Object(types.Name("View"))) {
			continue
		}
		groups, err := l.DereferenceArray(e["OCGs"])
		if err != nil {
			return err
		}
		for _, g := range groups {
			off, said, err := l.offOnScreen(g)
			if err != nil {
				return err
			}
			if r, ok := g.(types.IndirectRef); ok && said && l.off[int(r.ObjectNumber)] != off {
				l.off[int(r.ObjectNumber)] = off
				l.changed = true
			}
		}
	}
	return nil
}

func (l *layerSet) offOnScreen(group types.Object) (off, said bool, err error) {
	d, err := l.DereferenceDict(group)
	if err != nil {
		return false, false, err
	}
	usage, err := l.DereferenceDict(d["Usage"])
	if err != nil {
		return false, false, err
	}
	view, err := l.DereferenceDict(usage["View"])
	if err != nil {
		return false, false, err
	}
	state := view.NameEntry("ViewState")
	return state != nil && *state == "OFF", state != nil, nil
}

// plain names a layer directly wherever o does it through a list of layers with a condition (OCMD).
func (l *layerSet) plain(o types.Object, depth int) error {
	if depth > 50 {
		return errors.New("objects nested too deeply")
	}
	switch o := o.(type) {
	case types.StreamDict:
		return l.plain(o.Dict, depth)
	case types.Array:
		for _, v := range o {
			if err := l.plain(v, depth+1); err != nil {
				return err
			}
		}
	case types.Dict:
		for k, v := range o {
			d, err := l.condition(v)
			if err != nil {
				return err
			}
			if d == nil {
				if err := l.plain(v, depth+1); err != nil {
					return err
				}
				continue
			}
			if o[k], err = l.groupFor(d); err != nil {
				return err
			}
			l.changed = true
		}
	}
	return nil
}

// condition returns o if it is a list of layers with a condition, or leads to one, and else nil.
func (l *layerSet) condition(o types.Object) (types.Dict, error) {
	if r, ok := o.(types.IndirectRef); ok {
		x, ok := l.FindTableEntryLight(int(r.ObjectNumber))
		if !ok || x == nil {
			return nil, nil
		}
		o = x.Object
	}
	if d, ok := o.(types.Dict); ok && d.Type() != nil && *d.Type() == "OCMD" {
		return d, nil
	}
	return nil, nil
}

// groupFor returns a layer that shows and hides what d does: the one that it names, or one of our own.
func (l *layerSet) groupFor(d types.Dict) (types.IndirectRef, error) {
	policy := "AnyOn"
	if p := d.NameEntry("P"); p != nil {
		policy = *p
	}
	if d["VE"] != nil {
		shown, err := l.expression(d["VE"], 0)
		if err != nil {
			return types.IndirectRef{}, err
		}
		return l.ownGroup(shown)
	}
	groups, err := l.named(d["OCGs"])
	if err != nil {
		return types.IndirectRef{}, err
	}
	if len(groups) == 1 && (policy == "AnyOn" || policy == "AllOn") {
		return groups[0], nil
	}
	on := 0
	for _, g := range groups {
		if !l.off[int(g.ObjectNumber)] {
			on++
		}
	}
	shown := on > 0
	switch policy {
	case "AllOn":
		shown = on == len(groups)
	case "AnyOff":
		shown = on < len(groups)
	case "AllOff":
		shown = on == 0
	}
	return l.ownGroup(shown || len(groups) == 0)
}

// named returns the layers in o, one or a list of them.
func (l *layerSet) named(o types.Object) ([]types.IndirectRef, error) {
	v, err := l.Dereference(o)
	if err != nil {
		return nil, err
	}
	list, ok := v.(types.Array)
	if !ok {
		list = types.Array{o}
	}
	var out []types.IndirectRef
	for _, g := range list {
		r, ok := g.(types.IndirectRef)
		if !ok {
			continue
		}
		if d, err := l.DereferenceDict(r); err != nil {
			return nil, err
		} else if d != nil {
			out = append(out, r)
		}
	}
	return out, nil
}

// expression evaluates a condition such as [/And layer [/Not layer]].
func (l *layerSet) expression(o types.Object, depth int) (shown bool, err error) {
	if depth > 50 {
		return false, errors.New("conditions of layers nested too deeply")
	}
	v, err := l.Dereference(o)
	if err != nil {
		return false, err
	}
	list, ok := v.(types.Array)
	if !ok {
		r, ok := o.(types.IndirectRef)
		return !ok || !l.off[int(r.ObjectNumber)], nil
	}
	if len(list) == 0 { // SF-89
		return true, nil
	}
	op, _ := list[0].(types.Name)
	for _, x := range list[1:] {
		is, err := l.expression(x, depth+1)
		if err != nil {
			return false, err
		}
		switch {
		case op == "Not":
			return !is, nil
		case is != (op == "And"): // one decides
			return is, nil
		}
	}
	return op == "And", nil
}

// ownGroup returns a layer of our own that is shown or hidden.
func (l *layerSet) ownGroup(shown bool) (types.IndirectRef, error) {
	if r, ok := l.own[shown]; ok {
		return r, nil
	}
	name := "Hidden"
	if shown {
		name = "Shown"
	}
	r, err := l.IndRefForNewObject(types.Dict{"Type": types.Name("OCG"), "Name": types.StringLiteral(name)})
	if err != nil {
		return types.IndirectRef{}, err
	}
	l.own[shown], l.off[int(r.ObjectNumber)] = *r, !shown
	l.groups = append(l.groups, *r)
	return *r, nil
}

// marked returns a drawing or a picture that is on a layer as a drawing that only has it, as marked content.
// Ghostscript would hide every picture on a layer, also on one that is shown (SF-83).
func (l *layerSet) marked(sd types.StreamDict) (types.Object, error) {
	kind, layer := sd.Subtype(), sd.Dict["OC"]
	if kind == nil || *kind != "Form" && *kind != "Image" || layer == nil {
		return sd, nil
	}
	box := types.Dict{"Type": types.Name("XObject"), "Subtype": types.Name("Form"), "BBox": sd.Dict["BBox"]}
	if *kind == "Image" { // which fills a square of the size 1
		box["BBox"] = types.NewIntegerArray(0, 0, 1, 1)
	}
	if m := sd.Dict["Matrix"]; m != nil {
		box["Matrix"] = m
	}
	delete(sd.Dict, "OC")
	delete(sd.Dict, "Matrix")
	inner, err := l.IndRefForNewObject(sd)
	if err != nil {
		return nil, err
	}
	box["Resources"] = types.Dict{"XObject": types.Dict{"Drawing": *inner}, "Properties": types.Dict{"Layer": layer}}
	outer := types.StreamDict{Dict: box, Content: []byte("/OC /Layer BDC /Drawing Do EMC")}
	if err := outer.Encode(); err != nil {
		return nil, err
	}
	l.changed = true
	return outer, nil
}

// valid makes the settings of the layers what PDF/A asks for (SF-141): each has a name of its own, and an order that
// lists some layers lists all of them.
func (l *layerSet) valid() error {
	others, err := l.DereferenceArray(l.list["Configs"])
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for i, o := range append(types.Array{l.state}, others...) {
		d, err := l.DereferenceDict(o)
		if err != nil {
			return err
		}
		if d == nil {
			continue
		}
		name, err := l.textOf(d["Name"])
		if err != nil || name == "" || names[name] {
			name = fmt.Sprintf("Layers %d", i+1)
			d["Name"], l.changed = types.StringLiteral(name), true
		}
		names[name] = true
		if d["AS"] != nil {
			delete(d, "AS") // read by onScreen
			l.changed = true
		}
		if err := l.orderAll(d); err != nil {
			return err
		}
	}
	return nil
}

func (l *layerSet) textOf(o types.Object) (string, error) {
	v, err := l.Dereference(o)
	if err != nil || v == nil {
		return "", err
	}
	s, err := types.StringOrHexLiteral(v)
	if err != nil || s == nil {
		return "", err
	}
	return *s, nil
}

// orderAll adds the layers to the order of d that it lacks.
func (l *layerSet) orderAll(d types.Dict) error {
	order, err := l.DereferenceArray(d["Order"])
	if err != nil || d["Order"] == nil {
		return err
	}
	listed := map[int]bool{}
	var walk func(types.Array, int) error
	walk = func(a types.Array, depth int) error {
		for _, o := range a {
			if r, ok := o.(types.IndirectRef); ok {
				listed[int(r.ObjectNumber)] = true
			}
			inner, err := l.Dereference(o)
			if err != nil {
				return err
			}
			if b, ok := inner.(types.Array); ok && depth < 50 {
				if err := walk(b, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(order, 0); err != nil {
		return err
	}
	order = slices.Clone(order)
	for _, g := range l.groups {
		if r, ok := g.(types.IndirectRef); ok && !listed[int(r.ObjectNumber)] {
			order, l.changed = append(order, r), true
		}
	}
	d["Order"] = order
	return nil
}

// write lists the layers and their states anew.
func (l *layerSet) write() {
	hidden := types.Array{}
	for _, g := range l.groups {
		if r, ok := g.(types.IndirectRef); ok && l.off[int(r.ObjectNumber)] {
			hidden = append(hidden, r)
		}
	}
	l.list["OCGs"], l.list["D"] = l.groups, l.state
	l.state["BaseState"], l.state["OFF"] = types.Name("ON"), hidden
	delete(l.state, "ON")
	delete(l.state, "AS")
}
