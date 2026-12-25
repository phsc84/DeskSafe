package pdf

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestOpen(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	photo, err := Open(ctx, "testdata/photo.pdf")
	if err != nil || len(photo.Pages) != 1 || photo.Protected || photo.Signed || photo.Tagged {
		t.Errorf("photo.pdf: %+v, %v", photo, err)
	}

	// A signature field with a value; the signature itself is a dummy.
	if i, err := Open(ctx, "testdata/signed.pdf"); err != nil || !i.Signed {
		t.Errorf("signed.pdf: %+v, %v", i, err)
	}

	if i, err := Open(ctx, document(t)); err != nil || !i.Tagged {
		t.Errorf("tagged: %+v, %v", i, err)
	}

	for name, user := range map[string]string{"locked.pdf": "secret", "protected.pdf": ""} {
		p := filepath.Join(dir, name)
		if err := api.EncryptFile(ctx, fivePages, p, model.NewAESConfiguration(user, "owner", 256)); err != nil {
			t.Fatal(err)
		}
		i, err := Open(ctx, p)
		if user != "" && !errors.Is(err, ErrNeedsPassword) {
			t.Errorf("%s: %v", name, err)
		}
		if user == "" && (err != nil || !i.Protected) {
			t.Errorf("%s: %+v, %v", name, i, err)
		}
	}
}

// TestUnreadParts: a file with an object that can't be read says so, wherever the damage is; one with an object
// that is empty on purpose is whole (SF-69).
func TestUnreadParts(t *testing.T) {
	whole, err := os.ReadFile(document(t))
	if err != nil {
		t.Fatal(err)
	}
	open := func(b []byte) (Info, error) {
		in := filepath.Join(t.TempDir(), "a.pdf")
		if err := os.WriteFile(in, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return Open(t.Context(), in)
	}
	if i, err := open(whole); err != nil || i.Damaged {
		t.Fatalf("the whole file: %+v, %v", i, err)
	}
	found := 0
	for _, at := range regexp.MustCompile(`(?m)^\d+ 0 obj`).FindAllIndex(whole, -1) {
		b := bytes.Clone(whole)
		clear(b[at[0]:at[1]])
		if i, err := open(b); err == nil && !i.Damaged {
			t.Errorf("%q destroyed: nothing said", whole[at[0]:at[1]])
		} else if err == nil {
			found++
		}
	}
	if found == 0 {
		t.Error("no damage was found in a file that opens")
	}
	// The same length, so that the offsets of the others stay.
	at := regexp.MustCompile(`(?ms)^\d+ 0 obj\n(<</Title.*?>>)\nendobj`).FindSubmatchIndex(whole)
	if at == nil {
		t.Skip("no object to empty")
	}
	b := bytes.Clone(whole)
	copy(b[at[2]:at[3]], "null"+strings.Repeat(" ", at[3]-at[2]-4))
	if i, err := open(b); err != nil || i.Damaged {
		t.Errorf("an empty object: %+v, %v", i, err)
	}
}

// TestOwnFilesAreWhole: what this program writes isn't taken for damaged, also after pages were deleted, and
// damage in a file with compressed objects is noticed or refused as well (SF-69).
func TestOwnFilesAreWhole(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	in, out := document(t), filepath.Join(dir, "out.pdf")
	small := filepath.Join(dir, "small.pdf")
	for name, write := range map[string]func() error{
		"edited": func() error {
			_, err := Rearrange(ctx, in, out, []PageEdit{{Page: 3}, {Page: 1}})
			return err
		},
		"merged":     func() error { return Merge(ctx, []string{in, "testdata/photo.pdf"}, out, false) },
		"compressed": func() error { _, err := Compress(ctx, in, out, Lossless, nil); return err },
		"small":      func() error { _, err := Compress(ctx, in, small, Lossless, nil); return err },
	} {
		if err := write(); err != nil {
			t.Fatal(name, err)
		}
		if i, err := Open(ctx, out); name != "small" && (err != nil || i.Damaged) {
			t.Errorf("%s: %v %v", name, i.Damaged, err)
		}
	}
	b, err := os.ReadFile(small)
	if err != nil {
		t.Fatal(err)
	}
	objects := func(path string) (n int) {
		pc, _, err := Read(ctx, path, model.NewDefaultConfiguration)
		if err != nil {
			return -1
		}
		for _, x := range pc.Table {
			if x != nil && x.Object != nil {
				n++
			}
		}
		return n
	}
	whole := objects(small)
	for at := 7; at < len(b); at += len(b) / 40 {
		d := bytes.Clone(b)
		clear(d[at:min(at+20, len(d))])
		if err := os.WriteFile(out, d, 0o600); err != nil {
			t.Fatal(err)
		}
		if i, err := Open(ctx, out); err == nil && !i.Damaged && objects(out) < whole {
			t.Errorf("zeros at %d of %d: %d objects instead of %d, and nothing said", at, len(b), objects(out), whole)
		}
	}
}
