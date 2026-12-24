package pdf

import (
	"bytes"
	"context"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Scripts of a form name the fields that they calculate with. When two files with forms are merged, the fields of
// the second one get other names, as both can have the same. Its scripts would then calculate with the fields of
// the first, so they go; the values stay as they are (SF-52).

// scripts finds the actions of a document that are such scripts.
type scripts struct {
	*model.Context
	remove bool
	found  bool
}

// clean returns o, without these actions if they are to be removed.
func (s *scripts) clean(o types.Object) types.Object {
	switch o := o.(type) {
	case types.StreamDict:
		s.clean(o.Dict)
	case types.Dict:
		for k, v := range o {
			if !s.byName(v) {
				o[k] = s.clean(v)
			} else if s.remove {
				delete(o, k)
			}
		}
	case types.Array:
		if slices.ContainsFunc(o, s.byName) && s.remove {
			o = slices.DeleteFunc(slices.Clone(o), s.byName)
		}
		for i, v := range o {
			o[i] = s.clean(v)
		}
		return o
	}
	return o
}

// byName reports whether o is a script that names fields. One that can't be read counts as such.
func (s *scripts) byName(o types.Object) bool {
	d, err := s.DereferenceDict(o)
	if err != nil || d == nil {
		return false
	}
	if kind, err := s.Dereference(d["S"]); err != nil || kind != types.Name("JavaScript") {
		return false
	}
	js, err := s.Dereference(d["JS"])
	if err != nil {
		s.found = true
		return true
	}
	var text []byte
	switch js := js.(type) {
	case types.StreamDict:
		if err := js.DecodeWithLimit(maxDecoded); err != nil {
			s.found = true
			return true
		}
		text = js.Content
	default:
		t, err := s.DereferenceText(js)
		if err != nil {
			s.found = true
			return true
		}
		text = []byte(t)
	}
	text = bytes.ReplaceAll(text, []byte{0}, nil) // of UTF-16
	if bytes.Contains(text, []byte("getField")) || bytes.Contains(text, []byte("AFSimple_Calculate")) {
		s.found = true
		return true
	}
	return false
}

// hasForm reports whether the document has a form with fields.
func hasForm(pc *model.Context) (types.Dict, bool) {
	root, err := pc.Catalog()
	if err != nil {
		return nil, false
	}
	form, err := pc.DereferenceDict(root["AcroForm"])
	if err != nil || form == nil {
		return nil, false
	}
	fields, err := pc.DereferenceArray(form["Fields"])
	return form, err == nil && len(fields) > 0
}

// calculates reports whether a script of the document names fields. It has to be read, but not checked.
func calculates(pc *model.Context) bool {
	s := &scripts{Context: pc}
	for nr, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		if o, err := pc.Dereference(*types.NewIndirectRef(nr, 0)); err == nil {
			s.clean(o)
		}
	}
	return s.found
}

// dropScripts removes the scripts that name fields.
func dropScripts(ctx context.Context, pc *model.Context, form types.Dict) error {
	s := &scripts{Context: pc, remove: true}
	for _, x := range pc.Table {
		if x != nil {
			x.Object = s.clean(x.Object)
		}
	}
	if tree := pc.Names["JavaScript"]; tree != nil { // run when the document opens
		left := &model.Node{}
		if err := tree.Process(ctx, pc.XRefTable, func(x *model.XRefTable, k string, v *types.Object) error {
			if s.byName(*v) {
				return nil
			}
			return left.Add(ctx, x, k, *v, nil, nil)
		}); err != nil {
			return err
		}
		if pc.Names["JavaScript"] = left; len(left.Names)+len(left.Kids) == 0 {
			delete(pc.Names, "JavaScript")
		}
	}
	order, err := pc.DereferenceArray(form["CO"])
	if err != nil || order == nil {
		return err
	}
	form["CO"] = slices.DeleteFunc(slices.Clone(order), func(o types.Object) bool {
		d, err := pc.DereferenceDict(o)
		if err != nil || d == nil {
			return true
		}
		on, err := pc.DereferenceDict(d["AA"])
		return err != nil || on["C"] == nil
	})
	return nil
}
