package pdf

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// DropEmpty takes the objects out of a file of Ghostscript that have a number but nothing in them. Other programs
// read them as null, as they do an object that isn't there; PDF/A doesn't allow them (SF-141). Nothing moves: spaces
// take the place of the objects, and the table says that their numbers are free.
func DropEmpty(file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	table, entries, err := lastTable(b)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	const size = 20 // of an entry
	entry := func(nr int) []byte { return b[table+nr*size : table+(nr+1)*size] }
	var free []int
	for nr := 1; nr < entries; nr++ {
		e := entry(nr)
		at, err := strconv.Atoi(string(e[:10]))
		if err != nil || e[17] != 'n' || at >= len(b) {
			continue
		}
		whole := fmt.Sprintf("%d %s obj\nendobj", nr, strconv.Itoa(number(e[11:16])))
		if bytes.HasPrefix(b[at:], []byte(whole)) {
			copy(b[at:], strings.Repeat(" ", len(whole)))
			free = append(free, nr)
		}
	}
	if len(free) == 0 {
		return nil
	}
	// The free numbers are a chain from 0 and back to it.
	for i, nr := range slices.Concat([]int{0}, free) {
		next := 0
		if i < len(free) {
			next = free[i]
		}
		generation := 65535
		if nr > 0 {
			generation = number(entry(nr)[11:16]) + 1
		}
		copy(entry(nr), fmt.Sprintf("%010d %05d f", next, generation))
	}
	return os.WriteFile(file, b, 0o600)
}

func number(b []byte) int { n, _ := strconv.Atoi(string(b)); return n } //nolint:errcheck // 0 for what is none

// lastTable finds the table of objects as Ghostscript writes it: one, with all numbers from 0.
func lastTable(b []byte) (at, entries int, err error) {
	start := bytes.LastIndex(b, []byte("startxref"))
	if start < 0 {
		return 0, 0, fmt.Errorf("no table of objects")
	}
	at, err = strconv.Atoi(strings.TrimSpace(strings.Split(strings.TrimLeft(string(b[start+len("startxref"):]), "\r\n"), "\n")[0]))
	if err != nil || at < 0 || at >= len(b) {
		return 0, 0, fmt.Errorf("the table of objects isn't where it should be")
	}
	var from int
	if _, err := fmt.Sscanf(string(b[at:min(len(b), at+40)]), "xref\n%d %d\n", &from, &entries); err != nil || from != 0 {
		return 0, 0, fmt.Errorf("the table of objects has another form")
	}
	at += bytes.IndexByte(b[at+len("xref\n"):], '\n') + len("xref\n") + 1
	if entries < 1 || at+entries*20 > len(b) {
		return 0, 0, fmt.Errorf("the table of objects is cut off")
	}
	return at, entries, nil
}
