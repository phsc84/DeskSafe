package gui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
	"golang.org/x/sys/windows"
)

// What a person would try with their hands (docs/GUIDE-test.md), done with the messages that Windows sends for it.

const swMinimize = 6

var (
	kernel              = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc     = kernel.NewProc("GlobalAlloc")
	procGlobalLock      = kernel.NewProc("GlobalLock")
	procGlobalUnlock    = kernel.NewProc("GlobalUnlock")
	procSystemParameter = windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW")
)

// dropped is what Explorer hands over when paths are dropped: a DROPFILES and the paths behind it.
func dropped(t *testing.T, paths ...string) uintptr {
	t.Helper()
	const head, zeroed = 20, 0x42 // movable and zeroed, as DragFinish frees it
	var text []uint16
	for _, p := range paths {
		u, err := windows.UTF16FromString(p)
		if err != nil {
			t.Fatal(err)
		}
		text = append(text, u...)
	}
	text = append(text, 0)
	h, _, _ := procGlobalAlloc.Call(zeroed, uintptr(head+2*len(text)))
	at, _, _ := syscall.SyscallN(procGlobalLock.Addr(), h)
	if at == 0 {
		t.Fatal("no memory")
	}
	b := unsafe.Slice(*(**byte)(unsafe.Pointer(&at)), head+2*len(text))
	b[0], b[16] = head, 1 // where the paths begin, and that they are UTF-16
	for i, c := range text {
		b[head+2*i], b[head+2*i+1] = byte(c), byte(c>>8)
	}
	procGlobalUnlock.Call(h)
	return h
}

// TestDropFromExplorer: files and folders that Windows hands over reach every page that takes some (DND-1, DB-4).
func TestDropFromExplorer(t *testing.T) {
	p := newPages(t)
	folder := filepath.Dir(p.pictures("in")[0])
	doc := p.put("Ünï & cödé.pdf", p.read("pdf/testdata/five-pages.pdf"))
	second := p.put("b.pdf", p.read("pdf/testdata/photo.pdf"))
	song := p.put("song.mp3", []byte("no music"))
	drop := func(paths ...string) {
		t.Helper()
		win32.SendMessage(p.w.hwnd, win32.WM_DROPFILES, dropped(t, paths...), 0)
		p.until(t, "the drop", func() bool { return !p.dirty })
	}
	for _, c := range []struct {
		tool string
		rows int
		drop []string
	}{{"merge", 2, []string{doc, second}}, {"compress", 2, []string{doc, second}}, {"rename", 3, []string{doc, second, folder}}, {"tags", 1, []string{song}}} {
		p.open(c.tool)
		drop(c.drop...)
		p.wait("the files", listed(c.rows))
	}
	p.open("pages")
	drop(doc)
	p.wait("the pages", listed(5))
	p.open("convert")
	drop(folder)
	p.wait("the folder", func(s view.Screen) bool {
		f, ok := s.FieldOf("source")
		return ok && f.Value == "folder"
	})
}

// TestDropWhileAsking: nothing is taken while a dialog is open, as its answer is for the page as it was.
func TestDropWhileAsking(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "list")
	n.modal = true
	win32.SendMessage(n.w.hwnd, win32.WM_DROPFILES, dropped(t, `C:\a.pdf`), 0)
	n.modal = false
	if s.drops != nil {
		t.Error(s.drops)
	}
	win32.SendMessage(n.w.hwnd, win32.WM_DROPFILES, dropped(t, `C:\a.pdf`, `C:\b`), 0)
	if !slices.Equal(s.drops, []string{`C:\a.pdf`, `C:\b`}) {
		t.Error(s.drops)
	}
}

// TestOtherMonitor: dragged to a monitor with another scale, the window takes the size that Windows gives it, and
// every page fits; back again, all is as before.
func TestOtherMonitor(t *testing.T) {
	n, s := newTest(t)
	n.w.minW, n.w.minH = 0, 0
	before := n.w.theme.Scale
	for page := range s.pages {
		n.show(t, s, page)
		for _, dpi := range []int32{144, 192, 120, int32(before)} {
			to := win32.Rect{Left: 20, Top: 20, Right: 20 + 1040*dpi/96, Bottom: 20 + 800*dpi/96}
			win32.SendMessage(n.w.hwnd, win32.WM_DPICHANGED, uintptr(dpi)|uintptr(dpi)<<16, uintptr(unsafe.Pointer(&to)))
			n.until(t, "the page", func() bool { return !n.dirty })
			if got := win32.WindowRect(n.w.hwnd); got != to || n.w.theme.Scale != widget.Scale(dpi) {
				t.Errorf("%s at %d: %v at scale %d, want %v", page, dpi, got, n.w.theme.Scale, to)
			}
			checkLayout(t, n, fmt.Sprint(page, " on a monitor with ", dpi))
		}
	}
}

// highContrast switches the high-contrast theme of Windows on until the test ends. Only on a machine of GitHub: on a
// PC it would change the colours of everything.
func highContrast(t *testing.T) {
	t.Helper()
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("changes the colours of Windows, so it only runs on GitHub")
	}
	type setting struct {
		size, flags uint32
		scheme      *uint16
	}
	const get, set, on = 0x42, 0x43, 1
	var was setting
	was.size = uint32(unsafe.Sizeof(was))
	if r, _, err := procSystemParameter.Call(get, uintptr(was.size), uintptr(unsafe.Pointer(&was)), 0); r == 0 {
		t.Fatal(err)
	}
	now := was
	now.flags |= on
	if r, _, err := procSystemParameter.Call(set, uintptr(now.size), uintptr(unsafe.Pointer(&now)), 2); r == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { procSystemParameter.Call(set, uintptr(was.size), uintptr(unsafe.Pointer(&was)), 2) })
	for late := time.Now().Add(20 * time.Second); !win32.HighContrastOn(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(late) {
			t.Skip("Windows doesn't switch to high contrast here")
		}
	}
}

