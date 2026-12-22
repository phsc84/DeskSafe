package server

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/pdf"
)

// brokenPDF has a bug in reading and in merging.
type brokenPDF struct{ realPDF }

func (brokenPDF) Open(context.Context, string) (pdf.Info, error) { panic("bug in reading") }
func (brokenPDF) Merge(context.Context, []string, string, bool) error {
	panic("bug in merging")
}

// A panic in a request is an error answer, not a closed connection, which
// the page takes for the end of DeskSafe (UI-10).
func TestPanicInRequest(t *testing.T) {
	f := newFixture(t)
	f.s.pdf = brokenPDF{}
	f.dlg.open = [][]string{{fivePages}}
	w := f.do("POST", "/api/dialog/open", map[string]any{})
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "bug in reading") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := f.do("POST", "/api/ping", nil); w.Code != http.StatusOK {
		t.Errorf("ping afterwards: %d", w.Code)
	}
}

// A panic in a job ends the job, not the program.
func TestPanicInJob(t *testing.T) {
	f := newFixture(t)
	in, err := filepath.Abs(fivePages)
	if err != nil {
		t.Fatal(err)
	}
	a := register(f.s, &pdfFile{input: input{base: baseOf(in)}})
	out := register(f.s, &outputFile{baseOf(filepath.Join(f.dir, "out.pdf"))})
	f.s.pdf = brokenPDF{}
	w := f.do("POST", "/api/jobs", map[string]any{"tool": "merge", "inputs": []string{a.Handle, a.Handle}, "output": out.Handle})
	if w.Code != http.StatusAccepted {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	id := decode[job](t, w).ID
	for range 200 {
		j := decode[job](t, f.do("GET", "/api/jobs/"+id, nil))
		if j.State != stateRunning {
			if j.State != stateFailed || !strings.Contains(j.Error, "bug in merging") {
				t.Errorf("%s %q", j.State, j.Error)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the job is still running")
}
