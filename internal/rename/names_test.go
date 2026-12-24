package rename

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func item(name string, more ...func(*Listed)) Listed {
	l := Listed{Entry: Entry{Path: filepath.Join("x", name), Created: time.Unix(0, 0)}, Seed: 1}
	for _, f := range more {
		f(&l)
	}
	return l
}

func folder(l *Listed) { l.Dir = true }
func inner(l *Listed)  { l.Inner = true }

func with(change func(*Options)) Options {
	o := DefaultOptions
	change(&o)
	return o
}

func check(t *testing.T, what string, items []Listed, o Options, want ...string) {
	t.Helper()
	names, err := Plan(items, o)
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	var got []string
	for _, n := range names {
		got = append(got, n.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

func TestSplit(t *testing.T) { // RN-3
	for _, c := range []struct {
		name      string
		dir       bool
		stem, ext string
		has       bool
	}{{"a.b.txt", false, "a.b", "txt", true}, {".gitignore", false, ".gitignore", "", false}, {"README", false, "README", "", false}, {"v1.2", true, "v1.2", "", false}} {
		if s, e, h := Split(c.name, c.dir); s != c.stem || e != c.ext || h != c.has {
			t.Errorf("%s: %q %q %t", c.name, s, e, h)
		}
	}
}

func TestPlainSearch(t *testing.T) { // RN-3, RN-4
	items := []Listed{item("Foo foo.foo"), item("foo.d", folder), item("bar.txt")}
	foo := func(change func(*Options)) Options {
		return with(func(o *Options) { o.Search, o.Replace = "foo", "x"; change(o) })
	}
	check(t, "all", items, foo(func(*Options) {}), "x x.foo", "x.d", "bar.txt")
	check(t, "first", items, foo(func(o *Options) { o.MatchAll = false }), "x foo.foo", "x.d", "bar.txt")
	check(t, "case", items, foo(func(o *Options) { o.CaseSensitive = true }), "Foo x.foo", "x.d", "bar.txt")
	check(t, "extension", items, foo(func(o *Options) { o.ApplyTo = ToExt }), "Foo foo.x", "foo.d", "bar.txt")
	check(t, "both", items, with(func(o *Options) { o.Search, o.Replace, o.ApplyTo = "o", "0", ToBoth }), "F00 f00.f00", "f00.d", "bar.txt")
	check(t, "the dot is a dot", items, with(func(o *Options) { o.Search, o.Replace = "a.t", "-" }), "Foo foo.foo", "foo.d", "bar.txt")
	check(t, "$1 isn't a group", items[2:], with(func(o *Options) { o.Search, o.Replace = "bar", "$1$&" }), "$1$&.txt")
}

func TestInclude(t *testing.T) { // RN-2
	items := []Listed{item("a1"), item("a2", folder), item("a3", inner)}
	ab := func(change func(*Options)) Options {
		return with(func(o *Options) { o.Search, o.Replace = "a", "b"; change(o) })
	}
	check(t, "all", items, ab(func(*Options) {}), "b1", "b2", "b3")
	check(t, "no files", items, ab(func(o *Options) { o.Files = false }), "a1", "b2", "a3")
	check(t, "no folders", items, ab(func(o *Options) { o.Folders = false }), "b1", "a2", "b3")
	check(t, "not inside", items, ab(func(o *Options) { o.Inner = false }), "b1", "b2", "a3")
}

func TestExpressions(t *testing.T) { // RN-4, RN-5
	items := []Listed{item("IMG_2024_0001.jpg"), item("img_7.JPG")}
	re := func(search, replace string, first bool) Options {
		return with(func(o *Options) { o.Regex, o.Search, o.Replace, o.MatchAll = true, search, replace, !first })
	}
	check(t, "groups", items, re(`^img_(\d+)_(\d+)$`, "$2-$1", false), "0001-2024.jpg", "img_7.JPG")
	check(t, "named", items, re(`(?<n>\d+)$`, "[$<n>]", false), "IMG_2024_[0001].jpg", "img_[7].JPG")
	check(t, "lookbehind", items, re(`(?<=_)\d`, "#", true), "IMG_#024_0001.jpg", "img_#.JPG")
	check(t, "empty match", items, re("^", "x_$&", false), "x_IMG_2024_0001.jpg", "x_img_7.JPG")
	check(t, "missing group", []Listed{item("a.txt")}, re("a", "$$1 $9", false), "$1 $9.txt")
	check(t, "group 1 and a 2", []Listed{item("ab.txt")}, re("(a)b", "$12", false), "a2.txt")
	for _, bad := range []string{"(", "(a+)+$"} {
		names, err := Plan([]Listed{item(strings.Repeat("a", 60) + "b.txt")}, re(bad, "x", false))
		if err == nil || names[0].Changed {
			t.Errorf("%s: %v %+v", bad, err, names)
		}
	}
}

func TestDates(t *testing.T) { // RN-5
	l := item("x.jpg", func(l *Listed) {
		l.Created = time.Date(2024, 3, 5, 7, 8, 9, 45e6, time.Local) // a Tuesday
		l.Modified = time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	})
	x := func(replace, from string) Options {
		return with(func(o *Options) { o.Search, o.Replace, o.DateFrom = "x", replace, from })
	}
	check(t, "all", []Listed{l}, x("$YYYY-$MM-$DD $hh.$mm.$ss.$fff $YY $MMMM $MMM $M $DDDD $DDD $D $h $m $s", Created),
		"2024-03-05 07.08.09.045 24 March Mar 3 Tuesday Tue 5 7 8 9.jpg")
	check(t, "modified", []Listed{l}, x("$YYYY", Modified), "2020.jpg")
	check(t, "plain", []Listed{l}, x("$$YYYY $Q", Created), "$YYYY $Q.jpg")
}

func TestCounters(t *testing.T) { // RN-5
	items := []Listed{item("a.jpg"), item("skip.txt"), item("b.jpg"), item("c.jpg")}
	n := func(search, replace string, on bool) Options {
		return with(func(o *Options) { o.Regex, o.Search, o.Replace, o.Enumerate = true, search, replace, on })
	}
	check(t, "simple", items, n(".+", "p${}", true), "p0.jpg", "p1.txt", "p2.jpg", "p3.jpg")
	check(t, "only what matches", items, n("^[abc]$", "p${start=1,padding=3}", true), "p001.jpg", "skip.txt", "p002.jpg", "p003.jpg")
	check(t, "down", items[:3], n(".+", "${start=10, increment=-5}", true), "10.jpg", "5.txt", "0.jpg")
	check(t, "not valid", items[:1], n(".+", "${start=x}", true), "${start=x}.jpg")
	check(t, "off", items[:1], n(".+", "${}", false), "${}.jpg")
	check(t, "no end", items[:1], n(".+", "${", true), "${.jpg")
}

func TestRandom(t *testing.T) { // RN-5
	items := []Listed{item("a", func(l *Listed) { l.Seed = 7 }), item("b", func(l *Listed) { l.Seed = 8 })}
	const all = "${rstringalnum=8}-${rstringdigit=4}-${rstringalpha=3}-${uuid}"
	o := with(func(o *Options) { o.Regex, o.Search, o.Replace, o.Random = true, ".+", all, true })
	one, _ := Plan(items, o)
	two, _ := Plan(items, o)
	if !slices.Equal(one, two) || one[0].Name == one[1].Name {
		t.Errorf("%v %v", one, two)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9]{8}-\d{4}-[A-Za-z]{3}-[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(one[0].Name) {
		t.Errorf("%q", one[0].Name)
	}
	o.Random = false
	check(t, "off", items, o, all, all)
}

func TestCapitalize(t *testing.T) { // RN-6
	for _, c := range [][3]string{{"the lord OF the rings", Title, "The Lord of the Rings"}, {"o'neil and mcDONALD", Words, "O'neil And Mcdonald"},
		{"ÄbC", Lower, "äbc"}, {"äbc straße", Upper, "ÄBC STRASSE"}, {"aB", AsIs, "aB"}} {
		if got := Capitalize(c[0], c[1]); got != c[2] {
			t.Errorf("%s %s: %q", c[0], c[1], got)
		}
	}
	items := []Listed{item("My File.PDF"), item("Some Dir", folder)}
	check(t, "without a search", items, with(func(o *Options) { o.Capitalization = Lower }), "my file.PDF", "some dir")
	check(t, "extension", items[:1], with(func(o *Options) { o.Capitalization, o.ApplyTo = Lower, ToExt }), "My File.pdf")
	check(t, "only what matches", []Listed{item("a b"), item("c d")}, with(func(o *Options) { o.Search, o.Replace, o.Capitalization = "a", "a", Upper }), "A B", "c d")
}

func TestProblems(t *testing.T) { // RN-7
	items := []Listed{item("a1.txt"), item("a2.txt"), item("B.txt"), item("a3.txt", func(l *Listed) { l.Path = filepath.Join("other", "a3.txt") })}
	names, _ := Plan(items, with(func(o *Options) { o.Regex, o.Search, o.Replace = true, `^a\d$`, "b" }))
	for i, want := range []bool{true, true, false, false} {
		if (names[i].Problem != "") != want {
			t.Errorf("%d: %+v", i, names[i])
		}
	}
	names, _ = Plan(items[:1], with(func(o *Options) { o.Search, o.Replace, o.CaseSensitive = "a", "A", true }))
	if names[0].Name != "A1.txt" || names[0].Problem != "" {
		t.Errorf("only the case: %+v", names[0])
	}
	names, _ = Plan([]Listed{item("a.txt"), item("a", folder)}, with(func(o *Options) { o.Search = "a" }))
	if names[0].Problem != "" || names[0].Name != ".txt" || names[1].Problem == "" {
		t.Errorf("empty: %+v", names)
	}
}

func BenchmarkPlan(b *testing.B) {
	items := make([]Listed, MaxItems)
	for i := range items {
		items[i] = item("Holiday picture number one of the year.jpg")
	}
	o := with(func(o *Options) { o.Regex, o.Search, o.Replace, o.Enumerate = true, `(\w+) (\w+)$`, "$2 $1 ${}", true })
	for b.Loop() {
		if _, err := Plan(items, o); err != nil {
			b.Fatal(err)
		}
	}
}
