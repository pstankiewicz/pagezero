package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

func TestLanguageSwitchAtRuntime(t *testing.T) {
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	h := newHarnessOpts(t, Options{Config: cfg})
	s := h.s
	if s.menu.titles[0] != "File" || !s.langIs("en") {
		t.Fatalf("start: %v", s.menu.titles)
	}

	// The command switches at once, redraws and saves the choice.
	if !s.disp.Do(ide.CmdViewLanguagePl) {
		t.Fatal("no handler")
	}
	h.frame()
	if s.menu.titles[0] != "Plik" || !s.langIs("pl") {
		t.Fatalf("after command: %v", s.menu.titles)
	}
	s.flushSettings()
	set, _, err := settings.Load(cfg.SettingsPath())
	if err != nil || set.UI.Language != "pl" {
		t.Fatalf("saved %q, %v", set.UI.Language, err)
	}
	if got := s.cmdTitle(ide.CmdViewLanguageEn); got != "Język: English" {
		t.Fatalf("title %q", got)
	}

	// An edit of the file by hand is followed when the window gets focus.
	edit := func(lang string) {
		data := "# edited by hand\n[ui]\nlanguage = \"" + lang + "\"\n" + strings.Repeat("#", len(lang)*3) + "\n"
		if err := os.WriteFile(cfg.SettingsPath(), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("en")
	s.onFocus()
	s.pumpBg(func() bool { return s.langIs("en") })
	if !s.langIs("en") || s.menu.titles[0] != "File" {
		t.Fatalf("after file edit: %v", s.menu.titles)
	}

	// -lang wins over the file.
	s.langPinned = true
	edit("pl-PL")
	s.onFocus()
	s.pumpFor(100 * time.Millisecond)
	if !s.langIs("en") {
		t.Fatal("pinned language changed")
	}
}
