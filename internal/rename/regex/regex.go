// Package regex matches regular expressions with JavaScript's syntax and meaning (docs/SPEC-gui.md RN-4),
// lookahead, lookbehind and backreferences included, which Go's own package leaves out on purpose: it
// promises a time that grows with the text only. This one tries one way after the other, as browsers do,
// and gives up after a number of steps instead of blocking the window. It is made for file names, not for
// long texts.
package regex

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"unicode"
)

// ErrTooSlow is returned for an expression that has too many ways to match a text.
var ErrTooSlow = errors.New("The expression takes too long to search.") //nolint:staticcheck // shown as it is

const maxSteps = 1_000_000

// Regexp is a compiled expression. It may be used by one goroutine at a time.
type Regexp struct {
	Groups int            // capturing groups
	Names  map[string]int // of named groups

	start next
	end   int
	caps  []int
	steps int
}

// next matches the rest of an expression from place i. What it needs to remember for going back stands in
// variables that are put back when it does not match.
type next func(s []rune, i int) bool

// matcher puts a part of the expression in front of k. It is called once for each part, by Compile, so that
// nothing has to be made while searching.
type matcher func(k next) next

// Find returns the first match at or after place from: the starts and ends of the whole and of each group,
// -1 for groups that took no part, or nil.
func (re *Regexp) Find(s []rune, from int) (loc []int, err error) {
	defer func() {
		if r := recover(); r == ErrTooSlow { //nolint:errorlint // thrown by step
			loc, err = nil, ErrTooSlow
		} else if r != nil {
			panic(r)
		}
	}()
	re.steps = 0
	for i := from; i <= len(s); i++ {
		for k := range re.caps {
			re.caps[k] = -1
		}
		if re.start(s, i) {
			re.caps[0], re.caps[1] = i, re.end
			return slices.Clone(re.caps), nil
		}
	}
	return nil, nil
}

func (re *Regexp) step() {
	if re.steps++; re.steps > maxSteps {
		panic(ErrTooSlow)
	}
}

// --- parsing --------------------------------------------------------------------

type parser struct {
	re    *Regexp
	src   []rune
	pos   int
	group int // the last one opened
	one   set // what the last atom matches, if that is a single character
	fold  bool
	total int  // capturing groups in the whole expression
	named bool // there are named groups, so \k is a reference
	back  bool // inside a lookbehind, which matches from right to left
	refs  []string
}

type syntaxError string

func fail(text string) { panic(syntaxError(text)) }

// Compile reads an expression. fold ignores upper and lower case.
func Compile(src string, fold bool) (re *Regexp, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(syntaxError)
			if !ok {
				panic(r)
			}
			re, err = nil, errors.New(string(e))
		}
	}()
	p := &parser{re: &Regexp{Names: map[string]int{}}, src: []rune(src), fold: fold}
	p.scan()
	m := p.alternatives()
	if p.pos < len(p.src) {
		fail("There is a ) without its (.")
	}
	for _, name := range p.refs {
		if _, ok := p.re.Names[name]; !ok {
			fail("There is no group named " + name + ".")
		}
	}
	p.re.Groups = p.total
	p.re.caps = make([]int, 2*p.total+2)
	p.re.start = m(func(_ []rune, i int) bool { p.re.end = i; return true })
	return p.re, nil
}

// scan counts the groups, which decides what \2 and \k mean.
func (p *parser) scan() {
	class := false
	for i := 0; i < len(p.src); i++ {
		switch c := p.src[i]; {
		case c == '\\':
			i++
		case class:
			class = c != ']'
		case c == '[':
			class = true
		case c == '(':
			if i+1 >= len(p.src) || p.src[i+1] != '?' {
				p.total++
			} else if i+3 < len(p.src) && p.src[i+2] == '<' && p.src[i+3] != '=' && p.src[i+3] != '!' {
				p.total++
				p.named = true
			}
		}
	}
}

func (p *parser) more() bool { return p.pos < len(p.src) }

