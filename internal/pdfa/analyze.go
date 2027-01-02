// Package pdfa converts PDFs to PDF/A-2b with Ghostscript (compiled to
// WebAssembly, third_party/ghostscript) and checks the result with pdfcpu
// (docs/SPEC-pdfa.md).
package pdfa

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/pdf"
)

// Claim is the PDF/A conformance a file states in its XMP metadata.
type Claim struct {
	Part        int
	Conformance string // "B", "U", "A"; may be empty
}

func (c *Claim) String() string {
	return fmt.Sprintf("PDF/A-%d%s", c.Part, strings.ToLower(c.Conformance))
}

// Analysis is what the page shows before converting (AN-1 to AN-3).
type Analysis struct {
	Version  string
	Pages    int
	Size     int64
	PDFA     *Claim
	Blocking []string
	Warnings []string
	// Losses names what the conversion loses for good (SPEC-folders FP-5): a
	// folder run then keeps the original.
	Losses []string
}

// facts is what one read of a PDF tells; Analyze and the checks after
// conversion (CK-1) use it.
type facts struct {
	version       string
	pages         int
	encrypted     bool
	damaged       bool // a part can't be read
	javaScript    bool
	attachments   bool
	form          bool
	signed        bool
	unembedded    int
	unprinted     int  // notes and links that PDF/A doesn't allow, as they aren't printed, and media
	comments      bool // on marks that Ghostscript draws onto the page, which loses what they say
	actions       bool // such as starting a program
	tagged        bool
	printColours  bool
	objectStreams bool
	outputIntent  bool
	claim         *Claim
	created       string // the date in the Info dictionary
	moreAbout     bool   // it says more of itself than the output will
	layers        bool
	byUse         bool // layers only for the screen or for printing
	looks         pdf.Looks
	lossless      bool // it has a picture that isn't a JPEG
}

// aboutForm adds to a what happens to form fields.
func (f *facts) aboutForm(a *Analysis) {
	if f.looks.PrintedOnly > 0 {
		a.Warnings = append(a.Warnings, "Fields and notes that are only seen when printed will also be seen on the screen.")
	}
	if !f.form {
		return
	}
	a.Warnings = append(a.Warnings, "Form fields keep their current content but may no longer be editable.")
	a.Losses = append(a.Losses, "form fields may no longer be editable")
	if f.looks.Wrong > 0 {
		a.Warnings = append(a.Warnings, "The text of some form fields can't be drawn: it will be wrong in the new file.")
		a.Losses = append(a.Losses, "the text of some form fields is wrong in the new file")
	} else if f.looks.Undrawn > 0 {
		a.Warnings = append(a.Warnings, "Some form fields don't say how their text looks; it is drawn anew and may look different.")
	}
}

// AlreadyMarked begins the warning about a file that is PDF/A already.
const AlreadyMarked = "Already marked as "

