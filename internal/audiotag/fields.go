package audiotag

import (
	"strconv"
	"strings"
)

// Field names (AT-8), as foobar2000 and Vorbis comments use them.
const (
	FieldTitle       = "TITLE"
	FieldArtist      = "ARTIST"
	FieldAlbum       = "ALBUM"
	FieldAlbumArtist = "ALBUM ARTIST"
	FieldDate        = "DATE"
	FieldTrack       = "TRACKNUMBER"
	FieldTotalTracks = "TOTALTRACKS"
	FieldDisc        = "DISCNUMBER"
	FieldTotalDiscs  = "TOTALDISCS"
	FieldGenre       = "GENRE"
	FieldComposer    = "COMPOSER"
	FieldComment     = "COMMENT"
	FieldLyrics      = "LYRICS"
	FieldOrigDate    = "ORIGINAL RELEASE DATE"
)

// textFrames maps ID3v2.3/2.4 text frames to fields (AT-8). Frames with
// special handling (TRCK, TPOS, TCON, TYER, TDAT, TDRC, TDOR, TORY, TXXX)
// aren't listed. Text frames not listed here are kept as frames.
var textFrames = map[string]string{
	"TIT2": FieldTitle,
	"TPE1": FieldArtist,
	"TALB": FieldAlbum,
	"TPE2": FieldAlbumArtist,
	"TCOM": FieldComposer,
	"TPUB": "PUBLISHER",
	"TCOP": "COPYRIGHT",
	"TENC": "ENCODED BY",
	"TSRC": "ISRC",
	"TBPM": "BPM",
	"TCMP": "COMPILATION",
	"TIT1": "GROUPING",
	"TIT3": "SUBTITLE",
	"TPE3": "CONDUCTOR",
	"TPE4": "REMIXER",
	"TEXT": "LYRICIST",
	"TOPE": "ORIGINAL ARTIST",
	"TOAL": "ORIGINAL ALBUM",
	"TOLY": "ORIGINAL LYRICIST",
	"TSSE": "ENCODING SETTINGS",
	"TLAN": "LANGUAGE",
	"TMED": "MEDIA",
	"TMOO": "MOOD",
	"TKEY": "KEY",
	"TSOA": "ALBUMSORT",
	"TSOP": "ARTISTSORT",
	"TSOT": "TITLESORT",
	"TSO2": "ALBUMARTISTSORT",
	"TSOC": "COMPOSERSORT",
}

// frameOf is the reverse of textFrames.
var frameOf = func() map[string]string {
	m := make(map[string]string, len(textFrames))
	for id, f := range textFrames {
		m[f] = id
	}
	return m
}()

// v22Frames maps ID3v2.2 frame IDs to their v2.3 names (AT-2). Unknown
// v2.2 frames can't be written as v2.3/2.4 and are dropped with a warning.
var v22Frames = map[string]string{
	"TT1": "TIT1", "TT2": "TIT2", "TT3": "TIT3", "TP1": "TPE1", "TP2": "TPE2",
	"TP3": "TPE3", "TP4": "TPE4", "TAL": "TALB", "TYE": "TYER", "TDA": "TDAT",
	"TIM": "TIME", "TRK": "TRCK", "TPA": "TPOS", "TCO": "TCON", "TCM": "TCOM",
	"TXT": "TEXT", "TCR": "TCOP", "TPB": "TPUB", "TEN": "TENC", "TSS": "TSSE",
	"TRC": "TSRC", "TBP": "TBPM", "TLA": "TLAN", "TOA": "TOPE", "TOT": "TOAL",
	"TOL": "TOLY", "TOR": "TORY", "TKE": "TKEY", "TMT": "TMED", "TLE": "TLEN",
	"TCP": "TCMP", "TS2": "TSO2", "TSA": "TSOA", "TSC": "TSOC", "TSP": "TSOP",
	"TST": "TSOT", "TXX": "TXXX", "COM": "COMM", "ULT": "USLT", "PIC": "APIC",
	"UFI": "UFID", "CNT": "PCNT", "POP": "POPM", "GEO": "GEOB", "WXX": "WXXX",
	"RVA": "RVAD",
}

// Frames that exist in only one ID3v2 version; they are dropped when a tag
// is converted to the other version (AT-11). TYER/TDAT/TDRC/TORY/TDOR are
// converted through their fields instead.
var (
	onlyV23 = map[string]bool{"TIME": true, "TRDA": true, "TSIZ": true, "IPLS": true, "EQUA": true, "RVAD": true}
	onlyV24 = map[string]bool{"TDEN": true, "TDRL": true, "TDTG": true, "TIPL": true, "TMCL": true, "TPRO": true,
		"TSST": true, "ASPI": true, "EQU2": true, "SEEK": true, "SIGN": true, "RVA2": true}
)

// apeKeys maps APEv2 keys (case-insensitive) to fields (AT-8); keys not
// listed keep their name.
var apeKeys = map[string]string{
	"TITLE":        FieldTitle,
	"ARTIST":       FieldArtist,
	"ALBUM":        FieldAlbum,
	"ALBUM ARTIST": FieldAlbumArtist,
	"YEAR":         FieldDate,
	"GENRE":        FieldGenre,
	"COMPOSER":     FieldComposer,
	"COMMENT":      FieldComment,
	"LYRICS":       FieldLyrics,
	"PUBLISHER":    "PUBLISHER",
	"COPYRIGHT":    "COPYRIGHT",
	"ISRC":         "ISRC",
	"BPM":          "BPM",
	"COMPILATION":  "COMPILATION",
}

// apeKeyOf maps fields to the APEv2 keys foobar2000 writes.
var apeKeyOf = map[string]string{
	FieldTitle:       "Title",
	FieldArtist:      "Artist",
	FieldAlbum:       "Album",
	FieldAlbumArtist: "Album Artist",
	FieldDate:        "Year",
	FieldGenre:       "Genre",
	FieldComposer:    "Composer",
	FieldComment:     "Comment",
	FieldLyrics:      "Lyrics",
	"PUBLISHER":      "Publisher",
	"COPYRIGHT":      "Copyright",
}

// splitPair splits "n/m" (track or disc) into its parts, trimmed.
func splitPair(s string) (n, m string) {
	n, m, _ = strings.Cut(s, "/")
	return strings.TrimSpace(n), strings.TrimSpace(m)
}

// joinPair is the inverse of splitPair: "n/m", "n", or "/m".
func joinPair(n, m string) string {
	if m == "" {
		return n
	}
	return n + "/" + m
}

// genreName resolves an ID3 genre reference: "(17)", "17", "(RX)", "(CR)"
// (AT-8). Anything else stays as it is.
func genreName(s string) string {
	if strings.HasPrefix(s, "(") {
		ref, rest, ok := strings.Cut(s[1:], ")")
		if ok {
			if rest != "" { // a name in brackets, not a reference
				return s
			}
			switch ref {
			case "RX":
				return "Remix"
			case "CR":
				return "Cover"
			}
			if n, err := strconv.Atoi(ref); err == nil && n >= 0 && n < len(genres) {
				return genres[n]
			}
		}
		return s
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n < len(genres) {
		return genres[n]
	}
	return s
}

// genreIndex is the ID3v1 number of a genre name, or 255.
func genreIndex(name string) byte {
	for i, g := range genres {
		if strings.EqualFold(g, name) {
			return byte(i)
		}
	}
	return 255
}

// isDigits reports whether s is a non-empty run of ASCII digits.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
