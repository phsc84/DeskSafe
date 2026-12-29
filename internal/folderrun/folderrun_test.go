package folderrun

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/fsutil"
	ht "github.com/phsc84/desksafe/internal/heif/heiftest"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdfa"
)

var old = time.Date(2021, 5, 4, 3, 2, 1, 0, time.UTC)

// tree makes files (content = path unless given) with an old time.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if content == "" {
			content = rel
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, old, old)
	}
	return root
}

// list returns all files below root, with slashes.
func list(t *testing.T, root string) []string {
	t.Helper()
	out := []string{}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", what, got, want)
	}
}

// fakePDFA copies PDFs; the content decides what the analysis finds.
func fakePDFA(also bool) PDFA {
	return PDFA{
		Also: also,
		Analyzer: func(_ context.Context, in string) (*pdfa.Analysis, error) {
			b, err := os.ReadFile(in)
			if err != nil {
				return nil, err
			}
			a := &pdfa.Analysis{}
			switch s := string(b); {
			case strings.Contains(s, "PASSWORD"):
				a.Blocking = []string{"This PDF needs a password to open. Remove the password first."}
			case strings.Contains(s, "ARCHIVED"):
				a.PDFA = &pdfa.Claim{Part: 2, Conformance: "B"}
			case strings.Contains(s, "SCRIPT"):
				a.Warnings = []string{"Scripts are removed."}
			case strings.Contains(s, "FORM"):
				a.Losses = []string{"form fields may no longer be editable"}
			}
			return a, nil
		},
		Converter: func(ctx context.Context, in, out, _ string) (*pdfa.Result, error) {
			b, _ := os.ReadFile(in)
			if bytes.Contains(b, []byte("BROKEN")) {
				return nil, errors.New("conversion failed (Ghostscript error): x")
			}
			r := &pdfa.Result{}
			if bytes.Contains(b, []byte("UNCHECKED")) {
				r.Failed = []string{"output intent"}
			}
			return r, os.WriteFile(out, append([]byte("PDFA "), b...), 0o600)
		},
		Rechecker: func(_ context.Context, in, _, _ string) ([]string, error) {
			b, err := os.ReadFile(in)
			if bytes.Contains(b, []byte("BROKEN")) {
				err = errors.New("conversion failed (Ghostscript error): x")
			}
			if bytes.Contains(b, []byte("UNCHECKED")) {
				return []string{"output intent"}, err
			}
			return nil, err
		},
	}
}

// bin records what is recycled and removes it, like the real one.
type bin struct {
	mu    sync.Mutex
	files []string
	fail  bool
	none  bool
}

func (b *bin) originals() Originals {
	return Originals{
		Recycle: func(p string) error {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.fail || b.none {
				return errors.New("no")
			}
			b.files = append(b.files, filepath.Base(p))
			return os.Remove(p)
		},
		NoBin: func(string) (string, bool) { return `\\NAS\Photos`, b.none },
	}
}

func rowsByPath(rows []Row) map[string]Row {
	m := map[string]Row{}
	for _, r := range rows {
		m[filepath.ToSlash(r.Path)] = r
	}
	return m
}

