package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestGoToSymbolListsProjectSymbols(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	if h.s.sym.idx != nil {
		t.Fatal("the symbol index started before it was asked for")
	}
	h.s.disp.Do(ide.CmdGoSymbol)
	h.frame()
	if !h.s.pal.open || h.s.pal.mode != palSymbols {
		t.Fatal("the symbol list did not open")
	}
	h.waitFor("the index", func() bool { d, _ := h.s.sym.idx.Done(); return d })
	h.s.pal.ed.SetText("@util")
	h.s.refilter()
	var got *palItem
	for i := range h.s.pal.items {
		if h.s.pal.items[i].title == "util" {
			got = &h.s.pal.items[i]
		}
	}
	if got == nil || got.file != "src/lib/util.asm" {
		t.Fatalf("util not found: %+v", h.s.pal.items)
	}
	h.s.pal.sel = 0
	for i := range h.s.pal.items {
		if h.s.pal.items[i].title == "util" {
			h.s.pal.sel = i
		}
	}
	h.s.paletteRun(h.s.pal.sel)
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(filepath.ToSlash(cur.od.doc.Path), "src/lib/util.asm") {
		t.Fatalf("the symbol did not open its file")
	}

	// A save puts new symbols in the index.
	p := filepath.Join(root, "src", "lib", "util.asm")
	if err := os.WriteFile(p, []byte("util\trts\nfresh_label nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.sym.idx.UpdateFile("src/lib/util.asm")
	if len(h.s.sym.idx.Lookup("fresh_label")) != 1 {
		t.Error("the changed file was not read again")
	}
}

func TestGoToBasicLineFindsOtherFiles(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.s.symIndex()
	h.waitFor("the index", func() bool { d, _ := h.s.sym.idx.Done(); return d })
	// Alpha.bas and zeta/inner/a.bas both have line 10: a list opens.
	h.s.gotoBasicLine("10")
	if !h.s.pal.open || h.s.pal.mode != palRefs || len(h.s.pal.items) != 2 {
		t.Fatalf("expected a list of two files, open=%v items=%+v", h.s.pal.open, h.s.pal.items)
	}
	h.s.paletteRun(0)
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, ".bas") {
		t.Fatal("no BASIC file opened")
	}
}
