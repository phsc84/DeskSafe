//go:build !windows

package fsutil

import "os"

// ReplaceFile replaces the file dst with src in the same folder; on Windows
// it keeps dst's creation time, attributes and streams (SPEC-audio AU-6).
func ReplaceFile(src, dst string) error { return os.Rename(src, dst) }

// InUse is only about Windows sharing violations.
func InUse(error) bool { return false }
