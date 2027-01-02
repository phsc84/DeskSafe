package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/phsc84/desksafe/internal/app"
	"github.com/phsc84/desksafe/internal/gui"
	"github.com/phsc84/desksafe/internal/settings"
)

// TestRemember: what was chosen in one run of DeskSafe is there in the next, and one thing that is saved leaves the
// others alone (AR-7 to AR-9).
func TestRemember(t *testing.T) {
	path := filepath.Join(t.TempDir(), "DeskSafe", "settings.json")
	var env app.Env
	var opt gui.Options
	remember(path, &env, &opt)
	if env.Options != nil || env.AudioTags != nil || opt.Place != nil {
		t.Errorf("a first start remembers something: %+v, %+v", env, opt)
	}
	place := gui.Place{X: 10, Y: 20, Width: 900, Height: 700, Maximized: true}
	compress, tags := map[string]string{"level": "medium"}, settings.AudioTags{ID3v2Version: 4, Padding: 2048}
	env.SaveOptions("compress", compress)
	opt.SavePlace(place)
	env.SaveAudioTags(tags)
	env.SaveOptions("convert", map[string]string{"format": "png"})

	env, opt = app.Env{}, gui.Options{}
	remember(path, &env, &opt)
	if !reflect.DeepEqual(env.Options["compress"], compress) || env.Options["convert"]["format"] != "png" {
		t.Errorf("options %v", env.Options)
	}
	if env.AudioTags == nil || *env.AudioTags != tags {
		t.Errorf("tags %+v", env.AudioTags)
	}
	if opt.Place == nil || *opt.Place != place {
		t.Errorf("place %+v", opt.Place)
	}
}
