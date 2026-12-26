package view

import (
	"strings"
)

// Plain is a text as it is shown, without the marks of access keys, and its access key in lower case, 0 for none.
func Plain(s string) (string, rune) {
	var out strings.Builder
	key, amp := rune(0), false
	for _, r := range s {
		if r == '&' && !amp {
			amp = true
			continue
		}
		if amp && r != '&' {
			key = []rune(strings.ToLower(string(r)))[0]
		}
		amp = false
		out.WriteRune(r)
	}
	return out.String(), key
}

// Walk calls f for every block, also those inside others, in the order they are shown. What is in a closed
// Fold isn't shown.
func Walk(blocks []Block, f func(Block)) {
	for _, b := range blocks {
		f(b)
		switch b := b.(type) {
		case Beside:
			Walk(b.Main, f)
			Walk(b.Side, f)
		case Box:
			Walk(b.Blocks, f)
		case Fold:
			if b.Open {
				Walk(b.Blocks, f)
			}
		}
	}
}

// ItemsOf returns all buttons, labels and fields of blocks.
func ItemsOf(blocks []Block) []Item {
	var out []Item
	Walk(blocks, func(b Block) {
		switch b := b.(type) {
		case Row:
			out = append(out, b.Items...)
		case Form:
			for _, l := range b.Lines {
				if l.Label != "" {
					out = append(out, Label{Text: l.Label})
				}
				out = append(out, l.Items...)
			}
		case Facts:
			for _, l := range b.Items {
				for _, x := range l.Buttons {
					out = append(out, x)
				}
			}
		case Buttons:
			for _, r := range b.Rows {
				for _, x := range r {
					out = append(out, x)
				}
			}
		}
	})
	return out
}

// ButtonOf finds a button of the screen.
func (s Screen) ButtonOf(id string) (Button, bool) {
	items := ItemsOf(s.Blocks)
	if s.Foot != nil {
		for _, b := range s.Foot.Buttons {
			items = append(items, b)
		}
	}
	for _, it := range items {
		if b, ok := it.(Button); ok && b.ID == id {
			return b, true
		}
	}
	return Button{}, false
}

// FieldOf finds a field of the screen.
func (s Screen) FieldOf(id string) (Field, bool) {
	for _, it := range ItemsOf(s.Blocks) {
		if f, ok := it.(Field); ok && f.ID == id {
			return f, true
		}
	}
	return Field{}, false
}

// BlockOf finds a block of the screen by its type and ID.
func BlockOf[T Block](s Screen, id string) (T, bool) {
	var found T
	ok := false
	Walk(s.Blocks, func(b Block) {
		if x, is := b.(T); is && !ok && idOf(b) == id {
			found, ok = x, true
		}
	})
	return found, ok
}

func idOf(b Block) string {
	switch b := b.(type) {
	case Text:
		return b.ID
	case Row:
		return b.ID
	case Form:
		return b.ID
	case Facts:
		return b.ID
	case Table:
		return b.ID
	case Tiles:
		return b.ID
	case Picture:
		return b.ID
	case Cards:
		return b.ID
	case Box:
		return b.ID
	case Drop:
		return b.ID
	case Fold:
		return b.ID
	case Progress:
		return b.ID
	}
	return ""
}
