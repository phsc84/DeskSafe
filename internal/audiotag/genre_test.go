package audiotag

import (
	"slices"
	"testing"
)

// TestGenresInBrackets: only a reference to a genre goes when a text refines it; other brackets are a part of the
// name (SF-65).
func TestGenresInBrackets(t *testing.T) {
	for in, want := range map[string][]string{
		"(17)":           {"Rock"},
		"(17)(18)":       {"Rock", "Techno"},
		"(17)Hard":       {"Hard"},
		"(RX)(CR)":       {"Remix", "Cover"},
		"(17)(RX)Mine":   {"Rock", "Mine"},
		"(Neo) Classic":  {"(Neo) Classic"},
		"(17)(Neo)Soul":  {"Rock", "(Neo)Soul"},
		"(2020) Hits":    {"(2020) Hits"},
		"((Neo) Classic": {"((Neo) Classic"},
		"(open":          {"(open"},
		"17":             {"Rock"},
		"(Alternative)":  {"(Alternative)"},
	} {
		if got := splitGenres(in); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
