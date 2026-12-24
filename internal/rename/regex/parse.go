package regex

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"unicode"
)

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
