package app

import "github.com/phsc84/desksafe/internal/core"

// moreProperties are what the metadata of a PDF say beyond its title, author and the like (pdf.Info.Described).
const moreProperties = "additional properties (XMP), such as a copyright"

// onlyXFA is a form that other programs show as a page with "Please wait" (pdf.Info.OnlyXFA).
const onlyXFA = "a form that only Adobe Reader shows (XFA)"

// losses counts the files with something that a new file doesn't keep (PG-6a).
type losses struct{ damaged, signed, archives, tagged, described, calculating, adobe int }

// add counts what no new file keeps, whatever is done.
func (l *losses) add(f *core.PDF) {
	if f.Damaged {
		l.damaged++
	}
	if f.Signed {
		l.signed++
	}
	if f.Archive {
		l.archives++
	}
}

func (l *losses) note() string {
	lost := func(n int, what string) string { return when(n > 0, plural(n, "file")+" "+what) }
	return join(" · ", lost(l.damaged, "damaged: a part can't be read and will be missing"), signedNote(l.signed), lost(l.archives, "marked as PDF/A: the mark is lost"),
		lost(l.tagged, "with tags for screen readers: the tags are lost"), lost(l.described, "with "+moreProperties+": they are lost"),
		lost(l.calculating, "with calculations in the form: they are lost"), lost(l.adobe, "with "+onlyXFA+": it is lost"))
}

// signedNote says that signatures don't survive (PG-6a).
func signedNote(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 file digitally signed: the signature is lost"
	}
	return count(n) + " files digitally signed: signatures are lost"
}
