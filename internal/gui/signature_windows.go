package gui

import (
	"fmt"
	"strings"

	"github.com/phsc84/desksafe/internal/gui/view"
)

// signature tells whether two pages have the same controls.
func signature(blocks []view.Block) string {
	var s strings.Builder
	item := func(it view.Item) {
		switch it := it.(type) {
		case view.Button:
			fmt.Fprintf(&s, "b%s,%t,%t;", it.ID, it.Link, it.Primary)
		case view.Label:
			fmt.Fprintf(&s, "l%s,%t,%t;", it.ID, it.Fill, it.Strong)
		case view.Space:
			s.WriteString("_;")
		case view.Field:
			fmt.Fprintf(&s, "f%s,%d;", it.ID, it.Kind)
			if it.Kind == view.Radio {
				for _, o := range it.Options {
					s.WriteString(o.Value + ",")
				}
			}
		}
	}
	var walk func(blocks []view.Block)
	walk = func(blocks []view.Block) {
		for _, b := range blocks {
			fmt.Fprintf(&s, "%T:", b)
			switch b := b.(type) {
			case view.Text:
				fmt.Fprint(&s, b.ID, b.Tone, b.Style)
			case view.Row:
				s.WriteString(b.ID)
				for _, it := range b.Items {
					item(it)
				}
			case view.Form:
				s.WriteString(b.ID)
				for _, l := range b.Lines {
					s.WriteString("|" + l.Label)
					for _, it := range l.Items {
						item(it)
					}
				}
			case view.Facts:
				s.WriteString(b.ID)
				for _, f := range b.Items {
					fmt.Fprintf(&s, "|%q%t", f.Name, f.Mono)
					for _, x := range f.Buttons {
						item(x)
					}
				}
			case view.Table:
				fmt.Fprint(&s, b.ID, len(b.Columns), b.Single)
			case view.Tiles:
				s.WriteString(b.ID)
			case view.Picture:
				fmt.Fprint(&s, b.ID, b.Height)
			case view.Cards:
				s.WriteString(b.ID)
				for _, c := range b.Cards {
					s.WriteString(c.ID + ",")
				}
			case view.Buttons:
				for _, r := range b.Rows {
					s.WriteString("|")
					for _, x := range r {
						item(x)
					}
				}
			case view.Beside:
				fmt.Fprint(&s, b.Width, "{")
				walk(b.Main)
				s.WriteString("|")
				walk(b.Side)
				s.WriteString("}")
			case view.Box:
				s.WriteString(b.ID + "{")
				walk(b.Blocks)
				s.WriteString("}")
			case view.Fold:
				fmt.Fprint(&s, b.ID, b.Open, "{")
				if b.Open {
					walk(b.Blocks)
				}
				s.WriteString("}")
			case view.Progress:
				s.WriteString(b.ID)
			}
			s.WriteString(";")
		}
	}
	walk(blocks)
	return s.String()
}
