package img

import (
	"bytes"
	"regexp"
)

// The properties with the location: exif:GPSLatitude and the like, and what cameras write in namespaces of
// their own, e.g. drone-dji:GpsLatitude or HomeLatitude, and geo:lat.
const xmpGPS = `[\w.-]+:(?i:GPS\w*|\w*Latitude\w*|\w*Longitude\w*|lat|long?)`

var (
	xmpOrientationAttr = regexp.MustCompile(`(tiff:Orientation\s*=\s*["'])\d(["'])`)
	xmpOrientationElem = regexp.MustCompile(`(<tiff:Orientation>)\s*\d\s*(</tiff:Orientation>)`)
	xmpGPSAttr         = regexp.MustCompile(`\s+` + xmpGPS + `\s*=\s*("[^"]*"|'[^']*')`)
	xmpGPSElem         = regexp.MustCompile(`(?s)<` + xmpGPS + `\b[^>]*?(?:/>|>.*?</` + xmpGPS + `\s*>)`)
)

// patchXMP sets tiff:Orientation to 1 (IM-7b) and, with stripGPS, removes
// the properties with the location (IM-7d), in attribute and element form.
func patchXMP(x []byte, stripGPS bool) []byte {
	if len(x) == 0 {
		return x
	}
	x = xmpOrientationAttr.ReplaceAll(x, []byte("${1}1${2}"))
	x = xmpOrientationElem.ReplaceAll(x, []byte("${1}1${2}"))
	if stripGPS {
		x = xmpGPSAttr.ReplaceAllFunc(x, func(attr []byte) []byte {
			if bytes.HasPrefix(bytes.TrimSpace(attr), []byte("xmlns:")) { // declares a prefix with such a name
				return attr
			}
			return nil
		})
		x = xmpGPSElem.ReplaceAll(x, nil)
	}
	return x
}
