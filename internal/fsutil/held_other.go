//go:build !windows

package fsutil

import "os"

// OpenHeld only opens the file: other systems let everybody write to it.
func OpenHeld(path string) (*os.File, error) { return os.Open(path) }
