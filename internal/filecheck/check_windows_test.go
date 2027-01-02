package filecheck

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/pdf"
)

// report is what the check of one file found.
type report struct {
	path   string
	wrong  []string // DeskSafe did something wrong, or something and didn't say so
	told   []string // something is different, and DeskSafe says so: worth a look
	passed int      // results that are as they should be
	pdfa   string   // the archived file, for veraPDF
}

func (r *report) bad(format string, args ...any) {
	r.wrong = append(r.wrong, fmt.Sprintf(format, args...))
}
func (r *report) note(format string, args ...any) {
	r.told = append(r.told, fmt.Sprintf(format, args...))
}

// checker checks one file with every PDF tool. Its outputs go to dir, never beside the original.
type checker struct {
	*report
	ctx   context.Context
	c     *core.Core
	dir   string
	in    *core.PDF
	looks []look
	texts []string
}

func check(ctx context.Context, c *core.Core, path, dir string) *report {
	k := &checker{report: &report{path: path}, ctx: ctx, c: c, dir: dir}
	before, err := sum(path)
	if err != nil {
		k.bad("can't be read: %v", err)
		return k.report
	}
	k.in = c.OpenPDF(ctx, path)
	looks, winErr := looksOf(path, dir)
	k.looks = looks
	switch {
	case k.in.Error != "" && winErr == nil:
		k.note("DeskSafe refuses it, Windows shows it: %s", k.in.Error)
	case k.in.Error != "":
		k.passed++ // both refuse it
	case winErr != nil:
		k.note("Windows can't show it, so nothing can be compared: %v", winErr)
	case len(looks) != len(k.in.Pages):
		k.bad("has %d pages for DeskSafe and %d for Windows", len(k.in.Pages), len(looks))
	default:
		if pdftotext != "" {
			if k.texts, err = textsOf(path); err != nil {
				k.texts = nil
			}
		}
		k.archive()
		k.compress()
		k.edit()
		k.merge()
		k.preview()
	}
	if after, err := sum(path); err != nil || after != before {
		k.bad("the original has changed")
	}
	return k.report
}

func sum(path string) ([32]byte, error) {
	b, err := os.ReadFile(path)
	return sha256.Sum256(b), err
}

func (k *checker) out(name string) string { return filepath.Join(k.dir, name+".pdf") }

// same compares the pages of out with pages of the original, and says what differs; "" if nothing does.
func (k *checker) same(out string, pages []pdf.PageEdit) (what string) {
	looks, err := looksOf(out, k.dir)
	if err != nil {
		return "Windows can't show the new file: " + err.Error()
	}
	if len(looks) != len(pages) {
		return fmt.Sprintf("the new file has %d pages, not %d", len(looks), len(pages))
	}
	var l []string
	for i, p := range pages {
		allowed := pageDiffers
		if p.Rotate != 0 { // Windows draws hairlines and letters a bit differently then
			allowed *= 30
		}
		if d := looks[i].differs(k.looks[p.Page-1].turned(p.Rotate)); d > allowed {
			l = append(l, fmt.Sprintf("%d (%.1f %%)", i+1, d*100))
		}
	}
	if len(l) == 0 {
		return ""
	}
	more := ""
	if len(l) > 5 {
		more = fmt.Sprintf(" and %d more", len(l)-5)
		l = l[:5]
	}
	return "looks different on page " + strings.Join(l, ", ") + more
}

func all(n int) []pdf.PageEdit {
	l := make([]pdf.PageEdit, n)
	for i := range l {
		l[i].Page = i + 1
	}
	return l
}

// textKept says how much of the text of these pages of the original can't be found in out.
func (k *checker) textKept(out string, pages []pdf.PageEdit) string {
	if k.texts == nil || len(k.texts) != len(k.looks) {
		return ""
	}
	is, err := textsOf(out)
	if err != nil {
		return "the text of the new file can't be read"
	}
	was := ""
	for _, p := range pages {
		was += k.texts[p.Page-1]
	}
	if missing, n := missingLetters(was, strings.Join(is, "")); missing > n/100+2 {
		return fmt.Sprintf("%d of %d letters can't be found in the new file", missing, n)
	}
	return ""
}

func (k *checker) archive() {
	out := k.out("archive")
	a, err := k.c.Analyze(k.ctx, k.in)
	if err != nil {
		k.bad("Archive: %v", err)
		return
	}
	r, err := k.c.Archive(k.ctx, k.in, out)
	if err != nil {
		if len(a.Blocking) > 0 {
			k.passed++
		} else {
			k.bad("Archive: %v", err)
		}
		return
	}
	if len(r.Failed) == 0 { // else DeskSafe says itself that it is none
		k.pdfa = out
	}
	var notes []string
	for _, s := range []string{k.same(out, all(len(k.looks))), k.textKept(out, all(len(k.looks))), k.aboutKept(out)} {
		if s != "" {
			notes = append(notes, s)
		}
	}
	said := slices.Concat(a.Losses, r.Failed)
	switch {
	case len(notes) == 0 && len(r.Failed) == 0:
		k.passed++
	case len(said) == 0 && slices.Contains(a.Warnings, "Print colours are converted to RGB."):
		k.note("Archive: %s. DeskSafe says: print colours are converted", strings.Join(notes, "; "))
	case len(said) == 0:
		k.bad("Archive: %s, and DeskSafe doesn't say so", strings.Join(notes, "; "))
	default:
		k.note("Archive: %s. DeskSafe says: %s", strings.Join(append(notes, "the original is kept in a folder run"), "; "), strings.Join(said, "; "))
	}
}

