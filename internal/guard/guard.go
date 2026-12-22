// Package guard keeps a bug in one file's processing from ending the whole
// program. A panic in a goroutine ends the process, and without a console
// nobody would even see why; Go's HTTP server only protects the goroutines
// of its handlers.
package guard

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// ErrPanic is what a caught panic becomes.
var ErrPanic = errors.New("Internal error")

// Call runs f and returns its error. A panic in f becomes an error wrapping
// ErrPanic; Stack returns where it happened.
func Call(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &panicked{value: r, stack: debug.Stack()}
		}
	}()
	return f()
}

type panicked struct {
	value any
	stack []byte
}

func (p *panicked) Error() string { return fmt.Sprintf("%v: %v", ErrPanic, p.value) }
func (p *panicked) Unwrap() error { return ErrPanic }

// Stack is the stack trace of a caught panic, or nil.
func Stack(err error) []byte {
	var p *panicked
	if errors.As(err, &p) {
		return p.stack
	}
	return nil
}
