package view

import "testing"

func TestPlain(t *testing.T) {
	for in, want := range map[string]struct {
		text string
		key  rune
	}{"&Add files…": {"Add files…", 'a'}, "Cu&t && paste": {"Cut & paste", 't'}, "plain": {"plain", 0}, "R&&B": {"R&B", 0}} {
		if text, key := Plain(in); text != want.text || key != want.key {
			t.Errorf("%q: %q %q", in, text, key)
		}
	}
	if text, key := Plain(Escape("Tom & Jerry && more")); text != "Tom & Jerry && more" || key != 0 {
		t.Errorf("%q %q", text, key)
	}
}

func TestFind(t *testing.T) {
	s := Screen{Blocks: []Block{
		Beside{Main: []Block{Table{ID: "t"}, Fold{ID: "shut", Blocks: []Block{Row{Items: []Item{Button{ID: "hidden"}}}}}},
			Side: []Block{Buttons{Rows: [][]Button{{{ID: "a"}}, {}, {{ID: "b"}, {ID: "c"}}}}}},
		Form{Lines: []Line{{Label: "&Name", Items: []Item{Field{ID: "f"}}}}},
	}, Foot: &Foot{Buttons: []Button{{ID: "cancel"}}}}
	for _, id := range []string{"a", "c", "cancel"} {
		if _, ok := s.ButtonOf(id); !ok {
			t.Errorf("no button %s", id)
		}
	}
	if _, ok := s.ButtonOf("hidden"); ok {
		t.Error("a button of a closed fold")
	}
	if _, ok := s.FieldOf("f"); !ok {
		t.Error("no field")
	}
	if _, ok := BlockOf[Table](s, "t"); !ok {
		t.Error("no table")
	}
}
