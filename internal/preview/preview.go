// Package preview makes the small pictures of files and pages that the
// interface shows (docs/SPEC-preview.md): a cache in memory, a limit on how
// much runs at the same time, and JPEG encoding. Pictures come from
// internal/img, PDF pages from Ghostscript (pdf.go).
package preview

import (
	"bytes"
	"container/list"
	"context"
	"image"
	"image/jpeg"
	"runtime"
	"sync"
	"time"

	"github.com/phsc84/desksafe/internal/img"
)

const (
	// ThumbSide and LargeSide are the longer sides in pixels (PV-2).
	ThumbSide = 400
	LargeSide = 1600

	quality  = 80        // JPEG (PV-1)
	maxCache = 128 << 20 // bytes of thumbnails kept (PV-4)
)

func side(large bool) int {
	if large {
		return LargeSide
	}
	return ThumbSide
}

// Maker makes previews and keeps them in memory. It is safe for concurrent
// use.
type Maker struct {
	TempDir string // for Ghostscript's private folders

	cache cache
	gate  gate
	pdf   renderer

	ctx  context.Context // ends with Close
	stop context.CancelFunc
}

// New returns a Maker. busy reports whether a job runs: then only one
// preview is made at a time, so the job keeps the CPU (PV-3).
func New(busy func() bool) *Maker {
	m := &Maker{cache: cache{max: maxCache}}
	m.ctx, m.stop = context.WithCancel(context.Background())
	m.gate.limit = func() int {
		if busy() {
			return 1
		}
		return min(runtime.NumCPU(), 4)
	}
	return m
}

// closeWait is how long Close waits at most: Ghostscript can't be stopped while it is being compiled.
const closeWait = 4 * time.Second

// Close ends all work and waits for it, so that TempDir can be deleted.
func (m *Maker) Close() {
	m.stop()
	for end := time.Now().Add(closeWait); m.gate.used() && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
}

// key is what the cache finds a preview by (PV-4).
type key struct {
	file  string // the file's handle
	page  int    // 0 for pictures
	large bool
}

// Picture returns a picture's preview as JPEG. handle identifies the file.
func (m *Maker) Picture(ctx context.Context, handle, path string, large bool) ([]byte, error) {
	k := key{handle, 0, large}
	if b, err, ok := m.cache.get(k); ok {
		return b, err
	}
	if err := m.gate.enter(ctx); err != nil {
		return nil, err
	}
	defer m.gate.leave()
	if b, err, ok := m.cache.get(k); ok { // made while this one waited
		return b, err
	}
	im, err := img.Thumbnail(ctx, path, side(large), !large)
	var b []byte
	if err == nil {
		b, err = encode(im)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	m.cache.put(k, b, err)
	return b, err
}

func encode(im image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: quality})
	return buf.Bytes(), err
}

// --- cache --------------------------------------------------------------------

// cache keeps the previews used last, up to max bytes. Failures are kept,
// too: trying again would fail again.
type cache struct {
	mu   sync.Mutex
	max  int
	size int
	used list.List // of *entry, the last used in front
	m    map[key]*list.Element
}

type entry struct {
	k   key
	b   []byte
	err error
}

func (e *entry) size() int { return len(e.b) + 256 }

func (c *cache) get(k key) ([]byte, error, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.m[k]
	if !ok {
		return nil, nil, false
	}
	c.used.MoveToFront(el)
	e := el.Value.(*entry)
	return e.b, e.err, true
}

func (c *cache) put(k key, b []byte, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[key]*list.Element{}
	}
	if el, ok := c.m[k]; ok {
		c.drop(el)
	}
	e := &entry{k, b, err}
	c.m[k] = c.used.PushFront(e)
	c.size += e.size()
	for c.size > c.max && c.used.Len() > 1 {
		c.drop(c.used.Back())
	}
}

func (c *cache) drop(el *list.Element) {
	e := c.used.Remove(el).(*entry)
	delete(c.m, e.k)
	c.size -= e.size()
}

// Forget drops what is kept of documents and pictures the page doesn't need
// any more.
func (m *Maker) Forget(handles ...string) {
	gone := map[string]bool{}
	for _, h := range handles {
		gone[h] = true
	}
	m.cache.mu.Lock()
	for k, el := range m.cache.m {
		if gone[k.file] {
			m.cache.drop(el)
		}
	}
	m.cache.mu.Unlock()
	m.pdf.mu.Lock()
	defer m.pdf.mu.Unlock()
	for h := range gone {
		// A run still at it finishes for whoever waits; nobody finds it here.
		delete(m.pdf.docs, h)
	}
}

// --- gate ---------------------------------------------------------------------

// gate lets a limited number in at a time, in the order they came. The limit
// may change between calls.
type gate struct {
	limit func() int

	mu      sync.Mutex
	running int
	waiting list.List // of chan struct{}
}

func (g *gate) enter(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	g.mu.Lock()
	if g.waiting.Len() == 0 && g.running < g.limit() {
		g.running++
		g.mu.Unlock()
		return nil
	}
	turn := make(chan struct{})
	el := g.waiting.PushBack(turn)
	g.mu.Unlock()
	select {
	case <-turn:
		return nil
	case <-ctx.Done():
		g.mu.Lock()
		defer g.mu.Unlock()
		select {
		case <-turn: // let in at the same moment: pass it on
			g.running--
			g.next()
		default:
			g.waiting.Remove(el)
		}
		return ctx.Err()
	}
}

// used: someone is in.
func (g *gate) used() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running > 0
}

func (g *gate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running--
	g.next()
}

// next lets waiting ones in while there is room; g.mu is held.
func (g *gate) next() {
	for g.waiting.Len() > 0 && (g.running == 0 || g.running < g.limit()) {
		close(g.waiting.Remove(g.waiting.Front()).(chan struct{}))
		g.running++
	}
}