// TestHighContrast: the window changes to the colours of Windows while it is open, and every page fits and can be
// read.
func TestHighContrast(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "form")
	usual := widget.HighContrast()
	highContrast(t)
	// Windows says first that the theme is on, then changes the colours, one message each.
	n.until(t, "the colours of high contrast", func() bool {
		now := widget.HighContrast()
		return !n.dirty && now != usual && n.w.theme.Palette == now
	})
	for page := range s.pages {
		n.show(t, s, page)
		checkLayout(t, n, page+" in high contrast")
		guitest.Shot(t, n.w.hwnd, page+"-contrast")
		px, width := guitest.Screen(n.w.hwnd)
		back, count := [3]byte{}, map[[3]byte]int{}
		for i := 0; i+3 < len(px); i += 4 {
			c := [3]byte{px[i], px[i+1], px[i+2]}
			if count[c]++; count[c] > count[back] {
				back = c
			}
		}
		if width == 0 || len(count) < 2 {
			t.Errorf("%s: nothing to be seen", page)
		}
		if want := uint32(n.w.theme.Palette.Surface); [3]byte{byte(want >> 16), byte(want >> 8), byte(want)} != back {
			t.Errorf("%s: most of it is %v, the background of Windows is %06X", page, back, want)
		}
	}
}

// TestBackButton: the button at the side of the mouse goes back, as Alt+Left does (UI-3).
func TestBackButton(t *testing.T) {
	n, s := newTest(t)
	list := s.pages["list"]
	s.pages["list"] = func() view.Screen { c := list(); c.Keys["Back"] = s.goTo("cards"); return c }
	n.show(t, s, "list")
	win32.PostMessage(n.bodyB.focus["files"], win32.WM_XBUTTONUP, win32.XBUTTON1<<16, 0) //nolint:errcheck // a test
	n.until(t, "the page before", func() bool { return s.at == "cards" && !n.dirty })
}

// TestClosedWhileMinimized: the next window is where this one was before, not where Windows keeps minimized ones.
func TestClosedWhileMinimized(t *testing.T) {
	n, _ := newTest(t)
	var place Place
	n.opt.SavePlace = func(p Place) { place = p }
	at := win32.Rect{Left: 50, Top: 60, Right: 50 + n.w.theme.Scale.Px(900), Bottom: 60 + n.w.theme.Scale.Px(700)}
	win32.SetWindowPos(n.w.hwnd, at)
	win32.ShowWindow(n.w.hwnd, swMinimize)
	if !win32.IsMinimized(n.w.hwnd) || !n.hidden {
		t.Fatal("not minimized")
	}
	n.Close()
	n.until(t, "the end", func() bool { return n.ended })
	if place.Width != int(at.Width()) || place.Height != int(at.Height()) || place.X < 0 || place.Y < 0 {
		t.Fatalf("saved %+v, was %+v", place, at)
	}
	again, _ := newTest(t)
	again.opt.Place = &place
	again.showFirst()
	if got := win32.WindowRect(again.w.hwnd); got.Width() != at.Width() || got.Height() != at.Height() || win32.IsMinimized(again.w.hwnd) {
		t.Errorf("opens at %+v", got)
	}
}

// TestScrollLongDocument: through 500 pages with the wheel, while their pictures arrive. Every step has to be done
// before the next picture of the screen is due; a busy machine gets much more time.
func TestScrollLongDocument(t *testing.T) {
	n, s := newTest(t)
	s.pages["long"] = func() view.Screen {
		c := s.tiles()
		b := c.Blocks[0].(view.Beside)
		g := b.Main[0].(view.Tiles)
		g.Count = 500
		g.Load = func(i int) func(context.Context) (image.Image, error) {
			return func(context.Context) (image.Image, error) {
				time.Sleep(5 * time.Millisecond)
				return picture(420, 594, color.RGBA{250, uint8(i), 200, 255}), nil
			}
		}
		b.Main = []view.Block{g}
		c.Blocks[0] = b
		return c
	}
	n.show(t, s, "long")
	h := n.bodyB.focus["pages"]
	if h == 0 {
		t.Fatal("no pages")
	}
	var steps []time.Duration
	win32.Subclass(h, func(_ win32.HWND, msg uint32, _, _ uintptr, def func() uintptr) uintptr {
		from := time.Now()
		r := def()
		if msg == win32.WM_MOUSEWHEEL || msg == win32.WM_PAINT {
			steps = append(steps, time.Since(from))
		}
		return r
	})
	for range 150 {
		down := int32(-120)
		win32.SendMessage(h, win32.WM_MOUSEWHEEL, uintptr(uint32(down)<<16), 0)
		n.until(t, "the step", func() bool { return true })
		win32.UpdateAll(h)
	}
	slices.Sort(steps)
	usual, worst := steps[len(steps)/2], steps[len(steps)-1]
	t.Logf("%d steps: usually %v, at worst %v", len(steps), usual, worst)
	if usual > 50*time.Millisecond || worst > time.Second {
		t.Errorf("scrolling takes %v, at worst %v", usual, worst)
	}
}
