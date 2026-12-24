package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/rename"
)

// within runs f a few times; the fastest run counts, as other tests run at the same time.
func within(t *testing.T, what string, limit time.Duration, f func()) {
	t.Helper()
	best := time.Hour
	for range 3 {
		began := time.Now()
		f()
		best = min(best, time.Since(began))
	}
	t.Logf("%s: %v", what, best)
	if best > limit {
		t.Errorf("%s takes %v, more than %v", what, best, limit)
	}
}

// PERF-3, with room for a slow PC and the race detector: what grows faster than the list fails anyway.
func TestLargeLists(t *testing.T) {
	const n = 20_000
	w := start(t)
	dir := filepath.Join(w.dir, "x")

	r := w.a.pages["rename"].(*renamePage)
	for i := range n {
		r.items = append(r.items, &listed{&core.Item{Entry: rename.Entry{Path: filepath.Join(dir, fmt.Sprintf("Holiday picture %d of the year.jpg", i))}}, uint32(i)})
	}
	w.a.open("rename")
	w.set("regex", "on")
	w.set("replace", "$2 $1")
	k := 0
	within(t, "typing in Rename", 1500*time.Millisecond, func() { k++; w.set("search", fmt.Sprintf(`(\w+) (\w{%d,})`, k)); w.screen() })
	within(t, "Rename shown again", 500*time.Millisecond, func() { w.screen() })
	moves := core.Moves{}
	for i, it := range r.items {
		moves[strings.ToLower(it.Path)] = fmt.Sprint(i)
	}
	within(t, "after renaming all", time.Second, func() { r.moved(moves) })

	for _, id := range []string{core.ToolClean, core.ToolGain, core.ToolTags} {
		var p *audioPage
		switch x := w.a.pages[id].(type) {
		case *tagClean:
			p = &x.audioPage
		case *replayGain:
			p = &x.audioPage
		case *editTags:
			p = &x.audioPage
		}
		for i := range n {
			p.files = append(p.files, &track{Audio: &core.Audio{File: core.File{Path: filepath.Join(dir, fmt.Sprintf("%d.mp3", i)), Size: 5 << 20}, Format: "MP3"},
				tags: &core.Tags{}, row: &core.AudioRow{Done: true}})
		}
		w.a.open(id)
		p.arrange()
		within(t, id+" shown", 500*time.Millisecond, func() { w.screen() })
		all := make([]int, n)
		for i := range all {
			all[i] = i
		}
		within(t, id+" with all selected", time.Second, func() { p.sel = all; w.screen(); p.arrange() })
	}
}