func TestScan(t *testing.T) { // FR-2 to FR-7
	root := tree(t, map[string]string{
		"a.pdf": "", "B.PDF": "", "note.txt": "", "._a.pdf": "", ".hidden/x.pdf": "",
		"sub/c.pdf": "", "sub/c-pdfa.pdf": "", "sub/deep/d.pdf": "", "out/e.pdf": "",
	})
	find := func(o Options) *Scan {
		o.Root = root
		f, err := Find(context.Background(), o, fakePDFA(false), nil)
		if err != nil {
			t.Fatal(err)
		}
		return Summarize(o, f, (&bin{none: true}).originals().NoBin)
	}
	s := find(Options{Subfolders: true, OutDir: filepath.Join(root, "out"), SkipExisting: true})
	if s.Files != 4 || s.Folders != 3 || s.Skipped["made by an earlier run"] != 1 {
		t.Errorf("output folder inside: %+v", s)
	}
	s = find(Options{Subfolders: true, SkipExisting: true})
	if s.Files != 4 || s.Folders != 3 || s.Skipped["already converted"] != 1 || s.Skipped["made by an earlier run"] != 1 {
		t.Errorf("beside: %+v", s)
	}
	eq(t, "drives", s.NoRecycleBin, []Drive{{`\\NAS\Photos`, 4}})
	if s = find(Options{SkipExisting: true}); s.Files != 2 || s.Folders != 1 {
		t.Errorf("without subfolders: %+v", s)
	}
	// The source folder chosen as output folder isn't excluded.
	if s = find(Options{Subfolders: true, OutDir: root}); s.Files != 5 || s.Skipped["made by an earlier run"] != 1 {
		t.Errorf("output = source: %+v", s)
	}
	if _, err := Find(context.Background(), Options{Root: filepath.Join(root, "missing")}, fakePDFA(false), nil); err == nil {
		t.Error("a missing folder was scanned")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Find(ctx, Options{Root: root}, fakePDFA(false), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled scan: %v", err)
	}
}

func TestScanLinks(t *testing.T) {
	root := tree(t, map[string]string{"a.pdf": ""})
	other := tree(t, map[string]string{"linked.pdf": ""})
	if err := link(other, filepath.Join(root, "junction")); err != nil {
		t.Skip(err)
	}
	f, err := Find(context.Background(), Options{Root: root, Subfolders: true}, fakePDFA(false), nil)
	if err != nil || len(f) != 1 {
		t.Errorf("%d files, %v; the link was followed", len(f), err)
	}
	// The chosen folder itself may be a link.
	f, err = Find(context.Background(), Options{Root: filepath.Join(root, "junction")}, fakePDFA(false), nil)
	if err != nil || len(f) != 1 {
		t.Errorf("link as root: %d files, %v", len(f), err)
	}
}

func TestScanLimit(t *testing.T) { // FR-5
	maxFiles = 2
	defer func() { maxFiles = MaxFiles }()
	root := tree(t, map[string]string{"a.pdf": "", "b.pdf": "", "c.txt": ""})
	if _, err := Find(context.Background(), Options{Root: root}, fakePDFA(false), nil); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	root = tree(t, map[string]string{"a.pdf": "", "b.pdf": "", "sub/c.pdf": ""})
	if _, err := Find(context.Background(), Options{Root: root, Subfolders: true}, fakePDFA(false), nil); !errors.Is(err, ErrTooMany) {
		t.Errorf("above the limit: %v", err)
	}
}

func TestRunPDFA(t *testing.T) { // FP-2 to FP-5, no deletion
	root := tree(t, map[string]string{
		"a.pdf": "SCRIPT", "sub/b.pdf": "", "locked.pdf": "PASSWORD", "done.pdf": "ARCHIVED", "bad.pdf": "BROKEN",
	})
	out := t.TempDir()
	var last Progress
	rows, p, err := Run(context.Background(), RunOptions{Options: Options{Root: root, Subfolders: true, OutDir: out, SkipExisting: true}},
		fakePDFA(false), (&bin{}).originals(), func(x Progress) { last = x })
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "outputs", list(t, out), []string{"a-pdfa.pdf", "sub/b-pdfa.pdf"})
	if len(list(t, root)) != 5 {
		t.Errorf("originals changed: %v", list(t, root))
	}
	r := rowsByPath(rows)
	eq(t, "a", r["a.pdf"].Warnings, []string{"Scripts are removed."})
	eq(t, "done", r["done.pdf"].Reason, "already PDF/A-2b")
	eq(t, "locked", r["locked.pdf"].Outcome, Skipped)
	eq(t, "bad", r["bad.pdf"].Outcome, Failed)
	if p.Done != 5 || p.Total != 5 || p.Converted != 2 || p.Skipped != 2 || p.Failed != 1 || last.Done != 5 {
		t.Errorf("progress %+v", p)
	}
	fi, _ := os.Stat(filepath.Join(out, "a-pdfa.pdf")) // FR-7a
	if !fi.ModTime().Equal(old) {
		t.Errorf("time %v, want %v", fi.ModTime(), old)
	}
	// A second run continues: nothing to do for the finished ones (FR-7).
	_, p, _ = Run(context.Background(), RunOptions{Options: Options{Root: root, Subfolders: true, OutDir: out, SkipExisting: true}},
		fakePDFA(false), (&bin{}).originals(), nil)
	if p.Converted != 0 || p.Skipped != 4 {
		t.Errorf("second run %+v", p)
	}
	// Without FR-7: new names.
	Run(context.Background(), RunOptions{Options: Options{Root: root, OutDir: out}}, fakePDFA(false), (&bin{}).originals(), nil)
	if _, err := os.Stat(filepath.Join(out, "a-pdfa (1).pdf")); err != nil {
		t.Error(err)
	}
}

