package folderrun

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// Tool is what a run does with each file (section 7).
type Tool interface {
	// Picks reports whether the tool takes a file, by its extension (FR-3).
	Picks(name string) bool
	// SkipName is a reason to skip a file by its name alone, or "".
	SkipName(name string) string
	// OutputNames are the names the output can have, before IM-11. The first
	// one is used unless the content decides otherwise (Outcome.Name).
	OutputNames(name string) []string
	// SourceName is the name of the file that an output with this name was
	// made from, or "" when the name doesn't tell.
	SourceName(name string) string
	// Done says that a file has its output already, e.g. "already converted".
	Done() string
	// MayDelete reports whether originals can be deleted at all (FR-8).
	MayDelete() bool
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
	Name     string   // the output's name, if the content decides it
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

func (t Images) OutputNames(name string) []string { return []string{t.FinalName(name)} }

func (t Images) FinalName(name string) string { // FC-3
	e := ".jpg"
	if t.Options.Format == "png" {
		e = ".png"
	}
	return img.OutputName(name, img.Convert, e)
}

func (Images) SourceName(string) string { return "" }
func (Images) Done() string             { return "already converted" }
func (Images) MayDelete() bool          { return true }
func (Images) Workers() int             { return img.Workers() }

func (t Images) Convert(ctx context.Context, in, tmp string, verify bool) (Outcome, error) {
	c, err := img.ConvertFile(ctx, in, tmp, t.Options, verify)
	var same *img.SameFormatError
	if errors.As(err, &same) {
		return Outcome{Skip: same.Error()}, nil
	}
	if err != nil {
		return Outcome{}, pictureError(ctx, err)
	}
	return Outcome{Keep: strings.Join(unique(c.Losses), "; "), Warnings: warnings(c)}, nil
}

func pictureError(ctx context.Context, err error) error {
	if ctx.Err() == nil {
		return message{img.Message(err), err}
	}
	return err
}

// warnings are what the report says of a written picture.
func warnings(c *img.Converted) []string {
	out := unique(c.Losses)
	if c.Note != "" {
		out = unique(append(out, c.Note))
	}
	return out
}

// --- Resize and Compress (Images), 7.3 ---------------------------------------

// Smaller resizes or compresses all supported pictures. Their originals always stay: what is lost can't be
// brought back (FS-3).
type Smaller struct{ Options img.Options }

func (Smaller) Picks(name string) bool         { return ImageExts[ext(name)] }
func (Smaller) SourceName(string) string       { return "" }
func (Smaller) MayDelete() bool                { return false }
func (Smaller) Workers() int                   { return img.Workers() }
func (t Smaller) FinalName(n string) string    { return t.OutputNames(n)[0] }
func (t Smaller) output(name, e string) string { return img.OutputName(name, t.Options.Tool, e) }

func (t Smaller) SkipName(name string) string {
	if hasSuffix(name, t.output("", "")) {
		return t.Done()
	}
	return ""
}

func (t Smaller) Done() string {
	if t.Options.Tool == img.Resize {
		return "already resized"
	}
	return "already compressed"
}

// OutputNames has two names when the content decides (FS-1): whether it is a PNG depends on the format when
// resizing (RS-4), and on transparency when compressing (IC-2), which a JPEG or an iPhone photo does not have.
func (t Smaller) OutputNames(name string) []string { // FS-1
	jpg, png := t.output(name, ".jpg"), t.output(name, ".png")
	switch e := ext(name); {
	case t.Options.Tool == img.Resize && e == ".png":
		return []string{png}
	case t.Options.Tool == img.Resize, e == ".jpg", e == ".jpeg", heicExts[e]:
		return []string{jpg}
	}
	return []string{jpg, png}
}

var numbered = regexp.MustCompile(` \(\d+\)$`) // IM-11

// hasSuffix reports whether a file is called like an output, "<name><suffix>.ext" or "<name><suffix> (n).ext".
// Its original can be gone or moved away, so the name alone counts: nothing loses quality twice (FS-2).
func hasSuffix(name, suffix string) bool {
	base := numbered.ReplaceAllString(strings.TrimSuffix(name, filepath.Ext(name)), "")
	n := len(base) - len(suffix)
	return n > 0 && strings.EqualFold(base[n:], suffix)
}

func (t Smaller) Convert(ctx context.Context, in, tmp string, verify bool) (Outcome, error) {
	if err := t.Options.Check(); err != nil {
		return Outcome{}, err
	}
	c, err := img.ConvertFile(ctx, in, tmp, t.Options, verify)
	if err != nil {
		return Outcome{}, pictureError(ctx, err)
	}
	o := Outcome{Name: t.output(filepath.Base(in), c.Ext), Keep: strings.Join(unique(c.Losses), "; "), Warnings: warnings(c)}
	if t.Options.Tool == img.Compress && size(tmp) >= size(in) { // IC-3
		o.Warnings = append(o.Warnings, wellOptimized)
	}
	return o, nil
}

const wellOptimized = "already well optimized"

// --- Compress (PDF), 7.4 -----------------------------------------------------

// SmallerPDF compresses PDFs, one at a time, as the pictures of one use all CPUs. Like Smaller, it never
// deletes originals.
type SmallerPDF struct {
	Opener     func(ctx context.Context, in string) (pdf.Info, error)
	Compressor func(ctx context.Context, in, out string) error
}

func (SmallerPDF) Picks(name string) bool      { return ext(name) == ".pdf" }
func (SmallerPDF) SourceName(string) string    { return "" }
func (SmallerPDF) Done() string                { return "already compressed" }
func (SmallerPDF) MayDelete() bool             { return false }
func (SmallerPDF) Workers() int                { return 1 }
func (t SmallerPDF) FinalName(n string) string { return t.OutputNames(n)[0] }

func (t SmallerPDF) SkipName(name string) string {
	if hasSuffix(name, "-compressed") {
		return t.Done()
	}
	return ""
}

func (SmallerPDF) OutputNames(name string) []string {
	return []string{strings.TrimSuffix(name, filepath.Ext(name)) + "-compressed.pdf"}
}

func (t SmallerPDF) Convert(ctx context.Context, in, tmp string, verify bool) (Outcome, error) {
	info, err := t.Opener(ctx, in)
	if err == nil {
		err = t.Compressor(ctx, in, tmp)
	}
	if err != nil {
		return Outcome{}, err
	}
	if verify {
		made, err := t.Opener(ctx, tmp)
		if err != nil {
			return Outcome{}, fmt.Errorf("the written PDF failed its check: %w", err)
		}
		if len(made.Pages) != len(info.Pages) {
			return Outcome{}, fmt.Errorf("the written PDF failed its check: %d pages instead of %d", len(made.Pages), len(info.Pages))
		}
	}
	var o Outcome
	for _, l := range []struct { // FS-5
		lost bool
		what string
	}{{info.Damaged, "a damaged part can't be read and is missing"}, {info.Signed, "the digital signature is lost"}, {info.Archive, "the mark as PDF/A is lost"}} {
		if l.lost {
			o.Warnings = append(o.Warnings, l.what)
		}
	}
	o.Keep = strings.Join(o.Warnings, "; ")
	if size(tmp) >= size(in) { // CP-4
		o.Warnings = append(o.Warnings, wellOptimized)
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
	// Rechecker names the checks that failed when in was converted to out (KO-2).
	Rechecker func(ctx context.Context, in, out, workRoot string) (failed []string, err error)
	WorkRoot  string // for Ghostscript's private folders
	Also      bool   // also convert files already marked PDF/A (FP-2)
}

func (PDFA) Picks(name string) bool    { return ext(name) == ".pdf" }
func (PDFA) SkipName(string) string    { return "" }
func (PDFA) Workers() int              { return 1 }
func (PDFA) FinalName(n string) string { return n } // FP-3

func (PDFA) Done() string    { return "already converted" }
func (PDFA) MayDelete() bool { return true }

func (PDFA) SourceName(name string) string {
	if base, ok := strings.CutSuffix(strings.ToLower(name), "-pdfa.pdf"); ok && base != "" {
		return name[:len(name)-len("-pdfa.pdf")] + ".pdf"
	}
	return ""
}

func (PDFA) OutputNames(name string) []string {
	return []string{strings.TrimSuffix(name, filepath.Ext(name)) + "-pdfa.pdf"}
}

const checkFailed = "the new file may not be valid PDF/A, a check failed: "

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
	o := Outcome{Warnings: []string{}}
	for _, w := range a.Warnings {
		if !strings.HasPrefix(w, pdfa.AlreadyMarked) { // it was asked for (FP-2)
			o.Warnings = append(o.Warnings, w)
		}
	}
	keep := append([]string{}, a.Losses...) // FP-5
	if len(r.Failed) > 0 {                  // FP-4
		failed := checkFailed + strings.Join(r.Failed, ", ")
		o.Warnings = append(o.Warnings, failed)
		keep = append([]string{failed}, keep...)
	}
	o.Keep = strings.Join(keep, "; ")
	return o, nil
}
