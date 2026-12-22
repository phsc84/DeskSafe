//go:build windows

package dialog

// The COM code follows RestoreSafe's internal/gui/win32/folder.go
// (github.com/phsc84/RestoreSafe, commit 45e02c5), extended for Open and
// Save dialogs with file types.

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                           = windows.NewLazySystemDLL("ole32.dll")
	shell32                         = windows.NewLazySystemDLL("shell32.dll")
	user32                          = windows.NewLazySystemDLL("user32.dll")
	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree               = ole32.NewProc("CoTaskMemFree")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDestroyWindow               = user32.NewProc("DestroyWindow")

	clsidFileOpenDialog = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	clsidFileSaveDialog = windows.GUID{Data1: 0xC0B4E2F3, Data2: 0xBA21, Data3: 0x4773, Data4: [8]byte{0x8D, 0xBA, 0x33, 0x5E, 0xC9, 0x46, 0xEB, 0x8B}}
	iidIFileSaveDialog  = windows.GUID{Data1: 0x84BCCD23, Data2: 0x5FDE, Data3: 0x4CDB, Data4: [8]byte{0xAE, 0xA4, 0xAF, 0x64, 0xB8, 0x3D, 0x78, 0xAB}}
	iidIShellItem       = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOLE1DDE    = 0x4
	clsctxInprocServer      = 0x1
	sFalse                  = 1
	hresultCancelled        = 0x800704C7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
	sigdnFileSysPath        = 0x80058000

	fosOverwritePrompt  = 0x00000002
	fosStrictFileTypes  = 0x00000004
	fosNoChangeDir      = 0x00000008
	fosPickFolders      = 0x00000020
	fosForceFileSystem  = 0x00000040
	fosAllowMultiSelect = 0x00000200
	fosPathMustExist    = 0x00000800
	fosFileMustExist    = 0x00001000

	// Vtable indexes: IUnknown 0-2, IModalWindow 3, IFileDialog 4-26,
	// IFileOpenDialog 27-28; IShellItem; IShellItemArray.
	vtRelease             = 2
	vtShow                = 3
	vtSetFileTypes        = 4
	vtSetFileTypeIndex    = 5
	vtSetOptions          = 9
	vtGetOptions          = 10
	vtSetFolder           = 12
	vtSetFileName         = 15
	vtSetTitle            = 17
	vtGetResult           = 20
	vtSetDefaultExtension = 22
	vtGetResults          = 27
	vtItemGetDisplayName  = 5
	vtArrayGetCount       = 7
	vtArrayGetItemAt      = 8
)

// Type lists (DLG-3): pdfTypes for the PDF tools, imageTypes for the image
// tools (IU-1), anyType for Rename.
var (
	pdfTypes   = [][2]string{{"PDF files (*.pdf)", "*.pdf"}, {"All files (*.*)", "*.*"}}
	imageTypes = [][2]string{
		{"Pictures (*.heic;*.heif;*.webp;*.jpg;*.jpeg;*.png;*.gif;*.bmp;*.tif;*.tiff)",
			"*.heic;*.heif;*.webp;*.jpg;*.jpeg;*.png;*.gif;*.bmp;*.tif;*.tiff"},
		{"All files (*.*)", "*.*"},
	}
	audioTypes  = [][2]string{{"Audio (*.mp3;*.flac)", "*.mp3;*.flac"}, {"All files (*.*)", "*.*"}}
	csvTypes    = [][2]string{{"CSV files (*.csv)", "*.csv"}, {"All files (*.*)", "*.*"}}
	coverTypes  = [][2]string{{"Pictures (*.jpg;*.jpeg;*.png)", "*.jpg;*.jpeg;*.png"}, {"All files (*.*)", "*.*"}}
	exportTypes = [][2]string{{"Proton Pass export (*.zip;*.pgp)", "*.zip;*.pgp"}, {"All files (*.*)", "*.*"}}
	jpegTypes   = [][2]string{{"JPEG picture (*.jpg)", "*.jpg;*.jpeg"}}
	pngTypes    = [][2]string{{"PNG picture (*.png)", "*.png"}}
	anyType     = [][2]string{{"All files (*.*)", "*.*"}}
)

// native shows the dialogs on one dedicated COM thread (DLG-1).
type native struct {
	requests chan func()
	owner    func() uintptr // DeskSafe's window, 0 if not found
}

