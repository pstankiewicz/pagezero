package ui

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

func TestFrameRasterAndInterruptCommandsInTheWindow(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.press(key.NameF7, 0)
	waitFake(t, "StepFrame", func() bool { return r.fake.Count("StepFrame") == 1 })
	r.stopAt(1)
	r.s.disp.Do(ide.CmdRunToRaster)
	if !r.s.dbg.prompt.active {
		t.Fatal("no prompt for the raster line")
	}
	r.s.dbg.prompt.commit("$0100")
	waitFake(t, "RunToRaster", func() bool { return r.fake.Count("RunToRaster 256") == 1 })
	r.stopAt(1)
	r.s.disp.Do(ide.CmdRunToRaster)
	r.s.dbg.prompt.commit("512")
	if r.fake.Count("RunToRaster 512") != 0 || r.s.dbg.note == "" {
		t.Fatal("a line over 511 was sent")
	}
	r.s.disp.Do(ide.CmdStopOnIRQ)
	waitFake(t, "StopOnInterrupts", func() bool { return r.fake.Count("StopOnInterrupts brk=false irq=true nmi=false") == 1 })
	r.waitFor("status", func() bool { return r.s.dbgStatus.Stops.IRQ })
	r.s.disp.Do(ide.CmdStopOnBRK)
	r.s.disp.Do(ide.CmdStopOnNMI)
	waitFake(t, "all three", func() bool { return r.fake.Count("StopOnInterrupts brk=true irq=true nmi=true") == 1 })
}

func TestDebugExtraCommandsHaveTitlesAndMenuEntries(t *testing.T) {
	cmds := []ide.Command{ide.CmdStepFrame, ide.CmdRunToRaster, ide.CmdStopOnBRK, ide.CmdStopOnIRQ, ide.CmdStopOnNMI}
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		seen := map[string]bool{}
		for _, c := range cmds {
			title := s.cmdTitle(c)
			if title == "" || title == string(c) || seen[title] {
				t.Errorf("%s: title of %s is %q", tag, c, title)
			}
			seen[title] = true
		}
	}
	h := newDebugRig(t)
	inMenu := map[ide.Command]bool{}
	for _, top := range h.s.menu.tops {
		for c := range menuCmds(top.items()) {
			inMenu[c] = true
		}
	}
	for _, c := range cmds {
		if !inMenu[c] {
			t.Errorf("%s is not in a menu", c)
		}
	}
}
