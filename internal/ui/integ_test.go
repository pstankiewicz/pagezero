package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// A key that the editor consumes must not be bound window-wide: the binding
// would never fire while an editor has the focus. Local bindings are the
// editor's own keys and are meant to match.
func TestPresetsDoNotShadowEditorKeys(t *testing.T) {
	for _, name := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		km, _ := ide.Preset(name)
		for _, b := range km.Bindings() {
			if !b.Local && view.Consumes(b.Name, b.Modifiers) {
				t.Errorf("%s: %s is bound to %s but the editor takes that key", name, ide.FormatKey(b.Name, b.Modifiers, false), b.Command)
			}
			if b.Local && !view.Consumes(b.Name, b.Modifiers) {
				t.Errorf("%s: %s is local to the editor but the editor does not take %s", name, b.Command, ide.FormatKey(b.Name, b.Modifiers, false))
			}
		}
	}
}

func TestMinimapToggleIsAppliedAndSaved(t *testing.T) {
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Config: cfg})
	s := h.s
	if s.ed.Minimap() {
		t.Fatal("the minimap is on by default")
	}
	s.splitFocused(true)
	h.frame()
	s.runCommand(ide.CmdViewMinimap)
	h.frame()
	for _, g := range s.groups() {
		for _, tb := range g.tabs {
			if !tb.ed.Minimap() {
				t.Fatal("a view did not get the minimap")
			}
		}
	}
	s.flushSettings()
	got, _, _ := settings.Load(cfg.SettingsPath())
	if !got.Editor.Minimap {
		t.Fatal("editor.minimap was not saved")
	}
	// A new view (a new tab) starts with the setting.
	s.runCommand(ide.CmdFileNew)
	if !s.ed.Minimap() {
		t.Fatal("a new document has no minimap")
	}
	s.runCommand(ide.CmdViewMinimap)
	if s.ed.Minimap() {
		t.Fatal("not switched off")
	}
	s.flushSettings()
	got, _, _ = settings.Load(cfg.SettingsPath())
	if got.Editor.Minimap {
		t.Fatal("editor.minimap=false was not saved")
	}
}

func TestMinimapSettingIsReadAtStart(t *testing.T) {
	deps, _ := fakeDeps(t, true)
	base := deps.LoadSettings
	deps.LoadSettings = func() (settings.Settings, error) {
		set, err := base()
		set.Editor.Minimap = true
		return set, err
	}
	h := newHarness(t, "", deps)
	if !h.s.ed.Minimap() {
		t.Fatal("editor.minimap = true was ignored")
	}
}

func TestFoldsAreRestoredWithTheSession(t *testing.T) {
	root := demoProject(t)
	body := "top\n  a\n  b\nmid\n  c\n  d\nend\n"
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	s.openPath(filepath.Join(root, "readme.txt"))
	h.frame()
	if !s.ed.Fold(3) {
		t.Fatal("no region on line 3")
	}
	s.saveSession()

	h2 := newHarnessOpts(t, Options{Config: cfg})
	h2.waitFor("restored", func() bool { return h2.s.wsLoaded && h2.s.groupCount() >= 1 && len(h2.s.groups()[0].tabs) > 1 })
	var got []int
	for _, g := range h2.s.groups() {
		for _, tb := range g.tabs {
			if tb.od != nil && tb.od.doc.Name() == "readme.txt" {
				got = tb.ed.FoldedLines()
			}
		}
	}
	if len(got) != 1 || got[0] != 3 {
		t.Fatalf("restored folds %v", got)
	}
}

func TestClosedViewsStopFollowingTheBuffer(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.ed.InsertText("hello world\n")
	h.frame()
	s.splitFocused(true)
	h.frame()
	groups := s.groups()
	a, b := groups[0].tabs[0], groups[1].tabs[0]
	b.ed.SetCaret(5)
	s.closeGroup() // closes the focused group (the second one)
	if s.groupCount() != 1 {
		t.Fatalf("%d groups", s.groupCount())
	}
	before := b.ed.CaretOffset()
	a.ed.SetCaret(0)
	a.ed.InsertText("xxxx")
	if b.ed.CaretOffset() != before {
		t.Fatalf("a closed view still follows the buffer: caret %d -> %d", before, b.ed.CaretOffset())
	}
}

func TestPaletteDoesNotMatchLoosely(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	h.press("P", key.ModShortcut|key.ModShift)
	s.pal.ed.SetText(">spl") // the harness types at position 0, after the prefix is wanted
	s.refilter()
	var titles []string
	for _, it := range s.pal.items {
		titles = append(titles, it.title)
	}
	got := strings.Join(titles, "|")
	if !strings.Contains(got, "Split Right") || strings.Contains(got, "Previous Problem") {
		t.Fatalf("results for \"spl\": %s", got)
	}
}

func TestQuickOpenLineSuffix(t *testing.T) {
	for _, c := range []struct {
		in   string
		name string
		line int
	}{{"main.asm:40", "main.asm", 40}, {"main.asm", "main.asm", 0}, {"a:b", "a:b", 0}, {"x:", "x:", 0}, {"x:0", "x:0", 0}, {"c:\\f:12", "c:\\f", 12}} {
		if n, l := splitLine(c.in); n != c.name || l != c.line {
			t.Errorf("splitLine(%q) = %q, %d", c.in, n, l)
		}
	}
}
