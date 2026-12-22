// Command licences writes the licence texts of the Go modules that are in
// DeskSafe.exe (and in the password viewer inside it) to a file: BSD, MIT and
// Apache licences ask for them in binary distributions. The texts come from
// the module cache, so they are those of the versions built. Run it in the
// repository's root:
//
//	go run ./cmd/licences dist/licenses/Go-modules.txt
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type module struct {
	Path, Version, Dir string
	Main               bool
	Replace            *module
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: licences <output file>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "licences:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	mods, err := modules([]string{"GOOS=windows", "GOARCH=amd64"}, "./cmd/desksafe")
	if err != nil {
		return err
	}
	view, err := modules([]string{"GOOS=js", "GOARCH=wasm"}, "./cmd/passview")
	if err != nil {
		return err
	}
	mods = append(mods, view...)
	slices.SortFunc(mods, func(a, b module) int { return cmp.Compare(a.Path, b.Path) })
	mods = slices.CompactFunc(mods, func(a, b module) bool { return a.Path == b.Path })

	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	mods = append([]module{{Path: "Go standard library and runtime", Dir: strings.TrimSpace(string(root))}}, mods...)
	b, err := texts(mods)
	if err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o644)
}

// modules lists the modules a program is built from.
func modules(env []string, pkg string) ([]module, error) {
	c := exec.Command("go", "list", "-deps", "-json=Module", pkg)
	c.Env = append(os.Environ(), env...)
	c.Stderr = os.Stderr
	b, err := c.Output()
	if err != nil {
		return nil, err
	}
	var mods []module
	for d := json.NewDecoder(bytes.NewReader(b)); ; {
		var p struct{ Module *module }
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return mods, nil
		} else if err != nil {
			return nil, err
		}
		if m := p.Module; m != nil && !m.Main {
			if m.Replace != nil {
				m.Dir = m.Replace.Dir
			}
			mods = append(mods, *m)
		}
	}
}

// texts puts the licence files of mods together. A module without one is an
// error: it must not get into a release unnoticed.
func texts(mods []module) ([]byte, error) {
	var b bytes.Buffer
	for _, m := range mods {
		entries, err := os.ReadDir(m.Dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		found := false
		for _, e := range entries {
			if e.IsDir() || !isLicence(e.Name()) {
				continue
			}
			t, err := os.ReadFile(filepath.Join(m.Dir, e.Name()))
			if err != nil {
				return nil, err
			}
			found = found || !strings.HasPrefix(strings.ToUpper(e.Name()), "NOTICE")
			title := strings.TrimSpace(m.Path+" "+m.Version) + ": " + e.Name()
			fmt.Fprintf(&b, "%s\n%s\n\n%s\n\n\n", title, strings.Repeat("=", len(title)),
				strings.TrimSpace(strings.ReplaceAll(string(t), "\r\n", "\n")))
		}
		if !found {
			return nil, fmt.Errorf("%s has no licence file", m.Path)
		}
	}
	return b.Bytes(), nil
}

func isLicence(name string) bool {
	n := strings.ToUpper(name)
	for _, p := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}
