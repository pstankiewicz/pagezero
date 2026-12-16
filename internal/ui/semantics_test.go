package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/semantic"

	"pagezero/internal/ide"
)

// semNodes returns the semantic tree of the last frame as the flat list
// Gio builds (every node once; the first top-level node is the root).
func (h *harness) semNodes() []input.SemanticNode {
	return h.router.AppendSemantics(nil)
}

// checkClickable fails for every node that takes clicks and has no accessible
// name or no role. A node without a class is allowed when it is a panel or a
// dialog (its role word is in the description) and the window-wide scrim
// behind a dialog, which only swallows clicks.
func (h *harness) checkClickable(what string) (clickable int) {
	h.t.Helper()
	win := image.Rectangle{Max: h.size}
	for _, n := range h.semNodes() {
		d := n.Desc
		if d.Gestures&input.ClickGesture == 0 {
			continue
		}
		if d.Bounds == win && d.Label == "" {
			continue // a scrim
		}
		clickable++
		switch {
		case strings.TrimSpace(d.Label) == "":
			h.t.Errorf("%s: clickable node at %v has no label (class %v, desc %q)", what, d.Bounds, d.Class, d.Description)
		case d.Class == semantic.Unknown && d.Description == "":
			h.t.Errorf("%s: clickable node %q at %v has no role", what, d.Label, d.Bounds)
		}
	}
	return clickable
}

func (h *harness) find(class semantic.ClassOp, label string) (input.SemanticDesc, bool) {
	for _, n := range h.semNodes() {
		if n.Desc.Class == class && n.Desc.Label == label {
			return n.Desc, true
		}
	}
	return input.SemanticDesc{}, false
}

// TestSemanticsOfKeyScreens plays the main screens in a headless frame and
// checks the semantic tree: every clickable node has a role and a label.
func TestSemanticsOfKeyScreens(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "src", "main.asm")})
	s := h.s
	h.frame()

	screens := []struct {
		name string
		open func()
		want func() error // extra expectations
	}{
		{"shell", func() {}, func() error {
			if _, ok := h.find(semantic.RadioButton, "main.asm"); !ok {
				return fmt.Errorf("no tab main.asm")
			}
			if d, ok := h.find(semantic.Editor, "main.asm"); !ok {
				return fmt.Errorf("the editor has no label")
			} else if d.Gestures&input.ClickGesture == 0 {
				return fmt.Errorf("the editor is not clickable")
			}
			if _, ok := h.find(semantic.Button, "src"); !ok {
				return fmt.Errorf("no tree row src")
			}
			for _, n := range h.semNodes() {
				if n.Desc.Label == s.tr.T("a11y_status") {
					return nil
				}
			}
			return fmt.Errorf("no status bar")
		}},
		{"menu bar", func() {
			if !s.nm.on() {
				s.openTopMenu(0, false)
			}
		}, func() error {
			if s.nm.on() {
				return nil
			}
			if _, ok := h.find(semantic.Button, s.menu.titles[0]); !ok {
				return fmt.Errorf("no menu title")
			}
			for _, n := range h.semNodes() {
				if n.Desc.Class == semantic.Button && n.Desc.Label == s.cmdTitle(ide.CmdFileSave) {
					return nil
				}
			}
			return fmt.Errorf("no menu item for Save")
		}},
		{"find bar", func() { s.closeMenus(); s.openFind(true, false) }, func() error {
			if _, ok := h.find(semantic.CheckBox, s.tr.T("a11y_find_case")); !ok {
				return fmt.Errorf("no match case toggle")
			}
			if _, ok := h.find(semantic.Button, s.tr.T("a11y_find_close")); !ok {
				return fmt.Errorf("no close button")
			}
			return nil
		}},
		{"find in files", func() { s.closeFind(); s.openFind(false, true) }, nil},
		{"palette", func() { s.closeFind(); s.openPalette(palCommands) }, nil},
		{"settings", func() { s.pal.open = false; s.openSettings() }, nil},
		{"new project", func() { s.setd.open = false; s.openNewProject() }, nil},
		{"modal", func() {
			s.closeNewProject()
			s.showModal("Title", "Message", modalBtn{label: "Yes", def: true}, modalBtn{label: "No", cancel: true})
		}, func() error {
			if _, ok := h.find(semantic.Button, "Yes"); !ok {
				return fmt.Errorf("no Yes button")
			}
			return nil
		}},
		{"tool dialog", func() { s.modal = nil; s.openTool("table") }, nil},
		{"help panel", func() { s.td = nil; s.runCommand(ide.CmdToggleHelp) }, nil},
		{"memory map", func() { s.runCommand(ide.CmdToggleHelp); s.runCommand(ide.CmdToggleMemMap) }, nil},
		{"6502 preview", func() { s.runCommand(ide.CmdToggleMemMap); s.runCommand(ide.CmdTogglePreview) }, nil},
		{"problems", func() { s.runCommand(ide.CmdTogglePreview); s.runCommand(ide.CmdToggleProblems) }, nil},
		{"git panel", func() { s.runCommand(ide.CmdToggleProblems); s.runCommand(ide.CmdGitToggle) }, nil},
		{"sid panel", func() { s.runCommand(ide.CmdGitToggle); s.runCommand(ide.CmdToggleSID) }, nil},
	}
	total := 0
	for _, sc := range screens {
		sc.open()
		h.frame()
		h.frame()
		total += h.checkClickable(sc.name)
		if sc.want != nil {
			if err := sc.want(); err != nil {
				t.Errorf("%s: %v", sc.name, err)
			}
		}
	}
	if total < 20 {
		t.Errorf("only %d clickable nodes in all screens: the walk is not seeing the widgets", total)
	}
}

// TestSemanticsPolishLabels checks that the labels follow the language.
func TestSemanticsLabelsAreTranslated(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "src", "main.asm")})
	s := h.s
	for _, n := range h.semNodes() {
		if n.Desc.Label == "a11y_status" || strings.HasPrefix(n.Desc.Label, "a11y_") || strings.HasPrefix(n.Desc.Description, "a11y_") {
			t.Errorf("an untranslated key reached the tree: %q %q", n.Desc.Label, n.Desc.Description)
		}
	}
	_ = s
}

// The semantic tree has one root, every other node has a parent, and every
// node lies inside the window.
func TestSemanticTreeHasOneRootInsideTheWindow(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "start lda #1\n rts\n"}, "main.asm")
	h.frame()
	nodes := h.semNodes()
	if len(nodes) < 10 {
		t.Fatalf("only %d nodes", len(nodes))
	}
	roots := 0
	win := image.Rectangle{Max: h.size}
	for i, n := range nodes {
		if n.ParentID == 0 {
			roots++
			if i != 0 {
				t.Errorf("node %d %q is a root but not the first", i, n.Desc.Label)
			}
		}
		if b := n.Desc.Bounds; i > 0 && !b.In(win) { // node 0 is Gio's unbounded root
			t.Errorf("node %q %q has bounds %v outside the window %v", n.Desc.Label, n.Desc.Description, b, win)
		}
	}
	if roots != 1 {
		t.Errorf("%d nodes without a parent, want 1", roots)
	}
}
