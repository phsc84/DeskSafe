package pdf

import (
	"context"
	"errors"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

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
		dropStructureDests(*v)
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

// dropStructureDests removes the second destination that links, bookmarks and named destinations of a tagged PDF
// 2.0 have beside the one on a page: a part of the structure tree, which leads to all of it (PE-2, SF-25).
func dropStructureDests(o types.Object) {
	switch o := o.(type) {
	case types.StreamDict:
		dropStructureDests(o.Dict)
	case types.Array:
		for _, v := range o {
			dropStructureDests(v)
		}
	case types.Dict:
		if o["D"] != nil {
			delete(o, "SD")
		}
		for _, v := range o {
			dropStructureDests(v)
		}
	}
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
	chain(self, d, refs, items)
	switch c := d.IntEntry("Count"); {
	case len(refs) == 0:
		delete(d, "Count")
	case c != nil && *c < 0:
		d["Count"] = types.Integer(-visible)
	case c != nil || depth == 0:
		d["Count"] = types.Integer(visible)
	}
	return len(refs), visible, nil
}

// chain makes items the children of d: each names its neighbours, and d the first and the last.
func chain(self types.IndirectRef, d types.Dict, refs []types.IndirectRef, items []types.Dict) {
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
	link(d, "First", 0)
	link(d, "Last", len(refs)-1)
}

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
	if err := e.fieldResources(form); err != nil {
		return err
	}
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
