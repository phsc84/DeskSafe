package server

import (
	"testing"
	"time"
)

// AR-5: only running time without a sign of the page counts.
func TestTick(t *testing.T) {
	f := newFixture(t) // 3 min idle, 10 s after a goodbye
	ticks := func(n int, d time.Duration) bool {
		for range n {
			if f.s.tick(d) {
				return true
			}
		}
		return false
	}
	if ticks(170, time.Second) {
		t.Error("ended before 3 minutes")
	}
	if !ticks(11, time.Second) {
		t.Error("still there after 3 minutes without a ping")
	}

	f.do("POST", "/api/ping", nil)
	if ticks(1, 8*time.Hour) || ticks(20, time.Second) {
		t.Error("ended after the PC woke up, before the page could ping")
	}

	f.do("POST", "/api/bye", nil)
	if ticks(9, time.Second) || !ticks(3, time.Second) {
		t.Error("a goodbye doesn't end it after 10 s")
	}

	f.do("POST", "/api/bye", nil)
	f.do("POST", "/api/ping", nil) // reloaded
	if ticks(60, time.Second) {
		t.Error("ended although the page came back")
	}

	// The last report of the window's place may overtake the goodbye.
	f.do("POST", "/api/bye", nil)
	f.do("POST", "/api/window", map[string]any{"x": 1, "y": 1, "width": 900, "height": 700, "maximized": false})
	if !ticks(12, time.Second) {
		t.Error("the window report counts as the page coming back")
	}

	// A job that outlives the window: 10 s from its end, not 3 minutes.
	f.do("POST", "/api/bye", nil)
	f.s.job = &job{State: stateRunning}
	if ticks(600, time.Second) {
		t.Error("ended while a job runs")
	}
	f.s.job.State = stateDone
	if !ticks(12, time.Second) {
		t.Error("doesn't end after the job")
	}
}
