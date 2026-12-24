// Package wasmrt runs DeskSafe's WebAssembly modules (Ghostscript, libde265,
// libFLAC, mpg123) with wazero: compiled once per process, a fresh instance
// per call, cancel on context end, a memory limit, and no access to anything
// the caller doesn't mount (docs/SPEC-thirdparty.md section 4).
package wasmrt

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// Options configure a Module.
type Options struct {
	// ExceptionHandling enables WebAssembly exception handling, which a
	// module needs when it was compiled with setjmp/longjmp support
	// (TP-3, TP-8a).
	ExceptionHandling bool
	// MemoryLimit is the most linear memory an instance may use, in bytes
	// (rounded down to 64 KiB pages). 0 means wazero's default (4 GiB).
	MemoryLimit uint64
	// Uninterruptible compiles the module without the checks that let a
	// cancelled context stop running code; they make it three to four times
	// slower. Reactors (libde265): the caller checks the context between
	// calls, so a cancel waits for at most one call (one tile). Commands
	// (Ghostscript): Run ends them at their next file access, and stops
	// waiting for one that makes none for abandonAfter.
	Uninterruptible bool
	// HostFunctions are offered to the module as the import module "env"
	// (the audio decoders read their input through env.ds_read, SPEC-audio
	// RG-9). A function gets the context of the call into the module, which
	// is how it tells instances apart.
	HostFunctions []HostFunction
}

// HostFunction is one function of the "env" module. Fn is a Go function in
// the form wazero's HostFunctionBuilder.WithFunc takes, e.g.
// func(ctx context.Context, m api.Module, ptr, n uint32) int32.
type HostFunction struct {
	Name string
	Fn   any
}

// Module is a WebAssembly module that is compiled on first use and then
// instantiated for each call. It is safe for concurrent use.
type Module struct {
	name string
	wasm []byte
	opts Options

	once     sync.Once
	engine   string // "compiler" or "auto"; set by Compile, read by tests
	rt       wazero.Runtime
	compiled wazero.CompiledModule
	err      error
}

// New prepares a module; nothing is compiled until the first call.
func New(name string, wasm []byte, opts Options) *Module {
	return &Module{name: name, wasm: wasm, opts: opts}
}

// wazero looks up its own version with the first runtime and keeps it without a lock (v1.12.0), so two
// modules may not make theirs at the same time.
var runtimeMu sync.Mutex

// Compile compiles the module now, if that hasn't happened yet. Calls do it
// on their own; calling Compile early moves the cost out of the first job.
func (m *Module) Compile() error {
	m.once.Do(func() {
		ctx := context.Background()
		features := api.CoreFeaturesV2
		if m.opts.ExceptionHandling {
			features |= experimental.CoreFeaturesExceptionHandling
		}
		cfg := wazero.NewRuntimeConfig()
		m.engine = "auto"
		if m.opts.ExceptionHandling {
			// TP-8a: wazero#2522 was analysed for the compiler engine only
			// (https://github.com/wazero/wazero/issues/2522). Never fall back
			// to the interpreter for modules with exception handling.
			if !compilerSupported() {
				m.err = fmt.Errorf("%s: needs wazero's compiler engine, which isn't supported on %s/%s", m.name, runtime.GOOS, runtime.GOARCH)
				return
			}
			cfg = wazero.NewRuntimeConfigCompiler()
			m.engine = "compiler"
		}
		cfg = cfg.WithCoreFeatures(features).
			WithCloseOnContextDone(!m.opts.Uninterruptible) // PA-8: cancel stops the module
		if m.opts.MemoryLimit > 0 {
			cfg = cfg.WithMemoryLimitPages(uint32(m.opts.MemoryLimit / 65536))
		}
		runtimeMu.Lock()
		m.rt = wazero.NewRuntimeWithConfig(ctx, cfg)
		runtimeMu.Unlock()
		if _, err := wasi_snapshot_preview1.Instantiate(ctx, m.rt); err != nil {
			m.err = fmt.Errorf("%s: WASI: %w", m.name, err)
			return
		}
		if len(m.opts.HostFunctions) > 0 {
			b := m.rt.NewHostModuleBuilder("env")
			for _, f := range m.opts.HostFunctions {
				b = b.NewFunctionBuilder().WithFunc(f.Fn).Export(f.Name)
			}
			if _, err := b.Instantiate(ctx); err != nil {
				m.err = fmt.Errorf("%s: host functions: %w", m.name, err)
				return
			}
		}
		m.compiled, m.err = m.rt.CompileModule(ctx, m.wasm)
		if m.err != nil {
			m.err = fmt.Errorf("%s: compiling the module failed: %w", m.name, m.err)
		}
	})
	return m.err
}

