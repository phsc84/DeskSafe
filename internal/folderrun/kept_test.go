package folderrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/pdfa"
)

// pagesPDFA is fakePDFA whose files have a page for each "p"; "ARCHIVED" is a PDF/A.
func pagesPDFA() PDFA {
	t := fakePDFA(true)
	look := t.Analyzer
	t.Analyzer = func(ctx context.Context, in string) (*pdfa.Analysis, error) {
		a, err := look(ctx, in)
		if b, _ := os.ReadFile(in); a != nil {
			a.Pages = strings.Count(string(b), "p")
		}
		return a, err
	}
	return t
}

func keptTree(t *testing.T) string {
	return tree(t, map[string]string{
		"in/good.pdf": "FOp", "in/good-pdfa.pdf": "ARCHIVED p",
		"in/sub/form.pdf": "FORM pp", "in/sub/form-pdfa.pdf": "ARCHIVED pp",
		"in/pages.pdf": "ppp", "in/pages-pdfa.pdf": "ARCHIVED p",
		"in/plain.pdf": "p", "in/plain-pdfa.pdf": "p",
		"in/changed.pdf": "p", "in/changed-pdfa.pdf": "ARCHIVED p",
		"in/unsure.pdf": "FORM UNCHECKED p", "in/unsure-pdfa.pdf": "ARCHIVED p",
		"in/again.pdf": "BROKEN p", "in/again-pdfa.pdf": "ARCHIVED p",
		"in/locked.pdf": "PASSWORD p", "in/locked-pdfa.pdf": "ARCHIVED p",
		"in/alone.pdf": "p", "in/orphan-pdfa.pdf": "ARCHIVED p"})
}

func find(t *testing.T, base string) map[string]Pair {
	t.Helper()
	now := time.Now()
	if err := os.Chtimes(filepath.Join(base, "in", "changed.pdf"), now, now); err != nil {
		t.Fatal(err)
	}
	l, err := FindKept(t.Context(), Options{Root: filepath.Join(base, "in"), Subfolders: true}, pagesPDFA(), func(Progress) {})
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]Pair{}
	for _, k := range l {
		m[filepath.ToSlash(k.Rel)] = k
	}
	return m
}

func TestFindKept(t *testing.T) { // KO-1, KO-2
	m := find(t, keptTree(t))
	got := map[string][]string{}
	for n, k := range m {
		got[n] = []string{k.Differs, k.Problem}
	}
	eq(t, "pairs", got, map[string][]string{"good.pdf": {"", ""}, "sub/form.pdf": {"form fields may no longer be editable", ""},
		"pages.pdf": {"", "the number of pages differs: 1 instead of 3"}, "plain.pdf": {"", "the new file isn't PDF/A-2b"},
		"unsure.pdf":  {"the new file may not be valid PDF/A, a check failed: output intent; form fields may no longer be editable", ""}, // SF-133
		"again.pdf":   {"the conversion couldn't be checked again: conversion failed (Ghostscript error): x", ""},
		"locked.pdf":  {"", "the original can't be compared: This PDF needs a password to open. Remove the password first"},
		"changed.pdf": {"", "the original was changed after the conversion; convert it again"}})
}

func TestReplaceKept(t *testing.T) { // KO-4
	base := keptTree(t)
	m := find(t, base)
	b := &bin{}
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in"), Subfolders: true}}
	if _, _, err := ReplaceKept(t.Context(), o, pagesPDFA(), b.originals(), nil, nil); err == nil {
		t.Error("nothing was chosen")
	}
	o.DeleteOriginals = true
	rows, p, err := ReplaceKept(t.Context(), o, pagesPDFA(), b.originals(), []Pair{m["good.pdf"], m["pages.pdf"], m["changed.pdf"]}, nil)
	if err != nil || p.Recycled != 1 || p.Kept != 2 || len(b.files) != 1 || rows[0].Output != "good.pdf" {
		t.Errorf("%+v %+v %v", p, rows, err)
	}
	if content(t, filepath.Join(base, "in", "good.pdf")) != "ARCHIVED p" || content(t, filepath.Join(base, "in", "pages.pdf")) != "ppp" {
		t.Error("the wrong file is left")
	}

	// The form goes to a folder. Before that, neither file may have changed since the user looked.
	o.DeleteOriginals, o.MoveOriginals = false, true
	form, in := m["sub/form.pdf"], filepath.Join(base, "in", "sub")
	for _, name := range []string{"form.pdf", "form-pdfa.pdf"} {
		path := filepath.Join(in, name)
		if err := os.Chtimes(path, time.Now(), time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, p, _ := ReplaceKept(t.Context(), o, pagesPDFA(), b.originals(), []Pair{form}, nil); p.Kept != 1 {
			t.Error(name, "was changed", p)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if rows, _, err := ReplaceKept(ctx, o, pagesPDFA(), b.originals(), []Pair{form}, nil); err == nil || len(rows) != 0 {
		t.Error("went on after a cancel", rows)
	}
	if _, p, err := ReplaceKept(t.Context(), o, pagesPDFA(), b.originals(), []Pair{form}, nil); err != nil || p.Moved != 1 {
		t.Errorf("%+v %v", p, err)
	}
	if content(t, filepath.Join(base, "in-originals", "sub", "form.pdf")) != "FORM pp" || content(t, filepath.Join(in, "form.pdf")) != "ARCHIVED pp" {
		t.Error("not replaced")
	}
}

// Without a Recycle Bin, nothing is deleted unless that was confirmed (FR-12a).
func TestReplaceKeptForGood(t *testing.T) {
	base := keptTree(t)
	good := find(t, base)["good.pdf"]
	b := &bin{none: true}
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in")}, DeleteOriginals: true}
	if _, p, err := ReplaceKept(t.Context(), o, pagesPDFA(), b.originals(), []Pair{good}, nil); err != nil || p.Kept != 1 || content(t, good.Path) != "FOp" {
		t.Errorf("%+v %v", p, err)
	}
	o.DeletePermanently = true
	if _, p, err := ReplaceKept(t.Context(), o, pagesPDFA(), b.originals(), []Pair{good}, nil); err != nil || p.DeletedPermanently != 1 || content(t, good.Path) != "ARCHIVED p" {
		t.Errorf("%+v %v", p, err)
	}
}