// New starts the dialog thread. owner finds DeskSafe's window.
func New(owner func() uintptr) Dialogs {
	n := &native{requests: make(chan func()), owner: owner}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread() // COM apartment and dialogs belong to this thread
		procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
		close(ready)
		for f := range n.requests {
			f()
		}
	}()
	<-ready
	return n
}

// run executes f on the dialog thread and waits for it; dialogs are
// serialized because the channel is unbuffered.
func (n *native) run(f func()) {
	done := make(chan struct{})
	n.requests <- func() { f(); close(done) }
	<-done
}

func (n *native) Open(title string, multiple bool) (paths []string, err error) {
	opts := uint32(fosFileMustExist)
	if multiple {
		opts |= fosAllowMultiSelect
	}
	n.run(func() { paths, err = openItems(n.owner, title, opts, pdfTypes) })
	return paths, err
}

func (n *native) OpenAny(title string) (paths []string, err error) {
	n.run(func() { paths, err = openItems(n.owner, title, fosFileMustExist|fosAllowMultiSelect, anyType) })
	return paths, err
}

func (n *native) OpenImages(title string) (paths []string, err error) {
	n.run(func() { paths, err = openItems(n.owner, title, fosFileMustExist|fosAllowMultiSelect, imageTypes) })
	return paths, err
}

func (n *native) OpenAudio(title string) (paths []string, err error) {
	n.run(func() { paths, err = openItems(n.owner, title, fosFileMustExist|fosAllowMultiSelect, audioTypes) })
	return paths, err
}

func (n *native) OpenFolder(title string) (path string, err error) {
	var paths []string
	n.run(func() { paths, err = openItems(n.owner, title, fosPickFolders, nil) })
	if len(paths) > 0 {
		path = paths[0]
	}
	return path, err
}

func (n *native) OpenFolders(title string) (paths []string, err error) {
	n.run(func() { paths, err = openItems(n.owner, title, fosPickFolders|fosAllowMultiSelect, nil) })
	return paths, err
}

func (n *native) Save(title, suggested string) (path string, err error) {
	n.run(func() { path, err = saveFile(n.owner, title, suggested, pdfTypes, "pdf") })
	return path, err
}

func (n *native) SaveReport(title, suggested string) (path string, err error) {
	n.run(func() { path, err = saveFile(n.owner, title, suggested, csvTypes, "csv") })
	return path, err
}

func (n *native) OpenFile(path string) error {
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(path), nil, nil, windows.SW_SHOWNORMAL)
}

func (n *native) Reveal(path string) error {
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr("explorer.exe"),
		windows.StringToUTF16Ptr(`/select,"`+path+`"`), nil, windows.SW_SHOWNORMAL)
}

// ShowError shows a message box, for errors before the interface is up.
func ShowError(title, message string) {
	windows.MessageBox(0, windows.StringToUTF16Ptr(message), windows.StringToUTF16Ptr(title), windows.MB_OK|windows.MB_ICONERROR) //nolint:errcheck
}

// --- COM ---------------------------------------------------------------------

type comObject uintptr

// call calls vtable method index. uintptrescapes keeps objects passed as
// uintptr(unsafe.Pointer(&x)) alive until the call returns.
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

type filterSpec struct{ name, spec *uint16 }

func utf16(s string) *uint16 { return windows.StringToUTF16Ptr(s) }

func create(clsid, iid *windows.GUID) (comObject, error) {
	var d comObject
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&d)))
	if hr != 0 {
		return 0, fmt.Errorf("creating the file dialog failed: 0x%08X", uint32(hr))
	}
	return d, nil
}

// prepare sets options, title, file types (none for a folder picker) and
// the start folder.
func prepare(d comObject, title string, options uint32, types [][2]string, folder string) {
	var opts uint32
	d.call(vtGetOptions, uintptr(unsafe.Pointer(&opts)))
	d.call(vtSetOptions, uintptr(opts|options|fosForceFileSystem|fosPathMustExist|fosNoChangeDir))
	d.call(vtSetTitle, uintptr(unsafe.Pointer(utf16(title))))
	if len(types) > 0 {
		specs := make([]filterSpec, len(types))
		for i, t := range types {
			specs[i] = filterSpec{utf16(t[0]), utf16(t[1])}
		}
		d.call(vtSetFileTypes, uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0])))
		d.call(vtSetFileTypeIndex, 1)
		runtime.KeepAlive(specs)
	}
	if folder != "" {
		var item comObject
		if hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(utf16(folder))), 0,
			uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item))); hr == 0 {
			d.call(vtSetFolder, uintptr(item))
			item.release()
		}
	}
}

