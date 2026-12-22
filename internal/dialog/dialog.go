// Package dialog shows the native file dialogs and Explorer for the web
// interface (SPEC-webui section 5). The server only sees the Dialogs
// interface, so tests can replace it.
package dialog

import "errors"

// Dialogs is what the server needs from the operating system.
type Dialogs interface {
	// Open shows the Open dialog for PDF files and returns the chosen
	// paths; nil without error when the user cancelled.
	Open(title string, multiple bool) ([]string, error)
	// OpenAny shows the Open dialog for files of any type, with multiple
	// selection (Rename, RN-1); nil without error when cancelled.
	OpenAny(title string) ([]string, error)
	// OpenImages shows the Open dialog for pictures (IU-1), with multiple
	// selection; nil without error when cancelled.
	OpenImages(title string) ([]string, error)
	// OpenAudio shows the Open dialog for MP3 and FLAC files (SPEC-audio AU-2),
	// with multiple selection; nil without error when cancelled.
	OpenAudio(title string) ([]string, error)
	// OpenFolder shows the folder picker for one folder (OUT-1); "" without
	// error when cancelled.
	OpenFolder(title string) (string, error)
	// OpenFolders shows the folder picker with multiple selection (RN-1);
	// nil without error when cancelled.
	OpenFolders(title string) ([]string, error)
	// Save shows the Save dialog proposing suggested (a full path) and
	// returns the chosen path; "" without error when the user cancelled.
	Save(title, suggested string) (string, error)
	// SaveReport is Save for a CSV file (SPEC-folders FR-23).
	SaveReport(title, suggested string) (string, error)
	// OpenCover shows the Open dialog for one JPEG or PNG picture (SPEC-audio
	// ED-6); "" without error when cancelled.
	OpenCover(title string) (string, error)
	// OpenExport shows the Open dialog for one Proton Pass export
	// (SPEC-passwords PIN-1); "" without error when cancelled.
	OpenExport(title string) (string, error)
	// SavePicture is Save for a picture; ext is "jpg" or "png" (ED-6).
	SavePicture(title, suggested, ext string) (string, error)
	// OpenFile opens a document or picture in its default program (UX-4).
	OpenFile(path string) error
	// Reveal opens Explorer with path selected.
	Reveal(path string) error
}

// ErrUnsupported is returned on platforms without native dialogs.
var ErrUnsupported = errors.New("native file dialogs are only available on Windows")
