package pdf

import (
	"bytes"
	"context"
	"regexp"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// writeSame writes pc, a changed document, to out. It is still the same document, so it keeps what it says of
// itself, above all when it was made: pdfcpu would write today's date (SF-63).
func writeSame(ctx context.Context, pc *model.Context, out string) error {
	pc.PreserveInfoDict = true
	changed := types.Dict{"ModDate": types.StringLiteral(types.DateString(time.Now())), "Producer": types.StringLiteral("pdfcpu " + model.VersionStr)}
	if pc.Info == nil {
		if !pc.XRefTable.PDF20() { // there XMP says it
			ref, err := pc.IndRefForNewObject(changed)
			if err != nil {
				return err
			}
			pc.Info = ref
		}
	} else if d, err := pc.DereferenceDict(*pc.Info); err != nil {
		return err
	} else if d != nil {
		for k, v := range changed {
			d[k] = v
		}
	}
	if err := removeMark(pc); err != nil {
		return err
	}
	return api.WriteContextFile(ctx, pc, out)
}

// mark is what XMP says of PDF/A, as attributes and as elements.
var mark = regexp.MustCompile(`(?s)\spdfaid:\w+\s*=\s*(?:"[^"]*"|'[^']*')|<pdfaid:(\w+)[^>]*>[^<]*</pdfaid:\w+\s*>`)

// removeMark takes the mark as PDF/A out of the XMP metadata, as nobody checks the new file for it (SF-50). If
// that can't be done, the metadata goes.
func removeMark(pc *model.Context) error {
	root, err := pc.Catalog()
	if err != nil || root["Metadata"] == nil {
		return err
	}
	xmp, ok := metadata(pc, root)
	if ok && !bytes.Contains(xmp, []byte(pdfaPart)) {
		return nil
	}
	xmp = mark.ReplaceAll(xmp, nil)
	delete(root, "Metadata")
	if !ok || bytes.Contains(xmp, []byte(pdfaPart)) {
		return nil
	}
	sd, err := pc.NewStreamDictForBuf(xmp)
	if err != nil {
		return err
	}
	sd.InsertName("Type", "Metadata")
	sd.InsertName("Subtype", "XML")
	if err := sd.Encode(); err != nil {
		return err
	}
	ref, err := pc.IndRefForNewObject(*sd)
	if err != nil {
		return err
	}
	root["Metadata"] = *ref
	return nil
}
