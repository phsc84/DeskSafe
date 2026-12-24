package pdf

import (
	"context"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// PageCount returns the number of pages of a PDF.
func PageCount(ctx context.Context, in string) (int, error) {
	pc, err := api.ReadContextFile(ctx, in)
	if err != nil {
		return 0, err
	}
	return pc.PageCount, nil
}
