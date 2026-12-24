package pdf

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Many programs give all pages one list of resources, and what is drawn on them, too. It would keep the
// pictures of the deleted pages in the file, so every list that a page leads to loses what isn't used (PE-2).

// names are those that content mentions: everything that begins with a slash.
type names map[string]bool

func (n names) add(content []byte) {
	for rest := content; ; {
		i := bytes.IndexByte(rest, '/')
		if i < 0 {
			return
		}
		rest = rest[i+1:]
		end := bytes.IndexAny(rest, "\x00\t\n\f\r ()<>[]{}/%")
		if end < 0 {
			end = len(rest)
		}
		n[plainName(string(rest[:end]))] = true
	}
}

func (n names) addAll(other names) {
	for name := range other {
		n[name] = true
	}
}

// has reports whether name, from a list of resources, is one of them. With unusual characters, which can be
// written in several ways, the answer is yes.
func (n names) has(name string) bool {
	return n[name] || n[plainName(name)] ||
		strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r > '~' || strings.ContainsRune("#()<>[]{}/%", r) })
}

// plainName undoes the #xx escapes of a name.
func plainName(s string) string {
	before, rest, escaped := strings.Cut(s, "#")
	if !escaped {
		return s
	}
	if len(rest) >= 2 {
		if b, err := hex.DecodeString(rest[:2]); err == nil {
			return before + string(b) + plainName(rest[2:])
		}
	}
	return before + "#" + plainName(rest)
}

// trimResources removes what a page lists but doesn't use, there and in what is drawn on it.
func (e *editor) trimResources(p *page, nr int) error {
	content, err := e.PageContent(p.d, nr)
	if err != nil && !errors.Is(err, model.ErrNoContent) {
		return err
	}
	used := names{}
	used.add(content)
	list, _ := e.DereferenceArray(p.d["Annots"])
	for _, o := range list {
		a, err := e.DereferenceDict(o)
		if err != nil || a == nil {
			continue
		}
		if err := e.appearance(a, used); err != nil {
			return err
		}
	}
	_, err = e.trim(p.d, used)
	return err
}

// appearance trims the forms that show an annotation, and adds to used what these leave to the page.
func (e *editor) appearance(annotation types.Dict, used names) error {
	var forms []types.Object
	if mk, err := e.DereferenceDict(annotation["MK"]); err == nil { // the icons of a button
		forms = append(forms, mk["I"], mk["RI"], mk["IX"])
	}
	ap, err := e.DereferenceDict(annotation["AP"])
	if err != nil {
		return err
	}
	for _, o := range ap { // normal, under the mouse, pressed
		states, err := e.DereferenceDict(o)
		if err != nil { // no dictionary, so it's a form
			forms = append(forms, o)
		}
		for _, s := range states { // one for each, e.g. of a checkbox
			forms = append(forms, s)
		}
	}
	for _, o := range forms {
		left, err := e.trimForm(o)
		if err != nil {
			return err
		}
		used.addAll(left)
	}
	return nil
}

// trim gives d, a page or what is drawn on one, a list of resources of its own with only those in used and
// those that these need. It returns the names that aren't in it: whoever draws d has to know them.
func (e *editor) trim(d types.Dict, used names) (left names, err error) {
	o, err := e.DereferenceDict(d["Resources"])
	if err != nil || o == nil {
		return used, err
	}
	res := o.Clone().(types.Dict)
	d["Resources"] = res
	kinds := map[string]types.Dict{}
	for kind, o := range res {
		if kind == "ProcSet" { // no names
			continue
		}
		if kinds[kind], err = e.DereferenceDict(o); err != nil {
			return nil, err
		}
	}
	left = names{}
	done := map[string]bool{}
	for again := true; again; { // what is used can use more of the list
		again = false
		for kind, list := range kinds {
			for name, x := range list {
				if done[kind+name] || !used.has(name) {
					continue
				}
				done[kind+name], again = true, true
				more, err := e.trimUsed(kind, x)
				if err != nil {
					return nil, err
				}
				used.addAll(more)
				left.addAll(more)
			}
		}
	}
	for _, kind := range []string{"XObject", "Pattern", "Properties", "ExtGState", "Font"} {
		some := types.Dict{}
		for name, x := range kinds[kind] {
			if used.has(name) || kind == "ExtGState" && !e.hasMask(x) {
				some[name] = x
			}
		}
		if len(some) == 0 {
			delete(res, kind)
		} else {
			res[kind] = some
		}
	}
	for name := range used {
		if !listed(kinds, name) {
			left[name] = true
		}
	}
	return left, nil
}

