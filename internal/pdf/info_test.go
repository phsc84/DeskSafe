package pdf

import (
	"errors"
	"path/filepath"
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
