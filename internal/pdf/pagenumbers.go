package pdf

import (
	"context"
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// A link, bookmark or named destination names its page by reference. Some programs write the number of the page
// instead, from 0, and viewers follow it. In another file that number would be another page, and a bookmark of a
// deleted page wouldn't be recognised as one (SF-40). So the numbers become references first.

// fits are the ways a destination says how to show its page.
var fits = map[types.Name]bool{"XYZ": true, "Fit": true, "FitH": true, "FitV": true, "FitR": true, "FitB": true, "FitBH": true, "FitBV": true}

// pageNumbers finds destinations with the number of a page.
type pageNumbers struct {
	found []types.Array
	other map[int]bool // objects with a destination in another file, where a number is right
}

func (p *pageNumbers) walk(o types.Object) {
	switch o := o.(type) {
	case types.StreamDict:
		p.walk(o.Dict)
	case types.Array:
		if len(o) >= 2 {
			_, number := o[0].(types.Integer)
			if fit, ok := o[1].(types.Name); ok && number && fits[fit] {
				p.found = append(p.found, o)
			}
		}
		for _, v := range o {
			p.walk(v)
		}
	case types.Dict:
		elsewhere := toOtherFile(o)
		for k, v := range o {
			if k != "D" || !elsewhere {
				p.walk(v)
			}
		}
	}
}

// toOtherFile reports whether d is an action that opens a page of another file.
func toOtherFile(d types.Dict) bool {
	s, ok := d["S"].(types.Name)
	return ok && (s == "GoToR" || s == "GoToE")
}

// findPageNumbers returns the destinations of the document with the number of a page. pdfcpu keeps the named
// ones apart once it has checked the document.
func findPageNumbers(ctx context.Context, pc *model.Context) ([]types.Array, error) {
	p := &pageNumbers{other: map[int]bool{}}
	for _, x := range pc.Table {
		if x == nil {
			continue
		}
		if d, ok := x.Object.(types.Dict); ok && toOtherFile(d) {
			if r, ok := d["D"].(types.IndirectRef); ok {
				p.other[int(r.ObjectNumber)] = true
			}
		}
	}
	for nr, x := range pc.Table {
		if x != nil && !p.other[nr] {
			p.walk(x.Object)
		}
	}
	named := pc.Names["Dests"]
	if named == nil {
		return p.found, nil
	}
	err := named.Process(ctx, pc.XRefTable, func(_ *model.XRefTable, _ string, v *types.Object) error {
		p.walk(*v)
		return nil
	})
	return p.found, err
}

// numbersToPages makes the numbers in found references to pages. One without a page leads nowhere, as before.
func numbersToPages(found []types.Array, pages []types.IndirectRef) {
	for _, d := range found {
		switch n, ok := d[0].(types.Integer); {
		case !ok: // found twice
		case n >= 0 && int(n) < len(pages):
			d[0] = pages[n]
		default:
			d[0] = nil
		}
	}
}

// pageRefs are the references to the pages of the document.
func pageRefs(ctx context.Context, pc *model.Context) ([]types.IndirectRef, error) {
	refs := make([]types.IndirectRef, 0, pc.PageCount)
	for nr := 1; nr <= pc.PageCount; nr++ {
		_, ref, _, err := pc.PageDict(ctx, nr, false)
		if err != nil {
			return nil, err
		}
		if ref == nil {
			return nil, fmt.Errorf("page %d is missing", nr)
		}
		refs = append(refs, *ref)
	}
	return refs, nil
}
