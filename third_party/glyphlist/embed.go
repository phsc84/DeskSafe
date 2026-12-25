// Package glyphlist embeds the Adobe Glyph List: which letters the names of glyphs in fonts stand for
// (docs/SPEC-thirdparty.md TP-15).
package glyphlist

import _ "embed"

// Text is glyphlist.txt of https://github.com/adobe-type-tools/agl-aglfn, table version 2.0, unchanged. Each line
// that isn't a comment is a name, a semicolon and the code points in hexadecimal.
//
//go:embed glyphlist.txt
var Text string
