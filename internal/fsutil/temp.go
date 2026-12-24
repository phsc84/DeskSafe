package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Outputs are written to temporary files next to their place before they are
// renamed into it.

// AuxSuffix ends the names of the temporary files of changed files (package
// audio), which start with a dot and the file's name.
const AuxSuffix = ".desksafe-tmp"

const staleAge = 24 * time.Hour

// swept has a *sync.Once for each folder looked through, by lowercase path.
var swept sync.Map

// CreateTemp makes a temporary file in dir. The first time, it also deletes
// what a crash or power cut left there (WN-4).
func CreateTemp(dir string) (*os.File, error) {
	SweepTemp(dir)
	return os.CreateTemp(dir, tempPattern)
}

// SweepTemp deletes DeskSafe's temporary files in dir that are older than a
// day; once per folder and run. Others wait until it is done: a file written meanwhile may already have
// the old times of its original (CopyTimes).
func SweepTemp(dir string) {
	once, _ := swept.LoadOrStore(strings.ToLower(filepath.Clean(dir)), new(sync.Once))
	once.(*sync.Once).Do(func() { sweep(dir) })
}

func sweep(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !isTemp(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		if of, ok := strings.CutSuffix(e.Name()[1:], AuxSuffix); ok {
			// Never the only copy, should a power cut have hit the replacing.
			if _, err := os.Stat(filepath.Join(dir, of)); err != nil {
				continue
			}
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > staleAge {
			os.Remove(filepath.Join(dir, e.Name())) //nolint:errcheck // tidying up, no more
		}
	}
}

// isTemp reports whether a file name is exactly one that DeskSafe makes:
// ".desksafe-<digits>.tmp", or "." and a name and AuxSuffix.
func isTemp(name string) bool {
	if n, ok := strings.CutPrefix(name, ".desksafe-"); ok {
		if n, ok = strings.CutSuffix(n, ".tmp"); ok {
			return n != "" && strings.Trim(n, "0123456789") == ""
		}
	}
	return strings.HasPrefix(name, ".") && strings.HasSuffix(name, AuxSuffix) && len(name) > len(AuxSuffix)+1
}
