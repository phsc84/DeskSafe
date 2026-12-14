package server

import (
	"context"
	"image/jpeg"
	"net/http"
	"path/filepath"
	"testing"
)

func (f *fixture) preview(handle, query string, edit ...func(*http.Request)) (int, string) {
	f.t.Helper()
	w := f.do("GET", "/api/preview/"+handle+query, nil, edit...)
	if w.Code == 200 {
		if ct := w.Header().Get("Content-Type"); ct != "image/jpeg" {
			f.t.Errorf("Content-Type %q", ct)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-store" { // PP-4
			f.t.Errorf("Cache-Control %q", cc)
		}
		if _, err := jpeg.Decode(w.Body); err != nil {
			f.t.Errorf("not a JPEG: %v", err)
		}
	}
	return w.Code, w.Body.String()
}

func TestPreview(t *testing.T) { // PP-1, PP-2, PD-6
	f := newFixture(t)
	pics := f.openImages(pngFile(t, f.dir, "a.png", 900, 300), filepath.Join(f.dir, "missing.png"))
	doc := f.openFiles(fivePages)[0]
	if len(doc.Sizes) != 5 || doc.Sizes[0][0] == 0 { // VU-3
		t.Errorf("sizes %v", doc.Sizes)
	}
	check := func(name, handle, query string, want int, edit ...func(*http.Request)) {
		t.Helper()
		if code, body := f.preview(handle, query, edit...); code != want {
			t.Errorf("%s: %d %.80q, want %d", name, code, body, want)
		}
	}
	check("picture", pics[0].Handle, "", 200)
	check("large picture", pics[0].Handle, "?size=large", 200)
	check("unreadable picture", pics[1].Handle, "", 422)
	check("wrong size", pics[0].Handle, "?size=huge", 400)
	check("no token", pics[0].Handle, "", 403, func(r *http.Request) { r.Header.Del("X-DeskSafe-Token") })
	check("unknown handle", "nope", "", 404)
	check("PDF without -experimental", doc.Handle, "?page=1", 503)

	f.s.opts.Experimental = true
	check("page", doc.Handle, "?page=5", 200)
	check("large page", doc.Handle, "?page=1&size=large", 200)
	for _, q := range []string{"", "?page=0", "?page=6", "?page=x"} {
		check("page"+q, doc.Handle, q, 404)
	}
	// Only files that were opened or dropped, never outputs or folders.
	out := f.saveAs(doc.Handle, filepath.Join(f.dir, "out.pdf"), "x")
	check("output", out.Handle, "?page=1", 404)
	for _, purpose := range []string{"input", "output"} {
		f.dlg.open = append(f.dlg.open, []string{f.dir})
		w := f.do("POST", "/api/dialog/folder", map[string]any{"purpose": purpose})
		check("folder", decode[struct{ Folder file }](t, w).Folder.Handle, "", 404)
	}
	f.dlg.open = append(f.dlg.open, []string{pngFile(t, f.dir, "r.png", 9, 9)})
	w := f.do("POST", "/api/rename/add", map[string]any{})
	if items := decode[struct{ Items []file }](t, w).Items; len(items) != 1 {
		t.Errorf("rename: %s", w.Body)
	} else {
		check("item of Rename", items[0].Handle, "", 404)
	}
	// A request that was given up gets no answer.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w = f.do("GET", "/api/preview/"+doc.Handle+"?page=3", nil, func(r *http.Request) { *r = *r.WithContext(ctx) })
	if w.Body.Len() != 0 {
		t.Errorf("cancelled: %q", w.Body)
	}
}
