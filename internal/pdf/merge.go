package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Merge concatenates inputs (in the given order) into out. With optimize,
// the result is also optimized losslessly, as Compress does at Lossless.
//
// It does what pdfcpu's own merging does, and before and after each file what that lacks: destinations keep
// their page (SF-40, SF-42), and layers their state (SF-43), and nothing says of all pages what was true of some.
func Merge(ctx context.Context, inputs []string, out string, optimize bool) error {
	if len(inputs) < 2 {
		return fmt.Errorf("merge needs at least two input files")
	}
	conf := plainConf()
	if optimize {
		conf = Config()
	}
	conf.Cmd = model.MERGECREATE
	all, err := readForMerge(ctx, inputs[0], conf)
	if err != nil {
		return err
	}
	if err := pdfcpu.EnsureOutlines(ctx, all, filepath.Base(inputs[0]), false); err != nil {
		return err
	}
	if err := onlyFirst(all); err != nil {
		return err
	}
	if all.XRefTable.Version() < model.V20 {
		all.EnsureVersionForWriting()
	}
	for _, in := range inputs[1:] {
		if err := appendFile(ctx, all, in, conf); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(in), err)
		}
	}
	if optimize {
		if err := optimizeContext(ctx, all); err != nil {
			return err
		}
	}
	return api.WriteContextFile(ctx, all, out)
}

// onlyFirst removes what holds for all pages of a document, but was only said of the first file's: that it is
// PDF/A (SF-50), what a screen reader reads, and the names of its pages (SF-53).
func onlyFirst(pc *model.Context) error {
	root, err := pc.Catalog()
	if err != nil {
		return err
	}
	for _, k := range []string{"Metadata", "StructTreeRoot", "MarkInfo", "PageLabels"} {
		delete(root, k)
	}
	return nil
}

func readForMerge(ctx context.Context, in string, conf *model.Configuration) (*model.Context, error) {
	f, err := os.Open(in)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return api.ReadAndValidate(ctx, f, conf)
}

// appendFile adds the pages of the file in to all, with what belongs to them.
func appendFile(ctx context.Context, all *model.Context, in string, conf *model.Configuration) error {
	pc, err := readForMerge(ctx, in, conf)
	if err != nil {
		return err
	}
	if all.XRefTable.Version() < model.V20 && pc.XRefTable.Version() == model.V20 {
		return pdfcpu.ErrUnsupportedVersion
	}
	if err := directDests(ctx, pc); err != nil {
		return err
	}
	from, err := layersOf(pc)
	if err != nil {
		return err
	}
	if err := ownNames(ctx, all, pc); err != nil {
		return err
	}
	if _, first := hasForm(all); first {
		if form, second := hasForm(pc); second {
			if err := dropScripts(ctx, pc, form); err != nil {
				return err
			}
		}
	}
	if err := pdfcpu.MergeXRefTables(ctx, filepath.Base(in), pc, all, false, false); err != nil {
		return err
	}
	return addLayers(all, from)
}

// ownNames gives what is listed in the catalog by name, such as attachments, another name in the list when all
// has the same one: pdfcpu would leave it out (SF-48). Two invoices have an attachment of the same name each.
// People see the name in the attachment itself, which stays. Destinations are pdfcpu's matter.
func ownNames(ctx context.Context, all, pc *model.Context) error {
	for kind, tree := range pc.Names {
		if kind == "Dests" || tree == nil || all.Names[kind] == nil {
			continue
		}
		taken := map[string]bool{}
		if err := all.Names[kind].Process(ctx, all.XRefTable, func(_ *model.XRefTable, k string, _ *types.Object) error {
			taken[k] = true
			return nil
		}); err != nil {
			return err
		}
		again := false
		own := &model.Node{}
		if err := tree.Process(ctx, pc.XRefTable, func(x *model.XRefTable, k string, v *types.Object) error {
			name := k
			for n := 2; taken[name]; n++ {
				name, again = fmt.Sprintf("%s (%d)", k, n), true
			}
			taken[name] = true
			return own.Add(ctx, x, name, *v, nil, nil)
		}); err != nil {
			return err
		}
		if again {
			pc.Names[kind] = own
		}
	}
	return nil
}

// directDests makes the destinations of the document independent of where its pages come and what names other
// files have: numbers of pages become references (SF-40), and names of the old kind, which stand in the catalog,
// become what they stand for (SF-42). pdfcpu keeps only one of several with the same name there; those of the
// newer kind it renames.
func directDests(ctx context.Context, pc *model.Context) error {
	found, err := findPageNumbers(ctx, pc)
	if err != nil {
		return err
	}
	if len(found) > 0 {
		refs, err := pageRefs(ctx, pc)
		if err != nil {
			return err
		}
		numbersToPages(found, refs)
	}
	root, err := pc.Catalog()
	if err != nil {
		return err
	}
	old, err := pc.DereferenceDict(root["Dests"])
	if err != nil || old == nil {
		return err
	}
	r := &oldNames{pc, old}
	for _, x := range pc.Table {
		if x != nil {
			r.replace(x.Object)
		}
	}
	delete(root, "Dests")
	return nil
}

// oldNames are named destinations of the old kind (PDF 1.1).
type oldNames struct {
	*model.Context
	dests types.Dict
}

// replace puts the destinations in the place of their names in o.
func (r *oldNames) replace(o types.Object) {
	switch o := o.(type) {
	case types.StreamDict:
		r.replace(o.Dict)
	case types.Array:
		for _, v := range o {
			r.replace(v)
		}
	case types.Dict:
		key := "Dest" // of a link or bookmark
		if s, ok := o["S"].(types.Name); ok && s == "GoTo" {
			key = "D"
		}
		if v, err := r.Dereference(o[key]); err == nil {
			if n, ok := v.(types.Name); ok {
				r.set(o, key, string(n))
			}
		}
		for _, v := range o {
			r.replace(v)
		}
	}
}

// set makes d lead to where name leads. Each gets an array of its own, as pdfcpu renumbers what is in it.
func (r *oldNames) set(d types.Dict, key, name string) {
	v, err := r.Dereference(r.dests[name])
	if in, ok := v.(types.Dict); err == nil && ok {
		v, err = r.Dereference(in["D"])
	}
	if a, ok := v.(types.Array); err == nil && ok {
		d[key] = a.Clone()
	} else { // leads nowhere, and must not lead to a page of another file
		delete(d, key)
	}
}
