package filecheck

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/pdf"
)

// pdftotext comes with Git for Windows; "" without it.
var pdftotext = func() string {
	if p, err := exec.LookPath("pdftotext"); err == nil {
		return p
	}
	p := filepath.Join(os.Getenv("ProgramFiles"), "Git", "mingw64", "bin", "pdftotext.exe")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}()

// textsOf returns the text that another program finds on each page.
func textsOf(path string) ([]string, error) {
	out, err := exec.Command(pdftotext, "-q", "-enc", "UTF-8", path, "-").Output()
	if err != nil {
		return nil, err
	}
	pages := strings.Split(string(out), "\f")
	return pages[:len(pages)-1], nil
}

// letters counts the letters and digits of a text, as their order and spaces may change.
func letters(text string) map[rune]int {
	n := map[rune]int{}
	for _, r := range pdfLigatures.Replace(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n[r]++
		}
	}
	return n
}

var pdfLigatures = strings.NewReplacer("ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi", "ﬄ", "ffl")

// missingLetters is how many letters of was aren't in is, and how many was has.
func missingLetters(was, is string) (missing, all int) {
	have := letters(is)
	for r, n := range letters(was) {
		all += n
		missing += max(0, n-have[r])
	}
	return missing, all
}

// about is what the properties of a document say.
type about struct{ title, author, created string }

func aboutOf(path string) (a about, err error) {
	pc, _, err := pdf.Read(context.Background(), path, pdf.Config)
	if err != nil || pc.Info == nil {
		return a, err
	}
	d, err := pc.DereferenceDict(*pc.Info)
	if err != nil {
		return a, err
	}
	text := func(key string) string {
		o, err := pc.Dereference(d[key])
		if err != nil || o == nil {
			return ""
		}
		s, err := types.StringOrHexLiteral(o)
		if err != nil || s == nil {
			return ""
		}
		return *s
	}
	return about{text("Title"), text("Author"), text("CreationDate")}, nil
}

// bookmark is a bookmark that leads to a page, from 1.
type bookmark struct {
	title string
	page  int
}

// bookmarksOf follows the tree itself: pdfcpu leaves out everything below a heading that leads nowhere.
func bookmarksOf(path string) (all []bookmark, err error) {
	pc, _, err := pdf.Read(context.Background(), path, pdf.Config)
	if err != nil {
		return nil, err
	}
	root, err := pc.Catalog()
	if err != nil {
		return nil, err
	}
	top, err := pc.DereferenceDict(root["Outlines"])
	if err != nil || top == nil {
		return nil, err
	}
	seen := 0
	var walk func(o types.Object) error
	walk = func(o types.Object) error {
		for o != nil {
			if seen++; seen > 100_000 {
				return errors.New("the bookmarks have no end")
			}
			d, err := pc.DereferenceDict(o)
			if err != nil {
				return err
			}
			title, err := pc.DereferenceText(d["Title"])
			if err != nil {
				return err
			}
			to := d["Dest"]
			if to == nil {
				if act, err := pc.DereferenceDict(d["A"]); err == nil {
					to = act["D"]
				}
			}
			if to, err = pc.Dereference(to); err != nil {
				return err
			}
			if to != nil {
				if page, err := pdfcpu.PageNrFromDestination(context.Background(), pc, to); err == nil && page > 0 {
					all = append(all, bookmark{title, page})
				}
			}
			if err := walk(d["First"]); err != nil {
				return err
			}
			o = d["Next"]
		}
		return nil
	}
	return all, walk(top["First"])
}

// verapdf returns for each of files why it is no PDF/A-2b, "" if it is one; nil if veraPDF isn't there.
func verapdf(files []string) (map[string]string, error) {
	program := os.Getenv("VERAPDF")
	if program == "" || len(files) == 0 {
		return nil, nil
	}
	args := append([]string{"--flavour", "2b", "--format", "text", "-v"}, files...)
	var out, said bytes.Buffer
	c := exec.Command(program, args...)
	c.Stdout, c.Stderr = &out, &said
	err := c.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) { // 1: some are none
		return nil, err
	}
	result := map[string]string{}
	last := ""
	for line := range strings.Lines(out.String()) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "PASS "):
			last = pathIn(line, files)
			result[last] = ""
		case strings.HasPrefix(line, "FAIL ") && pathIn(line, files) != "":
			last = pathIn(line, files)
			result[last] = "no PDF/A-2b:"
		case strings.HasPrefix(line, "FAIL ") && last != "":
			result[last] += " " + strings.TrimPrefix(line, "FAIL ")
		}
	}
	if len(result) != len(files) {
		return result, errors.New("veraPDF didn't check every file: " + said.String())
	}
	return result, nil
}

func pathIn(line string, files []string) string {
	for _, f := range files {
		if strings.Contains(line, f) {
			return f
		}
	}
	return ""
}
