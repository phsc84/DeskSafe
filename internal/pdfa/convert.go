package pdfa

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/wasmrt"
	"github.com/phsc84/desksafe/third_party/ghostscript"
)

const (
	// MaxInput is the largest PDF that is converted (PA-7): input, output
	// and Ghostscript's working memory all have to fit.
	MaxInput = 200 << 20
	// Timeout stops a conversion that runs too long (PA-9).
	Timeout = 10 * time.Minute
	// memoryLimit for one Ghostscript instance (PA-5).
	memoryLimit = 1 << 30
)

//go:embed PDFA_def.ps
var pdfaDef []byte

// gs is Ghostscript, compiled on first use and shared by every conversion
// (PA-5). Ghostscript uses setjmp/longjmp, compiled to exception handling.
var gs = wasmrt.New("Ghostscript", ghostscript.Wasm, wasmrt.Options{
	ExceptionHandling: true,
	MemoryLimit:       memoryLimit,
})

// Prepare compiles Ghostscript ahead of the first conversion.
func Prepare() error { return gs.Compile() }

// Result of a conversion (PU-5, CK-2).
type Result struct {
	Pages  int      `json:"pages"`
	Failed []string `json:"failed"` // basic checks that failed (CK-1); empty: all passed
}

// ErrTimeout: the conversion took longer than Timeout (PA-9).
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
	if err := os.WriteFile(filepath.Join(work, "PDFA_def.ps"), pdfaDef, 0o600); err != nil {
		return nil, err
	}
	if err := copyFile(in, filepath.Join(work, "in.pdf")); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	err = gs.Run(ctx, wasmrt.Command{
		Args: []string{"gs",
			"-dSAFER", "-dBATCH", "-dNOPAUSE", "-dQUIET",
			"-sDEVICE=pdfwrite", "-dPDFA=2", "-dPDFACompatibilityPolicy=1",
			"-sColorConversionStrategy=RGB",
			// veraPDF rejects pdfwrite's object and xref streams under
			// PDF/A-2 rule 6.1.7.1-1; without them the output passes.
			"-dWriteObjStms=false", "-dWriteXRefStm=false",
			"--permit-file-read=/work/",
			"-sOutputFile=/work/out.pdf",
			"/work/PDFA_def.ps", "/work/in.pdf",
		},
		Env:     map[string]string{"TMPDIR": "/work"},
		HostDir: work, GuestDir: "/work",
	})
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, ErrTimeout
	case err != nil:
		return nil, conversionError(err)
	}

	if err := copyFile(filepath.Join(work, "out.pdf"), out); err != nil {
		return nil, fmt.Errorf("Ghostscript wrote no output: %w", err)
	}
	return check(ctx, in, out)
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

// check runs the basic checks of CK-1 on the output.
func check(ctx context.Context, in, out string) (*Result, error) {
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
	if i, err := read(ctx, in); err == nil { // a broken input has no page count to compare
		fail(i.pages == o.pages, fmt.Sprintf("page count (%d → %d)", i.pages, o.pages))
	}
	return r, nil
}

func copyFile(src, dst string) error {
	s, err := os.Open(src)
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
