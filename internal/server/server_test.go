package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/settings"
)

const fivePages = "../pdf/testdata/five-pages.pdf"

// fakeDialogs answers dialogs from queues instead of showing them.
type fakeDialogs struct {
	open     [][]string
	save     []string
	revealed []string
	opened   []string
	saved    []string // suggestions Save was called with
	kinds    []string // which Open dialog was shown: pdf, any, folders
}

// Every Open dialog answers from the same queue.
func (f *fakeDialogs) next(kind string) ([]string, error) {
	f.kinds = append(f.kinds, kind)
	if len(f.open) == 0 {
		return nil, nil
	}
	p := f.open[0]
	f.open = f.open[1:]
	return p, nil
}

func (f *fakeDialogs) Open(string, bool) ([]string, error)  { return f.next("pdf") }
func (f *fakeDialogs) OpenAny(string) ([]string, error)     { return f.next("any") }
func (f *fakeDialogs) OpenFolders(string) ([]string, error) { return f.next("folders") }
func (f *fakeDialogs) OpenImages(string) ([]string, error)  { return f.next("images") }
func (f *fakeDialogs) OpenAudio(string) ([]string, error)   { return f.next("audio") }
func (f *fakeDialogs) OpenFolder(string) (string, error) {
	p, err := f.next("folder")
	if len(p) == 0 {
		return "", err
	}
	return p[0], err
}

func (f *fakeDialogs) Save(_, suggested string) (string, error) {
	f.saved = append(f.saved, suggested)
	if len(f.save) == 0 {
		return "", nil
	}
	p := f.save[0]
	f.save = f.save[1:]
	return p, nil
}

func (f *fakeDialogs) SaveReport(title, suggested string) (string, error) {
	return f.Save(title, suggested)
}

func (f *fakeDialogs) OpenFile(p string) error {
	f.opened = append(f.opened, p)
	return nil
}

func (f *fakeDialogs) Reveal(p string) error { f.revealed = append(f.revealed, p); return nil }

func (f *fakeDialogs) OpenCover(string) (string, error) {
	p, err := f.next("cover")
	if len(p) == 0 {
		return "", err
	}
	return p[0], err
}

func (f *fakeDialogs) OpenExport(string) (string, error) {
	p, err := f.next("export")
	if len(p) == 0 {
		return "", err
	}
	return p[0], err
}

func (f *fakeDialogs) SavePicture(title, suggested, _ string) (string, error) {
	return f.Save(title, suggested)
}

type fixture struct {
	t   *testing.T
	s   *Server
	dlg *fakeDialogs
	dir string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	dlg := &fakeDialogs{}
	assets := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>t</title>")}}
	s, err := New(Options{Dialogs: dlg, Assets: assets, TempRoot: dir, DefaultFolder: filepath.Join(dir, "Documents")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.ln.Close(); s.cleanup() })
	return &fixture{t: t, s: s, dlg: dlg, dir: dir}
}

// do sends a request with the right host and token unless the caller
// overrides them through edit.
func (f *fixture) do(method, path string, body any, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	f.t.Helper()
	var rdr io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rdr = bytes.NewReader(b)
	default:
		js, _ := json.Marshal(b)
		rdr = bytes.NewReader(js)
	}
	r := httptest.NewRequest(method, path, rdr)
	r.Host = f.s.host
	r.Header.Set("X-DeskSafe-Token", f.s.token)
	for _, e := range edit {
		e(r)
	}
	w := httptest.NewRecorder()
	f.s.Handler().ServeHTTP(w, r)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %q: %v", w.Body.String(), err)
	}
	return v
}

