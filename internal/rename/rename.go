// Package rename checks and carries out batch renames of files and folders
// in place (SPEC-gui 6.4). The page computes the new names; this package
// decides whether they may be used and applies them safely (RN-9).
package rename

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// Op renames the item at From to To, a path in the same folder.
type Op struct{ From, To string }

// MaxName is the longest name Windows allows, in UTF-16 code units.
const MaxName = 255

var reserved = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}

func init() {
	for i := 1; i <= 9; i++ {
		reserved[fmt.Sprintf("COM%d", i)] = true
		reserved[fmt.Sprintf("LPT%d", i)] = true
	}
}

// ValidName reports why name can't be a file or folder name on Windows
// (RN-7), or nil. The page applies the same rules for its preview.
func ValidName(name string) error {
	switch {
	case name == "":
		return errors.New("The name is empty.")
	case name == "." || name == "..":
		return errors.New("The name isn't allowed.")
	case strings.ContainsAny(name, `\/:*?"<>|`):
		return errors.New(`Names can't contain \ / : * ? " < > |.`)
	case strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 }):
		return errors.New("Names can't contain control characters.")
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return errors.New("Names can't end with a dot or a space.")
	case len(utf16.Encode([]rune(name))) > MaxName:
		return fmt.Errorf("Names can't be longer than %d characters.", MaxName)
	}
	stem, _, _ := strings.Cut(name, ".")
	if reserved[strings.ToUpper(strings.TrimRight(stem, " "))] {
		return errors.New("Windows reserves this name.")
	}
	return nil
}

// reachable reports whether Windows takes path as it is. It leaves out a dot or space at the end, which other
// systems allow in names: the path of "a." leads to its neighbour "a", if there is one (SF-64).
func reachable(path string) error {
	if abs, err := filepath.Abs(path); err != nil || abs != filepath.Clean(path) {
		return errors.New("Windows can't rename it: a name in its path ends with a dot or a space, or is reserved.")
	}
	return nil
}

func key(path string) string { return strings.ToLower(filepath.Clean(path)) }

// Check returns, for each op, why it can't be done, or nil (RN-9): the new
// name must be valid and in the same folder, the item must still exist, no
// two ops may give the same name, and the name mustn't be taken on disk,
// unless by the item itself (a change of case) or by an item this batch
// renames away.
func Check(ops []Op) []error {
	errs := make([]error, len(ops))
	targets := map[string]int{}
	sources := map[string]bool{}
	for _, op := range ops {
		targets[key(op.To)]++
		sources[key(op.From)] = true
	}
	for i, op := range ops {
		if filepath.Dir(op.To) != filepath.Dir(op.From) {
			errs[i] = errors.New("The new name must stay in the same folder.")
		} else if err := ValidName(filepath.Base(op.To)); err != nil {
			errs[i] = err
		} else if err := reachable(op.From); err != nil {
			errs[i] = err
		} else if _, err := os.Lstat(op.From); err != nil {
			errs[i] = missing(op.From)
		} else if targets[key(op.To)] > 1 {
			errs[i] = errors.New("Another item gets the same name.")
		} else if k := key(op.To); k != key(op.From) && !sources[k] {
			if _, err := os.Lstat(op.To); err == nil {
				errs[i] = errors.New("An item with this name already exists.")
			}
		}
	}
	return errs
}

// Order returns the indexes of ops in the order Execute renames them:
// deepest paths first, so items inside a folder are renamed before the
// folder and their paths stay valid.
func Order(ops []Op) []int {
	idx := make([]int, len(ops))
	for i := range idx {
		idx[i] = i
	}
	depth := func(i int) int { return strings.Count(filepath.Clean(ops[i].From), string(filepath.Separator)) }
	slices.SortStableFunc(idx, func(a, b int) int { return depth(b) - depth(a) })
	return idx
}