func TestRunDelete(t *testing.T) { // FR-9 to FR-13, FP-3 to FP-5
	files := map[string]string{
		"a.pdf": "", "form.pdf": "FORM", "unchecked.pdf": "UNCHECKED", "bad.pdf": "BROKEN", "done.pdf": "ARCHIVED", "a.txt": "",
	}
	root := tree(t, files)
	b := &bin{}
	o := RunOptions{Options: Options{Root: root, SkipExisting: true}, DeleteOriginals: true}
	rows, p, err := Run(context.Background(), o, fakePDFA(false), b.originals(), nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "recycled", b.files, []string{"a.pdf"})
	eq(t, "files", list(t, root), []string{"a.pdf", "a.txt", "bad.pdf", "done.pdf", "form-pdfa.pdf", "form.pdf", "unchecked-pdfa.pdf", "unchecked.pdf"})
	if c, _ := os.ReadFile(filepath.Join(root, "a.pdf")); !bytes.HasPrefix(c, []byte("PDFA ")) {
		t.Error("a.pdf isn't the converted file")
	}
	r := rowsByPath(rows)
	eq(t, "a", []string{r["a.pdf"].Output, r["a.pdf"].Original}, []string{"a.pdf", Recycled})
	eq(t, "form", []string{r["form.pdf"].Original, r["form.pdf"].Reason}, []string{Kept, "form fields may no longer be editable"})
	eq(t, "unchecked", r["unchecked.pdf"].Reason, "the new file may not be valid PDF/A, a check failed: output intent")
	eq(t, "bad", []string{r["bad.pdf"].Outcome, r["bad.pdf"].Original}, []string{Failed, ""})
	if p.Recycled != 1 || p.Kept != 2 || p.DeletedPermanently != 0 {
		t.Errorf("%+v", p)
	}

	// The bin refuses the file: it stays, also with DeletePermanently.
	root = tree(t, map[string]string{"a.pdf": ""})
	o.Root, o.DeletePermanently = root, true
	rows, _, _ = Run(context.Background(), o, fakePDFA(false), (&bin{fail: true}).originals(), nil)
	eq(t, "refused", rows[0].Reason, "couldn't be moved to the Recycle Bin")
	eq(t, "refused files", list(t, root), []string{"a-pdfa.pdf", "a.pdf"})

	// A drive without a bin: only with the confirmation (FR-12a).
	root = tree(t, map[string]string{"a.pdf": ""})
	o.Root, o.DeletePermanently = root, false
	rows, _, _ = Run(context.Background(), o, fakePDFA(false), (&bin{none: true}).originals(), nil)
	eq(t, "not confirmed", []string{rows[0].Original, rows[0].Reason}, []string{Kept, "no Recycle Bin, not confirmed"})
	os.Remove(filepath.Join(root, "a-pdfa.pdf"))
	o.DeletePermanently = true
	rows, p, _ = Run(context.Background(), o, fakePDFA(false), (&bin{none: true}).originals(), nil)
	eq(t, "confirmed", rows[0].Original, Deleted)
	eq(t, "confirmed files", list(t, root), []string{"a.pdf"})
	if p.DeletedPermanently != 1 {
		t.Errorf("%+v", p)
	}
}

// TestChangedMeanwhile: a file saved during its conversion, on a file server that has no locks, isn't deleted.
func TestChangedMeanwhile(t *testing.T) {
	openHeld = os.Open
	t.Cleanup(func() { openHeld = fsutil.OpenHeld })
	root := tree(t, map[string]string{"a.pdf": ""})
	tool := fakePDFA(false)
	conv := tool.Converter
	tool.Converter = func(ctx context.Context, in, out, w string) (*pdfa.Result, error) {
		r, err := conv(ctx, in, out, w)
		os.WriteFile(in, []byte("a newer version"), 0o644)
		return r, err
	}
	rows, _, _ := Run(context.Background(), RunOptions{Options: Options{Root: root}, DeleteOriginals: true}, tool, (&bin{}).originals(), nil)
	eq(t, "reason", rows[0].Reason, "changed during the conversion")
	if b, _ := os.ReadFile(filepath.Join(root, "a.pdf")); string(b) != "a newer version" {
		t.Errorf("a.pdf = %q", b)
	}
}