func (p *parser) eat(s string) bool {
	r := []rune(s)
	if len(p.src)-p.pos < len(r) || !slices.Equal(p.src[p.pos:p.pos+len(r)], r) {
		return false
	}
	p.pos += len(r)
	return true
}

func (p *parser) alternatives() matcher {
	ms := []matcher{p.sequence()}
	for p.eat("|") {
		ms = append(ms, p.sequence())
	}
	if len(ms) == 1 {
		return ms[0]
	}
	return func(k next) next {
		ways := make([]next, len(ms))
		for n, m := range ms {
			ways[n] = m(k)
		}
		return func(s []rune, i int) bool {
			for _, way := range ways {
				if way(s, i) {
					return true
				}
			}
			return false
		}
	}
}

func (p *parser) sequence() matcher {
	var ms []matcher
	for p.more() && p.src[p.pos] != '|' && p.src[p.pos] != ')' {
		ms = append(ms, p.term())
	}
	if p.back {
		slices.Reverse(ms)
	}
	return func(k next) next {
		for _, m := range slices.Backward(ms) {
			k = m(k)
		}
		return k
	}
}

// term is a part with what says how often it repeats.
func (p *parser) term() matcher {
	first := p.group
	p.one = nil
	m, repeats := p.atom()
	one := p.one
	if c := p.src[p.pos-1]; c == ')' { // a group, whatever was in it
		one = nil
	}
	lo, hi, ok := p.quantifier()
	if !ok {
		return m
	}
	if !repeats {
		fail("There is nothing to repeat before a *, +, ? or {.")
	}
	greedy := !p.eat("?")
	if one != nil {
		return p.repeatOne(one, lo, hi, greedy)
	}
	return p.repeat(m, lo, hi, greedy, first+1, p.group)
}

// repeatOne is repeat for a single character, which most repeats are.
func (p *parser) repeatOne(in set, lo, hi int, greedy bool) matcher {
	re, back := p.re, p.back
	return func(k next) next {
		return func(s []rune, i int) bool {
			room, dir, at := len(s)-i, 1, i
			if back {
				room, dir, at = i, -1, i-1
			}
			room = min(room, hi)
			if greedy {
				n := 0
				for n < room && in(s[at+dir*n]) {
					n++
				}
				for ; n >= lo; n-- {
					re.step()
					if k(s, i+dir*n) {
						return true
					}
				}
				return false
			}
			for n := 0; ; n++ {
				re.step()
				if n >= lo && k(s, i+dir*n) {
					return true
				}
				if n >= room || !in(s[at+dir*n]) {
					return false
				}
			}
		}
	}
}

// quantifier reads *, +, ?, {2}, {2,} or {2,5}; other braces are plain characters.
func (p *parser) quantifier() (lo, hi int, ok bool) {
	switch {
	case p.eat("*"):
		return 0, math.MaxInt, true
	case p.eat("+"):
		return 1, math.MaxInt, true
	case p.eat("?"):
		return 0, 1, true
	}
	return p.braces()
}

func (p *parser) braces() (lo, hi int, ok bool) {
	was := p.pos
	if !p.eat("{") {
		return 0, 0, false
	}
	if lo, ok = p.number(); ok {
		if hi = lo; p.eat(",") {
			if hi, ok = p.number(); !ok {
				hi = math.MaxInt
			}
		}
		if p.eat("}") {
			if hi < lo {
				fail("The numbers in { } are in the wrong order.")
			}
			return lo, hi, true
		}
	}
	p.pos = was
	return 0, 0, false
}

func (p *parser) number() (int, bool) {
	was := p.pos
	for p.more() && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	if was == p.pos {
		return 0, false
	}
	n, err := strconv.Atoi(string(p.src[was:p.pos]))
	if err != nil {
		n = math.MaxInt
	}
	return n, true
}

