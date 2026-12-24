//go:build windows

package recycle

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// call calls method i of a sink the way Windows does.
//
//go:uintptrescapes
func (s *sink) call(i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(s.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(s))}, args...)...)
	return r
}

// TestSink: the answers on which it depends that nothing is deleted permanently (FR-10).
func TestSink(t *testing.T) {
	const preDelete, postDelete = 11, 12
	s := &sink{vtbl: sinkVtbl()}
	if r := s.call(preDelete, tsfRecycleIfPossible, 0); r != sOK {
		t.Errorf("a file that goes to the bin: 0x%X", r)
	}
	for _, flags := range []uintptr{0, 1, 0x40, 0x100} {
		if r := s.call(preDelete, flags, 0); uint32(r) != eAbort {
			t.Errorf("flags 0x%X, deleted permanently: 0x%X, want an abort", flags, r)
		}
	}
	if s.call(postDelete, 0, 0, 0, 0); !s.recycled {
		t.Error("success isn't noted")
	}
	if s.call(postDelete, 0, 0, eAbort, 0); s.recycled {
		t.Error("a failure counts as success")
	}

	// Every other method agrees, whatever it is given.
	args := map[int]int{3: 0, 4: 1, 5: 3, 6: 5, 7: 4, 8: 6, 9: 4, 10: 6, 13: 3, 14: 7, 15: 2, 16: 0, 17: 0, 18: 0}
	for i, n := range args {
		if r := s.call(i, make([]uintptr, n)...); r != sOK {
			t.Errorf("method %d: 0x%X", i, r)
		}
	}
	if s.call(1) != 1 || s.call(2) != 1 {
		t.Error("reference count")
	}
}

func TestSinkInterfaces(t *testing.T) {
	s := &sink{vtbl: sinkVtbl()}
	for _, c := range []struct {
		iid  windows.GUID
		want uintptr
	}{{iidIUnknown, sOK}, {iidIProgressSink, sOK}, {iidIShellItem, eNoInterface}} {
		var out *sink
		r := s.call(0, uintptr(unsafe.Pointer(&c.iid)), uintptr(unsafe.Pointer(&out)))
		if uint32(r) != uint32(c.want) || (out == s) != (c.want == sOK) {
			t.Errorf("%v: 0x%X, %p", c.iid, r, out)
		}
	}
}

// TestImpossibleNames: a name that Windows can't have is an error, and no reason to delete anything.
func TestImpossibleNames(t *testing.T) {
	b := New()
	defer b.Close()
	if err := b.Recycle("a\x00b"); err == nil {
		t.Error("recycled")
	}
	if err := b.Recycle(filepath.Join(t.TempDir(), strings.Repeat("x", 300))); !errors.Is(err, ErrNotRecycled) {
		t.Errorf("a name that is too long: %v", err)
	}
	if d, none := NoBin("a\x00b"); none || d != "" {
		t.Errorf("NoBin: %q, %v", d, none)
	}
	if p := finalPath("a\x00b"); p != "a\x00b" {
		t.Errorf("finalPath: %q", p)
	}
}