func TestRunCancel(t *testing.T) { // FR-17
	root := tree(t, map[string]string{"a.pdf": "", "b.pdf": "", "c.pdf": ""})
	ctx, cancel := context.WithCancel(context.Background())
	tool := fakePDFA(false)
	conv := tool.Converter
	tool.Converter = func(c context.Context, in, out, w string) (*pdfa.Result, error) {
		if filepath.Base(in) == "b.pdf" {
			os.WriteFile(out, []byte("half"), 0o600)
			cancel()
			return nil, c.Err()
		}
		return conv(c, in, out, w)
	}
	b := &bin{}
	rows, p, err := Run(ctx, RunOptions{Options: Options{Root: root}, DeleteOriginals: true}, tool, b.originals(), nil)
	if !errors.Is(err, context.Canceled) || len(rows) != 1 || p.Converted != 1 {
		t.Errorf("%v, %d rows, %+v", err, len(rows), p)
	}
	eq(t, "files", list(t, root), []string{"a.pdf", "b.pdf", "c.pdf"}) // no temporary or half file
	eq(t, "recycled", b.files, []string{"a.pdf"})
}

// TestNothingStartsAfterCancel: handing out the next file and the cancel can
// happen at the same moment; the cancel wins.
func TestNothingStartsAfterCancel(t *testing.T) {
	root := tree(t, map[string]string{"a.pdf": "", "b.pdf": "", "c.pdf": ""})
	// On one processor, the worker cancels and asks for the next file before
	// the loop that hands files out runs again: then it has both to choose from.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	for range 60 {
		ctx, cancel := context.WithCancel(context.Background())
		started := 0 // one worker
		tool := fakePDFA(false)
		tool.Analyzer = func(context.Context, string) (*pdfa.Analysis, error) {
			started++
			cancel()
			return nil, context.Canceled
		}
		Run(ctx, RunOptions{Options: Options{Root: root}}, tool, (&bin{}).originals(), nil)
		if started != 1 {
			t.Fatalf("%d files started, want 1", started)
		}
	}
}

func TestFolderDisappears(t *testing.T) { // FR-20 "Failed"
	root := tree(t, map[string]string{"in/a.pdf": "", "in/b.pdf": ""})
	tool := fakePDFA(false)
	tool.Converter = func(context.Context, string, string, string) (*pdfa.Result, error) {
		os.RemoveAll(filepath.Join(root, "in"))
		return nil, errors.New("gone")
	}
	_, p, err := Run(context.Background(), RunOptions{Options: Options{Root: filepath.Join(root, "in")}}, tool, (&bin{}).originals(), nil)
	if !errors.Is(err, errUnreachable) || p.Failed != 1 {
		t.Errorf("%v %+v", err, p)
	}
}

// --- pictures -----------------------------------------------------------------

func picture(alpha uint8) image.Image {
	im := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+3] = uint8(i), alpha
	}
	return im
}

