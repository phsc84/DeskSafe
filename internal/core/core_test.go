package core

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/pdfa"
	"github.com/phsc84/desksafe/internal/rename"
)

const fivePages = "../pdf/testdata/five-pages.pdf"

func quiet(Progress) {}

func newCore(t *testing.T) (*Core, string) {
	t.Helper()
	dir := t.TempDir()
	c, err := New(dir, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, dir
}

func put(t *testing.T, path string, b []byte) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range im.Pix {
		im.Pix[i] = 200
	}
	im.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTempFolder(t *testing.T) { // DND-3
	root := t.TempDir()
	old, other := filepath.Join(root, tempPrefix+"old"), filepath.Join(root, "other")
	fresh := filepath.Join(root, tempPrefix+"fresh")
	for _, d := range []string{old, other, fresh} {
		os.Mkdir(d, 0o755)
	}
	past := time.Now().Add(-25 * time.Hour)
	os.Chtimes(old, past, past)
	os.Chtimes(other, past, past)
	c, err := New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if exists(old) || !exists(other) || !exists(fresh) || !exists(c.tempDir) {
		t.Error("only what was left over may go")
	}
	c.Close()
	if exists(c.tempDir) {
		t.Error("the temporary folder is still there")
	}
}

func TestPDFJobs(t *testing.T) {
	c, dir := newCore(t)
	ctx := context.Background()
	b, _ := os.ReadFile(fivePages)
	in := put(t, filepath.Join(dir, "in", "five.pdf"), b)
	f := c.OpenPDF(ctx, in)
	if len(f.Pages) != 5 || f.Error != "" || f.Size != int64(len(b)) || f.Name() != "five.pdf" {
		t.Fatalf("%+v", f)
	}
	if x := c.OpenPDF(ctx, put(t, filepath.Join(dir, "bad.pdf"), []byte("no"))); x.Error == "" {
		t.Error("a file that is no PDF has no error")
	}

	if err := c.Merge(ctx, []*PDF{f, f}, in, false); !errors.Is(err, ErrOverwrites) { // API-3
		t.Errorf("merge over an input: %v", err)
	}
	if err := c.Merge(ctx, []*PDF{f}, filepath.Join(dir, "in", "FIVE.PDF"), false); exists(filepath.Join(dir, "in", "FIVE.PDF")) && !errors.Is(err, ErrOverwrites) && os.PathSeparator == '\\' {
		t.Errorf("merge over an input, written in capitals: %v", err)
	}
	out := filepath.Join(dir, "merged.pdf")
	if err := c.Merge(ctx, []*PDF{f, f}, out, true); err != nil {
		t.Fatal(err)
	}
	if m := c.OpenPDF(ctx, out); len(m.Pages) != 10 {
		t.Errorf("merged: %d pages", len(m.Pages))
	}
	out = filepath.Join(dir, "two.pdf")
	if _, err := c.Rearrange(ctx, f, out, []pdf.PageEdit{{Page: 5}, {Page: 1, Rotate: 90}}); err != nil {
		t.Fatal(err)
	}
	if m := c.OpenPDF(ctx, out); len(m.Pages) != 2 || m.Pages[1].W < m.Pages[1].H == (m.Pages[0].W < m.Pages[0].H) {
		t.Errorf("rearranged: %v", m.Pages)
	}
	if Suggest(in, "edited") != filepath.Join(dir, "in", "five-edited.pdf") {
		t.Errorf("suggested %q", Suggest(in, "edited"))
	}
	r, err := c.Compress(ctx, f, filepath.Join(dir, "small.pdf"), pdf.Lossless, quiet)
	if err != nil || r.Before != f.Size || r.After == 0 {
		t.Errorf("%+v, %v", r, err)
	}

	// Several (CP-5): beside each, numbered when the name is taken; a broken one doesn't stop the others.
	broken := &PDF{File: newFile(filepath.Join(dir, "bad.pdf"))}
	var last Progress
	all, err := c.CompressAll(ctx, []*PDF{f, broken, f}, "", pdf.Lossless, func(p Progress) { last = p })
	if err != nil || all.Processed != 2 || all.Failed != 1 || last.Done != 3 || last.Total != 3 || all.First != filepath.Join(dir, "in", "five-compressed.pdf") {
		t.Errorf("%+v, %v, %+v", all, err, last)
	}
	if all.Rows[0].Output == all.Rows[2].Output || !exists(all.Rows[2].Path) || all.Rows[1].Error == "" {
		t.Errorf("%+v", all.Rows)
	}
}

func TestPictures(t *testing.T) {
	c, dir := newCore(t)
	a := OpenPicture(put(t, filepath.Join(dir, "src", "a.png"), testPNG(t, 40, 30)))
	missing := OpenPicture(filepath.Join(dir, "src", "missing.heic"))
	if a.Format != "PNG" || a.Width != 40 || a.Height != 30 || a.Error != "" || missing.Error == "" {
		t.Fatalf("%+v %+v", a, missing)
	}
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)
	b, err := c.Pictures(context.Background(), []*Picture{a, missing}, out, img.Options{Tool: img.Resize, Percent: 50}, quiet)
	if err != nil || b.Processed != 1 || b.Failed != 1 || b.Rows[0].Width != 20 || b.First != filepath.Join(out, "a-resized.png") || !exists(b.First) {
		t.Errorf("%+v, %v", b, err)
	}
	b, err = c.Pictures(context.Background(), []*Picture{a}, "", img.Options{Tool: img.Convert, Format: "jpeg", Quality: 80}, quiet)
	if err != nil || !exists(filepath.Join(dir, "src", "a.jpg")) {
		t.Errorf("beside: %+v, %v", b, err)
	}
	if _, err := c.Pictures(context.Background(), []*Picture{a}, "", img.Options{Tool: img.Resize, Percent: 100}, quiet); err == nil {
		t.Error("100 percent")
	}
	im, err := c.PictureThumb(context.Background(), a, false)
	if err != nil || im.Bounds().Dx() != 40 {
		t.Errorf("%v %v", im, err)
	}
	if _, err := c.PictureThumb(context.Background(), missing, false); err == nil {
		t.Error("a preview of a file that isn't there")
	}
	if !IsPicture("X.HEIC") || IsPicture("x.pdf") || !IsPDF("x.PDF") {
		t.Error("extensions")
	}
}

