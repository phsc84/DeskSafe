// Command desksafe-cli is the scriptable command-line front end of DeskSafe.
//
// Usage: desksafe-cli pdf <command> [flags] [files...]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/pdf"
)

var version = "dev" // set via -ldflags "-X main.version=..."

var ctx = context.Background()

const usage = `DeskSafe %s

Usage:
  desksafe-cli pdf merge    -o OUT.pdf IN1.pdf IN2.pdf [...]
  desksafe-cli pdf sort     --order SPEC  [-o OUT.pdf] IN.pdf
  desksafe-cli pdf sort     --reverse     [-o OUT.pdf] IN.pdf
  desksafe-cli pdf delete   --pages SPEC  [-o OUT.pdf] IN.pdf
  desksafe-cli pdf compress [--level lossless|medium|high] [-o OUT.pdf] IN.pdf
  desksafe-cli pdf info     IN.pdf [...]

Page SPEC: comma separated pages and ranges, e.g. "3,1,2,4-10", "7-", "-3",
"10-1" (descending), "last". For sort every page must appear exactly once.

Common flags:
  -o FILE   output file (default: IN-sorted.pdf, IN-deleted.pdf, IN-compressed.pdf)
  -f        overwrite an existing output file
Input files are never modified.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 1 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Printf(usage, version)
		return nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	if args[0] != "pdf" || len(args) < 2 {
		return fmt.Errorf("unknown command %q, see 'desksafe-cli help'", strings.Join(args, " "))
	}

	cmd, rest := args[1], args[2:]
	fs := flag.NewFlagSet("pdf "+cmd, flag.ContinueOnError)
	out := fs.String("o", "", "output file")
	force := fs.Bool("f", false, "overwrite existing output")
	order := fs.String("order", "", "new page order (sort)")
	reverse := fs.Bool("reverse", false, "reverse page order (sort)")
	pages := fs.String("pages", "", "pages to delete (delete)")
	level := fs.String("level", "medium", "lossless|medium|high (compress)")
	if err := fs.Parse(interleave(rest)); err != nil {
		return err
	}
	files := fs.Args()

	start := time.Now()
	var err error
	switch cmd {
	case "merge":
		err = cmdMerge(files, *out, *force)
	case "sort":
		err = cmdSort(files, *out, *force, *order, *reverse)
	case "delete":
		err = cmdDelete(files, *out, *force, *pages)
	case "compress":
		err = cmdCompress(files, *out, *force, *level)
	case "info":
		return cmdInfo(files)
	default:
		return fmt.Errorf("unknown pdf command %q", cmd)
	}
	if err == nil {
		fmt.Printf("done in %s\n", time.Since(start).Round(time.Millisecond))
	}
	return err
}

// interleave lets flags appear after file arguments ("x.pdf -o y.pdf"),
// which the std flag package doesn't support on its own.
func interleave(args []string) []string {
	takesValue := map[string]bool{"-o": true, "--o": true, "-order": true, "--order": true,
		"-pages": true, "--pages": true, "-level": true, "--level": true}
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			pos = append(pos, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(a, "-") && len(a) > 1:
			flags = append(flags, a)
			if takesValue[a] && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
		default:
			pos = append(pos, a)
		}
	}
	return append(append(flags, "--"), pos...)
}

func oneInput(files []string) (string, error) {
	if len(files) != 1 {
		return "", fmt.Errorf("expected exactly one input file, got %d", len(files))
	}
	return files[0], nil
}

func output(in, out, suffix string, inputs ...string) (string, error) {
	if out == "" {
		out = fsutil.SiblingName(in, suffix)
	}
	for _, f := range append(inputs, in) {
		if fsutil.SameFile(f, out) {
			return "", fmt.Errorf("output %s would overwrite an input file", out)
		}
	}
	return out, nil
}

func cmdMerge(files []string, out string, force bool) error {
	if len(files) < 2 {
		return errors.New("merge needs at least two input files")
	}
	if out == "" {
		return errors.New("merge requires -o OUT.pdf")
	}
	if _, err := output(files[0], out, "", files...); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(out, force, func(tmp string) error { return pdf.Merge(ctx, files, tmp) }); err != nil {
		return err
	}
	fmt.Printf("merged %d files -> %s\n", len(files), out)
	return nil
}

func cmdSort(files []string, out string, force bool, order string, reverse bool) error {
	in, err := oneInput(files)
	if err != nil {
		return err
	}
	if (order == "") == !reverse {
		return errors.New("sort needs exactly one of --order SPEC or --reverse")
	}
	if out, err = output(in, out, "sorted"); err != nil {
		return err
	}
	if reverse {
		order = "last-1"
	}
	if err := fsutil.WriteAtomic(out, force, func(tmp string) error { return pdf.Reorder(ctx, in, tmp, order) }); err != nil {
		return err
	}
	fmt.Printf("reordered -> %s\n", out)
	return nil
}

func cmdDelete(files []string, out string, force bool, pages string) error {
	in, err := oneInput(files)
	if err != nil {
		return err
	}
	if pages == "" {
		return errors.New("delete requires --pages SPEC")
	}
	if out, err = output(in, out, "deleted"); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(out, force, func(tmp string) error { return pdf.DeletePages(ctx, in, tmp, pages) }); err != nil {
		return err
	}
	n, _ := pdf.PageCount(ctx, out)
	fmt.Printf("deleted pages %s -> %s (%d pages left)\n", pages, out, n)
	return nil
}

func cmdCompress(files []string, out string, force bool, levelStr string) error {
	in, err := oneInput(files)
	if err != nil {
		return err
	}
	level, err := pdf.ParseLevel(levelStr)
	if err != nil {
		return err
	}
	if out, err = output(in, out, "compressed"); err != nil {
		return err
	}
	var st pdf.CompressStats
	err = fsutil.WriteAtomic(out, force, func(tmp string) error {
		st, err = pdf.Compress(ctx, in, tmp, level)
		return err
	})
	if err != nil {
		return err
	}
	before, after := fileSize(in), fileSize(out)
	fmt.Printf("compressed -> %s\n  %s -> %s (%.1f%%), images re-encoded: %d/%d\n",
		out, human(before), human(after), 100*float64(after-before)/float64(max(before, 1)),
		st.ImagesRewritten, st.ImagesSeen)
	if after >= before {
		fmt.Println("  note: no gain; the input was already well optimized")
	}
	return nil
}

func cmdInfo(files []string) error {
	if len(files) == 0 {
		return errors.New("info needs at least one file")
	}
	for _, f := range files {
		n, err := pdf.PageCount(ctx, f)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		fmt.Printf("%s: %d pages, %s\n", f, n, human(fileSize(f)))
	}
	return nil
}

func fileSize(p string) int64 {
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func human(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
