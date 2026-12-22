package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PageEdit is a page of the new file: its number in the old one, and by how
// many degrees it is turned clockwise (0, 90, 180 or 270).
type PageEdit struct {
	Page   int `json:"page"`
	Rotate int `json:"rotate,omitempty"`
}

// Rearrange writes in to out containing exactly the given pages in the given
// order, so it covers sorting, deleting, turning and extracting in one step.
// Each page may appear at most once.
//
// It changes the page tree and keeps the rest of the document: bookmarks,
// attachments, forms, properties (SPEC-pdf PE-1). Nothing of a deleted page
// stays in the new file (PE-2). When a document can't be changed that way,
// its pages are copied into a new one instead; lost then names what the new
// file lacks (PE-4).
func Rearrange(ctx context.Context, in, out string, pages []PageEdit) (lost []string, err error) {
	pc, err := api.ReadContextFile(ctx, in)
	if err != nil {
		return nil, err
	}
	if err := checkPages(pages, pc.PageCount); err != nil {
		return nil, err
	}
	pc.Configuration = plainConf()
	if err = rearrange(ctx, pc, pages); err == nil {
		err = api.WriteContextFile(ctx, pc, out)
	}
	if err == nil || ctx.Err() != nil {
		return nil, err
	}
	log.Printf("pages are copied, the document can't be changed: %v", err)
	return copyPages(ctx, in, out, pages)
}

func checkPages(pages []PageEdit, n int) error {
	if len(pages) == 0 {
		return errors.New("at least one page must remain")
	}
	seen := make([]bool, n+1)
	for _, p := range pages {
		if p.Page < 1 || p.Page > n {
			return fmt.Errorf("page %d out of range (document has %d pages)", p.Page, n)
		}
		if seen[p.Page] {
			return fmt.Errorf("page %d listed more than once", p.Page)
		}
		if p.Rotate < 0 || p.Rotate > 270 || p.Rotate%90 != 0 {
			return fmt.Errorf("page %d can't be turned by %d degrees", p.Page, p.Rotate)
		}
		seen[p.Page] = true
	}
	return nil
}

// copyPages is Rearrange for a document whose page tree can't be changed.
func copyPages(ctx context.Context, in, out string, pages []PageEdit) ([]string, error) {
	sel := make([]string, len(pages))
	for i, p := range pages {
		sel[i] = fmt.Sprint(p.Page)
	}
	if err := api.CollectFile(ctx, in, out, sel, plainConf()); err != nil {
		return nil, err
	}
	for _, deg := range []int{90, 180, 270} {
		var turned []string
		for i, p := range pages {
			if p.Rotate == deg {
				turned = append(turned, fmt.Sprint(i+1))
			}
		}
		if len(turned) > 0 {
			if err := api.RotateFile(ctx, out, "", deg, turned, plainConf()); err != nil {
				return nil, err
			}
		}
	}
	return []string{"bookmarks", "attachments", "form fields", "document properties"}, nil
}

// editor changes the page tree of one document.
type editor struct {
	*model.Context
	pages  []page       // by page number, from 0
	gone   map[int]bool // object numbers of deleted pages and their widgets
	dests  map[string]types.Object
	oldSty types.Dict // the catalog's Dests (PDF 1.1)
}

type page struct {
	d    types.Dict
	ref  types.IndirectRef
	keep bool
}

