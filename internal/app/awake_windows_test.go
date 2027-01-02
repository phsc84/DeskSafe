package app

import (
	"context"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/core"
)

// TestJobsKeepThePCAwake asks Windows itself: while a job runs, whichever it is, the PC doesn't go to sleep (WN-3).
func TestJobsKeepThePCAwake(t *testing.T) {
	ask := windows.NewLazySystemDLL("powrprof.dll").NewProc("CallNtPowerInformation")
	awake := func() bool {
		const executionState, systemRequired = 16, 1
		var flags uint32
		if r, _, _ := ask.Call(executionState, 0, 0, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags)); r != 0 {
			t.Skipf("Windows doesn't tell: 0x%X", r)
		}
		return flags&systemRequired != 0
	}
	if awake() {
		t.Skip("another program keeps this PC awake")
	}
	w := start(t)
	w.a.open("compress")
	goOn, kept := make(chan struct{}), false
	w.a.page().shared().start(job{run: func(context.Context, func(core.Progress)) error { kept = awake(); <-goOn; return nil }, done: func(error, time.Duration) {}})
	close(goOn)
	w.settle()
	if !kept {
		t.Error("the PC may go to sleep during a job")
	}
	for late := time.Now().Add(10 * time.Second); awake(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("the PC stays awake after the job")
		}
	}
}
