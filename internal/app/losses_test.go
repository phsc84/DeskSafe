package app

import (
	"testing"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/pdf"
)

// TestLossesNamed: the info lines name what the new file won't have (PG-6a).
func TestLossesNamed(t *testing.T) {
	file := func(i pdf.Info) *core.PDF { return &core.PDF{Info: i} }
	form := pdf.Info{Form: true, Calculates: true}
	for _, tt := range []struct {
		files []pdf.Info
		want  string
	}{
		{[]pdf.Info{{}, {}}, "2 files · 0 pages"},
		{[]pdf.Info{form, {}}, "2 files · 0 pages"},                   // the first form keeps its scripts
		{[]pdf.Info{{Form: true}, {Form: true}}, "2 files · 0 pages"}, // there are none
		{[]pdf.Info{form, {}, form}, "3 files · 0 pages · 1 file with calculations in the form: they are lost"},
		{[]pdf.Info{{Signed: true}, {Archive: true, Tagged: true}, {Archive: true}}, "3 files · 0 pages · 1 file digitally signed: the signature is lost · " +
			"2 files marked as PDF/A: the mark is lost · 1 file with tags for screen readers: the tags are lost"},
		{[]pdf.Info{{Damaged: true}, {Signed: true}}, "2 files · 0 pages · 1 file damaged: a part can't be read and will be missing · 1 file digitally signed: the signature is lost"},
		{[]pdf.Info{{OnlyXFA: true}, {}}, "2 files · 0 pages · 1 file with a form that only Adobe Reader shows (XFA): it is lost"},
		{[]pdf.Info{{Described: true}, {}}, "2 files · 0 pages · 1 file with additional properties (XMP), such as a copyright: they are lost"},
	} {
		p := &mergePage{}
		for _, i := range tt.files {
			p.list = append(p.list, file(i))
		}
		if got := p.info(); got != tt.want {
			t.Errorf("%q, want %q", got, tt.want)
		}
	}
	b := &batchPage{unit: "PDF"}
	usable := []*entry{{pdf: file(pdf.Info{Archive: true, Tagged: true, Described: true})}}
	b.files = usable
	if got, want := b.info(usable), "1 PDF · 0 B · 1 file marked as PDF/A: the mark is lost"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestLossesOfPages: Edit pages names what goes, above all with the pages.
func TestLossesOfPages(t *testing.T) {
	for want, i := range map[string]pdf.Info{
		"": {Form: true},
		"Damaged: a part of this PDF can't be read and will be missing in the new file.":        {Damaged: true},
		"Deleting pages, or saving only some, also removes this PDF's tags for screen readers.": {Tagged: true},
		"Deleting or moving pages removes a form that only Adobe Reader shows (XFA).":           {OnlyXFA: true},
		"Deleting pages, or saving only some, also removes this PDF's tags for screen readers and additional properties (XMP), such as a copyright. " +
			"Marked as PDF/A: the new file isn't.": {Tagged: true, Described: true, Archive: true},
	} {
		p := &editPages{}
		p.file = &core.PDF{Info: i}
		if got := p.notes(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
