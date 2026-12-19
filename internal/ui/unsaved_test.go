package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/sfx"
	"pagezero/internal/theme"

	gioexp "gioui.org/x/explorer"
)

// Every type in this package that carries a dirty flag or a Dirty/Modified
// method is either unsaved work in the registry or exempt with a reason.
func TestUnsavedRegistry(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	must(t, err)
	found := map[string]bool{}
	flag := func(n string) bool { return n == "dirty" || n == "modified" || n == "Dirty" || n == "Modified" }
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.GenDecl:
					for _, sp := range d.Specs {
						ts, ok := sp.(*ast.TypeSpec)
						st, ok2 := ast.Expr(nil), false
						if ok {
							var s *ast.StructType
							s, ok2 = ts.Type.(*ast.StructType)
							if ok2 {
								for _, fl := range s.Fields.List {
									if id, ok := fl.Type.(*ast.Ident); ok && id.Name == "bool" {
										for _, n := range fl.Names {
											if flag(n.Name) {
												found[ts.Name.Name] = true
											}
										}
									}
								}
							}
						}
						_ = st
					}
				case *ast.FuncDecl:
					if d.Recv != nil && flag(d.Name.Name) && d.Type.Results != nil && len(d.Type.Results.List) == 1 {
						if id, ok := d.Type.Results.List[0].Type.(*ast.Ident); ok && id.Name == "bool" {
							rt := d.Recv.List[0].Type
							if se, ok := rt.(*ast.StarExpr); ok {
								rt = se.X
							}
							if id, ok := rt.(*ast.Ident); ok {
								found[id.Name] = true
							}
						}
					}
				}
			}
		}
	}
	for name := range found {
		if strings.HasSuffix(name, "Work") {
			continue // the adapters of the registry itself
		}
		if _, ok := unsavedExempt[name]; !ok && !slices.Contains(unsavedRegistered, name) {
			t.Errorf("type %s has a dirty flag but is not in unsavedRegistered or unsavedExempt (see unsaved.go)", name)
		}
	}
	for _, n := range unsavedRegistered {
		if _, ok := unsavedExempt[n]; ok {
			t.Errorf("%s is both registered and exempt", n)
		}
	}
}

func sfxRig(t *testing.T) (*harness, string) {
	h, root := saveRig(t)
	h.s.openMusic(musicTabSFX)
	f := &h.s.mus.sfx
	f.bank.Effects[0].Volume = 3
	h.s.sfxChanged()
	if !f.dirty {
		t.Fatal("not dirty")
	}
	return h, filepath.Join(root, filepath.FromSlash(sfxFileRel))
}

