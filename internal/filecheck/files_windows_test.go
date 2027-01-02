package filecheck

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/testutil/winpdf"
)

var (
	files  = flag.String("files", "", "check the PDFs of this folder instead of the made-up ones")
	result = flag.String("report", "", "write what was found to this file")
)

func TestMain(m *testing.M) {
	flag.Parse()
	code := m.Run()
	winpdf.Exit(code)
}

// checkAll checks files side by side and sorts the worst to the top.
func checkAll(t *testing.T, paths []string) []*report {
	t.Helper()
	c, err := core.New(t.TempDir(), func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	reports := make([]*report, len(paths))
	next := make(chan int)
	var wg sync.WaitGroup
	for range 3 { // Ghostscript needs much memory
		wg.Go(func() {
			for i := range next {
				reports[i] = check(context.Background(), c, paths[i], t.TempDir())
				if *files != "" {
					fmt.Printf("%d of %d: %s\n", i+1, len(paths), filepath.Base(paths[i]))
				}
			}
		})
	}
	for i := range paths {
		next <- i
	}
	close(next)
	wg.Wait()

	var archived []string
	for _, r := range reports {
		if r.pdfa != "" {
			archived = append(archived, r.pdfa)
		}
	}
	for list := range slices.Chunk(archived, 50) { // the command line has a limit
		valid, err := verapdf(list)
		if err != nil {
			t.Errorf("veraPDF: %v", err)
		}
		for _, r := range reports {
			if why, ok := valid[r.pdfa]; ok && why != "" {
				r.bad("Archive: veraPDF says %s", why)
			} else if ok {
				r.passed++
			}
		}
	}
	slices.SortStableFunc(reports, func(a, b *report) int {
		return cmp.Or(cmp.Compare(len(b.wrong), len(a.wrong)), cmp.Compare(len(b.told), len(a.told)))
	})
	return reports
}

// TestSamples checks the made-up files: nothing may go wrong without DeskSafe saying so.
func TestSamples(t *testing.T) {
	if *files != "" {
		t.Skip("checks the files of a folder")
	}
	if testing.Short() {
		t.Skip("takes a minute")
	}
	list := samples(t)
	for _, r := range checkAll(t, list) {
		for _, w := range r.wrong {
			t.Errorf("%s: %s", filepath.Base(r.path), w)
		}
		for _, n := range r.told {
			t.Logf("%s: %s", filepath.Base(r.path), n)
		}
	}
}

// TestFiles checks the PDFs of the folder in -files. It only reads them; what it makes goes to a temporary folder.
func TestFiles(t *testing.T) {
	if *files == "" {
		t.Skip("needs -files")
	}
	var list []string
	err := filepath.WalkDir(*files, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.EqualFold(filepath.Ext(path), ".pdf") {
			list = append(list, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no PDFs in ", *files)
	}
	var b strings.Builder
	wrong, look := 0, 0
	for _, r := range checkAll(t, list) {
		name, err := filepath.Rel(*files, r.path)
		if err != nil {
			name = r.path
		}
		if len(r.wrong) > 0 {
			wrong++
		} else if len(r.told) > 0 {
			look++
		}
		if len(r.wrong)+len(r.told) > 0 {
			fmt.Fprintf(&b, "\n%s (%d checks passed)\n", name, r.passed)
		}
		for _, w := range r.wrong {
			fmt.Fprintf(&b, "  WRONG  %s\n", w)
		}
		for _, n := range r.told {
			fmt.Fprintf(&b, "  look   %s\n", n)
		}
	}
	text := fmt.Sprintf("%d PDFs: %d with something wrong, %d worth a look, %d without a finding\n%s", len(list), wrong, look, len(list)-wrong-look, b.String())
	if *result != "" {
		if err := os.WriteFile(*result, []byte(text), 0o600); err != nil {
			t.Error(err)
		}
	}
	if wrong > 0 {
		t.Errorf("%d of %d PDFs have something wrong; see the report", wrong, len(list))
	}
}
