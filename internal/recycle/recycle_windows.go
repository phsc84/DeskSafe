//go:build windows

package recycle

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procCoUninitialize              = ole32.NewProc("CoUninitialize")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	procSetThreadExecutionState     = kernel32.NewProc("SetThreadExecutionState")

	clsidFileOperation = windows.GUID{Data1: 0x3AD05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xB8, 0x5B, 0xDB, 0x8E, 0x09}}
	iidIFileOperation  = windows.GUID{Data1: 0x947AAB5F, Data2: 0x0A5C, Data3: 0x4C13, Data4: [8]byte{0xB4, 0xD6, 0x4B, 0xF7, 0x83, 0x6F, 0xC9, 0xF8}}
	iidIShellItem      = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
	iidIUnknown        = windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIProgressSink   = windows.GUID{Data1: 0x04B0F1A7, Data2: 0x9490, Data3: 0x44BC, Data4: [8]byte{0x96, 0xE1, 0x42, 0x96, 0xA3, 0x12, 0x52, 0xE2}}
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	clsctxAll               = 0x17

	fofSilent            = 0x0004
	fofNoConfirmation    = 0x0010
	fofAllowUndo         = 0x0040
	fofNoErrorUI         = 0x0400
	fofxRecycleOnDelete  = 0x00080000
	fofxEarlyFailure     = 0x00100000
	tsfRecycleIfPossible = 0x80 // TSF_DELETE_RECYCLE_IF_POSSIBLE

	sOK          = 0
	eAbort       = 0x80004004
	eNoInterface = 0x80004002

	// Vtable indexes: IUnknown 0-2; IFileOperation.
	vtRelease            = 2
	vtSetOperationFlags  = 5
	vtDeleteItem         = 18
	vtPerformOperations  = 21
	vtAnyOperationsAbort = 22
)

// --- the progress sink ------------------------------------------------------

// sink is an IFileOperationProgressSink. Without it, Windows deletes a file
// permanently when it can't go to the bin (drive without one, file larger
// than the bin, bin switched off): the flags alone don't prevent that when
// no dialog may be shown. PreDeleteItem is told whether the file is really
// going to the bin, and refuses otherwise.
type sink struct {
	vtbl     *[19]uintptr
	recycled bool // PostDeleteItem reported success
}

var sinkVtbl = sync.OnceValue(func() *[19]uintptr {
	// Callbacks for the methods that only answer S_OK, by argument count.
	ok1 := syscall.NewCallback(func(*sink) uintptr { return sOK })
	ok2 := syscall.NewCallback(func(*sink, uintptr) uintptr { return sOK })
	ok3 := syscall.NewCallback(func(_ *sink, _, _ uintptr) uintptr { return sOK })
	ok4 := syscall.NewCallback(func(_ *sink, _, _, _ uintptr) uintptr { return sOK })
	ok5 := syscall.NewCallback(func(_ *sink, _, _, _, _ uintptr) uintptr { return sOK })
	ok6 := syscall.NewCallback(func(_ *sink, _, _, _, _, _ uintptr) uintptr { return sOK })
	ok7 := syscall.NewCallback(func(_ *sink, _, _, _, _, _, _ uintptr) uintptr { return sOK })
	ok8 := syscall.NewCallback(func(_ *sink, _, _, _, _, _, _, _ uintptr) uintptr { return sOK })
	query := syscall.NewCallback(func(s *sink, iid *windows.GUID, out **sink) uintptr {
		if *iid == iidIUnknown || *iid == iidIProgressSink {
			*out = s
			return sOK
		}
		*out = nil
		return eNoInterface
	})
	// The sink lives as long as the Go code that made it, so its reference
	// count doesn't matter.
	ref := syscall.NewCallback(func(*sink) uintptr { return 1 })
	preDelete := syscall.NewCallback(func(_ *sink, flags, _ uintptr) uintptr {
		if flags&tsfRecycleIfPossible == 0 {
			return eAbort
		}
		return sOK
	})
	postDelete := syscall.NewCallback(func(s *sink, _, _, hr, _ uintptr) uintptr {
		s.recycled = int32(hr) >= 0
		return sOK
	})
	return &[19]uintptr{
		query, ref, ref,
		ok1,        // StartOperations
		ok2,        // FinishOperations(hr)
		ok4,        // PreRenameItem(flags, item, name)
		ok6,        // PostRenameItem(flags, item, name, hr, new)
		ok5,        // PreMoveItem(flags, item, folder, name)
		ok7,        // PostMoveItem(flags, item, folder, name, hr, new)
		ok5,        // PreCopyItem
		ok7,        // PostCopyItem
		preDelete,  // PreDeleteItem(flags, item)
		postDelete, // PostDeleteItem(flags, item, hr, new)
		ok4,        // PreNewItem(flags, folder, name)
		ok8,        // PostNewItem(flags, folder, name, template, attributes, hr, new)
		ok3,        // UpdateProgress(total, done)
		ok1,        // ResetTimer
		ok1,        // PauseTimer
		ok1,        // ResumeTimer
	}
})

// --- the bin ----------------------------------------------------------------

// Bin moves files to the Recycle Bin, one after the other, on its own COM
// thread. It is safe for concurrent use.
type Bin struct {
	requests chan func()
	once     sync.Once
}

