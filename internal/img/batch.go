package img

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/heif"
)

// Item is one input of a batch and the folder its output goes to.
type Item struct {
	Path   string
	OutDir string
}

// FileResult is the outcome for one input (IU-3).
type FileResult struct {
	Name   string `json:"name"`   // input file name
	Output string `json:"output"` // output file name, "" if failed
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	Note   string `json:"note,omitempty"`
	Error  string `json:"error,omitempty"`

	Path string `json:"-"` // full output path
}

// Progress is reported when a file starts and when it is finished (IU-4).
// Calls never overlap.
type Progress struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current"`
}

// Workers is how many files are processed at the same time (IM-13).
func Workers() int { return min(runtime.NumCPU(), 4) }

// Run processes the items with up to Workers() at once. A failed file
// doesn't stop the batch (IM-12). On cancel (IM-14), finished outputs
// stay, the files being processed are discarded, and Run returns the
// context's error with the results so far. Results keep the input order.
func Run(ctx context.Context, items []Item, o Options, progress func(Progress)) ([]FileResult, error) {
	if err := o.Check(); err != nil {
		return nil, err
	}
	results := make([]FileResult, len(items))
	names := &reserved{taken: map[string]bool{}}

	var mu sync.Mutex
	done := 0
	report := func(current string, finished bool) {
		if progress == nil {
			return
		}
		mu.Lock() // one call at a time, Done never goes back
		defer mu.Unlock()
		if finished {
			done++
		}
		progress(Progress{Done: done, Total: len(items), Current: current})
	}

	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(Workers(), len(items)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				report(filepath.Base(items[i].Path), false)
				results[i] = processOne(ctx, items[i], o, names)
				report(filepath.Base(items[i].Path), true)
			}
		}()
	}
	for i := range items {
		if ctx.Err() != nil {
			break
		}
		select {
		case next <- i:
		case <-ctx.Done():
		}
	}
	close(next)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		// Unstarted and interrupted files are no results.
		var kept []FileResult
		for _, r := range results {
			if r.Name != "" && !errors.Is(errFromString(r.Error), context.Canceled) {
				kept = append(kept, r)
			}
		}
		return kept, err
	}
	return results, nil
}

const cancelled = "Cancelled."

func errFromString(s string) error {
	if s == cancelled {
		return context.Canceled
	}
	return nil
}

func processOne(ctx context.Context, it Item, o Options, names *reserved) (r FileResult) {
	r.Name = filepath.Base(it.Path)
	if fi, err := os.Stat(it.Path); err == nil {
		r.Before = fi.Size()
	}
	fail := func(err error) FileResult {
		if ctx.Err() != nil {
			r.Error = cancelled
		} else {
			r.Error = Message(err)
		}
		return r
	}
	p, err := Load(ctx, it.Path)
	if err != nil {
		return fail(err)
	}
	out, err := Process(p, o)
	if err != nil {
		return fail(err)
	}
	p = nil // let the decoded picture go before writing (IPERF-2)
	if err := ctx.Err(); err != nil {
		return fail(err)
	}

	dst, err := writeNew(ctx, it.OutDir, OutputName(r.Name, o.Tool, out.Ext), out.Data, names)
	if err != nil {
		return fail(err)
	}
	r.Path, r.Output = dst, filepath.Base(dst)
	r.After = int64(len(out.Data))
	r.Width, r.Height, r.Note = out.Width, out.Height, out.Note
	if o.Tool == Compress && r.Note == "" && r.After >= r.Before { // IC-3
		r.Note = "already well optimized"
	}
	return r
}

// Message turns an error into the text of a failed row.
func Message(err error) string {
	switch {
	case errors.Is(err, heif.ErrUnsupported):
		return "HEIC variant not supported (iPhone photos only)" // IM-4a
	case errors.Is(err, heif.ErrDecoder):
		return heif.ErrDecoder.Error() // TP-8: a crash inside the module
	case errors.Is(err, heif.ErrInvalid):
		return "Damaged or invalid HEIC file"
	}
	return err.Error()
}

// OutputName is the output file name for an input (OUT-3), before IM-11.
func OutputName(input, tool, ext string) string {
	base := strings.TrimSuffix(input, filepath.Ext(input))
	switch tool {
	case Resize:
		base += "-resized"
	case Compress:
		base += "-compressed"
	}
	return base + ext
}

// writeNew writes data under name in dir, or under the first free
// "name (n).ext" (IM-11). It never replaces a file: the final rename fails
// if the name was taken in the meantime, and the next name is tried.
func writeNew(ctx context.Context, dir, name string, data []byte, names *reserved) (string, error) {
	f, err := os.CreateTemp(dir, ".desksafe-*.tmp")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = ctx.Err() // the file being processed is discarded (IM-14)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	for range 1000 {
		dst := names.reserve(dir, name)
		err := fsutil.RenameNoReplace(tmp, dst)
		if err == nil {
			return dst, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			os.Remove(tmp)
			return "", err
		}
	}
	os.Remove(tmp)
	return "", fmt.Errorf("no free name for %s", name)
}

// reserved hands out free output names, so parallel workers never pick the
// same one (IM-11).
type reserved struct {
	mu    sync.Mutex
	taken map[string]bool
}

func (r *reserved) reserve(dir, name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 0; ; n++ {
		cand := name
		if n > 0 {
			cand = base + " (" + strconv.Itoa(n) + ")" + ext
		}
		p := filepath.Join(dir, cand)
		key := strings.ToLower(p) // Windows names ignore case
		if r.taken[key] {
			continue
		}
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		r.taken[key] = true // stays taken for this batch
		return p
	}
}
