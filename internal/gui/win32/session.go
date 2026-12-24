//go:build windows

package win32

var ()

// Keys and messages of edit controls.
const (
	VK_LEFT  = 0x25
	VK_RIGHT = 0x27
	VK_PRIOR = 0x21
	VK_NEXT  = 0x22

	EM_SCROLLCARET  = 0x00B7
	EM_SETLIMITTEXT = 0x00C5
)