// New starts the thread; Close ends it.
func New() *Bin {
	b := &Bin{requests: make(chan func())}
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE); int32(hr) >= 0 {
			defer procCoUninitialize.Call()
		}
		for f := range b.requests {
			f()
		}
	}()
	return b
}

// Close ends the thread. No Recycle may follow.
func (b *Bin) Close() { b.once.Do(func() { close(b.requests) }) }

// Recycle moves one file to the Recycle Bin. On any error the file is still
// there; it is never deleted permanently.
func (b *Bin) Recycle(path string) error {
	done := make(chan error, 1)
	b.requests <- func() { done <- recycleFile(path) }
	return <-done
}

// The calls of Windows that make its objects; tests put their own there.
var (
	newOperation = func() (op comObject, hr uintptr) {
		hr, _, _ = procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxAll,
			uintptr(unsafe.Pointer(&iidIFileOperation)), uintptr(unsafe.Pointer(&op)))
		return op, hr
	}
	newItem = func(name *uint16) (item comObject, hr uintptr) {
		hr, _, _ = procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(name)), 0,
			uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item)))
		return item, hr
	}
)

func recycleFile(path string) error {
	fail := func(step string, hr uintptr) error {
		return fmt.Errorf("%w (%s: 0x%08X)", ErrNotRecycled, step, uint32(hr))
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return err
	}
	op, hr := newOperation()
	if int32(hr) < 0 {
		return fail("starting", hr)
	}
	defer op.release()
	if hr := op.call(vtSetOperationFlags,
		fofAllowUndo|fofNoConfirmation|fofSilent|fofNoErrorUI|fofxRecycleOnDelete|fofxEarlyFailure); int32(hr) < 0 {
		return fail("options", hr)
	}
	item, hr := newItem(name)
	if int32(hr) < 0 {
		return fail("finding the file", hr)
	}
	defer item.release()

	s := &sink{vtbl: sinkVtbl()}
	var pin runtime.Pinner // COM keeps the pointer until the operation is done
	pin.Pin(s)
	pin.Pin(s.vtbl)
	defer pin.Unpin()
	if hr := op.call(vtDeleteItem, uintptr(item), uintptr(unsafe.Pointer(s))); int32(hr) < 0 {
		return fail("preparing", hr)
	}
	if hr := op.call(vtPerformOperations); int32(hr) < 0 {
		return fail("moving", hr)
	}
	var aborted int32
	op.call(vtAnyOperationsAbort, uintptr(unsafe.Pointer(&aborted)))
	if aborted != 0 || !s.recycled {
		return ErrNotRecycled
	}
	if _, err := os.Lstat(abs); err == nil {
		return ErrNotRecycled
	}
	return nil
}

type comObject uintptr

// call calls vtable method index; uintptrescapes keeps objects passed as
// uintptr(unsafe.Pointer(&x)) alive until it returns.
//
//go:uintptrescapes
func (o comObject) call(index int, args ...uintptr) uintptr {
	obj := *(*unsafe.Pointer)(unsafe.Pointer(&o))
	vtbl := *(**[32]uintptr)(obj)
	r, _, _ := syscall.SyscallN(vtbl[index], append([]uintptr{uintptr(o)}, args...)...)
	return r
}

func (o comObject) release() {
	if o != 0 {
		o.call(vtRelease)
	}
}

// --- drives -----------------------------------------------------------------

// NoBin reports whether the folder is on a drive without a Recycle Bin:
// network shares, and removable and optical drives. (External hard disks
// count as fixed for Windows and have one.) drive is the share or drive to
// show to the user. When the drive can't be determined, it counts as one
// with a bin, so nothing is deleted permanently by mistake.
func NoBin(dir string) (drive string, none bool) {
	p := finalPath(dir) // junctions and mapped or substituted drives
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", false
	}
	root := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetVolumePathName(name, &root[0], uint32(len(root))); err != nil {
		return "", false
	}
	switch windows.GetDriveType(&root[0]) {
	case windows.DRIVE_REMOTE, windows.DRIVE_REMOVABLE, windows.DRIVE_CDROM, windows.DRIVE_RAMDISK:
		return strings.TrimSuffix(windows.UTF16ToString(root), `\`), true
	}
	return "", false
}

// finalPath resolves dir to where it really is, "\\server\share\…" for
// network folders; dir itself when that fails.
func finalPath(dir string) string {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return dir
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return dir
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil || n == 0 || int(n) > len(buf) {
		return dir
	}
	p := windows.UTF16ToString(buf[:n])
	if rest, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(p, `\\?\`)
}

// --- power ------------------------------------------------------------------

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

// setState is Windows' SetThreadExecutionState; tests watch it.
var setState = func(flags uintptr) { procSetThreadExecutionState.Call(flags) } //nolint:errcheck

// KeepAwake keeps Windows from going to sleep until release is called; the
// display may still turn off (FR-18). The setting belongs to a thread, so
// one is held for the time.
func KeepAwake() (release func()) {
	stop, ready := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		setState(esContinuous | esSystemRequired)
		close(ready)
		<-stop
		setState(esContinuous)
	}()
	<-ready
	var once sync.Once
	return func() { once.Do(func() { close(stop) }) }
}
