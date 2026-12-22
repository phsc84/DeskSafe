// Package protonpass reads encrypted Proton Pass exports
// (docs/SPEC-passwords.md): a ZIP with an OpenPGP message in it, encrypted
// with a passphrase, that holds the vaults as JSON.
//
// It is compiled into cmd/passview, which runs in the browser window. The exe
// itself uses only Extract, which never sees more than the encrypted message
// (PW-1).
package protonpass

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// Errors, as the page shows them (PIN-3, PIN-5).
var (
	ErrNotExport    = errors.New("The file is damaged or isn't a Proton Pass export.")
	ErrNotEncrypted = errors.New("This export isn't encrypted. DeskSafe opens only encrypted Proton Pass exports. Export again with a passphrase, then delete the unencrypted file.")
	ErrPassphrase   = errors.New("Wrong passphrase.")
	ErrTooLarge     = errors.New("The file is too large for a Proton Pass export.")
)

const (
	// MaxMessage is the largest encrypted message. Attached files don't count:
	// they are separate entries of the ZIP, which are never read.
	MaxMessage = 100 << 20
	// maxPlain limits what a message may unpack to.
	maxPlain = 256 << 20

	armorStart = "-----BEGIN PGP MESSAGE-----"
)

// Extract returns the encrypted message of an export and when it was made
// (PIN-4), or the zero time when the file doesn't say. r is the ZIP, or the
// data.pgp from it.
func Extract(r io.ReaderAt, size int64) ([]byte, time.Time, error) {
	head := make([]byte, min(size, 1024))
	if _, err := r.ReadAt(head, 0); err != nil && err != io.EOF {
		return nil, time.Time{}, err
	}
	if !bytes.HasPrefix(head, []byte("PK\x03\x04")) {
		if err := message(head); err != nil {
			return nil, time.Time{}, err
		}
		if size > MaxMessage {
			return nil, time.Time{}, ErrTooLarge
		}
		b, err := io.ReadAll(io.NewSectionReader(r, 0, size))
		return b, time.Time{}, err
	}

	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, time.Time{}, ErrNotExport
	}
	plain := false
	for _, f := range z.File {
		// "Proton Pass/data.pgp"; what lies in "Proton Pass/files" is an
		// attachment, whatever its name.
		dir, name, _ := strings.Cut(f.Name, "/")
		if name == "" {
			name = dir
		}
		if name == "data.json" {
			plain = true
		}
		if name != "data.pgp" {
			continue
		}
		if f.UncompressedSize64 > MaxMessage {
			return nil, time.Time{}, ErrTooLarge
		}
		e, err := f.Open()
		if err != nil {
			return nil, time.Time{}, ErrNotExport
		}
		defer e.Close()
		b, err := io.ReadAll(io.LimitReader(e, MaxMessage+1))
		if err != nil {
			return nil, time.Time{}, ErrNotExport
		}
		if len(b) > MaxMessage {
			return nil, time.Time{}, ErrTooLarge
		}
		made := f.Modified
		if len(f.Extra) == 0 { // only the old kind of time: local, without a zone
			made = time.Date(made.Year(), made.Month(), made.Day(), made.Hour(), made.Minute(), made.Second(), 0, time.Local)
		}
		return b, made, message(b)
	}
	if plain {
		return nil, time.Time{}, ErrNotEncrypted
	}
	return nil, time.Time{}, ErrNotExport
}

// message reports whether b starts like a message encrypted with a
// passphrase, and if not, what it is instead.
func message(b []byte) error {
	t := bytes.TrimLeft(bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF")), " \t\r\n")
	switch {
	case bytes.HasPrefix(t, []byte(armorStart)):
		return nil
	// The CSV export's header line, and data.json taken out of a ZIP.
	case bytes.HasPrefix(t, []byte("type,name,")), bytes.HasPrefix(t, []byte("{")) && bytes.Contains(t, []byte(`"vaults"`)):
		return ErrNotEncrypted
	// Binary: a symmetric-key encrypted session key packet (tag 3), in the
	// new or the old packet format.
	case len(b) > 2 && (b[0] == 0xC3 || b[0]&0xFC == 0x8C):
		return nil
	}
	return ErrNotExport
}

// Open decrypts an export's message and reads what is in it. The content is
// only used once its integrity has been checked to the end.
func Open(msg []byte, passphrase string) (*Export, error) {
	plain, err := decrypt(msg, passphrase)
	if err != nil {
		return nil, err
	}
	return parse(plain)
}

func decrypt(msg []byte, passphrase string) ([]byte, error) {
	if err := message(msg); err != nil {
		return nil, err
	}
	if passphrase == "" {
		return nil, ErrPassphrase
	}
	var r io.Reader = bytes.NewReader(msg)
	if bytes.Contains(msg[:min(len(msg), 1024)], []byte(armorStart)) {
		block, err := armor.Decode(r)
		if err != nil {
			return nil, ErrNotExport
		}
		r = block.Body
	}
	tried := false
	limit := int64(maxPlain)
	md, err := openpgp.ReadMessage(r, nil, func([]openpgp.Key, bool) ([]byte, error) {
		if tried { // asked again: the first answer was wrong
			return nil, ErrPassphrase
		}
		tried = true
		return []byte(passphrase), nil
	}, &packet.Config{MaxDecompressedMessageSize: &limit})
	switch {
	case err != nil && tried:
		// A wrong passphrase isn't always noticed at once: with some it gives
		// a key that looks valid, and the content is garbage.
		return nil, ErrPassphrase
	case err != nil:
		return nil, ErrNotExport
	case !md.IsSymmetricallyEncrypted:
		return nil, ErrNotEncrypted
	}
	b, err := io.ReadAll(io.LimitReader(md.UnverifiedBody, maxPlain+1))
	switch {
	case err != nil && !bytes.HasPrefix(b, []byte("{")):
		return nil, ErrPassphrase
	case err != nil: // decrypted, but cut off or changed
		return nil, ErrNotExport
	case len(b) > maxPlain:
		return nil, ErrTooLarge
	}
	return b, nil
}

// Recover runs f and turns a panic into an error that says nothing about the
// data: a damaged file must not end the page's engine, or show its content.
func Recover(f func() error) (err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("%w (internal error)", ErrNotExport)
		}
	}()
	return f()
}
