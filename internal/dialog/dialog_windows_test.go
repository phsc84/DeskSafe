package dialog

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetWindow         = user32.NewProc("GetWindow")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procIsWindowEnabled   = user32.NewProc("IsWindowEnabled")
	procGetDlgItem        = user32.NewProc("GetDlgItem")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procSendMessageW      = user32.NewProc("SendMessageW")
	procGetMessageW       = user32.NewProc("GetMessageW")
	procDispatchMessageW  = user32.NewProc("DispatchMessageW")
	procGetWindowTextW    = user32.NewProc("GetWindowTextW")
	procPostThreadMessage = user32.NewProc("PostThreadMessageW")
)

const (
	gwOwner      = 4
	gwlExStyle   = -20
	wsExTopmost  = 0x8
	wsOverlapped = 0x10CF0000 // with a frame, visible
	wmQuit       = 0x12
	wmClose      = 0x10
	wmSetText    = 0xC
	wmCommand    = 0x111
	idOK         = 1
	fileName     = 0x47C // the field for the name in Open
	folderName   = 0x480 // and in the folder picker
)

// ownerWindow is a window on a thread of its own that handles its messages, as DeskSafe's does.
func ownerWindow(t *testing.T) uintptr {
	t.Helper()
	made, ended := make(chan uintptr), make(chan struct{})
	var thread uint32
	go func() {
		defer close(ended)
		runtime.LockOSThread()
		thread = windows.GetCurrentThreadId()
		w, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16("STATIC"))), uintptr(unsafe.Pointer(utf16("owner"))), wsOverlapped, 60, 60, 500, 400, 0, 0, 0, 0)
		made <- w
		var m [64]byte
		for {
			if r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				break
			}
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		procDestroyWindow.Call(w)
	}()
	w := <-made
	if w == 0 {
		t.Fatal("no window")
	}
	t.Cleanup(func() { procPostThreadMessage.Call(uintptr(thread), wmQuit, 0, 0); <-ended })
	return w
}

var (
	wanted  atomic.Pointer[string]
	foundAt atomic.Uintptr
	// one callback for all: Windows allows only a limited number of them
	look = syscall.NewCallback(func(w uintptr, _ uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(w), &pid) //nolint:errcheck // another process then
		if pid != windows.GetCurrentProcessId() || !windows.IsWindowVisible(windows.HWND(w)) {
			return 1
		}
		if textOf(w) == *wanted.Load() {
			foundAt.Store(w)
			return 0
		}
		return 1
	})
)

func textOf(w uintptr) string {
	var b [300]uint16
	procGetWindowTextW.Call(w, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:])
}

// dialogCalled waits until the dialog with this title is there.
func dialogCalled(t *testing.T, title string) uintptr {
	t.Helper()
	wanted.Store(&title)
	for late := time.Now().Add(30 * time.Second); time.Now().Before(late); time.Sleep(50 * time.Millisecond) {
		foundAt.Store(0)
		windows.EnumWindows(look, nil) //nolint:errcheck // it says "failed" when the search ends early
		if w := foundAt.Load(); w != 0 {
			time.Sleep(300 * time.Millisecond) // until its fields are there
			return w
		}
	}
	t.Fatalf("no dialog %q", title)
	return 0
}

func enabled(w uintptr) bool { r, _, _ := procIsWindowEnabled.Call(w); return r != 0 }

func fill(t *testing.T, dlg uintptr, field uintptr, text string) {
	t.Helper()
	h, _, _ := procGetDlgItem.Call(dlg, field)
	if h == 0 {
		t.Fatalf("no field 0x%X", field)
	}
	procSendMessageW.Call(h, wmSetText, 0, uintptr(unsafe.Pointer(utf16(text))))
}

func ok(dlg uintptr) { procPostMessageW.Call(dlg, wmCommand, idOK, 0) }

func longPath(t *testing.T, path string) string {
	t.Helper()
	from, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 1024)
	if n, err := windows.GetLongPathName(from, &buf[0], uint32(len(buf))); err != nil || int(n) >= len(buf) {
		t.Fatal(n, err)
	}
	return windows.UTF16ToString(buf)
}

