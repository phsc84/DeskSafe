package img

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/draw"
)

// Tools (SPEC-images section 5).
const (
	Convert  = "convert"
	Resize   = "resize"
	Compress = "imgcompress"
)

// Options of one run; which fields count depends on the tool.
type Options struct {
	Tool     string
	Format   string // convert: "jpeg" or "png" (CV-1)
	Quality  int    // convert, JPEG: 90, 80 or 70 (CV-2)
	Percent  int    // resize: shrink the longer side by 1 to 99 % (RS-1)
	Level    string // compress: light, medium, strong (IC-1)
	StripGPS bool   // IM-7d
}

// Check validates the options for a tool.
func (o *Options) Check() error {
	switch o.Tool {
	case Convert:
		if o.Format != "jpeg" && o.Format != "png" {
			return fmt.Errorf("unknown format %q", o.Format)
		}
		if o.Format == "jpeg" && o.Quality != 90 && o.Quality != 80 && o.Quality != 70 {
			return fmt.Errorf("quality must be 90, 80 or 70")
		}
	case Resize:
		if o.Percent < 1 || o.Percent > 99 {
			return fmt.Errorf("percent must be 1 to 99")
		}
	case Compress:
		if _, ok := levels[o.Level]; !ok {
			return fmt.Errorf("unknown level %q", o.Level)
		}
	default:
		return fmt.Errorf("unknown tool %q", o.Tool)
	}
	return nil
}

var levels = map[string]int{"light": 85, "medium": 75, "strong": 60} // IC-1

// Output is an encoded result.
type Output struct {
	Data          []byte
	Ext           string // ".jpg" or ".png"
	Width, Height int
	Note          string // shown in the result column, e.g. "PNG kept (transparency)"
}

// Process runs a tool on a loaded picture.
func Process(p *Picture, o Options) (*Output, error) {
	src := p.Image
	asPNG := false
	quality := 90
	var notes []string

	switch o.Tool {
	case Convert:
		asPNG = o.Format == "png"
		quality = o.Quality
	case Resize:
		w, h := ResizedSize(src.Rect.Dx(), src.Rect.Dy(), o.Percent)
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Rect, src, src.Rect, draw.Src, nil) // RS-3
		src = dst
		asPNG = p.Format == PNG // RS-4: JPEG and PNG stay, the rest becomes JPEG
	case Compress:
		quality = levels[o.Level]
		if !p.Opaque { // IC-2
			asPNG = true
			notes = append(notes, "PNG kept (transparency)")
		}
	}

	meta := Meta{ICC: p.Meta.ICC, Resolution: p.Meta.Resolution} // IM-6: unchanged
	if !fitsRGB(meta.ICC) {
		meta.ICC = nil
		notes = append(notes, noProfile)
	}
	if len(p.Meta.Exif) > 0 {
		var ok bool
		if meta.Exif, ok = p.Meta.Exif.Patch(src.Rect.Dx(), src.Rect.Dy(), o.StripGPS); !ok { // IM-7b, IM-7d
			meta.Exif = nil
			notes = append(notes, "damaged EXIF with the location not kept")
		} else if o.StripGPS && p.Meta.Exif.MakerNoteUnknown() {
			notes = append(notes, "the camera's own data that may have the location not kept")
		}
	}
	meta.XMP = patchXMP(p.Meta.XMP, o.StripGPS)
	if o.StripGPS && bytes.IndexByte(bytes.TrimRight(meta.XMP, "\x00"), 0) >= 0 { // UTF-16 or damaged: a location isn't found in it
		meta.XMP = nil
		notes = append(notes, "XMP that may have the location not kept")
	}

	out := &Output{Width: src.Rect.Dx(), Height: src.Rect.Dy(), Note: strings.Join(notes, " · ")}
	var buf bytes.Buffer
	if asPNG {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, pngImage(src, p.Opaque)); err != nil {
			return nil, err
		}
		out.Data, out.Ext = pngWithMeta(buf.Bytes(), meta), ".png"
		return out, nil
	}
	img := src
	if !p.Opaque {
		img = flatten(src) // IM-8
	}
	if err := jpeg.Encode(&buf, opaqueRGBA(img), &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	data, dropped := jpegWithMeta(buf.Bytes(), meta)
	out.Note = strings.Join(append(notes, dropped...), " · ")
	out.Data, out.Ext = data, ".jpg"
	return out, nil
}

// fitsRGB reports whether a colour profile describes RGB pixels, which is
// what every output has. The one of a CMYK or greyscale picture doesn't: with
// it, programs that manage colours show wrong ones or refuse the file. Data
// without the profile signature is left for others to judge (IM-6).
func fitsRGB(icc []byte) bool {
	if len(icc) < 128 || string(icc[36:40]) != "acsp" {
		return true
	}
	return string(icc[16:20]) == "RGB "
}

// ResizedSize scales both sides by the same factor so the longer side
// shrinks by percent; at least 1 px, rounded (RS-1).
func ResizedSize(w, h, percent int) (int, int) {
	f := float64(100-percent) / 100
	nw, nh := int(float64(w)*f+0.5), int(float64(h)*f+0.5)
	return max(nw, 1), max(nh, 1)
}

// opaqueRGBA presents an opaque NRGBA as RGBA (same bytes), so the JPEG
// encoder takes its fast path.
func opaqueRGBA(n *image.NRGBA) image.Image {
	return &image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect}
}

// pngImage writes opaque pictures as RGB (no alpha channel) and the others
// as RGBA.
func pngImage(n *image.NRGBA, opaque bool) image.Image {
	if opaque {
		return opaqueRGBA(n)
	}
	return n
}
