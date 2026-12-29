package core

import (
	"context"
	"os"

	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
)

// ArchiveTool is Archive (PDF/A) for a folder run (docs/SPEC-folders.md); also converts files that are
// marked as PDF/A already (FP-2).
func (c *Core) ArchiveTool(also bool) folderrun.Tool { return c.archive(also) }

func (c *Core) archive(also bool) folderrun.PDFA {
	return folderrun.PDFA{Analyzer: c.PDFA.Analyze, Converter: c.PDFA.Convert, Rechecker: c.PDFA.Recheck, WorkRoot: c.tempDir, Also: also}
}

// ConvertTool is Convert for a folder run; all takes every picture instead of HEIC only (FC-1).
func ConvertTool(o img.Options, all bool) (folderrun.Tool, error) {
	o.Tool = img.Convert
	if err := o.Check(); err != nil {
		return nil, err
	}
	return folderrun.Images{Options: o, All: all}, nil
}

// SmallerTool is Resize or Compress for a folder run (FS-1). Its options only matter when it runs, so a
// folder can be counted while they are being typed.
func SmallerTool(o img.Options) folderrun.Tool { return folderrun.Smaller{Options: o} }

// CompressTool is Compress for PDFs in a folder run.
func (c *Core) CompressTool(level pdf.Level) folderrun.Tool {
	return folderrun.SmallerPDF{Opener: c.pdf.Open, Compressor: func(ctx context.Context, in, out string) error {
		_, err := c.pdf.Compress(ctx, in, out, level, nil)
		return err
	}}
}

// ScanFolder counts the files of a folder (FR-4); report gets their number meanwhile. The error is
// folderrun.ErrTooMany for more than a run may have (FR-5).
func (c *Core) ScanFolder(ctx context.Context, o folderrun.Options, t folderrun.Tool, report func(Progress)) (*folderrun.Scan, error) {
	files, err := folderrun.Find(ctx, o, t, func(n int) {
		if n%50 == 0 { // often enough to watch
			report(Progress{Done: n})
		}
	})
	if err != nil {
		return nil, err
	}
	del, end := c.Originals()
	defer end()
	return folderrun.Summarize(o, files, del.NoBin), nil
}

// RunFolder converts a folder. Originals are only deleted when o says so, and only of files this run finds
// itself (FR-25).
func (c *Core) RunFolder(ctx context.Context, o folderrun.RunOptions, t folderrun.Tool, report func(Progress)) ([]folderrun.Row, Progress, error) {
	del, end := c.Originals()
	defer end()
	return folderrun.Run(ctx, o, t, del, report)
}

// FindKept lists the originals of a folder that have their PDF/A (SPEC-folders section 6a). drive is that of the
// folder if it has no Recycle Bin.
func (c *Core) FindKept(ctx context.Context, o folderrun.Options, report func(Progress)) (kept []folderrun.Pair, drive string, err error) {
	kept, err = folderrun.FindKept(ctx, o, c.archive(true), report)
	del, end := c.Originals()
	defer end()
	if name, none := del.NoBin(o.Root); none {
		drive = name
	}
	return kept, drive, err
}

// ReplaceKept puts the PDF/A in the place of the originals that the user has compared with it.
func (c *Core) ReplaceKept(ctx context.Context, o folderrun.RunOptions, kept []folderrun.Pair, report func(Progress)) ([]folderrun.Row, Progress, error) {
	del, end := c.Originals()
	defer end()
	return folderrun.ReplaceKept(ctx, o, c.archive(true), del, kept, report)
}

// WriteReport saves the results of a folder run as CSV (FR-23).
func WriteReport(path string, rows []folderrun.Row) error {
	return fsutil.WriteAtomic(path, func(tmp string) error {
		f, err := os.Create(tmp)
		if err != nil {
			return err
		}
		err = folderrun.WriteReport(f, rows)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	})
}
