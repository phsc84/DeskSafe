package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Nothing of DeskSafe opens a connection or a port (SEC-1). The network packages come with pdfcpu, which
// is told to stay offline (internal/pdf), and with wazero, whose modules get no sockets.
func TestNoNetwork(t *testing.T) {
	c := exec.Command("go", "list", "-deps", "-f", `{{if not .Standard}}{{.ImportPath}}:{{range .Imports}} {{.}}{{end}}{{end}}`, ".")
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for line := range strings.Lines(string(out)) {
		path, imports, _ := strings.Cut(strings.TrimSpace(line), ":")
		if path == "" {
			continue
		}
		n++
		if strings.HasPrefix(path, "github.com/pdfcpu/pdfcpu/") || strings.HasPrefix(path, "github.com/tetratelabs/wazero") || strings.HasPrefix(path, "golang.org/x/sys/") {
			continue
		}
		for _, bad := range []string{"net", "net/http", "crypto/tls", "net/rpc", "net/smtp"} {
			if slices.Contains(strings.Fields(imports), bad) {
				t.Errorf("%s uses %s", path, bad)
			}
		}
	}
	if n < 20 {
		t.Errorf("only %d packages looked at", n)
	}
}
