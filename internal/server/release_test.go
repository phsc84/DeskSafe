package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/folderrun"
)

func (f *fixture) upload(name string, data []byte) file {
	f.t.Helper()
	w := f.do("POST", "/api/upload", data, func(r *http.Request) { r.Header.Set("X-File-Name", name) })
	if w.Code != 200 {
		f.t.Fatal(w.Code, w.Body)
	}
	return decode[file](f.t, w)
}

func TestRelease(t *testing.T) { // AC-4
	f := newFixture(t)
	data, err := os.ReadFile(fivePages)
	if err != nil {
		t.Fatal(err)
	}
	a, b := f.upload("a.pdf", data), f.upload("b.pdf", data)
	opened := f.openFiles(fivePages)[0]
	drops := func() int { d, _ := filepath.Glob(filepath.Join(f.s.tempDir, "u*", "*.pdf")); return len(d) }
	if drops() != 2 {
		t.Fatal(drops())
	}
	if w := f.do("POST", "/api/files/release", map[string]any{"handles": []string{a.Handle, opened.Handle, "nope"}}); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	if drops() != 1 {
		t.Errorf("%d dropped files left", drops())
	}
	if _, err := os.Stat(fivePages); err != nil {
		t.Fatal("the user's own file is gone")
	}
	if _, ok := lookup[pdfFile](f.s, a.Handle); ok {
		t.Error("still known")
	}
	if _, ok := lookup[pdfFile](f.s, b.Handle); !ok {
		t.Error("another file is gone")
	}
}

func TestLookupByKind(t *testing.T) { // AC-3
	f := newFixture(t)
	p := register(f.s, &pdfFile{input: input{base: baseOf("/x/a.pdf")}})
	if g, ok := lookup[pdfFile](f.s, p.Handle); !ok || g.path != "/x/a.pdf" || g.Name != "a.pdf" {
		t.Errorf("%+v %v", g, ok)
	}
	if _, ok := lookup[outputFile](f.s, p.Handle); ok {
		t.Error("an input passes for an output")
	}
	if _, ok := lookup[pdfFile](f.s, ""); ok {
		t.Error("empty handle")
	}
}

func TestOnlyLastJobsAreKept(t *testing.T) {
	f := newFixture(t)
	var first string
	for i := range maxJobs + 2 {
		w := f.do("POST", "/api/ping", nil)
		f.s.start(w, "test", folderrun.Progress{}, func(context.Context, *reporter) (map[string]any, error) { return nil, nil })
		if i == 0 {
			first = f.s.job.ID
		}
		for f.s.busy() {
			time.Sleep(time.Millisecond)
		}
	}
	if len(f.s.jobs) != maxJobs || f.s.jobs[first] != nil {
		t.Errorf("%d jobs", len(f.s.jobs))
	}
}
