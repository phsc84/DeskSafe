//go:build windows

package recycle

import (
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/testutil/drive"
)

// fakeObject stands for an object of Windows whose methods answer what a test wants.
type fakeObject struct {
	vtbl     *[32]uintptr
	fail     int // the method that fails
	aborted  bool
	quiet    bool // the progress sink hears nothing
	keep     bool // the file stays although everything reports success
	path     string
	flags    uintptr
	sink     *sink
	released int
}

var fakeVtbl = func() *[32]uintptr {
	hr := func(f *fakeObject, method int) uintptr {
		if f.fail == method {
			return eAbort
		}
		return sOK
	}
	var v [32]uintptr
	v[vtRelease] = syscall.NewCallback(func(f *fakeObject) uintptr { f.released++; return 0 })
	v[vtSetOperationFlags] = syscall.NewCallback(func(f *fakeObject, flags uintptr) uintptr {
		f.flags = flags
		return hr(f, vtSetOperationFlags)
	})
	v[vtDeleteItem] = syscall.NewCallback(func(f *fakeObject, _ uintptr, s *sink) uintptr {
		f.sink = s
		return hr(f, vtDeleteItem)
	})
	v[vtPerformOperations] = syscall.NewCallback(func(f *fakeObject) uintptr {
		if !f.quiet {
			f.sink.recycled = true
		}
		if !f.keep {
			os.Remove(f.path)
		}
		return hr(f, vtPerformOperations)
	})
	v[vtAnyOperationsAbort] = syscall.NewCallback(func(f *fakeObject, out *int32) uintptr {
		if f.aborted {
			*out = 1
		}
		return sOK
	})
	return &v
}()

// TestOperationFails: whatever step fails, and whatever Windows says about it, a file counts as recycled only
// when nothing speaks against it (FR-10). Every object is released.
func TestOperationFails(t *testing.T) {
	operation, item := newOperation, newItem
	defer func() { newOperation, newItem = operation, item }()
	for name, c := range map[string]struct {
		op             fakeObject
		noOp, noItem   bool
		want           string // "" is success
		opFree, itFree int
	}{
		"success":      {want: "", opFree: 1, itFree: 1},
		"no operation": {noOp: true, want: "starting"},
		"flags":        {op: fakeObject{fail: vtSetOperationFlags}, want: "options", opFree: 1},
		"no item":      {noItem: true, want: "finding the file", opFree: 1},
		"delete":       {op: fakeObject{fail: vtDeleteItem}, want: "preparing", opFree: 1, itFree: 1},
		"perform":      {op: fakeObject{fail: vtPerformOperations}, want: "moving", opFree: 1, itFree: 1},
		"aborted":      {op: fakeObject{aborted: true}, want: ErrNotRecycled.Error(), opFree: 1, itFree: 1},
		"not reported": {op: fakeObject{quiet: true}, want: ErrNotRecycled.Error(), opFree: 1, itFree: 1},
		"still there":  {op: fakeObject{keep: true}, want: ErrNotRecycled.Error(), opFree: 1, itFree: 1},
	} {
		op, it := c.op, fakeObject{vtbl: fakeVtbl}
		op.vtbl, op.path = fakeVtbl, file(t, t.TempDir(), "a.txt")
		made := func(f *fakeObject, no bool) (comObject, uintptr) {
			if no {
				return 0, eAbort
			}
			return comObject(uintptr(unsafe.Pointer(f))), sOK
		}
		newOperation = func() (comObject, uintptr) { return made(&op, c.noOp) }
		newItem = func(*uint16) (comObject, uintptr) { return made(&it, c.noItem) }
		err := recycleFile(op.path)
		if c.want == "" {
			if err != nil || op.flags&(fofAllowUndo|fofxRecycleOnDelete) != fofAllowUndo|fofxRecycleOnDelete {
				t.Errorf("%s: %v, flags 0x%X", name, err, op.flags)
			}
		} else if !errors.Is(err, ErrNotRecycled) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if op.released != c.opFree || it.released != c.itFree {
			t.Errorf("%s: released %d and %d times", name, op.released, it.released)
		}
	}
	comObject(0).release() // nothing was made: nothing to do
}

func TestClose(t *testing.T) {
	b := New()
	b.Close()
	b.Close() // twice is harmless
	select {
	case _, open := <-b.requests:
		if open {
			t.Error("still open")
		}
	case <-time.After(5 * time.Second):
		t.Error("the thread was not told to end")
	}
}

// TestFinalPath: a drive letter or share that stands for a folder is looked through, so that NoBin judges the
// drive on which the files really are.
func TestFinalPath(t *testing.T) {
	dir := t.TempDir()
	real := finalPath(dir)
	a, err1 := os.Stat(dir)
	b, err2 := os.Stat(real)
	if err1 != nil || err2 != nil || !os.SameFile(a, b) || strings.HasPrefix(real, `\\`) {
		t.Fatalf("%s: %s", dir, real)
	}
	root, unplug := drive.Map(t, dir)
	if got := finalPath(root); !strings.EqualFold(got, real) {
		t.Errorf("%s: %s, want %s", root, got, real)
	}
	unplug()
	if got := finalPath(root); got != root {
		t.Errorf("a drive that is gone: %s", got)
	}
	s := share(t, dir)
	if got := finalPath(s); !strings.HasPrefix(got, `\\localhost\`) {
		t.Errorf("%s: %s", s, got)
	}
}

// TestKeepAwakeState: Windows is told at once, and told that it's over on the same thread (FR-18).
func TestKeepAwakeState(t *testing.T) {
	old := setState
	defer func() { setState = old }()
	type call struct {
		flags  uintptr
		thread uint32
	}
	calls := make(chan call, 4)
	setState = func(flags uintptr) { calls <- call{flags, windows.GetCurrentThreadId()} }
	release := KeepAwake()
	if len(calls) != 1 {
		t.Fatalf("%d calls before it returned", len(calls))
	}
	release()
	release()
	var got []call
	for range 2 {
		select {
		case c := <-calls:
			got = append(got, c)
		case <-time.After(5 * time.Second):
			t.Fatal("Windows was never told that it may sleep again")
		}
	}
	if !slices.Equal([]uintptr{got[0].flags, got[1].flags}, []uintptr{esContinuous | esSystemRequired, esContinuous}) || got[0].thread != got[1].thread {
		t.Errorf("%+v", got)
	}
}
