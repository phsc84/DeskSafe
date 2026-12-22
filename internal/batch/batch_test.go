package batch

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	var running, most atomic.Int32
	started, finished := 0, 0 // without a lock: the calls never overlap (-race)
	r, done := Run(t.Context(), 50, Task[string]{
		Workers: 4,
		Do: func(_ context.Context, i int) (string, bool) {
			n := running.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			defer running.Add(-1)
			time.Sleep(time.Millisecond)
			if i == 7 {
				panic("bug")
			}
			return "ok", true
		},
		Failed:   func(_ int, err error) string { return err.Error() },
		Started:  func(int) { started++ },
		Finished: func(int, string) { finished++ },
	})
	if started != 50 || finished != 50 || slices.Contains(done, false) || most.Load() > 4 {
		t.Errorf("%d started, %d finished, %d at once", started, finished, most.Load())
	}
	for i, s := range r {
		if (i == 7) != strings.Contains(s, "bug") {
			t.Errorf("%d: %q", i, s)
		}
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	r, done := Run(ctx, 1000, Task[int]{
		Workers: 2,
		Do: func(ctx context.Context, i int) (int, bool) {
			if i == 5 {
				cancel()
			}
			if i > 5 {
				<-ctx.Done() // the other worker may get here before the cancel
			}
			return i, ctx.Err() == nil
		},
	})
	n := 0
	for i := range done {
		if done[i] {
			n++
			if r[i] != i {
				t.Errorf("%d: %d", i, r[i])
			}
		}
	}
	if n > 5 || done[5] {
		t.Errorf("%d finished", n)
	}
}

func TestNothing(t *testing.T) {
	if r, done := Run(t.Context(), 0, Task[int]{}); len(r)+len(done) != 0 {
		t.Error(r, done)
	}
}
