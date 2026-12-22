// Package pdf implements the PDF tools (merge, sort, delete, compress) on top
// of pdfcpu. It is UI-agnostic: the web interface's server calls these functions.
package pdf

import (
	"context"
	"fmt"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func init() {
	// pdfcpu would otherwise create a config directory under the user profile
	// on first use. We want zero side effects outside the files we write.
	api.DisableConfigDir()
}

// newConf is pdfcpu's default configuration, which optimizes losslessly on
// read and before writing (dedupes resources, drops unused objects) and packs
// objects into compressed object streams. Compress always wants that; Merge
// only when asked.
func newConf() *model.Configuration {
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed // real-world PDFs are messy
	return conf
}

// plainConf is newConf without any of pdfcpu's optimizing or compressing, so
// an operation does only what it says (SPEC-pdf).
func plainConf() *model.Configuration {
	conf := newConf()
	conf.Optimize = false
	conf.OptimizeBeforeWriting = false
	conf.OptimizeResourceDicts = false
	conf.OptimizeDuplicateContentStreams = false
	conf.WriteObjectStream = false
	conf.WriteXRefStream = false
	return conf
}

// PageCount returns the number of pages of a PDF.
func PageCount(ctx context.Context, in string) (int, error) {
	pc, err := api.ReadContextFile(ctx, in)
	if err != nil {
		return 0, err
	}
	return pc.PageCount, nil
}

// Size is a page's size in points as displayed: the crop box, turned by the
// page's rotation.
type Size struct{ W, H float64 }

// Pages returns the size of every page of a PDF, in order. A page whose size
// can't be determined has the zero Size.
func Pages(ctx context.Context, in string) ([]Size, error) {
	info, err := Open(ctx, in)
	return info.Pages, err
}

func pageSizes(ctx context.Context, pc *model.Context) ([]Size, error) {
	sizes := make([]Size, pc.PageCount)
	boxes, err := pc.PageBoundaries(ctx, nil)
	if err != nil { // the pages are there, only their sizes are unknown
		return sizes, ctx.Err()
	}
	for i, b := range boxes {
		if i == len(sizes) {
			break
		}
		box := b.CropBox()
		if box == nil {
			box = b.MediaBox()
		}
		if box == nil {
			continue
		}
		sizes[i] = Size{box.Width(), box.Height()}
		if b.Rot%180 != 0 {
			sizes[i].W, sizes[i].H = sizes[i].H, sizes[i].W
		}
	}
	return sizes, nil
}

// Merge concatenates inputs (in the given order) into out. With optimize,
// the result is also optimized losslessly, as Compress does at Lossless.
func Merge(ctx context.Context, inputs []string, out string, optimize bool) error {
	if len(inputs) < 2 {
		return fmt.Errorf("merge needs at least two input files")
	}
	conf := plainConf()
	if optimize {
		conf = newConf()
	}
	return api.MergeCreateFile(ctx, inputs, out, false, conf)
}

// Rearrange writes in to out containing exactly the given pages in the given
// order. Pages left out are dropped, so this covers sorting and deleting in
// one step (used by the GUI). Each page may appear at most once.
func Rearrange(ctx context.Context, in, out string, pages []int) error {
	n, err := PageCount(ctx, in)
	if err != nil {
		return err
	}
	if len(pages) == 0 {
		return fmt.Errorf("at least one page must remain")
	}
	seen := make([]bool, n+1)
	for _, p := range pages {
		if p < 1 || p > n {
			return fmt.Errorf("page %d out of range (document has %d pages)", p, n)
		}
		if seen[p] {
			return fmt.Errorf("page %d listed more than once", p)
		}
		seen[p] = true
	}
	return api.CollectFile(ctx, in, out, intsToStrings(pages), plainConf())
}

func intsToStrings(pages []int) []string {
	s := make([]string, len(pages))
	for i, p := range pages {
		s[i] = strconv.Itoa(p)
	}
	return s
}
