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

func TestCleared(t *testing.T) { // PUI-4
	f := &fake{seq: 7}
	g := NewGuard(f)
	f.copy()
	g.Copied(50 * time.Millisecond)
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
	f := &fake{seq: 7}
	g := NewGuard(f)
	g.Clear() // nothing copied yet
	f.copy()
	g.Copied(time.Hour)
	f.copy() // the user copied something else
	g.Clear()
	if f.count() != 0 {
		t.Error("cleared what the user copied")
	}
}

func TestClearNow(t *testing.T) { // Lock, and the end of DeskSafe
	f := &fake{seq: 7}
	g := NewGuard(f)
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
