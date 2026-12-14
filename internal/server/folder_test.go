package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/folderrun"
)

type resultsPage struct {
	Rows  []folderrun.Row
	Total int
}

// folderFixture has a folder with PDFs, an input handle for it and fake
// originals that are removed instead of recycled.
type folderFixture struct {
	*fixture
	root, in string
	recycled []string
	noBin    bool
}

func newFolderFixture(t *testing.T, names ...string) *folderFixture {
	f := &folderFixture{fixture: newFixture(t)}
	f.s.opts.Experimental, f.s.opts.ExperimentalDelete = true, true
	f.s.pdfa = fakePDFA{}
	f.s.originals = func() (folderrun.Originals, func()) {
		return folderrun.Originals{
			Recycle: func(p string) error {
				if f.noBin {
					return errors.New("no bin")
				}
				f.recycled = append(f.recycled, filepath.Base(p))
				return os.Remove(p)
			},
			NoBin: func(string) (string, bool) { return `\\NAS\Docs`, f.noBin },
		}, func() {}
	}
	f.root = filepath.Join(f.dir, "docs")
	for _, n := range names {
		p := filepath.Join(f.root, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f.in = f.folder(f.root, "input")
	return f
}

func (f *folderFixture) folder(path, purpose string) string {
	f.t.Helper()
	f.dlg.open = append(f.dlg.open, []string{path})
	w := f.do("POST", "/api/dialog/folder", map[string]any{"purpose": purpose})
	if w.Code != 200 {
		f.t.Fatalf("folder: %d %s", w.Code, w.Body)
	}
	return decode[struct{ Folder file }](f.t, w).Folder.Handle
}

func (f *folderFixture) req(extra map[string]any) map[string]any {
	m := map[string]any{"tool": "pdfa", "inputFolder": f.in, "output": "beside", "subfolders": true, "skipExisting": true}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func (f *folderFixture) run(path string, extra map[string]any) job {
	f.t.Helper()
	w := f.do("POST", path, f.req(extra))
	if w.Code != 202 {
		f.t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	return f.wait(decode[job](f.t, w).ID)
}

func (f *folderFixture) exists(name string) bool {
	_, err := os.Stat(filepath.Join(f.root, name))
	return err == nil
}

func TestFolderFlow(t *testing.T) {
	f := newFolderFixture(t, "a.pdf", "sub/b.pdf", "sub/b-pdfa.pdf", "c.txt")
	j := f.run("/api/scan", nil)
	if j.State != stateDone || j.Result["files"] != float64(1) || j.Result["folders"] != float64(1) ||
		j.Result["skipped"].(map[string]any)["already converted"] != float64(1) {
		t.Fatalf("scan: %+v", j)
	}

	j = f.run("/api/jobs", nil)
	if j.State != stateDone || j.Progress.Converted != 1 || j.Progress.Skipped != 2 || j.Progress.Total != 3 || j.Results != nil {
		t.Fatalf("run: %+v %+v", j, j.Progress)
	}
	if !f.exists("a-pdfa.pdf") || !f.exists("a.pdf") || len(f.recycled) != 0 {
		t.Error("a run without deleteOriginals deleted something, or wrote nothing")
	}
	// Show in Explorer shows the folder.
	if f.do("POST", "/api/reveal", map[string]any{"handle": j.Output.Handle}).Code != 204 || f.dlg.revealed[0] != f.root {
		t.Errorf("reveal: %v", f.dlg.revealed)
	}

	// Results per file.
	get := func(q string) resultsPage {
		w := f.do("GET", "/api/jobs/"+j.ID+"/results"+q, nil)
		if w.Code != 200 {
			t.Fatalf("results%s: %d %s", q, w.Code, w.Body)
		}
		return decode[resultsPage](t, w)
	}
	if p := get(""); p.Total != 3 || len(p.Rows) != 3 || strings.Contains(p.Rows[0].Path, f.dir) {
		t.Errorf("results: %+v", p)
	}
	if p := get("?offset=2&limit=5"); p.Total != 3 || len(p.Rows) != 1 {
		t.Errorf("last page: %+v", p)
	}
	if p := get("?offset=9"); p.Total != 3 || len(p.Rows) != 0 {
		t.Errorf("past the end: %+v", p)
	}
	if p := get("?group=skipped"); p.Total != 2 || p.Rows[1].Reason != "already converted" {
		t.Errorf("skipped: %+v", p)
	}
	for _, q := range []string{"?limit=1001", "?limit=0", "?offset=-1", "?offset=x", "?group=x"} {
		if w := f.do("GET", "/api/jobs/"+j.ID+"/results"+q, nil); w.Code != 400 {
			t.Errorf("results%s: %d", q, w.Code)
		}
	}

	// The report (FR-23).
	if w := f.do("POST", "/api/jobs/"+j.ID+"/report", nil); !strings.Contains(w.Body.String(), "cancelled") {
		t.Errorf("cancelled report: %s", w.Body)
	}
	csv := filepath.Join(f.dir, "report.csv")
	f.dlg.save = []string{csv}
	if w := f.do("POST", "/api/jobs/"+j.ID+"/report", nil); w.Code != 200 {
		t.Fatalf("report: %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(csv); strings.Count(string(b), "\n") != 4 {
		t.Errorf("report: %q", b)
	}
	if s := f.dlg.saved[len(f.dlg.saved)-1]; !strings.HasPrefix(filepath.Base(s), "DeskSafe-pdfa-2") || filepath.Ext(s) != ".csv" {
		t.Errorf("suggested name %q", s)
	}

	// A scan keeps the report, a new run replaces it (FR-24).
	old := j.ID
	f.run("/api/scan", nil)
	get("")
	f.run("/api/jobs", nil)
	if w := f.do("GET", "/api/jobs/"+old+"/results", nil); w.Code != 404 {
		t.Errorf("results of an earlier run: %d", w.Code)
	}
}

func TestFolderDelete(t *testing.T) { // FR-10, FR-12a, FR-25
	f := newFolderFixture(t, "a.pdf", "keep.txt")
	j := f.run("/api/jobs", map[string]any{"deleteOriginals": true})
	if j.Progress.Recycled != 1 || len(f.recycled) != 1 || !f.exists("a.pdf") || f.exists("a-pdfa.pdf") || !f.exists("keep.txt") {
		t.Errorf("recycled %v, %+v", f.recycled, j.Progress)
	}

	// Permanent deletion needs both the missing bin and the confirmation.
	f = newFolderFixture(t, "a.pdf")
	f.noBin = true
	if s := f.run("/api/scan", nil); s.Result["noRecycleBin"].([]any)[0].(map[string]any)["drive"] != `\\NAS\Docs` {
		t.Errorf("scan: %+v", s.Result)
	}
	j = f.run("/api/jobs", map[string]any{"deleteOriginals": true, "skipExisting": false})
	if j.Progress.DeletedPermanently != 0 || j.Progress.Kept != 1 {
		t.Errorf("not confirmed: %+v", j.Progress)
	}
	os.Remove(filepath.Join(f.root, "a-pdfa.pdf"))
	j = f.run("/api/jobs", map[string]any{"deleteOriginals": true, "deletePermanently": true})
	if j.Progress.DeletedPermanently != 1 {
		t.Errorf("confirmed: %+v", j.Progress)
	}
}

// TestFolderHandles: every wrong use of handles and options is refused, and
// nothing is deleted (SEC-6, FR-25).
func TestFolderHandles(t *testing.T) {
	f := newFolderFixture(t, "a.pdf")
	out := f.folder(f.root, "output")
	pdf := f.openFiles(fivePages)[0].Handle
	save := f.saveAs(pdf, filepath.Join(f.dir, "x.pdf"), "pdfa").Handle
	for name, extra := range map[string]map[string]any{
		"output handle as input":       {"inputFolder": out},
		"input handle as output":       {"output": f.in},
		"file handle as input folder":  {"inputFolder": pdf},
		"path as input folder":         {"inputFolder": f.root},
		"path as output":               {"output": f.root},
		"saved file as output":         {"output": save},
		"no output":                    {"output": ""},
		"files and folder":             {"inputs": []string{pdf}},
		"resize":                       {"tool": "resize", "options": map[string]any{"percent": 50}},
		"merge":                        {"tool": "merge"},
		"convert without options":      {"tool": "convert"},
		"convert with a wrong filter":  {"tool": "convert", "filter": "x", "options": map[string]any{"format": "png"}},
		"permanently without deleting": {"deletePermanently": true},
	} {
		if w := f.do("POST", "/api/jobs", f.req(extra)); w.Code != 400 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	// An input folder isn't a file, and not an output of the file tools.
	for name, body := range map[string]map[string]any{
		"folder as file":         {"tool": "pdfa", "inputs": []string{f.in}, "output": save},
		"folder as picture":      {"tool": "convert", "inputs": []string{f.in}, "output": "beside", "options": map[string]any{"format": "png"}},
		"input folder as output": {"tool": "pdfa", "inputs": []string{pdf}, "output": f.in},
	} {
		if w := f.do("POST", "/api/jobs", body); w.Code != 400 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := f.do("POST", "/api/pdf/analyze", map[string]any{"handle": f.in}); w.Code != 400 {
		t.Errorf("analyze a folder: %d", w.Code)
	}
	if w := f.do("POST", "/api/dialog/folder", map[string]any{"purpose": "x"}); w.Code != 400 {
		t.Errorf("unknown purpose: %d", w.Code)
	}

	f.s.opts.ExperimentalDelete = false // FR-8a
	if w := f.do("POST", "/api/jobs", f.req(map[string]any{"deleteOriginals": true})); w.Code != 400 {
		t.Errorf("deleting while it isn't available: %d", w.Code)
	}
	if w := f.do("GET", "/js/features.js", nil); !strings.Contains(w.Body.String(), "deleteOriginals = false") {
		t.Errorf("features.js: %s", w.Body)
	}
	f.s.opts.Experimental = false
	for _, p := range []string{"/api/scan", "/api/jobs"} {
		if w := f.do("POST", p, f.req(nil)); w.Code != 400 {
			t.Errorf("%s without -experimental: %d", p, w.Code)
		}
	}
	if len(f.recycled) != 0 || !f.exists("a.pdf") {
		t.Error("something was deleted")
	}
}

func TestFolderCancel(t *testing.T) { // FR-17
	f := newFolderFixture(t, "a.pdf", "b.pdf")
	started := make(chan struct{})
	f.s.pdfa = fakePDFA{block: true, started: started}
	w := f.do("POST", "/api/jobs", f.req(map[string]any{"deleteOriginals": true}))
	id := decode[job](t, w).ID
	<-started
	if w := f.do("GET", "/api/jobs/"+id+"/results", nil); w.Code != 409 {
		t.Errorf("results while running: %d", w.Code)
	}
	if w := f.do("POST", "/api/scan", f.req(nil)); w.Code != 409 {
		t.Errorf("scan while running: %d", w.Code)
	}
	f.do("POST", "/api/jobs/"+id+"/cancel", nil)
	j := f.wait(id)
	if j.Error != "Cancelled." || j.Progress.Done != 0 || len(f.recycled) != 0 {
		t.Errorf("%+v %+v", j, j.Progress)
	}
	if w := f.do("GET", "/api/jobs/"+id+"/results", nil); w.Code != 200 {
		t.Errorf("results after a cancel: %d", w.Code)
	}
}
