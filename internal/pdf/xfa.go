package pdf

import (
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// An XFA form is in a PDF twice: as the usual fields, and in a format that only programs of Adobe show, and then in
// the place of the pages. Some have only the latter, and one page that says "Please wait" to all other programs.

// xfaForm returns the document's form if it has an XFA part, and whether that is all there is of it.
func xfaForm(pc *model.Context, root types.Dict) (form types.Dict, only bool) {
	form, err := pc.DereferenceDict(root["AcroForm"])
	if err != nil || form["XFA"] == nil {
		return nil, false
	}
	fields, err := pc.DereferenceArray(form["Fields"])
	drawn, _ := pc.DereferenceBoolean(root["NeedsRendering"], model.V10)
	return form, err != nil || len(fields) == 0 || drawn != nil && drawn.Value()
}

// dropXFA removes the XFA part of a form when the pages aren't those it was made for: Adobe Reader would show the
// form in the place of all pages, those of other files as well (SF-71). The fields stay, with their values.
func dropXFA(pc *model.Context, root types.Dict) {
	form, _ := xfaForm(pc, root)
	if form == nil {
		return
	}
	delete(root, "NeedsRendering")
	delete(form, "XFA")
	if fields, err := pc.DereferenceArray(form["Fields"]); err == nil && len(fields) == 0 {
		delete(root, "AcroForm")
		pc.Form = nil
	}
}
