package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/rename"
)

// within runs f a few times; the fastest run counts, as other tests run at the same time.
func within(t *testing.T, what string, limit time.Duration, f func()) {
	t.Helper()
	limit *= slower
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

// PERF-3, with room for a slow PC, and more for the race detector: what grows faster than the list fails anyway.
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
	for _, col := range []int{colNewName, colFolder, colName} {
		within(t, fmt.Sprint("Rename sorted by column ", col), 1500*time.Millisecond, func() { r.sort(col) })
	}
	r.sort(colNewName)
	within(t, "typing in Rename, sorted by new name", 2*time.Second, func() { k++; w.set("search", fmt.Sprintf(`(\w+) (\w{%d,})`, k)); w.screen() })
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
			var tags core.Tags
			for _, name := range []string{"TITLE", "ARTIST", "ALBUM", "TRACKNUMBER", "ENCODER", "MOOD"} {
				tags.Fields = append(tags.Fields, audio.FieldEdit{Name: name, Values: []string{fmt.Sprint(name, i)}})
			}
			p.files = append(p.files, &track{Audio: &core.Audio{File: core.File{Path: filepath.Join(dir, fmt.Sprintf("%d.mp3", i)), Size: 5 << 20}, Format: "MP3"},
				tags: &tags, row: &core.AudioRow{Done: true}})
		}
		w.a.open(id)
		p.arrange()
		within(t, id+" shown", 500*time.Millisecond, func() { w.screen() })
		all := make([]int, n)
		for i := range all {
			all[i] = i
		}
		within(t, id+" with all selected", time.Second, func() {
			if x, ok := w.a.pages[id].(*editTags); ok {
				x.close() // so that every run opens the panel
			}
			p.sel = all
			w.screen()
			p.arrange()
		})
	}
}

// TestLateTags: a slow reading of the tags doesn't replace a later one (ED-7).
func TestLateTags(t *testing.T) {
	w := start(t)
	path := w.put("a.mp3", messy())
	w.a.open("tags")
	w.drop(path)
	p := w.a.pages["tags"].(*editTags)
	w.until("the tags", func() bool { return len(p.files) == 1 && p.files[0].tags != nil })
	w.settle()
	f := p.files[0]
	f.tags = nil
	p.load()
	late := <-w.posts
	f.tags = nil // as after a save
	p.load()
	(<-w.posts)()
	now := f.tags
	late()
	if now == nil || f.tags != now {
		t.Error("the older reading has replaced the newer one")
	}
}
