// Package regex matches regular expressions with JavaScript's syntax and meaning (docs/SPEC-gui.md RN-4),
// lookahead, lookbehind and backreferences included, which Go's own package leaves out on purpose: it
// promises a time that grows with the text only. This one tries one way after the other, as browsers do,
// and gives up after a number of steps instead of blocking the window. It is made for file names, not for
// long texts.
package regex

import (
	"errors"
	"slices"
)

// ErrTooSlow is returned for an expression that has too many ways to match a text.
var ErrTooSlow = errors.New("The expression takes too long to search.") //nolint:staticcheck // shown as it is

const maxSteps = 1_000_000

// Regexp is a compiled expression. It may be used by one goroutine at a time.
type Regexp struct {
	Groups int            // capturing groups
	Names  map[string]int // of named groups

	start next
	end   int
	caps  []int
	steps int
}

// next matches the rest of an expression from place i. What it needs to remember for going back stands in
// variables that are put back when it does not match.
type next func(s []rune, i int) bool

// matcher puts a part of the expression in front of k. It is called once for each part, by Compile, so that
// nothing has to be made while searching.
type matcher func(k next) next

// Find returns the first match at or after place from: the starts and ends of the whole and of each group,
// -1 for groups that took no part, or nil.
func (re *Regexp) Find(s []rune, from int) (loc []int, err error) {
	defer func() {
		if r := recover(); r == ErrTooSlow { //nolint:errorlint // thrown by step
			loc, err = nil, ErrTooSlow
		} else if r != nil {
			panic(r)
		}
	}()
	re.steps = 0
	for i := from; i <= len(s); i++ {
		for k := range re.caps {
			re.caps[k] = -1
		}
		if re.start(s, i) {
			re.caps[0], re.caps[1] = i, re.end
			return slices.Clone(re.caps), nil
		}
	}
	return nil, nil
}

func (re *Regexp) step() {
	if re.steps++; re.steps > maxSteps {
		panic(ErrTooSlow)
	}
}

// --- parsing --------------------------------------------------------------------

// --- characters -------------------------------------------------------------------
