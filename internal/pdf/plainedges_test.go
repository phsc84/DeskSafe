package pdf

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// TestPlainEdges: a stamp that reaches over the edge of its page is cut there, with its picture where it was (SF-144).
// The pages of document are 200 by 300.
func TestPlainEdges(t *testing.T) {
	const look = "<</Type/XObject/Subtype/Form/BBox[0 0 50 20]%s/Length 10>>stream\n0 0 9 9 re\nendstream"
	for name, c := range map[string]struct{ rect, matrix, want, content string }{
		"on the page":  {"[10 10 110 50]", "", "", ""},
		"at the edge":  {"[100 260 200 300]", "", "", ""},
		"off the page": {"[210 10 310 50]", "", "", ""},
		"flat":         {"[190 10 290 10]", "", "", ""},
		"no rectangle": {"[190 10 290]", "", "", ""},
		"top":          {"[10 280 110 320]", "", "[10 280 110 300]", "2.000000 0 0 2.000000 10.000000 280.000000 cm /Look Do"},
		"corner":       {"[150 -20 250 20]", "", "[150 0 200 20]", "2.000000 0 0 2.000000 150.000000 -20.000000 cm /Look Do"},
		"from above":   {"[110 320 10 280]", "", "[10 280 110 300]", "2.000000 0 0 2.000000 10.000000 280.000000 cm /Look Do"},
		"turned":       {"[-20 100 20 200]", "/Matrix[0 1 -1 0 0 0]", "[0 100 20 200]", "2.000000 0 0 2.000000 20.000000 100.000000 cm /Look Do"},
	} {
		in := documentWith(t, map[int]string{
			3:  "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Annots[77 0 R 79 0 R]>>",
			77: "<</Type/Annot/Subtype/Stamp/F 4/Rect" + c.rect + "/AP<</N 78 0 R>>>>", 78: fmt.Sprintf(look, c.matrix),
			79: "<</Type/Annot/Subtype/Stamp/F 4/AS/On/Rect" + c.rect + "/AP<</N<</On 78 0 R/Off null>>/D 78 0 R>>>>",
		})
		pc, _, err := Read(t.Context(), in, plainConf)
		if err != nil {
			t.Fatal(err)
		}
		if n, want := len(overEdge(pc)), map[bool]int{true: 2}[c.want != ""]; n != want {
			t.Errorf("%s: %d reach over the edge, want %d", name, n, want)
		}
		if changed, err := plainEdges(pc); err != nil || changed != (c.want != "") {
			t.Errorf("%s: changed %t, %v", name, changed, err)
		}
		if c.want == "" {
			continue
		}
		out := filepath.Join(t.TempDir(), "out.pdf")
		if err := save(t.Context(), pc, out); err != nil {
			t.Fatal(err)
		}
		if pc, _, err = Read(t.Context(), out, plainConf); err != nil {
			t.Fatal(err)
		}
		if n := len(overEdge(pc)); n != 0 {
			t.Errorf("%s: %d still reach over the edge", name, n)
		}
		page, _, _, err := pc.PageDict(t.Context(), 1, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range must(pc.DereferenceArray(page["Annots"])) {
			d := must(pc.DereferenceDict(o))
			n := must(pc.Dereference(must(pc.DereferenceDict(d["AP"]))["N"]))
			if states, ok := n.(types.Dict); ok {
				n = must(pc.Dereference(states["On"]))
			}
			frame, ok := n.(types.StreamDict)
			if !ok {
				t.Fatalf("%s: the picture is %v", name, n)
			}
			if err := frame.DecodeWithLimit(maxDecoded); err != nil {
				t.Fatal(err)
			}
			var w [4]float64
			if _, err := fmt.Sscanf(c.want, "[%f %f %f %f]", &w[0], &w[1], &w[2], &w[3]); err != nil {
				t.Fatal(err)
			}
			want := types.NewRectangle(w[0], w[1], w[2], w[3])
			if got, box := rectOf(pc, d["Rect"]), rectOf(pc, frame.Dict["BBox"]); *got != *want || *box != *want {
				t.Errorf("%s: at %v with a frame of %v, want %v", name, got, box, want)
			}
			if string(frame.Content) != c.content {
				t.Errorf("%s: %s, want %s", name, frame.Content, c.content)
			}
		}
	}
}