// show shows the dialog in front of DeskSafe's window, which is blocked
// meanwhile (DLG-2). ok is false when cancelled.
func show(d comObject, owner func() uintptr) (ok bool, err error) {
	var w uintptr
	if owner != nil {
		w = owner()
	}
	if w == 0 { // not found: at least in front of everything
		w = topmostWindow()
		defer procDestroyWindow.Call(w)
	}
	switch hr := uint32(d.call(vtShow, w)); hr {
	case 0:
		return true, nil
	case hresultCancelled:
		return false, nil
	default:
		return false, fmt.Errorf("the file dialog failed: 0x%08X", hr)
	}
}

// topmostWindow makes an invisible window whose dialogs stay on top. It
// belongs to the calling thread; 0 if that fails.
func topmostWindow() uintptr {
	const wsExTopmost, wsExToolWindow, wsPopup = 0x8, 0x80, 0x80000000
	w, _, _ := procCreateWindowExW.Call(wsExTopmost|wsExToolWindow, uintptr(unsafe.Pointer(utf16("STATIC"))), 0, wsPopup,
		0, 0, 0, 0, 0, 0, 0, 0)
	return w
}

func itemPath(item comObject) (string, error) {
	var name *uint16
	if hr := item.call(vtItemGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name))); hr != 0 {
		return "", fmt.Errorf("reading the chosen file failed: 0x%08X", uint32(hr))
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return windows.UTF16PtrToString(name), nil
}

// openItems shows the Open dialog (a folder picker with fosPickFolders)
// and returns the chosen paths.
func openItems(owner func() uintptr, title string, opts uint32, types [][2]string) ([]string, error) {
	d, err := create(&clsidFileOpenDialog, &iidIFileOpenDialog)
	if err != nil {
		return nil, err
	}
	defer d.release()
	prepare(d, title, opts, types, "")
	if ok, err := show(d, owner); !ok || err != nil {
		return nil, err
	}
	var arr comObject
	if hr := d.call(vtGetResults, uintptr(unsafe.Pointer(&arr))); hr != 0 {
		return nil, fmt.Errorf("reading the chosen files failed: 0x%08X", uint32(hr))
	}
	defer arr.release()
	var n uint32
	arr.call(vtArrayGetCount, uintptr(unsafe.Pointer(&n)))
	paths := make([]string, 0, n)
	for i := uint32(0); i < n; i++ {
		var item comObject
		if hr := arr.call(vtArrayGetItemAt, uintptr(i), uintptr(unsafe.Pointer(&item))); hr != 0 {
			return nil, fmt.Errorf("reading the chosen files failed: 0x%08X", uint32(hr))
		}
		p, err := itemPath(item)
		item.release()
		if err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}

func saveFile(owner func() uintptr, title, suggested string, types [][2]string, ext string) (string, error) {
	d, err := create(&clsidFileSaveDialog, &iidIFileSaveDialog)
	if err != nil {
		return "", err
	}
	defer d.release()
	prepare(d, title, fosOverwritePrompt|fosStrictFileTypes, types, filepath.Dir(suggested))
	d.call(vtSetFileName, uintptr(unsafe.Pointer(utf16(filepath.Base(suggested)))))
	d.call(vtSetDefaultExtension, uintptr(unsafe.Pointer(utf16(ext))))
	if ok, err := show(d, owner); !ok || err != nil {
		return "", err
	}
	var item comObject
	if hr := d.call(vtGetResult, uintptr(unsafe.Pointer(&item))); hr != 0 {
		return "", fmt.Errorf("reading the chosen file failed: 0x%08X", uint32(hr))
	}
	defer item.release()
	return itemPath(item)
}

func (n *native) OpenCover(title string) (string, error)  { return n.openOne(title, coverTypes) }
func (n *native) OpenExport(title string) (string, error) { return n.openOne(title, exportTypes) }

func (n *native) openOne(title string, types [][2]string) (path string, err error) {
	var paths []string
	n.run(func() { paths, err = openItems(n.owner, title, fosFileMustExist, types) })
	if len(paths) > 0 {
		path = paths[0]
	}
	return path, err
}

func (n *native) SavePicture(title, suggested, ext string) (path string, err error) {
	types := jpegTypes
	if ext == "png" {
		types = pngTypes
	}
	n.run(func() { path, err = saveFile(n.owner, title, suggested, types, ext) })
	return path, err
}