// Command describes one run of a WASI command module (one with _start).
type Command struct {
	Args []string          // Args[0] is the program name
	Env  map[string]string // the only environment the module sees
	// HostDir, if set, is mounted at GuestDir; it is the only part of the
	// host file system the module can reach (TP-9).
	HostDir, GuestDir string
	// ReadOnly shows single host files in GuestDir, by name, without a copy.
	// The module can't change them.
	ReadOnly map[string]string
	// Closed is called with the name of each file in GuestDir that the module
	// has closed, while it goes on running.
	Closed         func(name string)
	Stdout, Stderr io.Writer // nil: discarded
}

// ExitError is a command that ended with a non-zero exit code.
type ExitError struct {
	Code   uint32
	Stderr string // the last part of what the module wrote to stderr
}

func (e *ExitError) Error() string {
	if e.Stderr != "" {
		return fmt.Sprintf("exit code %d: %s", e.Code, e.Stderr)
	}
	return fmt.Sprintf("exit code %d", e.Code)
}

// abandonAfter is how long Run waits for a cancelled command to end.
const abandonAfter = 5 * time.Second

// Run runs a command in a fresh instance. It returns ctx.Err() when the
// context ended (cancel, timeout), an *ExitError for a non-zero exit code,
// and other errors for traps (e.g. out of memory); none of them crash the
// process (TP-8).
func (m *Module) Run(ctx context.Context, c Command) error {
	if err := m.Compile(); err != nil {
		return err
	}
	tail := &tailBuffer{max: 4096}
	var stderr io.Writer = tail
	if c.Stderr != nil {
		stderr = io.MultiWriter(c.Stderr, tail)
	}
	cfg := wazero.NewModuleConfig().
		WithName(""). // instances of the same module side by side
		WithArgs(c.Args...).
		WithStderr(stderr).
		// Real time and randomness: Ghostscript writes creation dates and
		// document IDs. wazero's defaults are fixed values.
		WithSysWalltime().WithSysNanotime().WithRandSource(rand.Reader)
	if c.Stdout != nil {
		cfg = cfg.WithStdout(c.Stdout)
	}
	for k, v := range c.Env {
		cfg = cfg.WithEnv(k, v)
	}
	if c.HostDir != "" {
		cfg = cfg.WithFSConfig(c.mount(ctx))
	}

	done := make(chan error, 1)
	go func() {
		mod, err := m.rt.InstantiateModule(ctx, m.compiled, cfg)
		if mod != nil {
			mod.Close(context.Background()) //nolint:errcheck
		}
		done <- err
	}()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		select {
		case err = <-done:
		case <-time.After(abandonAfter):
			// Computing without any file access. It can't be stopped, only
			// left alone; it ends with the process at the latest.
			return ctx.Err()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	var exit *sys.ExitError
	if errors.As(err, &exit) {
		if exit.ExitCode() == 0 {
			return nil
		}
		return &ExitError{Code: exit.ExitCode(), Stderr: tail.String()}
	}
	return fmt.Errorf("%s: %w", m.name, err)
}

// Instantiate creates a fresh instance of a WASI reactor module (one with
// _initialize and exported functions, like the shims of libde265, libFLAC
// and mpg123). The caller closes it.
func (m *Module) Instantiate(ctx context.Context) (api.Module, error) {
	if err := m.Compile(); err != nil {
		return nil, err
	}
	cfg := wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize")
	mod, err := m.rt.InstantiateModule(ctx, m.compiled, cfg)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s: %w", m.name, err)
	}
	return mod, nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(bytes.TrimSpace(t.buf))
}