func TestUnsavedSFXAsksAndSaveAllSaves(t *testing.T) {
	h, path := sfxRig(t)
	if n := h.s.unsavedNames(); len(n) != 1 || n[0] != sfxFileRel {
		t.Fatalf("names %v", n)
	}
	quit := false
	h.s.askUnsaved(func() { quit = true })
	if h.s.modal == nil || quit {
		t.Fatal("quit did not ask")
	}
	answerModal(h, 0) // Save all
	if !quit {
		t.Fatal("quit did not go on after Save all")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bank, perr := sfx.Parse(b)
	if perr != nil || bank.Effects[0].Volume != 3 || h.s.mus.sfx.dirty {
		t.Fatalf("not saved: %v %v", perr, h.s.mus.sfx.dirty)
	}
}

func TestUnsavedSFXDiscardWritesNothing(t *testing.T) {
	h, path := sfxRig(t)
	quit := false
	h.s.askUnsaved(func() { quit = true })
	answerModal(h, 1) // Don't save
	if !quit {
		t.Fatal("Don't save did not go on")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("discarded effects were written")
	}
}

func TestUnsavedSFXDroppedOnProjectClose(t *testing.T) {
	h, _ := sfxRig(t)
	h.s.resetTabs()
	if h.s.mus.sfx.dirty || h.s.mus.sfx.loaded || len(h.s.unsavedNames()) != 0 {
		t.Fatal("effects survive the project")
	}
}

func TestUnsavedBinaryTabAsks(t *testing.T) {
	h, root := saveRig(t)
	p := filepath.Join(root, "x.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	h.s.openBin(p, false)
	var bt *binTab
	for _, g := range h.s.groups() {
		for _, tb := range g.tabs {
			if tb.bt != nil {
				bt = tb.bt
			}
		}
	}
	if bt == nil {
		t.Fatal("no hex tab")
	}
	must(t, bt.doc.Set(0, 9))
	if n := h.s.unsavedNames(); len(n) != 1 || n[0] != "x.bin" {
		t.Fatalf("names %v", n)
	}
	h.s.askUnsaved(func() {})
	answerModal(h, 0)
	if b, _ := os.ReadFile(p); b[0] != 9 {
		t.Fatalf("not saved: %v", b)
	}
}

// File > Save All asks for the name of an untitled tab and says what it saved.
func TestSaveAllCmdUntitledAsksSaveAs(t *testing.T) {
	h, root := saveRig(t)
	h.s.newUntitled()
	un := h.s.cur
	editDoc(t, un, "; new\n")
	out := filepath.Join(root, "fresh.asm")
	h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	h.s.saveAllCmd()
	h.waitFor("save as", func() bool { return un.doc.Path == out && h.s.status == "Saved: fresh.asm" })
	if b, _ := os.ReadFile(out); string(b) != "; new\n" {
		t.Fatalf("new file %q", b)
	}
}

func TestSaveAllCmdCancelStops(t *testing.T) {
	h, _ := saveRig(t)
	h.s.newUntitled()
	un := h.s.cur
	editDoc(t, un, "; new\n")
	var asked atomic.Bool // the dialog goroutine sets it
	h.s.dlg.saveFile = func(string) (string, error) { asked.Store(true); return "", gioexp.ErrUserDecline }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	h.s.saveAllCmd()
	h.waitFor("dialog", func() bool { return asked.Load() && !h.s.dlg.busy })
	if un.doc.Path != "" || !un.doc.Buf.Modified() || strings.HasPrefix(h.s.status, "Saved: ") {
		t.Fatal("cancel did not stop Save All")
	}
}

// N, D, X and value changes of the Effects editor undo and redo with the
// real keys.
func TestSFXUndoRedoKeys(t *testing.T) {
	h, _ := saveRig(t)
	h.s.openMusic(musicTabSFX)
	h.frame()
	h.frame()
	f := &h.s.mus.sfx
	n := func() int { return len(f.bank.Effects) }
	if n() != 1 {
		t.Fatalf("start with %d effects", n())
	}
	h.press("N", key.ModShift)
	h.press("D", 0)
	if n() != 3 {
		t.Fatalf("%d effects after N and D", n())
	}
	h.press("X", 0)
	if n() != 2 {
		t.Fatalf("%d effects after X", n())
	}
	h.press("Z", key.ModShortcut)
	if n() != 3 {
		t.Fatalf("X not undone: %d", n())
	}
	h.press("Z", key.ModShortcut|key.ModShift)
	if n() != 2 {
		t.Fatalf("X not redone: %d", n())
	}
	h.press("Z", key.ModShortcut)
	h.press("Z", key.ModShortcut)
	h.press("Z", key.ModShortcut)
	if n() != 1 {
		t.Fatalf("N and D not undone: %d", n())
	}
	// A value change.
	vol := f.bank.Effects[0].Volume
	h.s.sfxTrack(func() { f.bank.Effects[0].Volume = (vol + 1) % 16; h.s.sfxChanged() })
	h.press("Z", key.ModShortcut)
	if f.bank.Effects[0].Volume != vol {
		t.Fatalf("value not undone: %d", f.bank.Effects[0].Volume)
	}
}

// The graph captions of the Effects editor sit on the panel colour, so they
// are readable in every theme.
func TestSFXGraphCaptionContrast(t *testing.T) {
	defer theme.Use(nil)
	for _, th := range theme.All() {
		theme.Use(th)
		if c := theme.Contrast(tok().Chrome, tok().TextSecondary); c < 4.5 {
			t.Errorf("%s: caption contrast %.2f", th.ID, c)
		}
	}
}
