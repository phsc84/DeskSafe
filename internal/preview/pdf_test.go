package preview

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"github.com/phsc84/desksafe/internal/pdf"
)

const fivePages = "../pdf/testdata/five-pages.pdf"

// With the race detector on a busy machine, a run can take longer than the minute the user would wait (RF-58).
func TestMain(m *testing.M) {
	runTimeout = 5 * time.Minute
	os.Exit(m.Run())
}

func open(t *testing.T, m *Maker, path string) PDF {
	t.Helper()
	m.TempDir = t.TempDir()
	t.Cleanup(m.Close) // before the folder is deleted
	sizes, err := pdf.Pages(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(path)
	return PDF{Handle: path, Path: path, Bytes: fi.Size(), Pages: sizes}
}

func sizeOf(t *testing.T, b []byte) image.Point {
	t.Helper()
	im, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return im.Bounds().Size()
}

func TestPages(t *testing.T) { // PD-2, PD-3, PV-2
	m := New(idle)
	d := open(t, m, fivePages)
	var wg sync.WaitGroup
	out := make([][]byte, 5)
	for i := range 5 { // as the page does: several at once
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := m.Page(context.Background(), d, i+1, false)
			if err != nil {
				t.Errorf("page %d: %v", i+1, err)
			}
			out[i] = b
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	for i, b := range out {
		s := sizeOf(t, b)
		want := d.Pages[i]
		if l := max(s.X, s.Y); l < 398 || l > 401 || (s.X > s.Y) != (want.W > want.H) {
			t.Errorf("page %d: %v for %v pt", i+1, s, want)
		}
		if i > 0 && bytes.Equal(b, out[i-1]) {
			t.Errorf("pages %d and %d look the same", i, i+1)
		}
	}
	if b, err := m.Page(context.Background(), d, 2, true); err != nil || max(sizeOf(t, b).X, sizeOf(t, b).Y) < 1590 {
		t.Errorf("large: %v", err)
	}
	if left, _ := os.ReadDir(m.TempDir); len(left) != 0 {
		t.Errorf("work folders left: %v", left)
	}
	if len(m.pdf.docs[d.Handle].requests) != 0 || len(m.pdf.docs[d.Handle].queue) != 0 || m.gate.running != 0 {
		t.Error("requests left over")
	}
}

// TestRotated: /Rotate and the crop box count, and pages of very different
// sizes don't share a resolution.
func TestRotated(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.pdf")
	if err := api.RotateFile(context.Background(), fivePages, p, 90, []string{"2"}, nil); err != nil {
		t.Fatal(err)
	}
	m := New(idle)
	d := open(t, m, p)
	one, two := d.Pages[0], d.Pages[1]
	if one.W != two.H || one.H != two.W {
		t.Fatalf("sizes %v %v", one, two)
	}
	b, err := m.Page(context.Background(), d, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if s := sizeOf(t, b); (s.X > s.Y) != (two.W > two.H) {
		t.Errorf("page 2 is %v, want the shape of %v", s, two)
	}

	m = New(idle)
	d.Pages = []pdf.Size{{W: 600, H: 800}, {W: 700, H: 800}, {W: 2000, H: 3000}, {W: 600, H: 800}, {}}
	doc := &document{requests: map[int]*request{}, queue: []*request{{page: 1}}}
	doc.requests[1] = doc.queue[0]
	if r := m.take(d, doc, nil); len(r.pages) != 2 || len(doc.queue) != 0 {
		t.Errorf("a run over %d pages, want 2", len(r.pages))
	}
}

// TestGiveUp: when nobody waits any more, the run ends, and the page can be
// asked for again (PD-5, PP-3).
func TestGiveUp(t *testing.T) {
	m := New(idle)
	d := open(t, m, fivePages)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	if _, err := m.Page(ctx, d, 1, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	for i := 1; i <= 5; i++ { // also while the cancelled run is ending
		if _, err := m.Page(context.Background(), d, i, false); err != nil {
			t.Errorf("page %d afterwards: %v", i, err)
		}
	}
}

func TestBrokenPDF(t *testing.T) { // PV-5
	p := filepath.Join(t.TempDir(), "bad.pdf")
	os.WriteFile(p, []byte("%PDF-1.4 nonsense"), 0o600)
	m := New(idle)
	m.TempDir = t.TempDir()
	t.Cleanup(m.Close)
	d := PDF{Handle: "x", Path: p, Pages: make([]pdf.Size, 3)}
	for i := 1; i <= 3; i++ {
		if _, err := m.Page(context.Background(), d, i, false); err == nil {
			t.Errorf("page %d of a broken file has a preview", i)
		}
	}
	d.Bytes = maxPDF + 1
	if _, err := m.Page(context.Background(), PDF{Handle: "y", Bytes: maxPDF + 1, Pages: d.Pages}, 1, false); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
}

func TestSlow(t *testing.T) { // PD-4
	defer func(d time.Duration) { runTimeout = d }(runTimeout)
	runTimeout = time.Millisecond
	m := New(idle)
	d := open(t, m, fivePages)
	for range 2 { // the second time without trying
		if _, err := m.Page(context.Background(), d, 1, false); !errors.Is(err, ErrSlow) {
			t.Errorf("err = %v", err)
		}
	}
}

func TestDecodePPM(t *testing.T) {
	im, err := decodePPM([]byte("P6\n# a comment 9 9\n2 1\n255\n\x01\x02\x03\x04\x05\x06"))
	if err != nil || im.Rect.Dx() != 2 || im.RGBAAt(1, 0).B != 6 {
		t.Errorf("%v %v", im, err)
	}
	for _, s := range []string{"", "P5\n1 1\n255\n\x01", "P6\n2 1\n255\n\x01", "P6\n0 1\n255\n", "P6\n# no end", "P6\n1 1", "P6\n9999999 1\n255\n", "P6\n1 1\n65535\n123456"} {
		if _, err := decodePPM([]byte(s)); err == nil {
			t.Errorf("%q was read", s)
		}
	}
}
