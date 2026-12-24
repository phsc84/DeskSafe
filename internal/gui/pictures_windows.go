package gui

import (
	"context"
	"image"

	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/gui/widget"
)

// pictures loads and keeps the pictures of tiles and picture blocks by their key (SPEC-preview PV-6,
// VU-8): a few at a time, those in sight first. It belongs to the window's thread.
type pictures struct {
	post func(func())
	kept map[string]*widget.Bitmap
	used []string // keys of kept, the one used longest ago first
	open map[string]context.CancelFunc
	list []wanted
}

// wanted is a picture that is needed; ready is called when it is there.
type wanted struct {
	key   string
	load  func(ctx context.Context) (image.Image, error)
	ready func()
}

const (
	maxOpen = 6
	maxKept = 160 // bitmaps; internal/preview keeps many more as JPEG
)

func newPictures(post func(func())) *pictures {
	return &pictures{post: post, kept: map[string]*widget.Bitmap{}, open: map[string]context.CancelFunc{}}
}

// get returns a picture that is there, else nil.
func (p *pictures) get(key string) *widget.Bitmap { return p.kept[key] }

func (p *pictures) touch(key string) {
	for i, k := range p.used {
		if k == key {
			p.used = append(append(p.used[:i:i], p.used[i+1:]...), key)
			return
		}
	}
	p.used = append(p.used, key)
}

// want says what is needed now, the most urgent first; the first ones, urgent in number, are in sight.
// Loading anything else is cancelled, and as much of the others as the urgent ones need.
func (p *pictures) want(list []wanted, urgent int) {
	p.list = list
	keys, first := map[string]bool{}, map[string]bool{}
	missing := 0
	for i, w := range list {
		keys[w.key] = true
		if i < urgent && !first[w.key] {
			first[w.key] = true
			if p.kept[w.key] != nil {
				p.touch(w.key)
			} else if p.open[w.key] == nil {
				missing++
			}
		}
	}
	for key, cancel := range p.open {
		if !keys[key] || !first[key] && missing > maxOpen-len(p.open) {
			cancel()
			delete(p.open, key)
		}
	}
	for i := 0; i < len(p.used) && len(p.kept) > maxKept; {
		key := p.used[i]
		if first[key] {
			i++
			continue
		}
		p.kept[key].Free()
		delete(p.kept, key)
		p.used = append(p.used[:i:i], p.used[i+1:]...)
	}
	p.pump()
}

func (p *pictures) pump() {
	for _, w := range p.list {
		if len(p.open) >= maxOpen {
			return
		}
		if p.kept[w.key] != nil || p.open[w.key] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		p.open[w.key] = cancel
		go func() {
			var img image.Image
			if guard.Call(func() (err error) { img, err = w.load(ctx); return err }) != nil {
				img = nil
			}
			var rgba *widget.Bitmap
			if ctx.Err() == nil {
				rgba = widget.NewBitmap(img)
			}
			p.post(func() {
				defer cancel()
				if ctx.Err() != nil {
					return
				}
				delete(p.open, w.key)
				p.kept[w.key] = rgba
				p.touch(w.key)
				w.ready()
				p.pump()
			})
		}()
	}
}

// close cancels and frees everything.
func (p *pictures) close() {
	p.list = nil
	for key, cancel := range p.open {
		cancel()
		delete(p.open, key)
	}
	for key, b := range p.kept {
		b.Free()
		delete(p.kept, key)
	}
	p.used = nil
}
