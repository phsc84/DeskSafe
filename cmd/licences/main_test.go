package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexts(t *testing.T) { // AC-7
	dir := t.TempDir()
	write := func(m, name, text string) module {
		d := filepath.Join(dir, m)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, name), []byte(text), 0o600)
		return module{Path: m, Version: "v1", Dir: d}
	}
	a := write("a", "LICENSE.md", "text A\r\nmore")
	write("a", "NOTICE", "notice A")
	b, err := texts([]module{a, write("b", "copying", "text B")})
	if s := string(b); err != nil || !strings.Contains(s, "a v1: LICENSE.md\n================\n\ntext A\nmore") ||
		!strings.Contains(s, "notice A") || !strings.Contains(s, "text B") {
		t.Errorf("%s, %v", b, err)
	}
	if _, err := texts([]module{a, write("c", "README", "x")}); err == nil || !strings.Contains(err.Error(), "c has no licence") {
		t.Errorf("without a licence: %v", err)
	}
}
