package app

import (
	"context"
	"path/filepath"
	"strconv"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
)

var levels = []struct{ option, note string }{
	{"lossless", "Pictures stay as they are; only the structure of the file is optimized. It looks exactly the same."},
	{"light", "Slightly smaller file: JPEG pictures are saved again with quality 85, at most 3600 px" + otherPictures},
	{"medium", "Smaller file: JPEG pictures are saved again with quality 75, at most 2400 px" + otherPictures},
	{"strong", "Smallest file: JPEG pictures are saved again with quality 55, at most 1600 px" + otherPictures},
}

const otherPictures = ". Others, and those in print colours, stay as they are."

func newCompress(c common) page {
	p := &batchPage{common: c, noun: "PDFs", unit: "file", runText: "Com&press"}
	p.init()
	level := p.remembered("level", "medium", "lossless", "light", "medium", "strong")
	p.folder = newFolderMode(&p.common, compressPDFWork, func(*folderMode) (folderrun.Tool, error) {
		lv, err := pdf.ParseLevel(level)
		return p.a.core.CompressTool(lv), err
	})
	p.single = func() bool { return len(p.usable()) == 1 }
	p.top = func(s *view.Screen) []view.Block {
		s.Title, s.Desc = "Compress PDFs", "Make PDFs smaller. Pictures are only replaced when the result is smaller."+originalsStay(p.folder)
		if p.single() {
			p.runText = "Com&press…"
		} else {
			p.runText = "Com&press"
		}
		note := ""
		for _, l := range levels {
			if l.option == level {
				note = l.note
			}
		}
		return []view.Block{p.folder.source(), view.Row{ID: "level", Items: []view.Item{view.Label{Text: "&Quality of pictures"}, view.Field{ID: "level", Kind: view.Radio, Value: level,
			Set:     func(v string) { level = v; p.remember(map[string]string{"level": v}) },
			Options: []view.Option{{Value: "lossless", Text: "Unchanged"}, {Value: "light", Text: "High (85)"}, {Value: "medium", Text: "Medium (75, recommended)"}, {Value: "strong", Text: "Low (55)"}}}}},
			view.Text{ID: "note", Text: note, Quiet: true}}
	}
	p.run = func(files []*entry, dir string) {
		lv, err := pdf.ParseLevel(level)
		if err != nil {
			p.fail("The PDF couldn't be compressed.", err)
			return
		}
		if len(files) == 1 {
			p.compressOne(files[0], lv)
			return
		}
		l := pdfsOf(files)
		p.runAll(files, "compressed", func(ctx context.Context, report func(core.Progress)) (core.Batch, error) {
			return p.a.core.CompressAll(ctx, l, dir, lv, report)
		})
	}
	return p
}

// compressOne asks for the name of the new file and tells more about the result (CP-3, CP-4, CP-6).
func (p *batchPage) compressOne(e *entry, level pdf.Level) {
	f := e.pdf
	var r core.Compressed
	p.save("Save compressed PDF", core.Suggest(f.Path, "compressed"), "The PDF couldn't be compressed.",
		job{text: "Compressing…", progress: func(g core.Progress) string {
			return when(g.Total > 1, count(g.Done)+" of "+plural(g.Total, "picture"))
		}},
		func(ctx context.Context, out string, report func(core.Progress)) (err error) {
			r, err = p.a.core.Compress(ctx, f, out, level, report)
			return err
		},
		func(out string, took time.Duration) {
			e.result = &img.FileResult{Name: f.Name(), Output: filepath.Base(out), After: r.After}
			p.ok(join(" · ", size(r.Before)+" → "+size(r.After)+" ("+change(r.Before, r.After)+")", count(r.Rewritten)+" of "+plural(r.Seen, "image")+" re-encoded",
				duration(took), when(r.After >= r.Before, "already well optimized")), "", out, true)
		})
}

// pictureOptions are what the pages for pictures offer.
type pictureOptions struct {
	format, quality, percent, level string
	gps                             bool // Remove location; never remembered (AR-9)
}

func (o *pictureOptions) of(tool string) img.Options {
	q, _ := strconv.Atoi(o.quality)
	n, _ := strconv.Atoi(o.percent)
	return img.Options{Tool: tool, Format: o.format, Quality: q, Percent: n, Level: o.level, StripGPS: o.gps}
}

const (
	gpsText = "Remove location (&GPS)"
	gpsTip  = "Removes the location and the city and country from EXIF and XMP, and the camera's own data, as it can have them too (not that of iPhones). Titles and keywords stay."
)

