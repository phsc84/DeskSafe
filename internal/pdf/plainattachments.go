package pdf

import (
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// plainAttachments removes the files in a document, which PDF/A-2 doesn't allow unless they are PDF/A themselves.
// Ghostscript would keep them (SF-142).
func plainAttachments(pc *model.Context) (removed bool) {
	if pc.Names["EmbeddedFiles"] != nil { // pdfcpu writes the list from here
		delete(pc.Names, "EmbeddedFiles")
		removed = true
	}
	pinned := map[int]bool{} // notes that hold a file, by object number
	for nr, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		if d, ok := x.Object.(types.Dict); ok && holdsFile(d) {
			pinned[nr] = true
		}
	}
	var walk func(o types.Object, depth int)
	walk = func(o types.Object, depth int) {
		if depth > 50 {
			return
		}
		switch o := o.(type) {
		case types.StreamDict:
			walk(o.Dict, depth+1)
		case types.Array:
			for _, v := range o {
				walk(v, depth+1)
			}
		case types.Dict:
			removed = withoutFiles(o) || removed
			for k, v := range o {
				if list, ok := v.(types.Array); ok && k == "Annots" {
					o[k] = withoutPinned(list, pinned)
				}
				walk(o[k], depth+1)
			}
		}
	}
	for _, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		if list, ok := x.Object.(types.Array); ok { // notes of a page in an object of its own
			x.Object = withoutPinned(list, pinned)
		}
		walk(x.Object, 0)
	}
	return removed
}

func withoutFiles(d types.Dict) (changed bool) {
	for _, k := range []string{"EmbeddedFiles", "EF", "AF", "Collection"} {
		if d[k] != nil {
			delete(d, k)
			changed = true
		}
	}
	return changed
}

func holdsFile(d types.Dict) bool {
	kind := d.Subtype()
	return kind != nil && *kind == "FileAttachment" && d["Rect"] != nil
}

// withoutPinned returns a list of notes without those that hold a file.
func withoutPinned(list types.Array, pinned map[int]bool) types.Array {
	return slices.DeleteFunc(slices.Clone(list), func(o types.Object) bool {
		switch o := o.(type) {
		case types.IndirectRef:
			return pinned[int(o.ObjectNumber)]
		case types.Dict:
			return holdsFile(o)
		}
		return false
	})
}
