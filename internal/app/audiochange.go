package app

import (
	"context"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/gui/view"
)

func reopen(files []*core.Audio) []*core.Audio {
	out := make([]*core.Audio, len(files))
	for i, f := range files {
		out[i] = core.OpenAudio(f.Path)
	}
	return out
}

func audios(files []*track) []*core.Audio {
	out := make([]*core.Audio, len(files))
	for i, f := range files {
		out[i] = f.Audio
	}
	return out
}

func failures(files []*track) string {
	var l []string
	for _, f := range files {
		if f.row != nil && f.row.Error != "" && len(l) < 30 {
			l = append(l, f.Name()+": "+f.row.Error)
		}
	}
	return lines(l)
}

// change runs a job that changes files, and shows the outcome in the rows and the result line (AU-14).
func (p *audioPage) change(files []*track, failed string, run func(ctx context.Context, files []*core.Audio, report func(core.Progress)) (core.AudioResult, error),
	text func(r core.AudioResult, took time.Duration) string, after func()) {
	var r core.AudioResult
	var fresh []*core.Audio
	in := audios(files)
	p.cleared = false
	p.start(job{text: "0 of " + count(len(files)), inPlace: true,
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			r, err = run(ctx, in, report)
			fresh = reopen(in)
			return err
		},
		done: func(err error, took time.Duration) {
			for _, f := range p.files {
				f.row = nil
			}
			first, paths := "", map[string]bool{}
			for i, f := range files {
				if i < len(fresh) {
					f.Audio = fresh[i]
				}
				if i < len(r.Rows) && r.Rows[i].Done {
					if f.row = &r.Rows[i]; f.row.Changed {
						paths[strings.ToLower(f.Path)] = true
						if first == "" {
							first = f.Path
						}
					}
				}
			}
			p.ran = true
			line := text(r, took) + when(r.Failed > 0, " · "+count(r.Failed)+" failed")
			lost := when(r.Changed > 0 && p.a.core.CanUndo(p.tool.id) == 0, " · Undo isn't available for this run (too much metadata).")
			switch {
			case cancelled(err):
				were := " files were"
				if r.Changed == 1 {
					were = " file was"
				}
				p.error("Cancelled. "+count(r.Changed)+were+" changed before; the others stay as they were."+lost, failures(files))
			case err != nil:
				p.fail(failed, err)
			case r.Changed > 0 || r.Failed == 0:
				p.ok(line+lost, failures(files), first, false)
			default:
				p.error(line, failures(files))
			}
			if after != nil {
				after()
			}
			p.arrange()
			p.a.changed(&p.common, paths)
		}})
}

func (p *audioPage) canUndo() bool { return !p.cleared && p.a.core.CanUndo(p.tool.id) > 0 }

// undo puts the files of the last run back (AU-9). What can't be restored can be tried again.
func (p *audioPage) undo() {
	var out []audio.Restored
	files := audios(p.files)
	var fresh []*core.Audio
	p.start(job{text: "Undoing…", inPlace: true,
		progress: func(g core.Progress) string { return "Undoing: " + count(g.Done) + " of " + count(g.Total) },
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			out, err = p.a.core.Undo(ctx, p.tool.id, report)
			fresh = reopen(files)
			return err
		},
		done: func(err error, _ time.Duration) {
			good, bad, paths := 0, []string(nil), map[string]bool{}
			for _, r := range out {
				if r.Err != nil {
					bad = append(bad, r.Path+": "+core.Message(r.Err))
				} else {
					good++
					paths[strings.ToLower(r.Path)] = true
				}
			}
			text := undoneText(good, cancelled(err), p.canUndo())
			switch {
			case cancelled(err):
				p.error(text, lines(bad))
			case err != nil:
				p.fail("Undo failed.", err)
			case len(bad) > 0:
				p.error(text+" · "+count(len(bad))+" failed", lines(bad))
			default:
				p.ok(text, "", "", false)
			}
			for i, f := range p.files {
				if f.row = nil; i < len(fresh) {
					f.Audio = fresh[i]
				}
				f.tags = nil
			}
			p.ran = false
			p.listed()
			p.a.changed(&p.common, paths)
		}})
}

// undoneText says how many files Undo put back, and after a cancel that there are more.
func undoneText(n int, cancelled, more bool) string {
	text := plural(n, "file") + " put back as they were."
	if n == 1 {
		text = "1 file put back as it was."
	}
	return when(cancelled, "Cancelled. ") + text + when(cancelled && more, " Undo puts back the others.")
}

// changes says what the preview or run found in the first selected file (CL-6, RG-10).
func (p *audioPage) changes(title string) []view.Block {
	l := p.selected()
	if len(l) == 0 {
		return nil
	}
	f := l[0]
	out := []view.Block{view.Text{ID: "changes", Text: title + f.Name() + ":", Style: view.Strong}}
	n := len(out)
	for _, w := range f.Warnings {
		out = append(out, view.Text{Text: w, Tone: view.Warning})
	}
	if r := f.row; r != nil {
		for i, c := range r.Changes {
			if i == 40 {
				out = append(out, view.Text{Text: count(len(r.Changes)-i) + " more", Quiet: true})
				break
			}
			out = append(out, view.Text{Text: c})
		}
		if r.Note != "" {
			out = append(out, view.Text{Text: r.Note})
		}
		if r.Error != "" {
			out = append(out, view.Text{Text: r.Error, Tone: view.Problem})
		}
	}
	if f.Error != "" {
		out = append(out, view.Text{Text: f.Error, Tone: view.Problem})
	}
	if len(out) == n {
		if f.row == nil {
			return nil // nothing to say yet
		}
		out = append(out, view.Text{Text: "unchanged", Quiet: true})
	}
	return out
}
