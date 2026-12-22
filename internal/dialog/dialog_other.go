//go:build !windows

package dialog

import (
	"fmt"
	"os"
)

type unsupported struct{}

// New returns dialogs that report ErrUnsupported (only Windows has native
// dialogs in v1).
func New(func() uintptr) Dialogs { return unsupported{} }

func (unsupported) Open(string, bool) ([]string, error)                { return nil, ErrUnsupported }
func (unsupported) OpenAny(string) ([]string, error)                   { return nil, ErrUnsupported }
func (unsupported) OpenImages(string) ([]string, error)                { return nil, ErrUnsupported }
func (unsupported) OpenFolder(string) (string, error)                  { return "", ErrUnsupported }
func (unsupported) OpenFolders(string) ([]string, error)               { return nil, ErrUnsupported }
func (unsupported) OpenAudio(string) ([]string, error)                 { return nil, ErrUnsupported }
func (unsupported) Save(string, string) (string, error)                { return "", ErrUnsupported }
func (unsupported) SaveReport(string, string) (string, error)          { return "", ErrUnsupported }
func (unsupported) OpenCover(string) (string, error)                   { return "", ErrUnsupported }
func (unsupported) OpenExport(string) (string, error)                  { return "", ErrUnsupported }
func (unsupported) SavePicture(string, string, string) (string, error) { return "", ErrUnsupported }
func (unsupported) OpenFile(string) error                              { return ErrUnsupported }
func (unsupported) Reveal(string) error                                { return ErrUnsupported }

// ShowError prints the error (no message box outside Windows).
func ShowError(title, message string) { fmt.Fprintf(os.Stderr, "%s: %s\n", title, message) }
