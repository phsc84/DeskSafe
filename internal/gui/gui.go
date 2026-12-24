// Package gui is DeskSafe's window (SPEC-gui): it draws a view.Screen with the controls of Windows
// and brings back what the user does. What the pages say and do is in internal/app.
//
// Origin: window, layout and controls follow TidySafe's internal/pcgui (github.com/phsc84/tidysafe,
// commit 64aca8a); a fix found in one of them is made in the other, too.
package gui

import "github.com/phsc84/desksafe/internal/gui/view"

// Place is where the window is, in pixels of the desktop (AR-7).
type Place struct {
	X, Y, Width, Height int
	Maximized           bool
}

// Options are what Run needs.
type Options struct {
	// Source makes what the window shows; it gets the window.
	Source func(view.Front) view.Source
	Place  *Place
	// SavePlace is called when the window was moved or closed.
	SavePlace func(Place)
	// Handle is called with the window before it is shown, for dialogs of other threads.
	Handle func(uintptr)
}
