// Package recycle moves files to the Windows Recycle Bin without any
// dialog, tells which folders are on drives that have none, and keeps
// Windows awake during long runs (docs/SPEC-folders.md FR-10, FR-18).
package recycle

import "errors"

// ErrNotRecycled says that the file couldn't be moved to the Recycle Bin and is still
// where it was. Recycle never falls back to deleting permanently.
var ErrNotRecycled = errors.New("couldn't be moved to the Recycle Bin")

// ErrUnsupported is returned on platforms without a Recycle Bin.
var ErrUnsupported = errors.New("the Recycle Bin is only available on Windows")
