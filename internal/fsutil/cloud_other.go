//go:build !windows

package fsutil

// InCloud is only about the cloud services of Windows.
func InCloud(string) bool { return false }
