package gui

import (
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/win32"
)

// UI-10c: a text field that has no room for all of a paste says so below it, also after the page was made
// anew or left, until there is room again.
func TestCutPaste(t *testing.T) {
	n, s := newTest(t)
	s.pages["find"] = func() view.Screen {
		return view.Screen{Title: "Find", Blocks: []view.Block{view.Row{ID: "row", Items: []view.Item{
			view.Field{ID: "from", Name: "From", Width: 200, Value: s.value["from"], Set: s.choose("from")},
			view.Field{ID: "to", Name: "To", Width: 200, Value: s.value["to"], Set: s.choose("to")}}}}}
	}
	// paste puts text in place of what the field holds, as the user does: with the limit.
	paste := func(id, text string) {
		t.Helper()
		h := n.bodyB.focus[id]
		if h == 0 {
			t.Fatalf("no field %s", id)
		}
		win32.SetSelection(h, 0, -1)
		win32.SendMessage(h, win32.EM_REPLACESEL, 1, uintptr(unsafe.Pointer(win32.UTF16(text))))
	}
	says := func(text string) bool {
		return slices.ContainsFunc(win32.ChildWindows(n.body.HWND()), func(h win32.HWND) bool { return win32.IsWindowVisible(h) && win32.Text(h) == text })
	}
	settled := func(what string, want bool, text string) {
		t.Helper()
		n.until(t, what, func() bool { return !n.dirty && says(text) == want })
	}
	fits := strings.Repeat("a", fieldLimit)
	long := fits + "bcd"

	n.show(t, s, "list")
	paste("name", fits)
	settled("no message, as everything fits", false, cutMessage)
	paste("name", long)
	settled("the message", true, cutMessage)
	if s.value["name"] != fits {
		t.Errorf("%d characters", len(s.value["name"]))
	}
	n.bodySig = "" // the page is built anew
	n.renderNow()
	if !says(cutMessage) {
		t.Error("the message is gone after the page was made anew")
	}
	checkLayout(t, n, "cut")
	guitest.Shot(t, n.w.hwnd, "cut-paste")

	n.show(t, s, "form")
	if says(cutMessage) {
		t.Error("the message came along to another page")
	}
	paste("secret", long)
	settled("the message of a password", true, cutMessage)
	clear(n.Secret("secret"))
	settled("no message without the password", false, cutMessage)

	n.show(t, s, "find")
	paste("to", long)
	settled("the message with the name of the field", true, "To: "+cutMessage)

	n.show(t, s, "list")
	if !says(cutMessage) { // the text is still the one that was cut off
		t.Error("the message is gone after a look at another page")
	}
	paste("name", "scan")
	settled("room again", false, cutMessage)
}
