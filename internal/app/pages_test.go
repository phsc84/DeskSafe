package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/pdfa"
	"github.com/phsc84/desksafe/internal/protonpass"
	"github.com/phsc84/desksafe/internal/rename"
)

func TestNavigation(t *testing.T) { // UI-2, UI-3
	w := start(t)
	if s := w.screen(); s.Title != "Home" || s.Focus != "search" {
		t.Error(s.Title, s.Focus)
	}
	w.press("Alt+3")
	if s := w.screen(); s.Title != "Compress PDFs" || s.Caption != "Compress" || s.Crumbs[1].Text != "PDF" || s.Nav != "compress" {
		t.Errorf("%+v", s)
	}
	w.press("Alt+8")
	w.press("Alt+Left")
	if w.a.cur != "compress" {
		t.Error("back:", w.a.cur)
	}
	if w.press("Back"); w.a.cur != "home" {
		t.Error("back:", w.a.cur)
	}
	w.press("Alt+1")
	if w.press("/"); w.a.cur != "home" || w.focus != "search" {
		t.Error("search:", w.a.cur, w.focus)
	}
	w.set("search", "gibt es nicht")
	if w.label("none", `No tool matches "gibt es nicht".`); len(w.screen().Blocks) != 2 {
		t.Error("cards without a match")
	}
	w.set("search", "bulk")
	f, _ := w.screen().FieldOf("search")
	if f.Enter(); w.a.cur != "rename" {
		t.Error("Enter opens the first match:", w.a.cur)
	}
	if w.press("Alt+0"); w.a.pages["home"].(*home).query != "" {
		t.Error("the search is still there")
	}
	headings := 0
	for _, n := range w.a.Nav() {
		if n.ID == "" {
			headings++
		}
	}
	if headings != 5 || len(w.a.Nav()) != 18 {
		t.Error(headings, len(w.a.Nav()))
	}
}

// Every button and field has its own access key; those that repeat, Undo and Redo, the ? of Rename, and the
// ones in Tag options and the panel of Edit tags have none (UI-3).
func TestAccessKeys(t *testing.T) {
	w := start(t)
	five, png, mp3 := w.pdf("a.pdf", "five-pages.pdf"), w.png("a.png", 8, 6), w.put("a.mp3", messy())
	free := regexp.MustCompile(`^(undo|redo|vars|examples|tag-.*|reveal.*|copy.*|drop-.*|new-field|add-field|cover-.*|first|total|number-.*|open-out|use-in|search|find)$`)
	check := func() {
		t.Helper()
		s := w.screen()
		seen := map[rune]string{}
		label := rune(0)
		for _, it := range view.ItemsOf(s.Blocks) {
			id, texts, own := "", []string{}, false
			switch it := it.(type) {
			case view.Label:
				if _, k := view.Plain(it.Text); k != 0 {
					label = k
					if seen[k] != "" {
						t.Errorf("%s: %q and %q have the key %c", s.Title, seen[k], it.Text, k)
					}
					seen[k] = it.Text
				}
				continue
			case view.Button:
				id, texts = it.ID, []string{it.Text}
				own = id != "undo" || strings.Contains(it.Text, "&")
			case view.Field:
				id, texts = it.ID, []string{it.Text}
				if it.Kind == view.Radio {
					texts = nil
					for _, o := range it.Options {
						texts = append(texts, o.Text)
					}
				}
			}
			for _, x := range texts {
				_, k := view.Plain(x)
				if k == 0 {
					if label == 0 && !(free.MatchString(id) && !own || free.MatchString(id) && id != "undo") {
						t.Errorf("%s: %s %q has no key", s.Title, id, x)
					}
					continue
				}
				if seen[k] != "" {
					t.Errorf("%s: %q and %q have the key %c", s.Title, seen[k], x, k)
				}
				seen[k] = x
			}
			label = 0
		}
	}
	for _, x := range w.a.tools {
		w.a.open(x.id)
		check()
		switch x.takes {
		case pdfs:
			w.drop(five)
		case pictures:
			w.drop(png)
		case music, anything:
			w.drop(mp3)
		}
		check()
		if _, ok := w.screen().FieldOf("view"); ok {
			w.set("view", "thumbs")
			check()
			w.set("view", "list")
		}
		if _, ok := w.screen().FieldOf("source"); ok {
			w.set("source", "folder")
			check()
			w.set("originals", move)
			check()
			w.set("source", "files")
		}
	}
}

func TestMerge(t *testing.T) { // MG-1 to MG-7
	w := start(t)
	a, b := w.pdf("a.pdf", "five-pages.pdf"), w.pdf("sub/b.pdf", "photo.pdf")
	w.a.open("merge")
	if w.enabled("run") || w.enabled("clear") || w.enabled("up") {
		t.Error("buttons of an empty list are enabled")
	}
	w.choosing("add", a, w.put("bad.pdf", []byte("no")))
	w.foot(view.Problem, "1 file couldn't be read and was skipped.")
	if !strings.HasPrefix(w.screen().Foot.Tip, "bad.pdf: ") {
		t.Error(w.screen().Foot.Tip)
	}
	if w.enabled("run") {
		t.Error("one file can be merged")
	}
	w.drop(b, a, w.put("x.txt", nil))
	w.rows(1, "a.pdf", "b.pdf", "a.pdf")
	w.pick(0)
	w.press("Alt+Down")
	w.rows(1, "b.pdf", "a.pdf", "a.pdf")
	if got := w.table("list").Selected; len(got) != 1 || got[0] != 1 {
		t.Error("the selection doesn't move along:", got)
	}
	w.press("Del")
	w.rows(1, "b.pdf", "a.pdf")
	w.press("Ctrl+Z")
	w.press("Ctrl+Z")
	w.rows(1, "a.pdf", "b.pdf", "a.pdf")
	w.press("Ctrl+Y")
	w.press("Ctrl+Shift+Z")
	w.rows(1, "b.pdf", "a.pdf")
	w.a.Closing()
	if w.closed || len(w.asked) != 1 || !strings.Contains(w.asked[0].Text, "The 2 files in the list of Merge") { // UI-10b
		t.Error("closing lost the list:", w.asked)
	}
	w.set("optimize", view.On)
	if w.options["merge"]["optimize"] != "true" { // AR-9
		t.Error(w.options)
	}
	out := filepath.Join(w.dir, "out.pdf")
	w.dlg.save = ""
	w.click("run")
	w.settle()
	if w.screen().Foot != nil || w.dlg.suggested != filepath.Join(w.dir, "sub", "merged.pdf") {
		t.Error("cancelled dialog:", w.screen().Foot, w.dlg.suggested)
	}
	w.saving("run", b)
	w.foot(view.Problem, "The PDFs couldn't be merged.", "original can't be overwritten") // API-3
	w.saving("run", out)
	w.foot(view.OK, "Merged 2 files into out.pdf")
	if !there(out) {
		t.Fatal("no output")
	}
	w.asked = nil
	if w.a.Closing(); !w.closed || len(w.asked) != 0 {
		t.Error("closing asks although everything is merged")
	}

	// UI-5a
	w.click("open-out")
	w.settle()
	w.click("reveal")
	w.settle()
	if strings.Join(w.dlg.opened, "|") != "open "+out+"|show "+out {
		t.Error(w.dlg.opened)
	}
	w.choose = "Edit pages"
	w.click("use-in")
	w.settle()
	if strings.Join(w.menu, ",") != "Edit pages,Compress,Archive (PDF/A)" || w.a.cur != "pages" || !strings.HasPrefix(w.labelText("file"), "out.pdf · ") {
		t.Error(w.menu, w.a.cur, w.labelText("file"))
	}
	w.a.open("merge")
	os.Remove(out)
	w.click("use-in")
	w.settle() // is the file there?
	w.foot(view.Problem, "The file isn't there any more.")

	w.drop(w.put("y.txt", nil))
	w.foot(view.Problem, "Only PDF files can be dropped here.")
	w.drop(w.dir)
	w.foot(view.Problem, "Folders can't be dropped here.")
}

