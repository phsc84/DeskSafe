package server

// ReplayGain's API (SPEC-audio 5.2): Scan and write, Remove ReplayGain.
// Both change listed files through audio.Apply (section 4) and share the
// tool's Undo (AU-9).

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/phsc84/desksafe/internal/audio"
)

// replayGainOptions are the page's options (RG-2).
type replayGainOptions struct {
	SkipExisting bool `json:"skipExisting"`
}

type replayGainRequest struct {
	Handles     []string          `json:"handles"`
	Options     replayGainOptions `json:"options"`
	KeepModTime bool              `json:"keepModTime"`
}

// handleReplayGain runs Scan and write (RG-1 to RG-10): each file is
// measured on its own (track gain only, RG-2) and gets its gain and peak.
func (s *Server) handleReplayGain(w http.ResponseWriter, r *http.Request) {
	s.replayGain(w, r, false)
}

// handleReplayGainRemove runs Remove ReplayGain (RG-1).
func (s *Server) handleReplayGainRemove(w http.ResponseWriter, r *http.Request) {
	s.replayGain(w, r, true)
}

func (s *Server) replayGain(w http.ResponseWriter, r *http.Request, remove bool) {
	if !s.audioOn(w) {
		return
	}
	var req replayGainRequest
	if !readJSON(w, r, &req) {
		return
	}
	files, ok := s.audioFiles(req.Handles)
	if !ok {
		writeError(w, http.StatusBadRequest, "Add files first.")
		return
	}
	tags := s.tagOptions()
	var undo *audio.Undo
	tool := "replaygain"
	if remove {
		tool = "replaygain-remove"
	}
	s.audioJob(w, tool, files, func() { undo = s.newUndo("replaygain", files) }, func(ctx context.Context, f audioFile) audioRow {
		if remove {
			return removeRow(ctx, f, tags, req.KeepModTime, undo)
		}
		return gainRow(ctx, f, tags, req, undo)
	}, func(result map[string]any) {
		result["undo"] = undo != nil && undo.Len() > 0
	})
}

func gainRow(ctx context.Context, f audioFile, tags audio.TagOptions, req replayGainRequest, undo *audio.Undo) audioRow {
	var gr audio.GainResult
	res, err := audio.Apply(ctx, f.path, audio.ScanAndWrite(tags, req.Options.SkipExisting, &gr), req.KeepModTime, undo)
	row := audioRow{Handle: f.Handle, Changed: res.Changed, Before: res.Before, After: res.After}
	switch {
	case err != nil:
		row.Error = describeAudio(err)
		if errors.Is(err, context.Canceled) {
			row.Error = "" // a cancel discards the files being measured (RG-10)
		}
	case gr.Skipped:
		row.Note = "skipped: has ReplayGain"
	case gr.Measured:
		row.Gain, row.Peak = gr.Measurement.GainText(), gr.Measurement.PeakText()
		if gr.Measurement.NoMD5 {
			row.Note = "no MD5 to check"
		}
	}
	if err == nil && gr.Measured {
		row.Changes = []string{"track gain " + row.Gain, "track peak " + row.Peak}
		if !res.Changed {
			row.Changes = append(row.Changes, "the file already had these values")
		}
	}
	return row
}

func removeRow(ctx context.Context, f audioFile, tags audio.TagOptions, keepModTime bool, undo *audio.Undo) audioRow {
	var removed []string
	res, err := audio.Apply(ctx, f.path, audio.RemoveGain(tags, &removed), keepModTime, undo)
	row := audioRow{Handle: f.Handle, Changed: res.Changed, Before: res.Before, After: res.After}
	if err != nil {
		row.Error = describeAudio(err)
		return row
	}
	if res.Changed {
		row.Changes = []string{"removed: " + strings.Join(removed, ", ")}
	} else {
		row.Note = "no ReplayGain"
	}
	return row
}
