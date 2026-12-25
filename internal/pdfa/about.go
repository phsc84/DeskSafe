package pdfa

import (
	"regexp"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/phsc84/desksafe/internal/pdf"
)

// about reads the date of a document, and whether it says more of itself than the output will: Ghostscript writes
// the Info dictionary and the XMP metadata anew and takes only a few entries of the dictionary along: title,
// author, subject and keywords (SF-60).
func (f *facts) about(pc *model.Context, xmp []byte) {
	info, err := pdf.Properties(pc)
	more, xerr := pdf.MoreInXMP(xmp, info)
	f.moreAbout = f.moreAbout || more || err != nil || xerr != nil
	for k, v := range info {
		if v != "" && !pdf.Usual[k] {
			f.moreAbout = true
		}
	}
	if d := info["CreationDate"]; dateRe.MatchString(d) {
		f.created = d
	}
}

// dateRe is a date as PDF writes it. Only such a one is passed on to Ghostscript, as a part of a program.
var dateRe = regexp.MustCompile(`^D:\d{4}(?:\d\d){0,5}(?:Z|[Z+-]\d\d'?(?:\d\d'?)?)?$`)