func TestEditPages(t *testing.T) { // PG-1 to PG-9
	w := start(t)
	in := w.pdf("five.pdf", "five-pages.pdf")
	w.a.open("pages")
	if _, ok := view.BlockOf[view.Tiles](w.screen(), "tiles"); !ok || w.enabled("run") {
		t.Error("starts without thumbnails, or can save nothing")
	}
	w.choosing("open", in)
	w.set("view", "list")
	w.label("info", "5 of 5 pages · unchanged")
	w.pick(4)
	w.click("top")
	w.rows(1, "Page 5", "Page 1", "Page 2", "Page 3", "Page 4")
	w.click("right")
	if w.rows(2, "moved, rotated", "moved", "moved", "moved", "moved"); !w.enabled("reset") {
		t.Error("nothing to reset")
	}
	w.pick(1, 2)
	w.press("Del")
	w.label("info", "3 of 5 pages · 2 deleted · order changed · 1 rotated")
	w.pick(0, 1, 2)
	w.click("remove")
	w.foot(view.Problem, "At least one page must stay.") // PG-4
	w.set("view", "thumbs")
	tiles, _ := view.BlockOf[view.Tiles](w.screen(), "tiles")
	if x := tiles.Tile(0); x.Caption != "1 · p.5" || x.Badge != "moved, rotated" || x.Rotate != 90 || x.W == 0 || x.Name != "Page 5, at position 1, moved, rotated" { // VU-10
		t.Errorf("%+v", x)
	}
	tiles.Select([]int{0})
	tiles.Move(3)
	w.set("view", "list")
	w.rows(1, "Page 3", "Page 4", "Page 5")

	w.dlg.titles = nil
	w.click("open")
	if len(w.asked) != 1 || w.asked[0].Title != "Discard the changes to five.pdf?" || len(w.dlg.titles) != 0 { // UI-10b
		t.Error(w.asked, w.dlg.titles)
	}
	out := filepath.Join(w.dir, "edited.pdf")
	w.pick(0)
	w.saving("extract", filepath.Join(w.dir, "one.pdf"))
	w.foot(view.OK, "Saved one.pdf (1 page)")
	if filepath.Base(w.dlg.suggested) != "five-pages.pdf" { // PG-9
		t.Error(w.dlg.suggested)
	}
	if w.a.pages["pages"].(*editPages).unsaved() == "" {
		t.Error("saving a selection counts as saved")
	}
	w.saving("run", out)
	w.foot(view.OK, "Saved edited.pdf (3 pages)")
	if filepath.Base(w.dlg.suggested) != "five-edited.pdf" {
		t.Error(w.dlg.suggested)
	}
	f := w.a.core.OpenPDF(context.Background(), out)
	if len(f.Pages) != 3 {
		t.Errorf("%+v", f)
	}
	w.asked = nil
	w.drop(w.put("bad.pdf", []byte("no")))
	w.foot(view.Problem, "bad.pdf can't be read.") // PG-1
	if len(w.asked) != 0 || !strings.HasPrefix(w.labelText("file"), "five.pdf") {
		t.Error("a file that can't be read replaced the open one")
	}
	w.drop(w.pdf("signed.pdf", "signed.pdf"))
	if w.labelText("notes") != signedOne { // PG-6a
		t.Error(w.labelText("notes"))
	}
}

func TestLargeView(t *testing.T) { // VU-6
	w := start(t)
	w.a.open("resize")
	w.drop(w.png("a.png", 40, 20), w.png("b.png", 20, 40), w.put("c.png", []byte("no")))
	w.set("view", "thumbs")
	tiles, _ := view.BlockOf[view.Tiles](w.screen(), "tiles")
	if im, err := tiles.Load(0)(context.Background()); err != nil || im.Bounds().Dx() != 40 {
		t.Error(im, err)
	}
	if tiles.Tile(2).Error == "" {
		t.Error("an unreadable picture has no error")
	}
	tiles.Open(0)
	w.press("Right")
	if s := w.screen(); !strings.HasPrefix(s.Title, "b.png") || s.Key == "resize" || s.Drop != nil {
		t.Error(s.Title, s.Key)
	}
	pic, _ := view.BlockOf[view.Picture](w.screen(), "large")
	if im, err := pic.Load(context.Background()); err != nil || im.Bounds().Dy() != 40 {
		t.Error(im, err)
	}
	w.press("Right")
	if pic, _ = view.BlockOf[view.Picture](w.screen(), "large"); !strings.HasPrefix(pic.Text, "No preview") || w.enabled("large-next") {
		t.Errorf("%+v", pic)
	}
	w.press("Esc")
	if tiles, ok := view.BlockOf[view.Tiles](w.screen(), "tiles"); !ok || tiles.Selected[0] != 2 {
		t.Error("the tile that was large isn't selected")
	}
}

func TestCompress(t *testing.T) { // CP-1 to CP-6
	w := start(t, func(e *Env) { e.Options = map[string]map[string]string{"compress": {"level": "strong"}} })
	photo, five := w.pdf("photo.pdf", "photo.pdf"), w.pdf("five.pdf", "five-pages.pdf")
	w.a.open("compress")
	if f, _ := w.screen().FieldOf("level"); f.Value != "strong" { // AR-9
		t.Error(f.Value)
	}
	w.set("level", "medium")
	w.drop(photo)
	if _, ok := w.screen().FieldOf("out"); ok {
		t.Error("the output choice is there for one file (CP-3)")
	}
	w.saving("run", filepath.Join(w.dir, "small.pdf"))
	w.foot(view.OK, " → ", "of 1 image re-encoded")
	if filepath.Base(w.dlg.suggested) != "photo-compressed.pdf" || w.column(4)[0] == "" {
		t.Error(w.dlg.suggested, w.column(4))
	}
	w.drop(five, w.put("bad.pdf", []byte("no")))
	if w.column(4)[0] != "" {
		t.Error("old results stay")
	}
	w.click("run")
	w.settle()
	w.foot(view.OK, "2 compressed · ")
	if !there(filepath.Join(w.dir, "photo-compressed.pdf")) || !there(filepath.Join(w.dir, "five-compressed.pdf")) {
		t.Error("outputs are missing")
	}
	if _, ok := w.screen().ButtonOf("use-in"); ok {
		t.Error("several outputs can't be used in another tool")
	}
	w.set("out", "folder")
	if w.enabled("run") { // OUT-1
		t.Error("no folder is chosen")
	}
	w.choosing("choose-dir", filepath.Join(w.dir, "settings"))
	if !w.enabled("run") || w.labelText("dir") != filepath.Join(w.dir, "settings") {
		t.Error(w.labelText("dir"))
	}
	w.pick(0, 2)
	w.click("remove")
	w.rows(1, "five.pdf")
}

