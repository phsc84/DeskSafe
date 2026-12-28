package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/rename"
)

// TestUndoAfterRename: Undo finds a file that Rename has given another name since (RN-9).
func TestUndoAfterRename(t *testing.T) {
	c, dir := newCore(t)
	music := filepath.Join(dir, "music")
	a := put(t, filepath.Join(music, "a.mp3"), messyMP3())
	if c.CanUndo(ToolClean) != 0 {
		t.Error("something to undo at the start")
	}
	if r, err := c.Clean(t.Context(), listed(t, music, 1), audio.DefaultCleanOptions(audio.DefaultTagOptions), false, quiet); err != nil || r.Changed != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	b := filepath.Join(music, "b.mp3")
	moves, failed := Rename([]rename.Op{{From: a, To: b}})
	if len(failed) != 0 {
		t.Fatal(failed)
	}
	c.Renamed(moves)
	back, err := c.Undo(t.Context(), ToolClean, quiet)
	if err != nil || len(back) != 1 || back[0].Err != nil || back[0].Path != b {
		t.Fatalf("%+v %v", back, err)
	}
	if now, _ := os.ReadFile(b); !bytes.Equal(now, messyMP3()) {
		t.Error("not restored")
	}
}

func TestNewUndo(t *testing.T) {
	c, _ := newCore(t)
	if c.newUndo(ToolTags, nil) == nil {
		t.Fatal("no Undo")
	}
	if c.newUndo(ToolTags, []*Audio{{metaSize: audio.UndoLimit}, {metaSize: 1}}) != nil || c.undo.m[ToolTags] != nil {
		t.Error("more than Undo may keep, or the last run's Undo is still there")
	}
	c.inUse.Close()
	os.RemoveAll(c.tempDir)
	put(t, c.tempDir, nil) // no folder can be made there
	if c.newUndo(ToolTags, nil) != nil {
		t.Error("an Undo without a place for its data")
	}
}

