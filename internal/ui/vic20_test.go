package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// A VIC-20 project offers nothing that only a C64 has: the commands are off
// and the debugger has no C64 screen, SID or graphics tab. Its memory map
// and hover are the VIC-20's.
func TestVIC20ProjectHidesC64Only(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "machine = \"vic20\"\nexpansion = \"8k\"\n[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $1201\r\n        rts\r\n",
	})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	m := h.s.machineProfile()
	if m.ID != "vic20" || m.Expansion != "8k" || m.BasicStart != 0x1201 {
		t.Fatalf("profile %s %s $%04X", m.ID, m.Expansion, m.BasicStart)
	}
	// The graphics editors and the picture import (tiles, charsets too) are
	// refused however they are reached: explorer, drop or typed path.
	h.s.openGfxFile(filepath.Join(root, "level.ctm"))
	if len(h.s.gfx.tabs) != 0 || !strings.Contains(h.s.status, "VIC-II") {
		t.Errorf("graphics file: %d tabs, status %q", len(h.s.gfx.tabs), h.s.status)
	}
	h.s.startImport()
	if h.s.gfx.imp != nil {
		t.Error("the picture import opened")
	}
	for _, c := range []ide.Command{ide.CmdRunUltimate, ide.CmdCheckUltimate, ide.CmdToggleSID, ide.CmdSIDHVSC, ide.CmdGfxImport, ide.CmdGfxOpen, ide.CmdGfxNewTiles, ide.CmdGfxEditAtCaret} {
		if h.s.cmdEnabled(c) {
			t.Errorf("%s is on", c)
		}
	}
	if !h.s.cmdEnabled(ide.CmdRun) || !h.s.cmdEnabled(ide.CmdToggleMemMap) {
		t.Error("run or the memory map is off")
	}
	for _, tab := range []dockTab{tabScreen, tabSID, tabGfx} {
		if h.s.tabAvailable(tab) {
			t.Errorf("tab %d available", tab)
		}
	}
	if !h.s.tabAvailable(tabIO) || !h.s.tabAvailable(tabHeat) {
		t.Error("the I/O or heat tab is gone")
	}
	if n, _ := m.DescribeAddr(0x900F); n != "VICCRF" {
		t.Errorf("$900F is %q", n)
	}
	for _, id := range []string{"color", "expio", "nomem"} {
		if h.s.romName(id) == id {
			t.Errorf("area %s has no name", id)
		}
	}
	if h.s.regionName("screen") == "screen" {
		t.Error("screen region has no name")
	}
	// The memory map builds for the VIC-20 without a port to step.
	h.s.mm.mach = m
	h.s.memmapStepPort()
	if h.s.mm.hasPort {
		t.Error("the port was stepped")
	}
}

func TestC64ProjectKeepsC64Commands(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $c000\r\n        rts\r\n",
	})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	if !h.s.cmdEnabled(ide.CmdToggleSID) || !h.s.cmdEnabled(ide.CmdGfxImport) {
		t.Error("C64 commands are off")
	}
	for _, tab := range []dockTab{tabScreen, tabSID, tabGfx} {
		if !h.s.tabAvailable(tab) {
			t.Errorf("tab %d gone", tab)
		}
	}
}
