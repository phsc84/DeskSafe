// Package fsutil contains small file helpers shared by all tools.
package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteAtomic creates dst by letting write fill a temporary file in the same
// directory and renaming it into place only on success. An existing dst is
// replaced only if overwrite is true. The input files are never touched.
func WriteAtomic(dst string, overwrite bool, write func(tmp string) error) error {
	if !overwrite {
		if _, err := os.Stat(dst); err == nil {
			return fmt.Errorf("%s already exists (use -f to overwrite)", dst)
		}
	}

	f, err := os.CreateTemp(filepath.Dir(dst), ".desksafe-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	f.Close()

	if err := write(tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// SiblingName returns "<dir>/<base>-<suffix><ext>" for path.
func SiblingName(path, suffix string) string {
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "-" + suffix + ext
}

// SameFile reports whether a and b refer to the same path.
func SameFile(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}
