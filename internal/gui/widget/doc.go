// Package widget holds the reusable controls of the window and its theme: colors, sizes, fonts and
// icon glyphs, scaling and a layout helper (SPEC-gui section 7). It knows nothing about documents.
//
// Origin: copied from TidySafe (github.com/phsc84/tidysafe, internal/pcgui/widget, commit 64aca8a), which
// has it from RestoreSafe (github.com/phsc84/RestoreSafe, internal/gui/widget, commit
// c1e81bf, GPL-3.0), without the storage bar, the step trail and the splitter; extended
// here. It depends on nothing but win32 and golang.org/x/sys/windows.
package widget
