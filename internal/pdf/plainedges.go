package pdf

import (
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// edged is a field or a note that reaches over the edge of its page.
type edged struct {
	types.Dict
	rect, seen *types.Rectangle // where it is, and the part of that on the page
}

// overEdge returns those that have a picture. Ghostscript leaves out the whole picture, however small the part beside
// the page is (SF-144).
func overEdge(pc *model.Context) (found []edged) {
	for _, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		page, ok := x.Object.(types.Dict)
		if !ok || page["Annots"] == nil {
			continue
		}
		box := rectOf(pc, inherited(pc, page, "MediaBox")["MediaBox"])
		list, err := pc.DereferenceArray(page["Annots"])
		if box == nil || err != nil {
			continue
		}
		for _, o := range list {
			d, err := pc.DereferenceDict(o)
			if err != nil || d["AP"] == nil {
				continue
			}
			r := rectOf(pc, d["Rect"])
			if r == nil {
				continue
			}
			seen := types.NewRectangle(max(r.LL.X, box.LL.X), max(r.LL.Y, box.LL.Y), min(r.UR.X, box.UR.X), min(r.UR.Y, box.UR.Y))
			if *seen != *r && seen.Width() > 0 && seen.Height() > 0 {
				found = append(found, edged{d, r, seen})
			}
		}
	}
	return found
}

// rectOf reads a rectangle, whichever corners it names; nil if it is none.
func rectOf(pc *model.Context, o types.Object) *types.Rectangle {
	c, ok := numbers(pc, o, 4)
	if !ok {
		return nil
	}
	return types.NewRectangle(min(c[0], c[2]), min(c[1], c[3]), max(c[0], c[2]), max(c[1], c[3]))
}

func numbers(pc *model.Context, o types.Object, n int) ([]float64, bool) {
	list, err := pc.DereferenceArray(o)
	if err != nil || len(list) != n {
		return nil, false
	}
	c := make([]float64, n)
	for i, v := range list {
		if c[i], err = pc.DereferenceNumber(v); err != nil {
			return nil, false
		}
	}
	return c, true
}

// plainEdges cuts them at the edge: the picture gets a frame of the size of the part that is seen.
func plainEdges(pc *model.Context) (changed bool, err error) {
	for _, e := range overEdge(pc) {
		looks, err := pc.DereferenceDict(e.Dict["AP"])
		if err != nil {
			return changed, err
		}
		normal, err := pc.Dereference(looks["N"])
		if err != nil {
			return changed, err
		}
		var cut types.Object
		switch n := normal.(type) {
		case types.StreamDict:
			cut, err = e.cut(pc, looks["N"])
		case types.Dict: // one for each state
			states := types.Dict{}
			for k, v := range n {
				if states[k], err = e.cut(pc, v); err != nil {
					break
				}
			}
			cut = states
		default:
			continue
		}
		if err != nil {
			return changed, err
		}
		e.Dict["AP"], e.Dict["Rect"] = types.Dict{"N": cut}, e.seen.Array()
		changed = true
	}
	return changed, nil
}

// cut returns a picture that shows the part of look on the page, or look itself if nothing is drawn.
func (e edged) cut(pc *model.Context, look types.Object) (types.Object, error) {
	sd, _, err := pc.DereferenceStreamDict(look)
	if err != nil || sd == nil {
		return look, err
	}
	from := rectOf(pc, sd.Dict["BBox"])
	if from == nil {
		return look, nil
	}
	if m, ok := numbers(pc, sd.Dict["Matrix"], 6); ok {
		from = turned(from, m)
	}
	if from.Width() == 0 || from.Height() == 0 {
		return look, nil
	}
	// As a program does that shows it: the frame of the picture fills the place on the page.
	x, y := e.rect.Width()/from.Width(), e.rect.Height()/from.Height()
	content := fmt.Sprintf("%f 0 0 %f %f %f cm /Look Do", x, y, e.rect.LL.X-from.LL.X*x, e.rect.LL.Y-from.LL.Y*y)
	frame := types.StreamDict{Content: []byte(content), Dict: types.Dict{
		"Type": types.Name("XObject"), "Subtype": types.Name("Form"), "BBox": e.seen.Array(),
		"Resources": types.Dict{"XObject": types.Dict{"Look": look}},
	}}
	if err := frame.Encode(); err != nil {
		return nil, err
	}
	ref, err := pc.IndRefForNewObject(frame)
	if err != nil {
		return nil, err
	}
	return *ref, nil
}

// turned returns the rectangle around r after the matrix m.
func turned(r *types.Rectangle, m []float64) *types.Rectangle {
	var out *types.Rectangle
	for _, p := range []types.Point{r.LL, {X: r.LL.X, Y: r.UR.Y}, {X: r.UR.X, Y: r.LL.Y}, r.UR} {
		x, y := m[0]*p.X+m[2]*p.Y+m[4], m[1]*p.X+m[3]*p.Y+m[5]
		if out == nil {
			out = types.NewRectangle(x, y, x, y)
		}
		out = types.NewRectangle(min(out.LL.X, x), min(out.LL.Y, y), max(out.UR.X, x), max(out.UR.Y, y))
	}
	return out
}
