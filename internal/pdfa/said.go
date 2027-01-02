package pdfa

import (
	"strings"
)

// When Ghostscript can't read something, such as the content of a page, it leaves that out and goes on. The page is
// there, but empty, and only what Ghostscript says tells (SF-55).

// most is how much of it is kept: the end, where Ghostscript sums up what was wrong with the file.
const most = 64 << 10

// said keeps the last part of what Ghostscript says.
type said struct{ b []byte }

func (s *said) Write(p []byte) (int, error) {
	if s.b = append(s.b, p...); len(s.b) > 2*most {
		s.b = append(s.b[:0], s.b[len(s.b)-most:]...)
	}
	return len(p), nil
}

// incomplete reports whether something may be missing in the output: whether Ghostscript names anything that isn't
// known to be harmless.
func (s *said) incomplete() bool {
	text := strings.ReplaceAll(string(s.b), "\r\n", "\n")
	low := strings.ToLower(text)
	for _, t := range []string{"output may be incorrect", "output file is incorrect", "glyph will not be present"} {
		if strings.Contains(low, t) {
			return true
		}
	}
	summed, named := false, false
	list := false // of errors or warnings: each in a line of its own that begins with a tab
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasSuffix(line, "were encountered at least once while processing this file:"):
			list = true
		case list && strings.HasPrefix(line, "\t"):
			if named = true; !harmless[strings.TrimSpace(line)] {
				return true
			}
		default:
			list = false
			summed = summed || strings.Contains(line, "errors that were repaired or ignored")
		}
	}
	return summed && !named
}

// harmless is what Ghostscript says of files that it reads to the end all the same: slips of the program that wrote
// the file (pdf_errors.h and pdf_warnings.h of Ghostscript 10.08.1).
var harmless = map[string]bool{
	// how the file is built
	"header lacks a version number": true, "PDF version number not immediately followed with EOL": true,
	"File has some garbage before %PDF-": true, "incorrect xref size": true, "xref entry not exactly 20 bytes": true,
	"xref entry not terminated with EOL": true, "Xref entry for object 0 not a free entry.": true,
	"object lacks an endobj": true, "missing white space after number": true, "badly escaped name": true,
	"Incorrect /Length for stream object": true, "A stream keyword was not terminated with a linefeed (0x0A)": true,
	"Stream has inappropriate /Contents entry": true, "Attempt to dereference a free object": true,
	"circular reference to indirect object": true, "A dictionary is missing a required /Type key.": true,
	"Page object does not have /Page type":                                            true,
	"The generation number of an indirectly referenced object did not match the xref": true,
	"The file trailer contains an Info dictionary object, not an indirect reference":  true,
	"Name tree node missing required Limits entry":                                    true,
	"Name tree node Limits array does not have 2 entries":                             true,
	"An Outline with descendants is missing the required /Count key":                  true,
	"An annotation has an invalid named destination":                                  true,
	"Couldn't read the initial document view":                                         true,
	"Annotation has a scale factor of zero and was ignored":                           true,
	"Empty /Kids array in Form field.":                                                true,
	"stream inherited a resource":                                                     true,
	"Group attributes dictionary is missing /CS":                                      true,
	"Image has both ImageMask and ColorSpace keys.":                                   true,
	"An image dictionary has a /Name key whose value is not a name object":            true,
	"A FontDescriptor has a missing or bad /FontName":                                 true,
	"Ignoring invalid BaseEncoding name in font":                                      true,
	"A Form XObject had a BBox with a width or height of 0":                           true,
	"/Length present in Encryption dictionary and /V is neither 2 nor 3":              true, // as most programs write it (SF-143)
	// how a page is drawn
	"used inline filter name inappropriately": true, "used inline colour space inappropriately": true,
	"used inline image key inappropriately": true, "encountered more Q than q": true, "encountered more q than Q": true,
	"garbage left on stack": true, "BT found inside a text block": true, "ET found outside text block": true,
	"text operator outside text block": true, "degenerate text matrix": true,
	"number uses illegal exponent form": true, "found real number when expecting int": true,
	"CA or ca value not in range 0.0 to 1.0, clamped to range.":            true,
	"Possible missing white space between operators":                       true,
	"A page ended after a BT had been executed and without a mtching ET":   true,
	"A type 3 glyph description, beginning with d1, tried to set a colour": true,
	"A ri or /RI used an unknown named rendering intent":                   true,
}
