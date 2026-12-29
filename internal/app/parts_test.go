package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/pdf"
)

func TestMoves(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	for _, c := range []struct {
		name    string
		f       func([]int, []int) ([]int, []int)
		sel     []int
		want    []int
		wantSel []int
	}{
		{"up", moveUp[int], []int{2}, []int{1, 3, 2, 4, 5}, []int{1}},
		{"up block", moveUp[int], []int{3, 2}, []int{1, 3, 4, 2, 5}, []int{1, 2}},
		{"up at top", moveUp[int], []int{0, 2}, []int{1, 3, 2, 4, 5}, []int{0, 1}},
		{"down", moveDown[int], []int{2}, []int{1, 2, 4, 3, 5}, []int{3}},
		{"down at bottom", moveDown[int], []int{4}, []int{1, 2, 3, 4, 5}, []int{4}},
		{"down gaps", moveDown[int], []int{1, 3}, []int{1, 3, 2, 5, 4}, []int{2, 4}},
		{"top", moveTop[int], []int{4, 2}, []int{3, 5, 1, 2, 4}, []int{0, 1}},
		{"bottom", moveBottom[int], []int{0, 2}, []int{2, 4, 5, 1, 3}, []int{3, 4}},
		{"bad indices", moveUp[int], []int{-1, 9, 1, 1}, []int{2, 1, 3, 4, 5}, []int{0}},
		{"before 4", func(l, s []int) ([]int, []int) { return moveTo(l, s, 3) }, []int{4, 0}, []int{2, 3, 1, 5, 4}, []int{2, 3}},
	} {
		if got, sel := c.f(items, c.sel); !slices.Equal(got, c.want) || !slices.Equal(sel, c.wantSel) {
			t.Errorf("%s: %v %v, want %v %v", c.name, got, sel, c.want, c.wantSel)
		}
	}
	if !slices.Equal(items, []int{1, 2, 3, 4, 5}) || !slices.Equal(without(items, []int{0, 4, 4}), []int{2, 3, 4}) {
		t.Error("the list itself was changed")
	}
}

func TestMovedMarksAndTurn(t *testing.T) { // PG-2, PE-6
	marks := func(pages ...int) string {
		var l []pdf.PageEdit
		for _, p := range pages {
			l = append(l, pdf.PageEdit{Page: p})
		}
		s := ""
		for _, m := range movedMarks(l) {
			s += map[bool]string{true: "x", false: "-"}[m]
		}
		return s
	}
	if marks(1, 3, 4) != "---" || marks(4, 1, 3) != "xxx" || marks(1, 3, 2) != "-xx" {
		t.Error(marks(1, 3, 4), marks(4, 1, 3), marks(1, 3, 2))
	}
	l := []pdf.PageEdit{{Page: 1}, {Page: 2, Rotate: 270}}
	if a, sel := turn(l, []int{1, 0}, 90); a[0].Rotate != 90 || a[1].Rotate != 0 || !slices.Equal(sel, []int{0, 1}) || l[0].Rotate != 0 {
		t.Error(a, sel, l)
	}
	if a, _ := turn(l, []int{0}, -90); a[0].Rotate != 270 {
		t.Error(a)
	}
}

func TestHistory(t *testing.T) { // UI-10a
	s := func(n int) state[int] { return state[int]{items: []int{n}} }
	var h history[int]
	if h.undo(s(9)).items[0] != 9 {
		t.Error("undo without a past")
	}
	h.push(s(1))
	h.push(s(2)) // now 3
	if h.undo(s(3)).items[0] != 2 || h.undo(s(2)).items[0] != 1 || h.redo(s(1)).items[0] != 2 || len(h.past) != 1 || len(h.future) != 1 {
		t.Error(h)
	}
	if h.push(s(2)); len(h.future) != 0 {
		t.Error("a change ends the redo")
	}
	for i := range 150 {
		h.push(s(i))
	}
	if len(h.past) != 100 || h.past[0].items[0] != 50 {
		t.Error(len(h.past), h.past[0])
	}
}

