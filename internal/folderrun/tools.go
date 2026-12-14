package folderrun

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// Tool is what a run does with each file (section 7).
type Tool interface {
	// Picks reports whether the tool takes a file, by its extension (FR-3).
	Picks(name string) bool
	// SkipName is a reason to skip a file by its name alone, or "".
	SkipName(name string) string
	// OutputName is the output's name, before IM-11.
	OutputName(name string) string
	// SourceName is the name of the file that an output with this name was
	// made from, or "" when the name doesn't tell.
	SourceName(name string) string
	// FinalName is the output's name after the original was deleted.
	FinalName(name string) string
	// Workers is how many files are converted at the same time.
	Workers() int
	// Convert writes the converted file to tmp, an empty file. With verify,
	// it reads the output again and checks it, because the original is to be
	// deleted (FR-9).
	Convert(ctx context.Context, in, tmp string, verify bool) (Outcome, error)
}

// Outcome of one conversion.
type Outcome struct {
	Skip     string   // not converted, and why
	Keep     string   // converted, but the original has to stay, and why
	Warnings []string // for the report
}

// --- Convert (Images), 7.2 ---------------------------------------------------

// Images converts pictures to JPEG or PNG.
type Images struct {
	Options img.Options
	All     bool // all supported pictures instead of HEIC only (FC-1)
}

var heicExts = map[string]bool{".heic": true, ".heif": true}

// ImageExts are the extensions of supported pictures (SPEC-images IU-1).
var ImageExts = map[string]bool{
	".heic": true, ".heif": true, ".webp": true, ".jpg": true, ".jpeg": true,
	".png": true, ".gif": true, ".bmp": true, ".tif": true, ".tiff": true,
}

func ext(name string) string { return strings.ToLower(filepath.Ext(name)) }

func (t Images) Picks(name string) bool {
	if t.All {
		return ImageExts[ext(name)]
	}
	return heicExts[ext(name)]
}

func (t Images) SkipName(name string) string { // FC-2
	switch e := ext(name); {
	case t.Options.Format == "jpeg" && (e == ".jpg" || e == ".jpeg"):
		return "already JPEG"
	case t.Options.Format == "png" && e == ".png":
		return "already PNG"
	}
	return ""
}

func (t Images) OutputName(name string) string { // FC-3
	e := ".jpg"
	if t.Options.Format == "png" {
		e = ".png"
	}
	return img.OutputName(name, img.Convert, e)
}

func (t Images) SourceName(string) string     { return "" }
func (t Images) FinalName(name string) string { return t.OutputName(name) }
func (t Images) Workers() int                 { return img.Workers() }

func (t Images) Convert(ctx context.Context, in, tmp string, verify bool) (Outcome, error) {
	c, err := img.ConvertFile(ctx, in, tmp, t.Options, verify)
	var same *img.SameFormatError
	if errors.As(err, &same) {
		return Outcome{Skip: same.Error()}, nil
	}
	if err != nil {
		if ctx.Err() == nil {
			err = message{img.Message(err), err}
		}
		return Outcome{}, err
	}
	o := Outcome{Keep: strings.Join(unique(c.Losses), "; "), Warnings: unique(c.Losses)}
	if c.Note != "" {
		o.Warnings = unique(append(o.Warnings, c.Note))
	}
	return o, nil
}

// message is an error with the text shown for it; the cause stays visible to
// errors.Is (a full disk ends the run).
type message struct {
	text  string
	cause error
}

func (m message) Error() string { return m.text }
func (m message) Unwrap() error { return m.cause }

func unique(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// --- Archive (PDF/A), 7.1 ----------------------------------------------------

// PDFA converts PDFs to PDF/A-2b, one at a time (FP-1).
type PDFA struct {
	Analyzer  func(ctx context.Context, in string) (*pdfa.Analysis, error)
	Converter func(ctx context.Context, in, out, workRoot string) (*pdfa.Result, error)
	WorkRoot  string // for Ghostscript's private folders
	Also      bool   // also convert files already marked PDF/A (FP-2)
}

func (PDFA) Picks(name string) bool    { return ext(name) == ".pdf" }
func (PDFA) SkipName(string) string    { return "" }
func (PDFA) Workers() int              { return 1 }
func (PDFA) FinalName(n string) string { return n } // FP-3

func (PDFA) SourceName(name string) string {
	if base, ok := strings.CutSuffix(strings.ToLower(name), "-pdfa.pdf"); ok && base != "" {
		return name[:len(name)-len("-pdfa.pdf")] + ".pdf"
	}
	return ""
}

func (PDFA) OutputName(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name)) + "-pdfa.pdf"
}

// Convert always runs the checks of CK-1; they are FP-4's verification.
func (t PDFA) Convert(ctx context.Context, in, tmp string, _ bool) (Outcome, error) {
	a, err := t.Analyzer(ctx, in)
	if err != nil {
		return Outcome{}, err
	}
	if len(a.Blocking) > 0 {
		return Outcome{Skip: strings.TrimSuffix(a.Blocking[0], ".")}, nil
	}
	if a.PDFA != nil && !t.Also {
		return Outcome{Skip: "already " + a.PDFA.String()}, nil
	}
	r, err := t.Converter(ctx, in, tmp, t.WorkRoot)
	if err != nil {
		return Outcome{}, err
	}
	o := Outcome{Warnings: append([]string{}, a.Warnings...)}
	keep := append([]string{}, a.Losses...) // FP-5
	if len(r.Failed) > 0 {                  // FP-4
		failed := "basic check failed: " + strings.Join(r.Failed, ", ")
		o.Warnings = append(o.Warnings, failed)
		keep = append([]string{failed}, keep...)
	}
	o.Keep = strings.Join(keep, "; ")
	return o, nil
}
