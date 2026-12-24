package ghostscript

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"testing"
	"time"
)

const fivePages = "../pdf/testdata/five-pages.pdf"

func TestMain(m *testing.M) {
	if err := Prepare(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// TestReadOnly: the module reads a file in place and can't change it, even
// when told to write to it (SPEC-pdfa PA-11).
func TestReadOnly(t *testing.T) {
	want, err := os.ReadFile(fivePages)
	if err != nil {
		t.Fatal(err)
	}
	orig := filepath.Join(t.TempDir(), "Original ünï.pdf")
	if err := os.WriteFile(orig, want, 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"in.pdf": orig, "target.pdf": orig}
	dir := t.TempDir()
	if err := Run(context.Background(), Job{Dir: dir, ReadOnly: files, Args: []string{
		"-sDEVICE=pdfwrite", "-sOutputFile=/work/out.pdf", "/work/in.pdf"}}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "out.pdf")); err != nil || fi.Size() == 0 {
		t.Errorf("no output: %v", err)
	}
	if err := Run(context.Background(), Job{Dir: t.TempDir(), ReadOnly: files, Args: []string{
		"-sDEVICE=pdfwrite", "-sOutputFile=/work/target.pdf", "/work/in.pdf"}}); err == nil {
		t.Error("writing to a read-only file worked")
	}
	// A program that tries harder: delete and overwrite.
	ps := filepath.Join(t.TempDir(), "x.ps")
	os.WriteFile(ps, []byte(`{(/work/in.pdf) deletefile} stopped {(/work/in.pdf) (w) file (gone) writestring} stopped quit`), 0o600)
	files["x.ps"] = ps
	Run(context.Background(), Job{Dir: t.TempDir(), ReadOnly: files, Args: []string{"-dNOSAFER", "-sDEVICE=nullpage", "/work/x.ps"}}) //nolint:errcheck // may fail
	if got, err := os.ReadFile(orig); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("the original was changed: %v", err)
	}
}

// TestClosed: each output file is reported when it is complete, before the
// run ends (SPEC-preview PD-3).
func TestClosed(t *testing.T) {
	in, _ := filepath.Abs(fivePages)
	dir := t.TempDir()
	var closed []string
	err := Run(context.Background(), Job{Dir: dir, ReadOnly: map[string]string{"in.pdf": in}, Closed: func(name string) {
		if filepath.Ext(name) == ".pdf" {
			closed = append(closed, name)
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Error(err)
			}
		}
	}, Args: []string{"-sDEVICE=pdfwrite", "-sOutputFile=/work/p%d.pdf", "/work/in.pdf"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"p1.pdf", "p5.pdf"} {
		if !slices.Contains(closed, n) {
			t.Errorf("%s not reported: %v", n, closed)
		}
	}
}

// TestCancel: a cancelled run ends soon, wherever it is (SPEC-pdfa PA-8).
func TestCancel(t *testing.T) {
	in, _ := filepath.Abs(fivePages)
	args := []string{"-sDEVICE=pdfwrite", "-dPDFA=2", "-sOutputFile=/work/out.pdf"}
	for range 60 { // far more work than the longest wait below
		args = append(args, "/work/in.pdf")
	}
	for _, after := range []time.Duration{0, 50 * time.Millisecond, 200 * time.Millisecond} {
		ctx, cancel := context.WithCancel(context.Background())
		var at time.Time
		time.AfterFunc(after, func() { at = time.Now(); cancel() })
		err := Run(ctx, Job{Dir: t.TempDir(), ReadOnly: map[string]string{"in.pdf": in}, Args: args})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("after %v: %v", after, err)
		}
		if d := time.Since(at); d > 3*time.Second {
			t.Errorf("cancelled after %v: took %v to end", after, d)
		} else {
			t.Logf("cancelled after %v: ended %v later", after, d)
		}
	}
}

// TestRunaway: a program that computes for ever without touching a file is
// left alone after a while, so the caller goes on.
func TestRunaway(t *testing.T) {
	if testing.Short() {
		t.Skip("takes over 5 s and leaves a busy thread")
	}
	ps := filepath.Join(t.TempDir(), "loop.ps")
	if err := os.WriteFile(ps, []byte("0 1 100000000 { pop } for quit"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Go can't interrupt compiled WebAssembly. A garbage collection that starts now would wait for the loop, and
	// everything else for it (SPEC-thirdparty TP-8).
	if err := Prepare(); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Run(ctx, Job{Dir: t.TempDir(), ReadOnly: map[string]string{"loop.ps": ps}, Args: []string{"-sDEVICE=nullpage", "/work/loop.ps"}})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 8*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}