// fakePDFA stands in for Ghostscript: Convert copies the input, or waits for the cancel.
type fakePDFA struct{ started chan struct{} }

func (fakePDFA) Analyze(context.Context, string) (*pdfa.Analysis, error) {
	return &pdfa.Analysis{Version: "1.4", Pages: 5}, nil
}

func (p fakePDFA) Convert(ctx context.Context, in, out, _ string) (*pdfa.Result, error) {
	if p.started != nil {
		close(p.started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	b, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	return &pdfa.Result{Pages: 5}, os.WriteFile(out, b, 0o600)
}

func (fakePDFA) Recheck(context.Context, string, string, string) ([]string, error) { return nil, nil }

func TestArchive(t *testing.T) {
	c, dir := newCore(t)
	c.PDFA = fakePDFA{}
	f := c.OpenPDF(context.Background(), put(t, filepath.Join(dir, "a.pdf"), []byte("x")))
	out := filepath.Join(dir, "a-pdfa.pdf")
	if r, err := c.Archive(context.Background(), f, out); err != nil || r.Pages != 5 || r.After != 1 || !exists(out) {
		t.Errorf("%+v %v", r, err)
	}
	started := make(chan struct{})
	c.PDFA = fakePDFA{started}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	out = filepath.Join(dir, "b.pdf")
	if _, err := c.Archive(ctx, f, out); Message(err) != "Cancelled." || exists(out) {
		t.Errorf("cancelled: %v", err) // PA-8
	}
}

func TestFolder(t *testing.T) {
	c, dir := newCore(t)
	c.PDFA = fakePDFA{}
	var recycled []string
	noBin := false
	c.Originals = func() (folderrun.Originals, func()) {
		return folderrun.Originals{
			Recycle: func(p string) error { recycled = append(recycled, filepath.Base(p)); return os.Remove(p) },
			NoBin:   func(string) (string, bool) { return `\\NAS\Docs`, noBin }}, func() {}
	}
	root := filepath.Join(dir, "docs")
	for _, n := range []string{"a.pdf", "sub/b.pdf", "sub/b-pdfa.pdf", "c.txt"} {
		put(t, filepath.Join(root, n), []byte(n))
	}
	o := folderrun.Options{Root: root, Subfolders: true, SkipExisting: true}
	sc, err := c.ScanFolder(context.Background(), o, c.ArchiveTool(false), quiet)
	if err != nil || sc.Files != 1 || sc.Skipped["already converted"] != 1 {
		t.Fatalf("%+v %v", sc, err)
	}
	rows, p, err := c.RunFolder(context.Background(), folderrun.RunOptions{Options: o}, c.ArchiveTool(false), quiet)
	if err != nil || p.Converted != 1 || len(rows) != 3 || len(recycled) != 0 || !exists(filepath.Join(root, "a-pdfa.pdf")) || !exists(filepath.Join(root, "a.pdf")) {
		t.Fatalf("%+v %+v %v", rows, p, err)
	}
	csv := filepath.Join(dir, "report.csv")
	if err := WriteReport(csv, rows); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(csv); strings.Count(string(b), "\n") != 4 {
		t.Errorf("report %q", b)
	}
	// Permanent deletion needs both the missing bin and the confirmation (FR-12a).
	noBin = true
	os.Remove(filepath.Join(root, "a-pdfa.pdf"))
	del := folderrun.RunOptions{Options: o, DeleteOriginals: true}
	if _, p, _ = c.RunFolder(context.Background(), del, c.ArchiveTool(false), quiet); p.Kept != 1 || p.DeletedPermanently != 0 || len(recycled) != 0 {
		t.Errorf("not confirmed: %+v", p)
	}
	os.Remove(filepath.Join(root, "a-pdfa.pdf"))
	del.DeletePermanently = true
	if _, p, _ = c.RunFolder(context.Background(), del, c.ArchiveTool(false), quiet); p.DeletedPermanently != 1 {
		t.Errorf("confirmed: %+v", p)
	}
	if _, err := ConvertTool(img.Options{}, false); err == nil {
		t.Error("no format")
	}
}

func TestRename(t *testing.T) { // RN-1, RN-9
	dir := t.TempDir()
	photos := filepath.Join(dir, "photos")
	a := put(t, filepath.Join(photos, "a.jpg"), []byte("a"))
	b := put(t, filepath.Join(photos, "sub", "b.jpg"), []byte("b"))
	items, err := ListItems([]string{photos}, 100)
	if err != nil || len(items) != 4 || items[0].Inner || !items[0].Dir || !items[1].Inner || items[1].Modified.IsZero() {
		t.Fatalf("%+v %v", items, err)
	}
	if _, err := ListItems([]string{filepath.Join(dir, "missing")}, 100); err == nil {
		t.Error("a missing item")
	}
	if _, err := ListItems([]string{photos}, 1); err == nil {
		t.Error("too many items")
	}
	op := func(p, name string) rename.Op {
		return rename.Op{From: p, To: filepath.Join(filepath.Dir(p), name)}
	}
	put(t, filepath.Join(photos, "taken.jpg"), nil)
	if p := CheckNames([]rename.Op{op(a, "taken.jpg"), op(b, "CON.jpg")}); len(p) != 2 || !strings.Contains(p[a], "already exists") {
		t.Errorf("%v", p)
	}
	moves, failed := Rename([]rename.Op{op(photos, "pics"), op(a, "A1.jpg"), op(b, "b2.jpg")})
	if len(moves) != 3 || len(failed) != 0 {
		t.Fatalf("%v %v", moves, failed)
	}
	if got := moves.Of(b); got != filepath.Join(dir, "pics", "sub", "b2.jpg") || !exists(got) {
		t.Errorf("moved to %q", got)
	}
	if got := moves.Of(photos + "2"); got != photos+"2" {
		t.Errorf("another folder moved to %q", got)
	}
	// Undo: the new names back to the old ones (RN-10).
	back := []rename.Op{op(moves.Of(photos), "photos"), op(moves.Of(a), "a.jpg"), op(moves.Of(b), "b.jpg")}
	if moves, failed = Rename(back); len(moves) != 3 || len(failed) != 0 || !exists(a) || !exists(b) {
		t.Errorf("undo: %v %v", moves, failed)
	}

	// A swap and a shifted numbering: each list follows the file it has, not the name.
	in := func(name string) string { return filepath.Join(dir, "n", name) }
	for _, name := range []string{"x", "y", "1", "2"} {
		put(t, in(name), []byte(name))
	}
	moves, failed = Rename([]rename.Op{op(in("x"), "y"), op(in("y"), "x"), op(in("1"), "2"), op(in("2"), "3"), op(filepath.Join(dir, "n"), "m")})
	if len(failed) != 0 {
		t.Fatal(failed)
	}
	for _, name := range []string{"x", "y", "1", "2"} {
		if b, err := os.ReadFile(moves.Of(in(name))); string(b) != name {
			t.Errorf("%s is followed to %s, where %q is (%v)", name, moves.Of(in(name)), b, err)
		}
	}
}

func messyMP3() []byte {
	return slices.Concat(at.ID3Tag(3, 0, 64, at.ID3Frame(3, "TIT2", 0, at.Text(0, " Title "))), at.MP3Audio(10), at.ID3v1("Title", "", "", "", "", 0, 255))
}

func listed(t *testing.T, dir string, n int) []*Audio {
	t.Helper()
	files, err := ListAudio(context.Background(), []string{dir}, audio.MaxFiles, quiet)
	if err != nil || len(files) != n {
		t.Fatalf("%d files, %v", len(files), err)
	}
	slices.SortFunc(files, func(a, b *Audio) int { return strings.Compare(a.Name(), b.Name()) })
	return files
}

func merged(t *testing.T, path string) (*audiotag.File, *audiotag.Metadata) {
	t.Helper()
	af, err := readAudio(path)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := af.Merged()
	return af, m
}

func TestClean(t *testing.T) {
	c, dir := newCore(t)
	music, ctx := filepath.Join(dir, "music"), context.Background()
	a := put(t, filepath.Join(music, "a.mp3"), messyMP3())
	put(t, filepath.Join(music, "sub", "b.flac"), at.FLAC(at.FLACAudio(300), at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=Fine")}))
	put(t, filepath.Join(music, "broken.mp3"), []byte("not audio"))
	put(t, filepath.Join(music, "notes.txt"), []byte("x"))
	orig, _ := os.ReadFile(a)
	files := listed(t, music, 3)
	if f := files[0]; f.Format != "MP3" || !slices.Equal(f.Tags, []string{"ID3v2.3", "ID3v1"}) || files[2].Error == "" {
		t.Errorf("%+v %+v", f, files[2])
	}
	if _, err := ListAudio(ctx, []string{music}, 2, quiet); err == nil {
		t.Error("more files than allowed")
	}
	o := audio.DefaultCleanOptions(audio.DefaultTagOptions)
	r, err := c.PreviewClean(ctx, files, o, quiet)
	if err != nil || !r.Rows[0].Changed || r.Rows[1].Changed || r.Rows[2].Error == "" || !slices.Contains(r.Rows[0].Changes, `TITLE: " Title " → "Title"`) {
		t.Fatalf("%+v %v", r, err)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, orig) {
		t.Fatal("the preview wrote the file")
	}
	if r, err = c.Clean(ctx, files, o, false, quiet); err != nil || r.Changed != 1 || r.Failed != 1 || c.CanUndo(ToolClean) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if af, m := merged(t, a); !slices.Equal(af.Labels(), []string{"ID3v2.4"}) || m.First("TITLE") != "Title" {
		t.Errorf("%v %q", af.Labels(), m.First("TITLE"))
	}
	back, err := c.Undo(ctx, ToolClean, quiet)
	if now, _ := os.ReadFile(a); err != nil || len(back) != 1 || back[0].Err != nil || !bytes.Equal(now, orig) {
		t.Errorf("undo: %+v %v", back, err)
	}
	if _, err := c.Undo(ctx, ToolClean, quiet); err == nil {
		t.Error("undone twice")
	}
	// After a cancel, the files not reached have no result.
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if r, err = c.Clean(stop, files, o, false, quiet); !errors.Is(err, context.Canceled) || r.Rows[0].Done || r.Failed != 0 {
		t.Errorf("%+v %v", r, err)
	}
	if CheckTags(audio.TagOptions{ID3v2Version: 7}).ID3v2Version != 4 {
		t.Error("tag options aren't checked")
	}
}

func TestGain(t *testing.T) {
	c, dir := newCore(t)
	music, ctx := filepath.Join(dir, "music"), context.Background()
	sine := at.EncodeFLAC(at.Sine(44100, 2, 16, 2, -20), 2, 16, 44100, true)
	a := put(t, filepath.Join(music, "a.flac"), sine.File(at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=A")}))
	b := put(t, filepath.Join(music, "b.flac"), sine.File(at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "REPLAYGAIN_TRACK_GAIN=1.00 dB", "REPLAYGAIN_TRACK_PEAK=0.500000")}))
	put(t, filepath.Join(music, "silent.mp3"), bytes.Repeat(at.Frame(), 30))
	orig, _ := os.ReadFile(a)
	files := listed(t, music, 3)
	if files[1].Gain != "1.00 dB" || files[1].Peak != "0.500000" {
		t.Errorf("%+v", files[1])
	}
	r, err := c.Gain(ctx, files, audio.DefaultTagOptions, true, false, quiet)
	if err != nil || r.Changed != 1 || r.Failed != 1 || r.Rows[1].Note != "skipped: has ReplayGain" {
		t.Fatalf("%+v %v", r, err)
	}
	if g, err := strconv.ParseFloat(strings.TrimSuffix(r.Rows[0].Gain, " dB"), 64); err != nil || math.Abs(g-2) > 0.05 || OpenAudio(a).Gain != r.Rows[0].Gain {
		t.Errorf("%+v", r.Rows[0])
	}
	if _, err := c.Undo(ctx, ToolGain, quiet); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, orig) {
		t.Error("undo didn't restore the file")
	}
	r, err = c.RemoveGain(ctx, files[:2], audio.DefaultTagOptions, false, quiet)
	if err != nil || r.Changed != 1 || r.Rows[0].Note != "no ReplayGain" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, m := merged(t, b); m.Get("REPLAYGAIN_TRACK_GAIN") != nil {
		t.Error("the gain is still there")
	}
}

func TestEditTags(t *testing.T) {
	c, dir := newCore(t)
	music, ctx, tags := filepath.Join(dir, "music"), context.Background(), audio.DefaultTagOptions
	pic := testPNG(t, 12, 10)
	a := put(t, filepath.Join(music, "a.flac"), at.FLAC(at.FLACAudio(300), at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=A", "ARTIST=Band", "COMMENT=x")},
		at.Block{Type: audiotag.BlockPicture, Data: at.FLACPicture(4, "image/png", "back", pic)}))
	b := put(t, filepath.Join(music, "b.mp3"), append(at.ID3Tag(3, 0, 32, at.ID3Frame(3, "TIT2", 0, at.Text(0, "B"))), at.MP3Audio(20)...))
	orig, _ := os.ReadFile(a)
	files := listed(t, music, 2)
	ta, tb := ReadTags(a, tags), ReadTags(b, tags)
	if len(ta.Fields) != 3 || len(ta.Pictures) != 1 || ta.Pictures[0].Width != 12 || tb.ID3v2 != 3 || tb.ID3v1 {
		t.Fatalf("%+v %+v", ta, tb)
	}
	cover, err := OpenCover(put(t, filepath.Join(dir, "cover.png"), pic))
	if err != nil || cover.Info.Hash != ta.Pictures[0].Hash || cover.Info.MIME != "image/png" {
		t.Fatalf("%+v %v", cover, err)
	}
	if _, err := OpenCover(put(t, filepath.Join(dir, "x.png"), []byte("x"))); err == nil {
		t.Error("a cover that is no picture")
	}
	r, err := c.SaveTags(ctx, files, []audio.Edit{
		{Fields: []audio.FieldEdit{{Name: "TITLE", Values: []string{"New A"}}, {Name: "COMMENT"}}, Cover: cover.Picture},
		{Fields: []audio.FieldEdit{{Name: "ALBUM", Values: []string{"Album"}}}, Cover: cover.Picture}}, tags, false, quiet)
	if err != nil || r.Changed != 2 || c.CanUndo(ToolTags) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, m := merged(t, a); m.First("TITLE") != "New A" || m.Get("COMMENT") != nil || m.First("ARTIST") != "Band" || len(m.Pictures) != 2 || m.Pictures[0].Type != 3 {
		t.Errorf("%+v", m.Fields)
	}
	if af, m := merged(t, b); m.First("ALBUM") != "Album" || len(m.Pictures) != 1 || !slices.Equal(af.Labels(), []string{"ID3v2.3"}) {
		t.Errorf("%v %+v", af.Labels(), m.Fields)
	}
	p, err := TagPictureData(a, 0)
	if err != nil || !bytes.Equal(p.Data, pic) {
		t.Fatal(err)
	}
	if im, err := DecodePicture(p.Data); err != nil || im.Bounds().Dx() != 12 {
		t.Error(err)
	}
	if _, err := DecodePicture([]byte("x")); err == nil {
		t.Error("shown although it's no picture")
	}
	if s, ext, err := PictureName(a, p); err != nil || filepath.Base(s) != "a - Front cover.png" || ext != "png" {
		t.Errorf("%q %q %v", s, ext, err)
	}
	if _, err := TagPictureData(a, 5); err == nil {
		t.Error("a picture that isn't there")
	}
	if _, err := c.Undo(ctx, ToolTags, quiet); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, orig) {
		t.Error("undo didn't restore the file")
	}
}

func TestReadExport(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := ReadExport(put(t, filepath.Join(dir, "x.zip"), []byte("no export"))); err == nil {
		t.Error("read something that is no export")
	}
	msg, made, err := ReadExport("../protonpass/testdata/proton.zip") // PIN-2
	if err != nil || !strings.HasPrefix(string(msg), "-----BEGIN PGP MESSAGE-----") || !made.Equal(time.Date(2026, 10, 12, 12, 0, 0, 0, time.Local)) {
		t.Errorf("%.30q %v %v", msg, made, err)
	}
	if _, _, err := ReadExport(filepath.Join(dir, "none.zip")); err != errUnreadable {
		t.Error(err)
	}
}

// brokenPDF panics, as a parser may with a damaged file.
type brokenPDF struct{ pdfOps }

func (brokenPDF) Compress(context.Context, string, string, pdf.Level, func(int, int)) (pdf.CompressStats, error) {
	panic("index out of range")
}

func TestNothingStaysBeside(t *testing.T) { // API-4, DLG-2a
	c, dir := newCore(t)
	dir = filepath.Join(dir, "in")
	c.pdf = brokenPDF{}
	b, err := c.CompressAll(t.Context(), []*PDF{{File: File{Path: put(t, filepath.Join(dir, "a.pdf"), nil)}}}, "", 0, quiet)
	if err != nil || b.Failed != 1 || b.Rows[0].Error == "" {
		t.Errorf("%+v %v", b, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("%d files", len(left))
	}
}

func TestMessage(t *testing.T) {
	for err, want := range map[string]string{"übung.mp3 can't be read": "Übung.mp3 can't be read.", "no space": "No space.", "Done!": "Done!", "": ""} {
		if got := Message(errors.New(err)); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestStranded: an item that keeps its temporary name is followed to it (RN-9).
func TestStranded(t *testing.T) {
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		put(t, in(name), []byte(name))
	}
	moves, failed := Rename([]rename.Op{{From: in("a.txt"), To: in("b.txt")}, {From: in("b.txt"), To: in("c.txt")}})
	if len(failed) != 1 || !strings.Contains(failed[in("b.txt")], "b (renaming).txt") {
		t.Errorf("%q", failed)
	}
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if b, err := os.ReadFile(moves.Of(in(name))); string(b) != name {
			t.Errorf("%s is followed to %s, where %q is (%v)", name, moves.Of(in(name)), b, err)
		}
	}
}

// TestFileErrors: what is wrong with a file is said in words, without the names of temporary files (UI-5c).
func TestFileErrors(t *testing.T) {
	c, dir := newCore(t)
	gone := filepath.Join(dir, "gone.pdf")
	for _, got := range []string{c.OpenPDF(t.Context(), gone).Error, OpenPicture(gone).Error, Message(write(filepath.Join(dir, "no", "x.pdf"), nil, nil))} {
		if s := strings.ToLower(got); !strings.Contains(s, "no longer exists") && !strings.Contains(s, "can't be found") || strings.Contains(got, dir) {
			t.Errorf("%q", got)
		}
	}
}
