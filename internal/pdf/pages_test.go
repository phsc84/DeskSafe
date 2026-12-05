package pdf

import (
	"slices"
	"testing"
)

func TestParsePages(t *testing.T) {
	cases := []struct {
		spec string
		want []int
	}{
		{"3", []int{3}},
		{"3,1,2", []int{3, 1, 2}},
		{"2-4", []int{2, 3, 4}},
		{"4-2", []int{4, 3, 2}},
		{"4-", []int{4, 5}},
		{"-2", []int{1, 2}},
		{"last", []int{5}},
		{"last-1", []int{5, 4, 3, 2, 1}},
		{"-", []int{1, 2, 3, 4, 5}},
		{" 5 , 1 - 2 ", []int{5, 1, 2}},
	}
	for _, c := range cases {
		got, err := ParsePages(c.spec, 5)
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.spec, got, c.want)
		}
	}
}

func TestParsePagesErrors(t *testing.T) {
	for _, spec := range []string{"", "0", "6", "a", "1,,2", "2-9", "1-2-3"} {
		if _, err := ParsePages(spec, 5); err == nil {
			t.Errorf("%q: expected error", spec)
		}
	}
}

func TestIsPermutation(t *testing.T) {
	if err := IsPermutation([]int{3, 1, 2}, 3); err != nil {
		t.Error(err)
	}
	if err := IsPermutation([]int{1, 2}, 3); err == nil {
		t.Error("missing page not detected")
	}
	if err := IsPermutation([]int{1, 1, 2, 3}, 3); err == nil {
		t.Error("duplicate not detected")
	}
}