// repeat matches m lo to hi times; groups first to last are inside it and forget what they had each time.
func (p *parser) repeat(m matcher, lo, hi int, greedy bool, first, last int) matcher {
	re := p.re
	return func(k next) next {
		done, from := 0, 0 // the rounds begun, and where the last one began
		var body next
		again := func(s []rune, i int) bool {
			var had []int
			if last >= first {
				had = slices.Clone(re.caps[2*first : 2*last+2])
				for g := 2 * first; g < 2*last+2; g++ {
					re.caps[g] = -1
				}
			}
			d, f := done, from
			done, from = d+1, i
			if body(s, i) {
				return true
			}
			done, from = d, f
			copy(re.caps[2*first:], had)
			return false
		}
		round := func(s []rune, i int) bool {
			re.step()
			switch {
			case done >= hi:
				return k(s, i)
			case done < lo:
				return again(s, i)
			case greedy:
				return again(s, i) || k(s, i)
			}
			return k(s, i) || again(s, i)
		}
		body = m(func(s []rune, i int) bool {
			if i == from && done > lo {
				return false // it would go on for ever with nothing
			}
			return round(s, i)
		})
		return func(s []rune, i int) bool {
			d, f := done, from
			done = 0
			if round(s, i) {
				return true
			}
			done, from = d, f
			return false
		}
	}
}

// atom reads one character, class, group or assertion; repeats tells whether it may be repeated.
func (p *parser) atom() (m matcher, repeats bool) {
	c := p.src[p.pos]
	p.pos++
	switch c {
	case '^':
		return func(k next) next { return func(s []rune, i int) bool { return i == 0 && k(s, i) } }, false
	case '$':
		return func(k next) next { return func(s []rune, i int) bool { return i == len(s) && k(s, i) } }, false
	case '(':
		return p.parens()
	case '.':
		return p.char(func(r rune) bool { return !lineEnd(r) }), true
	case '[':
		return p.char(p.class()), true
	case '*', '+', '?':
		fail("There is nothing to repeat before a *, +, ? or {.")
	case '{':
		p.pos--
		if _, _, ok := p.braces(); ok {
			fail("There is nothing to repeat before a *, +, ? or {.")
		}
		p.pos++
	case '\\':
		return p.escape()
	}
	return p.literal(c), true
}

func (p *parser) parens() (matcher, bool) {
	look := func(ahead, wanted bool) matcher {
		was := p.back
		p.back = !ahead
		m := p.alternatives()
		p.back = was
		p.close()
		re, inside := p.re, m(func([]rune, int) bool { return true })
		return func(k next) next {
			return func(s []rune, i int) bool {
				had := slices.Clone(re.caps)
				found := inside(s, i)
				if found == wanted {
					if !wanted {
						copy(re.caps, had)
					}
					if k(s, i) {
						return true
					}
				}
				copy(re.caps, had)
				return false
			}
		}
	}
	switch {
	case p.eat("?:"):
		m := p.alternatives()
		p.close()
		return m, true
	case p.eat("?="):
		return look(true, true), true
	case p.eat("?!"):
		return look(true, false), true
	case p.eat("?<="):
		return look(false, true), false
	case p.eat("?<!"):
		return look(false, false), false
	}
	name := ""
	if p.eat("?<") {
		name = p.name()
		if _, twice := p.re.Names[name]; twice {
			fail("Two groups have the name " + name + ".")
		}
	} else if p.eat("?") {
		fail("There is an unknown kind of group: (?")
	}
	p.group++
	g := p.group
	if name != "" {
		p.re.Names[name] = g
	}
	m := p.alternatives()
	p.close()
	re, back := p.re, p.back
	return func(k next) next {
		begin := 0
		inside := m(func(s []rune, i int) bool {
			a, b := re.caps[2*g], re.caps[2*g+1]
			re.caps[2*g], re.caps[2*g+1] = begin, i
			if back {
				re.caps[2*g], re.caps[2*g+1] = i, begin
			}
			if k(s, i) {
				return true
			}
			re.caps[2*g], re.caps[2*g+1] = a, b
			return false
		})
		return func(s []rune, i int) bool {
			was := begin
			begin = i
			if inside(s, i) {
				return true
			}
			begin = was
			return false
		}
	}, true
}

