package pdf

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"runtime"
	"sync"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/guard"
)

// Level controls how aggressively Compress works.
type Level int

const (
	// Lossless only: dedupe fonts/images, drop unused objects, recompress
	// streams, write object streams. Never changes what you see.
	Lossless Level = iota
	// Medium re-encodes JPEG images at quality 75, capped at 2400 px on the
	// longest side. Good for office documents and scans.
	Medium
	// High re-encodes JPEG images at quality 55, capped at 1600 px.
	High
)

func (l Level) params() (quality, maxDim int) {
	switch l {
	case Medium:
		return 75, 2400
	case High:
		return 55, 1600
	}
	return 0, 0
}

// ParseLevel maps "lossless" | "medium" | "high" to a Level.
func ParseLevel(s string) (Level, error) {
	switch s {
	case "lossless", "low", "0":
		return Lossless, nil
	case "medium", "1", "":
		return Medium, nil
	case "high", "2":
		return High, nil
	}
	return 0, fmt.Errorf("unknown level %q (lossless|medium|high)", s)
}

// maxPixels is the largest picture that is re-encoded (as SPEC-images IM-9).
const maxPixels = 100_000_000

// CompressStats reports what Compress did.
type CompressStats struct {
	ImagesSeen      int
	ImagesRewritten int
}

// Compress optimizes in and writes the result to out.
func Compress(ctx context.Context, in, out string, level Level) (CompressStats, error) {
	var st CompressStats
	conf := newConf()

	pc, err := api.ReadContextFile(ctx, in)
	if err != nil {
		return st, err
	}
	pc.Configuration = conf
	if err := api.ValidateContext(ctx, pc); err != nil {
		return st, err
	}

	if q, maxDim := level.params(); q > 0 {
		st = recompressJPEGs(pc, q, maxDim)
	}

	if err := api.OptimizeContext(ctx, pc); err != nil {
		return st, err
	}
	return st, api.WriteContextFile(ctx, pc, out)
}

// recompressJPEGs re-encodes every eligible DCT image in parallel and keeps
// the new version only if it is smaller.
func recompressJPEGs(ctx *model.Context, quality, maxDim int) CompressStats {
	type job struct {
		entry *model.XRefTableEntry
		sd    types.StreamDict
		done  bool
	}

	var jobs []*job
	for _, e := range ctx.XRefTable.Table {
		if e == nil || e.Free || e.Object == nil {
			continue
		}
		if sd, ok := e.Object.(types.StreamDict); ok && eligible(sd) {
			jobs = append(jobs, &job{entry: e, sd: sd})
		}
	}

	var wg sync.WaitGroup
	queue := make(chan *job)
	for range min(runtime.NumCPU(), max(len(jobs), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				// A picture that can't be processed stays as it is.
				guard.Call(func() error { j.done = recompressOne(&j.sd, quality, maxDim); return nil }) //nolint:errcheck
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()

	st := CompressStats{ImagesSeen: len(jobs)}
	for _, j := range jobs {
		if j.done {
			j.entry.Object = j.sd
			st.ImagesRewritten++
		}
	}
	return st
}

// eligible: image XObject whose filter chain ends in DCTDecode (optionally
// preceded by lossless filters such as ASCII85/Flate), 8 bit, without
// constructs that lossy re-encoding or resizing would break.
func eligible(sd types.StreamDict) bool {
	if st := sd.Dict.NameEntry("Subtype"); st == nil || *st != "Image" {
		return false
	}
	fp := sd.FilterPipeline
	if len(fp) == 0 || fp[len(fp)-1].Name != "DCTDecode" {
		return false
	}
	for _, f := range fp[:len(fp)-1] {
		if f.Name == "DCTDecode" || f.Name == "JPXDecode" {
			return false
		}
	}
	if len(sd.Raw) == 0 {
		return false
	}
	if bpc := sd.Dict.IntEntry("BitsPerComponent"); bpc != nil && *bpc != 8 {
		return false
	}
	if sd.Dict["Decode"] != nil || sd.Dict.BooleanEntry("ImageMask") != nil {
		return false
	}
	if m, ok := sd.Dict["Mask"].(types.Array); ok && m != nil { // color-key mask
		return false
	}
	return true
}

// recompressOne decodes, optionally downsamples and re-encodes one image.
// Returns true if the stream was replaced.
func recompressOne(sd *types.StreamDict, quality, maxDim int) bool {
	jpg, err := jpegBytes(sd)
	if err != nil {
		return false
	}
	// The decoder allocates what the header says, so a few damaged bytes could
	// ask for gigabytes, once per CPU.
	if c, err := jpeg.DecodeConfig(bytes.NewReader(jpg)); err != nil || int64(c.Width)*int64(c.Height) > maxPixels {
		return false
	}
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		return false
	}
	switch img.(type) {
	case *image.YCbCr, *image.Gray:
	default: // CMYK etc.: Go's encoder can't write it back faithfully
		return false
	}

	img = downscale(img, maxDim)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return false
	}
	if buf.Len() >= len(sd.Raw) {
		return false
	}

	b := img.Bounds()
	raw := buf.Bytes()
	l := int64(len(raw))
	sd.Raw = raw
	sd.Content = nil
	sd.StreamLength = &l
	sd.StreamLengthObjNr = nil
	sd.Dict["Length"] = types.Integer(l)
	sd.Dict["Width"] = types.Integer(b.Dx())
	sd.Dict["Height"] = types.Integer(b.Dy())
	sd.Dict["Filter"] = types.Name("DCTDecode")
	sd.Dict.Delete("DecodeParms")
	sd.FilterPipeline = []types.PDFFilter{{Name: "DCTDecode"}}
	return true
}

// jpegBytes returns the plain JPEG data of sd, undoing any lossless filters
// in front of DCTDecode. pdfcpu's Decode stops at DCTDecode, so Content then
// holds the JPEG stream.
func jpegBytes(sd *types.StreamDict) ([]byte, error) {
	if len(sd.FilterPipeline) == 1 {
		return sd.Raw, nil
	}
	tmp := *sd
	tmp.CSComponents = 0 // force pdfcpu to stop at DCTDecode
	if err := tmp.Decode(); err != nil {
		return nil, err
	}
	return tmp.Content, nil
}
