package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/ide"
	"pagezero/internal/project"
)

func TestNewProjectDialogCreatesAndOpens(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	parent := t.TempDir()
	s.np.last = parent
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if !s.np.open || s.np.parent != parent || len(s.np.list) != 27 {
		t.Fatalf("dialog: open %v parent %q templates %d", s.np.open, s.np.parent, len(s.np.list))
	}
	// An empty name is refused and the dialog stays.
	h.press(key.NameReturn, 0)
	h.frame()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("empty name: open %v err %q", s.np.open, s.np.err)
	}
	// The dialog starts on the first template, the assembly demo (the recommended one is pinned first); then a
	// reserved name, then a good one.
	if s.np.sel != 0 || s.np.list[s.np.sel].ID != "asm-irq" {
		t.Fatalf("selected %d", s.np.sel)
	}
	h.typeText("con")
	h.press(key.NameReturn, 0)
	h.frame()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("reserved name: open %v err %q", s.np.open, s.np.err)
	}
	s.np.ed.SetText("irqdemo")
	h.press(key.NameReturn, 0)
	h.frame()
	if s.np.open {
		t.Fatalf("dialog still open: %q", s.np.err)
	}
	dir := filepath.Join(parent, "irqdemo")
	if _, err := project.Load(dir); err != nil {
		t.Fatal(err)
	}
	h.waitFor("new project", func() bool { return s.wsLoaded && s.ws.Project != nil && s.ws.Project.Root == dir })
	if !strings.HasSuffix(filepath.ToSlash(s.doc.Path), "irqdemo/src/main.asm") {
		t.Fatalf("shown file %q", s.doc.Path)
	}
	// The parent is remembered, and a second project with the same name is refused.
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if s.np.parent != parent {
		t.Fatalf("parent %q", s.np.parent)
	}
	s.np.ed.SetText("irqdemo")
	s.createProject()
	if !s.np.open || s.np.err == "" {
		t.Fatalf("existing folder: open %v err %q", s.np.open, s.np.err)
	}
	if _, err := os.Stat(filepath.Join(dir, "build")); err == nil {
		t.Fatal("something was built or overwritten")
	}
	// Escape closes it.
	h.press(key.NameEscape, 0)
	h.frame()
	if s.np.open {
		t.Fatal("Escape did not close the dialog")
	}
}

func TestNewProjectBrowseSetsFolder(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	other := t.TempDir()
	s.dlg.chooseFolder = func() (string, error) { return other, nil }
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	s.browseNewProject()
	h.waitFor("folder", func() bool { return s.np.parent == other })
}

// Tab in the name leaves for the next control and does not open the folder
// chooser; Enter on Browse does. A VIC-20 template has the expansion drop-down
// in between.
func TestNewProjectTabMovesFocus(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	opened := 0
	s.dlg.chooseFolder = func() (string, error) { opened++; return t.TempDir(), nil }
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	// Tab goes from the name to the filter, then on to Browse.
	h.press(key.NameTab, 0)
	h.frame()
	h.frame()
	if opened != 0 || s.np.stage != npFilter || !h.gtxNow().Focused(&s.np.flt) {
		t.Fatalf("after Tab: chooser %d, stage %d", opened, s.np.stage)
	}
	h.press(key.NameTab, 0)
	h.frame()
	h.frame()
	if opened != 0 || s.np.stage != npBrowse {
		t.Fatalf("after second Tab: chooser %d, stage %d", opened, s.np.stage)
	}
	// Tab goes on to Create, Cancel and back to the name; Shift+Tab from the
	// name goes to Cancel, and back to Browse.
	for _, want := range []int{npCreate, npCancel, npName} {
		h.press(key.NameTab, 0)
		h.frame()
		if s.np.stage != want {
			t.Fatalf("stage %d, want %d", s.np.stage, want)
		}
	}
	for _, want := range []int{npCancel, npCreate, npBrowse, npFilter, npName} {
		h.press(key.NameTab, key.ModShift)
		h.frame()
		if s.np.stage != want {
			t.Fatalf("Shift+Tab: stage %d, want %d", s.np.stage, want)
		}
	}
	h.press(key.NameTab, key.ModShift)
	h.press(key.NameTab, key.ModShift)
	h.press(key.NameTab, key.ModShift)
	if s.np.stage != npBrowse {
		t.Fatalf("stage %d, want Browse", s.np.stage)
	}
	h.press(key.NameReturn, 0)
	h.waitFor("the chooser", func() bool { return opened == 1 })

	// A template with expansions: the drop-down is the stop between.
	for i, tpl := range s.np.list {
		if tpl.ID == "vic20-asm" {
			s.np.sel = i
		}
	}
	s.np.stage = npFilter
	if got := s.np.npNext(1, true); got != npExp {
		t.Fatalf("next with expansions: %d", got)
	}
	if got := s.np.npNext(1, false); got != npBrowse {
		t.Fatalf("next without: %d", got)
	}
	s.np.stage = npExp
	exps := s.np.list[s.np.sel].Expansions()
	s.npNavKey(h.gtxNow(), key.Event{Name: key.NameReturn, State: key.Press}, true)
	if !s.np.expOpen {
		t.Fatal("Enter did not open the list")
	}
	s.npNavKey(h.gtxNow(), key.Event{Name: key.NameDownArrow, State: key.Press}, true)
	if s.np.exp != 1%len(exps) {
		t.Fatalf("choice %d", s.np.exp)
	}
	s.npNavKey(h.gtxNow(), key.Event{Name: key.NameEscape, State: key.Press}, true)
	if s.np.expOpen || !s.np.open {
		t.Fatalf("Escape: list %v dialog %v", s.np.expOpen, s.np.open)
	}
}

