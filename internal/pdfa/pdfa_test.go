package pdfa

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/ghostscript"
)

const fivePages = "../pdf/testdata/five-pages.pdf"

func TestParseClaim(t *testing.T) {
	for _, tc := range []struct {
		xmp  string
		want string
	}{
		{`<rdf:Description pdfaid:part='2' pdfaid:conformance='B'/>`, "PDF/A-2b"},
		{`<pdfaid:part>1</pdfaid:part><pdfaid:conformance>A</pdfaid:conformance>`, "PDF/A-1a"},
		{`<rdf:Description pdfaid:part="3"/>`, "PDF/A-3"},
	} {
		c := parseClaim([]byte(tc.xmp))
		if c == nil || c.String() != tc.want {
			t.Errorf("%s: got %v, want %s", tc.xmp, c, tc.want)
		}
	}
	if c := parseClaim([]byte(`<x:xmpmeta/>`)); c != nil {
		t.Errorf("no claim expected, got %v", c)
	}
}

func TestAnalyze(t *testing.T) {
	a, err := Analyze(context.Background(), fivePages)
	if err != nil {
		t.Fatal(err)
	}
	if a.Pages != 5 || a.Version == "" || a.Size == 0 {
		t.Errorf("unexpected analysis: %+v", a)
	}
	if len(a.Blocking) != 0 || a.PDFA != nil {
		t.Errorf("unexpected blocking or claim: %+v", a)
	}
}

func TestAnalyzeUnreadable(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.pdf")
	if err := os.WriteFile(bad, []byte("%PDF-1.4\nnot really a PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := Analyze(context.Background(), bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Blocking) != 0 || len(a.Warnings) != 1 { // AN-2: Ghostscript may still repair it
		t.Errorf("unexpected analysis: %+v", a)
	}
}

// TestConvert runs Ghostscript in wazero: the output claims PDF/A-2b and
// passes every basic check (CK-1).
func TestConvert(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs Ghostscript")
	}
	out := filepath.Join(t.TempDir(), "out.pdf")
	start := time.Now()
	r, err := Convert(context.Background(), fivePages, out, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("converted in %v", time.Since(start))
	if len(r.Failed) != 0 {
		t.Errorf("checks failed: %s", strings.Join(r.Failed, ", "))
	}
	if r.Pages != 5 {
		t.Errorf("pages = %d, want 5", r.Pages)
	}
	a, err := Analyze(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if a.PDFA == nil || a.PDFA.String() != "PDF/A-2b" {
		t.Errorf("output claims %v, want PDF/A-2b", a.PDFA)
	}
}

// TestConvertCancel: cancel stops Ghostscript and nothing is written (PA-8).
func TestConvertCancel(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs Ghostscript")
	}
	if err := ghostscript.Prepare(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	out := filepath.Join(t.TempDir(), "out.pdf")
	work := t.TempDir()
	_, err := Convert(ctx, fivePages, out, work)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("output written despite cancel")
	}
	if left, _ := os.ReadDir(work); len(left) != 0 {
		t.Errorf("work folder not cleaned up: %v", left)
	}
}

// TestConvertBroken: a file Ghostscript can't read ends as an error, not a
// crash (PA-10).
func TestConvertBroken(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs Ghostscript")
	}
	bad := filepath.Join(t.TempDir(), "bad.pdf")
	if err := os.WriteFile(bad, []byte("this is not a PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Convert(context.Background(), bad, filepath.Join(t.TempDir(), "out.pdf"), t.TempDir())
	if err == nil {
		t.Fatal("no error for a file that isn't a PDF")
	}
	t.Logf("as expected: %v", err)
}

func TestMissingFonts(t *testing.T) {
	if !missing("TrueType", false) || missing("TrueType", true) || missing("Type3", false) {
		t.Error("only fonts without their shapes in the file are missing")
	}
}

func TestTooLargeMessage(t *testing.T) {
	if got := tooLarge(300 << 20); got != "Too large: 300 MB, limit 200 MB." {
		t.Errorf("got %q", got)
	}
}

// TestDeliver: only a missing output is Ghostscript's fault, not a folder that can't be written to (PA-10).
func TestDeliver(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "out.pdf")
	if err := deliver(src, filepath.Join(dir, "a.pdf")); err == nil || !strings.Contains(err.Error(), "no output") {
		t.Errorf("no output: %v", err)
	}
	if err := os.WriteFile(src, []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := deliver(src, filepath.Join(dir, "gone", "a.pdf")); err == nil || strings.Contains(err.Error(), "Ghostscript") {
		t.Errorf("no folder: %v", err)
	}
	if err := deliver(src, filepath.Join(dir, "a.pdf")); err != nil {
		t.Error(err)
	}
}
