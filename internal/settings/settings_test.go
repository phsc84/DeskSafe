package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "DeskSafe", "settings.json") // folder doesn't exist yet
	if s := Load(path); s.Window != nil {
		t.Errorf("missing file: got %+v", s.Window)
	}
	want := Window{X: -1200, Y: 40, Width: 1100, Height: 800, Maximized: true}
	if err := Save(path, Settings{Window: &want}); err != nil {
		t.Fatal(err)
	}
	if got := Load(path).Window; got == nil || *got != want {
		t.Errorf("round trip: got %+v, want %+v", got, want)
	}
}

func TestMergeIgnoresRounding(t *testing.T) {
	old := Window{X: 200, Y: 133, Width: 934, Height: 601}
	if got := old.Merge(Window{X: 200, Y: 133, Width: 934, Height: 602, Maximized: true}); got != (Window{200, 133, 934, 601, true}) {
		t.Errorf("rounding: got %+v", got)
	}
	moved := Window{X: 400, Y: 133, Width: 934, Height: 601}
	if got := old.Merge(moved); got != moved {
		t.Errorf("moved: got %+v", got)
	}
}

func TestLoadRejectsBadContent(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"broken": `{"window": {"x": 1`,
		"tiny":   `{"window": {"x": 0, "y": 0, "width": 10, "height": 10}}`,
		"far":    `{"window": {"x": 9999999, "y": 0, "width": 800, "height": 600}}`,
	} {
		path := filepath.Join(dir, name+".json")
		os.WriteFile(path, []byte(content), 0o644)
		if s := Load(path); s.Window != nil {
			t.Errorf("%s: got %+v, want no window", name, s.Window)
		}
	}
}

// Two instances: one saves the Tag options, the other its window.
func TestUpdateKeepsOthersChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	tags, win := AudioTags{ID3v2Version: 3}, Window{X: 1, Y: 2, Width: 900, Height: 700}
	if err := Update(path, func(s *Settings) bool { s.AudioTags = &tags; return true }); err != nil {
		t.Fatal(err)
	}
	if err := Update(path, func(s *Settings) bool { s.Window = &win; return true }); err != nil {
		t.Fatal(err)
	}
	if err := Update(path, func(s *Settings) bool { s.AudioTags = nil; return false }); err != nil {
		t.Fatal(err)
	}
	if s := Load(path); s.AudioTags == nil || *s.AudioTags != tags || s.Window == nil || *s.Window != win {
		t.Errorf("%+v", s)
	}
}
