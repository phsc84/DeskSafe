// Package ghostscript runs the embedded Ghostscript module (third_party/
// ghostscript): for PDF/A conversion (internal/pdfa) and for previews
// (internal/preview). It is compiled once and shared.
package ghostscript

import (
	"context"
	"io"

	"github.com/phsc84/desksafe/internal/wasmrt"
	module "github.com/phsc84/desksafe/third_party/ghostscript"
)

// memoryLimit for one instance (SPEC-pdfa PA-5).
const memoryLimit = 1 << 30

// Ghostscript uses setjmp/longjmp, compiled to exception handling.
// Uninterruptible makes it three to four times faster (measured 2026-12-14);
// a cancelled run ends at its next file access.
var gs = wasmrt.New("Ghostscript", module.Wasm, wasmrt.Options{
	ExceptionHandling: true,
	MemoryLimit:       memoryLimit,
	Uninterruptible:   true,
})

// Prepare compiles the module ahead of the first run (a few seconds).
func Prepare() error { return gs.Compile() }

// Job is one run. Its arguments see Dir as /work.
type Job struct {
	Args     []string // after the common ones
	Dir      string   // private work folder, the only one it can reach (TP-9)
	ReadOnly map[string]string
	Closed   func(name string)
	// Said gets what Ghostscript says while it works; without it, it only says what stops it.
	Said io.Writer
}

// Run runs Ghostscript in a fresh instance, as a sandboxed batch job.
func Run(ctx context.Context, j Job) error {
	args := []string{"gs", "-dSAFER", "-dBATCH", "-dNOPAUSE", "--permit-file-read=/work/"}
	if j.Said == nil {
		args = append(args, "-dQUIET")
	}
	return gs.Run(ctx, wasmrt.Command{
		Args:    append(args, j.Args...),
		Env:     map[string]string{"TMPDIR": "/work"},
		HostDir: j.Dir, GuestDir: "/work", ReadOnly: j.ReadOnly, Closed: j.Closed, Stdout: j.Said, Stderr: j.Said,
	})
}
