package widget

import (
	"fmt"
	"testing"
)

func TestTilePick(t *testing.T) {
	s := tileState{n: 10, cols: 4, caret: -1, anchor: -1}
	s = s.pick(2, false, false)
	s = s.pick(5, true, false)
	if got := fmt.Sprint(s.selected()); got != "[2 3 4 5]" {
		t.Error("range:", got)
	}
	s = s.pick(3, false, true)
	if got := fmt.Sprint(s.selected()); got != "[2 4 5]" || s.anchor != 3 {
		t.Error("toggled off:", got, s.anchor)
	}
	if got := s.pick(99, false, false); got.caret != 3 {
		t.Error("a tile that isn't there:", got.caret)
	}
}

func TestTileMove(t *testing.T) {
	at := func(i int) tileState { return tileState{n: 10, cols: 4, caret: i, anchor: i} } // rows of 4, 4, 2
	for _, c := range []struct {
		from int
		m    tileMove
		want int
	}{{0, moveLeft, 0}, {0, moveRight, 1}, {1, moveUp, 1}, {5, moveUp, 1}, {5, moveDown, 9}, {7, moveDown, 9}, {8, moveDown, 8},
		{3, moveEnd, 9}, {9, moveHome, 0}, {-1, moveDown, 0}, {1, movePageDown, 9}} {
		if got := at(c.from).move(c.m, false, false).caret; got != c.want {
			t.Errorf("%d move %d: %d, want %d", c.from, c.m, got, c.want)
		}
	}
	s := at(1).pick(1, false, false).move(moveRight, true, false)
	if s.caret != 2 || fmt.Sprint(s.selected()) != "[1]" {
		t.Error("Ctrl moves the focus alone", s)
	}
	if s = at(1).move(moveDown, false, true); fmt.Sprint(s.selected()) != "[1 2 3 4 5]" {
		t.Error("Shift", s.selected())
	}
}

func TestDropIndex(t *testing.T) {
	at := func(i int) box { // 3 in a row, 100 × 100, 10 apart
		x, y := int32(i%3)*110, int32(i/3)*110
		return box{x, y, x + 100, y + 100}
	}
	for _, c := range []struct {
		x, y int32
		want int
	}{{10, 10, 0}, {90, 10, 1}, {330, 50, 3}, {10, 105, 3}, {120, 150, 4}, {200, 150, 5}, {10, 900, 5}} {
		if got := dropIndex(5, at, c.x, c.y); got != c.want {
			t.Errorf("(%d, %d): %d, want %d", c.x, c.y, got, c.want)
		}
	}
}
