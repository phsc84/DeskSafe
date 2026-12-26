package app

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/core"
)

// tool is an entry of the registry (UI-2a). Dashboard, sidebar, breadcrumbs, shortcuts and Use in… are made
// from it. To add a tool: add it here and its page to newPages.
type tool struct {
	id, category, name, desc, keywords string
	glyph                              rune
	key                                rune // its Alt+digit, 0 for none; it stays with the tool (UI-3)
	takes                              kind
	folders                            bool // takes folders, too
	min, max                           int  // how many files at once; 0 for any number
	// experimental tools wait for tests and are only shown with -experimental.
	experimental bool
}

// kind is what kind of files a page takes.
type kind int

const (
	pdfs kind = iota + 1
	pictures
	music
	export
	anything
)

func (k kind) has(path string) bool {
	switch k {
	case pdfs:
		return core.IsPDF(path)
	case pictures:
		return core.IsPicture(path)
	case music:
		return audio.IsAudioName(path)
	}
	return true
}

type category struct{ id, name string }

var categories = []category{{"pdf", "PDF"}, {"images", "Images"}, {"files", "Files"}, {"passwords", "Passwords"}, {"audio", "Audio"}}

var allTools = []*tool{
	{id: "merge", key: '1', takes: pdfs, min: 2, category: "pdf", glyph: 0xE8C8, name: "Merge",
		desc:     "Combine PDF files into one, in the order you set.",
		keywords: "combine join append concatenate"},
	{id: "pages", key: '2', takes: pdfs, max: 1, category: "pdf", glyph: 0xE8CB, name: "Edit pages",
		desc:     "Reorder, rotate or remove pages and save a new PDF.",
		keywords: "sort reorder rearrange order remove delete reverse rotate turn extract split select"},
	{id: "compress", key: '3', takes: pdfs, category: "pdf", glyph: 0xE73F, name: "Compress",
		desc:     "Make a PDF smaller by optimizing it and re-encoding photos.",
		keywords: "shrink reduce size smaller optimize"},
	{id: "pdfa", key: '4', takes: pdfs, folders: true, max: 1, category: "pdf", glyph: 0xE7B8, name: "Archive (PDF/A)", experimental: true,
		desc:     "Convert a PDF to PDF/A-2b for long-term storage.",
		keywords: "pdf/a pdfa archive long-term long term version convert iso 19005 ghostscript"},
	{id: "convert", key: '5', takes: pictures, folders: true, category: "images", glyph: 0xE8AB, name: "Convert", experimental: true,
		desc:     "Turn iPhone HEIC, WebP and other pictures into JPEG or PNG.",
		keywords: "heic heif iphone webp jpeg jpg png picture photo image format change"},
	{id: "resize", key: '6', takes: pictures, category: "images", glyph: 0xE740, name: "Resize", experimental: true,
		desc:     "Make pictures smaller in proportion, by a percentage.",
		keywords: "scale shrink smaller pixels dimensions picture photo image"},
	{id: "imgcompress", key: '7', takes: pictures, category: "images", glyph: 0xE73F, name: "Compress", experimental: true,
		desc:     "Make pictures smaller by saving them again as JPEG.",
		keywords: "shrink reduce size smaller jpeg quality picture photo image"},
	{id: "rename", key: '8', takes: anything, folders: true, category: "files", glyph: 0xE8AC, name: "Rename",
		desc:     "Rename many files and folders at once, with a live preview.",
		keywords: "bulk batch mass rename powerrename regex replace counter enumerate folder"},
	{id: "passwords", key: '9', takes: export, max: 1, category: "passwords", glyph: 0xE8D7, name: "Proton Pass viewer", experimental: true,
		desc:     "Read an encrypted Proton Pass export offline.",
		keywords: "password passwords proton pass login secret totp 2fa otp vault emergency offline pgp zip export viewer"},
	{id: core.ToolClean, takes: music, folders: true, category: "audio", glyph: 0xE8D6, name: "Clean up tags", experimental: true,
		desc:     "Tidy MP3 and FLAC tags, choose tag types and make files smaller.",
		keywords: "mp3 flac id3 id3v1 id3v2 ape vorbis tag tags metadata music sanitize tidy optimize padding foobar"},
	{id: core.ToolGain, takes: music, folders: true, category: "audio", glyph: 0xE767, name: "ReplayGain", experimental: true,
		desc:     "Measure MP3 and FLAC files and write their track gain and peak.",
		keywords: "replay gain replaygain loudness volume normalize normalise level ebu r128 lufs peak mp3 flac music foobar"},
	{id: core.ToolTags, takes: music, folders: true, category: "audio", glyph: 0xE70F, name: "Edit tags", experimental: true,
		desc:     "Show and change the tags and cover art of MP3 and FLAC files.",
		keywords: "tag tags edit editor metadata title artist album track number cover art picture genre mp3tag id3 vorbis music"},
}

func (t *tool) categoryName() string {
	for _, c := range categories {
		if c.id == t.category {
			return c.name
		}
	}
	return ""
}

// takesAll reports whether the tool can be given these files together. More also offers tools that need
// further files, as Merge does for one.
func (t *tool) takesAll(files []found, more bool) bool {
	if len(files) == 0 || !more && len(files) < t.min || t.max > 0 && len(files) > t.max {
		return false
	}
	for _, f := range files {
		if f.dir && !t.folders || !f.dir && !t.takes.has(f.path) {
			return false
		}
	}
	return t.takes != export || strings.EqualFold(filepath.Ext(files[0].path), ".zip") || strings.EqualFold(filepath.Ext(files[0].path), ".pgp")
}

// found is a dropped file or folder.
type found struct {
	path string
	dir  bool
}

func lookAt(paths []string) []found {
	out := make([]found, len(paths))
	for i, p := range paths {
		fi, err := os.Stat(p)
		out[i] = found{p, err == nil && fi.IsDir()}
	}
	return out
}

func pathsOf(files []found) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
}

// fold makes texts comparable for searching: lower case, without accents (DB-3).
func fold(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(s)))
}

// matches reports whether every word of the query is in the folded text.
func matches(query, folded string) bool {
	for _, w := range strings.Fields(fold(query)) {
		if !strings.Contains(folded, w) {
			return false
		}
	}
	return true
}

func searchTools(tools []*tool, query string) []*tool {
	var out []*tool
	for _, t := range tools {
		if matches(query, fold(strings.Join([]string{t.name, t.desc, t.categoryName(), t.keywords}, " "))) {
			out = append(out, t)
		}
	}
	return out
}
