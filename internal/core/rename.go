package core

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/rename"
)

// Item is a file or folder on the Rename page (RN-1).
type Item struct {
	rename.Entry
	Inner bool // found inside a folder that was added
}

// Name is the item's name without its folder.
func (i *Item) Name() string { return filepath.Base(i.Path) }

// Folder is where the item is.
func (i *Item) Folder() string { return filepath.Dir(i.Path) }

// ListItems reads the chosen files and folders, folders with everything inside them (RN-1); at most left
// items inside folders.
func ListItems(paths []string, left int) ([]*Item, error) {
	var items []*Item
	for _, p := range paths {
		e, err := rename.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("%s can't be read.", filepath.Base(p)) //nolint:staticcheck // shown as it is
		}
		items = append(items, &Item{Entry: e})
		if !e.Dir {
			continue
		}
		inner, err := rename.List(p, left)
		if err != nil {
			return nil, err
		}
		left -= len(inner)
		for _, ie := range inner {
			items = append(items, &Item{Entry: ie, Inner: true})
		}
	}
	return items, nil
}

// Moves says which new names items got, by their paths before. Every path in it is from before all of them:
// with a swap (a ↔ b) or a shifted numbering (1 → 2, 2 → 3), following one after the other would lead to
// the wrong file.
type Moves map[string]string // path in lower case → new name

// Of returns where the item that was at path before is now: with its own new name, and those of the folders
// it is in.
func (m Moves) Of(path string) string {
	dir := filepath.Dir(path)
	if len(m) == 0 || dir == path {
		return path
	}
	now, name := m.Of(dir), m[strings.ToLower(path)]
	if now == dir && name == "" {
		return path
	}
	return filepath.Join(now, cmp.Or(name, filepath.Base(path)))
}

// CheckNames tells what is wrong with new names, by the path they are for; without problems the result is
// empty.
func CheckNames(ops []rename.Op) map[string]string {
	problems := map[string]string{}
	for i, err := range rename.Check(ops) {
		if err != nil {
			problems[ops[i].From] = sentence(err)
		}
	}
	return problems
}

// Rename renames as many items as possible (RN-9). It returns the names of all that are called otherwise
// now, and what failed, by the path before.
func Rename(ops []rename.Op) (moves Moves, failed map[string]string) {
	moves, failed = Moves{}, map[string]string{}
	now, errs := rename.Execute(ops)
	for i, err := range errs {
		from := ops[i].From
		if err != nil {
			failed[from] = sentence(err)
		}
		if now[i] != filepath.Base(from) { // also a failed one that couldn't get its old name back
			moves[strings.ToLower(from)] = now[i]
		}
	}
	return moves, failed
}
