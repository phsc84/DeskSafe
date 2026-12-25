package pdf

import (
	"context"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// save writes pc to out.
func save(ctx context.Context, pc *model.Context, out string) error {
	for _, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		if d, ok := x.Object.(types.Dict); ok {
			if err := wholeSignature(pc, d); err != nil {
				return err
			}
		}
	}
	return api.WriteContextFile(ctx, pc, out)
}

// wholeSignature adds what a digital signature may lack, but pdfcpu relies on when it writes one; without it, no
// signed file of some programs could be changed (SF-75). A signature isn't valid in the new file in any case.
func wholeSignature(pc *model.Context, d types.Dict) (err error) {
	if kind := d.Type(); (kind == nil || *kind != "Sig") && (d["Contents"] == nil || d["ByteRange"] == nil) {
		return nil
	}
	for k, v := range d {
		if d[k], err = pc.Dereference(v); err != nil {
			return err
		}
	}
	for k, v := range map[string]types.Object{"Type": types.Name("Sig"), "Filter": types.Name("Adobe.PPKLite"),
		"SubFilter": types.Name("adbe.pkcs7.detached"), "Contents": types.HexLiteral("00"),
		"ByteRange": types.NewIntegerArray(0, 0, 0, 0)} {
		if d[k] == nil {
			d[k] = v
		}
	}
	return nil
}