// Templates that need no other program carry a badge, and the dialog shows
// the whole path of the folder it will make.
func TestNewProjectBadgeAndPathLine(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	parent := t.TempDir()
	s.np.last = parent
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	if got := s.tr.T("newproj_badge_builtin"); got != "built-in" {
		t.Fatalf("badge %q", got)
	}
	s.np.ed.SetText("demo")
	want := s.tr.TF("newproj_target", map[string]any{"Path": filepath.Join(parent, "demo")})
	if !strings.Contains(want, filepath.Join(parent, "demo")) {
		t.Fatalf("path line %q", want)
	}
	h.frame() // draws without trouble
}

// The Trackmo description does not repeat what the "Building needs" line
// says (A13-S1).
func TestTrackmoDescDoesNotRepeatNeeds(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := flowHarness(t, lang)
		desc := h.s.templateDesc("trackmo")
		if strings.Contains(strings.ToLower(desc), "needs") || strings.Contains(desc, "Wymaga") || strings.Contains(desc, "malutk") || strings.Count(desc, "spin") > 0 {
			t.Errorf("%s: %q", lang, desc)
		}
	}
}

// A deleted folder is named in the error, with how to go on (audit 49, C49-R1).
func TestNewProjectMissingFolderNamed(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	gone := filepath.Join(t.TempDir(), "gone")
	s.np.last = gone
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	h.typeText("demo")
	h.press(key.NameReturn, 0)
	h.frame()
	if !s.np.open || !strings.Contains(s.np.err, gone) || !strings.Contains(s.np.err, "Browse") {
		t.Fatalf("error %q", s.np.err)
	}
}

// The group headers of the template list are section titles, not rows: no
// node of the semantic tree takes clicks on them, and Up and Down never rest on one.
func TestNewProjectGroupHeadersAreNotRows(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.np.last = t.TempDir()
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	h.frame()
	heads := 0
	for _, r := range s.npVisualRows() {
		if r.idx >= 0 {
			continue
		}
		heads++
		for _, n := range h.semNodes() {
			if n.Desc.Gestures != 0 && n.Desc.Bounds.In(s.np.boxR) && (n.Desc.Label == r.head || n.Desc.Label == strings.ToUpper(r.head)) {
				t.Errorf("header %q takes gestures: %+v", r.head, n.Desc)
			}
		}
	}
	if heads == 0 {
		t.Fatal("no group header")
	}
	for range len(s.np.list) + 2 {
		h.press(key.NameDownArrow, 0)
		if s.np.sel < 0 || s.np.sel >= len(s.np.list) {
			t.Fatalf("selection %d is out of the templates", s.np.sel)
		}
	}
}

// The wheel scrolls the template list anywhere over it: over a group header
// and over a template row.
func TestNewProjectWheelScrollsList(t *testing.T) {
	h := newHarness(t, "", nil)
	h.size = image.Pt(1000, 400) // small, so the list overflows
	s := h.s
	s.np.last = t.TempDir()
	s.runCommand(ide.CmdFileNewProject)
	h.frame()
	h.frame()
	np := &s.np
	total := len(s.npVisualRows()) * np.rowH
	if total <= np.listH {
		t.Fatalf("list does not overflow: %d in %d", total, np.listH)
	}
	// Row 0 is a header, row 1 a template row.
	for i, name := range []string{"header", "row"} {
		np.top = 0
		h.frame()
		at := f32.Pt(float32(np.listR.Min.X+40), float32(np.listR.Min.Y+i*np.rowH+np.rowH/2))
		h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
		h.frame()
		h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 40)})
		h.frame()
		h.frame()
		if np.top <= 0 {
			t.Fatalf("wheel over a %s did not scroll the list", name)
		}
	}
}
