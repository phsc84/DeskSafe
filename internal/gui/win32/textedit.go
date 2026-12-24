//go:build windows

package win32

//lint:file-ignore ST1003 names follow the Windows SDK headers, so they match the Win32 documentation

// The rich edit as a plain text editor: undo in several steps, no formatting when pasting.
const (
	ES_NOHIDESEL    = 0x0100
	ES_WANTRETURN   = 0x1000
	EN_SELCHANGE    = 0x0702
	VK_F3           = 0x72
	emSetReadOnly   = 0x00CF
	emSetEventMask  = 0x0445
	emSetCharFormat = 0x0444
	emSetTargetDev  = 0x0448
	emSetEditStyle  = 0x04CC
	enmSelChange    = 0x00080000
	cfmColor        = 0x40000000
	scfAll          = 4
	sesNoXLTSym     = 0x1000 // SES_NOXLTSYMBOLRANGE
)