func newPictures(c common) page {
	p := &batchPage{common: c, noun: "pictures", unit: "picture"}
	p.init()
	o := &pictureOptions{format: p.remembered("format", "jpeg", "jpeg", "png"), quality: p.remembered("quality", "90", "90", "80", "70"),
		percent: "50", level: p.remembered("level", "light", "light", "medium", "strong")}
	if v := c.a.env.Options["resize"]["percent"]; validPercent(v) {
		o.percent = v
	}
	keep := func(names ...string) {
		all := map[string]string{"format": o.format, "quality": o.quality, "percent": o.percent, "level": o.level}
		m := map[string]string{}
		for _, n := range names {
			m[n] = all[n]
		}
		p.remember(m)
	}
	gps := view.Field{ID: "gps", Kind: view.Check, Text: gpsText, Tip: gpsTip, Set: func(v string) { o.gps = v == view.On }}
	verb := ""
	smaller := func(*folderMode) (folderrun.Tool, error) { return core.SmallerTool(o.of(c.tool.id)), nil }
	switch c.tool.id {
	case "convert":
		verb, p.runText = "converted", "Con&vert"
		p.folder = newFolderMode(&p.common, convertWork, func(m *folderMode) (folderrun.Tool, error) { return core.ConvertTool(o.of(img.Convert), m.all) })
		p.top = func(s *view.Screen) []view.Block {
			s.Title, s.Desc = "Convert pictures", "Turn iPhone HEIC, WebP and other pictures into JPEG or PNG."+originalsStay(p.folder)
			items := []view.Item{view.Label{Text: "Format"}, view.Field{ID: "format", Kind: view.Radio, Value: o.format,
				Set:     func(v string) { o.format = v; keep("format", "quality"); p.folder.rescan() },
				Options: []view.Option{{Value: "jpeg", Text: "&JPEG"}, {Value: "png", Text: "P&NG"}}},
				view.Label{Text: "&Quality"}, view.Field{ID: "quality", Kind: view.Radio, Value: o.quality, Disabled: o.format == "png", // CV-2
					Set:     func(v string) { o.quality = v; keep("format", "quality") },
					Options: []view.Option{{Value: "90", Text: "High (90)"}, {Value: "80", Text: "Medium (80)"}, {Value: "70", Text: "Low (70)"}}}}
			g := gps
			g.Value = view.Checked(o.gps)
			return []view.Block{p.folder.source(), view.Row{ID: "options", Items: append(items, g)}}
		}
	case "resize":
		verb, p.runText = "resized", "Re&size"
		p.ready = func() bool { return validPercent(o.percent) }
		p.folder = newFolderMode(&p.common, resizeWork, smaller)
		p.folder.ready = p.ready
		p.top = func(s *view.Screen) []view.Block {
			s.Title, s.Desc = "Resize pictures", "Make pictures smaller in proportion; nothing is cut off."+originalsStay(p.folder)
			after := ""
			if l := p.usable(); len(l) > 0 && p.ready() && !p.folder.on { // RS-2
				n, _ := strconv.Atoi(o.percent)
				w, h := img.ResizedSize(l[0].pic.Width, l[0].pic.Height, n)
				after = pixels(l[0].pic) + " → " + strconv.Itoa(w) + "×" + strconv.Itoa(h)
			}
			if !p.ready() {
				after = "1 to 99"
			}
			g := gps
			g.Value = view.Checked(o.gps)
			return []view.Block{p.folder.source(), view.Row{ID: "options", Items: []view.Item{view.Label{Text: "Shrin&k the longer side by"},
				view.Field{ID: "percent", Kind: view.Edit, Value: o.percent, Width: 56, Set: func(v string) {
					if o.percent = v; p.ready() {
						keep("percent")
					}
				}}, view.Label{Text: "%"}, view.Label{ID: "after", Text: after, Quiet: true}, g}},
				view.Text{ID: "note", Text: "HEIC, WebP and other formats are saved as JPEG.", Quiet: true}}
		}
	default:
		verb, p.runText = "compressed", "Com&press"
		p.folder = newFolderMode(&p.common, compressWork, smaller)
		p.top = func(s *view.Screen) []view.Block {
			s.Title, s.Desc = "Compress pictures", "Make pictures smaller by saving them again as JPEG."+originalsStay(p.folder)
			g := gps
			g.Value = view.Checked(o.gps)
			return []view.Block{p.folder.source(), view.Row{ID: "options", Items: []view.Item{view.Label{Text: "&Quality"}, view.Field{ID: "level", Kind: view.Radio, Value: o.level,
				Set:     func(v string) { o.level = v; keep("level") },
				Options: []view.Option{{Value: "light", Text: "High (85, recommended)"}, {Value: "medium", Text: "Medium (75)"}, {Value: "strong", Text: "Low (60)"}}}, g}},
				view.Text{ID: "note", Text: "The lower the quality, the smaller the file. Pictures with transparency stay PNG.", Quiet: true}}
		}
	}
	p.run = func(files []*entry, dir string) {
		var l []*core.Picture
		for _, e := range files {
			l = append(l, e.pic)
		}
		opt := o.of(c.tool.id)
		p.runAll(files, verb, func(ctx context.Context, report func(core.Progress)) (core.Batch, error) {
			return p.a.core.Pictures(ctx, l, dir, opt, report)
		})
	}
	return p
}

func validPercent(v string) bool { // RS-1
	n, err := strconv.Atoi(v)
	return err == nil && n >= 1 && n <= 99 && strconv.Itoa(n) == v
}
