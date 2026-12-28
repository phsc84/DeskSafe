package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/img"
)

// What happens between two steps: files that get other names, answers that come late, pages that are left.

// Two files swap their names: every list, Undo of the names and Undo of the tags follow the file.
func TestSwappedNames(t *testing.T) { // RN-9, RN-10, AU-9
	w := start(t)
	a, b := w.put("a.mp3", messy()), w.put("b.mp3", append(messy(), make([]byte, 500)...))
	was := map[string][]byte{}
	for _, p := range []string{a, b} {
		was[p], _ = os.ReadFile(p)
	}
	same := func(p, as string) bool { now, _ := os.ReadFile(p); return slices.Equal(now, was[as]) }
	w.a.open("tagclean")
	w.drop(a, b)
	w.until("the preview", func() bool { return w.a.pages["tagclean"].(*tagClean).stop == nil })
	w.click("run")
	w.settle()

	w.a.open("rename")
	w.drop(a, b)
	p := w.a.pages["rename"].(*renamePage)
	for i, name := range []string{"b.mp3", "a.mp3"} {
		p.names[i].Name, p.names[i].Changed = name, true
	}
	p.filter(nil)
	w.click("run")
	w.settle()
	w.foot(view.OK, "Renamed 2 items")
	w.rows(0, "b.mp3", "a.mp3")

	w.a.open("tagclean")
	w.rows(1, "b.mp3", "a.mp3")
	w.click("undo")
	w.settle()
	w.foot(view.OK, "2 files put back as they were.")
	if !same(a, b) || !same(b, a) {
		t.Error("the tags went back into the wrong files")
	}
	w.a.open("rename")
	w.click("undo")
	w.settle()
	w.foot(view.OK, "Restored the names of 2 items")
	if w.rows(0, "a.mp3", "b.mp3"); !same(a, a) || !same(b, b) {
		t.Error("the names went back to the wrong files")
	}
}

// A PDF that was read slowly doesn't replace one opened after it, nor changes made meanwhile.
func TestLatePDF(t *testing.T) { // PG-1, UI-10b
	for _, reversed := range []bool{false, true} {
		w := start(t)
		first, second := w.pdf("first.pdf", "five-pages.pdf"), w.pdf("second.pdf", "photo.pdf")
		w.a.open("pages")
		p := w.a.pages["pages"].(*editPages)
		p.open(first)
		p.open(second)
		x, y := <-w.posts, <-w.posts
		if reversed {
			x, y = y, x
		}
		x()
		y()
		if p.file == nil || p.file.Name() != "second.pdf" {
			t.Fatalf("reversed %t: %+v", reversed, p.file)
		}
	}

	w := start(t)
	w.a.open("pages")
	w.choosing("open", w.pdf("first.pdf", "five-pages.pdf"))
	p := w.a.pages["pages"].(*editPages)
	p.open(w.pdf("second.pdf", "photo.pdf"))
	w.click("reverse")
	w.settle()
	if len(w.asked) != 1 || p.file.Name() != "first.pdf" || p.unsaved() == "" {
		t.Error("the changes are gone:", p.file.Name(), w.asked)
	}
}

// Going to another page and back doesn't lead past the question whether originals are deleted.
func TestLeaveFolderQuestion(t *testing.T) { // FR-8, FR-12
	w := start(t)
	w.png("in/a.png", 8, 6)
	w.a.open("convert")
	w.drop(filepath.Join(w.dir, "in"))
	m := w.a.pages["convert"].(*batchPage).folder
	w.set("filter", "all")
	w.until("the scan", func() bool { return m.scan != nil })
	w.set("originals", away)
	w.click("run")
	w.a.open("merge")
	w.a.open("convert")
	if s := w.screen(); s.Title != "Convert pictures" {
		t.Error(s.Title)
	}
	if f, _ := w.screen().FieldOf("originals"); f.Value != stay {
		t.Error("still deletes")
	}

	for _, id := range []string{"convert", "pdfa"} { // FR-1
		w.a.open(id)
		w.drop(w.dir, filepath.Join(w.dir, "in"))
		w.foot(view.Problem, "Drop one folder only.")
	}
}