func TestPictures(t *testing.T) { // SPEC-images section 5
	w := start(t)
	a, b := w.png("a.png", 40, 20), w.png("b.png", 20, 40)
	w.a.open("resize")
	w.set("percent", "x")
	w.drop(a, b, w.put("c.jpg", []byte("no")))
	if w.enabled("run") || len(w.options["resize"]) != 0 {
		t.Error("an invalid percentage is taken")
	}
	w.set("percent", "75")
	w.label("after", "40×20 → 10×5") // RS-2
	if w.options["resize"]["percent"] != "75" {
		t.Error(w.options)
	}
	w.label("info", "2 pictures · "+size(w.a.pages["resize"].(*batchPage).files[0].file().Size+w.a.pages["resize"].(*batchPage).files[1].file().Size)+" · 1 can't be read")
	w.click("run")
	w.settle()
	w.foot(view.OK, "2 resized · ")
	l, _ := filepath.Glob(filepath.Join(w.dir, "*"))
	if len(l) != 5 {
		t.Error(l)
	}
	w.a.open("convert")
	w.drop(a)
	w.set("format", "png")
	if f, _ := w.screen().FieldOf("quality"); !f.Disabled { // CV-2
		t.Error("PNG has a quality")
	}
	w.set("format", "jpeg")
	w.click("run")
	w.settle()
	w.foot(view.OK, "1 converted · ")
	w.choose = "Compress"
	w.click("use-in")
	if w.settle(); w.a.cur != "imgcompress" {
		t.Error(w.menu, w.a.cur)
	}
	w.rows(1, "a.jpg")
	w.click("run")
	w.settle()
	w.foot(view.OK, "1 compressed · ")
}

func TestDropOnDashboard(t *testing.T) { // DB-4
	w := start(t)
	five := w.pdf("five.pdf", "five-pages.pdf")
	w.answer = func(q view.Question) int { return 1 }
	w.drop(five)
	if q := w.asked[0]; q.Title != "What do you want to do with five.pdf?" || strings.Join(q.Buttons, ",") != "Edit pages,Compress,Archive (PDF/A),Rename" || len(q.Notes) != 4 || w.a.cur != "compress" {
		t.Error(w.asked, w.a.cur)
	}
	w.settle()
	w.rows(1, "five.pdf")
}

type fakePDFA struct{ wait chan struct{} }

func (fakePDFA) Analyze(context.Context, string) (*pdfa.Analysis, error) {
	return &pdfa.Analysis{Version: "1.4", Pages: 5, Warnings: []string{"The file has attachments."}}, nil
}

