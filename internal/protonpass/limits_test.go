package protonpass

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

// TestTooLarge: a file over a limit is refused before it fills the memory, one just at it isn't (PIN-3).
func TestTooLarge(t *testing.T) {
	message, plain := maxMessage, maxPlain
	defer func() { maxMessage, maxPlain = message, plain }()
	zipped, err := os.ReadFile("testdata/proton.zip")
	if err != nil {
		t.Fatal(err)
	}
	msg := load(t, "proton.zip")
	content, err := decrypt(msg, pass)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"ZIP": zipped, "message": msg} {
		maxMessage = int64(len(msg))
		if got, _, err := Extract(bytes.NewReader(b), int64(len(b))); err != nil || !bytes.Equal(got, msg) {
			t.Errorf("%s at the limit: %v", name, err)
		}
		maxMessage--
		if _, _, err := Extract(bytes.NewReader(b), int64(len(b))); err != ErrTooLarge {
			t.Errorf("%s over the limit: %v", name, err)
		}
	}
	maxPlain = int64(len(content))
	if _, err := Open(msg, pass); err != nil {
		t.Errorf("content at the limit: %v", err)
	}
	maxPlain--
	if _, err := Open(msg, pass); err == nil {
		t.Error("content over the limit")
	}
}

type failing struct{}

func (failing) ReadAt([]byte, int64) (int, error) { return 0, errors.New("no") }

func TestReadFails(t *testing.T) {
	if _, _, err := Extract(failing{}, 100); err == nil || errors.Is(err, ErrNotExport) {
		t.Errorf("a file that can't be read: %v", err)
	}
	for _, b := range []string{"\xC3\x04", "\x8C"} { // too short to tell
		if err := message([]byte(b)); err != ErrNotExport {
			t.Errorf("%q: %v", b, err)
		}
	}
	for _, b := range []string{"\xC3\x04\x09", "\x8C\x0D\x04"} {
		if err := message([]byte(b)); err != nil {
			t.Errorf("%q: %v", b, err)
		}
	}
}

func TestCodeOfField(t *testing.T) {
	e := open(t)
	for id, f := range e.fields {
		code, left, err := e.Code(id, time.Unix(0, 0))
		if (err == nil) != (f.Kind == TOTP) || (err == nil) != (len(code) >= 6 && left > 0) {
			t.Errorf("%s: %q %d %v", f.Name, code, left, err)
		}
	}
	for _, id := range []int{-1, len(e.fields)} {
		if _, _, err := e.Code(id, time.Unix(0, 0)); err != errKey {
			t.Errorf("field %d: %v", id, err)
		}
		if _, ok := e.Reveal(id); ok {
			t.Errorf("field %d has a value", id)
		}
	}
	if _, left, err := Code("otpauth://totp/x?secret=GEZDGNBV&period=1", time.Unix(5, 0)); err != nil || left != 1 {
		t.Errorf("a period of one second: %d %v", left, err)
	}
	if _, _, err := Code("otpauth://totp/x?secret=GEZDGNBV&period=0", time.Unix(5, 0)); err != errKey {
		t.Errorf("no period: %v", err)
	}
}

func TestPasskeys(t *testing.T) {
	got, known := passkeys([]byte(`[{"domain":"a.ch","rpId":"b.ch"},{"rpId":"b.ch","userName":"u"}]`))
	if want := []string{"Stored for a.ch", "Stored for b.ch (u)"}; !slices.Equal(got, want) || !known {
		t.Errorf("%q, known %v", got, known)
	}
	for _, bad := range []string{`{"vaults":{}`, `{"vaults":7}`, `{"version":"1"}`} {
		if _, err := parse([]byte(bad)); err != ErrNotExport {
			t.Errorf("%s: %v", bad, err)
		}
	}
}