func rearrange(ctx context.Context, pc *model.Context, edits []PageEdit) error {
	if err := api.ValidateContext(ctx, pc); err != nil { // also loads what WriteContext needs
		return err
	}
	root, err := pc.Catalog()
	if err != nil {
		return err
	}
	e := &editor{Context: pc, gone: map[int]bool{}}
	deleting := len(edits) < pc.PageCount
	for i := 1; i <= pc.PageCount; i++ {
		d, ref, inh, err := pc.PageDict(ctx, i, false)
		if err != nil {
			return err
		}
		if d == nil || ref == nil {
			return fmt.Errorf("page %d is missing", i)
		}
		own(d, inh)
		e.pages = append(e.pages, page{d: d, ref: *ref})
	}

	tree := types.Dict{"Type": types.Name("Pages"), "Count": types.Integer(len(edits))}
	treeRef, err := pc.IndRefForNewObject(tree)
	if err != nil {
		return err
	}
	kids := make(types.Array, 0, len(edits))
	for _, x := range edits {
		p := &e.pages[x.Page-1]
		if p.keep || slices.ContainsFunc(e.pages[:x.Page-1], func(q page) bool { return q.keep && q.ref == p.ref }) {
			return errors.New("the page tree lists a page twice")
		}
		p.keep = true
		p.d["Parent"] = *treeRef
		if x.Rotate != 0 {
			r, err := pc.DereferenceInteger(p.d["Rotate"])
			if err != nil {
				return err
			}
			old := 0
			if r != nil {
				old = r.Value()
			}
			p.d["Rotate"] = types.Integer(((old+x.Rotate)%360 + 360) % 360)
		}
		kids = append(kids, p.ref)
	}

	if deleting {
		if err := e.removeRest(ctx, root); err != nil {
			return err
		}
	}
	if deleting || !slices.IsSortedFunc(edits, func(a, b PageEdit) int { return a.Page - b.Page }) {
		delete(root, "PageLabels")
	}
	tree["Kids"] = kids
	root["Pages"] = *treeRef
	pc.PageCount = len(edits)
	return ctx.Err()
}

// own writes what a page inherits into the page itself.
func own(d types.Dict, inh *model.InheritedPageAttrs) {
	if d["Resources"] == nil && inh.Resources != nil {
		d["Resources"] = inh.Resources
	}
	if d["MediaBox"] == nil && inh.MediaBox != nil {
		d["MediaBox"] = inh.MediaBox.Array()
	}
	if d["CropBox"] == nil && inh.CropBox != nil {
		d["CropBox"] = inh.CropBox.Array()
	}
	if d["Rotate"] == nil && inh.Rotate != 0 {
		d["Rotate"] = types.Integer(inh.Rotate)
	}
}

// removeRest removes everything of the pages that aren't kept (PE-2). People
// delete pages to get rid of what is on them.
func (e *editor) removeRest(ctx context.Context, root types.Dict) error {
	kept := map[int]bool{} // annotations and content of the pages that stay
	for i := range e.pages {
		if p := &e.pages[i]; p.keep {
			if err := e.trimResources(p, i+1); err != nil {
				return err
			}
			for _, ref := range e.parts(p.d) {
				kept[ref] = true
			}
		}
	}
	var clear []types.Dict
	for _, p := range e.pages {
		if p.keep {
			continue
		}
		e.gone[int(p.ref.ObjectNumber)] = true
		for _, ref := range e.parts(p.d) {
			if !kept[ref] {
				e.gone[ref] = true
			}
		}
		clear = append(clear, p.d)
	}

	if err := e.namedDests(ctx, root); err != nil {
		return err
	}
	if err := e.bookmarks(root); err != nil {
		return err
	}
	if err := e.form(root); err != nil {
		return err
	}
	if err := e.dropDests(ctx, root); err != nil {
		return err
	}
	if d := root["OpenAction"]; d != nil && e.toGone(d, true) {
		delete(root, "OpenAction")
	}
	// The structure tree and article threads can hold text of any page, and
	// PieceInfo and the thumbnail in the metadata pictures of one. (pdfcpu
	// writes no metadata stream anyway; title and author are kept elsewhere.)
	for _, k := range []string{"StructTreeRoot", "MarkInfo", "Threads", "PieceInfo", "SpiderInfo", "Metadata"} {
		delete(root, k)
	}
	for _, k := range []string{"IDS", "URLS"} { // captured web pages
		e.dropTree(root, k)
	}
	for _, p := range e.pages {
		if p.keep {
			delete(p.d, "B") // article beads
			delete(p.d, "StructParents")
			delete(p.d, "PieceInfo")
			e.annotations(p.d)
		}
	}

	for _, d := range clear {
		for k := range d {
			delete(d, k)
		}
	}
	for nr := range e.gone { // what still refers to them finds nothing
		if x, ok := e.FindTableEntryLight(nr); ok {
			x.Object = nil
		}
	}
	return nil
}