// Analyze reads a PDF's structure, without rendering pages (AN-4).
func Analyze(ctx context.Context, path string) (*Analysis, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	a := &Analysis{Size: fi.Size(), Blocking: []string{}, Warnings: []string{}}
	if fi.Size() > MaxInput { // PA-7
		a.Blocking = append(a.Blocking, tooLarge(fi.Size()))
		return a, nil
	}
	f, err := read(ctx, path)
	if errors.Is(err, pdf.ErrNeedsPassword) {
		a.Blocking = append(a.Blocking, pdf.ErrNeedsPassword.Error())
		return a, nil
	}
	if err != nil {
		// AN-2: Ghostscript repairs many broken files, so conversion stays
		// possible; the warning says why there are no details.
		a.Warnings = append(a.Warnings, "The file structure couldn't be read completely; Ghostscript will try to repair it.")
		a.Losses = append(a.Losses, "something may be missing: the original is damaged and had to be repaired")
		return a, nil
	}
	a.Version, a.Pages, a.PDFA = f.version, f.pages, f.claim
	w := &a.Warnings
	if f.damaged {
		*w = append(*w, "The file is damaged: a part can't be read and may be missing.")
		a.Losses = append(a.Losses, "something may be missing: a part of the original is damaged")
	}
	if f.encrypted {
		*w = append(*w, "Encryption is removed (PDF/A doesn't allow it).")
	}
	if f.javaScript {
		*w = append(*w, "Scripts are removed.")
	}
	if f.attachments {
		*w = append(*w, "Attachments are removed.")
		a.Losses = append(a.Losses, "attachments are missing in the new file")
	}
	f.aboutForm(a)
	if f.byUse {
		*w = append(*w, "Layers that are only shown on the screen, or only printed, stay as they are on the screen.")
		a.Losses = append(a.Losses, "layers for printing are missing in the new file")
	}
	if f.signed {
		*w = append(*w, "Digital signatures are lost: the converted file is a new, unsigned document.")
		a.Losses = append(a.Losses, "the new file has no digital signature")
	}
	if f.unembedded > 0 {
		font := "fonts are"
		if f.unembedded == 1 {
			font = "font is"
		}
		*w = append(*w, fmt.Sprintf("%d %s not embedded; similar fonts are substituted, so text may look different.", f.unembedded, font))
		a.Losses = append(a.Losses, "text may look different: fonts weren't embedded in the original, so similar ones were used")
	}
	if f.unprinted > 0 || f.actions { // Ghostscript leaves them out without a word (SF-47)
		*w = append(*w, "Notes, links and media that aren't printed, and links that start programs, are removed (PDF/A doesn't allow them).")
		a.Losses = append(a.Losses, "notes, links or media are missing in the new file")
	}
	if f.comments { // SF-148
		*w = append(*w, "The comments on some marks are removed; the marks themselves stay.")
		a.Losses = append(a.Losses, "comments on marks are missing in the new file")
	}
	if f.tagged {
		*w = append(*w, "The structure for screen readers is removed.")
	}
	if f.moreAbout {
		*w = append(*w, "Only the title, author, subject, keywords and date in the document's properties are kept.")
		a.Losses = append(a.Losses, "some document properties are missing in the new file")
	}
	if f.printColours {
		*w = append(*w, "Print colours are converted to RGB.")
	}
	if f.claim != nil {
		*w = append(*w, fmt.Sprintf(AlreadyMarked+"%s. Converting again is possible but usually not needed.", f.claim))
	}
	return a, nil
}

// missing reports whether a font's shapes aren't in the file. A Type 3 font
// has no font file that could be embedded: its shapes are drawn by the PDF
// itself, so nothing is missing.
func missing(fontType string, embedded bool) bool { return !embedded && fontType != "Type3" }

// maxMetadata is far more than any XMP packet has.
const maxMetadata = 16 << 20

// read collects the facts of one PDF.
func read(ctx context.Context, path string) (*facts, error) {
	f := &facts{}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := api.PDFInfo(ctx, file, path, nil, true, pdf.Config())
	if err != nil {
		if errors.Is(err, pdfcpu.ErrWrongPassword) {
			return nil, pdf.ErrNeedsPassword
		}
		return nil, err
	}
	f.version, f.pages = info.Version, info.PageCount
	f.encrypted, f.form, f.signed = info.Encrypted, info.Form, info.Signatures
	f.attachments = len(info.Attachments) > 0
	f.objectStreams = info.UsingObjectStreams || info.UsingXRefStreams
	for _, font := range info.Fonts {
		if missing(font.Type, font.Embedded) {
			f.unembedded++
		}
	}

	pc, damaged, err := pdf.Read(ctx, path, pdf.Config)
	if err != nil {
		return nil, err
	}
	f.damaged = damaged
	xmp := f.catalog(pc, pc.XRefTable.RootDict)
	f.looks = pdf.LooksOf(pc)
	f.byUse = f.layers && pdf.ScreenOrPrint(pc)
	f.about(pc, xmp)
	for _, e := range pc.XRefTable.Table {
		if e == nil || e.Free || e.Object == nil {
			continue
		}
		walk(e.Object, f, 0)

	}
	return f, nil
}

// catalog reads what the document's catalog says, and returns its XMP metadata.
func (f *facts) catalog(pc *model.Context, root types.Dict) (xmp []byte) {
	_, f.outputIntent = root["OutputIntents"]
	f.form = f.form || root["AcroForm"] != nil // also one without fields (SF-71)
	f.layers = root["OCProperties"] != nil
	if d, err := pc.DereferenceDict(root["StructTreeRoot"]); err == nil && d["K"] != nil {
		f.tagged = true
	}
	// Only what the document says of itself: a picture or a page from another file can say it, too (SF-54).
	if sd, _, err := pc.DereferenceStreamDict(root["Metadata"]); err == nil && sd != nil && sd.DecodeWithLimit(maxMetadata) == nil {
		f.claim = parseClaim(sd.Content)
		return sd.Content
	}
	f.moreAbout = root["Metadata"] != nil // nobody knows what it says
	return nil
}