func (k *checker) aboutKept(out string) string {
	was, err := aboutOf(k.in.Path)
	if err != nil {
		return ""
	}
	is, err := aboutOf(out)
	switch {
	case err != nil:
		return "the properties can't be read"
	case is.title != was.title && was.title != "":
		return "the title has changed"
	case is.author != was.author && was.author != "":
		return "the author has changed"
	case !sameDate(was.created, is.created):
		return fmt.Sprintf("the date of creation was %q and is %q", was.created, is.created)
	}
	return ""
}

// sameDate compares the days and times of two PDF dates, which may be written in different ways.
func sameDate(a, b string) bool {
	d := func(s string) string {
		s = strings.TrimPrefix(s, "D:")
		return s[:min(len(s), 12)]
	}
	return a == "" || d(a) == d(b)
}

func (k *checker) compress() {
	for name, level := range map[string]pdf.Level{"losslessly": pdf.Lossless, "High": pdf.Light, "Low": pdf.Medium} {
		out := k.out("compress")
		r, err := k.c.Compress(k.ctx, k.in, out, level, func(core.Progress) {})
		if err != nil {
			k.unlessSaid("Compress "+name, err.Error())
			continue
		}
		k.result("Compress "+name, k.same(out, all(len(k.looks))), k.textKept(out, all(len(k.looks))), k.aboutKept(out))
		if r.After > r.Before+r.Before/50+4096 {
			k.note("Compress %s: %d kB became %d kB", name, r.Before>>10, r.After>>10)
		}
	}
}

// result notes what is wrong with the output of a tool; empty texts are none.
func (k *checker) result(tool string, found ...string) {
	found = slices.DeleteFunc(found, func(s string) bool { return s == "" })
	if len(found) == 0 {
		k.passed++
		return
	}
	k.unlessSaid(tool, strings.Join(found, "; "))
}

// unlessSaid: what DeskSafe says about a file before it is used is no surprise.
func (k *checker) unlessSaid(tool, what string) {
	if k.in.Damaged || k.in.Protected || k.in.OnlyXFA {
		k.note("%s: %s. DeskSafe says that the file is damaged, protected or a form of Adobe", tool, what)
		return
	}
	k.bad("%s: %s", tool, what)
}

// edit turns the order round, leaves out a page and turns another one.
func (k *checker) edit() {
	n := len(k.looks)
	pages := all(n)
	slices.Reverse(pages)
	gone := 0
	if n > 1 {
		gone = n/2 + 1
		pages = slices.DeleteFunc(pages, func(p pdf.PageEdit) bool { return p.Page == gone })
	}
	pages[0].Rotate = 90
	out := k.out("edit")
	lost, err := k.c.Rearrange(k.ctx, k.in, out, pages)
	if err != nil {
		k.unlessSaid("Edit pages", err.Error())
		return
	}
	k.result("Edit pages", k.same(out, pages), k.textKept(out, pages), k.aboutKept(out), k.noneOf(out, gone))
	k.bookmarks(out, pages, lost)
}

// noneOf looks for words that stood only on a deleted page.
func (k *checker) noneOf(out string, gone int) string {
	if gone == 0 || len(k.texts) != len(k.looks) {
		return ""
	}
	is, err := textsOf(out)
	if err != nil {
		return ""
	}
	others := strings.Join(slices.Concat(k.texts[:gone-1], k.texts[gone:]), " ")
	left := strings.Join(is, " ")
	for _, w := range strings.Fields(k.texts[gone-1]) {
		if len(w) > 3 && !strings.Contains(others, w) && strings.Contains(left, w) {
			return "a word that stood only on the deleted page is still there"
		}
	}
	return ""
}

// bookmarks compares where the bookmarks lead to.
func (k *checker) bookmarks(out string, pages []pdf.PageEdit, lost []string) {
	was, err := bookmarksOf(k.in.Path)
	if err != nil || len(was) == 0 {
		return
	}
	is, err := bookmarksOf(out)
	if err != nil {
		k.unlessSaid("Edit pages", "the bookmarks can't be read: "+err.Error())
		return
	}
	var want []bookmark
	for _, b := range was {
		if i := slices.IndexFunc(pages, func(p pdf.PageEdit) bool { return p.Page == b.page }); i >= 0 {
			want = append(want, bookmark{b.title, i + 1})
		}
	}
	missing := slices.DeleteFunc(want, func(b bookmark) bool { return slices.Contains(is, b) })
	switch {
	case len(missing) == 0:
		k.passed++
	case len(lost) > 0:
		k.note("Edit pages: %d bookmarks are missing. DeskSafe says: %s", len(missing), strings.Join(lost, "; "))
	default:
		k.bad("Edit pages: %d bookmarks are missing or lead to another page, e.g. %q", len(missing), missing[0].title)
	}
}

func (k *checker) merge() {
	out := k.out("merge")
	if err := k.c.Merge(k.ctx, []*core.PDF{k.in, k.in}, out, true); err != nil {
		k.unlessSaid("Merge", err.Error())
		return
	}
	twice := slices.Concat(all(len(k.looks)), all(len(k.looks)))
	k.result("Merge", k.same(out, twice), k.textKept(out, twice))
}

// preview compares DeskSafe's own picture of the first and the last page.
func (k *checker) preview() {
	for _, p := range slices.Compact([]int{1, len(k.looks)}) {
		im, err := k.c.Thumb(k.ctx, k.in, p, true)
		if err != nil {
			k.unlessSaid("Preview", err.Error())
			return
		}
		if d := lookOf(im).differs(k.looks[p-1]); d > 0.01 { // drawn by another program: letters are thicker
			k.note("Preview: page %d looks different from the one of Windows (%.1f %%)", p, d*100)
			return
		}
	}
	k.passed++
}
