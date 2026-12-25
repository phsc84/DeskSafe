package rename

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNamesWindowsChanges: Windows leaves out a dot or space at the end of a path, so "a." would be its neighbour "a"
// (SF-64).
func TestNamesWindowsChanges(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "a.", "b", "b "} {
		if err := os.WriteFile(`\\?\`+filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ops := []Op{{dir + `\a.`, dir + `\x`}, {dir + `\b `, dir + `\y`}, {dir + `\a`, dir + `\z`}}
	errs := Check(ops)
	if errs[0] == nil || errs[1] == nil || errs[2] != nil {
		t.Errorf("%v", errs)
	}
	_, errs = Execute(ops[:2])
	for _, name := range []string{"a", "a.", "b", "b "} {
		if b, err := os.ReadFile(`\\?\` + filepath.Join(dir, name)); err != nil || string(b) != name {
			t.Errorf("%q: %q, %v", name, b, err)
		}
	}
	if errs[0] == nil || errs[1] == nil {
		t.Errorf("%v", errs)
	}
}
