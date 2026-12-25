package pdf

import (
	"encoding/hex"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/text/encoding/charmap"
)

// Undrawn counts the form fields with text, but no picture of it, that a program has to draw itself, and those of
// them whose text Ghostscript can't draw (SF-74).
func Undrawn(pc *model.Context) (all, wrong int) {
	for _, d := range undrawn(pc) {
		if s := textOf(pc, d["V"]); s != "" {
			all++
			if _, ok := winAnsi(pc, d["V"]); !ok {
				wrong++
			}
		}
	}
	return all, wrong
}

// undrawn returns these fields, text fields and choices, by the object that has the value; it can be empty.
func undrawn(pc *model.Context) []types.Dict {
	var fields []types.Dict
	look := func(o types.Object) {
		if d, ok := o.(types.Dict); ok && drawsItself(pc, d) {
			if holder := inherited(pc, d, "V"); holder != nil {
				fields = append(fields, holder)
			}
		}
	}
	for _, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		look(x.Object)
		list, ok := x.Object.(types.Array)
		if d, page := x.Object.(types.Dict); page {
			list, ok = d["Annots"].(types.Array)
		}
		if ok { // of annotations that are no objects of their own
			for _, o := range list {
				look(o)
			}
		}
	}
	return fields
}

// drawsItself reports whether d is a text field or a choice on a page, without a picture of how it looks.
func drawsItself(pc *model.Context, d types.Dict) bool {
	if kind := d.Subtype(); kind == nil || *kind != "Widget" {
		return false
	}
	if look, err := pc.DereferenceDict(d["AP"]); err == nil && look["N"] != nil {
		return false
	}
	kind, err := pc.Dereference(inherited(pc, d, "FT")["FT"])
	return err == nil && (kind == types.Name("Tx") || kind == types.Name("Ch"))
}

// inherited returns the field d or the one above it that has key, or nil.
func inherited(pc *model.Context, d types.Dict, key string) types.Dict {
	for range 50 {
		if d == nil || d[key] != nil {
			return d
		}
		var err error
		if d, err = pc.DereferenceDict(d["Parent"]); err != nil {
			return nil
		}
	}
	return nil
}

// plainText writes the text of these fields in the encoding of the fonts that forms use. Ghostscript takes its bytes
// for that whatever they are: "5 €" was "5", and Unicode had a space between all letters (SF-74).
func plainText(pc *model.Context) (changed bool) {
	for _, d := range undrawn(pc) {
		if b, ok := winAnsi(pc, d["V"]); ok {
			d["V"] = types.HexLiteral(hex.EncodeToString(b))
			changed = true
		}
	}
	return changed
}

// winAnsi returns the text o in the encoding of these fonts; ok is false if it has letters that they don't, or if o
// is no text but a list of several choices.
func winAnsi(pc *model.Context, o types.Object) (b []byte, ok bool) {
	v, err := pc.Dereference(o)
	if err != nil {
		return nil, false
	}
	var s string
	switch v := v.(type) {
	case types.StringLiteral:
		s, err = types.StringLiteralToString(v)
	case types.HexLiteral:
		s, err = types.HexLiteralToString(v)
	default:
		return nil, false
	}
	if err != nil {
		return nil, false
	}
	b, err = charmap.Windows1252.NewEncoder().Bytes([]byte(s))
	return b, err == nil
}
