package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// TestCloseDuringFolderRun: closing the window while originals are deleted asks first. Then the file in work is
// finished, no other one is begun, and the window goes (AR-5, FR-17).
func TestCloseDuringFolderRun(t *testing.T) {
	w := start(t)
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t"} {
		w.png("in/"+name+".png", 8, 6)
	}
	in := filepath.Join(w.dir, "in")
	deleting, goOn := make(chan struct{}, 100), make(chan struct{})
	w.a.core.Originals = func() (folderrun.Originals, func()) {
		return folderrun.Originals{Recycle: func(string) error { deleting <- struct{}{}; <-goOn; return nil }, NoBin: func(string) (string, bool) { return "", false }}, func() {}
	}
	w.a.open("convert")
	w.drop(in)
	scanned := func() bool { return w.a.pages["convert"].(*batchPage).folder.scan != nil }
	w.until("the scan", scanned)
	w.set("filter", "all")
	w.until("the scan", scanned)
	w.set("originals", away)
	w.click("run")
	w.click("go")
	<-deleting

	w.a.Closing() // and keep it open
	if w.closed || len(w.asked) != 1 || !strings.Contains(w.asked[0].Text, "still working on your files") || w.asked[0].Default != 1 {
		t.Fatal("closed in the middle of the work, or didn't ask:", w.asked)
	}
	if w.a.closing || w.a.job == nil {
		t.Error("it stops although it was to stay open")
	}
	w.answer = func(view.Question) int { return 0 }
	w.a.Closing()
	if w.closed {
		t.Error("closed before the file in work was finished")
	}
	close(goOn)
	w.until("the end", func() bool { return w.closed })
	made, err := filepath.Glob(filepath.Join(in, "*.jpg"))
	if err != nil || len(made) == 0 || len(made) == 20 {
		t.Errorf("%d of 20 files are converted, %v", len(made), err)
	}
	if left, _ := filepath.Glob(filepath.Join(in, "*.tmp")); len(left) > 0 {
		t.Error("left over:", left)
	}
}
