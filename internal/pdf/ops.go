// Package pdf implements the PDF tools (merge, sort, delete, compress) on top
// of pdfcpu.
package pdf

import (
	"context"

	"github.com/pdfcpu/pdfcpu/pkg/filter"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// Some functions of pdfcpu take no configuration and load the default one; without this they would make the
// folder pdfcpu in the user profile and read their settings there (SPEC-pdf, Goals).
func init() { model.ConfigPath = "disable" }

// Config is pdfcpu's own configuration for reading, for every package that uses it: nothing is read from or
// written to the user profile, where pdfcpu would otherwise make a folder, and nothing goes online for what
// a PDF links to (SPEC-gui SEC-1). It optimizes losslessly on read and before writing (dedupes resources, drops
// unused objects) and packs objects into compressed object streams: Compress always wants that, Merge only
// when asked. What a page lists stays, though its own content may not name it: a drawing without a list of its own
// uses that of the page (SF-84).
func Config() *model.Configuration {
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed // real-world PDFs are messy
	conf.Offline = true
	conf.OptimizeResourceDicts = false
	return conf
}

// maxDecoded is how large a compressed stream of a PDF may become.
const maxDecoded = filter.DefaultMaxDecodeBytes

// plainConf is Config without any of pdfcpu's optimizing or compressing, so
// an operation does only what it says (SPEC-pdf).
func plainConf() *model.Configuration {
	conf := Config()
	conf.Optimize = false
	conf.OptimizeBeforeWriting = false
	conf.OptimizeDuplicateContentStreams = false
	conf.WriteObjectStream = false
	conf.WriteXRefStream = false
	return conf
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
