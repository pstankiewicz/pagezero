package ui

import (
	"pagezero/internal/emu"
	"pagezero/internal/vicii"
)

// The video standard of the built-in emulator is the user's `[emulator]
// video` setting, the same PAL or NTSC choice VICE starts with. A running
// machine keeps its VIC-II until its next reset (the Reset button, a Run or
// a debug start), like VICE keeps it until it starts again.

// emuStandard is the VIC-II of the setting.
func emuStandard(ntsc bool) vicii.Variant {
	if ntsc {
		return vicii.NTSC
	}
	return vicii.PAL
}

// emuSetVideo hands a changed video standard ("pal" or "ntsc") to the
// built-in machine, which takes it at its next reset; a machine that is not
// there yet reads the setting when it starts. It reports whether a machine
// is there to take it.
func (s *state) emuSetVideo(v string) bool {
	if s.emu.sess == nil {
		return false
	}
	s.emu.sess.SetStandard(emuStandard(v == "ntsc"))
	return true
}

// emuFollowVideo gives a machine that has just been made the standard of the
// setting when the setting changed while it was being made: it has only just
// been switched on, so it is reset at once.
func (s *state) emuFollowVideo(sess *emu.Session) {
	want := s.userSettings().Emulator.NTSC()
	if sess.NTSC() != want {
		sess.SetStandard(emuStandard(want))
		sess.Reset()
	}
}
