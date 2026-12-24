package preview

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/phsc84/desksafe/internal/ghostscript"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/pdf"
)

const (
	// maxRange is how many pages one Ghostscript run renders (PD-3), so its
	// start (about 0.25 s) is shared.
	maxRange = 8
	// maxPDF is the largest PDF that gets previews (PD-4).
	maxPDF = 200 << 20
)

var runTimeout = 60 * time.Second // PD-4; tests shorten it

// Errors shown as the reason for "No preview" (PV-5).
var (
	ErrSlow     = errors.New("The page took too long to draw.")
	ErrTooLarge = errors.New("The file is larger than 200 MB.")
	errPage     = errors.New("The page couldn't be drawn.")
)

// PDF is a document whose pages are shown.
type PDF struct {
	Handle string
	Path   string
	Bytes  int64
	Pages  []pdf.Size
}

// request is one wanted page. It is waiting in its document's queue until a
// run takes it.
type request struct {
	page    int
	waiters int
	run     *pageRun // nil while it is in the queue
	done    chan struct{}
	b       []byte
	err     error
}

// document are the requests for one PDF's thumbnails.
type document struct {
	queue    []*request // in the order they came (PV-6)
	requests map[int]*request
	slow     bool // a run took too long: no more previews (PD-4)
}

// pageRun is one Ghostscript run over consecutive pages.
type pageRun struct {
	pages  []*request
	cancel context.CancelFunc
}

// renderer draws PDF pages.
type renderer struct {
	mu   sync.Mutex
	docs map[string]*document
}

// Page returns the preview of a page (from 1) as JPEG. Thumbnails are made
// for several pages at once, and each is returned as soon as it is ready.
func (m *Maker) Page(ctx context.Context, d PDF, page int, large bool) ([]byte, error) {
	k := key{d.Handle, page, large}
	if b, err, ok := m.cache.get(k); ok {
		return b, err
	}
	if d.Bytes > maxPDF {
		return nil, ErrTooLarge
	}
	if large {
		return m.largePage(ctx, d, page, k)
	}

	m.pdf.mu.Lock()
	doc := m.pdf.docs[d.Handle]
	if doc == nil {
		doc = &document{requests: map[int]*request{}}
		if m.pdf.docs == nil {
			m.pdf.docs = map[string]*document{}
		}
		m.pdf.docs[d.Handle] = doc
	}
	if doc.slow {
		m.pdf.mu.Unlock()
		return nil, ErrSlow
	}
	r := doc.requests[page]
	if r == nil {
		if b, err, ok := m.cache.get(k); ok { // finished just now
			m.pdf.mu.Unlock()
			return b, err
		}
		r = &request{page: page, done: make(chan struct{})}
		doc.requests[page] = r
		doc.queue = append(doc.queue, r)
		go m.renderNext(d, doc)
	}
	r.waiters++
	m.pdf.mu.Unlock()

	select {
	case <-r.done:
		return r.b, r.err
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	case <-ctx.Done():
		m.pdf.mu.Lock()
		defer m.pdf.mu.Unlock()
		r.waiters--
		doc.giveUp(r)
		return nil, ctx.Err()
	}
}

// giveUp drops a request nobody waits for any more, and ends its run when
// nobody waits for any of its pages (PD-5, PP-3).
func (doc *document) giveUp(r *request) {
	if r.waiters > 0 {
		return
	}
	if r.run == nil {
		for i, q := range doc.queue {
			if q == r {
				doc.queue = append(doc.queue[:i], doc.queue[i+1:]...)
				delete(doc.requests, r.page)
				return
			}
		}
		return
	}
	for _, p := range r.run.pages {
		if p.waiters > 0 && doc.requests[p.page] == p {
			return
		}
	}
	r.run.cancel()
}

// finish hands out a page. m.pdf.mu is held.
func (m *Maker) finish(d PDF, doc *document, r *request, b []byte, err error) {
	if doc.requests[r.page] != r {
		return
	}
	delete(doc.requests, r.page)
	m.cache.put(key{d.Handle, r.page, false}, b, err)
	r.b, r.err = b, err
	close(r.done)
}

// renderNext runs Ghostscript for the page that waits longest and up to
// maxRange-1 following ones.
func (m *Maker) renderNext(d PDF, doc *document) {
	if m.gate.enter(m.ctx) != nil {
		return
	}
	defer m.gate.leave()

	ctx, cancel := context.WithTimeout(m.ctx, runTimeout)
	defer cancel()
	m.pdf.mu.Lock()
	run := m.take(d, doc, cancel)
	m.pdf.mu.Unlock()
	if run == nil {
		return // another run has taken the page, or nobody wants it any more
	}
	first := run.pages[0].page
	err := render(ctx, d, first, len(run.pages), ThumbSide, m.TempDir, func(i int, b []byte, err error) {
		m.pdf.mu.Lock()
		defer m.pdf.mu.Unlock()
		m.finish(d, doc, run.pages[i], b, err)
	})

	m.pdf.mu.Lock()
	defer m.pdf.mu.Unlock()
	if errors.Is(err, context.DeadlineExceeded) {
		doc.slow = true
		for _, r := range append(run.pages, doc.queue...) {
			m.finish(d, doc, r, nil, ErrSlow)
		}
		doc.queue = nil
		return
	}
	blamed := ctx.Err() != nil // cancelled: no page is to blame
	for _, r := range run.pages {
		if doc.requests[r.page] != r {
			continue // finished
		}
		switch {
		case !blamed: // the run ended at this page
			blamed = true
			m.finish(d, doc, r, nil, errPage)
		case r.waiters > 0: // try again without the page that failed
			r.run = nil
			doc.queue = append(doc.queue, r)
			go m.renderNext(d, doc)
		default:
			delete(doc.requests, r.page)
		}
	}
}

