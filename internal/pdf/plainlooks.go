package pdf

import (
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Looks counts what Ghostscript shows in another way than other programs.
type Looks struct {
	Undrawn     int // form fields with text, but no picture of it, that a program has to draw itself
	Wrong       int // those of them whose text Ghostscript can't draw (SF-74)
	Lost        int // what it would leave out or write wrongly, but Plain keeps (SF-78, SF-83, SF-85, SF-144, SF-146)
	PrintedOnly int // fields and notes that aren't on the screen, but will be
	Mute        int // fonts of which it would forget which letters they show, but Plain and Restore keep it (SF-90)
	Unreadable  int // fonts of which nothing says it: such text can't be found or copied
	Unfit       int // notes and links that PDF/A doesn't allow as they are (SF-146)
	Shapeless   int // pages and drawings that show a letter which its font doesn't have (SF-147)
}

// LooksOf counts them in a document.
func LooksOf(pc *model.Context) Looks {
	l := Looks{Lost: len(unlisted(pc)) + len(masks(pc)) + len(overEdge(pc)), Shapeless: shapeless(pc)}
	for _, d := range undrawn(pc) {
		if textOf(pc, d["V"]) != "" {
			l.Undrawn++
			if _, ok := winAnsi(pc, d["V"]); !ok {
				l.Wrong++
			}
		}
	}
	for _, d := range annotations(pc) {
		if unmarked(d) || stateless(pc, d) != nil || barred(d) || bare(pc, d) {
			l.Lost++
		}
		if unfit(pc, d) {
			l.Unfit++
		}
		if f := flags(d); f&(hidden|printed|notOnScreen) == printed|notOnScreen {
			l.PrintedOnly++
		}
	}
	for _, d := range fonts(pc) {
		if plainTable(pc, d) != nil {
			l.Mute++
		}
		if unreadable(d) {
			l.Unreadable++
		}
	}
	return l
}

// annotations returns what is on the pages beside their content: form fields, notes, stamps and links.
func annotations(pc *model.Context) []types.Dict {
	var all []types.Dict
	look := func(o types.Object) {
		if d, ok := o.(types.Dict); ok && d.Subtype() != nil && d["Rect"] != nil {
			all = append(all, d)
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
	return all
}

// The bits of an annotation's F.
const (
	hidden      = 2
	printed     = 4
	notOnScreen = 32
)

func flags(d types.Dict) int {
	if f := d.IntEntry("F"); f != nil {
		return *f
	}
	return 0
}

// unmarked reports whether d is a form field that is on the screen, but isn't to be printed. PDF/A doesn't allow
// that, and Ghostscript leaves the field out, with what was filled in (SF-78).
func unmarked(d types.Dict) bool {
	return *d.Subtype() == "Widget" && flags(d)&(hidden|printed|notOnScreen) == 0
}

// stateless returns the pictures of d if it has several, one for each state, but doesn't say which one it shows, as
// a checkbox does. Ghostscript shows none then (SF-78).
func stateless(pc *model.Context, d types.Dict) types.Dict {
	if d["AS"] != nil {
		return nil
	}
	look, err := pc.DereferenceDict(d["AP"])
	if err != nil {
		return nil
	}
	o, err := pc.Dereference(look["N"])
	if err != nil {
		return nil
	}
	states, _ := o.(types.Dict) // else a stream, the only picture
	return states
}

// plainLooks marks fields as printed, and says which state is shown: the one that is the value, or else "Off", as
// other programs do.
func plainLooks(pc *model.Context) (changed bool) {
	for _, d := range annotations(pc) {
		if unmarked(d) {
			d["F"] = types.Integer(flags(d) | printed)
			changed = true
		}
		if states := stateless(pc, d); states != nil {
			state := types.Name("Off")
			if v, err := pc.Dereference(inherited(pc, d, "V")["V"]); err == nil {
				if name, ok := v.(types.Name); ok && states[string(name)] != nil {
					state = name
				}
			}
			d["AS"] = state
			changed = true
		}
	}
	return changed
}
