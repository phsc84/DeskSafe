package core

import (
	"errors"
	"os"
	"time"

	"github.com/phsc84/desksafe/internal/protonpass"
)

var errUnreadable = errors.New("The file can't be read.") //nolint:staticcheck // shown as it is

// ReadExport returns the encrypted message of a Proton Pass export and when it was made
// (docs/SPEC-passwords.md PIN-2).
func ReadExport(path string) (msg []byte, made time.Time, err error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, made, errUnreadable
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return nil, made, errUnreadable
	}
	msg, made, err = protonpass.Extract(in, fi.Size())
	switch {
	case errors.Is(err, protonpass.ErrTooLarge), errors.Is(err, protonpass.ErrNotExport), errors.Is(err, protonpass.ErrNotEncrypted):
		return nil, made, err
	case err != nil:
		return nil, made, errUnreadable
	}
	if made.IsZero() {
		made = fi.ModTime()
	}
	return msg, made, nil
}
