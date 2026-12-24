package regex

import (
	"slices"
	"strconv"
	"unicode"
)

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
