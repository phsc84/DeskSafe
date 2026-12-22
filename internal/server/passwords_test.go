package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/phsc84/desksafe/internal/protonpass"
)

func passwordsFixture(t *testing.T) *fixture {
	f := newFixture(t)
	f.s.opts.Experimental = true
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	w.Write([]byte("\x00asm"))
	w.Close()
	f.s.opts.Assets = fstest.MapFS{
		"index.html": {Data: []byte("x")}, "passwords.html": {Data: []byte("y")}, "passwords/page.js": {Data: []byte("z")},
		passviewWasm: {Data: z.Bytes()},
	}
	return f
}

func TestPasswordsRead(t *testing.T) { // PIN-2, PSEC-1
	f := passwordsFixture(t)
	zip, err := filepath.Abs("../protonpass/testdata/proton.zip")
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(f.dir, "a.zip")
	os.WriteFile(other, []byte("type,name,url\r\n"), 0o600)
	pick := func(kind, path string) string {
		f.dlg.open = append(f.dlg.open, []string{path})
		r := decode[struct{ Files []file }](t, f.do("POST", "/api/dialog/open", map[string]any{"kind": kind}))
		if len(r.Files) != 1 {
			t.Fatal("no file")
		}
		return r.Files[0].Handle
	}
	read := func(body any) (int, string, http.Header) {
		w := f.do("POST", "/api/passwords/read", body)
		return w.Code, w.Body.String(), w.Header()
	}

	code, body, h := read(map[string]string{"handle": pick("export", zip)})
	if code != 200 || !strings.HasPrefix(body, "-----BEGIN PGP MESSAGE-----") {
		t.Fatalf("%d %.40q", code, body)
	}
	if h.Get("Cache-Control") != "no-store" || h.Get("X-File-Modified") != strconv.FormatInt(time.Date(2026, 10, 12, 12, 0, 0, 0, time.Local).UnixMilli(), 10) {
		t.Errorf("%v", h)
	}
	if _, err := protonpass.Open([]byte(body), "correct horse"); err != nil {
		t.Error(err)
	}
	if code, body, _ := read(map[string]string{"handle": pick("export", other)}); code != 422 || !strings.Contains(body, "isn't encrypted") {
		t.Errorf("CSV: %d %s", code, body)
	}
	if code, _, _ := read(map[string]string{"handle": pick("", zip)}); code != 400 {
		t.Errorf("handle of another page: %d", code)
	}
	if code, _, _ := read(map[string]string{"handle": "nope"}); code != 400 {
		t.Errorf("unknown handle: %d", code)
	}
	// The server doesn't take a passphrase.
	if code, _, _ := read(map[string]string{"handle": pick("export", zip), "passphrase": "x"}); code != 400 {
		t.Errorf("with a passphrase: %d", code)
	}
	if w := f.do("POST", "/api/passwords/read", nil, func(r *http.Request) { r.Header.Del("X-DeskSafe-Token") }); w.Code != 403 {
		t.Errorf("no token: %d", w.Code)
	}
}

func TestPasswordsPage(t *testing.T) { // PSEC-3
	f := passwordsFixture(t)
	f.s.opts.PasswordsEnv = func() PasswordsEnv { return PasswordsEnv{AppWindow: true} }
	for _, p := range []string{"/passwords.html", "/passwords/page.js", "/passwords/env.js", "/passwords/passview.wasm"} {
		w := f.do("GET", p, nil)
		csp := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "'wasm-unsafe-eval'") {
			t.Errorf("%s: %d %v", p, w.Code, w.Header())
		}
	}
	if csp := f.do("GET", "/", nil).Header().Get("Content-Security-Policy"); strings.Contains(csp, "wasm") {
		t.Errorf("other pages: %s", csp)
	}
	if b := f.do("GET", "/passwords/env.js", nil).Body.String(); b != "export const env = {\"appWindow\":true,\"forcedExtensions\":false,\"clipboardHistory\":false};\n" {
		t.Errorf("env.js: %s", b)
	}
	w := f.do("GET", "/passwords/passview.wasm", nil, func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip, br") })
	z, err := gzip.NewReader(w.Body)
	if err != nil || w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatal(err, w.Header())
	}
	if b, _ := io.ReadAll(z); string(b) != "\x00asm" {
		t.Errorf("%q", b)
	}
	if b := f.do("GET", "/passwords/passview.wasm", nil).Body.String(); b != "\x00asm" {
		t.Errorf("unpacked: %q", b)
	}
	f.s.opts.Assets = fstest.MapFS{"index.html": {}}
	if w := f.do("GET", "/passwords/passview.wasm", nil); w.Code != 404 {
		t.Errorf("build without the viewer: %d", w.Code)
	}
}

func TestPasswordsOnlyExperimental(t *testing.T) {
	f := passwordsFixture(t)
	f.s.opts.Experimental = false
	for _, p := range []string{"GET /passwords.html", "GET /passwords/page.js", "GET /passwords/env.js", "POST /api/passwords/read", "POST /api/clipboard"} {
		m, path, _ := strings.Cut(p, " ")
		if w := f.do(m, path, nil); w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func TestClipboardWithoutSystem(t *testing.T) {
	f := passwordsFixture(t)
	if b := f.do("POST", "/api/clipboard", map[string]string{"step": "copied"}).Body.String(); b != "{\"clears\":false}\n" {
		t.Error(b)
	}
}
