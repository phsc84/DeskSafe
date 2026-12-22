package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// finish waits for the job a request has started.
func (f *fixture) finish(body map[string]any) job {
	f.t.Helper()
	w := f.do("POST", "/api/jobs", body)
	if w.Code != 202 {
		f.t.Fatalf("%d %s", w.Code, w.Body)
	}
	id := decode[job](f.t, w).ID
	for {
		if j := decode[job](f.t, f.do("GET", "/api/jobs/"+id, nil)); j.State != stateRunning {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
}

const photo = "../pdf/testdata/photo.pdf"

func TestCompressSeveral(t *testing.T) { // CP-5
	f := newFixture(t)
	dir := t.TempDir()
	copyTo := func(name, from string) string {
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o600)
		return p
	}
	files := f.openFiles(copyTo("a.pdf", photo), copyTo("b.pdf", fivePages))
	broken := register(f.s, &pdfFile{input: input{base: baseOf(copyTo("c.pdf", "reuse_test.go"))}})
	copyTo("a-compressed.pdf", fivePages) // taken
	in := []string{files[0].Handle, files[1].Handle, broken.Handle}
	j := f.finish(map[string]any{"tool": "compress", "inputs": in, "output": "beside", "options": map[string]any{"level": "medium"}})
	if j.State != stateDone || len(j.Results) != 3 || j.Results[0].Output != "a-compressed (1).pdf" || j.Results[1].Output != "b-compressed.pdf" || j.Results[2].Error == "" {
		t.Fatalf("%+v", j)
	}
	if j.Results[0].After >= j.Results[0].Before || j.Output.Name != "a-compressed (1).pdf" || j.Result["processed"] != 2.0 {
		t.Errorf("%+v", j)
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".desksafe*"))
	if len(left) > 0 {
		t.Errorf("left: %v", left)
	}
	b, _ := os.ReadFile(photo)
	drop := f.upload("d.pdf", b)
	if w := f.do("POST", "/api/jobs", map[string]any{"tool": "compress", "inputs": []string{drop.Handle}, "output": "beside"}); w.Code != 400 {
		t.Errorf("dropped file beside itself: %d", w.Code)
	}
}

func TestOpenAndReuse(t *testing.T) { // UX-4
	f := newFixture(t)
	out := filepath.Join(t.TempDir(), "out.pdf")
	b, _ := os.ReadFile(fivePages)
	os.WriteFile(out, b, 0o600)
	h := register(f.s, &outputFile{baseOf(out)}).Handle
	exe := register(f.s, &outputFile{baseOf("/x/report.csv")}).Handle
	in := f.openFiles(fivePages)[0].Handle
	post := func(path, h string) int { return f.do("POST", path, map[string]string{"handle": h}).Code }
	if c := post("/api/files/open", h); c != 204 || len(f.dlg.opened) != 1 || f.dlg.opened[0] != out {
		t.Errorf("%d %v", c, f.dlg.opened)
	}
	if post("/api/files/open", exe) != 400 || post("/api/files/open", in) != 400 || len(f.dlg.opened) != 1 {
		t.Error("opened something else")
	}
	n := decode[file](t, f.do("POST", "/api/files/reuse", map[string]string{"handle": h}))
	if n.Pages != 5 || n.Kind != "pdf" || n.Handle == h {
		t.Errorf("%+v", n)
	}
	os.Remove(out)
	if post("/api/files/reuse", h) != 404 || post("/api/files/reuse", in) != 400 {
		t.Error("reuse of a missing file or an input")
	}
}

func TestOptions(t *testing.T) { // AR-9
	f := newFixture(t)
	saved := map[string]map[string]string{}
	f.s.opts.SaveToolOptions = func(tool string, o map[string]string) { saved[tool] = o }
	set := func(tool string, o map[string]string) int {
		return f.do("POST", "/api/options", map[string]any{"tool": tool, "options": o}).Code
	}
	if c := set("convert", map[string]string{"format": "png", "quality": "70"}); c != 204 || saved["convert"]["quality"] != "70" {
		t.Errorf("%d %v", c, saved)
	}
	for tool, o := range map[string]map[string]string{"convert": {"stripGPS": "true"}, "resize": {"percent": "100"}, "x": {"a": "b"}, "compress": {}} {
		if c := set(tool, o); c != 400 {
			t.Errorf("%s %v: %d", tool, o, c)
		}
	}
	js := f.do("GET", "/js/features.js", nil).Body.String()
	if !strings.Contains(js, `export const options = {"convert":{"format":"png","quality":"70"}};`) {
		t.Error(js)
	}
	got := checkOptions(map[string]map[string]string{"compress": {"level": "extreme"}, "resize": {"percent": "30", "x": "</script>"}})
	if len(got) != 1 || len(got["resize"]) != 1 {
		t.Error(got)
	}
}

func TestCompressCountsPictures(t *testing.T) { // UX-6
	f := newFixture(t)
	h := f.openFiles(photo)[0].Handle
	out := register(f.s, &outputFile{baseOf(filepath.Join(t.TempDir(), "o.pdf"))}).Handle
	j := f.finish(map[string]any{"tool": "compress", "inputs": []string{h}, "output": out})
	if j.State != stateDone || j.Progress == nil || j.Progress.Done != 1 || j.Progress.Total != 1 {
		t.Errorf("%+v", j)
	}
}