// parts are the object numbers of a page's annotations and content.
func (e *editor) parts(d types.Dict) []int {
	var out []int
	add := func(o types.Object) {
		if r, ok := o.(types.IndirectRef); ok {
			out = append(out, int(r.ObjectNumber))
		}
	}
	for _, k := range []string{"Annots", "Contents"} {
		add(d[k])
		if a, err := e.DereferenceArray(d[k]); err == nil {
			for _, o := range a {
				add(o)
			}
		}
	}
	add(d["Thumb"])
	return out
}

// isGone reports whether o refers to something deleted.
func (e *editor) isGone(o types.Object) bool {
	r, ok := o.(types.IndirectRef)
	return ok && e.gone[int(r.ObjectNumber)]
}

// --- resources ----------------------------------------------------------------

// trimResources removes the pictures and forms a page lists but doesn't use.
// Many programs give all pages one list, which would keep the pictures of the
// deleted pages in the file. A name counts as used when it appears anywhere
// in the page's content or in that of one of its forms.
func (e *editor) trimResources(p *page, nr int) error {
	o, err := e.DereferenceDict(p.d["Resources"])
	if err != nil || o == nil {
		return err
	}
	res := o.Clone().(types.Dict)
	p.d["Resources"] = res
	content, err := e.PageContent(p.d, nr)
	if err != nil && !errors.Is(err, model.ErrNoContent) {
		return err
	}
	xobjects, err := e.DereferenceDict(res["XObject"])
	if err != nil {
		return err
	}
	// Forms without resources of their own use the page's.
	used := map[string]bool{}
	for again := true; again; {
		again = false
		for name, x := range xobjects {
			if used[name] || !mentions(content, name) {
				continue
			}
			used[name], again = true, true
			sd, _, err := e.DereferenceStreamDict(x)
			if err != nil {
				return err
			}
			if sd == nil || sd.Subtype() == nil || *sd.Subtype() != "Form" {
				continue
			}
			c := *sd
			if err := c.Decode(); err != nil {
				return err
			}
			content = append(append(bytes.Clone(content), '\n'), c.Content...)
		}
	}
	for _, kind := range []string{"XObject", "Pattern", "Properties"} {
		d, err := e.DereferenceDict(res[kind])
		if err != nil {
			return err
		}
		if d == nil {
			continue
		}
		left := types.Dict{}
		for name, x := range d {
			if used[name] || kind != "XObject" && mentions(content, name) {
				left[name] = x
			}
		}
		if len(left) == 0 {
			delete(res, kind)
		} else {
			res[kind] = left
		}
	}
	return nil
}

// mentions reports whether content has the name /name, possibly written with
// #xx escapes: then it can't be told easily, and the answer is yes.
func mentions(content []byte, name string) bool {
	if strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r > '~' || strings.ContainsRune("#()<>[]{}/%", r) }) {
		return true
	}
	for rest := content; ; {
		i := bytes.IndexByte(rest, '/')
		if i < 0 {
			return false
		}
		rest = rest[i+1:]
		end := bytes.IndexAny(rest, "\x00\t\n\f\r ()<>[]{}/%")
		if end < 0 {
			end = len(rest)
		}
		if string(rest[:end]) == name || bytes.IndexByte(rest[:end], '#') >= 0 {
			return true
		}
	}
}

// --- destinations -------------------------------------------------------------

// namedDests reads the document's named destinations. pdfcpu keeps the
// catalog's name trees in e.Names, and writes them from there.
func (e *editor) namedDests(ctx context.Context, root types.Dict) (err error) {
	e.dests = map[string]types.Object{}
	if e.oldSty, err = e.DereferenceDict(root["Dests"]); err != nil {
		return err
	}
	for k, v := range e.oldSty {
		e.dests[k] = v
	}
	tree := e.Names["Dests"]
	if tree == nil {
		return nil
	}
	return tree.Process(ctx, e.XRefTable, func(_ *model.XRefTable, k string, v *types.Object) error {
		e.dests[k] = *v
		return nil
	})
}

