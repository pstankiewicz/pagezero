package ui

import (
	"testing"

	"pagezero/internal/emu"
)

// The video standard row is in the Run category, for VICE and the built-in
// emulator alike. A running built-in machine takes a change at its next reset
// and the panel's picture gets the NTSC height; a machine started later
// starts on the standard of the setting.
func TestSettingsVideoStandardBuiltin(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := errorHelpRig(t)
	s := h.s
	u := &s.emu
	t.Cleanup(s.emuShutdown)
	s.emuShow()
	h.waitFor("the machine", func() bool { return u.sess != nil })
	if u.sess.NTSC() {
		t.Fatal("the default machine is NTSC")
	}
	s.runCommand("settings.open")
	h.settleSettings()
	row, run, vice := -1, -1, -1
	for i, r := range s.setd.rows {
		switch {
		case r.kind == setVideo:
			row = i
		case r.kind == setHeader && r.title == "settings_cat_run":
			run = i
		case r.kind == setHeader && r.title == "settings_cat_vice":
			vice = i
		}
	}
	if row < 0 || row < run || row > vice {
		t.Fatalf("video row %d, Run header %d, VICE header %d", row, run, vice)
	}
	if got := s.settingsValue(s.setd.rows[row]); got != "PAL" {
		t.Fatalf("value %q", got)
	}
	s.settingsToggle(row)
	h.settleSettings()
	if !s.userSettings().Emulator.NTSC() {
		t.Fatal("the toggle did not write video = ntsc")
	}
	if s.setd.note != s.tr.T("settings_saved_video_builtin") {
		t.Fatalf("note %q", s.setd.note)
	}
	h.frame()
	if u.sess.NTSC() {
		t.Fatal("the running machine switched before a reset")
	}
	s.setd.open = false
	s.emuReset()
	h.waitFor("the NTSC machine", func() bool {
		h.frame()
		_, fh := u.sess.Size()
		return u.sess.NTSC() && fh == emu.NTSCHeight && u.img != nil && u.img.Rect.Dy() == emu.NTSCHeight
	})
	if u.img.Rect.Dx() != emu.Width {
		t.Fatalf("picture %v", u.img.Rect)
	}

	// A machine made after the change starts on NTSC.
	s.emuShutdown()
	s.emuShow()
	h.waitFor("the new machine", func() bool { h.frame(); return u.sess != nil })
	if !u.sess.NTSC() {
		t.Fatal("a new machine ignored video = ntsc")
	}
	// And the toolbar's choice goes the same way.
	s.setVideo("pal")
	s.emuReset()
	h.waitFor("the PAL machine", func() bool {
		h.frame()
		_, fh := u.sess.Size()
		return !u.sess.NTSC() && fh == emu.Height
	})
}

func TestEmuScaleForNTSC(t *testing.T) {
	if got := emuScaleFor(800, 470, emu.Width, emu.NTSCHeight); got != 2 {
		t.Fatalf("NTSC scale %v", got)
	}
	if got := emuScaleFor(800, 470, emu.Width, emu.Height); got != 1 {
		t.Fatalf("PAL scale %v", got)
	}
}
