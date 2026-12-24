//go:build windows

package win32

//lint:file-ignore ST1003 names follow the Windows SDK headers, so they match the Win32 documentation

import "unsafe"

// Lists that ask for their texts (LVS_OWNERDATA): they stay quick with 20,000 rows.
const (
	LVS_OWNERDATA    = 0x1000
	LVM_SETITEMCOUNT = lvmFirst + 47

	LVN_GETDISPINFO    = lvnFirst - 77 // LVN_GETDISPINFOW
	LVN_ODSTATECHANGED = lvnFirst - 15
	LVN_ODFINDITEM     = lvnFirst - 79 // LVN_ODFINDITEMW

	lvniFocused    = 0x0001
	lvsicfNoScroll = 0x0002
)

// NMLVDispInfo is NMLVDISPINFOW.
type NMLVDispInfo struct {
	Hdr  NMHdr
	Item lvItem
}

// ListDispInfoOf returns the NMLVDISPINFOW behind hdr.
func ListDispInfoOf(hdr *NMHdr) *NMLVDispInfo { return (*NMLVDispInfo)(unsafe.Pointer(hdr)) }

// Cell returns the row and column that is asked for; ok is false if it isn't about a text.
func (d *NMLVDispInfo) Cell() (row, col int, ok bool) {
	return int(d.Item.Item), int(d.Item.SubItem), d.Item.Mask&LVIF_TEXT != 0 && d.Item.Text != nil && d.Item.TextMax > 0
}

// SetText writes text into the list's buffer; a longer one is cut off, the list shows no more anyway.
func (d *NMLVDispInfo) SetText(text string) {
	buf := unsafe.Slice(d.Item.Text, d.Item.TextMax)
	n := 0
	for _, r := range text {
		if r == 0 {
			break
		}
		size := 1
		if r > 0xFFFF {
			size = 2
		}
		if n+size >= len(buf) {
			break
		}
		if size == 2 {
			r -= 0x10000
			buf[n], buf[n+1] = uint16(0xD800+r>>10), uint16(0xDC00+r&0x3FF)
		} else {
			buf[n] = uint16(r)
		}
		n += size
	}
	buf[n] = 0
}

// ListSetCount tells a list with LVS_OWNERDATA how many rows there are.
func ListSetCount(lv HWND, n int) { SendMessage(lv, LVM_SETITEMCOUNT, uintptr(n), lvsicfNoScroll) }

// ListSelection returns the selected rows, ascending.
func ListSelection(lv HWND) []int {
	var out []int
	for i := -1; ; {
		i = int(int32(SendMessage(lv, LVM_GETNEXTITEM, uintptr(i), LVNI_SELECTED)))
		if i < 0 {
			return out
		}
		out = append(out, i)
	}
}

// ListFocused returns the row with the focus, or -1.
func ListFocused(lv HWND) int {
	return int(int32(SendMessage(lv, LVM_GETNEXTITEM, ^uintptr(0), lvniFocused)))
}

// ListSetSelection selects the rows of sel, of n in all, and gives the first of them the focus unless the
// focused one is among them.
func ListSetSelection(lv HWND, sel []int, n int) {
	state := func(i int, state, mask uint32) {
		it := lvItem{State: state, StateMask: mask}
		SendMessage(lv, LVM_SETITEMSTATE, uintptr(i), uintptr(unsafe.Pointer(&it)))
	}
	if len(sel) == n && n > 0 {
		state(-1, LVIS_SELECTED, LVIS_SELECTED)
		return
	}
	state(-1, 0, LVIS_SELECTED)
	focused, has := ListFocused(lv), false
	for _, i := range sel {
		state(i, LVIS_SELECTED, LVIS_SELECTED)
		has = has || i == focused
	}
	if len(sel) > 0 && !has {
		state(sel[0], LVIS_FOCUSED, LVIS_FOCUSED)
	}
}

// ListIsSelected tells whether row i is selected.
func ListIsSelected(lv HWND, i int) bool {
	return SendMessage(lv, LVM_GETITEMSTATE, uintptr(i), LVIS_SELECTED)&LVIS_SELECTED != 0
}