// take starts a run with the first page of the queue and the pages after it,
// as long as they are missing and about the same size: one run has one
// resolution. m.pdf.mu is held.
func (m *Maker) take(d PDF, doc *document, cancel context.CancelFunc) *pageRun {
	if len(doc.queue) == 0 {
		return nil
	}
	run := &pageRun{cancel: cancel}
	first := doc.queue[0].page
	size := longer(d, first)
	for p := first; p < first+maxRange && p <= len(d.Pages); p++ {
		if s := longer(d, p); s > size*1.5 || s < size/1.5 {
			break
		}
		r := doc.requests[p]
		if r == nil {
			if _, _, ok := m.cache.get(key{d.Handle, p, false}); ok {
				break
			}
			r = &request{page: p, done: make(chan struct{})}
			doc.requests[p] = r
		} else if r.run != nil {
			break // another run is at it
		}
		r.run = run
		run.pages = append(run.pages, r)
	}
	rest := doc.queue[:0]
	for _, r := range doc.queue {
		if r.run == nil {
			rest = append(rest, r)
		}
	}
	doc.queue = rest
	return run
}

func (m *Maker) largePage(ctx context.Context, d PDF, page int, k key) (out []byte, err error) {
	if err := m.gate.enter(ctx); err != nil {
		return nil, err
	}
	defer m.gate.leave()
	run, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	defer context.AfterFunc(m.ctx, cancel)()
	err = errPage
	if e := render(run, d, page, 1, LargeSide, m.TempDir, func(_ int, b []byte, e error) { out, err = b, e }); errors.Is(e, context.DeadlineExceeded) {
		err = ErrSlow
	}
	if err := cmp.Or(ctx.Err(), m.ctx.Err()); err != nil {
		return nil, err
	}
	m.cache.put(k, out, err)
	return out, err
}

// longer is a page's longer side in points; A4 when it isn't known.
func longer(d PDF, page int) float64 {
	if s := max(d.Pages[page-1].W, d.Pages[page-1].H); s > 0 {
		return s
	}
	return 842
}

// render draws n pages from first so that the longest side among them is
// side pixels, and calls page for each as soon as it is finished, with its
// index. All calls are over when render returns.
func render(ctx context.Context, d PDF, first, n, side int, tempDir string, page func(i int, jpeg []byte, err error)) error {
	long := 0.0
	for p := first; p < first+n; p++ {
		long = max(long, longer(d, p))
	}
	work, err := os.MkdirTemp(tempDir, "preview-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	in, err := filepath.Abs(d.Path)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	err = ghostscript.Run(ctx, ghostscript.Job{
		Dir:      work,
		ReadOnly: map[string]string{"in.pdf": in},
		Args: []string{"-sDEVICE=ppmraw", "-dUseCropBox", "-dTextAlphaBits=4", "-dGraphicsAlphaBits=4", // PD-2
			fmt.Sprintf("-dFirstPage=%d", first), fmt.Sprintf("-dLastPage=%d", first+n-1),
			"-r" + strconv.FormatFloat(float64(side)*72/long, 'f', 3, 64),
			"-sOutputFile=/work/p%04d.ppm", "/work/in.pdf"},
		Closed: func(name string) {
			var i int
			if _, err := fmt.Sscanf(name, "p%04d.ppm", &i); err != nil || i < 1 || i > n {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				path := filepath.Join(work, name)
				b, err := os.ReadFile(path)
				os.Remove(path)
				var out []byte
				if err == nil {
					err = guard.Call(func() error {
						im, err := decodePPM(b)
						if err == nil {
							out, err = encode(im)
						}
						return err
					})
				}
				if err != nil {
					err = errPage
				}
				page(i-1, out, err)
			}()
		},
	})
	wg.Wait()
	return err
}

// decodePPM reads the PPM files Ghostscript writes: "P6", an optional
// comment, width, height, 255, and the pixels.
func decodePPM(b []byte) (*image.RGBA, error) {
	bad := errors.New("not a PPM picture")
	fields := make([]int, 0, 3)
	rest, ok := bytes.CutPrefix(b, []byte("P6"))
	for ok && len(fields) < 3 {
		rest = bytes.TrimLeft(rest, " \t\r\n")
		if bytes.HasPrefix(rest, []byte("#")) {
			_, rest, ok = bytes.Cut(rest, []byte("\n"))
			continue
		}
		i := bytes.IndexAny(rest, " \t\r\n")
		if i < 1 || i > 6 {
			return nil, bad
		}
		v, err := strconv.Atoi(string(rest[:i]))
		if err != nil || v < 1 {
			return nil, bad
		}
		fields, rest = append(fields, v), rest[i:]
	}
	if !ok || len(rest) == 0 || fields[2] != 255 {
		return nil, bad
	}
	w, h, pix := fields[0], fields[1], rest[1:]
	if w > math.MaxUint16 || h > math.MaxUint16 || len(pix) < w*h*3 {
		return nil, bad
	}
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, o := 0, 0; i < w*h*3; i, o = i+3, o+4 {
		im.Pix[o], im.Pix[o+1], im.Pix[o+2], im.Pix[o+3] = pix[i], pix[i+1], pix[i+2], 255
	}
	return im, nil
}
