package img

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
)

// SameFormatError says that the picture already has the target format, whatever its
// extension says (SPEC-folders FC-2).
type SameFormatError struct{ Format string }

func (e *SameFormatError) Error() string { return "already " + e.Format }

// Converted is the outcome of ConvertFile.
type Converted struct {
	Ext    string   // as Output.Ext
	Note   string   // as Output.Note
	Losses []string // what the output lacks: reasons to keep the original (FC-5)
}

// ConvertFile runs a tool on in and writes the result to
// the existing file out, for folder runs. With verify, out is read again and
// checked against the source (FC-4); a failed check is an error.
func ConvertFile(ctx context.Context, in, out string, o Options, verify bool) (*Converted, error) {
	f, err := formatOf(in)
	if err != nil {
		return nil, err
	}
	if o.Tool == Convert && ((f == JPEG && o.Format == "jpeg") || (f == PNG && o.Format == "png")) {
		return nil, &SameFormatError{f}
	}
	p, err := Load(ctx, in)
	if err != nil {
		return nil, err
	}
	res, err := Process(p, o)
	if err != nil {
		return nil, err
	}
	c := &Converted{Ext: res.Ext, Note: res.Note, Losses: p.Losses}
	if res.Ext == ".jpg" && !p.Opaque {
		c.Losses = append(c.Losses, "transparency is not kept") // IM-8
	}
	src := p.Meta
	p = nil // let the decoded picture go (IPERF-2)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.WriteFile(out, res.Data, 0o600); err != nil {
		return nil, err
	}
	if !verify {
		return c, nil
	}
	w, h := res.Width, res.Height
	res = nil
	lost, err := verifyFile(out, w, h, src)
	if err != nil {
		return nil, fmt.Errorf("the written picture failed its check: %w", err)
	}
	c.Losses = append(c.Losses, lost...)
	return c, nil
}

// formatOf detects the format from the start of a file.
func formatOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b := make([]byte, 4096)
	n, err := io.ReadFull(f, b)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	return Detect(b[:n]), nil
}

// verifyFile decodes a written picture again: the size must be w×h. It
// returns the metadata the source had and the file doesn't (FC-4, FC-5).
func verifyFile(path string, w, h int, src Meta) (lost []string, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var im image.Image
	var m Meta
	switch Detect(b) {
	case JPEG:
		im, err = jpeg.Decode(bytes.NewReader(b))
		m = jpegMeta(b)
	case PNG:
		im, err = png.Decode(bytes.NewReader(b))
		m = pngMeta(b)
	default:
		err = ErrUnknownFormat
	}
	if err != nil {
		return nil, err
	}
	if s := im.Bounds().Size(); s.X != w || s.Y != h {
		return nil, fmt.Errorf("%d×%d pixels instead of %d×%d", s.X, s.Y, w, h)
	}
	if len(src.Exif) > 0 && len(m.Exif) == 0 {
		lost = append(lost, exifTooLarge) // IM-7c
	}
	if len(src.XMP) > 0 && len(m.XMP) == 0 {
		lost = append(lost, xmpTooLarge) // IM-7c
	}
	if !bytes.Equal(src.ICC, m.ICC) {
		lost = append(lost, noProfile)
	}
	return lost, nil
}