func TestListAudio(t *testing.T) {
	dir := t.TempDir()
	a := put(t, filepath.Join(dir, "a.mp3"), at.MP3Audio(3))
	b := put(t, filepath.Join(dir, "sub", "b.mp3"), at.MP3Audio(3))
	files, err := ListAudio(t.Context(), []string{a, filepath.Dir(b)}, 2, quiet)
	if err != nil || len(files) != 2 || files[0].Path != a || files[1].Path != b || files[1].Folder() != filepath.Dir(b) {
		t.Errorf("%+v %v", files, err)
	}
	if _, err := ListAudio(t.Context(), []string{a, b}, 1, quiet); err == nil || !strings.Contains(err.Error(), "Choose fewer") {
		t.Errorf("more files than allowed: %v", err)
	}
	if _, err := ListAudio(t.Context(), []string{filepath.Join(dir, "gone.mp3")}, 9, quiet); err == nil || err.Error() != "gone.mp3 can't be read." {
		t.Errorf("a file that is gone: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ListAudio(ctx, []string{dir}, 9, quiet); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestDescribeAudio(t *testing.T) {
	for err, want := range map[error]string{
		audiotag.ErrNotAudio:                            "Not an MP3 or FLAC file.",
		fmt.Errorf("%w: APE item", audiotag.ErrDamaged): "Damaged tags: APE item.",
		context.Canceled:                                "Cancelled.",
		audio.ErrReadOnly:                               "Read-only file.",
	} {
		if got := describeAudio(err); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	gone := filepath.Join(t.TempDir(), "gone.mp3")
	if f := OpenAudio(gone); f.Error == "" {
		t.Error("opened a file that is gone")
	}
	if x := ReadTags(gone, audio.DefaultTagOptions); x.Error == "" {
		t.Error("read the tags of a file that is gone")
	}
	if _, err := TagPictureData(gone, 0); err == nil {
		t.Error("read the picture of a file that is gone")
	}
	if o := CheckTags(audio.TagOptions{ID3v2Version: 3, Padding: audiotag.PadNone + 1}); o.ID3v2Version != 3 || o.Padding != audiotag.PadStandard {
		t.Errorf("%+v", o)
	}
	if o := CheckTags(audio.TagOptions{Padding: audiotag.PadNone}); o.Padding != audiotag.PadNone {
		t.Errorf("%+v", o)
	}
}

// TestUnchangedNotes: a row says why its file wasn't written.
func TestUnchangedNotes(t *testing.T) {
	c, dir := newCore(t)
	music := filepath.Join(dir, "music")
	put(t, filepath.Join(music, "a.flac"), at.EncodeFLAC(at.Sine(44100, 2, 16, 1, -20), 2, 16, 44100, false).File(at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=A")}))
	files := listed(t, music, 1)
	r, err := c.Gain(t.Context(), files, audio.DefaultTagOptions, false, false, quiet)
	if err != nil || r.Changed != 1 || r.Rows[0].Note != "no MD5 to check" || len(r.Rows[0].Changes) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = c.Gain(t.Context(), files, audio.DefaultTagOptions, false, false, quiet)
	if err != nil || r.Changed != 0 || !slices.Contains(r.Rows[0].Changes, "the file already had these values") {
		t.Errorf("again: %+v %v", r, err)
	}
	r, err = c.SaveTags(t.Context(), files, []audio.Edit{{Fields: []audio.FieldEdit{{Name: "TITLE", Values: []string{"A"}}}}}, audio.DefaultTagOptions, false, quiet)
	if err != nil || r.Changed != 0 || r.Rows[0].Note != "the file already had these tags" {
		t.Errorf("the same title: %+v %v", r, err)
	}
}

func TestCoverFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenCover(filepath.Join(dir, "gone.png")); err == nil {
		t.Error("a cover that isn't there")
	}
	big := put(t, filepath.Join(dir, "big.png"), nil)
	if err := os.Truncate(big, audio.MaxPicture+1); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenCover(big); err == nil || !strings.Contains(err.Error(), "16 MB") {
		t.Errorf("above the limit: %v", err)
	}
}

func TestPictureNames(t *testing.T) {
	var jpg, other bytes.Buffer
	im := image.NewGray(image.Rect(0, 0, 4, 4))
	if err := errors.Join(jpeg.Encode(&jpg, im, nil), gif.Encode(&other, im, nil)); err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(t.TempDir(), "My song.mp3")
	p := &audio.Picture{Type: 17, Data: jpg.Bytes()} // "a bright coloured fish" has no name here
	to, ext, err := PictureName(song, p)
	if err != nil || to != filepath.Join(filepath.Dir(song), "My song - Picture.jpg") || ext != "jpg" {
		t.Errorf("%q %q %v", to, ext, err)
	}
	if _, _, err := PictureName(song, &audio.Picture{Data: other.Bytes()}); err == nil {
		t.Error("a GIF can be saved")
	}
	if err := SavePicture(to, p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); !bytes.Equal(b, jpg.Bytes()) {
		t.Error("saved something else")
	}
}

func TestThumb(t *testing.T) {
	c, dir := newCore(t)
	b, err := os.ReadFile(fivePages)
	if err != nil {
		t.Fatal(err)
	}
	f := c.OpenPDF(t.Context(), put(t, filepath.Join(dir, "five.pdf"), b))
	im, err := c.Thumb(t.Context(), f, 1, false)
	if err != nil || im.Bounds().Empty() {
		t.Fatalf("%v", err)
	}
	c.Forget(f.ID)
	bad := c.OpenPDF(t.Context(), put(t, filepath.Join(dir, "bad.pdf"), nil))
	if _, err := c.Thumb(t.Context(), bad, 1, false); err == nil || err.Error() != bad.Error {
		t.Errorf("a file that can't be read: %v", err)
	}
	pic := OpenPicture(put(t, filepath.Join(dir, "a.png"), testPNG(t, 8, 8)))
	os.WriteFile(pic.Path, []byte("something else by now"), 0o644)
	if _, err := c.PictureThumb(t.Context(), pic, false); err == nil {
		t.Error("a preview of what is no picture any more")
	}
}

func TestExportWithoutZip(t *testing.T) {
	path := "../protonpass/testdata/umlaut.pgp"
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	msg, made, err := ReadExport(path)
	if err != nil || len(msg) == 0 || !made.Equal(fi.ModTime()) { // no date inside: the file's
		t.Errorf("%d bytes, %v, %v", len(msg), made, err)
	}
	if _, _, err := ReadExport(t.TempDir()); err == nil {
		t.Error("a folder")
	}
}

func TestScanProgress(t *testing.T) {
	c, dir := newCore(t)
	root := filepath.Join(dir, "docs")
	for i := range 101 {
		put(t, filepath.Join(root, fmt.Sprintf("%03d.pdf", i)), nil)
	}
	tool, err := ConvertTool(img.Options{Format: "jpeg", Quality: 80}, true)
	if err != nil {
		t.Fatal(err)
	}
	if sc, err := c.ScanFolder(t.Context(), folderrun.Options{Root: root}, tool, quiet); err != nil || sc.Files != 0 {
		t.Errorf("pictures in a folder of PDFs: %+v %v", sc, err)
	}
	var seen []int
	sc, err := c.ScanFolder(t.Context(), folderrun.Options{Root: root}, c.ArchiveTool(false), func(p Progress) { seen = append(seen, p.Done) })
	if err != nil || sc.Files != 101 || !slices.Equal(seen, []int{50, 100}) {
		t.Errorf("%+v %v, progress %v", sc, err, seen)
	}
	if _, err := c.ScanFolder(t.Context(), folderrun.Options{Root: filepath.Join(dir, "gone")}, tool, quiet); err == nil {
		t.Error("a folder that isn't there")
	}
}

func TestCompressPictures(t *testing.T) {
	c, dir := newCore(t)
	b, err := os.ReadFile("../pdf/testdata/photo.pdf")
	if err != nil {
		t.Fatal(err)
	}
	f := c.OpenPDF(t.Context(), put(t, filepath.Join(dir, "photo.pdf"), b))
	var last Progress
	out := filepath.Join(dir, "small.pdf")
	r, err := c.Compress(t.Context(), f, out, pdf.Strong, func(p Progress) { last = p })
	if err != nil || r.Rewritten == 0 || r.After >= r.Before || last.Done == 0 || last.Done != last.Total {
		t.Fatalf("%+v %v, progress %+v", r, err, last)
	}
	small := c.OpenPDF(t.Context(), out)
	all, err := c.CompressAll(t.Context(), []*PDF{small}, dir, pdf.Lossless, quiet)
	if err != nil || all.Processed != 1 || all.Rows[0].Note != "already well optimized" {
		t.Errorf("a second time: %+v %v", all, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if all, err = c.CompressAll(ctx, []*PDF{small}, dir, pdf.Lossless, quiet); !errors.Is(err, context.Canceled) || all.Rows[0].Done || all.Failed != 0 {
		t.Errorf("cancelled: %+v %v", all, err)
	}
}

func TestArchiveAll(t *testing.T) { // PU-3a
	c, dir := newCore(t)
	c.PDFA = fakePDFA{}
	var l []*PDF
	for _, n := range []string{"a/x.pdf", "b/x.pdf", "gone.pdf"} {
		l = append(l, &PDF{File: File{Path: put(t, filepath.Join(dir, n), []byte("x"))}})
	}
	os.Remove(l[2].Path)
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o700)
	b, err := c.ArchiveAll(t.Context(), l, out, quiet)
	if err != nil || b.Processed != 2 || b.Failed != 1 || !exists(filepath.Join(out, "x-pdfa.pdf")) || !exists(filepath.Join(out, "x-pdfa (1).pdf")) || !exists(l[0].Path) {
		t.Errorf("%+v %v", b, err)
	}
}

func TestCompressFolder(t *testing.T) { // FS-5, with the real thing
	c, dir := newCore(t)
	b, err := os.ReadFile("../pdf/testdata/photo.pdf")
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "in", "sub", "photo.pdf"), b)
	o := folderrun.RunOptions{Options: folderrun.Options{Root: filepath.Join(dir, "in"), Subfolders: true}, MoveOriginals: true}
	rows, p, err := c.RunFolder(t.Context(), o, c.CompressTool(pdf.Light), quiet)
	if err != nil || p.Moved != 1 || !exists(filepath.Join(dir, "in", "sub", "photo-compressed.pdf")) || !exists(filepath.Join(dir, "in-originals", "sub", "photo.pdf")) {
		t.Errorf("%+v %+v %v", rows, p, err)
	}
}

func TestAnalyze(t *testing.T) {
	c, dir := newCore(t)
	f := c.OpenPDF(t.Context(), put(t, filepath.Join(dir, "a.pdf"), []byte("x")))
	if a, err := c.Analyze(t.Context(), f); err != nil || len(a.Warnings) != 1 {
		t.Errorf("the real analysis of a damaged file (SPEC-pdfa AN-2): %+v %v", a, err)
	}
	c.PDFA = fakePDFA{}
	if a, err := c.Analyze(t.Context(), f); err != nil || a.Pages != 5 {
		t.Errorf("%+v %v", a, err)
	}
}

func TestItems(t *testing.T) {
	path := put(t, filepath.Join(t.TempDir(), "a.txt"), nil)
	items, err := ListItems([]string{path}, 0) // the limit is for what is inside folders
	if err != nil || len(items) != 1 || items[0].Name() != "a.txt" || items[0].Folder() != filepath.Dir(path) {
		t.Errorf("%+v %v", items, err)
	}
}
