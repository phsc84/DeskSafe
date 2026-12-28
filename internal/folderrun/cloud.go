package folderrun

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// Tests put a cloud there.
var (
	inCloud = fsutil.InCloud
	remove  = os.Remove
)

// moveByCopy moves an original to another drive or in a cloud folder: iCloud undoes some renames into another folder, seconds later and
// without a word (SF-122, SF-125), but it leaves a new file and a deleted one alone. The original, open as held so
// that nobody changes it, goes only after its copy is on the drive and has been read again. On error it is where it
// was, and there is no copy.
func (r *run) moveByCopy(held *os.File, before fs.FileInfo, path, dir string) error {
	tmp, err := fsutil.CreateTemp(dir)
	if err != nil {
		return err
	}
	sum := sha256.New()
	_, err = held.Seek(0, io.SeekStart)
	if err == nil {
		_, err = io.Copy(io.MultiWriter(tmp, sum), held)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = fsutil.CopyTimes(before, tmp.Name())
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	to, err := r.names.Place(tmp.Name(), dir, filepath.Base(path))
	if err != nil {
		return err
	}
	err = flush(to) // its name, too
	if err == nil {
		err = sameContent(to, before.Size(), sum.Sum(nil))
	}
	if err == nil {
		held.Close() //nolint:errcheck // only read
		err = remove(path)
	}
	if err != nil {
		if _, there := os.Lstat(path); there == nil { // never the only copy
			os.Remove(to)
		}
	}
	return err
}

func sameContent(path string, size int64, want []byte) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // only read
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	if err == nil && (n != size || !bytes.Equal(sum.Sum(nil), want)) {
		err = errors.New("the copy isn't the same")
	}
	return err
}
