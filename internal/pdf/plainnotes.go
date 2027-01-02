package pdf

import (
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Notes, stamps and links that Ghostscript writes in a way that PDF/A doesn't allow (SF-146). Form fields aren't
// among them: it draws these onto the page.

// offScreen are the bits of F that take a note off the screen: for one of an unknown kind, always, until it is pointed at.
const offScreen = 1 | notOnScreen | 256

// barred reports whether d is to be printed, but is hidden or not on the screen. Ghostscript keeps it as it is.
func barred(d types.Dict) bool {
	return *d.Subtype() != "Widget" && flags(d)&printed != 0 && flags(d)&(hidden|offScreen) != 0
}

// bare reports whether d is a small note that says nothing of how it looks: other programs draw a symbol of their own.
func bare(pc *model.Context, d types.Dict) bool {
	return *d.Subtype() == "Text" && flags(d)&printed != 0 && !hasLook(pc, d)
}

func hasLook(pc *model.Context, d types.Dict) bool {
	look, err := pc.DereferenceDict(d["AP"])
	return err == nil && look["N"] != nil
}

// unfit reports whether PDF/A doesn't allow d as it is.
func unfit(pc *model.Context, d types.Dict) bool {
	kind := *d.Subtype()
	if (kind != "Popup" || d["F"] != nil) && flags(d)&(hidden|printed|offScreen) != printed {
		return true
	}
	r := rectOf(pc, d["Rect"])
	return kind != "Popup" && kind != "Link" && !hasLook(pc, d) && (r == nil || r.Width() > 0 || r.Height() > 0)
}

// plainNotes unmarks what is hidden, so that Ghostscript leaves it out; what would only be printed is put on the screen,
// as a form field is; a note without a symbol gets one.
func plainNotes(pc *model.Context) (changed bool, err error) {
	for _, d := range annotations(pc) {
		if barred(d) {
			if flags(d)&hidden != 0 {
				d["F"] = types.Integer(flags(d) &^ printed)
			} else {
				d["F"] = types.Integer(flags(d) &^ offScreen)
			}
			changed = true
		}
		if !bare(pc, d) {
			continue
		}
		if r := rectOf(pc, d["Rect"]); r != nil { // programs draw their symbol at its upper left corner
			d["Rect"] = types.NewRectangle(r.LL.X, r.UR.Y-symbolSize, r.LL.X+symbolSize, r.UR.Y).Array()
		}
		symbol, err := noteSymbol(pc, d)
		if err != nil {
			return changed, err
		}
		d["AP"] = types.Dict{"N": symbol}
		changed = true
	}
	return changed, nil
}

const symbolSize = 20

// noteSymbol draws a sheet with three lines in the colour of the note.
func noteSymbol(pc *model.Context, d types.Dict) (types.Object, error) {
	colour, ok := numbers(pc, d["C"], 3)
	if !ok {
		colour = []float64{1, 0.82, 0}
	}
	sheet := types.StreamDict{
		Content: fmt.Appendf(nil, "%f %f %f rg 0 G 1 w 1.5 1.5 17 17 re B 5 14 m 15 14 l 5 10 m 15 10 l 5 6 m 11 6 l S", colour[0], colour[1], colour[2]),
		Dict: types.Dict{"Type": types.Name("XObject"), "Subtype": types.Name("Form"), "Resources": types.Dict{},
			"BBox": types.NewRectangle(0, 0, symbolSize, symbolSize).Array()},
	}
	if err := sheet.Encode(); err != nil {
		return nil, err
	}
	ref, err := pc.IndRefForNewObject(sheet)
	if err != nil {
		return nil, err
	}
	return *ref, nil
}
