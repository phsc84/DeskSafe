package regex

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

// all returns the matches as "whole|group 1|group 2…", "-" for a group that took no part.
func all(t *testing.T, re *Regexp, text string) string {
	t.Helper()
	s := []rune(text)
	var out []string
	for i := 0; i <= len(s); {
		loc, err := re.Find(s, i)
		if err != nil {
			t.Fatal(err)
		}
		if loc == nil {
			break
		}
		var parts []string
		for g := 0; g < len(loc); g += 2 {
			if loc[g] < 0 {
				parts = append(parts, "-")
			} else {
				parts = append(parts, string(s[loc[g]:loc[g+1]]))
			}
		}
		out = append(out, strings.Join(parts, "|"))
		if i = loc[1]; loc[1] == loc[0] {
			i++
		}
	}
	return strings.Join(out, " ")
}

// The expected values are what JavaScript finds.
func TestFind(t *testing.T) {
	for _, c := range []struct{ re, text, want string }{
		{`a`, "banana", "a a a"}, {`.`, "ä€😀", "ä € 😀"}, {`a|an|nan`, "banana", "a nan a"}, {`an|a`, "banana", "an an a"},
		{`a*`, "baac", " aa  "}, {`a+?`, "aaa", "a a a"}, {`a{2}`, "aaaaa", "aa aa"}, {`a{2,}`, "aaaaa", "aaaaa"}, {`a{1,2}?`, "aaa", "a a a"},
		{`a{,2}`, "a{,2}", "a{,2}"}, {`x{`, "x{", "x{"}, {`a{0}b`, "ab", "b"},
		{`^a|b$`, "aab", "a b"}, {`\bfoo\b`, "foo food foo", "foo foo"}, {`\Boo`, "foo oo", "oo"},
		{`(\d+)-(\d+)`, "10-20 3-4", "10-20|10|20 3-4|3|4"}, {`(a)|(b)`, "ab", "a|a|- b|-|b"},
		{`(?:(a)|b)*`, "ab", "ab|- |-"}, {`(z)((a+)?(b+)?(c))*`, "zaacbbbcac", "zaacbbbcac|z|ac|a|-|c"},
		{`(a*)*`, "b", "|- |-"}, {`(?:a*?)*b`, "aab", "aab"}, {`(a*)+`, "b", "| |"},
		{`(\w)\1`, "aabbc", "aa|a bb|b"}, {`\1(a)`, "aa", "a|a a|a"}, {`(?<y>\d{4})-\k<y>`, "2024-2024", "2024-2024|2024"},
		{`a(?=b)`, "abac", "a"}, {`a(?!b)`, "abac", "a"}, {`(?=(a+))a*b\1`, "baaabac", "aba|a"}, {`(?=(a+))`, "ba", "|a"},
		{`(.*?)a(?!(a+)b\2c)\2(.*)`, "baaabaac", "baaabaac|ba|-|abaac"}, // from the standard's text
		{`(?<=_)\d`, "a_1 2_3", "1 3"}, {`(?<!_)\d`, "a_1 2_3", "2"}, {`(?<=\$)\d+(\.\d*)?`, "$10.53", "10.53|.53"},
		{`(?<=(\d+)(\d+))$`, "1053", "|1|053"}, {`(?<=\1(.))x`, "aax", "x|a"}, {`(?<=a|bc)d`, "ad bcd cd", "d d"},
		{`[a-c]+`, "xabcd", "abc"}, {`[^a-c]+`, "abxyc", "xy"}, {`[]`, "a", ""}, {`[^]`, "a\n", "a \n"}, {`[\d-x]+`, "a1-x", "1-x"},
		{`[\]\-a]+`, "a-]b", "a-]"}, {`[\w.]+`, "a.b c", "a.b c"}, {`[a-]+`, "a-b", "a-"}, {`]`, "a]", "]"}, {`}`, "}", "}"},
		{`\.\*\$`, ".*$", ".*$"}, {`\u00e4\x41`, "äA", "äA"}, {`\q\-\/`, "q-/", "q-/"}, {`\k<n>`, "k<n>", "k<n>"},
		{`\101\8`, "A8", "A8"}, {`\s`, "a\u00a0b\u3000", "\u00a0 \u3000"}, {`(?:)`, "ab", "  "}, {``, "a", " "}, {`(?=a)*b`, "b", "b"},
	} {
		re, err := Compile(c.re, false)
		if err != nil {
			t.Errorf("%s: %v", c.re, err)
			continue
		}
		if got := all(t, re, c.text); got != c.want {
			t.Errorf("%s in %q: %q, want %q", c.re, c.text, got, c.want)
		}
	}
}

func TestFold(t *testing.T) {
	for _, c := range []struct{ re, text, want string }{
		{`img_\d`, "IMG_1", "IMG_1"}, {`ä`, "Ä", "Ä"}, {`[a-z]+`, "ABC", "ABC"}, {`[^a]+`, "AbA", "b"}, {`(a)\1`, "aA", "aA|a"},
		{`k`, "\u212a", ""}, {`[^x]`, "X", ""}, {`σ`, "ς", "ς"}, {`\W`, "K", ""},
	} {
		re, err := Compile(c.re, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := all(t, re, c.text); got != c.want {
			t.Errorf("%s in %q: %q, want %q", c.re, c.text, got, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, bad := range []string{`(`, `a)`, `[a`, `*`, `a**`, `+a`, `a{2,1}`, `[b-a]`, `\`, `(?a)`, `(?<1>a)`, `(?<a>x)(?<a>y)`, `(?<a>x)\k<b>`, `(?<a>x)\k`, `{1}`, `^*`, `(?<=a)*`, `[\`} {
		if _, err := Compile(bad, false); err == nil {
			t.Errorf("%s: no error", bad)
		} else if !strings.HasSuffix(err.Error(), ".") && !strings.HasSuffix(err.Error(), "(?") && !strings.HasSuffix(err.Error(), "{.") {
			t.Errorf("%s: %q", bad, err)
		}
	}
}

func TestTooSlow(t *testing.T) {
	re, err := Compile(`(a+)+$`, false)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := re.Find([]rune(strings.Repeat("a", 60)+"b"), 0); !errors.Is(err, ErrTooSlow) {
		t.Errorf("%v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("gave up after %v", d)
	}
	if got := all(t, re, "aaa"); got != "aaa|aaa" {
		t.Errorf("afterwards: %q", got)
	}
}

// What Go's package can do, too, has the same result.
func FuzzLikeGo(f *testing.F) {
	for _, s := range []string{"a+b", "(a|b)*c", "[a-c]{1,3}", "x?y", "^a$"} {
		f.Add(s, "aabbcxy")
	}
	plain := regexp.MustCompile(`^[a-cx()|*+?\[\].^$-]{0,12}$`)
	// In JavaScript, [] is a class without characters and [^] one with all; in Go the ] belongs to the class.
	other := regexp.MustCompile(`\[\^?\]`)
	f.Fuzz(func(t *testing.T, src, text string) {
		re, err := Compile(src, false)
		if err != nil || len(text) > 40 {
			return
		}
		loc, err := re.Find([]rune(text), 0)
		if err != nil || !plain.MatchString(src) || other.MatchString(src) || strings.ContainsAny(text, "\r\u2028\u2029") || strings.ToValidUTF8(text, "") != text {
			return
		}
		g, err := regexp.Compile(src)
		if err != nil {
			return
		}
		if want := g.MatchString(text); want != (loc != nil) {
			t.Errorf("%q in %q: %v, Go: %t", src, text, loc, want)
		}
	})
}
