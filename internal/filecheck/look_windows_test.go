package filecheck

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/phsc84/desksafe/internal/testutil/winpdf"
)

// look is a page in cells, each with the mean colour of what is there.
type look struct {
	w, h  int
	cells [][3]float64
}

const (
	cellsAcross = 150 // a line of small text is about one and a half cells high
	renderLong  = 850 // of the longer side
	// A cell differs when a colour is this far (of 255) outside of what the cells around it in the other picture have:
	// edges that are half a cell beside their place don't count, a missing word does.
	cellDiffers = 40
	// A page differs when this share of its cells does.
	pageDiffers = 0.0003
)

func looksOf(path, dir string) (pages []look, err error) {
	err = winpdf.Pages(path, dir, renderLong, func(_ int, im image.Image) error {
		pages = append(pages, lookOf(im))
		return nil
	})
	return pages, err
}

func lookOf(im image.Image) look {
	b := im.Bounds()
	px := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(px, px.Rect, im, b.Min, draw.Src)
	long := float64(max(b.Dx(), b.Dy())) / cellsAcross // the same for a page and the turned one
	l := look{w: max(1, int(math.Round(float64(b.Dx())/long))), h: max(1, int(math.Round(float64(b.Dy())/long)))}
	l.cells = make([][3]float64, l.w*l.h)
	n := make([]float64, l.w*l.h)
	for y := range b.Dy() {
		row := min(int(float64(y)*float64(l.h)/float64(b.Dy())), l.h-1) * l.w
		for x := range b.Dx() {
			i := row + min(int(float64(x)*float64(l.w)/float64(b.Dx())), l.w-1)
			p := px.Pix[px.PixOffset(x, y):]
			for c := range 3 {
				l.cells[i][c] += float64(p[c])
			}
			n[i]++
		}
	}
	for i := range l.cells {
		for c := range 3 {
			l.cells[i][c] /= max(n[i], 1)
		}
	}
	return l
}

// turned is the look of the page turned clockwise.
func (l look) turned(degrees int) look {
	for ; degrees > 0; degrees -= 90 {
		t := look{w: l.h, h: l.w, cells: make([][3]float64, len(l.cells))}
		for y := range l.h {
			for x := range l.w {
				t.cells[x*t.w+t.w-1-y] = l.cells[y*l.w+x]
			}
		}
		l = t
	}
	return l
}

// differs is the share of cells that are unlike all cells around their place in the other picture.
func (l look) differs(o look) float64 {
	if abs(l.w-o.w) > 1 || abs(l.h-o.h) > 1 {
		return 1
	}
	return max(l.without(o), o.without(l))
}

func (l look) without(o look) float64 {
	n := 0
	for y := range l.h {
		for x := range l.w {
			low, high := [3]float64{255, 255, 255}, [3]float64{}
			for dy := max(0, y-1); dy <= min(o.h-1, y+1); dy++ {
				for dx := max(0, x-1); dx <= min(o.w-1, x+1); dx++ {
					for c, v := range o.cells[dy*o.w+dx] {
						low[c], high[c] = min(low[c], v), max(high[c], v)
					}
				}
			}
			for c, v := range l.cells[y*l.w+x] {
				if v < low[c]-cellDiffers || v > high[c]+cellDiffers {
					n++
					break
				}
			}
		}
	}
	return float64(n) / float64(len(l.cells))
}

func abs(n int) int { return max(n, -n) }

// TestNoticed: the comparison sees what a person would: a missing word, another colour, a page that is turned or
// empty. Without that, a check that passes says nothing.
func TestNoticed(t *testing.T) {
	dir := t.TempDir()
	font := "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"
	lookAt := func(content string) look {
		p := filepath.Join(dir, "page.pdf")
		if err := os.WriteFile(p, document("", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
			"<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F 5 0 R>>>>>>", stream("", content), font), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := looksOf(p, dir)
		if err != nil {
			t.Fatal(err)
		}
		return l[0]
	}
	line := func(y int, text string) string { return fmt.Sprintf("BT/F 11 Tf 60 %d Td(%s)Tj ET ", y, text) }
	others := line(700, "The first line of a letter with some words") + line(660, "and another one further below it")
	was := lookAt(others + line(680, "where nothing important is missing") + "0.2 0.6 0.9 rg 60 300 90 60 re f")
	for name, c := range map[string]struct {
		content string
		same    bool
	}{
		"the same":       {others + line(680, "where nothing important is missing") + "0.2 0.6 0.9 rg 60 300 90 60 re f", true},
		"a bit beside":   {others + line(680, "where nothing important is missing") + "0.2 0.6 0.9 rg 60.7 300.7 90 60 re f", true},
		"a missing word": {others + line(680, "where nothing              is missing") + "0.2 0.6 0.9 rg 60 300 90 60 re f", false},
		"another colour": {others + line(680, "where nothing important is missing") + "0.2 0.9 0.6 rg 60 300 90 60 re f", false},
		"no picture":     {others + line(680, "where nothing important is missing"), false},
		"empty":          {"", false},
	} {
		if d := was.differs(lookAt(c.content)); d > pageDiffers == c.same {
			t.Errorf("%s: %.3f %% of it differs", name, d*100)
		}
	}
	if was.differs(was.turned(90)) <= pageDiffers || was.differs(was.turned(360)) != 0 || was.differs(was.turned(180)) <= pageDiffers {
		t.Error("turned pages look the same")
	}
}