// After a cancel, a result stands beside its own file, also when another has the same name.
func TestResultsAfterCancel(t *testing.T) { // IU-3, IM-14
	w := start(t)
	w.a.open("resize")
	w.drop(w.png("one/x.png", 8, 6), w.png("two/x.png", 8, 6))
	p := w.a.pages["resize"].(*batchPage)
	p.runAll(p.usable(), "resized", func(context.Context, func(core.Progress)) (core.Batch, error) {
		return core.Batch{Rows: []img.FileResult{{}, {Done: true, Name: "x.png", After: 100}}, Processed: 1}, context.Canceled
	})
	w.settle()
	w.foot(view.Problem, "Cancelled. 1 finished picture was kept.")
	if p.files[0].result != nil || p.files[1].result == nil {
		t.Error("the result is beside the wrong file")
	}
}

// Only changed is a filter: why items weren't renamed stays.
func TestOnlyChangedKeepsReasons(t *testing.T) { // RN-9
	w := start(t)
	w.a.open("rename")
	w.drop(w.put("a.txt", nil))
	p := w.a.pages["rename"].(*renamePage)
	p.refuse(map[string]string{p.items[0].Path: "In use."})
	w.pick(0)
	w.set("only", view.On)
	if w.rows(1, "In use."); !slices.Equal(p.sel, []int{0}) {
		t.Error("the selection is gone")
	}
}

func TestStartOnce(t *testing.T) { // API-1
	w := start(t)
	w.a.open("merge")
	c, wait := w.a.page().shared(), make(chan struct{})
	j := job{run: func(context.Context, func(core.Progress)) error { <-wait; return errors.New("x") }, done: func(error, time.Duration) {}}
	if !c.start(j) || c.start(j) {
		t.Error("two jobs at once")
	}
	close(wait)
	w.settle()
	w.a.Closed() // and once more at the end of the test
}

// The output of a job is only used in another tool while it is there.
func TestUseGoneFile(t *testing.T) { // UI-5a
	w := start(t)
	w.a.open("merge")
	c := w.a.page().shared()
	gone := filepath.Join(w.dir, "gone.pdf")
	c.ok("Merged", "", gone, true)
	w.choose = "Compress"
	if w.click("use-in"); !slices.Contains(w.menu, w.choose) {
		t.Fatal(w.menu)
	}
	w.settle()
	if w.foot(view.Problem, "The file isn't there any more."); w.a.cur != "merge" || !strings.HasSuffix(c.foot.Tip, "gone.pdf") {
		t.Error(w.a.cur, c.foot.Tip)
	}
}

func TestUndoneText(t *testing.T) { // AU-9
	for want, got := range map[string]string{
		"1 file put back as it was.":                                           undoneText(1, false, false),
		"2 files put back as they were.":                                       undoneText(2, false, true),
		"Cancelled. 2 files put back as they were. Undo puts back the others.": undoneText(2, true, true),
		"Cancelled. 2 files put back as they were.":                            undoneText(2, true, false),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestDateHint: ID3v2.3 has a place for a year and for a day, but not for a month alone (ED-4).
func TestDateHint(t *testing.T) {
	for v, want := range map[string]string{"2001": "", "2001-02-03": "", "2001-02": "ID3v2.3 keeps only the year."} {
		f := &track{Audio: &core.Audio{}, tags: &core.Tags{ID3v2: 3, Fields: []audio.FieldEdit{{Name: "DATE", Values: []string{v}}}}}
		if got := hints([]*track{f}, []string{"DATE"}); got != want {
			t.Errorf("%s: %q, want %q", v, got, want)
		}
	}
}
