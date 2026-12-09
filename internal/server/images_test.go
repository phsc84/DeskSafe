package server

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func pngFile(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range im.Pix {
		im.Pix[i] = 200
	}
	im.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) openImages(paths ...string) []file {
	f.t.Helper()
	f.dlg.open = append(f.dlg.open, paths)
	w := f.do("POST", "/api/dialog/open", map[string]any{"kind": "image"})
	if w.Code != 200 {
		f.t.Fatalf("open: %d %s", w.Code, w.Body)
	}
	return decode[struct{ Files []file }](f.t, w).Files
}

func TestImagesOffUnlessExperimental(t *testing.T) {
	f := newFixture(t)
	in := f.openImages(pngFile(t, f.dir, "a.png", 40, 30))
	w := f.do("POST", "/api/jobs", map[string]any{"tool": "convert", "inputs": []string{in[0].Handle}, "output": "beside",
		"options": map[string]any{"format": "jpeg", "quality": 90}})
	if w.Code != 400 {
		t.Errorf("convert without -experimental: %d", w.Code)
	}
}

func TestImageFlow(t *testing.T) {
	f := newFixture(t)
	f.s.opts.Experimental = true
	src := filepath.Join(f.dir, "src")
	os.Mkdir(src, 0o755)
	in := f.openImages(pngFile(t, src, "a.png", 40, 30), filepath.Join(src, "missing.heic"))
	if f.dlg.kinds[0] != "images" {
		t.Errorf("dialog %q", f.dlg.kinds[0])
	}
	if in[0].Kind != "image" || in[0].Format != "PNG" || in[0].Width != 40 || in[0].Height != 30 || in[0].Error != "" {
		t.Errorf("inspect: %+v", in[0])
	}
	if in[1].Error == "" {
		t.Errorf("missing file without error: %+v", in[1])
	}

	// Output folder.
	out := filepath.Join(f.dir, "out")
	os.Mkdir(out, 0o755)
	f.dlg.open = append(f.dlg.open, []string{out})
	w := f.do("POST", "/api/dialog/folder", map[string]any{})
	folder := decode[struct{ Folder file }](t, w).Folder
	if w.Code != 200 || folder.Handle == "" || folder.Folder != out {
		t.Fatalf("folder: %d %s", w.Code, w.Body)
	}
	if w := f.do("POST", "/api/dialog/folder", map[string]any{}); !bytes.Contains(w.Body.Bytes(), []byte("cancelled")) {
		t.Errorf("cancelled folder dialog: %s", w.Body)
	}

	// A PDF output handle isn't a folder.
	w = f.do("POST", "/api/jobs", map[string]any{"tool": "resize", "inputs": []string{in[0].Handle}, "output": in[0].Handle,
		"options": map[string]any{"percent": 50}})
	if w.Code != 400 {
		t.Errorf("file handle as folder: %d", w.Code)
	}
	// Invalid options.
	w = f.do("POST", "/api/jobs", map[string]any{"tool": "resize", "inputs": []string{in[0].Handle}, "output": "beside",
		"options": map[string]any{"percent": 100}})
	if w.Code != 400 {
		t.Errorf("percent 100: %d", w.Code)
	}

	// Batch with a failed file: the other one is written into the folder.
	w = f.do("POST", "/api/jobs", map[string]any{"tool": "resize", "inputs": []string{in[0].Handle, in[1].Handle},
		"output": folder.Handle, "options": map[string]any{"percent": 50, "stripGPS": true}})
	if w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	j := f.wait(decode[job](t, w).ID)
	if j.State != stateDone || len(j.Results) != 2 || j.Progress == nil || j.Progress.Done != 2 {
		t.Fatalf("job: %+v", j)
	}
	if j.Results[0].Output != "a-resized.png" || j.Results[0].Width != 20 || j.Results[1].Error == "" {
		t.Errorf("results: %+v", j.Results)
	}
	if j.Result["processed"] != float64(1) || j.Result["failed"] != float64(1) {
		t.Errorf("summary: %v", j.Result)
	}
	if _, err := os.Stat(filepath.Join(out, "a-resized.png")); err != nil {
		t.Error(err)
	}
	// Show in Explorer selects the first output (IU-5).
	if j.Output == nil || f.do("POST", "/api/reveal", map[string]any{"handle": j.Output.Handle}).Code != 204 ||
		f.dlg.revealed[0] != filepath.Join(out, "a-resized.png") {
		t.Errorf("reveal: %+v %v", j.Output, f.dlg.revealed)
	}

	// Next to each original.
	w = f.do("POST", "/api/jobs", map[string]any{"tool": "convert", "inputs": []string{in[0].Handle},
		"output": "beside", "options": map[string]any{"format": "jpeg", "quality": 80}})
	j = f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Results[0].Output != "a.jpg" {
		t.Fatalf("beside: %+v", j)
	}
	if _, err := os.Stat(filepath.Join(src, "a.jpg")); err != nil {
		t.Error(err)
	}
}

func TestImageDrop(t *testing.T) {
	f := newFixture(t)
	f.s.opts.Experimental = true
	b, _ := os.ReadFile(pngFile(t, f.dir, "x.png", 10, 10))
	drop := func(name, kind string) *http.Response {
		return f.do("POST", "/api/upload", b, func(r *http.Request) {
			r.Header.Set("X-File-Name", name)
			if kind != "" {
				r.Header.Set("X-File-Kind", kind)
			}
		}).Result()
	}
	if r := drop("x.png", ""); r.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("picture on a PDF page: %d", r.StatusCode)
	}
	if r := drop("x.pdf", "image"); r.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("PDF on an image page: %d", r.StatusCode)
	}
	w := f.do("POST", "/api/upload", b, func(r *http.Request) {
		r.Header.Set("X-File-Name", "photo.PNG")
		r.Header.Set("X-File-Kind", "image")
	})
	dropped := decode[file](t, w)
	if w.Code != 200 || dropped.Format != "PNG" || dropped.Width != 10 {
		t.Fatalf("drop: %d %s", w.Code, w.Body)
	}
	// Dropped files have no folder (OUT-2).
	w = f.do("POST", "/api/jobs", map[string]any{"tool": "imgcompress", "inputs": []string{dropped.Handle},
		"output": "beside", "options": map[string]any{"level": "medium"}})
	if w.Code != 400 {
		t.Errorf("beside for a dropped file: %d %s", w.Code, w.Body)
	}
}
