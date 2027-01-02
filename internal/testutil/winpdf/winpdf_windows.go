// Package winpdf shows tests a PDF as Windows itself sees it (Windows.Data.Pdf, the viewer that Edge had before
// and that the preview of other programs uses). Our own readers can't tell whether another program sees the same.
package winpdf

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	combase                            = windows.NewLazySystemDLL("combase.dll")
	procCoIncrementMTAUsage            = combase.NewProc("CoIncrementMTAUsage")
	procRoGetActivationFactory         = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance             = combase.NewProc("RoActivateInstance")
	procWindowsCreateString            = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString            = combase.NewProc("WindowsDeleteString")
	procCreateRandomAccessStreamOnFile = windows.NewLazySystemDLL("shcore.dll").NewProc("CreateRandomAccessStreamOnFile")

	iidStatics = windows.GUID{Data1: 0x433A0B5F, Data2: 0xC007, Data3: 0x4788, Data4: [8]byte{0x90, 0xF2, 0x08, 0x14, 0x3D, 0x92, 0x25, 0x99}}
	iidOptions = windows.GUID{Data1: 0x3C98056F, Data2: 0xB7CF, Data3: 0x4C29, Data4: [8]byte{0x9A, 0x04, 0x52, 0xD9, 0x02, 0x67, 0xF4, 0x25}}
	iidStream  = windows.GUID{Data1: 0x905A0FE1, Data2: 0xBC53, Data3: 0x11DF, Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA}}
	iidAsync   = windows.GUID{Data1: 0x36, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// Places in the tables of methods; those of a WinRT interface begin at 6.
const (
	vtQueryInterface = 0
	vtRelease        = 2

	vtLoadFromStream = 8 // IPdfDocumentStatics
	vtGetPage        = 6 // IPdfDocument
	vtPageCount      = 7
	vtRenderWith     = 7 // IPdfPage
	vtSize           = 10
	vtPutWidth       = 9 // IPdfPageRenderOptions
	vtPutNoContrast  = 15
	vtStatus         = 7 // IAsyncInfo
	vtErrorCode      = 8
	vtGetResults     = 8 // IAsyncOperation, IAsyncAction

	started         = 0
	completed       = 1
	read, readWrite = 0, 1
)

type object uintptr

// call calls the method at index. The directive keeps what the arguments point to until it returns.
//
//go:uintptrescapes
func (o object) call(index int, args ...uintptr) error {
	obj := *(*unsafe.Pointer)(unsafe.Pointer(&o))
	table := *(**[32]uintptr)(obj)
	r, _, _ := syscall.SyscallN(table[index], append([]uintptr{uintptr(o)}, args...)...)
	return failed(r)
}

func (o object) release() {
	if o != 0 {
		o.call(vtRelease) //nolint:errcheck // it returns the number of references
	}
}

func failed(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("0x%08X", uint32(hr))
	}
	return nil
}

func named(class string, f func(name uintptr) uintptr) error {
	s, err := windows.UTF16FromString(class)
	if err != nil {
		return err
	}
	var name uintptr
	if r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(&name))); failed(r) != nil {
		return failed(r)
	}
	defer procWindowsDeleteString.Call(name)
	return failed(f(name))
}

func stream(path string, mode uintptr) (s object, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	r, _, _ := procCreateRandomAccessStreamOnFile.Call(uintptr(unsafe.Pointer(p)), mode, uintptr(unsafe.Pointer(&iidStream)), uintptr(unsafe.Pointer(&s)))
	return s, failed(r)
}

// wait waits for the end of an operation and returns how it went.
func (o object) wait() error {
	var info object
	if err := o.call(vtQueryInterface, uintptr(unsafe.Pointer(&iidAsync)), uintptr(unsafe.Pointer(&info))); err != nil {
		return err
	}
	defer info.release()
	for late := time.Now().Add(time.Minute); time.Now().Before(late); time.Sleep(time.Millisecond) {
		var status int32
		if err := info.call(vtStatus, uintptr(unsafe.Pointer(&status))); err != nil {
			return err
		}
		if status == started {
			continue
		}
		if status == completed {
			return nil
		}
		var code int32
		info.call(vtErrorCode, uintptr(unsafe.Pointer(&code))) //nolint:errcheck // it has failed in any case
		return errors.Join(errors.New("Windows can't read it"), failed(uintptr(uint32(code))))
	}
	return errors.New("Windows didn't answer within a minute")
}

