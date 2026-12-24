package pdf

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"runtime"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/batch"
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

// Compress optimizes in and writes the result to out. progress, if any, gets
// the number of pictures done and to do.
func Compress(ctx context.Context, in, out string, level Level, progress func(done, total int)) (CompressStats, error) {
	var st CompressStats
	conf := Config()

	pc, err := api.ReadContextFile(ctx, in)
	if err != nil {
		return st, err
	}
	pc.Configuration = conf
	if err := api.ValidateContext(ctx, pc); err != nil {
		return st, err
	}

	if q, maxDim := level.params(); q > 0 {
		st = recompressJPEGs(ctx, pc, q, maxDim, progress)
		if err := ctx.Err(); err != nil {
			return st, err
		}
	}

	if err := api.OptimizeContext(ctx, pc); err != nil {
		return st, err
	}
	return st, api.WriteContextFile(ctx, pc, out)
}

// recompressJPEGs re-encodes every eligible DCT image in parallel and keeps
// the new version only if it is smaller.
func recompressJPEGs(ctx context.Context, pc *model.Context, quality, maxDim int, progress func(done, total int)) CompressStats {
	var entries []*model.XRefTableEntry
	for _, e := range pc.Table {
		if e == nil || e.Free || e.Object == nil {
			continue
		}
		if sd, ok := e.Object.(types.StreamDict); ok && eligible(sd) && !hasMatte(pc, sd) && !indexed(pc, sd) {
			entries = append(entries, e)
		}
	}
	count := 0
	finished := func(int, *types.StreamDict) {
		if count++; progress != nil {
			progress(count, len(entries))
		}
	}
	// A picture that can't be processed stays as it is.
	news, _ := batch.Run(ctx, len(entries), batch.Task[*types.StreamDict]{
		Workers: runtime.NumCPU(),
		Do: func(_ context.Context, i int) (*types.StreamDict, bool) {
			sd := entries[i].Object.(types.StreamDict)
			if !recompressOne(&sd, quality, maxDim) {
				return nil, true
			}
			return &sd, true
		},
		Failed:   func(int, error) *types.StreamDict { return nil },
		Finished: finished,
	})
	st := CompressStats{ImagesSeen: len(entries)}
	for i, sd := range news {
		if sd != nil {
			entries[i].Object = *sd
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
	if o := fp[len(fp)-1].DecodeParms["ColorTransform"]; o != nil && o != types.Integer(1) {
		return false // the colours aren't stored as our decoder reads them (or a reference, which isn't worth following)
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

// hasMatte: the picture was blended with a colour that its soft mask names (/Matte), or it is such a mask.
// Viewers undo that pixel by pixel, so both must keep their size.
func hasMatte(pc *model.Context, sd types.StreamDict) bool {
	if sd.Dict["Matte"] != nil {
		return true
	}
	if sd.Dict["SMask"] == nil {
		return false
	}
	mask, _, err := pc.DereferenceStreamDict(sd.Dict["SMask"])
	return err != nil || mask != nil && mask.Dict["Matte"] != nil
}

// indexed: the picture's values are numbers of a colour table. Between two of them there is no colour in between.
func indexed(pc *model.Context, sd types.StreamDict) bool {
	o, err := pc.Dereference(sd.Dict["ColorSpace"])
	if err != nil {
		return true
	}
	space, ok := o.(types.Array)
	if !ok || len(space) == 0 {
		return false
	}
	kind, err := pc.Dereference(space[0])
	return err != nil || kind == types.Name("Indexed")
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
	case *image.YCbCr:
		if storedAsRGB(jpg) {
			return false
		}
	case *image.Gray:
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

// storedAsRGB reports whether the JPEG file says so in Adobe's marker. When it has the marker of JFIF as well,
// which means the opposite, programs don't agree on its colours; the new file would have only one of the two (SF-30).
func storedAsRGB(jpg []byte) bool {
	i := bytes.Index(jpg, []byte("\xFF\xEE\x00\x0EAdobe"))
	return i >= 0 && i+16 <= len(jpg) && jpg[i+15] == 0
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
	if err := tmp.DecodeWithLimit(maxDecoded); err != nil {
		return nil, err
	}
	return tmp.Content, nil
}
