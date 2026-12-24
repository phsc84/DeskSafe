package core

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/img"
)

// TestAudioProgress: how many files are done, and which one is worked on (AU-11).
func TestAudioProgress(t *testing.T) {
	c, dir := newCore(t)
	music := filepath.Join(dir, "music")
	for _, n := range []string{"a.mp3", "b.mp3", "c.mp3"} {
		put(t, filepath.Join(music, n), messyMP3())
	}
	var seen []Progress
	watch := func(p Progress) { seen = append(seen, p) }
	files, err := ListAudio(t.Context(), []string{music}, audio.MaxFiles, watch)
	if last := seen[len(seen)-1]; err != nil || last.Done != 3 || last.Total != 3 {
		t.Errorf("listing: %+v %v", last, err)
	}
	seen = nil
	o := audio.DefaultCleanOptions(audio.TagOptions{ID3v2Version: 9}) // as from a damaged settings.json
	r, err := c.PreviewClean(t.Context(), files, o, watch)
	if last := seen[len(seen)-1]; err != nil || last.Done != 3 || last.Total != 3 {
		t.Errorf("preview: %+v %v", last, err)
	}
	for _, f := range files {
		if !slices.ContainsFunc(seen, func(p Progress) bool { return p.Current == f.Name() }) {
			t.Errorf("%s was never the current file", f.Name())
		}
	}
	if !slices.Contains(r.Rows[0].Changes, "ID3v2.3 → ID3v2.4") {
		t.Errorf("%q", r.Rows[0].Changes)
	}
	done, err := c.Clean(t.Context(), files, o, false, quiet)
	if err != nil || !slices.Equal(done.Rows[0].Changes, r.Rows[0].Changes) {
		t.Errorf("done %q, announced %q", done.Rows[0].Changes, r.Rows[0].Changes)
	}

	// A file that a cancel reached has no result, whatever its row says.
	stop, cancel := context.WithCancel(t.Context())
	res, err := audioJob(stop, files, quiet, func(context.Context, *Audio) AudioRow {
		cancel()
		return AudioRow{Error: "Cancelled.", Before: 5}
	})
	if err == nil || res.Failed != 0 || res.Rows[0].Error != "" || res.Rows[0].Before != 0 {
		t.Errorf("%+v %v", res, err)
	}
}

func TestSum(t *testing.T) {
	b := sum([]img.FileResult{{Done: true, Path: "a", Before: 10, After: 4}, {Done: true, Error: "x", Before: 7}, {Before: 9}, {Done: true, Path: "b", Before: 3, After: 2}})
	if b.Processed != 2 || b.Failed != 1 || b.Before != 13 || b.After != 6 || b.First != "a" {
		t.Errorf("%+v", b)
	}
	if err := WriteReport(filepath.Join(t.TempDir(), "gone", "r.csv"), nil); err == nil {
		t.Error("a report in a folder that isn't there")
	}
}
