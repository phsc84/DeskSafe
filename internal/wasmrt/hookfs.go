package wasmrt

import (
	"context"
	"io/fs"
	"path/filepath"

	"github.com/tetratelabs/wazero"
	expsys "github.com/tetratelabs/wazero/experimental/sys"
	"github.com/tetratelabs/wazero/experimental/sysfs"
	"github.com/tetratelabs/wazero/sys"
)

// hookFS is the folder a command sees. Beyond the host folder itself it
//   - ends the command at its next file access once the context has ended,
//     which is how Uninterruptible modules are cancelled;
//   - shows single host files, read-only, without copying them;
//   - tells when a file was closed.
type hookFS struct {
	expsys.FS
	ctx      context.Context
	readOnly map[string]string // name in the folder → host path
	closed   func(name string)
}

func (c Command) mount(ctx context.Context) wazero.FSConfig {
	h := &hookFS{FS: sysfs.DirFS(c.HostDir), ctx: ctx, readOnly: c.ReadOnly, closed: c.Closed}
	return wazero.NewFSConfig().(sysfs.FSConfig).WithSysFSMount(h, c.GuestDir)
}

// check ends the command when its context has ended, the way WASI's
// proc_exit does: the panic is wazero's signal to unwind the module.
func check(ctx context.Context) {
	if ctx.Err() != nil {
		panic(sys.NewExitError(sys.ExitCodeContextCanceled))
	}
}

// host returns the folder and name of a read-only file.
func (h *hookFS) host(path string) (dir expsys.FS, name string, ok bool) {
	p, ok := h.readOnly[path]
	if !ok {
		return nil, "", false
	}
	return sysfs.DirFS(filepath.Dir(p)), filepath.Base(p), true
}

func (h *hookFS) OpenFile(path string, flag expsys.Oflag, perm fs.FileMode) (expsys.File, expsys.Errno) {
	check(h.ctx)
	if dir, name, ok := h.host(path); ok {
		if flag&(expsys.O_WRONLY|expsys.O_RDWR|expsys.O_CREAT|expsys.O_TRUNC|expsys.O_APPEND) != 0 {
			return nil, expsys.EROFS
		}
		f, errno := dir.OpenFile(name, expsys.O_RDONLY, 0)
		if errno != 0 {
			return nil, errno
		}
		return &hookFile{File: readOnlyFile{f}, h: h}, 0
	}
	f, errno := h.FS.OpenFile(path, flag, perm)
	if errno != 0 {
		return nil, errno
	}
	return &hookFile{File: f, h: h, name: path}, 0
}

func (h *hookFS) Stat(path string) (sys.Stat_t, expsys.Errno) {
	check(h.ctx)
	if dir, name, ok := h.host(path); ok {
		return dir.Stat(name)
	}
	return h.FS.Stat(path)
}

func (h *hookFS) Lstat(path string) (sys.Stat_t, expsys.Errno) {
	check(h.ctx)
	if dir, name, ok := h.host(path); ok {
		return dir.Stat(name)
	}
	return h.FS.Lstat(path)
}

// readOnlyFile refuses everything that could change the file. Its handle is
// read-only anyway; times, for example, could still be set by path.
type readOnlyFile struct{ expsys.File }

func (readOnlyFile) Write([]byte) (int, expsys.Errno)         { return 0, expsys.EBADF }
func (readOnlyFile) Pwrite([]byte, int64) (int, expsys.Errno) { return 0, expsys.EBADF }
func (readOnlyFile) Truncate(int64) expsys.Errno              { return expsys.EBADF }
func (readOnlyFile) Utimens(int64, int64) expsys.Errno        { return expsys.EROFS }

type hookFile struct {
	expsys.File
	h    *hookFS
	name string // "" for read-only files
}

func (f *hookFile) Read(b []byte) (int, expsys.Errno) {
	check(f.h.ctx)
	return f.File.Read(b)
}

func (f *hookFile) Pread(b []byte, off int64) (int, expsys.Errno) {
	check(f.h.ctx)
	return f.File.Pread(b, off)
}

func (f *hookFile) Write(b []byte) (int, expsys.Errno) {
	check(f.h.ctx)
	return f.File.Write(b)
}

func (f *hookFile) Pwrite(b []byte, off int64) (int, expsys.Errno) {
	check(f.h.ctx)
	return f.File.Pwrite(b, off)
}

func (f *hookFile) Close() expsys.Errno {
	errno := f.File.Close()
	if f.name != "" && f.h.closed != nil && f.h.ctx.Err() == nil {
		f.h.closed(f.name)
	}
	return errno
}
