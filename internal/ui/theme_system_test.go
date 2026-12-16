package ui

import (
	"os"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/theme"
)

// The tests run with a system whose look cannot be told (the default
// theme), whatever machine they run on.
func init() { systemDark = func() (bool, bool) { return false, false } }

func fakeSystem(t *testing.T, dark, ok bool) {
	t.Helper()
	old := systemDark
	systemDark = func() (bool, bool) { return dark, ok }
	t.Cleanup(func() { systemDark = old })
}

func TestSystemTheme(t *testing.T) {
	defer theme.Use(nil)
	for _, c := range []struct {
		dark, ok bool
		want     string
	}{{true, true, "pagezero-dark"}, {false, true, "pagezero-light"}, {false, false, "pagezero-dark"}} {
		fakeSystem(t, c.dark, c.ok)
		if got := systemTheme().ID; got != c.want {
			t.Errorf("dark=%v ok=%v: %q, want %q", c.dark, c.ok, got, c.want)
		}
	}
}

func TestThemeDefaultFollowsSystem(t *testing.T) {
	defer theme.Use(nil)
	fakeSystem(t, false, true)
	h := newHarnessOpts(t, Options{})
	if !h.s.themeSystem || tok().ID != "pagezero-light" {
		t.Fatalf("system=%v theme %q", h.s.themeSystem, tok().ID)
	}
	if !h.s.itemChecked(menuItem{cmd: ide.CmdThemeSystem}) || h.s.itemChecked(menuItem{cmd: ide.CmdThemePageZeroLight}) {
		t.Fatal("the menu marks the wrong theme")
	}
	// The system changes while the window runs: the next focus follows.
	fakeSystem(t, true, true)
	h.s.onFocus()
	if tok().ID != "pagezero-dark" {
		t.Fatalf("after the system change: %q", tok().ID)
	}
}

// An explicit choice is kept (and never replaced by the system's look); the
// choice of "follow system" is saved as such.
func TestThemeExplicitChoiceKept(t *testing.T) {
	defer theme.Use(nil)
	fakeSystem(t, false, true)
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	if err := os.WriteFile(cfg.SettingsPath(), []byte("[ui]\ntheme = \"nord\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := &ide.Deps{LoadSettings: func() (settings.Settings, error) {
		s, _, err := settings.Load(cfg.SettingsPath())
		return s, err
	}}
	tr := newHarness(t, "", deps)
	if tr.s.themeSystem || tok().ID != "nord" {
		t.Fatalf("explicit theme lost: system=%v %q", tr.s.themeSystem, tok().ID)
	}
	tr.s.onFocus()
	if tok().ID != "nord" {
		t.Fatal("focus changed an explicit theme")
	}
	h := newHarnessOpts(t, Options{Config: cfg})
	h.s.disp.Do(ide.CmdThemeSystem)
	h.s.flushSettings()
	set, _, err := settings.Load(cfg.SettingsPath())
	if err != nil || set.UI.Theme != theme.SystemID {
		t.Fatalf("saved %q, %v", set.UI.Theme, err)
	}
	h.s.disp.Do(ide.CmdThemeNord)
	h.s.flushSettings()
	if set, _, _ = settings.Load(cfg.SettingsPath()); set.UI.Theme != "nord" || h.s.themeSystem {
		t.Fatalf("saved %q", set.UI.Theme)
	}
}

func TestNextThemeIDCyclesThroughSystem(t *testing.T) {
	all := theme.All()
	if nextThemeID(theme.SystemID) != all[0].ID || nextThemeID(all[len(all)-1].ID) != theme.SystemID {
		t.Fatal("the cycle skips the system theme")
	}
	if nextThemeID(all[0].ID) != all[1].ID {
		t.Fatal("the cycle broke")
	}
}
