package pdf

import (
	"bytes"
	"context"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/api"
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
	// Form: the file has form fields. Calculates: their scripts name other fields (SF-52).
	Form, Calculates bool
}

// maxMetadata limits what the description of a PDF may unpack to.
const maxMetadata = 16 << 20

// archive reports whether the document says that it is PDF/A.
func archive(pc *model.Context, root types.Dict) bool {
	sd, _, err := pc.DereferenceStreamDict(root["Metadata"])
	if err != nil || sd == nil {
		return false
	}
	about := *sd
	return about.DecodeWithLimit(maxMetadata) == nil && bytes.Contains(about.Content, []byte("pdfaid:part"))
}

// Open reads a PDF's structure, without checking or drawing pages.
func Open(ctx context.Context, in string) (Info, error) {
	pc, err := api.ReadContextFile(ctx, in)
	if errors.Is(err, pdfcpu.ErrWrongPassword) {
		return Info{}, ErrNeedsPassword
	}
	if err != nil {
		return Info{}, err
	}
	info := Info{Protected: pc.E != nil}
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
	info.Archive = archive(pc, root)
	if _, info.Form = hasForm(pc); info.Form {
		info.Calculates = calculates(pc)
	}
	info.Signed = pc.SignatureExist || pc.AppendOnly // SigFlags, read by pdfcpu
	return info, nil
}
