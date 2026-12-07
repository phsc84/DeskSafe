package launch

import (
	"image"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/settings"
)

func TestWindowArgs(t *testing.T) {
	// Primary 1920×1040 work area, a second monitor to the left.
	areas := []image.Rectangle{image.Rect(0, 0, 1920, 1040), image.Rect(-1280, 0, 0, 984)}
	cases := []struct {
		name string
		w    *settings.Window
		want []string
	}{
		{"none saved", nil, []string{"--window-size=1000,720"}},
		{"invalid", &settings.Window{Width: 10, Height: 10}, []string{"--window-size=1000,720"}},
		{"primary", &settings.Window{X: 100, Y: 50, Width: 1200, Height: 800},
			[]string{"--window-size=1200,800", "--window-position=100,50"}},
		{"left monitor", &settings.Window{X: -1200, Y: 20, Width: 900, Height: 700},
			[]string{"--window-size=900,700", "--window-position=-1200,20"}},
		{"maximized", &settings.Window{X: -1200, Y: 20, Width: 900, Height: 700, Maximized: true},
			[]string{"--start-maximized"}},
		{"monitor gone", &settings.Window{X: 2500, Y: 50, Width: 1200, Height: 800},
			[]string{"--window-size=1200,800"}},
		{"title bar above the screen", &settings.Window{X: 100, Y: -300, Width: 1200, Height: 800},
			[]string{"--window-size=1200,800"}},
	}
	for _, c := range cases {
		if got := windowArgs(c.w, areas); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
