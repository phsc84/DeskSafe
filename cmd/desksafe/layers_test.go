package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	module  = "github.com/phsc84/desksafe/"
	toolkit = "github.com/phsc84/safekit/"
)

// imports lists DeskSafe's own packages, on Windows, with what they import (without their tests).
func imports(t *testing.T) map[string][]string {
	t.Helper()
	c := exec.Command("go", "list", "-f", `{{.ImportPath}}:{{range .Imports}} {{.}}{{end}}`, "../../...")
	c.Env = append(c.Environ(), "GOOS=windows", "GOARCH=amd64")
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		path, list, _ := strings.Cut(strings.TrimSpace(line), ":")
		all[strings.TrimPrefix(path, module)] = strings.Fields(list)
	}
	if len(all) < 25 {
		t.Fatalf("only %d packages", len(all))
	}
	return all
}

// The layers of SPEC-gui section 2: pages know no window, the window knows no page, and what works on files
// knows neither.
func TestLayers(t *testing.T) {
	// What these packages may import of DeskSafe; a name that ends with / stands for all below it.
	only := map[string][]string{
		"internal/gui/view": {},
		"internal/gui":      {"internal/gui/", "internal/guard"},
	}
	windows := []string{"internal/gui", "internal/audio", "internal/clipboard",
		"internal/dialog", "internal/folderrun", "internal/fsutil", "internal/recycle", "internal/rename", "internal/testutil/drive"}
	above := []string{"internal/app", "internal/gui", "internal/gui/", "internal/dialog", "internal/settings", "internal/clipboard", "internal/core"}
	in := func(list []string, p string) bool {
		return slices.ContainsFunc(list, func(x string) bool { return x == p || strings.HasSuffix(x, "/") && strings.HasPrefix(p, x) })
	}
	for path, list := range imports(t) {
		for _, imp := range list {
			own, isOwn := strings.CutPrefix(imp, module)
			switch {
			case imp == "os/exec" && path != "tools/licences":
				t.Errorf("%s can start programs", path)
			case strings.HasPrefix(own, "internal/testutil"):
				t.Errorf("%s imports the test helper %s", path, own)
			case strings.HasPrefix(imp, "golang.org/x/sys/windows") && !slices.Contains(windows, path):
				t.Errorf("%s calls Windows itself", path)
			case strings.HasPrefix(imp, toolkit) && (path != "internal/gui" || imp == toolkit+"guitest"):
				t.Errorf("%s imports %s; only the window uses the toolkit", path, imp)
			case !isOwn:
			case path == "internal/app":
				if strings.HasPrefix(own, "internal/gui") && own != "internal/gui/view" {
					t.Errorf("the pages know the window: %s", own)
				}
			case only[path] != nil:
				if !in(only[path], own) {
					t.Errorf("%s imports %s", path, own)
				}
			case strings.HasPrefix(path, "internal/") && !in(above, path) && in(above, own):
				t.Errorf("%s imports %s, which is above it", path, own)
			case path == "internal/core" && in(above, own):
				t.Errorf("core imports %s", own)
			}
		}
	}
}

// The toolkit can start other programs, which DeskSafe's window must not do (SEC-1): internal/dialog has the
// few places that open a file or folder.
func TestWindowStartsNoProgram(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "gui", "*.go"))
	if err != nil || len(files) < 10 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"ShellOpen", "ShellOpenWith", "ShellRunAs", "ShowInFolder"} {
			if strings.Contains(string(text), "win32."+name) {
				t.Errorf("%s calls win32.%s", f, name)
			}
		}
	}
}

// DeskSafe has few dependencies, all large and maintained; a new one is a decision (SPEC-thirdparty).
func TestModules(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{if not (or .Main .Indirect)}}{{.Path}}{{end}}", "all").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"github.com/ProtonMail/go-crypto", "github.com/pdfcpu/pdfcpu", "github.com/phsc84/safekit", "github.com/tetratelabs/wazero", "golang.org/x/image", "golang.org/x/sys", "golang.org/x/text"}
	if got := strings.Fields(string(out)); !slices.Equal(got, want) {
		t.Errorf("direct dependencies %q, want %q", got, want)
	}
}
