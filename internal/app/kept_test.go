package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// markedPDFA takes files with "-pdfa" in their names for PDF/A; the originals have fonts that aren't embedded.
type markedPDFA struct{ fakePDFA }

func (markedPDFA) Analyze(_ context.Context, in string) (*pdfa.Analysis, error) {
	if strings.Contains(in, "-pdfa") {
		return &pdfa.Analysis{Pages: 5, PDFA: &pdfa.Claim{Part: 2, Conformance: "B"}}, nil
	}
	return &pdfa.Analysis{Pages: 5, Losses: []string{"text may look different"}}, nil
}

func TestCheckKept(t *testing.T) { // SPEC-folders section 6a
	w := start(t)
	w.a.core.PDFA = markedPDFA{}
	noBin, fails := false, true
	w.a.core.Originals = func() (folderrun.Originals, func()) {
		return folderrun.Originals{NoBin: func(string) (string, bool) { return "N:", noBin }, Recycle: func(p string) error {
			if fails {
				return errors.New("no")
			}
			return os.Remove(p)
		}}, func() {}
	}
	in := filepath.Join(w.dir, "in")
	for _, n := range []string{"a", "b", "c"} {
		w.pdf("in/"+n+".pdf", "five-pages.pdf")
	}
	w.a.open("pdfa")
	w.drop(in)
	m := w.a.pages["pdfa"].(*batchPage).folder
	w.until("the scan", func() bool { return m.scan != nil })
	if w.enabled("check-kept") {
		t.Error("there is nothing to check yet")
	}
	w.set("originals", away)
	w.click("run")
	w.click("go")
	w.settle()
	if s := w.screen(); s.Title != "Done – please check 3 files" {
		t.Error(s.Title, m.rows)
	}
	// Every step names the tool above the title, and leads back to its options, as the sidebar does (UI-2b, SF-135).
	for _, step := range []int{confirming, confirmingPermanent, finished, comparing, comparingPermanent} {
		for _, back := range []func(){func() { w.screen().Crumbs[2].Do() }, func() { w.a.open("pdfa") }} {
			m.step = step
			if c := w.screen().Crumbs; len(c) != 3 || c[2].Text != "Archive (PDF/A)" {
				t.Fatal(step, c)
			}
			back()
			if m.step != choosing || len(w.screen().Crumbs) != 2 {
				t.Error("not back from step", step)
			}
		}
	}
	if m.step = converting; len(w.screen().Crumbs) != 2 {
		t.Error("a run can't be left")
	}
	if w.a.open("pdfa"); m.step != converting {
		t.Error("a run was left")
	}
	m.step = finished
	w.click("check-kept")
	w.settle()
	if s := w.screen(); s.Title != "Check kept originals" || w.table("pairs").Count != 3 || w.enabled("replace") {
		t.Error(s.Title)
	}
	w.click("both")
	w.settle()
	if got := strings.Join(w.dlg.opened, "|"); got != "open "+filepath.Join(in, "a.pdf")+"|open "+filepath.Join(in, "a-pdfa.pdf") {
		t.Error(got)
	}

	// One that can't go stays on the list and can be tried again.
	w.click("fine")
	if c := w.table("pairs").Row(0).Cells; c[0].Text != "✓" || c[2].Text != "text may look different" {
		t.Error(c)
	}
	w.click("replace")
	w.settle()
	w.foot(view.Problem, "0 originals replaced · 1 kept, see the list")
	if c := w.table("pairs").Row(0).Cells; !strings.HasPrefix(c[2].Text, "Not replaced: ") {
		t.Error(c)
	}
	fails = false
	w.click("replace")
	w.settle()
	w.foot(view.OK, "1 original replaced")
	if w.table("pairs").Count != 2 || there(filepath.Join(in, "a-pdfa.pdf")) || !there(filepath.Join(in, "a.pdf")) {
		t.Error("a wasn't replaced")
	}

	// The others: marked and not, moved, and for good on a drive without a Recycle Bin.
	w.click("all-fine")
	w.click("all-fine")
	if w.enabled("replace") {
		t.Error("still marked")
	}
	w.table("pairs").Select([]int{0})
	w.click("fine")
	w.dlg.paths = []string{filepath.Join(w.dir, "away")}
	if err := os.Mkdir(w.dlg.paths[0], 0o700); err != nil {
		t.Fatal(err)
	}
	w.click("choose-originals")
	w.settle()
	w.click("replace")
	w.settle()
	if !there(filepath.Join(w.dir, "away", "b.pdf")) || w.table("pairs").Count != 1 {
		t.Error("b wasn't moved")
	}
	w.click("back")
	w.until("the scan", func() bool { return m.scan != nil })
	noBin = true
	w.click("check-kept")
	w.settle()
	w.click("all-fine")
	w.click("replace")
	if s := w.screen(); s.Title != "Delete permanently?" || w.enabled("delete-now") || !there(filepath.Join(in, "c-pdfa.pdf")) {
		t.Error(s.Title)
	}
	w.set("understood", view.On)
	w.click("delete-now")
	w.settle()
	if w.table("pairs").Count != 0 || there(filepath.Join(in, "c-pdfa.pdf")) || !there(filepath.Join(in, "c.pdf")) {
		t.Error("c wasn't replaced")
	}
}
