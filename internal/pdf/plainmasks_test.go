package pdf

import (
	"fmt"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// TestPlainMasks: the colour around a mask is converted with its picture (SF-85).
func TestPlainMasks(t *testing.T) {
	for name, c := range map[string]struct {
		kind, space, around, want string
		found                     int
	}{
		"grey":            {"Luminosity", "DeviceGray", "[.5]", "[0.50 0.50 0.50]", 1},
		"print colours":   {"Luminosity", "DeviceCMYK", "[.25 .75 0 .5]", "[0.25 0.00 0.50]", 1},
		"of its own":      {"Luminosity", "DeviceGray", "28 0 R", "[1.00 1.00 1.00]", 1},
		"RGB":             {"Luminosity", "DeviceRGB", "[0 0 1]", "", 0},
		"none":            {"Luminosity", "DeviceGray", "null", "", 0},
		"by transparency": {"Alpha", "DeviceGray", "[0]", "", 0},
	} {
		in := documentWith(t, map[int]string{
			3:  "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Resources<</ExtGState<</G 27 0 R>>/XObject<</X1 21 0 R/X12 24 0 R>>/Font<</F1 6 0 R>>>>>>",
			21: "<</Type/XObject/Subtype/Form/BBox[0 0 9 9]/Group<</S/Transparency/CS/" + c.space + ">>/Length 1>>stream\n%\nendstream",
			27: "<</SMask<</S/" + c.kind + "/G 21 0 R/BC " + c.around + ">>>>", 28: "[1]"})
		pc, _, err := Read(t.Context(), in, plainConf)
		if err != nil {
			t.Fatal(name, err)
		}
		if l := LooksOf(pc); l.Lost != 4+c.found { // 4 form fields aren't marked for printing
			t.Errorf("%s: %+v", name, l)
		}
		if changed, err := plainMasks(pc); err != nil || changed != (c.found > 0) {
			t.Fatal(name, changed, err)
		}
		if c.found == 0 {
			continue
		}
		mask := pc.Table[27].Object.(types.Dict)["SMask"].(types.Dict)
		group := pc.Table[21].Object.(types.StreamDict).Dict["Group"].(types.Dict)
		if got := fmt.Sprint(mask["BC"]); got != c.want || group["CS"] != types.Name("DeviceRGB") {
			t.Errorf("%s: %s, %v", name, got, group)
		}
	}
}