// TestDialogs shows every dialog of Windows and answers it, as a person would: it belongs to the window that asked,
// which is blocked meanwhile, and it is not in front of other programs (DLG-2). What was chosen comes back.
func TestDialogs(t *testing.T) {
	dir := longPath(t, t.TempDir()) // as Windows names it: on GitHub, the folder is given with a short name
	owner := ownerWindow(t)
	d := New(func() uintptr { return owner })
	file := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b := file("a ä.pdf"), file("b.pdf")
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	one := func(p string, err error) ([]string, error) {
		if p == "" {
			return nil, err
		}
		return []string{p}, err
	}
	save := filepath.Join(dir, "new")
	for kind, c := range map[string]struct {
		show  func(title string) ([]string, error)
		field uintptr
		text  string
		want  []string
	}{
		"Open several": {func(s string) ([]string, error) { return d.Open(s, true) }, fileName, `"` + a + `" "` + b + `"`, []string{a, b}},
		"Open one":     {func(s string) ([]string, error) { return d.Open(s, false) }, fileName, a, []string{a}},
		"Any":          {d.OpenAny, fileName, a, []string{a}},
		"Pictures":     {d.OpenImages, fileName, file("p.jpg"), []string{filepath.Join(dir, "p.jpg")}},
		"Audio":        {d.OpenAudio, fileName, file("m.mp3"), []string{filepath.Join(dir, "m.mp3")}},
		"Cover":        {func(s string) ([]string, error) { return one(d.OpenCover(s)) }, fileName, file("c.png"), []string{filepath.Join(dir, "c.png")}},
		"Export":       {func(s string) ([]string, error) { return one(d.OpenExport(s)) }, fileName, file("e.zip"), []string{filepath.Join(dir, "e.zip")}},
		"Folder":       {func(s string) ([]string, error) { return one(d.OpenFolder(s)) }, folderName, sub, []string{sub}},
		"Folders":      {d.OpenFolders, folderName, sub, []string{sub}},
		"Save":         {func(s string) ([]string, error) { return one(d.Save(s, save+".pdf")) }, 0, "", []string{save + ".pdf"}},
		"Report":       {func(s string) ([]string, error) { return one(d.SaveReport(s, save+".csv")) }, 0, "", []string{save + ".csv"}},
		"Picture":      {func(s string) ([]string, error) { return one(d.SavePicture(s, save+".png", "png")) }, 0, "", []string{save + ".png"}},
	} {
		title := "DeskSafe test: " + kind
		for _, cancel := range []bool{false, true} {
			if cancel && !slices.Contains([]string{"Open one", "Folder", "Save"}, kind) { // one of each way through the code
				continue
			}
			type answer struct {
				paths []string
				err   error
			}
			got := make(chan answer, 1)
			go func() { p, err := c.show(title); got <- answer{p, err} }()
			dlg := dialogCalled(t, title)
			if o, _, _ := procGetWindow.Call(dlg, gwOwner); o != owner || enabled(owner) {
				t.Errorf("%s: owner %X, want %X, which is blocked: %t", title, o, owner, !enabled(owner))
			}
			index := gwlExStyle
			if style, _, _ := procGetWindowLongPtrW.Call(dlg, uintptr(index)); style&wsExTopmost != 0 {
				t.Errorf("%s stays in front of other programs", title)
			}
			want := c.want
			if cancel {
				want = nil
				procPostMessageW.Call(dlg, wmClose, 0, 0)
			} else {
				if c.field != 0 {
					fill(t, dlg, c.field, c.text)
				}
				ok(dlg)
			}
			var x answer
			for again := 0; ; again++ {
				select {
				case x = <-got:
				case <-time.After(2 * time.Second):
					if again == 10 {
						t.Fatalf("%s (cancel %t): still open", title, cancel)
					}
					if !cancel {
						ok(dlg) // for a folder, the first one may only go to it
					}
					continue
				}
				break
			}
			if x.err != nil || !slices.Equal(x.paths, want) {
				t.Errorf("%s (cancel %t): %q, %v, want %q", title, cancel, x.paths, x.err, want)
			}
			if !enabled(owner) {
				t.Errorf("%s: the window stays blocked", title)
			}
		}
	}
}

// TestTwoWindows: with two of DeskSafe, each dialog belongs to the window that asked (DLG-2).
func TestTwoWindows(t *testing.T) {
	first, second := ownerWindow(t), ownerWindow(t)
	for owner, title := range map[uintptr]string{first: "DeskSafe test: first", second: "DeskSafe test: second"} {
		d := New(func() uintptr { return owner })
		done := make(chan struct{})
		go func() { defer close(done); d.OpenAny(title) }() //nolint:errcheck // cancelled
		defer func() { <-done }()
	}
	a, b := dialogCalled(t, "DeskSafe test: first"), dialogCalled(t, "DeskSafe test: second")
	for dlg, owner := range map[uintptr]uintptr{a: first, b: second} {
		if o, _, _ := procGetWindow.Call(dlg, gwOwner); o != owner {
			t.Errorf("the owner is %X, want %X", o, owner)
		}
		procPostMessageW.Call(dlg, wmClose, 0, 0)
	}
}

// TestWithoutOwner: when the window isn't known, the dialog is at least in front of everything.
func TestWithoutOwner(t *testing.T) {
	done := make(chan []string, 1)
	go func() { p, _ := New(nil).OpenAny("DeskSafe test: nobody"); done <- p }()
	dlg := dialogCalled(t, "DeskSafe test: nobody")
	index := gwlExStyle
	o, _, _ := procGetWindow.Call(dlg, gwOwner)
	if style, _, _ := procGetWindowLongPtrW.Call(o, uintptr(index)); o == 0 || style&wsExTopmost == 0 {
		t.Error("it may open behind other windows")
	}
	procPostMessageW.Call(dlg, wmClose, 0, 0)
	if p := <-done; p != nil {
		t.Error(p)
	}
}
