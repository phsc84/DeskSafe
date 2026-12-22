package pdf

import (
	"context"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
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
	// NotKept names what the file has and Rearrange leaves out: it copies
	// pages, not what belongs to the document as a whole. (It drops the
	// document properties, too; nearly every file has some, so they aren't
	// named.)
	NotKept []string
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
	dict := func(d types.Dict, key string) types.Dict {
		o, ok := d[key]
		if !ok {
			return nil
		}
		v, _ := pc.DereferenceDict(o)
		return v
	}
	if dict(root, "Outlines")["First"] != nil {
		info.NotKept = append(info.NotKept, "bookmarks")
	}
	if dict(root, "Names")["EmbeddedFiles"] != nil {
		info.NotKept = append(info.NotKept, "attachments")
	}
	info.Signed = pc.SignatureExist || pc.AppendOnly // SigFlags, read by pdfcpu
	return info, nil
}
