// Command build makes the two generated files of the Proton Pass export
// viewer (docs/SPEC-passwords.md PW-5): cmd/passview as WebAssembly, packed,
// and the loader that belongs to the same Go version. Run it from the
// repository's root, before building DeskSafe:
//
//	go run ./cmd/passview/build
package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const dir = "web/passwords"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "passview:", err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("run this in the repository's root: %w", err)
	}
	tmp, err := os.MkdirTemp("", "passview")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	wasm := filepath.Join(tmp, "passview.wasm")
	c := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", wasm, "./cmd/passview")
	c.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return err
	}
	b, err := os.ReadFile(wasm)
	if err != nil {
		return err
	}
	var z bytes.Buffer
	w, err := gzip.NewWriterLevel(&z, gzip.BestCompression)
	if err != nil {
		return err
	}
	w.Write(b) //nolint:errcheck // to memory
	if err := w.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "passview.wasm.gz"), z.Bytes(), 0o644); err != nil {
		return err
	}

	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	js, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "wasm_exec.js"), js, 0o644)
}
