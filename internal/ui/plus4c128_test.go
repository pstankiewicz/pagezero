package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// Plus/4 and C128 projects refuse what only a C64 has (the commands are off,
// the C64 screen, SID and graphics tabs are gone, the graphics editors are
// refused however they are reached), and their memory documentation, map
// and register names are their own.
func TestPlus4AndC128ProjectsHideC64Only(t *testing.T) {
	for _, c := range []struct {
		id, src, reg string
		addr         uint16
	}{
		{"plus4", "* = $1001\r\n        rts\r\n", "EXTCOL", 0xFF19},
		{"c128", "* = $1c01\r\n        rts\r\n", "CR", 0xD500},
	} {
		t.Run(c.id, func(t *testing.T) {
			root := writeProject(t, map[string]string{
				"pagezero.toml": "machine = \"" + c.id + "\"\n[[targets]]\nsources = [\"a.asm\"]\n",
				"a.asm":         c.src,
			})
			h := newHarness(t, filepath.Join(root, "a.asm"), nil)
			h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
			m := h.s.machineProfile()
			if m.ID != c.id {
				t.Fatalf("profile %s", m.ID)
			}
			h.s.openGfxFile(filepath.Join(root, "level.ctm"))
			if len(h.s.gfx.tabs) != 0 || !strings.Contains(h.s.status, "VIC-II") {
				t.Errorf("graphics file: %d tabs, status %q", len(h.s.gfx.tabs), h.s.status)
			}
			h.s.startImport()
			if h.s.gfx.imp != nil {
				t.Error("the picture import opened")
			}
			for _, cmd := range []ide.Command{ide.CmdRunUltimate, ide.CmdCheckUltimate, ide.CmdToggleSID, ide.CmdSIDHVSC, ide.CmdGfxImport, ide.CmdGfxOpen, ide.CmdGfxNewTiles, ide.CmdGfxEditAtCaret, ide.CmdToolMux} {
				if h.s.cmdEnabled(cmd) {
					t.Errorf("%s is on", cmd)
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
			if !h.s.tabAvailable(tabIO) {
				t.Error("the I/O tab is gone")
			}
			// F1 and the hover read the machine's own documentation.
			set := h.s.memSet()
			if set.Machine != c.id {
				t.Fatalf("memory documentation of %s", set.Machine)
			}
			if cell := set.Cell(c.addr); cell.Name() != c.reg {
				t.Errorf("$%04X is %q", c.addr, cell.Name())
			}
			// The memory map has no processor port to step.
			h.s.mm.mach = m
			h.s.memmapStepPort()
			if h.s.mm.hasPort {
				t.Error("the port was stepped")
			}
		})
	}
}
