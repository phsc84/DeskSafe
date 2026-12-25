package pdf

import (
	"bytes"
	"context"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ErrNeedsPassword: the file can't be opened without its password.
var ErrNeedsPassword = errors.New("This PDF needs a password to open. Remove the password first.")

// Info is what the page shows of a PDF before anything is written.
type Info struct {
	Pages []Size
	// Protected: opens without a password, but printing or changing is
	// restricted (an owner password). pdfcpu can't merge such files.
	Protected bool
	// Signed: the file has a digital signature, which no new file can keep.
	Signed bool
	// Tagged: the file has a structure tree (for screen readers), which goes
	// when pages are deleted (SPEC-pdf PE-2) or files merged.
	Tagged bool
	// Archive: the file says that it is PDF/A, which no new file does (SF-50).
	Archive bool
	// Described: its metadata (XMP) say something that its properties (Info dictionary) don't, such as a
	// copyright. They go when pages are deleted (SPEC-pdf PE-2).
	Described bool
	// Damaged: a part of the file can't be read, and no new file will have it (SF-69).
	Damaged bool
	// Form: the file has form fields. Calculates: their scripts name other fields (SF-52).
	Form, Calculates bool
	// OnlyXFA: the form can only be seen in programs of Adobe, and goes when the pages change (SF-71).
	OnlyXFA bool
}

// maxMetadata limits what the description of a PDF may unpack to.
const maxMetadata = 16 << 20

// pdfaPart is in the metadata of a document that says that it is PDF/A.
const pdfaPart = "pdfaid:part"

// metadata returns the XMP metadata of the document; ok is false if they can't be read.
func metadata(pc *model.Context, root types.Dict) (xmp []byte, ok bool) {
	if root["Metadata"] == nil {
		return nil, true
	}
	sd, _, err := pc.DereferenceStreamDict(root["Metadata"])
	if err != nil {
		return nil, false
	}
	if sd == nil {
		return nil, true
	}
	about := *sd
	if about.DecodeWithLimit(maxMetadata) != nil {
		return nil, false
	}
	if c := about.Content; len(c) > 1 && (c[0] == 0 || c[1] == 0 || c[0] >= 0xFE) { // UTF-16, which PDF doesn't allow
		return nil, false
	}
	return about.Content, true
}

// Open reads a PDF's structure, without checking or drawing pages.
func Open(ctx context.Context, in string) (Info, error) {
	pc, damaged, err := Read(ctx, in, model.NewDefaultConfiguration)
	if errors.Is(err, pdfcpu.ErrWrongPassword) {
		return Info{}, ErrNeedsPassword
	}
	if err != nil {
		return Info{}, err
	}
	info := Info{Protected: pc.E != nil, Damaged: damaged}
	if info.Pages, err = pageSizes(ctx, pc); err != nil {
		return Info{}, err
	}
	root, err := pc.Catalog()
	if err != nil {
		return info, nil // the pages can be read; the rest stays unknown
	}
	if d, err := pc.DereferenceDict(root["StructTreeRoot"]); err == nil && d["K"] != nil {
		info.Tagged = true
	}
	xmp, ok := metadata(pc, root)
	info.Archive = bytes.Contains(xmp, []byte(pdfaPart))
	about, err := Properties(pc)
	more, xerr := MoreInXMP(xmp, about)
	info.Described = !ok || more || err != nil || xerr != nil
	if _, info.Form = hasForm(pc); info.Form {
		info.Calculates = calculates(pc)
	}
	_, info.OnlyXFA = xfaForm(pc, root)
	info.Signed = pc.SignatureExist || pc.AppendOnly // SigFlags, read by pdfcpu
	return info, nil
}