func TestSecurity(t *testing.T) { // SEC-8
	f := newFixture(t)
	cases := []struct {
		name string
		path string
		edit func(*http.Request)
		want int
	}{
		{"ok", "/api/ping", nil, 200},
		{"no token", "/api/ping", func(r *http.Request) { r.Header.Del("X-DeskSafe-Token") }, 403},
		{"wrong token", "/api/ping", func(r *http.Request) { r.Header.Set("X-DeskSafe-Token", "x"+f.s.token[1:]) }, 403},
		{"rebinding host", "/api/ping", func(r *http.Request) { r.Host = "evil.example:" + strings.Split(f.s.host, ":")[1] }, 421},
		{"localhost host", "/api/ping", func(r *http.Request) { r.Host = "localhost:" + strings.Split(f.s.host, ":")[1] }, 421},
		{"rebinding host static", "/", func(r *http.Request) { r.Host = "evil.example" }, 421},
		{"foreign origin", "/api/ping", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403},
		{"own origin", "/api/ping", func(r *http.Request) { r.Header.Set("Origin", f.s.origin) }, 200},
	}
	for _, c := range cases {
		var edits []func(*http.Request)
		if c.edit != nil {
			edits = append(edits, c.edit)
		}
		method := "POST"
		if !strings.HasPrefix(c.path, "/api/") {
			method = "GET"
		}
		if w := f.do(method, c.path, nil, edits...); w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.want)
		}
	}
	w := f.do("GET", "/", nil)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("static: %d, CSP %q", w.Code, w.Header().Get("Content-Security-Policy"))
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS header sent")
	}
	if !strings.HasPrefix(f.s.host, "127.0.0.1:") { // SEC-1
		t.Errorf("listening on %s", f.s.host)
	}
	if !strings.Contains(f.s.URL(), "/#t="+f.s.token) { // AR-3
		t.Errorf("URL %s", f.s.URL())
	}
}

func TestUnknownHandlesAndPaths(t *testing.T) { // SEC-6
	f := newFixture(t)
	if w := f.do("POST", "/api/reveal", map[string]string{"handle": "nope"}); w.Code != 400 {
		t.Errorf("reveal unknown: %d", w.Code)
	}
	body := map[string]any{"tool": "merge", "inputs": []string{"/etc/passwd"}, "output": "x"}
	if w := f.do("POST", "/api/jobs", body); w.Code != 400 {
		t.Errorf("job with path: %d", w.Code)
	}
	if w := f.do("POST", "/api/jobs", map[string]any{"tool": "merge", "path": "/x"}); w.Code != 400 {
		t.Errorf("unknown field accepted: %d", w.Code)
	}
}

// openFiles runs the Open dialog through the API.
func (f *fixture) openFiles(paths ...string) []file {
	f.t.Helper()
	f.dlg.open = append(f.dlg.open, paths)
	w := f.do("POST", "/api/dialog/open", map[string]any{"multiple": true})
	if w.Code != 200 {
		f.t.Fatalf("open: %d %s", w.Code, w.Body)
	}
	return decode[struct{ Files []file }](f.t, w).Files
}