func (p *parser) close() {
	if !p.eat(")") {
		fail("There is a ( without its ).")
	}
}

// name reads a group's name up to its >.
func (p *parser) name() string {
	was := p.pos
	for p.more() && p.src[p.pos] != '>' {
		if c := p.src[p.pos]; !(c == '_' || c == '$' || unicode.IsLetter(c) || p.pos > was && unicode.IsDigit(c)) {
			break
		}
		p.pos++
	}
	name := string(p.src[was:p.pos])
	if !p.eat(">") || name == "" {
		fail("The name of a group isn't valid.")
	}
	return name
}

func (p *parser) escape() (matcher, bool) {
	if !p.more() {
		fail(`There is a \ at the end.`)
	}
	re, back := p.re, p.back
	c := p.src[p.pos]
	switch {
	case c == 'b' || c == 'B':
		p.pos++
		return func(k next) next {
			return func(s []rune, i int) bool {
				edge := (i > 0 && word(s[i-1])) != (i < len(s) && word(s[i]))
				return edge == (c == 'b') && k(s, i)
			}
		}, false
	case c == 'k' && p.named:
		p.pos++
		if !p.eat("<") {
			fail(`After \k comes the name of a group: \k<name>.`)
		}
		name := p.name()
		p.refs = append(p.refs, name)
		return p.reference(func() int { return re.Names[name] }, back), true
	case c >= '1' && c <= '9':
		was := p.pos
		if n, _ := p.number(); n <= p.total {
			return p.reference(func() int { return n }, back), true
		}
		p.pos = was
	}
	if set := p.shorthand(); set != nil {
		return p.char(set), true
	}
	return p.literal(p.character()), true
}

// reference matches what a group has matched, or nothing if it took no part.
func (p *parser) reference(group func() int, back bool) matcher {
	re, fold := p.re, p.fold
	return func(k next) next {
		return func(s []rune, i int) bool {
			re.step()
			g := group()
			a, b := re.caps[2*g], re.caps[2*g+1]
			if a < 0 || b < 0 {
				return k(s, i)
			}
			from, to := i, i+b-a
			if back {
				from, to = i-(b-a), i
			}
			if from < 0 || to > len(s) {
				return false
			}
			for n := range b - a {
				if x, y := s[a+n], s[from+n]; x != y && !(fold && upper(x) == upper(y)) {
					return false
				}
			}
			if back {
				return k(s, from)
			}
			return k(s, to)
		}
	}
}

// --- characters -------------------------------------------------------------------

type set func(r rune) bool

func (p *parser) literal(c rune) matcher { return p.char(func(r rune) bool { return r == c }) }

// char matches one character of in, before or behind the place.
func (p *parser) char(in set) matcher {
	re, back := p.re, p.back
	in = p.prepared(in)
	p.one = in
	return func(k next) next {
		if back {
			return func(s []rune, i int) bool {
				re.step()
				return i > 0 && in(s[i-1]) && k(s, i-1)
			}
		}
		return func(s []rune, i int) bool {
			re.step()
			return i < len(s) && in(s[i]) && k(s, i+1)
		}
	}
}

// prepared adds the other cases of the letters to a set and answers for the usual characters from a table.
func (p *parser) prepared(in set) set {
	if p.fold {
		plain := in
		in = func(r rune) bool {
			if plain(r) {
				return true
			}
			u := upper(r)
			for x := unicode.SimpleFold(r); x != r; x = unicode.SimpleFold(x) {
				if upper(x) == u && plain(x) {
					return true
				}
			}
			return false
		}
	}
	var table [256]bool
	for r := range table {
		table[r] = in(rune(r))
	}
	return func(r rune) bool {
		if r >= 0 && int(r) < len(table) {
			return table[r]
		}
		return in(r)
	}
}

// upper is what JavaScript compares when it ignores upper and lower case.
func upper(r rune) rune {
	u := unicode.ToUpper(r)
	if r >= 128 && u < 128 {
		return r
	}
	return u
}

