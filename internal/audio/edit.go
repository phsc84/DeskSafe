package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig for covers (ED-6)
	_ "image/png"
	"io"
	"slices"
	"strings"

	"github.com/phsc84/desksafe/internal/audiotag"
)

// MaxPicture is the largest picture Edit tags adds (AT-9a, ED-6): the
// limit of a FLAC PICTURE block.
const MaxPicture = 16 << 20

// FieldEdit sets a field to values; no values removes it (ED-2, ED-3).
type FieldEdit struct {
	Name   string
	Values []string
}

// Edit is what Edit tags changes in one file. Everything else stays as it
// is (ED-8, AT-11).
type Edit struct {
	Fields         []FieldEdit
	RemovePictures bool     // remove all pictures (ED-6)
	RemoveTypes    []uint8  // remove the pictures of these types
	Cover          *Picture // set as the front cover, replacing front covers
}

// Picture is a cover chosen for Edit tags.
type Picture = audiotag.Picture

// ErrFieldName is a field name ED-3 doesn't allow.
var ErrFieldName = errors.New("field names may have letters, digits, spaces and _, at most 64")

// FieldName checks and normalises a field name (ED-3): upper case,
// letters, digits, space and _, at most 64 characters.
func FieldName(name string) (string, error) {
	n := strings.ToUpper(strings.TrimSpace(name))
	if n == "" || len(n) > 64 {
		return "", ErrFieldName
	}
	for _, r := range n {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ' || r == '_') {
			return "", ErrFieldName
		}
	}
	return n, nil
}

// LoadCover checks picture data for ED-6: JPEG or PNG, at most MaxPicture,
// with its size in pixels for the FLAC PICTURE block.
func LoadCover(data []byte) (*Picture, error) {
	if len(data) > MaxPicture {
		return nil, errors.New("the picture is larger than 16 MB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" && format != "png" {
		return nil, errors.New("only JPEG and PNG pictures can be used")
	}
	p := &Picture{Type: audiotag.PictureFront, MIME: "image/" + format, Data: data,
		Width: uint32(cfg.Width), Height: uint32(cfg.Height), Depth: 24}
	if format == "png" {
		p.Depth = 32
	}
	return p, nil
}

// EditPlan applies e to f's tags. The file keeps its tag types and ID3v2
// version (ED-9, as RG-6a). changed is false when the result is what the
// file has already.
func EditPlan(f *audiotag.File, e Edit, t TagOptions) (audiotag.Plan, bool, error) {
	fields := make([]FieldEdit, 0, len(e.Fields))
	for _, fe := range e.Fields {
		name, err := FieldName(fe.Name)
		if err != nil {
			return audiotag.Plan{}, false, fmt.Errorf("%w: %q", err, fe.Name)
		}
		var values []string
		for _, v := range fe.Values {
			if v = strings.TrimSpace(v); v != "" {
				values = append(values, v)
			}
		}
		fields = append(fields, FieldEdit{Name: name, Values: values})
	}
	p := keepPlan(f, t, func(m *audiotag.Metadata) {
		e.pictures(m)
		for _, fe := range fields {
			m.Set(fe.Name, fe.Values...)
		}
	})
	return p, !f.Matches(p), nil
}

// pictures applies what e does to the pictures of a tag (ED-6).
func (e Edit) pictures(m *audiotag.Metadata) {
	if e.RemovePictures {
		m.Pictures = nil
	}
	if len(e.RemoveTypes) > 0 {
		m.Pictures = slices.DeleteFunc(m.Pictures, func(p audiotag.Picture) bool { return slices.Contains(e.RemoveTypes, p.Type) })
	}
	if e.Cover != nil {
		m.Pictures = slices.DeleteFunc(m.Pictures, func(p audiotag.Picture) bool { return p.Type == audiotag.PictureFront })
		c := *e.Cover
		c.Type = audiotag.PictureFront
		m.Pictures = slices.Insert(m.Pictures, 0, c)
	}
}

// EditTags is the Change of Save (ED-7).
func EditTags(e Edit, t TagOptions) Change {
	return func(_ context.Context, _ io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		return EditPlan(f, e, t)
	}
}
