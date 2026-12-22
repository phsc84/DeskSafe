package clipboard

import (
	"sync"
	"testing"
	"time"
)

type fake struct {
	mu      sync.Mutex
	seq     uint32
	cleared int
}

func (f *fake) Sequence() uint32 { f.mu.Lock(); defer f.mu.Unlock(); return f.seq }
func (f *fake) Clear() error     { f.mu.Lock(); defer f.mu.Unlock(); f.seq++; f.cleared++; return nil }
func (f *fake) copy()            { f.mu.Lock(); defer f.mu.Unlock(); f.seq++ }
func (f *fake) count() int       { f.mu.Lock(); defer f.mu.Unlock(); return f.cleared }

func newFake() (*fake, *Guard) {
	f := &fake{seq: 7}
	g := NewGuard(f)
	g.arrive, g.still, g.poll = 200*time.Millisecond, 20*time.Millisecond, 2*time.Millisecond
	return f, g
}

func TestCleared(t *testing.T) { // PUI-4
	f, g := newFake()
	g.Expect()
	// The copy arrives after the browser has announced it, in several steps.
	go func() {
		time.Sleep(20 * time.Millisecond)
		f.copy()
		time.Sleep(5 * time.Millisecond)
		f.copy()
	}()
	if !g.Copied(50 * time.Millisecond) {
		t.Fatal("copy not seen")
	}
	if f.count() != 0 {
		t.Error("cleared at once")
	}
	for i := 0; f.count() == 0 && i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if f.count() != 1 {
		t.Error("not cleared")
	}
}

func TestOthersStay(t *testing.T) {
	f, g := newFake()
	g.Clear() // nothing copied yet
	g.Expect()
	f.copy()
	if !g.Copied(time.Hour) {
		t.Fatal("copy not seen")
	}
	f.copy() // the user copied something else
	g.Clear()
	if f.count() != 0 {
		t.Error("cleared what the user copied")
	}
	// The copy didn't work: the clipboard still has what was there before.
	g.Expect()
	if g.Copied(time.Hour) {
		t.Error("copy seen")
	}
	g.Clear()
	if f.count() != 0 {
		t.Error("cleared what was there before")
	}
}

func TestClearNow(t *testing.T) { // Lock, and the end of DeskSafe
	f, g := newFake()
	g.Expect()
	f.copy()
	g.Copied(time.Hour)
	g.Clear()
	g.Clear()
	if f.count() != 1 {
		t.Errorf("cleared %d times", f.count())
	}
}

func TestNone(t *testing.T) {
	if NewGuard(nil) != nil {
		t.Error("guard without a clipboard")
	}
}
