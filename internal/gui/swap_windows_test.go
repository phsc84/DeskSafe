package gui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"
)

// A page that is made anew is painted behind a picture of the old one, or each step in between is seen as flicker
// (UI-15): nothing is painted while the cover is not there, it is gone afterwards, and the window then shows what a
// new painting shows.
func TestPageChangesAtOnce(t *testing.T) {
	n, s := newTest(t)
	s.pages["form"] = func() view.Screen { // with a bar that stands still
		c := s.form()
		c.Foot.Progress = 0.5
		return c
	}
	painted, open := 0, 0
	for _, p := range []win32.HWND{n.head.HWND(), n.foot.HWND(), n.body.HWND()} {
		win32.Subclass(p, func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
			if n.rendering && (msg == win32.WM_PAINT || msg == win32.WM_CTLCOLORSTATIC) { // itself, or a text on it
				if painted++; n.cover == nil {
					open++
				}
			}
			return def()
		})
	}
	for _, page := range []string{"cards", "list", "form", "tiles", "picture", "cards"} {
		painted, open = 0, 0
		n.show(t, s, page)
		if open > 0 {
			t.Errorf("%s: as it opened, painted %d times in front of the user", page, open)
		}
		win32.UpdateAll(n.w.hwnd)
		painted, open = 0, 0
		n.bodySig, n.headSig, n.footSig = "", "", "" // as if a click had changed what is on the page
		n.renderNow()
		if painted == 0 || open > 0 {
			t.Errorf("%s: painted %d times, %d of them in front of the user", page, painted, open)
		}
		if n.cover != nil || n.rendering {
			t.Errorf("%s: the cover is still there", page)
		}
		if page == "tiles" || page == "picture" {
			continue // their pictures come a little later
		}
		got, _ := guitest.Screen(n.w.hwnd)
		win32.RedrawAll(n.w.hwnd)
		if want, _ := guitest.Screen(n.w.hwnd); !slices.Equal(got, want) {
			t.Errorf("%s: the window differs from a new painting", page)
		}
	}
}

// Progress and other texts change in place, many times while a job runs: the page is not covered for them. But it is
// when something moves.
func TestCoverOnlyForChanges(t *testing.T) {
	n, s := newTest(t)
	foot := view.Foot{Running: true, Text: "Converting file 1 of 12…"}
	warn := "Short."
	s.pages["run"] = func() view.Screen {
		f := foot
		return view.Screen{Title: "Archive", Blocks: []view.Block{view.Text{ID: "warn", Text: warn}, view.Text{ID: "below", Text: "Below."}}, Foot: &f}
	}
	n.show(t, s, "run")
	covered := false
	win32.Subclass(n.body.HWND(), func(_ win32.HWND, _ uint32, _, _ uintptr, def func() uintptr) uintptr {
		covered = covered || n.cover != nil
		return def()
	})
	for i := range 3 {
		foot.Text, foot.Progress = fmt.Sprintf("Converting file %d of 12…", i+2), float64(i)/12
		n.renderNow()
		n.body.ScrollTo(0)
		win32.RedrawAll(n.body.HWND())
	}
	if covered {
		t.Error("the page was covered for a text that changed in place")
	}
	for range 40 {
		warn += " And much longer than before."
	}
	n.renderNow()
	if !covered {
		t.Error("the text below moved in front of the user")
	}
}
