package fsutil

import (
	"path/filepath"
	"testing"
)

// Folders that no cloud service looks after; the other case needs one and is in GUIDE-test.
func TestNotInCloud(t *testing.T) {
	for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing"), "a\x00b"} {
		if InCloud(dir) || Synced(dir) {
			t.Errorf("%q: a cloud folder", dir)
		}
	}
}
