//go:build windows

package fsutil

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procCfGetSyncRootInfoByPath = windows.NewLazySystemDLL("cldapi.dll").NewProc("CfGetSyncRootInfoByPath")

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