// walk looks through one object for scripts, embedded files and print
// colour spaces. It doesn't follow references: every object is visited
// through the table anyway.
func walk(o types.Object, f *facts, depth int) {
	if depth > 32 {
		return
	}
	switch v := o.(type) {
	case types.Dict:
		walkDict(v, f, depth)
	case types.StreamDict:
		f.lossless = f.lossless || lossless(v)
		walkDict(v.Dict, f, depth)
	case types.Array:
		for _, x := range v {
			walk(x, f, depth+1)
		}
	case types.Name:
		switch v {
		case "DeviceCMYK", "Separation", "DeviceN":
			f.printColours = true
		case "JavaScript":
			f.javaScript = true
		}
	}
}

func walkDict(d types.Dict, f *facts, depth int) {
	if _, ok := d["JS"]; ok {
		f.javaScript = true
	}
	if _, ok := d["JavaScript"]; ok { // name tree of document scripts
		f.javaScript = true
	}
	if _, ok := d["EmbeddedFiles"]; ok {
		f.attachments = true
	}
	if _, ok := d["EF"]; ok {
		f.attachments = true
	}
	if s, ok := d["S"].(types.Name); ok && forbiddenActions[s] {
		f.actions = true
	}
	if unprinted(d) {
		f.unprinted++
	} else if losesComment(d) {
		f.comments = true
	}
	for _, x := range d {
		walk(x, f, depth+1)
	}
}

// forbiddenActions are those that PDF/A-2 doesn't allow, except scripts. Ghostscript drops the whole link or
// bookmark that has one.
var forbiddenActions = map[types.Name]bool{"Launch": true, "Sound": true, "Movie": true, "ResetForm": true, "ImportData": true,
	"Hide": true, "SetOCGState": true, "Rendition": true, "Trans": true, "GoTo3DView": true}

// unprinted reports whether d is an annotation that Ghostscript leaves out, as PDF/A-2 doesn't allow it: a sound
// or a film, or one that is hidden (SF-146) or isn't to be printed, as the links of some programs. Its window (Popup)
// says what it says itself, and form fields are named anyway.
func unprinted(d types.Dict) bool {
	kind := d.Subtype()
	if kind == nil || d["Rect"] == nil {
		return false
	}
	switch *kind {
	case "Popup", "Widget", "PrinterMark", "TrapNet":
		return false
	case "Sound", "Movie", "Screen", "3D", "RichMedia":
		return true
	}
	const hidden, printed = 2, 4
	flags := d.IntEntry("F")
	return flags == nil || *flags&(hidden|printed) != printed
}

// losesComment reports whether d is a mark of a kind that Ghostscript doesn't know, such as the one for an insertion,
// and says something. It draws the picture of the mark onto the page and forgets the text (SF-148).
func losesComment(d types.Dict) bool {
	kind := d.Subtype()
	if kind == nil || d["Rect"] == nil {
		return false
	}
	switch *kind {
	case "Text", "FreeText", "Line", "Square", "Circle", "PolyLine", "Highlight", "Underline", "Squiggly", "StrikeOut",
		"Stamp", "Ink", "Link", "Popup", "Widget", "FileAttachment", "PrinterMark", "TrapNet":
		return false
	}
	switch text := d["Contents"].(type) {
	case nil:
		return false
	case types.StringLiteral:
		return text != ""
	case types.HexLiteral:
		return text != "" && !strings.EqualFold(string(text), "FEFF")
	}
	return true
}

var (
	partRe = regexp.MustCompile(`pdfaid:part(?:\s*=\s*["']|>)\s*(\d)`)
	confRe = regexp.MustCompile(`pdfaid:conformance(?:\s*=\s*["']|>)\s*([A-Za-z])`)
)

// parseClaim finds pdfaid:part and pdfaid:conformance in XMP, in both the
// attribute and the element form.
func parseClaim(xmp []byte) *Claim {
	m := partRe.FindSubmatch(xmp)
	if m == nil {
		return nil
	}
	c := &Claim{Part: int(m[1][0] - '0')}
	if m := confRe.FindSubmatch(xmp); m != nil {
		c.Conformance = strings.ToUpper(string(m[1]))
	}
	return c
}

func tooLarge(size int64) string {
	return fmt.Sprintf("Too large: %d MB, limit %d MB.", size>>20, MaxInput>>20)
}
