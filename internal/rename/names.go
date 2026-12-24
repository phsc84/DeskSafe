package rename

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/phsc84/desksafe/internal/rename/regex"
)

// The new names of the Rename page (docs/SPEC-gui.md RN-2 to RN-7).

// What Options.ApplyTo, Capitalization and DateFrom can be.
const (
	ToName = "name"
	ToExt  = "ext"
	ToBoth = "both"

	AsIs  = "none"
	Lower = "lower"
	Upper = "upper"
	Title = "title"
	Words = "words"

	Created  = "created"
	Modified = "modified"
)

// Options say how the new names are made.
type Options struct {
	Search, Replace                string
	Regex, MatchAll, CaseSensitive bool
	Enumerate, Random              bool
	ApplyTo                        string // RN-3
	Capitalization                 string // RN-6
	DateFrom                       string // RN-5
	Files, Folders, Inner          bool   // which items are renamed (RN-2)
}

// DefaultOptions are the options at the start.
var DefaultOptions = Options{MatchAll: true, ApplyTo: ToName, Capitalization: AsIs, DateFrom: Created, Files: true, Folders: true, Inner: true}

// Listed is an item as the preview needs it.
type Listed struct {
	Entry
	Inner bool   // found inside a folder that was added
	Seed  uint32 // of its random values, which stay the same while it is listed
}

// NewName is what an item would be called.
type NewName struct {
	Name    string
	Changed bool
	Problem string // why it can't be called that (RN-7)
}

// Split parts a name into its name and extension; has is false for folders and names without a dot after
// the first character (RN-3).
func Split(name string, dir bool) (stem, ext string, has bool) {
	i := strings.LastIndexByte(name, '.')
	if dir || i <= 0 {
		return name, "", false
	}
	return name[:i], name[i+1:], true
}

// --- Replace with: variables (RN-5) ------------------------------------------------

// date variables, the longest first, so that $MMMM wins over $MM.
var dates = []struct {
	name   string
	format func(time.Time) string
}{
	{"YYYY", layout("2006")}, {"YY", layout("06")},
	{"MMMM", layout("January")}, {"MMM", layout("Jan")}, {"MM", layout("01")}, {"M", layout("1")},
	{"DDDD", layout("Monday")}, {"DDD", layout("Mon")}, {"DD", layout("02")}, {"D", layout("2")},
	{"hh", layout("15")}, {"h", func(t time.Time) string { return strconv.Itoa(t.Hour()) }},
	{"mm", layout("04")}, {"m", layout("4")}, {"ss", layout("05")}, {"s", layout("5")},
	{"fff", func(t time.Time) string { return fmt.Sprintf("%03d", t.Nanosecond()/1e6) }},
}

func layout(l string) func(time.Time) string {
	return func(t time.Time) string { return t.Format(l) }
}

// match is what the variables of one match can use.
type match struct {
	text  []rune
	loc   []int
	names map[string]int
	date  time.Time
	k     int // of the counter
	rand  func() float64
}

func (m *match) group(n int) string {
	if 2*n+1 >= len(m.loc) || m.loc[2*n] < 0 {
		return ""
	}
	return string(m.text[m.loc[2*n]:m.loc[2*n+1]])
}

// part writes a piece of "Replace with" for a match.
type part func(b *strings.Builder, m *match)

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var (
	randomRE  = regexp.MustCompile(`^(rstringalnum|rstringalpha|rstringdigit)=(\d{1,3})$`)
	counterRE = regexp.MustCompile(`^(start|increment|padding)=(-?\d{1,9})$`)
	randomSet = map[string]string{"rstringalnum": letters + "0123456789", "rstringalpha": letters, "rstringdigit": "0123456789"}
)

// curly reads what stands in ${ }: a counter, a random value, or nil for plain text.
func curly(body string, o *Options) part {
	b := strings.Join(strings.Fields(body), "")
	if o.Random {
		if b == "uuid" {
			return func(b *strings.Builder, m *match) { b.WriteString(uuid(m.rand)) }
		}
		if x := randomRE.FindStringSubmatch(b); x != nil {
			chars := randomSet[x[1]]
			n, _ := strconv.Atoi(x[2])
			n = min(n, MaxName)
			return func(b *strings.Builder, m *match) {
				for range n {
					b.WriteByte(chars[int(m.rand()*float64(len(chars)))])
				}
			}
		}
	}
	if !o.Enumerate {
		return nil
	}
	set := map[string]int{"start": 0, "increment": 1, "padding": 0}
	if b != "" {
		for _, s := range strings.Split(b, ",") {
			x := counterRE.FindStringSubmatch(s)
			if x == nil {
				return nil
			}
			set[x[1]], _ = strconv.Atoi(x[2])
		}
	}
	width := max(0, min(set["padding"], 32))
	return func(b *strings.Builder, m *match) {
		v := set["start"] + m.k*set["increment"]
		if v < 0 {
			b.WriteByte('-')
			v = -v
		}
		fmt.Fprintf(b, "%0*d", width, v)
	}
}

