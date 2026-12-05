package pdf

import (
	"fmt"
	"strconv"
	"strings"
)

// ParsePages expands a page specification into an ordered list of 1-based
// page numbers. The order of the spec is preserved.
//
// Syntax (comma separated, whitespace ignored):
//
//	5        single page
//	2-4      ascending range  -> 2,3,4
//	4-2      descending range -> 4,3,2
//	7-       from 7 to last page
//	-3       from first page to 3
//	last     last page (also usable in ranges: "last-1" reverses the whole doc)
//	-        all pages
func ParsePages(spec string, pageCount int) ([]int, error) {
	if pageCount < 1 {
		return nil, fmt.Errorf("document has no pages")
	}
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("empty page specification")
	}

	var out []int
	for _, raw := range strings.Split(spec, ",") {
		tok := strings.ReplaceAll(raw, " ", "")
		if tok == "" {
			return nil, fmt.Errorf("empty entry in %q", spec)
		}

		from, to, isRange := strings.Cut(tok, "-")
		if !isRange {
			n, err := pageNum(from, 0, pageCount)
			if err != nil {
				return nil, err
			}
			out = append(out, n)
			continue
		}

		a, err := pageNum(from, 1, pageCount)
		if err != nil {
			return nil, err
		}
		b, err := pageNum(to, pageCount, pageCount)
		if err != nil {
			return nil, err
		}
		step := 1
		if a > b {
			step = -1
		}
		for p := a; ; p += step {
			out = append(out, p)
			if p == b {
				break
			}
		}
	}
	return out, nil
}

// pageNum parses a single page token. An empty token yields def (def == 0
// means "not allowed").
func pageNum(tok string, def, pageCount int) (int, error) {
	switch strings.ToLower(tok) {
	case "":
		if def == 0 {
			return 0, fmt.Errorf("missing page number")
		}
		return def, nil
	case "last", "end":
		return pageCount, nil
	}
	n, err := strconv.Atoi(tok)
	if err != nil {
		return 0, fmt.Errorf("invalid page %q", tok)
	}
	if n < 1 || n > pageCount {
		return 0, fmt.Errorf("page %d out of range (document has %d pages)", n, pageCount)
	}
	return n, nil
}

// IsPermutation reports whether pages contains every page 1..pageCount exactly
// once. Returns a descriptive error otherwise.
func IsPermutation(pages []int, pageCount int) error {
	seen := make([]bool, pageCount+1)
	for _, p := range pages {
		if seen[p] {
			return fmt.Errorf("page %d listed more than once", p)
		}
		seen[p] = true
	}
	var missing []string
	for p := 1; p <= pageCount; p++ {
		if !seen[p] {
			missing = append(missing, strconv.Itoa(p))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("order must list every page exactly once; missing: %s", strings.Join(missing, ","))
	}
	return nil
}

func intsToStrings(pages []int) []string {
	s := make([]string, len(pages))
	for i, p := range pages {
		s[i] = strconv.Itoa(p)
	}
	return s
}
