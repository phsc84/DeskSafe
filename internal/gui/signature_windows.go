package gui

import (
	"fmt"
	"strings"

	"github.com/phsc84/desksafe/internal/gui/view"
)

// signature tells whether two pages have the same controls.
func signature(blocks []view.Block) string {
	var s signer
	s.blocks(blocks)
	return s.String()
}

// signer writes down what of a page decides which controls it has.
type signer struct{ strings.Builder }

func (s *signer) blocks(blocks []view.Block) {
	for _, b := range blocks {
		fmt.Fprintf(s, "%T:", b)
		s.block(b)
		s.WriteString(";")
	}
}

func (s *signer) block(b view.Block) {
	switch b := b.(type) {
	case view.Text:
		fmt.Fprint(s, b.ID, b.Tone, b.Style)
	case view.Row:
		s.WriteString(b.ID)
		s.items(b.Items)
	case view.Form:
		s.WriteString(b.ID)
		for _, l := range b.Lines {
			s.WriteString("|" + l.Label)
			s.items(l.Items)
		}
	case view.Facts:
		s.WriteString(b.ID)
		for _, f := range b.Items {
			fmt.Fprintf(s, "|%q%t", f.Name, f.Mono)
			s.buttons(f.Buttons)
		}
	case view.Table:
		fmt.Fprint(s, b.ID, len(b.Columns), b.Single)
	case view.Tiles:
		s.WriteString(b.ID)
	case view.Picture:
		fmt.Fprint(s, b.ID, b.Height)
	case view.Cards:
		s.WriteString(b.ID)
		for _, c := range b.Cards {
			s.WriteString(c.ID + ",")
		}
	case view.Buttons:
		for _, r := range b.Rows {
			s.WriteString("|")
			s.buttons(r)
		}
	case view.Beside:
		fmt.Fprint(s, b.Width, "{")
		s.blocks(b.Main)
		s.WriteString("|")
		s.blocks(b.Side)
		s.WriteString("}")
	case view.Box:
		s.WriteString(b.ID + "{")
		s.blocks(b.Blocks)
		s.WriteString("}")
	case view.Drop:
		fmt.Fprintf(s, "%s%q%q", b.ID, b.Text, b.Note)
	case view.Fold:
		fmt.Fprint(s, b.ID, b.Open, "{")
		if b.Open {
			s.blocks(b.Blocks)
		}
		s.WriteString("}")
	case view.Progress:
		s.WriteString(b.ID)
	}
}

func (s *signer) buttons(list []view.Button) {
	for _, b := range list {
		s.item(b)
	}
}

func (s *signer) items(list []view.Item) {
	for _, it := range list {
		s.item(it)
	}
}

func (s *signer) item(it view.Item) {
	switch it := it.(type) {
	case view.Button:
		fmt.Fprintf(s, "b%s,%t,%t,%t;", it.ID, it.Link, it.Primary, it.Help)
	case view.Label:
		fmt.Fprintf(s, "l%s,%t,%t;", it.ID, it.Fill, it.Strong)
	case view.Space:
		s.WriteString("_;")
	case view.Field:
		fmt.Fprintf(s, "f%s,%d;", it.ID, it.Kind)
		if it.Kind == view.Radio {
			for _, o := range it.Options {
				s.WriteString(o.Value + ",")
			}
		}
	}
}