// dropDests removes the named destinations on deleted pages; their names are
// often headings.
func (e *editor) dropDests(ctx context.Context, root types.Dict) error {
	for k, v := range e.oldSty {
		if e.toGone(v, false) {
			delete(e.oldSty, k)
		}
	}
	if tree := e.Names["Dests"]; tree != nil {
		left, err := e.prune(ctx, tree, 0)
		if err != nil {
			return err
		}
		if !left {
			e.dropTree(root, "Dests")
		}
	}
	return nil
}

// prune removes the entries of a name tree that lead to deleted pages, and
// reports whether any are left.
func (e *editor) prune(ctx context.Context, n *model.Node, depth int) (bool, error) {
	if depth > 50 {
		return false, errors.New("name tree too deep")
	}
	if len(n.Kids) > 0 {
		var kids []*model.Node
		for _, k := range n.Kids {
			left, err := e.prune(ctx, k, depth+1)
			if err != nil {
				return false, err
			}
			if left {
				kids = append(kids, k)
			}
		}
		if n.Kids = kids; len(kids) > 0 {
			n.Kmin, n.Kmax = kids[0].Kmin, kids[len(kids)-1].Kmax
		}
		return len(kids) > 0, nil
	}
	var keys []string
	var keep []bool
	err := n.Process(ctx, e.XRefTable, func(_ *model.XRefTable, k string, v *types.Object) error {
		stays := !e.toGone(*v, false)
		if keep = append(keep, stays); stays {
			keys = append(keys, k)
		}
		return nil
	})
	if err != nil || len(keys) == 0 {
		return false, err
	}
	n.Names, n.Kmin, n.Kmax = only(n.Names, keep), keys[0], keys[len(keys)-1]
	return true, nil
}

// only returns the elements of s marked in keep.
func only[T any](s []T, keep []bool) []T {
	var out []T
	for i, v := range s {
		if keep[i] {
			out = append(out, v)
		}
	}
	return out
}

// dropTree removes a whole name tree.
func (e *editor) dropTree(root types.Dict, name string) {
	delete(e.Names, name)
	if d, err := e.DereferenceDict(root["Names"]); err == nil && d != nil {
		delete(d, name)
	}
}

// toGone reports whether a destination, or an action with one, leads to a
// deleted page. named: names are looked up.
func (e *editor) toGone(o types.Object, named bool) bool {
	v, err := e.Dereference(o)
	if err != nil {
		return false
	}
	switch v := v.(type) {
	case types.Array:
		return len(v) > 0 && e.isGone(v[0])
	case types.Dict: // {D: destination}, also a GoTo action
		if s := v.NameEntry("S"); s != nil && *s != "GoTo" {
			return false
		}
		return v["D"] != nil && e.toGone(v["D"], named)
	case types.Name, types.StringLiteral, types.HexLiteral:
		if !named {
			return false
		}
		s, err := e.DestName(v)
		return err == nil && e.dests[s] != nil && e.toGone(e.dests[s], false)
	}
	return false
}

// annotations unlinks a page's annotations from what was deleted.
func (e *editor) annotations(d types.Dict) {
	list, _ := e.DereferenceArray(d["Annots"])
	for _, o := range list {
		a, err := e.DereferenceDict(o)
		if err != nil || a == nil {
			continue
		}
		delete(a, "StructParent")
		if a["Dest"] != nil && e.toGone(a["Dest"], true) {
			delete(a, "Dest")
		}
		if a["A"] != nil && e.toGone(a["A"], true) {
			delete(a, "A")
		}
	}
}

// --- bookmarks ----------------------------------------------------------------

func (e *editor) bookmarks(root types.Dict) error {
	d, err := e.DereferenceDict(root["Outlines"])
	if err != nil || d == nil {
		return err
	}
	self, ok := root["Outlines"].(types.IndirectRef)
	if !ok {
		return errors.New("the bookmarks have no object of their own")
	}
	seen := map[int]bool{}
	n, _, err := e.outline(self, d, seen, 0)
	if err != nil {
		return err
	}
	if n == 0 {
		delete(root, "Outlines")
		e.Outlines = nil
	}
	return nil
}