// apartment makes COM usable in every goroutine. It stays until the process ends: Windows still works on a page that was
// shown, and would crash the process.
var apartment = sync.OnceValue(func() error {
	var cookie uintptr
	r, _, _ := procCoIncrementMTAUsage.Call(uintptr(unsafe.Pointer(&cookie)))
	return failed(r)
})

// Pages shows the pages of the PDF at path, one after the other, the longer side long pixels at a scale of 100 % and
// more on a screen with another one: a turned page is then as large as before. Work files go to dir.
// f may end it with an error.
func Pages(path, dir string, long int, f func(page int, im image.Image) error) error {
	if err := apartment(); err != nil {
		return err
	}

	in, err := stream(path, read)
	if err != nil {
		return err
	}
	defer in.release()
	var statics, options object
	if err := named("Windows.Data.Pdf.PdfDocument", func(name uintptr) uintptr {
		r, _, _ := procRoGetActivationFactory.Call(name, uintptr(unsafe.Pointer(&iidStatics)), uintptr(unsafe.Pointer(&statics)))
		return r
	}); err != nil {
		return err
	}
	defer statics.release()
	if err := named("Windows.Data.Pdf.PdfPageRenderOptions", func(name uintptr) uintptr {
		var o object
		r, _, _ := procRoActivateInstance.Call(name, uintptr(unsafe.Pointer(&o)))
		if failed(r) != nil {
			return r
		}
		defer o.release()
		if o.call(vtQueryInterface, uintptr(unsafe.Pointer(&iidOptions)), uintptr(unsafe.Pointer(&options))) != nil {
			return uintptr(windows.E_NOINTERFACE)
		}
		return 0
	}); err != nil {
		return err
	}
	defer options.release()
	if err := options.call(vtPutNoContrast, 1); err != nil {
		return err
	}

	var loading, doc object
	if err := statics.call(vtLoadFromStream, uintptr(in), uintptr(unsafe.Pointer(&loading))); err != nil {
		return err
	}
	defer loading.release()
	if err := loading.wait(); err != nil {
		return err
	}
	if err := loading.call(vtGetResults, uintptr(unsafe.Pointer(&doc))); err != nil {
		return err
	}
	defer doc.release()
	var n uint32
	if err := doc.call(vtPageCount, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	for i := range int(n) {
		im, err := page(doc, options, i, long, dir)
		if err != nil {
			return fmt.Errorf("page %d: %w", i+1, err)
		}
		if err := f(i+1, im); err != nil {
			return err
		}
	}
	return nil
}

func page(doc, options object, i, long int, dir string) (image.Image, error) {
	f, err := os.CreateTemp(dir, "page-*.png")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	f.Close()
	defer os.Remove(name)
	if err := render(doc, options, i, long, filepath.Clean(name)); err != nil {
		return nil, err
	}
	b, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	return png.Decode(b)
}

func render(doc, options object, i, long int, file string) error {
	out, err := stream(file, readWrite)
	if err != nil {
		return err
	}
	defer out.release()
	var p, drawing object
	if err := doc.call(vtGetPage, uintptr(i), uintptr(unsafe.Pointer(&p))); err != nil {
		return err
	}
	defer p.release()
	var size struct{ w, h float32 }
	if err := p.call(vtSize, uintptr(unsafe.Pointer(&size))); err != nil {
		return err
	}
	width := float64(long) * min(1, float64(size.w)/float64(max(size.h, 1)))
	if err := options.call(vtPutWidth, uintptr(max(1, math.Round(width)))); err != nil {
		return err
	}
	if err := p.call(vtRenderWith, uintptr(out), uintptr(options), uintptr(unsafe.Pointer(&drawing))); err != nil {
		return err
	}
	defer drawing.release()
	if err := drawing.wait(); err != nil {
		return err
	}
	return drawing.call(vtGetResults)
}

// Exit ends the test process with code. A test program that called Pages needs it in its TestMain: at a usual end, the
// driver of some graphics cards crashes when Windows unloads it, and the process never ends.
func Exit(code int) {
	windows.TerminateProcess(windows.CurrentProcess(), uint32(code)) //nolint:errcheck // nothing is left to do
}
