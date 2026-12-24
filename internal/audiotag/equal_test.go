package audiotag

import (
	"slices"
	"strings"
)

// Equal reports whether a and b have the same content: fields (names
// compared exactly, in order), pictures, frames and items.
func Equal(a, b *Metadata) bool {
	if a.Vendor != b.Vendor || len(a.Fields) != len(b.Fields) || len(a.Pictures) != len(b.Pictures) ||
		len(a.Frames) != len(b.Frames) || len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Fields {
		if a.Fields[i].Name != b.Fields[i].Name || !slices.Equal(a.Fields[i].Values, b.Fields[i].Values) {
			return false
		}
	}
	for i := range a.Pictures {
		p, q := a.Pictures[i], b.Pictures[i]
		if p.Type != q.Type || p.MIME != q.MIME || p.Description != q.Description || string(p.Data) != string(q.Data) {
			return false
		}
	}
	for i := range a.Frames {
		if a.Frames[i].ID != b.Frames[i].ID || string(a.Frames[i].Data) != string(b.Frames[i].Data) {
			return false
		}
	}
	for i := range a.Items {
		if !strings.EqualFold(a.Items[i].Key, b.Items[i].Key) || string(a.Items[i].Value) != string(b.Items[i].Value) {
			return false
		}
	}
	return true
}
