package app

import (
	"strings"

	"github.com/phsc84/desksafe/internal/gui/view"
)

const homeName = "All tools"

// home is the dashboard (6.0a): search and the tools by category.
type home struct {
	common
	query string
}

func (h *home) take([]found) {}

func (h *home) openTool(id string) {
	h.query = "" // the dashboard is complete again when the user comes back
	h.a.open(id)
}

func (h *home) show(s *view.Screen) {
	hits := searchTools(h.a.tools, h.query)
	s.Title, s.Desc, s.Focus, s.Caption = homeName, "Everything runs on this PC. Files never leave it.", "search", "DeskSafe"
	s.Blocks = []view.Block{view.Row{ID: "find", Items: []view.Item{view.Field{ID: "search", Name: "Search tools", Cue: "Search tools", Value: h.query, Width: 320,
		Tip: "/ or Ctrl+K",
		Set: func(v string) { h.query = v; h.clear() },
		Enter: func() {
			if len(hits) > 0 && strings.TrimSpace(h.query) != "" {
				h.openTool(hits[0].id)
			}
		}}}}}
	if len(hits) == 0 {
		s.Blocks = append(s.Blocks, view.Text{ID: "none", Text: `No tool matches "` + strings.TrimSpace(h.query) + `".`})
	}
	for _, c := range categories {
		var cards []view.Card
		for _, t := range hits {
			if t.category == c.id {
				cards = append(cards, view.Card{ID: t.id, Title: t.name, Desc: t.desc, Glyph: t.glyph, Do: func() { h.openTool(t.id) }})
			}
		}
		if len(cards) > 0 {
			s.Blocks = append(s.Blocks, view.Text{ID: "head-" + c.id, Text: c.name, Style: view.Strong}, view.Cards{ID: c.id, Cards: cards})
		}
	}
	s.Keys["Esc"] = func() { h.query = ""; h.a.front.Render() }
}
