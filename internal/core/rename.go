package core

import (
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

// Move is an item that got another place, by itself or with its folder.
type Move struct{ From, To string }

// Moved returns the new place of path after the moves, in their order.
func Moved(path string, moves []Move) string {
	for _, m := range moves {
		switch {
		case path == m.From:
			path = m.To
		case len(path) > len(m.From) && strings.HasPrefix(path, m.From) && path[len(m.From)] == filepath.Separator:
			path = m.To + path[len(m.From):]
		}
	}
	return path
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

// Rename renames as many items as possible (RN-9). It returns what has moved, in order, and what failed, by
// the path before.
func Rename(ops []rename.Op) (moves []Move, failed map[string]string) {
	errs := rename.Execute(ops)
	failed = map[string]string{}
	for _, i := range rename.Order(ops) { // the order Execute used, so folders move last
		if errs[i] != nil {
			failed[ops[i].From] = sentence(errs[i])
			continue
		}
		moves = append(moves, Move{ops[i].From, ops[i].To})
	}
	return moves, failed
}
