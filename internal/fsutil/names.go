package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const tempPattern = ".desksafe-*.tmp"

// Names gives outputs their names within one run: never an existing file,
// and never the same name twice (SPEC-images IM-11). The zero value is
// ready; it is safe for concurrent use.
type Names struct {
	mu    sync.Mutex
	taken map[string]bool
}

// Place renames the finished temporary file tmp to name in dir, or to the
// first free "name (n).ext", and returns the path. tmp must be on the same drive. The
// rename never replaces a file: if the name was taken in the meantime, the
// next one is tried. The content is on the drive before the file gets its name, so that a power cut can't leave
// a damaged file under it. On error tmp is removed.
func (n *Names) Place(tmp, dir, name string) (string, error) {
	err := flush(tmp)
	dst := ""
	if err == nil {
		dst, err = n.Move(tmp, dir, name)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return dst, err
}

// Move renames file to name in dir, or to the first free "name (n).ext", and returns the path. It never replaces
// a file and never copies one: dir must be on the same drive. On error the file is where it was.
func (n *Names) Move(file, dir, name string) (string, error) {
	for range 1000 {
		dst, err := n.reserve(dir, name)
		if err != nil {
			return "", err
		}
		err = RenameNoReplace(file, dst)
		if err == nil {
			return dst, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("no free name for %s", name)
}

// reserve returns the first free name. An error other than "doesn't exist"
// (name too long, share gone) would be the same for every number, so it ends
// the search.
func (n *Names) reserve(dir, name string) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.taken == nil {
		n.taken = map[string]bool{}
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 0; ; i++ {
		cand := name
		if i > 0 {
			cand = base + " (" + strconv.Itoa(i) + ")" + ext
		}
		p := filepath.Join(dir, cand)
		key := strings.ToLower(p) // Windows names ignore case
		if n.taken[key] {
			continue
		}
		if _, err := os.Lstat(p); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		n.taken[key] = true // stays taken for this run
		return p, nil
	}
}
