// Package pdf implements the PDF tools (merge, sort, delete, compress) on top
// of pdfcpu. It is UI-agnostic: the CLI and any future GUI call these functions.
package pdf

import (
	"context"
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func init() {
	// pdfcpu would otherwise create a config directory under the user profile
	// on first use. We want zero side effects outside the files we write.
	api.DisableConfigDir()
}

func newConf() *model.Configuration {
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed // real-world PDFs are messy
	return conf
}

// PageCount returns the number of pages of a PDF.
func PageCount(ctx context.Context, in string) (int, error) {
	pc, err := api.ReadContextFile(ctx, in)
	if err != nil {
		return 0, err
	}
	return pc.PageCount, nil
}

// Merge concatenates inputs (in the given order) into out.
func Merge(ctx context.Context, inputs []string, out string) error {
	if len(inputs) < 2 {
		return fmt.Errorf("merge needs at least two input files")
	}
	return api.MergeCreateFile(ctx, inputs, out, false, newConf())
}

// Reorder writes in to out with pages arranged as given by spec (see
// ParsePages). spec must list every page exactly once.
func Reorder(ctx context.Context, in, out, spec string) error {
	n, err := PageCount(ctx, in)
	if err != nil {
		return err
	}
	pages, err := ParsePages(spec, n)
	if err != nil {
		return err
	}
	if err := IsPermutation(pages, n); err != nil {
		return err
	}
	return api.CollectFile(ctx, in, out, intsToStrings(pages), newConf())
}

// Rearrange writes in to out containing exactly the given pages in the given
// order. Pages left out are dropped, so this covers sorting and deleting in
// one step (used by the GUI). Each page may appear at most once.
func Rearrange(ctx context.Context, in, out string, pages []int) error {
	n, err := PageCount(ctx, in)
	if err != nil {
		return err
	}
	if len(pages) == 0 {
		return fmt.Errorf("at least one page must remain")
	}
	seen := make([]bool, n+1)
	for _, p := range pages {
		if p < 1 || p > n {
			return fmt.Errorf("page %d out of range (document has %d pages)", p, n)
		}
		if seen[p] {
			return fmt.Errorf("page %d listed more than once", p)
		}
		seen[p] = true
	}
	return api.CollectFile(ctx, in, out, intsToStrings(pages), newConf())
}

// Reverse writes in to out with page order reversed.
func Reverse(ctx context.Context, in, out string) error {
	return Reorder(ctx, in, out, "last-1")
}

// DeletePages writes in to out without the pages given by spec.
func DeletePages(ctx context.Context, in, out, spec string) error {
	n, err := PageCount(ctx, in)
	if err != nil {
		return err
	}
	pages, err := ParsePages(spec, n)
	if err != nil {
		return err
	}
	uniq := map[int]bool{}
	for _, p := range pages {
		uniq[p] = true
	}
	if len(uniq) >= n {
		return fmt.Errorf("refusing to delete all %d pages", n)
	}
	return api.RemovePagesFile(ctx, in, out, intsToStrings(pages), newConf())
}
