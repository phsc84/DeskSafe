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
)

func init() {
	// No pdfcpu config directory under the user profile (as internal/pdf).
	api.DisableConfigDir()
}

// Claim is the PDF/A conformance a file states in its XMP metadata.
type Claim struct {
	Part        int    `json:"part"`
	Conformance string `json:"conformance"` // "B", "U", "A"; may be empty
}

func (c *Claim) String() string {
	return fmt.Sprintf("PDF/A-%d%s", c.Part, strings.ToLower(c.Conformance))
}

// Analysis is what the page shows before converting (AN-1 to AN-3).
type Analysis struct {
	Version  string   `json:"version"`
	Pages    int      `json:"pages"`
	Size     int64    `json:"size"`
	PDFA     *Claim   `json:"pdfa"`
	Blocking []string `json:"blocking"`
	Warnings []string `json:"warnings"`
	// Losses names what the conversion loses for good (SPEC-folders FP-5): a
	// folder run then keeps the original.
	Losses []string `json:"-"`
}

// facts is what one read of a PDF tells; Analyze and the checks after
// conversion (CK-1) use it.
type facts struct {
	version       string
	pages         int
	encrypted     bool
	javaScript    bool
	attachments   bool
	form          bool
	signed        bool
	unembedded    int
	printColours  bool
	objectStreams bool
	outputIntent  bool
	claim         *Claim
}

// ErrNeedsPassword: the file can't be opened without a user password (AN-2).
var ErrNeedsPassword = errors.New("this PDF needs a password to open")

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
	if errors.Is(err, ErrNeedsPassword) {
		a.Blocking = append(a.Blocking, "This PDF needs a password to open. Remove the password first.")
		return a, nil
	}
	if err != nil {
		// AN-2: Ghostscript repairs many broken files, so conversion stays
		// possible; the warning says why there are no details.
		a.Warnings = append(a.Warnings, "The file structure couldn't be read completely; Ghostscript will try to repair it.")
		a.Losses = append(a.Losses, "the file had to be repaired")
		return a, nil
	}
	a.Version, a.Pages, a.PDFA = f.version, f.pages, f.claim
	w := &a.Warnings
	if f.encrypted {
		*w = append(*w, "Encryption is removed (PDF/A doesn't allow it).")
	}
	if f.javaScript {
		*w = append(*w, "Scripts are removed.")
	}
	if f.attachments {
		*w = append(*w, "Attachments are removed.")
		a.Losses = append(a.Losses, "attachments are removed")
	}
	if f.form {
		*w = append(*w, "Form fields keep their current content but may no longer be editable.")
		a.Losses = append(a.Losses, "form fields may no longer be editable")
	}
	if f.signed {
		*w = append(*w, "Digital signatures are lost: the converted file is a new, unsigned document.")
		a.Losses = append(a.Losses, "digital signatures are lost")
	}
	if f.unembedded > 0 {
		font := "fonts are"
		if f.unembedded == 1 {
			font = "font is"
		}
		*w = append(*w, fmt.Sprintf("%d %s not embedded; similar fonts are substituted, so text may look different.", f.unembedded, font))
		a.Losses = append(a.Losses, "fonts are not embedded")
	}
	if f.printColours {
		*w = append(*w, "Print colours are converted to RGB.")
	}
	if f.claim != nil {
		*w = append(*w, fmt.Sprintf("Already marked as %s. Converting again is possible but usually not needed.", f.claim))
	}
	return a, nil
}

// missing reports whether a font's shapes aren't in the file. A Type 3 font
// has no font file that could be embedded: its shapes are drawn by the PDF
// itself, so nothing is missing.
func missing(fontType string, embedded bool) bool { return !embedded && fontType != "Type3" }

func conf() *model.Configuration {
	c := model.NewDefaultConfiguration()
	c.ValidationMode = model.ValidationRelaxed // real-world PDFs are messy
	return c
}

// read collects the facts of one PDF.
func read(ctx context.Context, path string) (*facts, error) {
	f := &facts{}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := api.PDFInfo(ctx, file, path, nil, true, conf())
	if err != nil {
		if errors.Is(err, pdfcpu.ErrWrongPassword) {
			return nil, ErrNeedsPassword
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

	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	pc, err := api.ReadAndValidate(ctx, file, conf())
	if err != nil {
		return nil, err
	}
	if root := pc.XRefTable.RootDict; root != nil {
		_, f.outputIntent = root["OutputIntents"]
	}
	for _, e := range pc.XRefTable.Table {
		if e == nil || e.Free || e.Object == nil {
			continue
		}
		walk(e.Object, f, 0)
		if sd, ok := e.Object.(types.StreamDict); ok {
			if t := sd.Dict.Type(); t != nil && *t == "Metadata" && f.claim == nil {
				if err := sd.Decode(); err == nil {
					f.claim = parseClaim(sd.Content)
				}
			}
		}
	}
	return f, nil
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
	for _, x := range d {
		walk(x, f, depth+1)
	}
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
