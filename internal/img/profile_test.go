package img

import (
	"bytes"
	"image"
	"testing"
)

// IM-6: a profile is copied unchanged, unless it is for other pixels than
// the output's: a greyscale or CMYK JPEG becomes RGB.
func TestProfileOfOtherColourSpace(t *testing.T) {
	profile := func(space string) []byte {
		b := make([]byte, 200)
		copy(b[16:], space)
		copy(b[36:], "acsp")
		return b
	}
	for space, kept := range map[string]bool{"RGB ": true, "GRAY": false, "CMYK": false} {
		for _, format := range []string{"jpeg", "png"} {
			p := &Picture{Image: image.NewNRGBA(image.Rect(0, 0, 8, 8)), Format: JPEG, Opaque: true, Meta: Meta{ICC: profile(space)}}
			out, err := Process(p, Options{Tool: Convert, Format: format, Quality: 90})
			if err != nil {
				t.Fatal(err)
			}
			m := jpegMeta(out.Data)
			if format == "png" {
				m = pngMeta(out.Data)
			}
			if got := bytes.Equal(m.ICC, p.Meta.ICC); got != kept {
				t.Errorf("%s to %s: kept %v, want %v", space, format, got, kept)
			}
			if (out.Note == "") != kept {
				t.Errorf("%s to %s: note %q", space, format, out.Note)
			}
		}
	}
}
