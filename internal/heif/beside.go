package heif

import "bytes"

// What a HEIC file has beside the pixels of its picture.

const xmpType = "application/rdf+xml"

// metadata finds the Exif and XMP items describing the primary image
// (IM-7). Errors in metadata don't stop decoding: the item is skipped and
// Unreadable says so (SF-58).
func (f *file) metadata(primary uint32, im *Image) {
	describes := func(id uint32) bool {
		tos, ok := f.refs["cdsc"][id]
		if !ok {
			return true // no reference: assume it's the primary's
		}
		for _, to := range tos {
			if to == primary {
				return true
			}
		}
		return false
	}
	for _, id := range f.order {
		it := f.items[id]
		switch {
		case it.typ == "Exif" && im.Exif == nil && describes(id):
			data, err := f.itemData(it)
			im.Exif = exifOf(data)
			im.Unreadable = im.Unreadable || err != nil || im.Exif == nil && len(data) > 0
		case it.typ == "mime" && it.contentType == xmpType && im.XMP == nil && describes(id):
			data, err := f.itemData(it)
			im.XMP = bytes.Clone(data)
			im.Unreadable = im.Unreadable || err != nil
		}
	}
}

// exifOf is the TIFF structure in the data of an Exif item, nil if there is none.
func exifOf(data []byte) []byte {
	if len(data) < 4 {
		return nil
	}
	off := uint64(be32(data)) + 4
	if off+8 > uint64(len(data)) {
		return nil
	}
	tiff := data[off:]
	if !bytes.HasPrefix(tiff, []byte("II*\x00")) && !bytes.HasPrefix(tiff, []byte("MM\x00*")) {
		return nil
	}
	return bytes.Clone(tiff)
}

// extra is how many bytes there are in boxes that don't belong to a picture, as the proof of its origin (C2PA).
func extra(top []box) (n int) {
	for _, b := range top {
		switch b.typ {
		case "ftyp", "meta", "mdat", "free", "skip", "wide":
		default:
			n += len(b.data)
		}
	}
	return n
}

// unknownItems is how many bytes the file has in items that are neither pictures nor metadata.
func (f *file) unknownItems() (n int) {
	for _, it := range f.items {
		if it.typ == "uri " || it.typ == "mime" && it.contentType != xmpType {
			data, _ := f.itemData(it)
			n += len(data)
		}
	}
	return n
}

// others counts the pictures that stand for themselves beside the primary image: no thumbnails, no depth or
// gain maps, no parts of another one, none that are marked as hidden.
func (f *file) others() int {
	part := map[uint32]bool{f.primary: true}
	for from := range f.refs["thmb"] {
		part[from] = true
	}
	for from := range f.refs["auxl"] {
		part[from] = true
	}
	for _, tos := range f.refs["dimg"] {
		for _, to := range tos {
			part[to] = true
		}
	}
	n := 0
	for id, it := range f.items {
		switch it.typ {
		case "hvc1", "hev1", "grid", "iden", "iovl", "av01", "avc1", "jpeg":
			if !it.hidden && !part[id] {
				n++
			}
		}
	}
	return n
}
