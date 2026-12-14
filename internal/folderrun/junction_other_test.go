//go:build !windows

package folderrun

import "os"

func junction(to, at string) error { return os.Symlink(to, at) }
