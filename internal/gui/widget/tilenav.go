package widget

import "slices"

// Selection and keyboard moves of the tiles (SPEC-preview VU-4, VU-5), without the control.

// tileState is which of n tiles, cols in a row, are selected; caret has the focus, anchor is where a
// range starts.
type tileState struct {
	n, cols       int
	sel           map[int]bool
	caret, anchor int
}

func (s tileState) selected() []int {
	out := make([]int, 0, len(s.sel))
	for i := range s.sel {
		out = append(out, i)
	}
	slices.Sort(out)
	return out
}

// pick selects tile i: alone, extending from the anchor, or toggling it.
func (s tileState) pick(i int, extend, toggle bool) tileState {
	if i < 0 || i >= s.n {
		return s
	}
	sel := map[int]bool{}
	switch {
	case extend && s.anchor >= 0:
		for k := min(s.anchor, i); k <= max(s.anchor, i); k++ {
			sel[k] = true
		}
	case toggle:
		for k := range s.sel {
			sel[k] = true
		}
		if sel[i] {
			delete(sel, i)
		} else {
			sel[i] = true
		}
		s.anchor = i
	default:
		sel[i] = true
		s.anchor = i
	}
	s.sel, s.caret = sel, i
	return s
}

// tileMove is a key that moves the caret.
type tileMove int

const (
	moveLeft tileMove = iota
	moveRight
	moveUp
	moveDown
	movePageUp
	movePageDown
	moveHome
	moveEnd
)

// move is a key; with ctrl only the caret moves, with shift the range grows.
func (s tileState) move(m tileMove, ctrl, shift bool) tileState {
	if s.n == 0 {
		return s
	}
	at := s.caret
	to := map[tileMove]int{moveLeft: at - 1, moveRight: at + 1, moveUp: at - s.cols, moveDown: at + s.cols,
		movePageUp: at - 3*s.cols, movePageDown: at + 3*s.cols, moveHome: 0, moveEnd: s.n - 1}[m]
	i := max(0, min(s.n-1, to))
	switch {
	case at < 0:
		i = 0
	case m == moveUp && to < 0:
		i = at // up and down stay in the column
	case m == moveDown && to >= s.n && at/s.cols == (s.n-1)/s.cols:
		i = at // from the last full row, down goes to the end of a shorter last one
	}
	if ctrl {
		s.caret = i
		return s
	}
	return s.pick(i, shift, false)
}

// box is where a tile is.
type box struct{ left, top, right, bottom int32 }

// dropIndex is where a drop at (x, y) goes: the index before which to insert.
func dropIndex(n int, at func(i int) box, x, y int32) int {
	for i := range n {
		r := at(i)
		if y > r.bottom {
			continue
		}
		if y < r.top || x < (r.left+r.right)/2 { // between two rows, or left of the middle
			return i
		}
		if i+1 == n || at(i+1).top > r.top+1 {
			return i + 1 // the end of the row
		}
	}
	return n
}
