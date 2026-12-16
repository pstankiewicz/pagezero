package ui

import (
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// The UI thread never reads settings.toml for a command state, a check mark,
// the machine selector or a frame (ux-principles 3.2, 7.2).
func TestUIThreadReadsNoSettings(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	if err := settings.SetEmulatorVideo(s.cfg.SettingsPath(), "ntsc"); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetDebugLivePreview(s.cfg.SettingsPath(), true); err != nil {
		t.Fatal(err)
	}
	s.hwInvalidate()
	h.waitFor("flags", func() bool { h.frame(); n, l := s.uiFlags(); return n && l })
	before := s.settingsReads.Load()
	for _, c := range ide.AllCommands {
		s.cmdState(c)
		s.itemChecked(menuItem{cmd: c})
	}
	s.machineMenuItems()
	s.openSelectorFromKey()
	for i := 0; i < 5; i++ {
		h.frame()
	}
	for _, m := range s.menu.tops {
		for _, it := range m.items() {
			s.itemChecked(it)
			if it.sub != nil {
				for _, sub := range it.sub() {
					s.itemChecked(sub)
				}
			}
		}
	}
	if got := s.settingsReads.Load() - before; got != 0 {
		t.Fatalf("the UI thread read the settings %d times", got)
	}
	// The toggles and the video choice read no settings file either, before or
	// after they write (ux-principles 3.3).
	before = s.settingsReads.Load()
	s.toggleLivePreview()
	s.toggleLivePreview()
	s.toggleApplyOnSave()
	s.setVideo("pal")
	s.setVideo("ntsc")
	for i := 0; i < 3; i++ {
		h.frame()
	}
	if got := s.settingsReads.Load() - before; got != 0 {
		t.Fatalf("a toggle read the settings %d times", got)
	}
	if !s.hotReloadOn() {
		t.Fatal("Apply on save did not turn on")
	}
	if on, _ := s.cmdState(ide.VideoCommands[1].Cmd); !on {
		t.Fatal("NTSC command is off")
	}
	if !s.machineCmdChecked(ide.VideoCommands[1].Cmd) || s.machineCmdChecked(ide.VideoCommands[0].Cmd) {
		t.Fatal("NTSC is not the checked video standard")
	}
	if !s.itemChecked(menuItem{cmd: ide.CmdLivePreview}) {
		t.Fatal("live preview is not checked")
	}
}
