package pdfa

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/ghostscript"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/wasmrt"
)

const (
	// MaxInput is the largest PDF that is converted (PA-7): input, output
	// and Ghostscript's working memory all have to fit.
	MaxInput = 200 << 20
	// Timeout stops a conversion that runs too long (PA-9).
	Timeout = 10 * time.Minute
)

//go:embed PDFA_def.ps
var pdfaDef []byte

// Result of a conversion (PU-5, CK-2).
type Result struct {
	Pages  int
	Failed []string // basic checks that failed (CK-1); empty: all passed
}

// ErrTimeout says that the conversion took longer than Timeout (PA-9).
var ErrTimeout = errors.New("stopped after 10 minutes")

// Convert writes in as PDF/A-2b to out (PA-3). workRoot is where a private
// work folder is made for Ghostscript, the only folder it can reach (TP-9);
// it is removed afterwards. The original is only read (PA-11).
func Convert(ctx context.Context, in, out, workRoot string) (*Result, error) {
	fi, err := os.Stat(in)
	if err != nil {
		return nil, err
	}
	if fi.Size() > MaxInput {
		return nil, errors.New(strings.TrimSuffix(tooLarge(fi.Size()), "."))
	}
	work, err := os.MkdirTemp(workRoot, "pdfa-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	before, err := read(ctx, in) // nil if it is broken; Ghostscript repairs many files
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := os.WriteFile(filepath.Join(work, "PDFA_def.ps"), definition(before), 0o600); err != nil {
		return nil, err
	}
	source, letters, err := prepared(ctx, in, work, before)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	told := &said{}
	err = ghostscript.Run(ctx, ghostscript.Job{
		Said: told,
		Args: []string{
			"-sDEVICE=pdfwrite", "-dPDFA=2", "-dPDFACompatibilityPolicy=1",
			"-sColorConversionStrategy=RGB",
			"-dAutoRotatePages=/None", // else it turns pages until most of their text is upright (SF-77)
			// veraPDF rejects pdfwrite's object and xref streams under
			// PDF/A-2 rule 6.1.7.1-1; without them the output passes.
			"-dWriteObjStms=false", "-dWriteXRefStm=false",
			"-sOutputFile=/work/out.pdf",
			"/work/PDFA_def.ps", "/work/in.pdf",
		},
		Dir:      work,
		ReadOnly: map[string]string{"in.pdf": source},
	})
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, ErrTimeout
	case err != nil:
		return nil, conversionError(err)
	}

	result := filepath.Join(work, "out.pdf")
	if err := pdf.DropEmpty(result); err != nil {
		return nil, err
	}
	if err := pdf.Restore(ctx, result, letters); err != nil {
		return nil, fmt.Errorf("the letters can't be kept: %w", err)
	}
	if err := deliver(result, out); err != nil {
		return nil, err
	}
	r, err := check(ctx, before, out)
	if err == nil && told.incomplete() {
		r.Failed = append(r.Failed, "the PDF has errors, so something may be missing")
	}
	return r, err
}

// prepared returns the file that Ghostscript reads: a copy in work if it would show in itself something else than
// other programs, or forget its letters (PA-12, PA-14), else in itself, which is read in place and never changed (PA-11).
func prepared(ctx context.Context, in, work string, before *facts) (source string, letters pdf.Letters, err error) {
	if before == nil || !before.layers && !before.form && before.looks.Lost == 0 && before.looks.Mute == 0 && !before.attachments {
		return in, nil, nil
	}
	plain := filepath.Join(work, "plain.pdf")
	written, letters, err := pdf.Plain(ctx, in, plain)
	if err != nil { // without it, what is hidden could be seen (SF-73), and fields be wrong or missing (SF-74, SF-78)
		return "", nil, fmt.Errorf("the hidden layers, the form or the letters can't be kept, or the attachments not removed: %w", err)
	}
	if !written {
		return in, nil, nil
	}
	return plain, letters, nil
}

// definition is the definition file for a document. Without its date, the output would say that the document was
// created today (SF-60).
func definition(f *facts) []byte {
	first := withoutLoss
	if f != nil && !f.lossless {
		first = goodJPEG
	}
	if f != nil && f.created != "" {
		first += "[ /CreationDate (" + f.created + ") /DOCINFO pdfmark\n"
	}
	return append([]byte(first), pdfaDef...)
}

// conversionError is "Conversion failed (Ghostscript error)" plus
// Ghostscript's last error line (PA-10).
func conversionError(err error) error {
	var exit *wasmrt.ExitError
	if errors.As(err, &exit) && exit.Stderr != "" {
		return fmt.Errorf("conversion failed (Ghostscript error): %s", lastLine(exit.Stderr))
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("conversion failed (Ghostscript error): %w", err)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return s
}

// check runs the basic checks of CK-1 on the output of the document before.
func check(ctx context.Context, before *facts, out string) (*Result, error) {
	o, err := read(ctx, out)
	if err != nil {
		return nil, fmt.Errorf("the converted file can't be read: %w", err)
	}
	r := &Result{Pages: o.pages, Failed: []string{}}
	fail := func(ok bool, what string) {
		if !ok {
			r.Failed = append(r.Failed, what)
		}
	}
	fail(o.claim != nil && o.claim.Part == 2 && o.claim.Conformance == "B", "PDF/A-2b identification")
	fail(o.outputIntent, "output intent")
	fail(o.unembedded == 0, "all fonts embedded")
	fail(!o.encrypted, "no encryption")
	fail(!o.javaScript, "no scripts")
	fail(!o.attachments, "no attachments")
	fail(!o.objectStreams, "no object streams")
	if before != nil { // a broken input has no page count to compare
		fail(before.pages == o.pages, fmt.Sprintf("page count (%d → %d)", before.pages, o.pages))
	}
	fail(o.looks.Unfit == 0, "notes and links as PDF/A allows them")
	fail(o.looks.Shapeless == 0, "a shape for every letter")
	fail(o.looks.Unreadable == 0 || before != nil && before.looks.Unreadable > 0, "text that can be searched")
	return r, nil
}

// Recheck names the checks that failed when in was converted to out, perhaps weeks ago (SPEC-folders KO-2). What
// Ghostscript couldn't read is written nowhere, so in is converted once more, and that file thrown away.
func Recheck(ctx context.Context, in, out, workRoot string) (failed []string, err error) {
	work, err := os.MkdirTemp(workRoot, "recheck-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	again, err := Convert(ctx, in, filepath.Join(work, "again.pdf"), workRoot)
	if err != nil {
		return nil, err
	}
	before, err := read(ctx, in) // nil if it is broken, as in Convert
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r, err := check(ctx, before, out)
	if err != nil {
		return nil, err
	}
	for _, f := range again.Failed {
		if !slices.Contains(r.Failed, f) {
			r.Failed = append(r.Failed, f)
		}
	}
	return r.Failed, nil
}

// deliver copies what Ghostscript wrote to the output.
func deliver(src, dst string) error {
	s, err := os.Open(src)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("Ghostscript wrote no output")
	}
	if err != nil {
		return err
	}
	defer s.Close()
	d, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(d, s); err != nil {
		d.Close()
		return err
	}
	return d.Close()
}
