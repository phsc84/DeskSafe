package folderrun

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// Tests put another cloud there.
var (
	inCloud   = fsutil.InCloud
	synced    = fsutil.Synced
	cloudWait = time.Minute
	cloudPoll = 100 * time.Millisecond
)

// originalsDirs are the folders for moved originals. In a cloud folder, an original may only go to a folder that
// the service knows already: iCloud moves it back otherwise, some seconds later and without a word (SF-122).
type originalsDirs struct {
	root  string
	cloud bool
	made  []string    // by this run, the outer ones first
	late  atomic.Bool // the service didn't answer in time, so nothing waits for it any more
}

// prepare makes the folders for all files beforehand in a cloud folder, as each takes the service some seconds.
func (d *originalsDirs) prepare(rels []string) {
	if d.cloud = inCloud(filepath.Dir(d.root)); !d.cloud {
		return
	}
	for _, rel := range rels {
		var missing []string
		for dir := filepath.Dir(filepath.Join(d.root, rel)); len(dir) >= len(d.root); dir = filepath.Dir(dir) {
			if _, err := os.Lstat(dir); err == nil {
				break
			}
			missing = append(missing, dir)
		}
		slices.Reverse(missing)
		for _, dir := range missing {
			if os.Mkdir(dir, 0o755) != nil {
				break // told when the first original is to go there
			}
			d.made = append(d.made, dir)
		}
	}
}

// ready makes the folder for an original and waits until files can be moved there. keep is why they can't, or "".
func (d *originalsDirs) ready(ctx context.Context, rel string) (dir, keep string) {
	dir = filepath.Dir(filepath.Join(d.root, rel))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dir, "couldn't be moved: " + fsutil.Reason(err)
	}
	if !d.cloud {
		return dir, ""
	}
	for end := time.Now().Add(cloudWait); !synced(dir); {
		if d.late.Load() || time.Now().After(end) {
			d.late.Store(true)
			return dir, "couldn't be moved: the cloud service hasn't taken over the new folder yet"
		}
		select {
		case <-ctx.Done():
			return dir, "cancelled before it was moved"
		case <-time.After(cloudPoll):
		}
	}
	return dir, ""
}

// tidy removes the folders of this run that stayed empty.
func (d *originalsDirs) tidy() {
	for _, dir := range slices.Backward(d.made) {
		os.Remove(dir) // fails when there is something in it
	}
}
