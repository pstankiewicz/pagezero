package ui

import (
	"testing"

	"gioui.org/io/key"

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
	s.settleBg() // the dialog reads the file: the writes above must have reached it
	// The settings dialog reads the file once when it opens, then never on
	// the UI thread: arrow keys and toggles patch its own copy.
	s.runCommand(ide.CmdSettingsOpen)
	h.settleSettings()
	before = s.settingsReads.Load()
	for i := 0; i < 10; i++ {
		h.press(key.NameDownArrow, 0)
	}
	for _, k := range []int{setVideo, setWarp, setSound, setHistory, setWrap} {
		s.settingsSelect(settingsRowOf(t, s, k))
		h.press(key.NameReturn, 0)
		h.press(key.NameRightArrow, 0)
	}
	for i := 0; i < 3; i++ {
		h.frame()
	}
	if got := s.settingsReads.Load() - before; got != 0 {
		t.Fatalf("the settings dialog read the file %d times after it opened", got)
	}
	h.settleSettings()
	if got := s.settingsReads.Load() - before; got != 0 {
		t.Fatalf("a dialog write read the file %d times", got)
	}
	s.closeSettings()
	s.settleBg() // the writes and the snapshot reload have ended before the checks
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

// settleSettings runs frames until the dialog has read the file and every
// background write has finished.
func (h *harness) settleSettings() {
	h.t.Helper()
	h.waitFor("the settings dialog to settle", func() bool { return h.s.setd.loaded && h.s.setd.pend == 0 })
}
