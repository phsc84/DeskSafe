package pdf

import (
	"context"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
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
	// when pages are deleted (SPEC-pdf PE-2).
	Tagged bool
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
	info.Signed = pc.SignatureExist || pc.AppendOnly // SigFlags, read by pdfcpu
	return info, nil
}
