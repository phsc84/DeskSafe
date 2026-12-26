package third_party

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TP-7: every embedded module is in THIRD_PARTY_LICENSES, and build-app.ps1 puts
// its licence text next to the exe.
func TestModulesHaveLicences(t *testing.T) {
	list, err := os.ReadFile("../THIRD_PARTY_LICENSES")
	if err != nil {
		t.Fatal(err)
	}
	build, err := os.ReadFile("../scripts/build-app.ps1")
	if err != nil {
		t.Fatal(err)
	}
	mods, err := filepath.Glob("*/embed.go")
	if err != nil || len(mods) == 0 {
		t.Fatal("no modules found", err)
	}
	for _, m := range mods {
		dir := filepath.Dir(m)
		if !strings.Contains(string(list), "third_party/"+dir+"/") {
			t.Errorf("%s isn't in THIRD_PARTY_LICENSES", dir)
		}
		if !strings.Contains(string(build), `third_party\`+dir+`\`) {
			t.Errorf("build-app.ps1 doesn't copy the licence of %s", dir)
		}
	}
}
