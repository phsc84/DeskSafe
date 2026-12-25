package pdfa

import "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

// Ghostscript stores pictures anew, except a JPEG whose colours it doesn't have to convert. By itself it makes a JPEG
// of modest quality of every photo and scan, also of one that was stored without loss (SF-88).
const (
	// withoutLoss is for a document with such a picture.
	withoutLoss = "<< /AutoFilterColorImages false /ColorImageFilter /FlateEncode " +
		"/AutoFilterGrayImages false /GrayImageFilter /FlateEncode >> setdistillerparams\n"
	// goodJPEG is for one that only has JPEGs, which would be many times as large without loss: the quality that
	// Ghostscript uses for printing houses, and colours as fine as the brightness.
	goodJPEG = "<< /ColorACSImageDict << /QFactor 0.15 /Blend 1 /HSamples [1 1 1 1] /VSamples [1 1 1 1] >> " +
		"/GrayACSImageDict << /QFactor 0.15 /Blend 1 /HSamples [1 1 1 1] /VSamples [1 1 1 1] >> >> setdistillerparams\n"
)

// lossless reports whether sd is a picture that isn't a JPEG. JPEG 2000 can be without loss, and what has only one
// bit for each pixel never becomes a JPEG.
func lossless(sd types.StreamDict) bool {
	if kind := sd.Subtype(); kind == nil || *kind != "Image" {
		return false
	}
	if bits := sd.Dict.IntEntry("BitsPerComponent"); bits != nil && *bits == 1 {
		return false
	}
	if stencil := sd.Dict.BooleanEntry("ImageMask"); stencil != nil && *stencil {
		return false
	}
	n := len(sd.FilterPipeline)
	return n == 0 || sd.FilterPipeline[n-1].Name != "DCTDecode"
}