// Execute renames, in Order. It returns what each item is called now and each op's error, or nil when it was
// done. It never replaces an existing item. Items whose name another op of the same depth wants (swaps,
// chains) first get a temporary name; should one have to keep it, that is its name now. A failure doesn't
// stop the others.
func Execute(ops []Op) (now []string, errs []error) {
	now, errs = make([]string, len(ops)), make([]error, len(ops))
	pause := patience(time.Second)
	order := Order(ops)
	for start := 0; start < len(order); {
		end := start + 1
		d := strings.Count(filepath.Clean(ops[order[start]].From), string(filepath.Separator))
		for end < len(order) && strings.Count(filepath.Clean(ops[order[end]].From), string(filepath.Separator)) == d {
			end++
		}
		level := order[start:end]
		start = end

		wanted := map[string]bool{}
		for _, i := range level {
			wanted[key(ops[i].To)] = true
		}
		for _, i := range level { // phase 1: free names other ops want
			now[i] = filepath.Base(ops[i].From)
			if errs[i] = reachable(ops[i].From); errs[i] != nil {
				continue
			}
			if !wanted[key(ops[i].From)] || key(ops[i].From) == key(ops[i].To) {
				continue
			}
			tmp, err := pause.setAside(ops[i].From, wanted)
			if err != nil {
				errs[i] = describe(err, ops[i].From)
				continue
			}
			now[i] = tmp
		}
		for _, i := range level { // phase 2: the new names
			if errs[i] != nil {
				continue
			}
			from := ops[i].From
			current := filepath.Join(filepath.Dir(from), now[i])
			err := pause.rename(current, ops[i].To)
			if err == nil {
				now[i] = filepath.Base(ops[i].To)
				continue
			}
			errs[i] = describe(err, from)
			if current == from {
				continue
			}
			if pause.rename(current, from) == nil { // the temporary name back
				now[i] = filepath.Base(from)
			} else {
				errs[i] = fmt.Errorf("%v The item is now named %s.", errs[i], now[i])
			}
		}
	}
	return now, errs
}

// setAside gives an item a temporary name that still tells which one it is, should the PC stop now:
// "photo (renaming).jpg", or with a number. It avoids the names that are wanted.
func (p *patience) setAside(path string, wanted map[string]bool) (string, error) {
	for n := 1; ; n++ {
		name := asideName(filepath.Base(path), n)
		to := filepath.Join(filepath.Dir(path), name)
		if wanted[key(to)] {
			continue
		}
		if err := p.rename(path, to); err == nil || !errors.Is(err, fs.ErrExist) || n >= 1000 {
			return name, err
		}
	}
}

// asideName puts the mark before the extension and shortens the name if Windows wouldn't take it.
func asideName(name string, n int) string {
	units := func(s string) int { return len(utf16.Encode([]rune(s))) }
	stem, ext, has := Split(name, false)
	if ext = "." + ext; !has || units(ext) > 20 { // that isn't an extension
		stem, ext = name, ""
	}
	mark := " (renaming)"
	if n > 1 {
		mark = fmt.Sprintf(" (renaming %d)", n)
	}
	r := []rune(stem)
	for len(utf16.Encode(r))+len(mark)+units(ext) > MaxName {
		r = r[:len(r)-1]
	}
	return string(r) + mark + ext
}

// renameFile renames one item; tests let it fail or stop.
var renameFile = fsutil.RenameNoReplace

// patience is how long all renames together may wait for files that are in use: often only for a moment, by a
// virus scanner or by a page of DeskSafe that reads them.
type patience time.Duration

func (p *patience) rename(from, to string) error {
	const step = 20 * time.Millisecond
	for {
		err := renameFile(from, to)
		if !fsutil.InUse(err) || *p <= 0 {
			return err
		}
		time.Sleep(step)
		*p -= patience(step)
	}
}

// missing says why there is nothing at path: when its drive or share is gone, the item may well still be there.
func missing(path string) error {
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		return errors.New("The folder can't be reached.")
	}
	return errors.New("The item no longer exists.")
}

// describe turns the error of renaming the item at path into one sentence for the user.
func describe(err error, path string) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return errors.New("An item with this name already exists.")
	case errors.Is(err, fs.ErrNotExist):
		return missing(path)
	case fsutil.InUse(err):
		return errors.New("The item is in use by another program.")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("Access denied. The item may be in use or protected.")
	}
	return errors.New(fsutil.Reason(err) + ".")
}