func encoded(t *testing.T, f func(*bytes.Buffer) error) string {
	t.Helper()
	var b bytes.Buffer
	if err := f(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRunImages(t *testing.T) { // FC-1 to FC-5
	tile, err := os.ReadFile("../heif/testdata/tile8.hevc")
	if err != nil {
		t.Fatal(err)
	}
	jpg := encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, picture(255), nil) })
	frame := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	root := tree(t, map[string]string{
		"IMG_1.HEIC":      string(ht.Photo(tile, 1, 1, 500, 400).Bytes()),
		"IMG_1.MOV":       "",
		"2023/IMG_2.heic": "not a picture",
		"photo.jpg":       jpg,
		"really-jpeg.png": jpg,
		"opaque.png":      encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, picture(255)) }),
		"alpha.png":       encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, picture(100)) }),
		"anim.gif": encoded(t, func(b *bytes.Buffer) error {
			return gif.EncodeAll(b, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 1}})
		}),
		"still.gif": encoded(t, func(b *bytes.Buffer) error { return gif.Encode(b, frame, nil) }),
	})
	jpegOpts := img.Options{Tool: img.Convert, Format: "jpeg", Quality: 90}

	heic := Images{Options: jpegOpts}
	f, _ := Find(context.Background(), Options{Root: root, Subfolders: true}, heic, nil)
	if len(f) != 2 {
		t.Errorf("HEIC only: %d files", len(f))
	}

	b := &bin{}
	rows, p, err := Run(context.Background(), RunOptions{Options: Options{Root: root, Subfolders: true, SkipExisting: true}, DeleteOriginals: true},
		Images{Options: jpegOpts, All: true}, b.originals(), nil)
	if err != nil {
		t.Fatal(err)
	}
	r := rowsByPath(rows)
	eq(t, "heic", []string{r["IMG_1.HEIC"].Output, r["IMG_1.HEIC"].Original}, []string{"IMG_1.jpg", Recycled})
	eq(t, "damaged", r["2023/IMG_2.heic"].Outcome, Failed)
	eq(t, "jpeg", r["photo.jpg"].Reason, "already JPEG")
	eq(t, "jpeg named png", r["really-jpeg.png"].Reason, "already JPEG")
	eq(t, "alpha", r["alpha.png"].Reason, "transparency is not kept")
	eq(t, "anim", r["anim.gif"].Reason, "only the first frame of the animation is converted")
	sort.Strings(b.files)
	eq(t, "recycled", b.files, []string{"IMG_1.HEIC", "opaque.png", "still.gif"})
	if p.Converted != 5 || p.Kept != 2 || p.Skipped != 2 || p.Failed != 1 {
		t.Errorf("%+v", p)
	}
	if _, err := os.Stat(filepath.Join(root, "IMG_1.MOV")); err != nil {
		t.Error("the Live Photo's video is gone") // FR-13
	}
}

func TestRunSmaller(t *testing.T) { // FS-1 to FS-3
	jpg := encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, picture(255), nil) })
	alpha := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, picture(100)) })
	files := map[string]string{"photo.jpg": jpg, "sub/alpha.png": alpha, "sub/opaque.png": encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, picture(255)) }),
		"really-jpeg.png": jpg, "bad.gif": "no", "a.mov": ""}
	for _, c := range []struct {
		o     img.Options
		done  string
		again int // left out by a later run; not bad.gif, nor (FS-4) a JPEG named .png whose output has another extension
		want  []string
	}{
		{img.Options{Tool: img.Resize, Format: "jpeg", Percent: 50}, "already resized", 3, []string{"photo-resized.jpg", "really-jpeg-resized.jpg", "sub/alpha-resized.png", "sub/opaque-resized.png"}},
		{img.Options{Tool: img.Compress, Format: "jpeg", Level: "light"}, "already compressed", 4, []string{"photo-compressed.jpg", "really-jpeg-compressed.jpg", "sub/alpha-compressed.png", "sub/opaque-compressed.jpg"}},
	} {
		root, out, tool := tree(t, files), t.TempDir(), Smaller{Options: c.o}
		o := RunOptions{Options: Options{Root: root, Subfolders: true, OutDir: out, SkipExisting: true}}
		rows, p, err := Run(t.Context(), o, tool, (&bin{}).originals(), nil)
		if err != nil || p.Converted != 4 || p.Failed != 1 || rowsByPath(rows)["bad.gif"].Outcome != Failed {
			t.Errorf("%+v %v", p, err)
		}
		eq(t, "outputs", list(t, out), c.want)
		if fi, _ := os.Stat(filepath.Join(out, filepath.FromSlash(c.want[0]))); !fi.ModTime().Equal(old) { // FR-7a
			t.Error("another time", fi.ModTime())
		}

		// Beside the originals, twice, with new names the second time: outputs are never taken for originals.
		o.OutDir, o.SkipExisting = "", false
		for range 2 {
			if _, p, _ = Run(t.Context(), o, tool, (&bin{}).originals(), nil); p.Converted != 4 {
				t.Errorf("an output was processed again: %+v", p)
			}
		}
		if n := len(list(t, root)); n != len(files)+8 {
			t.Error(n, "files", list(t, root))
		}
		o.SkipExisting = true
		f, err := Find(t.Context(), o.Options, tool, nil)
		s := Summarize(o.Options, f, (&bin{}).originals().NoBin)
		if err != nil || s.Files != len(files)-1-c.again || s.Skipped[c.done] != 8+c.again {
			t.Errorf("a later run: %+v %v", s, err)
		}

		// Nothing is ever deleted, even if a page asked for it.
		before := list(t, root)
		o.SkipExisting, o.DeleteOriginals, o.DeletePermanently = false, true, true
		b := &bin{}
		if _, _, err := Run(t.Context(), o, tool, b.originals(), nil); err == nil || len(b.files) != 0 {
			t.Error("a run that deletes was started", b.files)
		}
		eq(t, "files", list(t, root), before)
	}
	if _, p, _ := Run(t.Context(), RunOptions{Options: Options{Root: tree(t, files)}}, Smaller{Options: img.Options{Tool: img.Resize}}, Originals{}, nil); p.Converted != 0 || p.Failed != 3 {
		t.Errorf("ran without a percentage: %+v", p)
	}
}

