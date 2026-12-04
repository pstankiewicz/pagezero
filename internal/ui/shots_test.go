package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"
)

// TestShellScreenshots renders the IDE shell of a synthetic project to PNG
// files. It runs only with PZ_SHOTS=<dir>, because it needs a GPU context.
func TestShellScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "src", "main.asm")})
	h.size = image.Pt(1280, 800)
	h.waitTree()
	s := h.s
	s.openPath(filepath.Join(root, "src", "irq.asm"))
	s.openPath(filepath.Join(root, "src", "lib", "util.asm"))
	s.openPath(filepath.Join(root, "readme.txt"))
	s.activate(s.fgroup(), 0)
	expand := func(rel string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		h.waitFor(rel, func() bool {
			n := s.expFind(p)
			if n == nil {
				return false
			}
			if !n.open {
				s.expToggle(n)
			}
			return n.loaded
		})
	}
	expand("src")
	expand("src/lib")
	h.frame()

	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	shot := func(name string) {
		h.frame()
		h.frame()
		if err := w.Frame(&h.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.Size()})
		if err := w.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Explorer, tabs and an open menu.
	s.openTopMenu(3, false)
	shot("1-explorer-tabs-menu.png")
	s.closeMenus()

	// 2. The command palette.
	h.press("P", key.ModShortcut|key.ModShift)
	h.typeText("spl")
	shot("2-palette.png")
	h.press(key.NameEscape, 0)

	// 3. A 2x2 split; every group shows a file that is not open elsewhere.
	s.splitFocused(true)
	s.openPath(filepath.Join(root, "Alpha.bas"))
	s.splitFocused(false)
	s.openPath(filepath.Join(root, "zeta", "inner", "a.bas"))
	s.splitFocused(true)
	s.openPath(filepath.Join(root, "pagezero.toml"))
	shot("3-split-2x2.png")

	// 4. Multiple carets, a folded block and the minimap, in one group.
	s.closeMenus()
	var body strings.Builder
	for i := 0; i < 60; i++ {
		body.WriteString("section " + strings.Repeat("x", i%7+1) + "\n")
		for j := 0; j < 3; j++ {
			body.WriteString("    item value " + strings.Repeat("y", j+1) + "\n")
		}
	}
	long := filepath.Join(root, "long.txt")
	if err := os.WriteFile(long, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	s.openPath(long)
	h.frame()
	s.ed.Fold(4)
	s.ed.Fold(12)
	s.setMinimap(true, false)
	s.ed.SetCaret(0)
	s.ed.AddCaret(strings.Index(body.String(), "section xxx"))
	s.ed.AddCaret(strings.Index(body.String(), "item value yy"))
	s.ed.AddNextOccurrence()
	shot("4-multicaret-fold-minimap.png")
}
