// Package clipboard clears the Windows clipboard some time after the Proton Pass export page has copied a
// secret (docs/SPEC-passwords.md PUI-4). It never reads what is on it.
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

// Guard clears the clipboard some time after a copy, unless something else was copied meanwhile.
type Guard struct {
	sys System

	mu      sync.Mutex
	copied  uint32 // the clipboard's state with the secret on it
	pending bool
	timer   *time.Timer
}

// NewGuard returns a guard for sys, or nil without one.
func NewGuard(sys System) *Guard {
	if sys == nil {
		return nil
	}
	return &Guard{sys: sys}
}

// Copied is called right after a secret was copied: the clipboard is cleared after d.
func (g *Guard) Copied(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
	}
	g.copied, g.pending = g.sys.Sequence(), true
	g.timer = time.AfterFunc(d, g.Clear)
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