func (f *fixture) saveAs(near, path, suffix string) file {
	f.t.Helper()
	f.dlg.save = append(f.dlg.save, path)
	w := f.do("POST", "/api/dialog/save", map[string]any{"near": near, "suffix": suffix})
	if w.Code != 200 {
		f.t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	return decode[struct{ Output file }](f.t, w).Output
}

func (f *fixture) wait(id string) job {
	f.t.Helper()
	for range 200 {
		j := decode[job](f.t, f.do("GET", "/api/jobs/"+id, nil))
		if j.State != stateRunning {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatal("job did not finish")
	return job{}
}

// spyPDF records the optimize flag Merge was called with.
type spyPDF struct {
	realPDF
	optimize *[]bool
}

func (p spyPDF) Merge(ctx context.Context, in []string, out string, optimize bool) error {
	*p.optimize = append(*p.optimize, optimize)
	return p.realPDF.Merge(ctx, in, out, optimize)
}

func TestMergeOptimizeOption(t *testing.T) { // MG-7
	f := newFixture(t)
	var got []bool
	f.s.pdf = spyPDF{optimize: &got}
	in := f.openFiles(fivePages, fivePages)
	for i, opts := range []map[string]any{{}, {"optimize": false}, {"optimize": true}} {
		out := f.saveAs(in[0].Handle, filepath.Join(f.dir, fmt.Sprintf("m%d.pdf", i)), "merged")
		w := f.do("POST", "/api/jobs", map[string]any{"tool": "merge", "inputs": []string{in[0].Handle, in[1].Handle}, "output": out.Handle, "options": opts})
		if w.Code != 202 {
			t.Fatalf("start: %d %s", w.Code, w.Body)
		}
		if j := f.wait(decode[job](t, w).ID); j.State != stateDone {
			t.Fatalf("job: %+v", j)
		}
	}
	if want := []bool{false, false, true}; !slices.Equal(got, want) {
		t.Errorf("optimize %v, want %v", got, want)
	}
}

func TestMergeFlow(t *testing.T) {
	f := newFixture(t)
	in := f.openFiles(fivePages, fivePages)
	if len(in) != 2 || in[0].Pages != 5 || in[0].Name != "five-pages.pdf" || in[0].Size == 0 {
		t.Fatalf("open: %+v", in)
	}
	outPath := filepath.Join(f.dir, "merged.pdf")
	out := f.saveAs(in[0].Handle, outPath, "merged")
	if got := f.dlg.saved[0]; got != filepath.Join(filepath.Dir(fivePages), "five-pages-merged.pdf") {
		t.Errorf("suggestion %q", got)
	}
	w := f.do("POST", "/api/jobs", map[string]any{"tool": "merge", "inputs": []string{in[0].Handle, in[1].Handle}, "output": out.Handle})
	if w.Code != 202 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	j := f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Output.Name != "merged.pdf" {
		t.Fatalf("job: %+v", j)
	}
	if n, err := pdf.PageCount(context.Background(), outPath); err != nil || n != 10 {
		t.Errorf("result: %d pages, %v", n, err)
	}
	if w := f.do("POST", "/api/reveal", map[string]string{"handle": out.Handle}); w.Code != 204 || f.dlg.revealed[0] != outPath {
		t.Errorf("reveal: %d %v", w.Code, f.dlg.revealed)
	}
}

func TestOutputMayNotBeAnInput(t *testing.T) { // API-3
	f := newFixture(t)
	src := filepath.Join(f.dir, "a.pdf")
	data, _ := os.ReadFile(fivePages)
	os.WriteFile(src, data, 0o644)
	in := f.openFiles(src)
	out := f.saveAs(in[0].Handle, src, "x")
	w := f.do("POST", "/api/jobs", map[string]any{"tool": "compress", "inputs": []string{in[0].Handle}, "output": out.Handle})
	if w.Code != 400 {
		t.Errorf("status %d", w.Code)
	}
	if w := f.do("POST", "/api/jobs", map[string]any{"tool": "compress", "inputs": []string{out.Handle}, "output": out.Handle}); w.Code != 400 {
		t.Errorf("output as input: %d", w.Code)
	}
}

func TestDropRearrangeAndCompress(t *testing.T) {
	f := newFixture(t)
	data, _ := os.ReadFile(fivePages)
	w := f.do("POST", "/api/upload", data, func(r *http.Request) { r.Header.Set("X-File-Name", "R%C3%A9sum%C3%A9.pdf") })
	if w.Code != 200 {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	up := decode[file](t, w)
	if up.Name != "Résumé.pdf" || up.Pages != 5 || up.Folder != "" {
		t.Fatalf("upload: %+v", up)
	}
	out := f.saveAs(up.Handle, filepath.Join(f.dir, "edited.pdf"), "edited")
	if got := f.dlg.saved[0]; got != filepath.Join(f.dir, "Documents", "Résumé-edited.pdf") { // DND-2
		t.Errorf("suggestion %q", got)
	}
	body := map[string]any{"tool": "rearrange", "inputs": []string{up.Handle}, "output": out.Handle, "options": map[string]any{"pages": []map[string]int{{"page": 5}, {"page": 1, "rotate": 90}}}}
	j := f.wait(decode[job](t, f.do("POST", "/api/jobs", body)).ID)
	if j.State != stateDone {
		t.Fatalf("rearrange: %+v", j)
	}
	if n, _ := pdf.PageCount(context.Background(), filepath.Join(f.dir, "edited.pdf")); n != 2 {
		t.Errorf("rearranged: %d pages", n)
	}

	out2 := f.saveAs(up.Handle, filepath.Join(f.dir, "small.pdf"), "compressed")
	body = map[string]any{"tool": "compress", "inputs": []string{up.Handle}, "output": out2.Handle, "options": map[string]any{"level": "high"}}
	j = f.wait(decode[job](t, f.do("POST", "/api/jobs", body)).ID)
	if j.State != stateDone || j.Result["before"] == nil {
		t.Fatalf("compress: %+v", j)
	}

	if w := f.do("POST", "/api/upload", []byte("x"), func(r *http.Request) { r.Header.Set("X-File-Name", "a.txt") }); w.Code != 415 {
		t.Errorf("non-PDF upload: %d", w.Code)
	}
	if w := f.do("POST", "/api/upload", []byte("x"), func(r *http.Request) { r.Header.Set("X-File-Name", "..%2F..%2Fevil.pdf") }); w.Code != 200 {
		t.Errorf("traversal name: %d", w.Code)
	} else if got := decode[file](t, w); got.Name != "evil.pdf" || got.Error == "" {
		t.Errorf("traversal name kept: %+v", got)
	}
}

// slowPDF lets a test hold a job in the running state.
type slowPDF struct {
	realPDF
	release chan struct{}
}

func (p slowPDF) Merge(ctx context.Context, in []string, out string, optimize bool) error {
	<-p.release
	return p.realPDF.Merge(ctx, in, out, optimize)
}

func TestOneJobAtATimeAndLifecycle(t *testing.T) { // API-1, AR-5
	f := newFixture(t)
	slow := slowPDF{release: make(chan struct{})}
	f.s.pdf = slow
	f.s.opts.IdleTimeout, f.s.opts.ByeGrace = 50*time.Millisecond, 10*time.Millisecond
	in := f.openFiles(fivePages, fivePages)
	out := f.saveAs(in[0].Handle, filepath.Join(f.dir, "m.pdf"), "m")
	body := map[string]any{"tool": "merge", "inputs": []string{in[0].Handle, in[1].Handle}, "output": out.Handle}
	j := decode[job](t, f.do("POST", "/api/jobs", body))
	if w := f.do("POST", "/api/jobs", body); w.Code != 409 {
		t.Errorf("second job: %d", w.Code)
	}
	if st := decode[map[string]any](t, f.do("POST", "/api/ping", nil)); st["busy"] != true {
		t.Errorf("ping while busy: %v", st)
	}

	go f.s.watch()
	f.do("POST", "/api/bye", nil)
	time.Sleep(150 * time.Millisecond)
	select {
	case <-f.s.Done():
		t.Fatal("stopped while a job runs")
	default:
	}
	close(slow.release)
	f.wait(j.ID)
	select {
	case <-f.s.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("did not stop after the page left")
	}
}

func TestRevealSettings(t *testing.T) { // AR-8
	f := newFixture(t)
	if w := f.do("POST", "/api/settings/reveal", nil); w.Code != 404 {
		t.Errorf("no settings path: %d, want 404", w.Code)
	}
	dir := filepath.Join(f.dir, "DeskSafe")
	f.s.opts.SettingsPath = filepath.Join(dir, "settings.json")
	if w := f.do("POST", "/api/settings/reveal", nil); w.Code != 404 {
		t.Errorf("no folder yet: %d, want 404", w.Code)
	}
	os.Mkdir(dir, 0o755)
	if w := f.do("POST", "/api/settings/reveal", nil); w.Code != 204 {
		t.Errorf("folder only: %d, want 204", w.Code)
	}
	os.WriteFile(f.s.opts.SettingsPath, []byte("{}\n"), 0o644)
	if w := f.do("POST", "/api/settings/reveal", nil); w.Code != 204 {
		t.Errorf("file: %d, want 204", w.Code)
	}
	if want := []string{dir, f.s.opts.SettingsPath}; !slices.Equal(f.dlg.revealed, want) {
		t.Errorf("revealed %v, want %v", f.dlg.revealed, want)
	}
}

func TestWindowIsPassedOn(t *testing.T) { // AR-7
	f := newFixture(t)
	var got []settings.Window
	f.s.opts.OnWindow = func(w settings.Window) { got = append(got, w) }
	for _, bad := range []map[string]any{
		{"x": 0, "y": 0, "width": 10, "height": 10},
		{"x": 0, "y": 0, "width": 800, "height": 600, "path": "C:\\"}, // unknown field
	} {
		if w := f.do("POST", "/api/window", bad); w.Code != 400 {
			t.Errorf("%v: %d, want 400", bad, w.Code)
		}
	}
	good := map[string]any{"x": -1200, "y": 30, "width": 1100, "height": 800, "maximized": true}
	if w := f.do("POST", "/api/window", good); w.Code != 204 {
		t.Fatalf("report: %d", w.Code)
	}
	want := settings.Window{X: -1200, Y: 30, Width: 1100, Height: 800, Maximized: true}
	if len(got) != 1 || got[0] != want {
		t.Errorf("passed on %+v, want only %+v", got, want)
	}
}

func TestStaleTempDirsAreRemoved(t *testing.T) { // DND-3
	root := t.TempDir()
	old := filepath.Join(root, tempPrefix+"old")
	fresh := filepath.Join(root, tempPrefix+"fresh")
	other := filepath.Join(root, "other")
	for _, d := range []string{old, fresh, other} {
		os.Mkdir(d, 0o755)
	}
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	os.Chtimes(other, past, past)
	removeStaleTempDirs(root, 24*time.Hour)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old temp dir kept")
	}
	for _, d := range []string{fresh, other} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s removed", d)
		}
	}
}
