// Package batch processes many files at the same time: pictures, audio files,
// folder runs. Workers, cancelling and the protection against panics are
// here, once.
package batch

import (
	"context"
	"sync"

	"github.com/phsc84/desksafe/internal/guard"
)

// Task is what is done with n items.
type Task[R any] struct {
	Workers int // how many at the same time; at least 1
	// Do processes item i. ok is false when it was interrupted by a cancel:
	// then the item has no result.
	Do func(ctx context.Context, i int) (r R, ok bool)
	// Failed makes the result of an item whose processing panicked: a bug or
	// a file nobody thought of costs one file, not the program.
	Failed func(i int, err error) R
	// Started and Finished report progress; their calls never overlap. Both
	// may be nil.
	Started  func(i int)
	Finished func(i int, r R)
}

// Run processes items 0 to n-1 and returns their results in order; done tells
// which ones there are. When ctx ends, no further item is started, and Run
// returns once those being processed are over.
func Run[R any](ctx context.Context, n int, t Task[R]) (results []R, done []bool) {
	results, done = make([]R, n), make([]bool, n)
	var mu sync.Mutex
	report := func(f func()) {
		mu.Lock()
		defer mu.Unlock()
		f()
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(max(t.Workers, 1), n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if ctx.Err() != nil {
					continue // cancelled while this item was handed out
				}
				if t.Started != nil {
					report(func() { t.Started(i) })
				}
				err := guard.Call(func() error { results[i], done[i] = t.Do(ctx, i); return nil })
				if err != nil {
					results[i], done[i] = t.Failed(i, err), true
				}
				if done[i] && t.Finished != nil {
					report(func() { t.Finished(i, results[i]) })
				}
			}
		}()
	}
feed:
	for i := range n {
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()
	return results, done
}