func TestTexts(t *testing.T) {
	for got, want := range map[string]string{
		size(820): "820 B", size(1258291): "1.2 MB", size(19418000): "19 MB", size(-1): "0 B", size(5 << 50): "5120 TB",
		plural(1, "page"): "1 page", plural(1240, "page"): "1,240 pages", count(1234567): "1,234,567", count(100): "100",
		duration(120 * time.Millisecond): "0.1 s", duration(125 * time.Second): "2 min 5 s", clock(2*time.Hour + 5*time.Minute): "2 h 5 min", clock(72 * time.Second): "1 min 12 s",
		change(1000, 12): "−98.8 %", change(1000, 1001): "+0.1 %", change(0, 5): "0.0 %",
		short("no such file\nmore"): "No such file.", short("éa…"): "Éa…", short(""): "", and([]string{"a", "b", "c"}): "a, b and c", and([]string{"a"}): "a",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if s := short(strings.Repeat("é", 200)); len([]rune(s)) != 120 || !strings.HasSuffix(s, "…") {
		t.Error(s)
	}
}

func TestNatural(t *testing.T) { // SPEC-audio ED-1
	l := []string{"b", "Track 10", "Äpfel", "track 2", "Track 02", "a"}
	slices.SortStableFunc(l, natural)
	if strings.Join(l, "|") != "a|Äpfel|b|Track 02|track 2|Track 10" {
		t.Error(l)
	}
}

func ids(tools []*tool) string {
	var l []string
	for _, t := range tools {
		l = append(l, t.id)
	}
	return strings.Join(l, ",")
}

func TestRegistry(t *testing.T) {
	for query, want := range map[string]string{"": ids(allTools), "shrink": "compress,resize,imgcompress", "DELETE pages": "pages", "Mérge": "merge,passwords", "merge nothing": ""} { // DB-3; "emergency" has "merge" in it
		if got := ids(searchTools(allTools, query)); got != want {
			t.Errorf("search %q: %s", query, got)
		}
	}
	for _, c := range []struct {
		files string
		more  bool
		want  string
	}{ // DB-4, UI-5a
		{"a.PDF", false, "pages,compress,pdfa,rename"}, {"a.pdf", true, "merge,pages,compress,pdfa,rename"}, {"a.pdf b.pdf", false, "merge,compress,pdfa,rename"},
		{"a.pdf b.jpg", false, "rename"}, {"", false, ""},
		{"a.heic", false, "convert,resize,imgcompress,rename"}, {"a.mp3 b.flac", false, "rename,tags,tagclean,replaygain"},
		{"dir/", false, "compress,pdfa,convert,resize,imgcompress,rename,tags,tagclean,replaygain"}, {"export.zip", false, "rename,passwords"},
	} {
		var files []found
		for _, f := range strings.Fields(c.files) {
			files = append(files, found{strings.TrimSuffix(f, "/"), strings.HasSuffix(f, "/")})
		}
		var fit []*tool
		for _, x := range allTools {
			if x.takesAll(files, c.more) {
				fit = append(fit, x)
			}
		}
		if got := ids(fit); got != c.want {
			t.Errorf("tools for %q: %s, want %s", c.files, got, c.want)
		}
	}
	keys := map[rune]bool{}
	for _, x := range allTools { // UI-3
		if x.key != 0 && keys[x.key] {
			t.Errorf("two tools have Alt+%c", x.key)
		}
		keys[x.key] = true
		if x.categoryName() == "" || x.desc == "" || x.glyph == 0 {
			t.Errorf("%s isn't complete", x.id)
		}
	}
}

func TestFolderTexts(t *testing.T) {
	scan := folderrun.Scan{Files: 1204, Folders: 1, Bytes: 1258291, Skipped: map[string]int{"already converted": 3}}
	if got := scanLine(&scan, "convert"); got != "1,204 files in 1 folder · 1.2 MB · 3 already converted" { // FR-4
		t.Error(got)
	}
	if got := scanLine(&folderrun.Scan{Skipped: scan.Skipped, Unreadable: 2}, "convert"); got != "Nothing to convert · 3 already converted · 2 folders can't be read" {
		t.Error(got)
	}
	if got := scanLine(&folderrun.Scan{TooMany: true}, "convert"); !strings.Contains(got, "More than 20,000 files") {
		t.Error(got)
	}
	if l := confirmText(true, &scan); !strings.HasPrefix(l[0], "1,204 originals will be moved to the Recycle Bin") || !strings.Contains(lines(l), "HDR and depth") || permanentText(&scan) != "" { // FR-12
		t.Error(l)
	}
	nas := folderrun.Scan{Files: 1, NoRecycleBin: []folderrun.Drive{{Drive: `\\NAS\Photos`, Files: 1}}}
	if got := permanentText(&nas); !strings.HasPrefix(got, `1 original is on a drive without a Recycle Bin (\\NAS\Photos). It will be deleted permanently`) || strings.Contains(confirmText(false, &nas)[0], "moved to") { // FR-12a
		t.Error(got)
	}
	p := core.Progress{Done: 163, Total: 412, Converted: 158, Skipped: 3, Failed: 2, Recycled: 100, DeletedPermanently: 55, Before: 1258291, After: 820, EtaMs: 110000}
	a, b := progressLines(p, "converted", 72*time.Second, away) // FR-15
	if percent(p) != "39 %" || a != "Converted 158 · Skipped 3 · Failed 2 · Originals deleted 155" || b != "1.2 MB → 820 B · 1 min 12 s elapsed · about 1 min 50 s left" {
		t.Error(percent(p), a, b)
	}
	for _, c := range []struct {
		p    core.Progress
		err  error
		want string
	}{{core.Progress{}, nil, "Done"}, {core.Progress{Kept: 1}, nil, "Done – please check 1 file"}, {core.Progress{Kept: 6}, nil, "Done – please check 6 files"}, {core.Progress{Kept: 6, Failed: 1}, nil, "Done with problems"}, {p, nil, "Done with problems"}, {p, context.Canceled, "Cancelled"}, {p, errors.New("x"), "Failed"}} { // FR-20
		if got := (&folderMode{progress: c.p, err: c.err}).heading(); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	m := &folderMode{work: convertWork, progress: p, took: 261 * time.Second, did: away} // FR-21
	if got := lines(m.totals()); got != "158 converted · 3 skipped · 2 failed · 4 min 21 s\n1.2 MB → 820 B\nOriginals: 100 moved to the Recycle Bin · 55 deleted permanently · 0 kept" {
		t.Error(got)
	}
	l := resultsOf([]folderrun.Row{{Path: "a", Outcome: folderrun.Skipped, Reason: "z"}, {Path: "b", Outcome: folderrun.Converted}, {Path: "c", Outcome: folderrun.Converted, Original: folderrun.Kept, Reason: "y"},
		{Path: "d", Outcome: folderrun.Failed, Reason: "x"}, {Path: "e", Outcome: folderrun.Failed, Reason: "a"}}, "converted") // FR-22
	if l[2].group != "Converted, original kept" { // SF-129
		t.Error(l[2].group)
	}
	got := ""
	for _, x := range l {
		got += x.row.Path
	}
	if got != "edcab" {
		t.Error(got)
	}
}