func (p fakePDFA) Convert(ctx context.Context, in, out, _ string) (*pdfa.Result, error) {
	if p.wait != nil {
		select {
		case <-p.wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	b, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	return &pdfa.Result{Pages: 5}, os.WriteFile(out, b, 0o644)
}

func (fakePDFA) Recheck(context.Context, string, string, string) ([]string, error) { return nil, nil }

func TestArchiveAndCancel(t *testing.T) { // SPEC-pdfa PU-1 to PU-7
	w := start(t)
	w.a.core.PDFA = fakePDFA{}
	in := w.pdf("five.pdf", "five-pages.pdf")
	w.a.open("pdfa")
	w.click("hide")
	w.drop(in)
	w.label("about", "PDF 1.4 · not PDF/A")
	out := filepath.Join(w.dir, "five-pdfa.pdf")
	w.saving("run", out)
	w.foot(view.OK, "5 pages", "PDF/A-2b · basic checks passed")

	w.a.core.PDFA = fakePDFA{make(chan struct{})}
	out = filepath.Join(w.dir, "again.pdf")
	w.dlg.save = out
	w.click("run")
	w.until("the job", func() bool { return w.a.job != nil })
	if s := w.screen(); !s.Busy || s.Foot.Buttons != nil { // API-1, UI-5b
		t.Error("not busy, or Cancel is there at once")
	}
	w.until("Cancel", func() bool { return w.enabled("cancel") })
	w.a.open("merge")
	if !w.screen().Busy || w.screen().Foot != nil {
		t.Error("another page isn't busy, or has the result line of the job")
	}
	w.a.drop([]string{in}) // refused
	w.a.open("pdfa")
	w.press("Esc")
	w.settle()
	if w.foot(view.Problem, "Cancelled. Nothing was written."); there(out) {
		t.Error("a cancelled job has written its output")
	}

	// Closing stops the job first (AR-5).
	w.click("run")
	w.until("the job", func() bool { return w.a.job != nil })
	w.a.Closing()
	if w.closed || len(w.asked) != 0 {
		t.Error("closed over the job, or asked", w.asked)
	}
	w.until("the end", func() bool { return w.closed })
}

func TestFolderRun(t *testing.T) { // SPEC-folders
	w := start(t)
	in := filepath.Join(w.dir, "in")
	w.png("in/a.png", 8, 6)
	w.png("in/sub/b.png", 8, 6)
	w.put("in/bad.png", []byte("no"))
	var recycled atomic.Int32 // the files are converted side by side
	w.a.core.Originals = func() (folderrun.Originals, func()) {
		return folderrun.Originals{Recycle: func(p string) error { recycled.Add(1); return os.Remove(p) }, NoBin: func(string) (string, bool) { return "", false }}, func() {}
	}
	w.a.open("convert")
	w.drop(in) // DND-1: a folder switches to folder mode
	if f, _ := w.screen().FieldOf("source"); f.Value != "folder" || w.labelText("root") != in {
		t.Error(f.Value, w.labelText("root"))
	}
	scanned := func() bool { return w.a.pages["convert"].(*batchPage).folder.scan != nil }
	w.until("the scan", scanned)
	if w.label("info", "Nothing to convert"); w.enabled("run") {
		t.Error("can convert nothing")
	}
	w.set("filter", "all")
	w.until("the scan", scanned)
	if !strings.HasPrefix(w.labelText("info"), "3 files in 2 folders · ") {
		t.Error(w.labelText("info"))
	}
	w.set("subs", "")
	w.set("subs", view.On) // a newer scan replaces the older one
	w.until("the scan", scanned)

	w.set("originals", away)
	w.click("run")
	if s := w.screen(); s.Title != "Delete originals after the conversion?" || s.Focus != "back" { // FR-12
		t.Error(s.Title, s.Focus)
	}
	w.press("Esc")
	w.click("run")
	w.click("go")
	if s := w.screen(); !s.Busy || s.Title != "Converting pictures" || s.Caption != "0 %" {
		t.Error(s.Busy, s.Title, s.Caption)
	}
	w.settle()
	if s := w.screen(); s.Title != "Done with problems" || recycled.Load() != 2 {
		t.Error(s.Title, recycled.Load())
	}
	l := w.table("results")
	if l.Count != 3 || l.Row(1).Cells[0].Text != "Converted" || l.Row(1).Cells[1].Text != "a.png" || !strings.Contains(l.Row(1).Cells[2].Text, " → ") || l.Row(0).Cells[0].Text != "Failed" || l.Row(0).Cells[1].Text != "bad.png" {
		t.Error(l.Count, l.Row(0))
	}
	w.label("details", "Select a file to read its details in full.")
	l.Select([]int{1})
	if b, _ := view.BlockOf[view.Text](w.screen(), "details"); !strings.HasPrefix(b.Text, "a.png\nConverted: ") { // SF-131
		t.Error(b.Text)
	}
	w.saving("report", filepath.Join(w.dir, "report.csv"))
	w.until("the report", func() bool { return w.screen().Foot != nil })
	if w.foot(view.OK, "Saved report.csv"); !regexp.MustCompile(`Documents.DeskSafe-convert-\d{4}-\d\d-\d\d-\d{4}\.csv$`).MatchString(w.dlg.suggested) { // FR-23
		t.Error(w.dlg.suggested)
	}
	w.click("close")
	w.foot(view.OK, "Done with problems: 2 converted · 0 skipped · 1 failed")
	w.until("the scan", scanned)
	if f, _ := w.screen().FieldOf("originals"); f.Value != stay { // FR-8
		t.Error("Delete originals stays on after a run")
	}
	if !there(filepath.Join(in, "a.jpg")) || there(filepath.Join(in, "a.png")) {
		t.Error("not converted, or the original is still there")
	}

	// Without a Recycle Bin (FR-12a).
	m := w.a.pages["convert"].(*batchPage).folder
	w.set("originals", away)
	m.scan.NoRecycleBin = []folderrun.Drive{{Drive: `\\NAS\x`, Files: 1}}
	w.click("run")
	w.click("go")
	if s := w.screen(); s.Title != "Delete permanently?" || s.Focus != "keep" || w.enabled("delete-now") {
		t.Error(s.Title, s.Focus)
	}
	if w.set("understood", view.On); !w.enabled("delete-now") {
		t.Error("can't go on")
	}
	w.press("Esc")
	w.press("Esc")
	w.set("source", "files")
	w.rows(1)
}

func TestFolderOfSmaller(t *testing.T) { // SPEC-folders 7.3
	w := start(t)
	in := filepath.Join(w.dir, "in")
	w.png("in/a.png", 8, 6)
	w.png("in/sub/b.png", 8, 6)
	for _, c := range []struct{ id, title, done, out string }{
		{"resize", "Resizing pictures", "resized", "a-resized.png"}, {"imgcompress", "Compressing pictures", "compressed", "a-compressed.jpg"}} {
		w.a.open(c.id)
		w.drop(in)
		scanned := func() bool { return w.a.pages[c.id].(*batchPage).folder.scan != nil }
		w.until("the scan", scanned)
		if f, _ := w.screen().FieldOf("originals"); len(f.Options) != 2 || f.Value != stay { // FS-3
			t.Error("offers to delete originals", f)
		}
		if _, ok := w.screen().FieldOf("filter"); ok {
			t.Error("offers HEIC only")
		}
		if c.id == "resize" {
			if w.set("percent", "0"); w.enabled("run") {
				t.Error("runs without a valid percentage")
			}
			w.set("percent", "50")
		}
		w.click("run")
		if s := w.screen(); s.Title != c.title {
			t.Error(s.Title)
		}
		w.settle()
		if w.screen().Title != "Done" || !there(filepath.Join(in, c.out)) || !there(filepath.Join(in, "a.png")) {
			t.Error(w.screen().Title, "no output, or no original")
		}
		w.click("close")
		w.foot(view.OK, c.done)
		w.until("the scan", scanned)
		if got := w.labelText("info"); !strings.Contains(got, "already "+c.done) {
			t.Error(got)
		}
	}
}

func TestMoveOriginals(t *testing.T) { // SPEC-folders 4.1
	w := start(t)
	in := filepath.Join(w.dir, "in")
	w.pdf("in/sub/photo.pdf", "photo.pdf")
	w.a.open("compress")
	w.drop(in)
	m := w.a.pages["compress"].(*batchPage).folder
	scanned := func() bool { return m.scan != nil }
	w.until("the scan", scanned)
	w.label("to", in+"-originals") // before it is chosen, too
	w.set("originals", move)
	w.label("to", in+"-originals")
	if b, _ := w.screen().ButtonOf("run"); b.Text != "Co&mpress and move originals" {
		t.Error(b.Text)
	}
	w.set("level", "light")
	w.click("run") // without a question
	w.settle()
	if s := w.screen(); s.Title != "Done" || !there(filepath.Join(in+"-originals", "sub", "photo.pdf")) || !there(filepath.Join(in, "sub", "photo-compressed.pdf")) {
		t.Error(s.Title, m.rows)
	}
	if got := lines(m.totals()); !strings.Contains(got, "Originals: 1 moved to "+in+"-originals · 0 kept") {
		t.Error(got)
	}
	w.click("close")
	w.until("the scan", scanned)
	keeps := func() {
		t.Helper()
		if f, _ := w.screen().FieldOf("originals"); f.Value != move { // FR-8
			t.Error("doesn't move any more", f.Value)
		}
	}
	keeps()
	w.a.open("merge")
	w.a.open("compress")
	keeps()

	// Another folder can be chosen at any time, which means moving; a cancel changes nothing.
	w.pdf("in/second.pdf", "photo.pdf")
	m.rescan()
	w.until("the scan", scanned)
	other := filepath.Join(w.dir, "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	w.set("originals", stay)
	w.dlg.paths = nil
	w.click("choose-originals")
	w.settle()
	if m.originals != stay || m.moveTo != "" {
		t.Error("a cancel chose something", m.originals, m.moveTo)
	}
	w.dlg.paths = []string{other}
	w.click("choose-originals")
	w.settle()
	keeps()
	w.label("to", other)
	w.click("run")
	w.settle()
	if got := lines(m.totals()); !strings.Contains(got, "Originals: 1 moved to "+other+" · 0 kept") || !there(filepath.Join(other, "second.pdf")) {
		t.Error(got)
	}
	w.click("close")
	w.until("the scan", scanned)
	keeps()
	w.label("to", other)
	m.moveTo = ""
	m.root = filepath.VolumeName(w.dir) + string(filepath.Separator) // FM-2; not scanned
	w.set("originals", move)
	if w.enabled("run") || !strings.HasPrefix(w.labelText("info"), "The originals of a whole drive") {
		t.Error(w.labelText("info"))
	}
}

func TestArchiveList(t *testing.T) { // PU-1 to PU-3a
	w := start(t)
	w.a.core.PDFA = fakePDFA{}
	a, b := w.pdf("a.pdf", "five-pages.pdf"), w.pdf("b.pdf", "photo.pdf")
	w.a.open("pdfa")
	w.drop(a, b)
	w.rows(1, "a.pdf", "b.pdf")
	w.label("about", "Select a file to see what the conversion changes in it.")
	w.pick(1)
	w.label("about", "b.pdf · PDF 1.4 · not PDF/A")
	w.label("notes", "The file has attachments.")
	if got := w.column(4); got[0] != "1" {
		t.Error(got)
	}
	w.click("run")
	w.settle()
	w.foot(view.OK, "2 converted · ")
	if !there(filepath.Join(w.dir, "a-pdfa.pdf")) || !there(filepath.Join(w.dir, "b-pdfa.pdf")) {
		t.Error("outputs are missing")
	}
	w.click("remove") // a chosen file can be taken back
	w.rows(1, "a.pdf")
	w.click("clear")
	if w.rows(1); w.enabled("run") {
		t.Error("can convert nothing")
	}
	w.label("about", "")
}

func TestClosePDF(t *testing.T) { // PG-1a
	w := start(t)
	w.a.open("pages")
	if w.enabled("close") {
		t.Error("nothing can be closed")
	}
	w.choosing("open", w.pdf("five.pdf", "five-pages.pdf"))
	w.click("reverse")
	w.click("close") // the question is cancelled
	if len(w.asked) != 1 || w.a.pages["pages"].(*editPages).file == nil {
		t.Error("changes are gone without a question", w.asked)
	}
	w.answer = func(view.Question) int { return 0 }
	w.click("close")
	p := w.a.pages["pages"].(*editPages)
	if p.file != nil || len(p.list) != 0 || p.unsaved() != "" || w.enabled("run") || w.enabled("undo") || w.enabled("reset") || w.enabled("close") {
		t.Error("the page isn't empty")
	}
	w.choosing("open", w.pdf("two.pdf", "photo.pdf"))
	if p.file == nil || p.file.Name() != "two.pdf" {
		t.Error("can't open another one")
	}
}

func TestRenamePage(t *testing.T) { // 6.4
	w := start(t)
	a := w.pdf("in/IMG 1.pdf", "five-pages.pdf")
	w.pdf("in/sub/IMG 2.pdf", "photo.pdf")
	w.a.open("merge")
	w.drop(a)
	w.a.open("rename")
	w.drop(filepath.Join(w.dir, "in"))
	w.label("info", "4 items · 0 to rename")
	w.drop(a) // listed already
	w.label("info", "4 items · 0 to rename")
	w.set("search", "(")
	if !strings.HasPrefix(w.labelText("info"), "4 items") {
		t.Error("a parenthesis is an expression without the option")
	}
	w.set("regex", view.On)
	if !strings.HasPrefix(w.labelText("info"), "Search: ") || w.enabled("run") { // RN-8
		t.Error(w.labelText("info"))
	}
	w.set("search", `^IMG (\d)$|^sub$`)
	w.set("replace", "Photo $1")
	w.label("info", "4 items · 3 to rename · 1 problem") // "Photo " ends with a space
	w.set("only", view.On)
	if len(w.column(0)) != 3 || w.enabled("run") {
		t.Error(w.column(1))
	}
	w.set("search", `^IMG (\d)$`)
	w.label("info", "4 items · 2 to rename")
	w.click("run")
	w.settle()
	w.foot(view.OK, "Renamed 2 items")
	if !there(filepath.Join(w.dir, "in", "Photo 1.pdf")) || !there(filepath.Join(w.dir, "in", "sub", "Photo 2.pdf")) {
		t.Error("not renamed")
	}
	w.a.open("merge")
	w.rows(1, "Photo 1.pdf") // the other pages follow
	w.a.open("rename")

	// Folder and content at once, and both back.
	w.set("search", "^(sub|Photo 2)$")
	w.set("replace", "new $1")
	w.click("run")
	w.settle()
	if !there(filepath.Join(w.dir, "in", "new sub", "new Photo 2.pdf")) {
		t.Error("not renamed")
	}
	w.click("undo") // RN-10
	w.settle()
	w.foot(view.OK, "Restored the names of 2 items")
	if !there(filepath.Join(w.dir, "in", "sub", "Photo 2.pdf")) || w.enabled("undo") {
		t.Error("not undone")
	}

	// What is wrong on disk is found before anything changes (RN-9).
	w.put("in/taken.pdf", nil)
	w.set("search", "^Photo 1$")
	w.set("replace", "taken")
	w.click("run")
	w.settle()
	w.foot(view.Problem, "Nothing was renamed")
	if w.enabled("run") || !there(filepath.Join(w.dir, "in", "Photo 1.pdf")) || w.table("list").Row(0).Cells[1].Tone != view.Problem {
		t.Error("the row doesn't say why")
	}
	w.set("search", "")
	w.set("only", "")
	w.pick(0, 1)
	w.press("Del")
	if len(w.column(0)) != 2 {
		t.Error(w.column(0))
	}
	w.click("vars")
	if _, ok := view.BlockOf[view.Facts](w.screen(), "variables"); !ok {
		t.Error("no list of variables")
	}
}

func TestRenameSorted(t *testing.T) { // RN-7a
	w := start(t)
	var paths []string
	for _, n := range []string{"in/b/Photo 10.jpg", "in/b/Älpler.jpg", "in/a/photo 2.jpg", "in/c/Zoo.jpg"} {
		paths = append(paths, w.put(n, nil))
	}
	w.a.open("rename")
	w.drop(paths...)
	w.rows(0, "Photo 10.jpg", "Älpler.jpg", "photo 2.jpg", "Zoo.jpg") // as added
	w.pick(1)
	sort := func(col int) { w.table("list").Sort(col) }
	chosen := func(where string) {
		t.Helper()
		if l := w.table("list"); len(l.Selected) != 1 || l.Row(l.Selected[0]).Cells[0].Text != "Älpler.jpg" {
			t.Errorf("%s: selected %v", where, l.Selected)
		}
	}
	sort(colName)
	w.rows(0, "Älpler.jpg", "photo 2.jpg", "Photo 10.jpg", "Zoo.jpg")
	chosen("by name")
	sort(colName)
	w.rows(0, "Zoo.jpg", "Photo 10.jpg", "photo 2.jpg", "Älpler.jpg")
	chosen("reversed")

	// Counters follow the order by name or folder; by new name, only the rows move.
	sort(colFolder)
	w.rows(0, "photo 2.jpg", "Älpler.jpg", "Photo 10.jpg", "Zoo.jpg")
	w.set("enumerate", view.On)
	w.set("search", "photo")
	w.set("replace", "Holiday ${start=1}")
	w.rows(1, "Holiday 1 2.jpg", "", "Holiday 2 10.jpg", "")
	sort(colNewName)
	w.rows(1, "Holiday 1 2.jpg", "Holiday 2 10.jpg", "", "")
	sort(colNewName)
	w.rows(1, "Holiday 2 10.jpg", "Holiday 1 2.jpg", "", "") // what stays as it is comes last either way
	chosen("by new name")
	if l := w.table("list"); l.SortCol != colNewName || !l.Desc {
		t.Error("the header doesn't show it")
	}

	// What comes later is sorted in, and so are new names after a rename.
	sort(colName)
	w.drop(w.put("in/c/Mole.jpg", nil))
	w.rows(0, "Älpler.jpg", "Mole.jpg", "photo 2.jpg", "Photo 10.jpg", "Zoo.jpg")
	w.click("run")
	w.settle()
	w.foot(view.OK, "Renamed 2 items")
	w.rows(0, "Älpler.jpg", "Holiday 1 2.jpg", "Holiday 2 10.jpg", "Mole.jpg", "Zoo.jpg")
	w.click("undo")
	w.settle()
	w.rows(0, "Älpler.jpg", "Mole.jpg", "photo 2.jpg", "Photo 10.jpg", "Zoo.jpg")
	w.click("clear")
	if w.table("list").SortCol != -1 {
		t.Error("an empty list is sorted")
	}
}

// Compress for pictures starts with Light, unless another level was used last (IC-1, AR-9).
func TestPictureLevel(t *testing.T) {
	for last, want := range map[string]string{"": "light", "strong": "strong"} {
		w := start(t, func(e *Env) { e.Options = map[string]map[string]string{"imgcompress": {"level": last}} })
		w.a.open("imgcompress")
		if f, _ := w.screen().FieldOf("level"); f.Value != want {
			t.Errorf("%q used last: %q, want %q", last, f.Value, want)
		}
	}
}

// The examples of regular expressions do what they say (RN-4).
func TestExpressions(t *testing.T) {
	for what, names := range map[string][2]string{
		"remove IMG_ at start":  {"IMG_0001.jpg", "0001.jpg"},
		"remove (1) at the end": {"Scan (1).pdf", "Scan.pdf"},
		"date as 27.12.2026":    {"Bill 2026-12-27.pdf", "Bill 27.12.2026.pdf"},
		"swap Artist - Title":   {"Artist - Title.mp3", "Title - Artist.mp3"},
	} {
		i := slices.IndexFunc(expressions, func(f view.Fact) bool { return f.Name == what })
		if i < 0 {
			t.Errorf("no example %q", what)
			continue
		}
		o := rename.DefaultOptions
		o.Regex = true
		o.Search, o.Replace, _ = strings.Cut(expressions[i].Text, replaceWith)
		o.Replace = strings.TrimPrefix(o.Replace, "nothing")
		got, err := rename.Plan([]rename.Listed{{Entry: rename.Entry{Path: filepath.Join("x", names[0])}}}, o)
		if err != nil || got[0].Name != names[1] {
			t.Errorf("%s: %v, %v", what, got, err)
		}
	}
	for _, f := range expressions { // the single signs are expressions, too
		for _, x := range strings.Fields(strings.Split(f.Text, replaceWith)[0]) {
			o := rename.DefaultOptions
			o.Regex, o.Search = true, x
			if _, err := rename.Plan(nil, o); err != nil {
				t.Errorf("%s: %v", x, err)
			}
		}
	}

	w := start(t)
	w.a.open("rename")
	shown := func() bool { _, ok := view.BlockOf[view.Facts](w.screen(), "expressions"); return ok }
	if b, _ := w.screen().ButtonOf("examples"); shown() || len(b.Hint) != len(expressions) {
		t.Error("the examples are shown at the ? until the click")
	}
	w.click("examples")
	if b, _ := w.screen().ButtonOf("examples"); !shown() || b.Hint != nil {
		t.Error("a click doesn't bring the examples to the page")
	}
	w.click("examples")
	if shown() {
		t.Error("another click doesn't hide them")
	}
}

func messy() []byte {
	tag := at.ID3Tag(3, 0, 100, at.ID3Frame(3, "TPE1", 0, at.Text(0, "Beatles ")), at.ID3Frame(3, "TIT2", 0, at.Text(0, "Help!")), at.ID3Frame(3, "TYER", 0, at.Text(0, "1965")))
	return append(append(tag, at.MP3Audio(20)...), at.ID3v1("Help!", "Beatles", "", "1965", "", 0, 255)...)
}

func TestTagClean(t *testing.T) { // SPEC-audio 5.1
	w := start(t)
	a := w.put("music/a.mp3", messy())
	w.put("music/b.mp3", messy())
	w.put("music/bad.mp3", []byte("no"))
	before, _ := os.ReadFile(a)
	p := func() *tagClean { return w.a.pages["tagclean"].(*tagClean) }
	quiet := func() bool { return p().stop == nil }
	w.a.open("tagclean")
	w.drop(filepath.Join(w.dir, "music"))
	w.until("the preview", quiet)
	if !strings.Contains(w.labelText("info"), "2 to change") || !strings.HasSuffix(w.labelText("info"), "1 can't be read") {
		t.Error(w.labelText("info"))
	}
	w.pick(0)
	text := ""
	view.Walk(w.screen().Blocks, func(b view.Block) {
		if x, ok := b.(view.Text); ok {
			text += x.Text + "\n"
		}
	})
	if !strings.Contains(text, "What Clean up changes in a.mp3:") || !strings.Contains(text, `"Beatles " → "Beatles"`) { // CL-6
		t.Error(text)
	}
	w.set("only", view.On) // AU-14
	w.rows(1, "bad.mp3")
	w.set("only", "")
	w.set("fields", "DATE")
	if quiet() || w.enabled("run") {
		t.Error("the old preview still counts")
	}
	w.until("the preview", quiet)
	w.a.open("tags")
	w.drop(a)
	w.a.open("tagclean")
	w.click("run")
	w.settle()
	w.foot(view.OK, "2 changed · ")
	after, _ := os.ReadFile(a)
	if len(after) == len(before) || w.enabled("run") || !strings.HasPrefix(w.column(5)[0], "changed · ") {
		t.Error("not cleaned:", w.column(5))
	}
	w.until("Edit tags has read the file again", func() bool {
		x := w.a.pages["tags"].(*editTags).files
		return x[0].tags != nil && x[0].value("ARTIST") == "Beatles"
	})
	w.click("undo") // AU-9
	w.settle()
	w.foot(view.OK, "2 files put back as they were.")
	if now, _ := os.ReadFile(a); string(now) != string(before) {
		t.Error("not as before")
	}
}

// TestTagCleanOfSelection: only the selected files are cleaned; the others keep their preview and can be
// cleaned afterwards (CL-7, SF-94).
func TestTagCleanOfSelection(t *testing.T) {
	w := start(t)
	a, b := w.put("a.mp3", messy()), w.put("b.mp3", messy())
	w.a.open("tagclean")
	w.drop(a, b, w.put("bad.mp3", []byte("no")))
	w.until("the preview", func() bool { return w.a.pages["tagclean"].(*tagClean).stop == nil })
	preview := w.column(5)[0]
	w.pick(1)
	if !strings.Contains(w.labelText("info"), "1 to change · only the 1 selected") {
		t.Error(w.labelText("info"))
	}
	w.click("run")
	w.settle()
	w.foot(view.OK, "1 changed · ")
	cleaned := w.column(5)[1]
	if l := w.column(5); l[0] != preview || !strings.HasPrefix(cleaned, "changed · ") {
		t.Errorf("results: %q", l)
	}
	if now, _ := os.ReadFile(a); string(now) != string(messy()) {
		t.Error("a file that isn't selected was written")
	}
	for _, row := range []int{1, 2} { // cleaned already, can't be read: no reason to take all
		if w.pick(row); w.enabled("run") {
			t.Error("nothing to do for row", row)
		}
	}
	w.pick()
	if !strings.Contains(w.labelText("info"), "1 to change") {
		t.Error(w.labelText("info"))
	}
	w.click("run")
	w.settle()
	w.foot(view.OK, "1 changed · ")
	if l := w.column(5); !strings.HasPrefix(l[0], "changed · ") || l[1] != cleaned || w.enabled("run") {
		t.Errorf("results: %q", l)
	}
}

func TestReplayGain(t *testing.T) { // SPEC-audio 5.2
	w := start(t)
	loud := at.EncodeFLAC(at.Sine(44100, 2, 16, 1, 0.5), 2, 16, 44100, true)
	soft := at.EncodeFLAC(at.Sine(44100, 2, 16, 1, 0.05), 2, 16, 44100, true)
	w.a.open("replaygain")
	w.drop(w.put("loud.flac", loud.File()), w.put("soft.flac", soft.File()), w.put("bad.flac", []byte("no")))
	w.click("run")
	w.settle()
	w.foot(view.OK, "2 written · ")
	w.table("list").Sort(gainCol)
	first := w.column(1)
	w.table("list").Sort(gainCol)
	if first[0] != "loud.flac" || w.column(1)[0] != "soft.flac" || first[2] != "bad.flac" || w.column(1)[2] != "bad.flac" { // RG-10
		t.Error(first, w.column(1))
	}
	if !strings.Contains(w.labelText("info"), "2 with ReplayGain") {
		t.Error(w.labelText("info"))
	}
	w.set("skip", view.On)
	w.click("run")
	w.settle()
	w.foot(view.OK, "0 written")
	w.click("remove-gain")
	w.settle()
	w.foot(view.OK, "ReplayGain removed from 2")
	w.click("clear")
	if w.enabled("undo") {
		t.Error("Undo after Clear (AU-9)")
	}
}

// TestReplayGainOfSelection: only the selected files are changed; all if none is selected (RG-1a, SF-93).
func TestReplayGainOfSelection(t *testing.T) {
	w := start(t)
	flac := at.EncodeFLAC(at.Sine(44100, 2, 16, 1, 0.5), 2, 16, 44100, true).File()
	a, b := w.put("a.flac", flac), w.put("b.flac", flac)
	w.a.open("replaygain")
	w.drop(a, b, w.put("bad.flac", []byte("no")))
	gains := func(wantA, wantB bool) {
		t.Helper()
		if l := w.column(gainCol); (l[0] != "") != wantA || (l[1] != "") != wantB {
			t.Errorf("gains: %q", l)
		}
	}
	w.pick(1)
	if !strings.Contains(w.labelText("info"), "only the 1 selected") {
		t.Error(w.labelText("info"))
	}
	w.click("run")
	w.settle()
	w.foot(view.OK, "1 written · ")
	gains(false, true)
	if now, _ := os.ReadFile(a); string(now) != string(flac) {
		t.Error("a file that isn't selected was written")
	}
	w.pick(2) // can't be read: no reason to take all
	if w.enabled("run") || w.enabled("remove-gain") {
		t.Error("nothing to do for this selection")
	}
	w.pick()
	w.click("run")
	w.settle()
	gains(true, true)
	w.pick(0)
	w.click("remove-gain")
	w.settle()
	w.foot(view.OK, "ReplayGain removed from 1")
	gains(false, true)
}

func TestEditTags(t *testing.T) { // SPEC-audio 5.3
	w := start(t)
	a, b := w.put("a.mp3", messy()), w.put("b.mp3", messy())
	w.a.open("tags")
	w.drop(b, a)
	ready := func() bool {
		for _, f := range w.a.pages["tags"].(*editTags).files {
			if f.tags == nil {
				return false
			}
		}
		return true
	}
	w.until("the tags", ready)
	w.rows(2, "Help!", "Help!")
	w.pick(0)
	w.set("tag-TITLE", "One; ")
	if f, _ := w.screen().FieldOf("tag-TITLE"); f.Value != "One; " {
		t.Errorf("typing is disturbed: %q", f.Value)
	}
	w.rows(1, "● b.mp3", "a.mp3")
	if !strings.Contains(w.labelText("info"), "1 changed, not saved") || w.a.pages["tags"].(*editTags).unsaved() == "" {
		t.Error(w.labelText("info"))
	}
	w.set("tag-TITLE", "Help!")
	w.rows(1, "b.mp3", "a.mp3") // nothing changed after all
	w.set("tag-TITLE", "One")
	w.pick(0, 1)
	f, _ := w.screen().FieldOf("tag-TITLE")
	if f.Value != "" || f.Cue != "‹multiple values›" { // ED-3
		t.Errorf("%+v", f)
	}
	w.set("tag-TITLE", "x")
	w.set("tag-TITLE", "")
	w.rows(2, "One", "Help!") // every file keeps its own
	w.set("tag-DATE", "65")
	form, _ := view.BlockOf[view.Form](w.screen(), "fields")
	if form.Lines[4].Note != "Use YYYY, YYYY-MM or YYYY-MM-DD." { // ED-4
		t.Error(form.Lines[4].Note)
	}
	w.set("tag-DATE", "1965")
	w.set("new-field", "mood!")
	w.click("add-field")
	if form, _ = view.BlockOf[view.Form](w.screen(), "fields"); form.Lines[len(form.Lines)-1].Note == "" {
		t.Error("a name that isn't valid is taken")
	}
	w.set("new-field", "mood")
	w.click("add-field")
	w.set("tag-MOOD", "happy")
	w.click("drop-ARTIST")
	w.click("number") // ED-5
	w.set("first", "7")
	w.click("number-go")
	w.rows(5, "7/2", "8/2")
	w.choosing("cover-replace", w.png("cover.png", 30, 20)) // ED-6
	w.until("the cover", func() bool { return strings.HasPrefix(w.labelText("cover-about"), "Front cover · 30×20 PNG") })
	w.a.open("home")
	w.a.Closing()
	if w.closed || !strings.Contains(w.asked[0].Text, "2 files in Edit tags have unsaved changes.") {
		t.Error(w.asked)
	}
	w.a.open("tags")
	w.press("Ctrl+S")
	w.settle()
	w.until("the tags", ready)
	w.foot(view.OK, "2 saved")
	w.rows(2, "One", "Help!")
	w.rows(3, "", "")
	w.rows(5, "7/2", "8/2")
	w.rows(6, "1965", "1965")
	x := core.OpenAudio(b)
	if x.Error != "" || w.a.pages["tags"].(*editTags).unsaved() != "" {
		t.Error(x.Error)
	}
	pic, _ := view.BlockOf[view.Picture](w.screen(), "cover")
	if im, err := pic.Load(context.Background()); err != nil || im.Bounds().Dx() != 30 {
		t.Error(im, err)
	}
	w.dlg.save = filepath.Join(w.dir, "saved.png")
	w.click("cover-save")
	w.settle() // not only for a result line: "2 saved" is still there
	w.foot(view.OK, "Saved as saved.png.")
	if !there(w.dlg.save) {
		t.Error("the picture isn't saved")
	}
	w.click("cover-remove")
	w.click("clear") // asks (ED-7), and the answer is no
	if len(w.column(1)) != 2 {
		t.Error("cleared with unsaved changes")
	}
}

// TestEditTagsWithoutSelection: the panel goes when no selected file can be edited any more (SF-92).
func TestEditTagsWithoutSelection(t *testing.T) {
	for name, leave := range map[string]func(w *window){
		"nothing selected":   func(w *window) { w.pick() },
		"an unreadable file": func(w *window) { w.pick(1) },
		"only problems":      func(w *window) { w.set("only", view.On) },
	} {
		t.Run(name, func(t *testing.T) {
			w := start(t)
			w.a.open("tags")
			w.drop(w.put("a.mp3", messy()), w.put("bad.mp3", []byte("no")))
			w.pick(0)
			w.set("tag-TITLE", "One")
			leave(w)
			if _, ok := w.screen().FieldOf("tag-TITLE"); ok {
				t.Error("the panel is still there")
			}
			w.set("only", "")
			w.pick(0)
			if f, _ := w.screen().FieldOf("tag-TITLE"); f.Value != "One" { // ED-7
				t.Errorf("the change is lost: %q", f.Value)
			}
		})
	}
}

func TestPasswords(t *testing.T) { // SPEC-passwords
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clip := &noClipboard{}
	w := start(t, func(e *Env) { e.Now, e.Clipboard = func() time.Time { return now }, guardOf(clip) })
	zip, err := os.ReadFile("../protonpass/testdata/proton.zip")
	if err != nil {
		t.Fatal(err)
	}
	p := w.a.pages["passwords"].(*passwords)
	w.a.open("passwords")
	area := func() bool { _, ok := view.BlockOf[view.Drop](w.screen(), "drop"); return ok }
	if !area() { // PIN-1
		t.Error("nothing shows where to drop an export")
	}
	w.drop(w.put("a.zip", []byte("no")))
	w.foot(view.Problem, "damaged or isn't a Proton Pass export")
	w.drop(w.put("export.zip", zip))
	if w.label("name", "export.zip"); w.focus != "passphrase" {
		t.Error(w.focus)
	}
	if area() {
		t.Error("the drop area is still there")
	}
	unlock := func(phrase string) {
		t.Helper()
		w.secret = phrase
		w.click("unlock")
		w.settle()
	}
	unlock("wrong")
	w.foot(view.Problem, "Wrong passphrase.")
	unlock("correct horse")
	if p.data == nil || len(p.shown) == 0 {
		t.Fatal("not unlocked")
	}
	all := len(w.column(0))
	w.set("trash", view.On) // PC-3
	if len(w.column(0)) <= all {
		t.Error("no trash")
	}
	w.set("trash", "")

	// Find an item with a secret; nothing on the screen may show it.
	field := -1
	for i, it := range p.shown {
		for j, f := range it.Fields {
			if v, _ := p.data.Reveal(f.ID); field < 0 && f.Kind == "secret" && len(v) > 5 {
				w.pick(i)
				field = j
			}
		}
	}
	f := p.item.Fields[field]
	secret, _ := p.data.Reveal(f.ID)
	shown := func() bool {
		found := false
		view.Walk(w.screen().Blocks, func(b view.Block) {
			if x, ok := b.(view.Facts); ok {
				for _, i := range x.Items {
					found = found || i.Text == secret
				}
			}
		})
		return found
	}
	id := count(field)
	if shown() {
		t.Error("a secret is shown")
	}
	w.set("find", secret)
	if len(w.column(0)) != 0 { // PUI-2
		t.Error("secrets are searched")
	}
	w.set("find", "")
	for i, it := range p.shown {
		if it.Fields != nil && field < len(it.Fields) && it.Fields[field] == f {
			w.pick(i)
		}
	}
	w.click("reveal-" + id)
	if !shown() {
		t.Error("not revealed")
	}
	now = now.Add(31 * time.Second) // PUI-3
	if shown() {
		t.Error("still shown after 30 s")
	}
	w.click("copy-" + id) // PUI-4
	if w.copied != secret || !w.hidden {
		t.Error("not copied as a secret")
	}
	w.foot(view.OK, "The clipboard is cleared in 30 s.")
	w.a.Used()
	now = now.Add(4 * time.Minute)
	if w.screen(); p.data == nil {
		t.Error("locked too early")
	}
	now = now.Add(2 * time.Minute) // PUI-6
	if w.screen(); p.data != nil || clip.cleared != 1 {
		t.Error("not locked, or the clipboard still has the secret")
	}
	w.foot(view.OK, "Locked after 5 minutes")
	unlock("correct horse")
	w.a.Hidden(true)
	now = now.Add(61 * time.Second)
	w.until("the lock", func() bool { return p.data == nil }) // by itself
	w.a.Hidden(false)
	unlock("correct horse")
	w.click("lock")
	w.foot(view.OK, "Locked.")
	unlock("correct horse")
	if w.a.open("home"); p.data != nil { // PW-2
		t.Error("still unlocked after leaving the page")
	}
	now = now.AddDate(2, 0, 0)
	w.a.open("passwords")
	if w.labelText("old") == "" { // PIN-4
		t.Error("no warning about an old export")
	}
}

func TestPasswordsSorted(t *testing.T) { // SPEC-passwords PUI-2a
	w := start(t)
	zip, err := os.ReadFile("../protonpass/testdata/proton.zip")
	if err != nil {
		t.Fatal(err)
	}
	p := w.a.pages["passwords"].(*passwords)
	w.a.open("passwords")
	w.drop(w.put("export.zip", zip))
	w.secret = "correct horse"
	w.click("unlock")
	w.settle()
	if p.data == nil {
		t.Fatal("not unlocked")
	}
	p.sortCol, p.desc = 0, false
	p.data.Vaults = []string{"00 Shared", "90 Business", "20 Cards", "10 Leona", "10 Jasmin"}
	p.data.Items = []protonpass.Item{{Title: "Card 10", Vault: "20 Cards"}, {Title: "card 2", Vault: "20 Cards", Subtitle: "zoe"},
		{Title: "Zoo", Vault: "00 Shared", Subtitle: "Ann"}, {Title: "Älpler", Vault: "10 Leona", Subtitle: "ann"}}
	p.hay = map[*protonpass.Item]string{}
	p.arrange()
	p.filter()
	w.rows(0, "Älpler", "card 2", "Card 10", "Zoo")
	var vaults []string
	f, _ := w.screen().FieldOf("vault")
	for _, o := range f.Options {
		vaults = append(vaults, o.Text)
	}
	if got := strings.Join(vaults, "|"); got != "All|00 Shared|10 Jasmin|10 Leona|20 Cards|90 Business" {
		t.Error(got)
	}
	w.pick(1)
	sort := func(col int, want ...string) {
		t.Helper()
		w.table("list").Sort(col)
		w.rows(0, want...)
		l := w.table("list")
		if l.SortCol != col || len(l.Selected) != 1 || l.Row(l.Selected[0]).Cells[0].Text != "card 2" {
			t.Errorf("column %d, selected %v", l.SortCol, l.Selected)
		}
	}
	sort(0, "Zoo", "Card 10", "card 2", "Älpler")
	sort(3, "Zoo", "Älpler", "card 2", "Card 10") // equal ones by title
	sort(3, "card 2", "Card 10", "Älpler", "Zoo")
	sort(1, "Zoo", "Älpler", "card 2", "Card 10") // without a value last
	sort(1, "card 2", "Älpler", "Zoo", "Card 10")
}

func TestSettingsFile(t *testing.T) { // AR-8
	w := start(t)
	w.a.showSettings()
	w.settle()
	w.foot(view.Problem, "Nothing has been saved yet.")
	w.put("settings/settings.json", []byte("{}"))
	w.a.showSettings()
	w.settle()
	if len(w.dlg.opened) != 1 || !strings.HasSuffix(w.dlg.opened[0], "settings.json") {
		t.Error(w.dlg.opened)
	}
}

func TestDialogFails(t *testing.T) {
	w := start(t)
	w.a.open("merge")
	w.dlg.err = errors.New("no such interface")
	w.click("add")
	w.click("add") // one dialog at a time
	w.settle()
	w.foot(view.Problem, "The file dialog couldn't be shown. No such interface.")
	if len(w.dlg.titles) != 1 {
		t.Error(w.dlg.titles)
	}
}

type brokenPDFA struct{ fakePDFA }

func (brokenPDFA) Convert(context.Context, string, string, string) (*pdfa.Result, error) {
	panic("a bug")
}

func TestPanicInJob(t *testing.T) { // API-4
	w := start(t)
	w.a.core.PDFA = brokenPDFA{}
	w.a.open("pdfa")
	w.drop(w.pdf("five.pdf", "five-pages.pdf"))
	w.saving("run", filepath.Join(w.dir, "out.pdf"))
	w.foot(view.Problem, "a bug")
	if w.screen().Busy || !w.enabled("run") {
		t.Error("the page can't go on")
	}
}

func TestRenameMany(t *testing.T) { // PERF-3
	w := start(t)
	for i := range 3000 {
		w.put(filepath.Join("many", "IMG "+count(i)+".txt"), nil)
	}
	w.a.open("rename")
	w.drop(filepath.Join(w.dir, "many"))
	w.set("search", "IMG")
	w.set("replace", "Photo")
	w.label("info", "3,001 items · 3,000 to rename")
	w.click("run")
	w.settle()
	w.foot(view.OK, "Renamed 3,000 items")
}
