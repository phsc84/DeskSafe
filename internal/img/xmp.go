package img

import "regexp"

var (
	xmpOrientationAttr = regexp.MustCompile(`(tiff:Orientation\s*=\s*["'])\d(["'])`)
	xmpOrientationElem = regexp.MustCompile(`(<tiff:Orientation>)\s*\d\s*(</tiff:Orientation>)`)
	xmpGPSAttr         = regexp.MustCompile(`\s+exif:GPS[A-Za-z]+\s*=\s*("[^"]*"|'[^']*')`)
	xmpGPSElem         = regexp.MustCompile(`(?s)<exif:(GPS[A-Za-z]+)\b[^>]*?(?:/>|>.*?</exif:GPS[A-Za-z]+>)`)
)

// patchXMP sets tiff:Orientation to 1 (IM-7b) and, with stripGPS, removes
// the exif:GPS* properties (IM-7d), in attribute and element form.
func patchXMP(x []byte, stripGPS bool) []byte {
	if len(x) == 0 {
		return x
	}
	x = xmpOrientationAttr.ReplaceAll(x, []byte("${1}1${2}"))
	x = xmpOrientationElem.ReplaceAll(x, []byte("${1}1${2}"))
	if stripGPS {
		x = xmpGPSAttr.ReplaceAll(x, nil)
		x = xmpGPSElem.ReplaceAll(x, nil)
	}
	return x
}
