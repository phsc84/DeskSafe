package folderrun

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
)

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	}
	return string(b)
}

func TestMoveOriginals(t *testing.T) { // FM-1
	jpg := encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, picture(255), nil) })
	frame := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	anim := encoded(t, func(b *bytes.Buffer) error {
		return gif.EncodeAll(b, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 1}})
	})
	base := tree(t, map[string]string{"in/a.jpg": jpg, "in/sub/b.jpg": jpg, "in/sub/b.mov": "film", "in/anim.gif": anim, "in/bad.png": "no",
		"in-originals/a.jpg": "from an earlier run"})
	root, away := filepath.Join(base, "in"), filepath.Join(base, "in-originals")
	b := &bin{}
	o := RunOptions{Options: Options{Root: root, Subfolders: true, SkipExisting: true}, MoveOriginals: true}
	tool := Smaller{Options: img.Options{Tool: img.Resize, Percent: 50}}
	rows, p, err := Run(t.Context(), o, tool, b.originals(), nil)
	if err != nil || p.Converted != 3 || p.Moved != 2 || p.Kept != 1 || p.Failed != 1 || len(b.files) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	eq(t, "files", list(t, base), []string{"in-originals/a (1).jpg", "in-originals/a.jpg", "in-originals/sub/b.jpg",
		"in/a-resized.jpg", "in/anim-resized.jpg", "in/anim.gif", "in/bad.png", "in/sub/b-resized.jpg", "in/sub/b.mov"})
	if content(t, filepath.Join(away, "a.jpg")) != "from an earlier run" || content(t, filepath.Join(away, "a (1).jpg")) != jpg || content(t, filepath.Join(away, "sub", "b.jpg")) != jpg {
		t.Error("an original was replaced or changed")
	}
	r := rowsByPath(rows)
	eq(t, "moved", r["sub/b.jpg"].Original, Moved)
	eq(t, "animation", []string{r["anim.gif"].Original, r["anim.gif"].Reason}, []string{Kept, "only the first frame of the animation is converted"})

	// The outputs that are left alone now are never made smaller again, whether or not finished files are skipped.
	for _, o.SkipExisting = range []bool{true, false} {
		if f, err := Find(t.Context(), o.Options, tool, nil); err != nil || Summarize(o.Options, f, b.originals().NoBin).Skipped["already resized"] < 3 {
			t.Error("an output would be processed again", f, err)
		}
	}
}

// An original that can't be moved stays, and the summary says why.
func TestMoveFails(t *testing.T) {
	base := tree(t, map[string]string{"in/a.pdf": "", "in-originals": "a file"})
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in")}, MoveOriginals: true}
	rows, p, err := Run(t.Context(), o, fakePDFA(false), (&bin{}).originals(), nil)
	if err != nil || p.Moved != 0 || p.Kept != 1 || !strings.HasPrefix(rows[0].Reason, "couldn't be moved: ") {
		t.Errorf("%+v %+v %v", rows, p, err)
	}
	eq(t, "files", list(t, base), []string{"in-originals", "in/a-pdfa.pdf", "in/a.pdf"})
}

// The PDF/A takes the name of its original (FP-3), and what loses something stays (FP-5).
func TestMovePDFA(t *testing.T) {
	base := tree(t, map[string]string{"in/sub/a.pdf": "", "in/form.pdf": "FORM"})
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in"), Subfolders: true}, MoveOriginals: true,
		DeleteOriginals: true, DeletePermanently: true} // moving wins
	if _, p, err := Run(t.Context(), o, fakePDFA(false), (&bin{none: true}).originals(), nil); err != nil || p.Moved != 1 || p.Kept != 1 || p.DeletedPermanently != 0 {
		t.Errorf("%+v %v", p, err)
	}
	eq(t, "files", list(t, base), []string{"in-originals/sub/a.pdf", "in/form-pdfa.pdf", "in/form.pdf", "in/sub/a.pdf"})
	eq(t, "original", content(t, filepath.Join(base, "in-originals", "sub", "a.pdf")), "in/sub/a.pdf")
}