func listed(kinds map[string]types.Dict, name string) bool {
	for _, list := range kinds {
		if list[name] != nil {
			return true
		}
	}
	return false
}

// trimUsed trims a resource that is used. It returns the names that it leaves to the list that it is in.
func (e *editor) trimUsed(kind string, o types.Object) (names, error) {
	switch kind {
	case "XObject":
		return e.trimForm(o)
	case "Pattern":
		if d, err := e.DereferenceDict(o); err != nil || d == nil { // a dictionary is a gradient
			return e.trimForm(o)
		}
	case "ExtGState":
		if d, err := e.DereferenceDict(o); err == nil && d != nil {
			if mask, err := e.DereferenceDict(d["SMask"]); err == nil && mask != nil { // or the name None
				return e.trimForm(mask["G"])
			}
		}
	case "Font":
		return e.trimFont(o)
	}
	return nil, nil
}

// trimForm trims a form or a pattern, which both draw with resources of their own; other objects draw nothing.
func (e *editor) trimForm(o types.Object) (names, error) {
	if o == nil {
		return nil, nil
	}
	r, _ := o.(types.IndirectRef) // as every stream in a file has one
	nr := int(r.ObjectNumber)
	if left, ok := e.trimmed[nr]; ok { // known, or it draws itself
		return left, nil
	}
	sd, _, err := e.DereferenceStreamDict(o)
	if err != nil || sd == nil || sd.Dict["PatternType"] == nil && (sd.Subtype() == nil || *sd.Subtype() != "Form") {
		return nil, err
	}
	c := *sd
	if err := c.DecodeWithLimit(maxDecoded); err != nil {
		return nil, err
	}
	delete(sd.Dict, "PieceInfo") // a program's own data, which can be the whole document
	used := names{}
	used.add(c.Content)
	e.trimmed[nr] = used
	left, err := e.trim(sd.Dict, used)
	e.trimmed[nr] = left
	return left, err
}

// trimFont trims a font whose characters are drawings (Type 3).
func (e *editor) trimFont(o types.Object) (names, error) {
	d, err := e.DereferenceDict(o)
	if err != nil || d == nil || d.Subtype() == nil || *d.Subtype() != "Type3" {
		return nil, nil //nolint:nilerr // a font that can't be read draws nothing
	}
	r, ok := o.(types.IndirectRef)
	nr := int(r.ObjectNumber)
	if left, known := e.trimmed[nr]; ok && known {
		return left, nil
	}
	chars, err := e.DereferenceDict(d["CharProcs"])
	if err != nil {
		return nil, err
	}
	used := names{}
	for _, c := range chars {
		sd, _, err := e.DereferenceStreamDict(c)
		if err != nil {
			return nil, err
		}
		if sd == nil {
			continue
		}
		plain := *sd
		if err := plain.DecodeWithLimit(maxDecoded); err != nil {
			return nil, err
		}
		used.add(plain.Content)
	}
	if ok {
		e.trimmed[nr] = used
	}
	left, err := e.trim(d, used)
	if ok {
		e.trimmed[nr] = left
	}
	return left, err
}

// fieldResources leaves the fonts and colours in the list for form fields: values are written with these, and
// the list is often the one of all pages.
func (e *editor) fieldResources(form types.Dict) error {
	o, err := e.DereferenceDict(form["DR"])
	if err != nil || o == nil {
		return err
	}
	res := o.Clone().(types.Dict)
	for _, kind := range []string{"XObject", "Pattern", "Properties", "ExtGState"} {
		delete(res, kind)
	}
	form["DR"] = res
	fonts, err := e.DereferenceDict(res["Font"])
	for _, f := range fonts {
		if _, err := e.trimFont(f); err != nil {
			return err
		}
	}
	return err
}

// hasMask reports whether the graphics state o draws a form as a mask, which can show what a page has.
func (e *editor) hasMask(o types.Object) bool {
	d, err := e.DereferenceDict(o)
	if err != nil || d == nil {
		return err != nil
	}
	mask, err := e.DereferenceDict(d["SMask"]) // or the name None
	return err == nil && mask != nil
}
