package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/disk"
	"pagezero/internal/ide"
)

// dlgRig opens one dialog for TestEveryDialogButtonIsInTheRing.
type dlgRig struct {
	open   func(h *harness) // opens the dialog (fakes for what a button does)
	isOpen func(h *harness) bool
}

// dialogLayouts are the functions of the app that draw a dialog, found by
// the dialog role they give their window (dlgSem), so a new dialog is
// noticed without a list to keep.
func dialogLayouts(t *testing.T) []string {
	t.Helper()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || fd.Name.Name == "dlgSem" {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if se, ok := c.Fun.(*ast.SelectorExpr); ok && se.Sel.Name == "dlgSem" {
						set[fd.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	var out []string
	for n := range set {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func relRigHarness(t *testing.T) *harness {
	root := t.TempDir()
	makeImage(t, filepath.Join(root, "n.d81"), disk.D81, nil, nil)
	h := newHarness(t, root, nil)
	h.s.openPath(filepath.Join(root, "n.d81"))
	h.frame()
	return h
}

func dialogRigs() map[string]dlgRig {
	rigs := map[string]dlgRig{
		"layoutExamples": {
			open:   func(h *harness) { h.s.openExamples() },
			isOpen: func(h *harness) bool { return h.s.exw.open },
		},
		"layoutTools": {
			open:   func(h *harness) { h.s.openTools("") },
			isOpen: func(h *harness) bool { return h.s.xt.open },
		},
		"layoutNewProject": {
			open:   func(h *harness) { h.s.runCommand(ide.CmdFileNewProject) },
			isOpen: func(h *harness) bool { return h.s.np.open },
		},
		"layoutRoutines": {
			open:   func(h *harness) { h.s.openRoutines() },
			isOpen: func(h *harness) bool { return h.s.rw.open },
		},
		"layoutRelForm": {
			open:   func(h *harness) { h.s.diskNewREL(h.s.disk.cur) },
			isOpen: func(h *harness) bool { return h.s.disk.rel.open && h.s.disk.rel.creating },
		},
		"layoutRecords": {
			open: func(h *harness) {
				h.s.diskNewREL(h.s.disk.cur)
				h.frame()
				h.s.disk.rel.form[0].SetText("REC")
				h.s.relFormCreate()
			},
			isOpen: func(h *harness) bool { return h.s.disk.rel.open && !h.s.disk.rel.creating },
		},
		// The Encyclopedia is a panel, not a window, but has the same ring.
		"layoutEncyclopedia": {
			open: func(h *harness) {
				h.s.enc.cat = synthCatalogue(h.t) // not the embedded one: it is process-wide
				h.s.openEncyclopedia("")
			},
			isOpen: func(h *harness) bool { return h.s.enc.open },
		},
	}
	return rigs
}

// Dialogs that are not walked by the generic rigs, with the reason.
var dialogRingExempt = map[string]string{
	"layoutModal":    "question boxes have their own Tab ring (TestModalTabReachesEveryButton)",
	"layoutPalette":  "the command palette is a list with one text field and no buttons",
	"layoutSettings": "Settings has its own ring of rows and fields with a Close button (settings tests)",
	"layoutTool":     "walked per tool in TestEveryToolDialogButtonIsInTheRing",
}

func TestEveryDialogButtonIsInTheRing(t *testing.T) {
	rigs := dialogRigs()
	for _, fn := range dialogLayouts(t) {
		if why, ok := dialogRingExempt[fn]; ok {
			if why == "" {
				t.Errorf("%s: exemption without a reason", fn)
			}
			continue
		}
		if _, ok := rigs[fn]; !ok {
			t.Errorf("%s draws a dialog but has no rig in dialogRigs and no exemption: add its buttons to a dlgRing and a rig", fn)
		}
	}
	for name, rig := range rigs {
		t.Run(name, func(t *testing.T) {
			var h *harness
			if strings.Contains(name, "Rel") || strings.Contains(name, "Records") {
				h = relRigHarness(t)
			} else {
				h = ringHarness(t)
			}
			h.s.dlg.chooseFolder = func() (string, error) { return t.TempDir(), nil }
			h.s.xt.openURL = func(string) error { return nil }
			p := newBtnProbe()
			h.s.probe = p
			for range 3 {
				h.frame()
			}
			base := map[*btnState]bool{}
			for st := range p.drawn {
				base[st] = true
			}
			h.s.probe = nil
			rig.open(h)
			walkRing(t, h, base, rig.isOpen)
		})
	}
}

// walkRing Tabs through the dialog open in h: every button it draws
// (the ones not in base, the screen before it) must get the keyboard ring at
// some point, and Enter on it must press it.
func walkRing(t *testing.T, h *harness, base map[*btnState]bool, isOpen func(*harness) bool) {
	t.Helper()
	s := h.s
	p := newBtnProbe()
	s.probe = p
	t.Cleanup(func() { s.probe = nil })
	for range 4 {
		h.frame()
	}
	if !isOpen(h) {
		t.Fatal("the dialog did not open")
	}
	dlg := map[*btnState]string{}
	for st, l := range p.drawn {
		if !base[st] {
			dlg[st] = l
		}
	}
	if len(dlg) == 0 {
		t.Fatal("the dialog draws no button")
	}
	reached, pressed := map[*btnState]bool{}, map[*btnState]bool{}
	for i := 0; i < 100 && (len(reached) < len(dlg) || len(pressed) < len(dlg)); i++ {
		h.press(key.NameTab, 0)
		p.focused = map[*btnState]bool{}
		p.fired = map[*btnState]int{}
		h.frame()
		var cur *btnState
		for st := range p.focused {
			if _, ok := dlg[st]; ok {
				cur = st
			}
		}
		if cur == nil {
			continue
		}
		reached[cur] = true
		h.press(key.NameReturn, 0)
		if p.fired[cur] > 0 {
			pressed[cur] = true
		}
		if !isOpen(h) {
			t.Fatalf("Enter on %q closed the dialog although a probe was set", dlg[cur])
		}
	}
	for st, l := range dlg {
		if !reached[st] {
			t.Errorf("Tab never reaches the button %q", l)
		} else if !pressed[st] {
			t.Errorf("Enter on the button %q does not press it", l)
		}
	}
}

// The tool dialogs (table, gradient, text, scroller, calculator) share one
// window with their own fields.
func TestEveryToolDialogButtonIsInTheRing(t *testing.T) {
	for _, kind := range []string{"table", "gradient", "text", "scroller", "calc"} {
		t.Run(kind, func(t *testing.T) {
			h := ringHarness(t)
			p := newBtnProbe()
			h.s.probe = p
			for range 3 {
				h.frame()
			}
			base := map[*btnState]bool{}
			for st := range p.drawn {
				base[st] = true
			}
			h.s.probe = nil
			h.s.openTool(kind)
			walkRing(t, h, base, func(h *harness) bool { return h.s.td != nil })
		})
	}
}

// A question box: Tab reaches every button and Enter answers with it.
func TestModalTabReachesEveryButton(t *testing.T) {
	const n = 3
	for want := range n {
		h := ringHarness(t)
		got := -1
		var btns []modalBtn
		for i := range n {
			btns = append(btns, modalBtn{label: string(rune('A' + i)), act: func() { got = i }})
		}
		h.s.showModalFull("Title", "Question?", nil, nil, btns...)
		h.frame()
		h.frame()
		start := h.s.modal.sel
		steps := (want - start + n) % n
		h.tab(steps, 0)
		h.press(key.NameReturn, 0)
		if got != want {
			t.Fatalf("Tab x%d then Enter answered %d, want %d", steps, got, want)
		}
	}
}
