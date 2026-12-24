package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestReason(t *testing.T) { // UI-5c
	_, err := os.Open(filepath.Join(t.TempDir(), "no.pdf"))
	denied := &os.LinkError{Op: "rename", Old: `C:\a\.desksafe-1.tmp`, New: `C:\a\b.pdf`, Err: fs.ErrPermission}
	for _, c := range []struct {
		err  error
		want string
	}{
		{err, "the file no longer exists"},
		{fmt.Errorf("the check failed: %w", err), "the check failed: the file no longer exists"},
		{denied, "access denied: the file or folder is protected or open in another program"},
		{&GoneError{At: "x-new.mp3", Err: denied}, "Windows couldn't give the new file its name; the complete file is x-new.mp3"},
		{&fs.PathError{Op: "read", Path: "x", Err: errors.New("Something else.")}, "Something else"},
		{errors.New("damaged tag"), "damaged tag"},
	} {
		if got := Reason(c.err); got != c.want {
			t.Errorf("%v:\n got %q\nwant %q", c.err, got, c.want)
		}
	}
}
