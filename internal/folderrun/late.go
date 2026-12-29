package folderrun

import (
	"context"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// takeName gives an output its final name after the original is gone, if it has another one (FP-3).
func (r *run) takeName(row *Row, out string, before fs.FileInfo) {
	name := filepath.Base(row.Path)
	final := r.t.FinalName(name)
	if final == r.t.OutputNames(name)[0] {
		return
	}
	n := &lateName{from: out, to: filepath.Join(filepath.Dir(out), final), before: before}
	if err := n.take(row); fsutil.InUse(err) {
		row.late = n
	} else if err != nil {
		n.failed(row, err)
	}
}

// lateName is a final name that an output couldn't take yet because another program had it open: a cloud service
// holds a new file while it uploads it (SF-130).
type lateName struct {
	from, to string
	before   fs.FileInfo
}

func (n *lateName) take(row *Row) error {
	err := rename(n.from, n.to)
	if err == nil {
		fsutil.CopyTimes(n.before, n.to) //nolint:errcheck // Windows may keep other times for a reused name
		row.Output, row.late = filepath.Base(n.to), nil
	}
	return err
}

func (n *lateName) failed(row *Row, err error) {
	row.Warnings = append(row.Warnings, "the new file is still called "+filepath.Base(n.from)+": "+fsutil.Reason(err))
	row.late = nil
}

// Tests change them.
var (
	rename   = fsutil.RenameNoReplace
	patience = 30 * time.Second // without any output getting its name
)

// nameLate gives the outputs their final names that were in use before. Uploads end one after the other, so it goes
// on as long as some succeed. A cancel ends it.
func (r *run) nameLate(ctx context.Context, rows []Row) {
	for last := time.Now(); ; {
		waiting := 0
		for i := range rows {
			row := &rows[i]
			if row.late == nil {
				continue
			}
			err := row.late.take(row)
			switch {
			case err == nil:
				last = time.Now()
			case ctx.Err() != nil || !fsutil.InUse(err) || time.Since(last) > patience:
				row.late.failed(row, err)
			default:
				waiting++
				r.p.Current = row.Path
			}
		}
		if waiting == 0 {
			return
		}
		r.p.EtaMs = 0
		r.report()
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
}
