package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain runs the tests with an empty user profile and fails when pdfcpu made its folder there
// (SPEC-pdf, Goals): a call without a configuration of ours would, and two programs that start at the same
// time then get in each other's way.
func TestMain(m *testing.M) { os.Exit(inEmptyProfile(m)) }

func inEmptyProfile(m *testing.M) int {
	dir, err := os.MkdirTemp("", "profile")
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"APPDATA", "XDG_CONFIG_HOME"} { // Windows, Linux
		os.Setenv(name, dir)
	}
	code := m.Run()
	if _, err := os.Stat(filepath.Join(dir, "pdfcpu")); err == nil {
		fmt.Println("FAIL: pdfcpu made a folder in the user profile")
		return 1
	}
	return code
}
