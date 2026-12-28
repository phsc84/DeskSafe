//go:build windows

package fsutil

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cldapi                      = windows.NewLazySystemDLL("cldapi.dll")
	procCfGetSyncRootInfoByPath = cldapi.NewProc("CfGetSyncRootInfoByPath")
	procCfGetPlaceholderInfo    = cldapi.NewProc("CfGetPlaceholderInfo")
)

// InCloud reports whether a cloud service, such as iCloud Drive or OneDrive, keeps a folder in step.
func InCloud(dir string) bool {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil || procCfGetSyncRootInfoByPath.Find() != nil {
		return false
	}
	var id int64 // CF_SYNC_ROOT_BASIC_INFO
	hr, _, _ := procCfGetSyncRootInfoByPath.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&id)), unsafe.Sizeof(id), 0)
	return int32(hr) >= 0 //nolint:gosec // an HRESULT has 32 bits
}

// Synced reports whether the cloud service knows a folder in its present state. Until then, iCloud moves files
// that were moved into a new folder back to where they were (SF-122).
func Synced(dir string) bool {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil || procCfGetPlaceholderInfo.Find() != nil {
		return false
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	var info struct {            // CF_PLACEHOLDER_BASIC_INFO
		pin, inSync      int32
		file, root       int64
		length           uint32
		identityAndSpare [4100]byte // at most 4 KB
	}
	var n uint32
	hr, _, _ := procCfGetPlaceholderInfo.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), uintptr(unsafe.Pointer(&n)))
	return int32(hr) >= 0 && info.inSync == 1 //nolint:gosec // an HRESULT has 32 bits
}
