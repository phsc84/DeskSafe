// Package clipboard clears the Windows clipboard after the Proton Pass export
// viewer has copied a secret (docs/SPEC-passwords.md PUI-4). It never reads or
// writes what is on it: the page does the copying.
package clipboard

import (
	"sync"
	"time"
)

// System is what a Guard needs from the operating system.
type System interface {
	// Sequence changes whenever something is put on the clipboard.
	Sequence() uint32
	// Clear empties the clipboard.
	Clear() error
}

// Guard clears the clipboard some time after a copy, unless something else
// was copied meanwhile. The page can't do it: a browser lets a page change the
// clipboard only while its window has the focus, and the user is by then
// where the secret was needed.
type Guard struct {
	sys System
	// How long to wait for the copy to arrive, and for the clipboard to be
	// still: the browser says that it has copied before it has.
	arrive, still, poll time.Duration

	mu      sync.Mutex
	before  uint32
	copied  uint32 // the clipboard's state with the secret on it
	pending bool
	timer   *time.Timer
}

// NewGuard returns a guard for sys, or nil without one.
func NewGuard(sys System) *Guard {
	if sys == nil {
		return nil
	}
	return &Guard{sys: sys, arrive: 2 * time.Second, still: 150 * time.Millisecond, poll: 20 * time.Millisecond}
}

// Expect is called right before the page copies something.
func (g *Guard) Expect() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.before = g.sys.Sequence()
}

// Copied is called after it: the clipboard is cleared after d. It reports
// whether the copy was seen.
func (g *Guard) Copied(d time.Duration) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now, quiet := g.before, time.Duration(0)
	for waited := time.Duration(0); quiet < g.still; waited += g.poll {
		if n := g.sys.Sequence(); n != now {
			now, quiet = n, 0
		} else if now != g.before {
			quiet += g.poll
		} else if waited >= g.arrive {
			return false
		}
		time.Sleep(g.poll)
	}
	if g.timer != nil {
		g.timer.Stop()
	}
	g.copied, g.pending = now, true
	g.timer = time.AfterFunc(d, g.Clear)
	return true
}

// Clear clears the clipboard now if the secret is still on it.
func (g *Guard) Clear() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	if g.pending && g.sys.Sequence() == g.copied {
		g.sys.Clear() //nolint:errcheck // tried several times; nothing else to do
	}
	g.pending = false
}
