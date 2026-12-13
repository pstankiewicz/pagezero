package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func TestHelpPanelOpenStateIsRemembered(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "lda #1\n"}, "main.asm")
	s := h.s
	s.sess = ide.NewSession()
	s.cfg = &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	s.toggleHelp()
	if !s.help.visible || !s.sessDirty {
		t.Fatalf("visible %v, session dirty %v", s.help.visible, s.sessDirty)
	}
	s.saveSession()
	if saved, err := ide.LoadSession(s.cfg.SessionPath()); err != nil || !saved.HelpOpen {
		t.Fatalf("session %+v %v", saved, err)
	}
	s.toggleHelp()
	s.saveSession()
	if saved, _ := ide.LoadSession(s.cfg.SessionPath()); saved.HelpOpen {
		t.Fatal("a closed panel is saved as open")
	}
}

func TestHelpKeyWithoutFnOnAMac(t *testing.T) {
	for _, p := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		km, _ := ide.PresetFor(p, true)
		keys := km.Keys(ide.CmdHelpSymbol)
		if len(keys) < 2 || keys[0].Name != "/" || keys[0].Modifiers != key.ModCommand {
			t.Errorf("%s: %+v", p, keys)
		}
	}
}
