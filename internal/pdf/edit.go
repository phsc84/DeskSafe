package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PageEdit is a page of the new file: its number in the old one, and by how
// many degrees it is turned clockwise (0, 90, 180 or 270).
type PageEdit struct {
	Page   int
	Rotate int
}

// Rearrange writes in to out containing exactly the given pages in the given
// order, so it covers sorting, deleting, turning and extracting in one step.
// Each page may appear at most once.
//
// It changes the page tree and keeps the rest of the document: bookmarks,
// attachments, forms, properties (SPEC-pdf PE-1). Nothing of a deleted page
// stays in the new file (PE-2). When a document can't be changed that way,
// a new one with its pages is changed instead; lost then names what the new
// file lacks (PE-4).
func Rearrange(ctx context.Context, in, out string, pages []PageEdit) (lost []string, err error) {
	pc, _, err := Read(ctx, in, model.NewDefaultConfiguration)
	if err != nil {
		return nil, err
	}
	if err := checkPages(pages, pc.PageCount); err != nil {
		return nil, err
	}
	n := pc.PageCount
	layers, unknown := layersOf(pc)
	if err = write(ctx, pc, out, pages); err == nil || ctx.Err() != nil {
		return nil, err
	}
	if layers != nil || unknown != nil { // a copy has no list of them and would show the hidden ones (SF-43)
		return nil, fmt.Errorf("the pages of this document can't be changed (%w), and a copy would show its hidden layers", err)
	}
	log.Printf("pages are copied, the document can't be changed: %v", err)
	return copyPages(ctx, in, out, n, pages)
}

// write is Rearrange for the document pc.
func write(ctx context.Context, pc *model.Context, out string, pages []PageEdit) error {
	pc.Configuration = plainConf()
	if err := rearrange(ctx, pc, pages); err != nil {
		return err
	}
	return writeSame(ctx, pc, out)
}

func checkPages(pages []PageEdit, n int) error {
	if len(pages) == 0 {
		return errors.New("at least one page must remain")
	}
	seen := make([]bool, n+1)
	for _, p := range pages {
		if p.Page < 1 || p.Page > n {
			return fmt.Errorf("page %d out of range (document has %d pages)", p.Page, n)
		}
		if seen[p.Page] {
			return fmt.Errorf("page %d listed more than once", p.Page)
		}
		if p.Rotate < 0 || p.Rotate > 270 || p.Rotate%90 != 0 {
			return fmt.Errorf("page %d can't be turned by %d degrees", p.Page, p.Rotate)
		}
		seen[p.Page] = true
	}
	return nil
}

// copyPages is Rearrange for a document of n pages whose page tree can't be changed. All pages are copied
// first and the copy is changed then: copying only some would take along what the others have in common with
// them, such as a list of all pictures (PE-2). When the copy can't be changed either, there is no new file.
func copyPages(ctx context.Context, in, out string, n int, pages []PageEdit) ([]string, error) {
	f, err := os.Open(in)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var all bytes.Buffer
	if err := api.Collect(ctx, f, &all, []string{fmt.Sprintf("1-%d", n)}, plainConf()); err != nil {
		return nil, err
	}
	pc, err := api.ReadAndValidate(ctx, bytes.NewReader(all.Bytes()), plainConf())
	if err != nil {
		return nil, err
	}
	if err := pc.EnsurePageCount(); err != nil {
		return nil, err
	}
	if pc.PageCount != n {
		return nil, fmt.Errorf("the copy has %d pages instead of %d", pc.PageCount, n)
	}
	if err := write(ctx, pc, out, pages); err != nil {
		return nil, err
	}
	return []string{"bookmarks", "attachments", "form fields", "document properties"}, nil
}

// editor changes the page tree of one document.
type editor struct {
	*model.Context
	pages  []page       // by page number, from 0
	gone   map[int]bool // object numbers of deleted pages and their widgets
	dests  map[string]types.Object
	oldSty types.Dict // the catalog's Dests (PDF 1.1)
	// what forms, patterns and fonts leave to the lists they are in, by object number (editresources.go)
	trimmed map[int]names
}

type page struct {
	d    types.Dict
	ref  types.IndirectRef
	keep bool
}

