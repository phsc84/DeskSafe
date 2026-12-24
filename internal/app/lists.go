package app

import (
	"slices"

	"github.com/phsc84/desksafe/internal/pdf"
)

// Editing lists (MG-3, PG-3). Every function returns the new list and selection and leaves the old ones as
// they are. A selection is a list of rows in any order; rows that don't exist are ignored.

func valid(sel []int, n int) []int {
	out := make([]int, 0, len(sel))
	for _, i := range sel {
		if i >= 0 && i < n {
			out = append(out, i)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func moveBy[T any](items []T, sel []int, up bool) ([]T, []int) {
	out, marked := slices.Clone(items), make([]bool, len(items))
	for _, i := range valid(sel, len(out)) {
		marked[i] = true
	}
	swap := func(i, j int) { // marked[i] moves to j
		if marked[i] && !marked[j] {
			out[i], out[j] = out[j], out[i]
			marked[i], marked[j] = false, true
		}
	}
	if up {
		for i := 1; i < len(out); i++ {
			swap(i, i-1)
		}
	} else {
		for i := len(out) - 2; i >= 0; i-- {
			swap(i, i+1)
		}
	}
	var now []int
	for i, m := range marked {
		if m {
			now = append(now, i)
		}
	}
	return out, now
}

// moveUp and moveDown move the selected items by one row; blocks move together.
func moveUp[T any](items []T, sel []int) ([]T, []int)   { return moveBy(items, sel, true) }
func moveDown[T any](items []T, sel []int) ([]T, []int) { return moveBy(items, sel, false) }

// moveTo moves the selected items, as a block in their order, before the item that is at index now (VU-7).
func moveTo[T any](items []T, sel []int, index int) ([]T, []int) {
	s := valid(sel, len(items))
	at := min(max(index, 0), len(items))
	for _, i := range s {
		if i < index {
			at--
		}
	}
	rest := without(items, s)
	out := slices.Clone(rest[:at])
	now := make([]int, len(s))
	for k, i := range s {
		out, now[k] = append(out, items[i]), at+k
	}
	return append(out, rest[at:]...), now
}

func moveTop[T any](items []T, sel []int) ([]T, []int)    { return moveTo(items, sel, 0) }
func moveBottom[T any](items []T, sel []int) ([]T, []int) { return moveTo(items, sel, len(items)) }

// without returns the items that aren't selected.
func without[T any](items []T, sel []int) []T {
	drop := map[int]bool{}
	for _, i := range sel {
		drop[i] = true
	}
	out := make([]T, 0, len(items))
	for i, it := range items {
		if !drop[i] {
			out = append(out, it)
		}
	}
	return out
}

// pick returns the selected items in their order.
func pick[T any](items []T, sel []int) []T {
	var out []T
	for _, i := range valid(sel, len(items)) {
		out = append(out, items[i])
	}
	return out
}

// movedMarks tells which pages stand elsewhere than in ascending order: deleting alone moves none (PG-2).
func movedMarks(pages []pdf.PageEdit) []bool {
	sorted := make([]int, len(pages))
	for i, p := range pages {
		sorted[i] = p.Page
	}
	slices.Sort(sorted)
	marks := make([]bool, len(pages))
	for i, p := range pages {
		marks[i] = p.Page != sorted[i]
	}
	return marks
}

// turn turns the selected pages by deg degrees clockwise (PE-6).
func turn(pages []pdf.PageEdit, sel []int, deg int) ([]pdf.PageEdit, []int) {
	out, s := slices.Clone(pages), valid(sel, len(pages))
	for _, i := range s {
		out[i].Rotate = (out[i].Rotate + deg + 360) % 360
	}
	return out, s
}

const maxSteps = 100

// history keeps the earlier and later states of a list with its selection (UI-10a).
type history[T any] struct{ past, future []state[T] }

type state[T any] struct {
	items []T
	sel   []int
}

// push remembers a state that is about to change.
func (h *history[T]) push(s state[T]) {
	if h.past = append(h.past, s); len(h.past) > maxSteps {
		h.past = slices.Delete(h.past, 0, 1)
	}
	h.future = nil
}

func step[T any](from, to *[]state[T], now state[T]) state[T] {
	n := len(*from) - 1
	if n < 0 {
		return now
	}
	s := (*from)[n]
	*from, *to = (*from)[:n], append(*to, now)
	return s
}

// undo returns the state before now, which redo brings back then.
func (h *history[T]) undo(now state[T]) state[T] { return step(&h.past, &h.future, now) }
func (h *history[T]) redo(now state[T]) state[T] { return step(&h.future, &h.past, now) }