func lineEnd(r rune) bool { return r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' }

func word(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func space(r rune) bool {
	return r >= '\t' && r <= '\r' || r == 0xFEFF || lineEnd(r) || unicode.Is(unicode.Zs, r)
}

func not(s set) set { return func(r rune) bool { return !s(r) } }

// shorthand reads the letter of \d, \w, \s and their opposites.
func (p *parser) shorthand() set {
	digit := func(r rune) bool { return r >= '0' && r <= '9' }
	s := map[rune]set{'d': digit, 'D': not(digit), 'w': word, 'W': not(word), 's': space, 'S': not(space)}[p.src[p.pos]]
	if s != nil {
		p.pos++
	}
	return s
}

// character reads what follows a \ and stands for one character.
func (p *parser) character() rune {
	c := p.src[p.pos]
	p.pos++
	hex := func(n int) (rune, bool) {
		if p.pos+n > len(p.src) {
			return 0, false
		}
		v, err := strconv.ParseUint(string(p.src[p.pos:p.pos+n]), 16, 32)
		if err != nil {
			return 0, false
		}
		p.pos += n
		return rune(v), true
	}
	switch c {
	case 't':
		return '\t'
	case 'n':
		return '\n'
	case 'v':
		return '\v'
	case 'f':
		return '\f'
	case 'r':
		return '\r'
	case 'x':
		if r, ok := hex(2); ok {
			return r
		}
	case 'u':
		if r, ok := hex(4); ok {
			return r
		}
	case 'c':
		if p.more() {
			if l := p.src[p.pos]; l >= 'a' && l <= 'z' || l >= 'A' && l <= 'Z' {
				p.pos++
				return l % 32
			}
		}
		p.pos--
		return '\\'
	case '0', '1', '2', '3', '4', '5', '6', '7': // a number of a group that isn't there is a character's code
		v := c - '0'
		for range 2 {
			if !p.more() || p.src[p.pos] < '0' || p.src[p.pos] > '7' || v*8 > 0377 {
				break
			}
			v = v*8 + p.src[p.pos] - '0'
			p.pos++
		}
		return v
	}
	return c
}

// class reads what stands in [ ].
func (p *parser) class() set {
	type span struct{ lo, hi rune }
	var spans []span
	var sets []set
	negative := p.eat("^")
	one := func() (r rune, s set) {
		c := p.src[p.pos]
		if c != '\\' {
			p.pos++
			return c, nil
		}
		p.pos++
		if !p.more() {
			fail(`There is a \ at the end.`)
		}
		if s = p.shorthand(); s != nil {
			return 0, s
		}
		if p.eat("b") {
			return '\b', nil
		}
		return p.character(), nil
	}
	add := func(r rune, s set) {
		if s != nil {
			sets = append(sets, s)
		} else {
			spans = append(spans, span{r, r})
		}
	}
	for {
		if !p.more() {
			fail("There is a [ without its ].")
		}
		if p.eat("]") {
			break
		}
		lo, ls := one()
		if p.pos+1 < len(p.src) && p.src[p.pos] == '-' && p.src[p.pos+1] != ']' {
			p.pos++
			hi, hs := one()
			if ls == nil && hs == nil {
				if hi < lo {
					fail("A range in [ ] is in the wrong order.")
				}
				spans = append(spans, span{lo, hi})
				continue
			}
			add(lo, ls)
			add('-', nil)
			add(hi, hs)
			continue
		}
		add(lo, ls)
	}
	in := func(r rune) bool {
		for _, s := range spans {
			if r >= s.lo && r <= s.hi {
				return true
			}
		}
		return slices.ContainsFunc(sets, func(s set) bool { return s(r) })
	}
	if !negative {
		return in
	}
	if !p.fold {
		return not(in)
	}
	// "Not a" also means not A.
	return func(r rune) bool {
		if in(r) {
			return false
		}
		for x := unicode.SimpleFold(r); x != r; x = unicode.SimpleFold(x) {
			if upper(x) == upper(r) && in(x) {
				return false
			}
		}
		return true
	}
}
