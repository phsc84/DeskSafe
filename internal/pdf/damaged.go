package pdf

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/log"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Read reads and checks a PDF, as api.ReadAndValidate does. damaged reports that a part of the file can't be read:
// pdfcpu goes on without it, even with a blank page in the place of one, and says nothing (SF-69).
func Read(ctx context.Context, in string, conf func() *model.Configuration) (pc *model.Context, damaged bool, err error) {
	f, err := os.Open(in)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	before := rebuilt.n.Load()
	if pc, err = api.ReadContext(ctx, f, conf()); err != nil {
		return nil, false, err
	}
	// Before pdfcpu's check, which puts something in the place of what is missing.
	if damaged, err = unread(pc, f); err != nil {
		return nil, false, err
	}
	// A reference that leads nowhere is common, and harmless, in files of careless programs. But when pdfcpu had to
	// look for the objects itself, as the list of them is wrong, it leads to one that it couldn't read.
	damaged = damaged || rebuilt.n.Load() != before && leadsNowhere(pc)
	lost, err := validate(ctx, pc)
	return pc, damaged || lost, err
}

// validate is pdfcpu's check, which also repairs. What it removes from the catalog without a word is put back or
// reported: all bookmarks when one of them leads nowhere (SF-70), and a form that has only an XFA part (SF-71).
func validate(ctx context.Context, pc *model.Context) (lost bool, err error) {
	root, err := pc.Catalog()
	if err != nil {
		return false, err
	}
	outlines, _ := pc.DereferenceDict(root["Outlines"])
	form := root["AcroForm"]
	xfa, _ := xfaForm(pc, root)
	if err := api.ValidateContext(ctx, pc); err != nil {
		return false, err
	}
	if xfa != nil && root["AcroForm"] == nil {
		root["AcroForm"] = form
	}
	return outlines["First"] != nil && root["Outlines"] == nil, nil
}

// rebuilt counts how often pdfcpu had to make the list of a file's objects anew. It only says so in its messages
// for the command line. Of two files read at the same time, both count; that matters only if both are odd.
var rebuilt counter

type counter struct{ n atomic.Int64 }

func init() { log.SetCLILogger(&rebuilt) }

// Println and the others are those of pdfcpu's logger.
func (c *counter) Println(args ...any) {
	if strings.Contains(fmt.Sprint(args...), "repaired: xreftable") {
		c.n.Add(1)
	}
}
func (*counter) Printf(string, ...any) {}
func (*counter) Fatalf(string, ...any) {}
func (*counter) Fatalln(...any)        {}

// unread reports whether the file f lists an object that couldn't be read.
func unread(pc *model.Context, f io.ReaderAt) (bool, error) {
	for _, x := range pc.Table {
		if x == nil || x.Free || x.Object != nil || x.Offset == nil || *x.Offset == 0 {
			continue
		}
		at := make([]byte, 64)
		n, err := f.ReadAt(at, *x.Offset+pc.Read.RepairOffset)
		if err != nil && err != io.EOF {
			return false, err
		}
		if !emptyObject.Match(at[:n]) {
			return true, nil
		}
	}
	return false, nil
}

// emptyObject is an object that has nothing in it on purpose: some programs delete with it.
var emptyObject = regexp.MustCompile(`^\s*\d+\s+\d+\s+obj\s*null\b`)

// leadsNowhere reports whether an object refers to one that the file doesn't list.
func leadsNowhere(pc *model.Context) bool {
	var look func(o types.Object) bool
	look = func(o types.Object) bool {
		switch o := o.(type) {
		case types.IndirectRef:
			return pc.Table[int(o.ObjectNumber)] == nil
		case types.StreamDict:
			return look(o.Dict)
		case types.Dict:
			for _, v := range o {
				if look(v) {
					return true
				}
			}
		case types.Array:
			for _, v := range o {
				if look(v) {
					return true
				}
			}
		}
		return false
	}
	for _, x := range pc.Table {
		if x != nil && !x.Free && look(x.Object) {
			return true
		}
	}
	return false
}