// outline removes the bookmarks below d that lead to deleted pages, except
// those with children that stay; these lose their target. It returns how
// many children d has now, and how many entries show when d is open.
func (e *editor) outline(self types.IndirectRef, d types.Dict, seen map[int]bool, depth int) (n, visible int, err error) {
	if depth > 100 {
		return 0, 0, errors.New("bookmarks nested too deeply")
	}
	var refs []types.IndirectRef
	var items []types.Dict
	for o := d["First"]; o != nil; {
		ref, ok := o.(types.IndirectRef)
		if !ok || seen[int(ref.ObjectNumber)] {
			return 0, 0, errors.New("damaged bookmarks")
		}
		seen[int(ref.ObjectNumber)] = true
		it, err := e.DereferenceDict(ref)
		if err != nil {
			return 0, 0, err
		}
		if it == nil {
			break
		}
		o = it["Next"]
		below, open, err := e.outline(ref, it, seen, depth+1)
		if err != nil {
			return 0, 0, err
		}
		delete(it, "SE")
		if e.toGone(it["Dest"], true) || e.toGone(it["A"], true) {
			if below == 0 {
				e.gone[int(ref.ObjectNumber)] = true
				continue
			}
			delete(it, "Dest")
			delete(it, "A")
		}
		visible++
		if c := it.IntEntry("Count"); c != nil && *c > 0 {
			visible += open
		}
		refs, items = append(refs, ref), append(items, it)
	}
	link := func(d types.Dict, key string, i int) {
		if i < 0 || i >= len(refs) {
			delete(d, key)
		} else {
			d[key] = refs[i]
		}
	}
	for i, it := range items {
		it["Parent"] = self
		link(it, "Prev", i-1)
		link(it, "Next", i+1)
	}
	if len(refs) == 0 {
		delete(d, "First")
		delete(d, "Last")
		delete(d, "Count")
		return 0, 0, nil
	}
	link(d, "First", 0)
	link(d, "Last", len(refs)-1)
	switch c := d.IntEntry("Count"); {
	case c != nil && *c < 0:
		d["Count"] = types.Integer(-visible)
	case c != nil || depth == 0:
		d["Count"] = types.Integer(visible)
	}
	return len(refs), visible, nil
}

// --- forms --------------------------------------------------------------------

// form removes the fields that were only on deleted pages, with their values.
func (e *editor) form(root types.Dict) error {
	form, err := e.DereferenceDict(root["AcroForm"])
	if err != nil || form == nil {
		return err
	}
	fields, err := e.DereferenceArray(form["Fields"])
	if err != nil {
		return err
	}
	left, err := e.fields(fields, 0)
	if err != nil {
		return err
	}
	if len(left) == 0 && len(fields) > 0 {
		delete(root, "AcroForm")
		e.Form = nil
		return nil
	}
	form["Fields"] = left
	delete(form, "XFA") // has the values of all fields once more
	order, err := e.DereferenceArray(form["CO"])
	if err != nil {
		return err
	}
	if order != nil {
		form["CO"] = slices.DeleteFunc(slices.Clone(order), e.isGone)
	}
	return nil
}

func (e *editor) fields(list types.Array, depth int) (types.Array, error) {
	if depth > 50 {
		return nil, errors.New("form fields nested too deeply")
	}
	left := types.Array{}
	for _, o := range list {
		if e.isGone(o) {
			continue
		}
		d, err := e.DereferenceDict(o)
		if err != nil {
			return nil, err
		}
		if d == nil || e.isGone(d["P"]) {
			continue
		}
		kids, err := e.DereferenceArray(d["Kids"])
		if err != nil {
			return nil, err
		}
		if len(kids) > 0 {
			some, err := e.fields(kids, depth+1)
			if err != nil {
				return nil, err
			}
			if len(some) == 0 {
				if r, ok := o.(types.IndirectRef); ok {
					e.gone[int(r.ObjectNumber)] = true
				}
				continue
			}
			d["Kids"] = some
		}
		left = append(left, o)
	}
	return left, nil
}
