package wasmrt

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	expsys "github.com/tetratelabs/wazero/experimental/sys"
	"github.com/tetratelabs/wazero/experimental/sysfs"
	"github.com/tetratelabs/wazero/sys"
)

// A module sees the user's file read-only under another name, and is told when it closes its own (TP-9).
func TestFolderOfACommand(t *testing.T) {
	user, work := t.TempDir(), t.TempDir()
	original := filepath.Join(user, "letter.pdf")
	if err := os.WriteFile(original, []byte("the original"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var closed []string
	h := &hookFS{FS: sysfs.DirFS(work), ctx: ctx, readOnly: map[string]string{"in.pdf": original}, closed: func(n string) { closed = append(closed, n) }}

	for _, flag := range []expsys.Oflag{expsys.O_WRONLY, expsys.O_RDWR, expsys.O_CREAT, expsys.O_TRUNC, expsys.O_APPEND} {
		if _, errno := h.OpenFile("in.pdf", flag, 0o600); errno != expsys.EROFS {
			t.Errorf("opened for writing with %x: %v", flag, errno)
		}
	}
	in, errno := h.OpenFile("in.pdf", expsys.O_RDONLY, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	b := make([]byte, 100)
	if n, errno := in.Read(b); errno != 0 || string(b[:n]) != "the original" {
		t.Errorf("read %q, %v", b[:n], errno)
	}
	if n, errno := in.Pread(b, 4); errno != 0 || string(b[:n]) != "original" {
		t.Errorf("read %q, %v", b[:n], errno)
	}
	_, w := in.Write(b)
	_, p := in.Pwrite(b, 0)
	if w == 0 || p == 0 || in.Truncate(0) == 0 || in.Utimens(0, 0) == 0 {
		t.Error("the original can be changed")
	}
	if st, errno := h.Stat("in.pdf"); errno != 0 || st.Size != 12 {
		t.Errorf("%v, %v", st.Size, errno)
	}
	// Deleting and renaming only ever reach the working folder.
	if h.Unlink("in.pdf") == 0 || h.Rename("in.pdf", "x") == 0 {
		t.Error("the original can be deleted or renamed")
	}
	if errno := in.Close(); errno != 0 || len(closed) != 0 {
		t.Errorf("%v, closed %q", errno, closed)
	}

	out, errno := h.OpenFile("out.pdf", expsys.O_CREAT|expsys.O_RDWR, 0o600)
	if errno != 0 {
		t.Fatal(errno)
	}
	if _, errno := out.Write([]byte("new")); errno != 0 {
		t.Error(errno)
	}
	defer func() {
		var exit *sys.ExitError
		if err, _ := recover().(error); !errors.As(err, &exit) || exit.ExitCode() != sys.ExitCodeContextCanceled {
			t.Errorf("the module goes on after a cancel: %v", err)
		}
		out.Close()
		if len(closed) != 0 {
			t.Errorf("told of %q after the cancel", closed)
		}
		if got, err := os.ReadFile(original); err != nil || string(got) != "the original" {
			t.Errorf("the original holds %q, %v", got, err)
		}
	}()
	cancel()
	out.Write([]byte("more")) //nolint:errcheck // ends the module
}