func TestSmallerNames(t *testing.T) {
	tool := Smaller{Options: img.Options{Tool: img.Resize}}
	for _, n := range []string{"a.jpg", "-resized.jpg", "a-compressed.jpg", "resized.jpg"} {
		if s := tool.SkipName(n); s != "" {
			t.Error(n, s)
		}
	}
	for _, n := range []string{"a-resized.jpg", "a-RESIZED.PNG", "a-resized (12).jpg"} {
		if s := tool.SkipName(n); s != "already resized" {
			t.Error(n, s)
		}
	}
}

func TestReport(t *testing.T) { // FR-23
	var b bytes.Buffer
	err := WriteReport(&b, []Row{
		{Path: filepath.Join("2023", "a;b.pdf"), Output: "a;b-pdfa.pdf", Outcome: Converted, Reason: `say "x"`, Before: 10, After: 8, Original: Kept, Warnings: []string{"w1", "w2"}},
		{Path: "=1+1.pdf", Outcome: Skipped, Reason: "already PDF/A-2b", Before: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	want := "\xEF\xBB\xBFFile;Output;Outcome;Reason;Size before;Size after;Original;Warnings\r\n" +
		`"2023` + sep + `a;b.pdf";"2023` + sep + `a;b-pdfa.pdf";converted;"say ""x""";10;8;kept;w1 | w2` + "\r\n" +
		"'=1+1.pdf;;skipped;already PDF/A-2b;5;;–;\r\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestETA(t *testing.T) { // FR-15
	for _, c := range []struct {
		el          time.Duration
		done, total int
		want        int64
	}{{time.Second, 4, 100, 0}, {10 * time.Second, 1, 3, 20000}, {5 * time.Second, 5, 10, 5000}, {time.Minute, 0, 5, 0}} {
		if got := eta(c.el, c.done, c.total); got != c.want {
			t.Errorf("eta(%v, %d, %d) = %d, want %d", c.el, c.done, c.total, got, c.want)
		}
	}
}

func link(to, at string) error {
	if runtime.GOOS == "windows" {
		return junction(to, at)
	}
	return os.Symlink(to, at)
}

// panicTool has a bug that shows with one file.
type panicTool struct{ Images }

func (p panicTool) Convert(ctx context.Context, in, tmp string, verify bool) (Outcome, error) {
	if filepath.Base(in) == "b.heic" {
		panic("bug")
	}
	return Outcome{}, os.WriteFile(tmp, []byte("x"), 0o600)
}

// A panic while converting fails that file only, and leaves nothing behind.
func TestPanicFailsOneFile(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.heic", "b.heic", "c.heic"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("p"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rows, p, err := Run(t.Context(), RunOptions{Options: Options{Root: dir}}, panicTool{Images{Options: img.Options{Format: "jpeg"}}}, Originals{}, nil)
	if err != nil || len(rows) != 3 || p.Converted != 2 || p.Failed != 1 || rows[1].Outcome != Failed {
		t.Fatalf("%+v %+v %v", rows, p, err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".desksafe-*"))
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