// template reads "Replace with". groups is the number of groups of the expression, 0 for plain text.
func template(s string, o *Options, groups int) []part {
	var parts []part
	text := ""
	flush := func() {
		if t := text; t != "" {
			parts = append(parts, func(b *strings.Builder, _ *match) { b.WriteString(t) })
			text = ""
		}
	}
	add := func(p part) { flush(); parts = append(parts, p) }
scan:
	for s != "" {
		if s[0] != '$' {
			n := strings.IndexByte(s, '$')
			if n < 0 {
				n = len(s)
			}
			text, s = text+s[:n], s[n:]
			continue
		}
		rest := s[1:]
		switch {
		case strings.HasPrefix(rest, "$"):
			text, s = text+"$", rest[1:]
			continue
		case o.Regex && strings.HasPrefix(rest, "&"):
			add(func(b *strings.Builder, m *match) { b.WriteString(m.group(0)) })
			s = rest[1:]
			continue
		case o.Regex && rest != "" && rest[0] >= '0' && rest[0] <= '9':
			// $12 is group 12 if there is one, else group 1 followed by "2", as in JavaScript.
			digits := rest[:1]
			if len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9' {
				if n, _ := strconv.Atoi(rest[:2]); n <= groups {
					digits = rest[:2]
				}
			}
			if n, _ := strconv.Atoi(digits); n >= 1 && n <= groups {
				add(func(b *strings.Builder, m *match) { b.WriteString(m.group(n)) })
				s = rest[len(digits):]
				continue
			}
		case o.Regex && strings.HasPrefix(rest, "<"):
			if end := strings.IndexByte(rest, '>'); end > 1 {
				name := rest[1:end]
				add(func(b *strings.Builder, m *match) {
					if g, ok := m.names[name]; ok {
						b.WriteString(m.group(g))
					}
				})
				s = rest[end+1:]
				continue
			}
		case strings.HasPrefix(rest, "{"):
			if end := strings.IndexByte(rest, '}'); end > 0 {
				if p := curly(rest[1:end], o); p != nil {
					add(p)
					s = rest[end+1:]
					continue
				}
			}
		}
		for _, d := range dates {
			if strings.HasPrefix(rest, d.name) {
				add(func(b *strings.Builder, m *match) { b.WriteString(d.format(m.date)) })
				s = rest[len(d.name):]
				continue scan
			}
		}
		text, s = text+"$", rest
	}
	flush()
	return parts
}

// random returns numbers from 0 to 1 that only depend on the seed (mulberry32).
func random(seed uint32) func() float64 {
	a := seed
	return func() float64 {
		a += 0x6D2B79F5
		t := a
		t = (t ^ t>>15) * (t | 1)
		t ^= t + (t^t>>7)*(t|61)
		return float64(t^t>>14) / 4294967296
	}
}

func uuid(rand func() float64) string {
	var b [16]byte
	for i := range b {
		b[i] = byte(rand() * 256)
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// --- Capitalization (RN-6) -----------------------------------------------------------

var minor = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an and as at but by for from in into nor of on or over per the to up via vs with yet") {
		minor[w] = true
	}
}

