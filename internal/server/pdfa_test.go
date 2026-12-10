package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/pdfa"
)

// fakePDFA stands in for Ghostscript: Convert copies the input, or waits
// for cancel when block is set.
type fakePDFA struct {
	block   bool
	started chan struct{}
}

func (fakePDFA) Analyze(_ context.Context, in string) (*pdfa.Analysis, error) {
	return &pdfa.Analysis{Version: "1.4", Pages: 5, Blocking: []string{}, Warnings: []string{"Scripts are removed."}}, nil
}

func (p fakePDFA) Convert(ctx context.Context, in, out, work string) (*pdfa.Result, error) {
	if p.block {
		close(p.started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	b, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	return &pdfa.Result{Pages: 5, Failed: []string{}}, os.WriteFile(out, b, 0o600)
}

func TestPDFAOffUnlessExperimental(t *testing.T) {
	f := newFixture(t)
	f.s.pdfa = fakePDFA{}
	if w := f.do("GET", "/js/features.js", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "experimental = false") {
		t.Errorf("features.js: %d %q", w.Code, w.Body)
	}
	in := f.openFiles(fivePages)
	out := f.saveAs(in[0].Handle, filepath.Join(f.dir, "a.pdf"), "pdfa")
	w := f.do("POST", "/api/jobs", map[string]any{"tool": "pdfa", "inputs": []string{in[0].Handle}, "output": out.Handle})
	if w.Code != 400 {
		t.Errorf("pdfa job without -experimental: %d", w.Code)
	}

	f.s.opts.Experimental = true
	if w := f.do("GET", "/js/features.js", nil); !strings.Contains(w.Body.String(), "experimental = true") {
		t.Errorf("features.js: %q", w.Body)
	}
}

func TestPDFAFlow(t *testing.T) {
	f := newFixture(t)
	f.s.pdfa = fakePDFA{}
	f.s.opts.Experimental = true
	in := f.openFiles(fivePages)

	w := f.do("POST", "/api/pdf/analyze", map[string]string{"handle": in[0].Handle})
	if w.Code != 200 {
		t.Fatalf("analyze: %d %s", w.Code, w.Body)
	}
	if a := decode[pdfa.Analysis](t, w); a.Pages != 5 || len(a.Warnings) != 1 {
		t.Errorf("analysis: %+v", a)
	}
	if w := f.do("POST", "/api/pdf/analyze", map[string]string{"handle": "nope"}); w.Code != 400 {
		t.Errorf("analyze unknown handle: %d", w.Code)
	}

	outPath := filepath.Join(f.dir, "five-pages-pdfa.pdf")
	out := f.saveAs(in[0].Handle, outPath, "pdfa")
	w = f.do("POST", "/api/jobs", map[string]any{"tool": "pdfa", "inputs": []string{in[0].Handle}, "output": out.Handle})
	if w.Code != 202 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	j := f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Result["pages"] != float64(5) {
		t.Fatalf("job: %+v", j)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Errorf("no output: %v", err)
	}
}

// TestCancelJob: a cancelled job ends as failed, "Cancelled.", and nothing
// is written (PA-8).
func TestCancelJob(t *testing.T) {
	f := newFixture(t)
	started := make(chan struct{})
	f.s.pdfa = fakePDFA{block: true, started: started}
	f.s.opts.Experimental = true
	in := f.openFiles(fivePages)
	outPath := filepath.Join(f.dir, "cancelled.pdf")
	out := f.saveAs(in[0].Handle, outPath, "pdfa")
	w := f.do("POST", "/api/jobs", map[string]any{"tool": "pdfa", "inputs": []string{in[0].Handle}, "output": out.Handle})
	if w.Code != 202 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	id := decode[job](t, w).ID
	<-started
	if w := f.do("POST", "/api/jobs/"+id+"/cancel", nil); w.Code != 204 {
		t.Fatalf("cancel: %d", w.Code)
	}
	j := f.wait(id)
	if j.State != stateFailed || j.Error != "Cancelled." {
		t.Fatalf("job: %+v", j)
	}
	if _, err := os.Stat(outPath); err == nil {
		t.Error("output written despite cancel")
	}
	if w := f.do("POST", "/api/jobs/nope/cancel", nil); w.Code != 404 {
		t.Errorf("cancel unknown: %d", w.Code)
	}
}
