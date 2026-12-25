package pdf

import (
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// masks returns the soft masks of a document that take the brightness of a picture and name the colour around it in
// grey or in print colours. Ghostscript converts the picture to RGB, but not that colour, and nobody can read the
// file that it writes then (SF-85).
func masks(pc *model.Context) (found []types.Dict) {
	var walk func(o types.Object, depth int)
	walk = func(o types.Object, depth int) {
		if depth > 50 {
			return
		}
		switch o := o.(type) {
		case types.StreamDict:
			walk(o.Dict, depth+1)
		case types.Array:
			for _, x := range o {
				walk(x, depth+1)
			}
		case types.Dict:
			if s := o.NameEntry("S"); s != nil && *s == "Luminosity" && o["G"] != nil {
				if around, err := pc.DereferenceArray(o["BC"]); err == nil && (len(around) == 1 || len(around) == 4) {
					found = append(found, o)
				}
			}
			for _, x := range o {
				walk(x, depth+1)
			}
		}
	}
	for _, x := range pc.Table {
		if x != nil && !x.Free {
			walk(x.Object, 0)
		}
	}
	return found
}

// plainMasks gives them that colour in RGB, and the picture as well.
func plainMasks(pc *model.Context) (changed bool, err error) {
	for _, d := range masks(pc) {
		around, err := pc.DereferenceArray(d["BC"])
		if err != nil {
			return changed, err
		}
		var c [4]float64
		for i, o := range around {
			if c[i], err = pc.DereferenceNumber(o); err != nil {
				return changed, err
			}
		}
		picture, _, err := pc.DereferenceStreamDict(d["G"])
		if err != nil {
			return changed, err
		}
		group, err := pc.DereferenceDict(picture.Dict["Group"])
		if err != nil {
			return changed, err
		}
		rgb := types.Array{types.Float(c[0]), types.Float(c[0]), types.Float(c[0])}
		if len(around) == 4 {
			for i := range rgb {
				rgb[i] = types.Float(max(0, 1-c[i]-c[3]))
			}
		}
		d["BC"], group["CS"] = rgb, types.Name("DeviceRGB")
		changed = true
	}
	return changed, nil
}
