package preview

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func pngFile(t *testing.T, w, h int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func idle() bool { return false }

func TestPicture(t *testing.T) { // PV-1, PV-2, PV-4
	m := New(idle)
	p := pngFile(t, 3000, 1500)
	for large, want := range map[bool]image.Point{false: image.Pt(400, 200), true: image.Pt(1600, 800)} {
		b, err := m.Picture(context.Background(), "h", p, large)
		if err != nil {
			t.Fatal(err)
		}
		c, err := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil || c.Width != want.X || c.Height != want.Y {
			t.Errorf("large %v: %d×%d, %v", large, c.Width, c.Height, err)
		}
	}
	os.Remove(p) // the second time it comes from the cache
	if _, err := m.Picture(context.Background(), "h", p, false); err != nil {
		t.Errorf("not cached: %v", err)
	}
	if _, err := m.Picture(context.Background(), "other", p, false); err == nil {
		t.Error("a missing file has a preview")
	}
}

func TestCache(t *testing.T) {
	c := cache{max: 1500}
	k := func(i int) key { return key{"f", i, false} }
	for i := range 3 {
		c.put(k(i), make([]byte, 300), nil) // 556 with overhead: two fit
	}
	if _, _, ok := c.get(k(0)); ok {
		t.Error("the oldest is still there")
	}
	c.get(k(1)) // used: now 2 is the oldest
	c.put(k(3), make([]byte, 300), nil)
	if _, _, ok := c.get(k(2)); ok {
		t.Error("the least recently used is still there")
	}
	c.put(k(4), make([]byte, 9000), nil) // larger than the cache: kept alone
	if _, _, ok := c.get(k(4)); !ok || c.used.Len() != 1 || c.size != 9256 {
		t.Errorf("%d entries, %d bytes", c.used.Len(), c.size)
	}
	c.put(k(5), nil, errors.New("x"))
	if _, err, ok := c.get(k(5)); !ok || err == nil {
		t.Error("a failure isn't kept")
	}
}

func TestGate(t *testing.T) { // PV-3
	var busy atomic.Bool
	g := gate{limit: func() int {
		if busy.Load() {
			return 1
		}
		return 3
	}}
	most := func(n int) int {
		var now, top atomic.Int32
		var wg sync.WaitGroup
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if g.enter(context.Background()) != nil {
					return
				}
				defer g.leave()
				x := now.Add(1)
				for o := top.Load(); x > o && !top.CompareAndSwap(o, x); o = top.Load() {
				}
				time.Sleep(5 * time.Millisecond)
				now.Add(-1)
			}()
		}
		wg.Wait()
		return int(top.Load())
	}
	if n := most(12); n != 3 {
		t.Errorf("idle: %d at a time", n)
	}
	busy.Store(true)
	if n := most(6); n != 1 {
		t.Errorf("busy: %d at a time", n)
	}

	// Giving up while waiting leaves the gate usable.
	g.enter(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	if err := g.enter(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	g.leave()
	if err := g.enter(context.Background()); err != nil || g.running != 1 || g.waiting.Len() != 0 {
		t.Errorf("%v, %d running, %d waiting", err, g.running, g.waiting.Len())
	}
	g.leave()
}
