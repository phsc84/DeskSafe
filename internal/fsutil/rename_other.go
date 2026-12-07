//go:build !windows

package fsutil

import (
	"io/fs"
	"os"
)

// RenameNoReplace renames from to to and fails if to exists, unless it is
// the same item (a rename that only changes case on a case-insensitive
// file system). The check and the rename aren't atomic here; Windows is
// the target platform.
func RenameNoReplace(from, to string) error {
	if ti, err := os.Lstat(to); err == nil {
		if fi, err := os.Lstat(from); err != nil || !os.SameFile(fi, ti) {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrExist}
		}
	}
	return os.Rename(from, to)
}
