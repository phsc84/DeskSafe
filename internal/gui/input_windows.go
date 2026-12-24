package gui

import (
	"slices"

	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/gui/widget"
	"github.com/phsc84/desksafe/internal/gui/win32"
)

// input is a field with its control; a Radio has one for each of its options.
type input struct {
	n      *native
	hwnd   win32.HWND
	radios []win32.HWND
	v      view.Field
}

// changed gives the page what the control holds.
func (f *input) changed(v string) {
	if !f.n.filling && f.v.Set != nil && v != f.v.Value {
		f.v.Value = v
		f.n.do(func() { f.v.Set(v) })
	}
}

func isText(k view.Kind) bool { return k == view.Edit || k == view.Secret }

// checkPad is the room of the box before the text of a check box or radio button, in DIPs.
const checkPad = 24

// field makes the control of v and returns the cells that hold it and how to change it.
func (b *builder) field(p *widget.Panel, v view.Field) ([]cell, func(view.Field)) {
	f := &input{n: b.n, v: v}
	var cells []cell
	switch v.Kind {
	case view.Radio:
		cells = b.radios(p, f)
	case view.Choice:
		cells = b.choice(p, f)
	case view.Check:
		cells = b.check(p, f)
	default:
		cells = b.edit(p, f)
	}
	if v.Kind != view.Radio {
		win32.SetStyle(f.hwnd, win32.Style(f.hwnd)|win32.WS_GROUP)
		b.fields[f.hwnd] = f
	}
	b.named(v.ID, f.hwnd)

	first := true
	set := func(v view.Field) {
		old := f.v
		f.v = v
		was := b.n.filling
		b.n.filling = true
		defer func() { b.n.filling = was; first = false }()
		if v.Kind == view.Radio {
			b.showRadios(f)
			return
		}
		f.show(old, first)
		if isText(v.Kind) && (first || old.Cue != v.Cue) {
			win32.SetCue(f.hwnd, v.Cue)
		}
		if v.Name != "" && (first || old.Name != v.Name) {
			win32.SetAccessibleName(f.hwnd, v.Name)
		}
		b.enable(f.hwnd, v.Disabled)
		p.Tip(f.hwnd, v.Tip)
	}
	set(v)
	return cells, set
}

func (b *builder) radios(p *widget.Panel, f *input) (cells []cell) {
	for i, o := range f.v.Options {
		h := p.Radio(o.Text, i == 0, uintptr(b.id(func(code uint16) {
			if code == win32.BN_CLICKED {
				f.changed(o.Value)
			}
		})))
		p.Tip(h, o.Tip)
		b.fields[h] = f
		b.named(f.v.ID+"="+o.Value, h)
		f.radios = append(f.radios, h)
		cells = append(cells, cell{hwnd: h, auto: true, pad: checkPad, style: widget.TextBody, height: lineHeight + 2})
	}
	f.hwnd = f.radios[0]
	return cells
}

func (b *builder) choice(p *widget.Panel, f *input) []cell {
	f.hwnd = p.Combo(uintptr(b.id(func(code uint16) {
		if i := win32.ComboSelected(f.hwnd); code == win32.CBN_SELCHANGE && i >= 0 && i < len(f.v.Options) {
			f.changed(f.v.Options[i].Value)
		}
	})))
	wide := int32(f.v.Width)
	if wide == 0 {
		for _, o := range f.v.Options {
			w, _ := b.n.w.theme.Fonts.Measure(o.Text, widget.TextBody)
			wide = max(wide, b.n.w.theme.Scale.Dip(w)+34)
		}
	}
	return []cell{{hwnd: f.hwnd, dip: wide, height: widget.EditHeight}}
}

func (b *builder) check(p *widget.Panel, f *input) []cell {
	f.hwnd = p.Checkbox(f.v.Text, uintptr(b.id(func(code uint16) {
		if code == win32.BN_CLICKED {
			f.changed(view.Checked(win32.IsChecked(f.hwnd)))
		}
	})))
	return []cell{{hwnd: f.hwnd, auto: true, pad: checkPad, style: widget.TextBody, height: lineHeight + 2}}
}

func (b *builder) edit(p *widget.Panel, f *input) []cell {
	style := uint32(win32.ES_AUTOHSCROLL)
	if f.v.Kind == view.Secret {
		style |= win32.ES_PASSWORD
	}
	f.hwnd = p.Edit(style, widget.TextBody, uintptr(b.id(func(code uint16) {
		if code == win32.EN_CHANGE && f.v.Kind == view.Edit {
			f.changed(win32.Text(f.hwnd))
		}
	})))
	win32.SendMessage(f.hwnd, win32.EM_SETLIMITTEXT, 30000, 0)
	return []cell{{hwnd: f.hwnd, fill: f.v.Width == 0, dip: int32(f.v.Width), height: widget.EditHeight}}
}

// show brings the control, which showed old, to the value of the field; not for a Radio.
func (f *input) show(old view.Field, first bool) {
	v := f.v
	switch v.Kind {
	case view.Choice:
		index := slices.IndexFunc(v.Options, func(o view.Option) bool { return o.Value == v.Value })
		if first || !slices.Equal(old.Options, v.Options) {
			names := make([]string, len(v.Options))
			for i, o := range v.Options {
				names[i] = o.Text
			}
			win32.ComboSet(f.hwnd, names, index)
		} else if win32.ComboSelected(f.hwnd) != index {
			win32.SendMessage(f.hwnd, win32.CB_SETCURSEL, uintptr(index), 0)
		}
	case view.Check:
		setText(f.hwnd, v.Text)
		if on := v.Value != ""; win32.IsChecked(f.hwnd) != on {
			win32.SetChecked(f.hwnd, on)
		}
	case view.Edit:
		setText(f.hwnd, v.Value)
	}
}

func (b *builder) showRadios(f *input) {
	v := f.v
	any := slices.ContainsFunc(v.Options, func(o view.Option) bool { return o.Value == v.Value })
	for i, h := range f.radios {
		on := v.Options[i].Value == v.Value
		if win32.IsChecked(h) != on {
			win32.SetChecked(h, on)
		}
		setText(h, v.Options[i].Text)
		style := win32.Style(h) &^ win32.WS_TABSTOP
		if on || !any && i == 0 { // Tab goes to the chosen one, the arrow keys from there
			style |= win32.WS_TABSTOP
		}
		if style != win32.Style(h) {
			win32.SetStyle(h, style)
		}
		b.enable(h, v.Disabled)
	}
}