var wordRE = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’]\p{L}+)*`)

func toUpper(s string) string { return strings.ReplaceAll(strings.ToUpper(s), "ß", "SS") }

func firstUpper(w string) string {
	r := []rune(w)
	return string(unicode.ToUpper(r[0])) + strings.ToLower(string(r[1:]))
}

// Capitalize changes the upper and lower case of s.
func Capitalize(s, mode string) string {
	switch mode {
	case Lower:
		return strings.ToLower(s)
	case Upper:
		return toUpper(s)
	case Words:
		return wordRE.ReplaceAllStringFunc(s, firstUpper)
	case Title:
		first := true
		return wordRE.ReplaceAllStringFunc(s, func(w string) string {
			low := strings.ToLower(w)
			if !first && minor[low] {
				return low
			}
			first = false
			return firstUpper(w)
		})
	}
	return s
}

// --- the plan ----------------------------------------------------------------------------

// replacer replaces the matches in a text.
type replacer struct {
	re    *regex.Regexp // nil for an empty search
	src   string
	parts []part
	all   bool
}

func newReplacer(o *Options) (r replacer, err error) {
	if o.Search == "" {
		return r, nil
	}
	src := o.Search
	if !o.Regex {
		src = regexp.MustCompile(`[.*+?^${}()|\[\]\\]`).ReplaceAllString(src, `\$0`)
	}
	if r.re, err = regex.Compile(src, !o.CaseSensitive); err != nil {
		return r, err
	}
	r.src = src
	groups := 0
	if o.Regex {
		groups = r.re.Groups
	}
	r.parts, r.all = template(o.Replace, o, groups), o.MatchAll
	return r, nil
}

// find returns the matches in each text, with all CPUs, as complicated expressions take their time.
func (r *replacer) find(texts [][]rune, fold bool) ([][][]int, error) {
	found := make([][][]int, len(texts))
	workers := min(runtime.NumCPU(), len(texts)/200+1)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			re, err := regex.Compile(r.src, fold)
			for i := w; i < len(texts) && err == nil; i += workers {
				for at := 0; at <= len(texts[i]); {
					var loc []int
					if loc, err = re.Find(texts[i], at); loc == nil {
						break
					}
					found[i] = append(found[i], loc)
					if at = loc[1]; loc[0] == loc[1] {
						at++
					}
					if !r.all {
						break
					}
				}
			}
			errs[w] = err
		})
	}
	wg.Wait()
	return found, errors.Join(errs...)
}

// replace returns the text with its matches replaced.
func (r *replacer) replace(m match, found [][]int) string {
	m.names = r.re.Names
	var b strings.Builder
	last := 0
	for _, loc := range found {
		b.WriteString(string(m.text[last:loc[0]]))
		m.loc = loc
		for _, p := range r.parts {
			p(&b, &m)
		}
		last = loc[1]
	}
	b.WriteString(string(m.text[last:]))
	return b.String()
}

// Plan works out the new name of every item (RN-2 to RN-7). An error is about the search (RN-4).
func Plan(items []Listed, o Options) (names []NewName, err error) {
	names = make([]NewName, len(items))
	for i, it := range items {
		names[i].Name = filepath.Base(it.Path)
	}
	r, err := newReplacer(&o)
	if err != nil {
		return names, err
	}
	// skipped items keep their names; the part of the others is what is searched.
	skipped := func(it *Listed, has bool) bool {
		return it.Dir && !o.Folders || !it.Dir && !o.Files || it.Inner && !o.Inner || o.ApplyTo == ToExt && !has
	}
	piece := func(old, stem, ext string) string {
		switch o.ApplyTo {
		case ToName:
			return stem
		case ToExt:
			return ext
		}
		return old
	}
	texts := make([][]rune, len(items))
	var found [][][]int
	if r.re != nil {
		var which []int
		var search [][]rune
		for i := range items {
			stem, ext, has := Split(names[i].Name, items[i].Dir)
			if !skipped(&items[i], has) {
				texts[i] = []rune(piece(names[i].Name, stem, ext))
				which, search = append(which, i), append(search, texts[i])
			}
		}
		locs, err := r.find(search, !o.CaseSensitive)
		if err != nil {
			return names, regex.ErrTooSlow
		}
		found = make([][][]int, len(items))
		for n, i := range which {
			found[i] = locs[n]
		}
	}
	k := 0 // the counter: items so far that match
	fresh := make([]NewName, len(items))
	for i, it := range items {
		old := names[i].Name
		fresh[i].Name = old
		stem, ext, has := Split(old, it.Dir)
		if skipped(&it, has) {
			continue
		}
		s := piece(old, stem, ext)
		if r.re != nil {
			if len(found[i]) == 0 {
				continue
			}
			m := match{text: texts[i], k: k, rand: random(it.Seed), date: it.Created}
			if o.DateFrom == Modified || m.date.IsZero() {
				m.date = it.Modified
			}
			s = r.replace(m, found[i])
			k++
		}
		s = Capitalize(s, o.Capitalization)
		name := s
		switch {
		case o.ApplyTo == ToName && has:
			name = s + "." + ext
		case o.ApplyTo == ToExt && s == "":
			name = stem
		case o.ApplyTo == ToExt:
			name = stem + "." + s
		}
		if name == old {
			continue
		}
		fresh[i] = NewName{Name: name, Changed: true}
		if err := ValidName(name); err != nil {
			fresh[i].Problem = err.Error()
		}
	}
	// The same name twice in one folder is a problem of the items that change (RN-7).
	same := map[string]int{}
	place := func(i int) string { return strings.ToLower(filepath.Dir(items[i].Path) + "\\" + fresh[i].Name) }
	for i := range fresh {
		same[place(i)]++
	}
	for i := range fresh {
		if f := &fresh[i]; f.Changed && f.Problem == "" && same[place(i)] > 1 {
			f.Problem = "Another item in this folder has or gets the same name."
		}
	}
	return fresh, nil
}

// NewSeed makes the seed of an item from a random number from 0 to 1.
func NewSeed(r float64) uint32 { return uint32(r * math.MaxUint32) }