// rearrange is given a document that was validated once. A second time, pdfcpu takes metadata that it has seen
// for missing and removes them (SF-63).
func rearrange(ctx context.Context, pc *model.Context, edits []PageEdit) error {
	root, err := pc.Catalog()
	if err != nil {
		return err
	}
	e := &editor{Context: pc, gone: map[int]bool{}, trimmed: map[int]names{}}
	deleting := len(edits) < pc.PageCount
	for i := 1; i <= pc.PageCount; i++ {
		d, ref, inh, err := pc.PageDict(ctx, i, false)
		if err != nil {
			return err
		}
		if d == nil || ref == nil {
			return fmt.Errorf("page %d is missing", i)
		}
		if slices.ContainsFunc(e.pages, func(q page) bool { return q.ref == *ref }) { // changing one would change the other
			return errors.New("the page tree lists a page twice")
		}
		own(d, inh)
		e.pages = append(e.pages, page{d: d, ref: *ref})
	}

	refs := make([]types.IndirectRef, len(e.pages))
	for i, p := range e.pages {
		refs[i] = p.ref
	}
	found, err := findPageNumbers(ctx, pc)
	if err != nil {
		return err
	}
	numbersToPages(found, refs)

	tree := types.Dict{"Type": types.Name("Pages"), "Count": types.Integer(len(edits))}
	treeRef, err := pc.IndRefForNewObject(tree)
	if err != nil {
		return err
	}
	kids := make(types.Array, 0, len(edits))
	for _, x := range edits {
		p := &e.pages[x.Page-1]
		p.keep = true
		p.d["Parent"] = *treeRef
		if x.Rotate != 0 {
			r, err := pc.DereferenceInteger(p.d["Rotate"])
			if err != nil {
				return err
			}
			old := 0
			if r != nil {
				old = r.Value()
			}
			p.d["Rotate"] = types.Integer(((old+x.Rotate)%360 + 360) % 360)
		}
		kids = append(kids, p.ref)
	}

	if deleting || !slices.IsSortedFunc(edits, func(a, b PageEdit) int { return a.Page - b.Page }) {
		delete(root, "PageLabels")
		dropXFA(pc, root)
	}
	if deleting {
		if err := e.removeRest(ctx, root); err != nil {
			return err
		}
	}
	tree["Kids"] = kids
	root["Pages"] = *treeRef
	pc.PageCount = len(edits)
	return ctx.Err()
}

// own writes what a page inherits into the page itself.
func own(d types.Dict, inh *model.InheritedPageAttrs) {
	if d["Resources"] == nil && inh.Resources != nil {
		d["Resources"] = inh.Resources
	}
	if d["MediaBox"] == nil && inh.MediaBox != nil {
		d["MediaBox"] = inh.MediaBox.Array()
	}
	if d["CropBox"] == nil && inh.CropBox != nil {
		d["CropBox"] = inh.CropBox.Array()
	}
	if d["Rotate"] == nil && inh.Rotate != 0 {
		d["Rotate"] = types.Integer(inh.Rotate)
	}
}

// removeRest removes everything of the pages that aren't kept (PE-2). People
// delete pages to get rid of what is on them.
func (e *editor) removeRest(ctx context.Context, root types.Dict) error {
	if err := e.findGone(); err != nil {
		return err
	}
	if err := e.namedDests(ctx, root); err != nil {
		return err
	}
	if err := e.bookmarks(root); err != nil {
		return err
	}
	if err := e.form(root); err != nil {
		return err
	}
	if err := e.dropDests(ctx, root); err != nil {
		return err
	}
	if d := root["OpenAction"]; d != nil && e.toGone(d, true) {
		delete(root, "OpenAction")
	}
	// The structure tree and article threads can hold text of any page, and
	// PieceInfo and the thumbnail in the metadata pictures of one. (Title and
	// author are in the Info dictionary, too, which stays.)
	// The parts of a document for printing say who their pages are for.
	for _, k := range []string{"StructTreeRoot", "MarkInfo", "Threads", "PieceInfo", "SpiderInfo", "Metadata", "DPartRoot"} {
		delete(root, k)
	}
	for _, k := range []string{"IDS", "URLS"} { // captured web pages
		e.dropTree(root, k)
	}
	for _, x := range e.Table {
		if x != nil {
			dropStructureDests(x.Object)
		}
	}
	for _, p := range e.pages {
		if p.keep {
			delete(p.d, "B") // article beads
			delete(p.d, "StructParents")
			delete(p.d, "PieceInfo")
			delete(p.d, "DPart")
			e.annotations(p.d)
		} else {
			clear(p.d)
		}
	}
	for nr := range e.gone { // what still refers to them finds nothing
		if x, ok := e.FindTableEntryLight(nr); ok {
			x.Object = nil
		}
	}
	return nil
}

// findGone notes the deleted pages, with those of their annotations and contents that no other page has.
func (e *editor) findGone() error {
	kept := map[int]bool{} // annotations and content of the pages that stay
	for i := range e.pages {
		if p := &e.pages[i]; p.keep {
			if err := e.trimResources(p, i+1); err != nil {
				return err
			}
			for _, ref := range e.parts(p.d) {
				kept[ref] = true
			}
		}
	}
	for _, p := range e.pages {
		if p.keep {
			continue
		}
		e.gone[int(p.ref.ObjectNumber)] = true
		for _, ref := range e.parts(p.d) {
			if !kept[ref] {
				e.gone[ref] = true
			}
		}
	}
	return nil
}

// parts are the object numbers of a page's annotations and content.
func (e *editor) parts(d types.Dict) []int {
	var out []int
	add := func(o types.Object) {
		if r, ok := o.(types.IndirectRef); ok {
			out = append(out, int(r.ObjectNumber))
		}
	}
	for _, k := range []string{"Annots", "Contents"} {
		add(d[k])
		if a, err := e.DereferenceArray(d[k]); err == nil {
			for _, o := range a {
				add(o)
			}
		}
	}
	add(d["Thumb"])
	return out
}

// isGone reports whether o refers to something deleted.
func (e *editor) isGone(o types.Object) bool {
	r, ok := o.(types.IndirectRef)
	return ok && e.gone[int(r.ObjectNumber)]
}
