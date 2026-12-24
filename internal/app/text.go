package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Numbers, sizes and times as DeskSafe writes them, the same as in RestoreSafe.

// size is "820 B", "1.2 MB", "19 MB": binary units, one decimal below 10.
func size(bytes int64) string {
	if bytes < 1024 {
		return strconv.FormatInt(max(bytes, 0), 10) + " B"
	}
	v, unit := float64(bytes)/1024, 0
	for v >= 1024 && unit < 3 {
		v, unit = v/1024, unit+1
	}
	decimals := 0
	if v < 9.95 {
		decimals = 1
	}
	return strconv.FormatFloat(v, 'f', decimals, 64) + " " + []string{"KB", "MB", "GB", "TB"}[unit]
}

// count is "1,240".
func count(n int) string {
	s := strconv.Itoa(max(n, 0))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// plural is "1 page" or "12 pages".
func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return count(n) + " " + unit + "s"
}

// duration is "0.1 s" or "2 min 5 s".
func duration(d time.Duration) string {
	if d < time.Minute {
		return strconv.FormatFloat(d.Seconds(), 'f', 1, 64) + " s"
	}
	s := int(math.Round(d.Seconds()))
	return fmt.Sprintf("%d min %d s", s/60, s%60)
}

// clock is "12 s", "4 min 21 s", "2 h 5 min": whole seconds, for long runs.
func clock(d time.Duration) string {
	s := int(math.Round(d.Seconds()))
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	}
	return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
}

// change is "−98.8 %", "+0.1 %" or "0.0 %", with a real minus sign.
func change(before, after int64) string {
	if before <= 0 {
		return "0.0 %"
	}
	p := 100 * float64(after-before) / float64(before)
	switch {
	case p <= -0.05:
		return fmt.Sprintf("−%.1f %%", -p)
	case p >= 0.05:
		return fmt.Sprintf("+%.1f %%", p)
	}
	return "0.0 %"
}

// short is the first sentence of an error for the result line: with a capital and a full stop, and not too long.
func short(message string) string {
	s, _, _ := strings.Cut(message, "\n")
	if s = strings.TrimSpace(s); s == "" {
		return ""
	}
	if r := []rune(s); len(r) > 120 {
		s = string(r[:119]) + "…"
	}
	first, n := utf8.DecodeRuneInString(s)
	s = strings.ToUpper(string(first)) + s[n:]
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "…") {
		return s
	}
	return s + "."
}

// and is "a, b and c".
func and(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

// join puts the parts that aren't empty together.
func join(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// when is yes if cond, else "".
func when(cond bool, yes string) string {
	if cond {
		return yes
	}
	return ""
}

// day is "12 Oct 2026".
func day(t time.Time) string { return t.Format("2 Jan 2006") }

func lines(l []string) string { return strings.Join(l, "\n") }

func pageKey(id string, page int) string { return id + "/" + strconv.Itoa(page) }
