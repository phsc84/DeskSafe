package img

import (
	"bytes"
	"regexp"
	"strings"
)

// The properties with the location: exif:GPSLatitude and the like, and what cameras write in namespaces of
// their own, e.g. drone-dji:GpsLatitude or HomeLatitude, and geo:lat.
const xmpGPS = `[\w.-]+:(?i:GPS\w*|\w*Latitude\w*|\w*Longitude\w*|lat|long?)`

// xmpPlaces are the properties with the name of a place. Lightroom looks up the address of a photo's location and
// writes it there by itself (SF-79). The first two hold some of the others.
var xmpPlaces = []string{"LocationCreated", "LocationShown", "Location", "LocationName", "LocationId", "Sublocation", "City",
	"State", "ProvinceState", "Country", "CountryCode", "CountryName", "WorldRegion", "shotLocation", "coverage"}

var (
	xmpPlaceElems = func() (all []*regexp.Regexp) {
		for _, name := range xmpPlaces { // one by one, as each has to end with its own name
			name = `[\w.-]+:` + name
			all = append(all, regexp.MustCompile(`(?s)<`+name+`(?:\s[^>]*?)?(?:/>|>.*?</`+name+`\s*>)`))
		}
		return all
	}()
	xmpPlaceAttr = regexp.MustCompile(`\s+[\w.-]+:(?:` + strings.Join(xmpPlaces, "|") + `)\s*=\s*("[^"]*"|'[^']*')`)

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
		for _, attrs := range []*regexp.Regexp{xmpGPSAttr, xmpPlaceAttr} {
			x = attrs.ReplaceAllFunc(x, func(attr []byte) []byte {
				if bytes.HasPrefix(bytes.TrimSpace(attr), []byte("xmlns:")) { // declares a prefix with such a name
					return attr
				}
				return nil
			})
		}
		for _, elem := range xmpPlaceElems {
			x = elem.ReplaceAll(x, nil)
		}
		x = xmpGPSElem.ReplaceAll(x, nil)
	}
	return x
}