func TestCanMove(t *testing.T) { // FM-2
	roots := map[string]string{"/": "", "/a/b/": "/a/b-originals"}
	if runtime.GOOS == "windows" {
		roots = map[string]string{`D:\`: "", `\\NAS\Photos`: "", `\\NAS\Photos\`: "", `D:\Photos\`: `D:\Photos-originals`, `\\NAS\Photos\2024`: `\\NAS\Photos\2024-originals`}
	}
	for root, want := range roots {
		if got := (Options{Root: root}).OriginalsDir(); got != want {
			t.Errorf("%s: %q, want %q", root, got, want)
		}
		if err := CanMove(Options{Root: root}); (err == nil) != (want != "") {
			t.Error(root, err)
		}
	}
	base := tree(t, map[string]string{"in/a.pdf": "", "in-originals/sub/x": "", "out/x": ""})
	for out, ok := range map[string]bool{"in": true, "out": true, "": true, "in-originals": false, "in-originals/sub": false, "in-originals/new": false} {
		o := Options{Root: filepath.Join(base, "in"), OutDir: filepath.Join(base, out)}
		if err := CanMove(o); (err == nil) != ok {
			t.Errorf("output %q: %v", out, err)
		}
		if _, _, err := Run(t.Context(), RunOptions{Options: o, MoveOriginals: true}, fakePDFA(false), Originals{}, nil); !ok && err == nil {
			t.Errorf("output %q: was run", out)
		}
	}
}

// Originals go straight into a chosen folder, which neither contains the source or the outputs nor is in the source.
func TestMoveTo(t *testing.T) { // FM-1, FM-2
	base := tree(t, map[string]string{"up/in/sub/a.pdf": "", "up/in/own/x": "", "away/x": "", "out/x": ""})
	o := RunOptions{Options: Options{Root: filepath.Join(base, "up", "in"), Subfolders: true}, MoveOriginals: true}
	for _, to := range []string{"up/in", "up/in/own", "up", "gone"} {
		o.MoveTo = filepath.Join(base, to)
		if err := CanMove(o.Options); (err == nil) != (to == "gone") {
			t.Error(to, err)
		}
		if _, _, err := Run(t.Context(), o, fakePDFA(false), Originals{}, nil); err == nil {
			t.Error(to, "was run")
		}
	}
	o.MoveTo, o.OutDir = filepath.Join(base, "out"), filepath.Join(base, "out", "new")
	if err := CanMove(o.Options); err == nil {
		t.Error("the outputs are among the originals")
	}
	o.MoveTo, o.OutDir = filepath.Join(base, "away"), ""
	if _, p, err := Run(t.Context(), o, fakePDFA(false), Originals{}, nil); err != nil || p.Moved != 1 {
		t.Errorf("%+v %v", p, err)
	}
	eq(t, "files", list(t, base), []string{"away/sub/a.pdf", "away/x", "out/x", "up/in/own/x", "up/in/sub/a.pdf"})
	eq(t, "original", content(t, filepath.Join(base, "away", "sub", "a.pdf")), "up/in/sub/a.pdf")
}

func TestMustCopy(t *testing.T) { // FM-1
	cloud(t)
	inCloud = func(dir string) bool { return strings.Contains(dir, "cloud") }
	in := t.TempDir()
	tests := map[Options]bool{{Root: in}: false, {Root: in, MoveTo: in + "2"}: false, {Root: in, MoveTo: in + "cloud"}: true, {Root: in + "cloud", MoveTo: in}: true}
	if runtime.GOOS == "windows" {
		tests[Options{Root: `C:\a`, MoveTo: `c:\b`}] = false
		tests[Options{Root: `C:\a`, MoveTo: `D:\b`}] = true
		tests[Options{Root: `\\NAS\one\a`, MoveTo: `\\nas\One\b`}] = false
		tests[Options{Root: `\\NAS\one\a`, MoveTo: `\\NAS\two\b`}] = true
		tests[Options{Root: `C:\`, MoveTo: `D:\b`}] = true
		if CanMove(Options{Root: `C:\`, MoveTo: `D:\b`}) != nil {
			t.Error("a whole drive to another one")
		}
	}
	for o, want := range tests {
		if mustCopy(o) != want {
			t.Errorf("%+v: %v", o, !want)
		}
	}
}

// The folder for originals is recognised under another name, too.
func TestCanMoveLink(t *testing.T) {
	base := tree(t, map[string]string{"in/a.pdf": "", "in-originals/x": ""})
	other := filepath.Join(base, "link")
	if err := link(filepath.Join(base, "in-originals"), other); err != nil {
		t.Skip(err)
	}
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in"), OutDir: other}, MoveOriginals: true}
	if _, _, err := Run(t.Context(), o, fakePDFA(false), Originals{}, nil); err == nil {
		t.Error("outputs were written to the folder for originals")
	}
}

func TestRunSmallerPDF(t *testing.T) { // FS-5
	open := func(_ context.Context, in string) (i pdf.Info, err error) {
		b, err := os.ReadFile(in)
		s := string(b)
		if strings.Contains(s, "PASSWORD") {
			return i, errors.New("needs a password")
		}
		i.Signed, i.Pages = strings.Contains(s, "SIGNED"), make([]pdf.Size, strings.Count(s, "p"))
		return i, err
	}
	tool := SmallerPDF{Opener: open, Compressor: func(_ context.Context, in, out string) error {
		b, err := os.ReadFile(in)
		if err == nil {
			err = os.WriteFile(out, bytes.Replace(b, []byte("LOSTp"), nil, 1), 0o600)
		}
		return err
	}}
	base := tree(t, map[string]string{"in/a.PDF": "ppp", "in/signed.pdf": "SIGNED p", "in/lost.pdf": "LOSTp p", "in/locked.pdf": "PASSWORD", "in/b-compressed.pdf": "p", "in/c.txt": ""})
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in")}, MoveOriginals: true}
	rows, p, err := Run(t.Context(), o, tool, Originals{}, nil)
	if err != nil || p.Moved != 1 || p.Kept != 1 || p.Failed != 2 || p.Skipped != 1 {
		t.Errorf("%+v %v", p, err)
	}
	r := rowsByPath(rows)
	eq(t, "lost page", r["lost.pdf"].Reason, "the written PDF failed its check: 1 pages instead of 2")
	eq(t, "signed", r["signed.pdf"].Reason, "the digital signature is lost")
	eq(t, "not smaller", r["a.PDF"].Warnings, []string{wellOptimized})
	eq(t, "files", list(t, base), []string{"in-originals/a.PDF", "in/a-compressed.pdf", "in/b-compressed.pdf", "in/c.txt", "in/locked.pdf", "in/lost.pdf",
		"in/signed-compressed.pdf", "in/signed.pdf"})
	o.MoveOriginals, o.DeleteOriginals = false, true
	if _, _, err := Run(t.Context(), o, tool, Originals{}, nil); err == nil {
		t.Error("a run that deletes was started")
	}
}
