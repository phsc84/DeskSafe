package pdf

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// What a document says of itself stands in its Info dictionary and in its XMP metadata, mostly the same in both.
// Where only the dictionary stays, or only some entries of it, the rest goes without a word, such as a copyright or
// the number of a case (SF-60, SF-63).

// Usual are the entries of the Info dictionary that stay, or that only say which program wrote the file.
var Usual = map[string]bool{"Title": true, "Author": true, "Subject": true, "Keywords": true, "Creator": true, "Producer": true,
	"CreationDate": true, "ModDate": true, "Trapped": true, "SourceModified": true, "PTEX.Fullbanner": true,
	"GTS_PDFXVersion": true, "GTS_PDFXConformance": true, "AAPL:Keywords": true}

// usualXMP are the properties of XMP that only say how and by which program the file was made, by namespace; the
// empty name stands for all of it. The value is the entry of the Info dictionary that has the same; without that
// entry the property is lost.
var usualXMP = map[string]map[string]string{
	"http://purl.org/dc/elements/1.1/": {"title": "Title", "creator": "Author", "description": "Subject", "subject": "Keywords",
		"date": "", "format": "", "language": ""},
	"http://ns.adobe.com/pdf/1.3/":           {"Keywords": "Keywords", "Producer": "", "PDFVersion": "", "Trapped": ""},
	"http://ns.adobe.com/xap/1.0/":           {"CreateDate": "CreationDate", "ModifyDate": "", "MetadataDate": "", "CreatorTool": "", "Thumbnails": ""},
	"http://ns.adobe.com/xap/1.0/mm/":        {"": ""},
	"http://ns.adobe.com/xap/1.0/t/pg/":      {"": ""},
	"http://www.aiim.org/pdfa/ns/id/":        {"": ""},
	"http://www.aiim.org/pdfa/ns/extension/": {"": ""},
	"http://www.aiim.org/pdfua/ns/id/":       {"": ""},
	"http://www.npes.org/pdfx/ns/id/":        {"": ""},
}

const pdfx = "http://ns.adobe.com/pdfx/1.3/" // the entries of the Info dictionary that are no usual ones

// Properties are the entries of the document's Info dictionary, as text.
func Properties(pc *model.Context) (map[string]string, error) {
	info := map[string]string{}
	if pc.Info == nil {
		return info, nil
	}
	d, err := pc.DereferenceDict(*pc.Info)
	for k, o := range d {
		info[k] = textOf(pc, o)
	}
	return info, err
}

// textOf is the text of an entry; something else than text counts as one, too.
func textOf(pc *model.Context, o types.Object) string {
	v, err := pc.Dereference(o)
	if err != nil {
		return "?"
	}
	switch v.(type) {
	case nil:
		return ""
	case types.StringLiteral, types.HexLiteral:
		s, err := pc.DereferenceText(v)
		if err != nil {
			return "?"
		}
		return strings.Trim(s, " \t\r\n\x00")
	}
	return "?"
}

// valueOf reads the element that begins with start to its end and returns all text in it, also that of attributes.
func valueOf(d *xml.Decoder, start xml.StartElement) (string, error) {
	var b strings.Builder
	for t, depth := xml.Token(start), 0; ; {
		switch t := t.(type) {
		case xml.StartElement:
			depth++
			for _, a := range t.Attr {
				if a.Name.Local != "lang" && a.Name.Local != "parseType" && !declares(a) {
					b.WriteString(a.Value)
				}
			}
		case xml.EndElement:
			if depth--; depth == 0 {
				return b.String(), nil
			}
		case xml.CharData:
			b.Write(t)
		}
		var err error
		if t, err = d.Token(); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return "", err
		}
	}
}

const rdf = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"

// MoreInXMP reports whether XMP has a property that isn't usual, or one that should be in info and isn't.
func MoreInXMP(xmp []byte, info map[string]string) (bool, error) {
	if len(bytes.Trim(xmp, " \t\r\n\x00")) == 0 {
		return false, nil
	}
	d := xml.NewDecoder(bytes.NewReader(xmp))
	for {
		t, err := d.Token()
		if err != nil { // also at the end: XMP has an element RDF
			return false, err
		}
		if s, ok := t.(xml.StartElement); ok && s.Name == (xml.Name{Space: rdf, Local: "RDF"}) {
			return eachIn(d, func(s xml.StartElement) (bool, error) {
				if s.Name != (xml.Name{Space: rdf, Local: "Description"}) {
					return true, nil
				}
				return moreInDescription(d, s, info)
			})
		}
	}
}

// moreInDescription is MoreInXMP for the element start, a description, which has properties as attributes and as
// elements.
func moreInDescription(d *xml.Decoder, start xml.StartElement, info map[string]string) (bool, error) {
	for _, a := range start.Attr {
		about := a.Name.Space == rdf || a.Name.Local == "about"
		if !about && !declares(a) && lost(a.Name, a.Value, info) {
			return true, nil
		}
	}
	return eachIn(d, func(s xml.StartElement) (bool, error) {
		value, err := valueOf(d, s)
		return err != nil || lost(s.Name, value, info), err
	})
}

// eachIn calls f for the elements in the one that d is in, until f returns true or an error. f reads them to
// their end.
func eachIn(d *xml.Decoder, f func(xml.StartElement) (bool, error)) (bool, error) {
	for {
		t, err := d.Token()
		if err != nil {
			return false, err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if found, err := f(t); found || err != nil {
				return found, err
			}
		case xml.EndElement:
			return false, nil
		}
	}
}

// declares reports whether an attribute only declares a prefix.
func declares(a xml.Attr) bool { return a.Name.Space == "xmlns" || a.Name.Local == "xmlns" }

// lost reports whether info lacks a property of XMP.
func lost(n xml.Name, value string, info map[string]string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	if n.Space == pdfx {
		return !Usual[n.Local] && info[n.Local] == ""
	}
	names := usualXMP[n.Space]
	if _, all := names[""]; all {
		return false
	}
	entry, known := names[n.Local]
	if entry == "Title" && strings.Trim(value, " '") == "Untitled" { // Ghostscript writes this when there is none
		return false
	}
	return !known || entry != "" && info[entry] == ""
}
