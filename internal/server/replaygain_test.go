package server

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func TestReplayGainFlow(t *testing.T) {
	f := newFixture(t)
	f.s.opts.Experimental = true
	music := filepath.Join(f.dir, "music")
	sine := at.EncodeFLAC(at.Sine(44100, 2, 16, 2, -20), 2, 16, 44100, true)
	a := writeAudio(t, music, "a.flac", sine.File(at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=A")}))
	b := writeAudio(t, music, "b.flac", sine.File(at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "REPLAYGAIN_TRACK_GAIN=1.00 dB", "REPLAYGAIN_TRACK_PEAK=0.500000")}))
	silent := writeAudio(t, music, "silent.mp3", bytes.Repeat(at.Frame(), 30))
	origA, _ := os.ReadFile(a)

	items := f.addAudio(true, music)
	byName := map[string]file{}
	for _, it := range items {
		byName[it.Name] = it
	}
	if it := byName["b.flac"]; it.Gain != "1.00 dB" || it.Peak != "0.500000" {
		t.Errorf("existing values not listed: %+v", it)
	}
	handles := []string{byName["a.flac"].Handle, byName["b.flac"].Handle, byName["silent.mp3"].Handle}

	// Skip files that already have ReplayGain (RG-2).
	w := f.do("POST", "/api/audio/replaygain", map[string]any{"handles": handles, "options": map[string]any{"skipExisting": true}})
	if w.Code != 202 {
		t.Fatalf("scan: %d %s", w.Code, w.Body)
	}
	j := f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Result["changed"] != 1.0 || j.Result["failed"] != 1.0 || j.Result["undo"] != true {
		t.Fatalf("scan: %+v", j)
	}
	ra, rb, rs := j.Audio[0], j.Audio[1], j.Audio[2]
	if g, err := strconv.ParseFloat(strings.TrimSuffix(ra.Gain, " dB"), 64); !ra.Changed || err != nil || math.Abs(g-2) > 0.05 || ra.Peak == "" {
		t.Errorf("a: %+v", ra)
	}
	if rb.Changed || rb.Note != "skipped: has ReplayGain" {
		t.Errorf("b: %+v", rb)
	}
	if rs.Error == "" || rs.Changed {
		t.Errorf("silent: %+v", rs)
	}
	w = f.do("POST", "/api/audio/items", map[string]any{"handles": handles[:1]})
	if it := decode[struct{ Items []file }](t, w).Items[0]; it.Gain != ra.Gain || it.Peak != ra.Peak {
		t.Errorf("refreshed item %+v", it)
	}

	// Undo puts a back as it was.
	w = f.do("POST", "/api/audio/undo", map[string]any{"tool": "replaygain"})
	if j = f.wait(decode[job](t, w).ID); j.Result["restored"] != 1.0 {
		t.Fatalf("undo: %+v", j)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, origA) {
		t.Error("undo didn't restore a.flac")
	}

	// Remove ReplayGain: b loses its values, a has none.
	w = f.do("POST", "/api/audio/replaygain/remove", map[string]any{"handles": handles[:2]})
	j = f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Result["changed"] != 1.0 || j.Audio[0].Note != "no ReplayGain" || !j.Audio[1].Changed {
		t.Fatalf("remove: %+v", j)
	}
	got, _ := os.ReadFile(b)
	bf, _ := audiotag.Read(bytes.NewReader(got), int64(len(got)))
	if m, _ := bf.Merged(); m.Get("REPLAYGAIN_TRACK_GAIN") != nil {
		t.Error("gain not removed")
	}
	_ = silent
}

func TestReplayGainOffAndHandles(t *testing.T) {
	f := newFixture(t)
	for _, p := range []string{"/api/audio/replaygain", "/api/audio/replaygain/remove"} {
		if w := f.do("POST", p, map[string]any{}); w.Code != 404 {
			t.Errorf("%s without -experimental: %d", p, w.Code)
		}
	}
	f.s.opts.Experimental = true
	pdf := f.openFiles(fivePages)
	if w := f.do("POST", "/api/audio/replaygain", map[string]any{"handles": []string{pdf[0].Handle}}); w.Code != 400 {
		t.Errorf("scan of a PDF handle: %d", w.Code) // AU-3
	}
}
