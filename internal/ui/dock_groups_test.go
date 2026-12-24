package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// Every panel belongs to exactly one group and has a command.
func TestEveryPanelHasAGroupAndACommand(t *testing.T) {
	seen := map[dockTab]bool{}
	for _, g := range dockGroups {
		for _, p := range g.panels {
			if seen[p] {
				t.Errorf("panel %v in two groups", p)
			}
			seen[p] = true
		}
	}
	// The scopes of the Variables panel are its switch, not tabs.
	seen[tabLocals], seen[tabVars] = true, true
	for p := range numTabs {
		if !seen[p] {
			t.Errorf("panel %v (%s) is in no group", p, panelDefs[p].id)
		}
		if panelDefs[p].cmd == "" || panelDefs[p].id == "" {
			t.Errorf("panel %v has no command or name", p)
		}
		if got, ok := panelOfCommand(panelDefs[p].cmd); !ok || got != p {
			t.Errorf("command of panel %v gives %v", p, got)
		}
	}
	if len(ide.PanelCommands) != int(numTabs) {
		t.Errorf("%d panel commands for %d panels", len(ide.PanelCommands), numTabs)
	}
}

// Every panel the dock had as a tab can be reached through its group and
// its tab, through its command, and through the command palette.
func TestEveryPanelIsReachable(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s, d := r.s, r.s.dbg
	for p := range numTabs {
		if !s.tabAvailable(p) {
			continue
		}
		// Group, then panel tab.
		g := panelGroup[p]
		s.clickZone(zone{kind: zGroup, arg: int(g)})
		r.frame()
		if panelGroup[d.tab] != g {
			t.Errorf("group %v: tab %v", g, d.tab)
		}
		if d.panelRects[s.panelKey(p)].Empty() {
			t.Errorf("panel %s has no tab in its group", panelDefs[p].id)
		}
		if p == tabLocals || p == tabVars {
			if !d.panelRects[tabVariables].Empty() && !isVarTab(d.tab) {
				s.clickZone(zone{kind: zPanel, arg: int(tabVariables)})
				r.frame()
			}
			for i, sc := range varScopes {
				if sc == p {
					s.clickZone(zone{kind: zVarScope, arg: i})
				}
			}
		} else {
			s.clickZone(zone{kind: zPanel, arg: int(p)})
		}
		r.frame()
		if d.tab != p {
			t.Errorf("tab of %s: shows %v", panelDefs[p].id, d.tab)
		}
		// The command, with the dock hidden.
		s.selectTab(tabStack)
		if p == tabStack {
			s.selectTab(tabDisasm)
		}
		d.hidden = true
		s.disp.Do(panelDefs[p].cmd)
		r.frame()
		if d.tab != p || d.hidden {
			t.Errorf("command %s: tab %v hidden %v", panelDefs[p].cmd, d.tab, d.hidden)
		}
		// The palette lists it, enabled, under its title.
		title := s.cmdTitle(panelDefs[p].cmd)
		s.openPalette(palCommands)
		s.pal.ed.SetText(">" + title)
		s.refilter()
		found := false
		for _, it := range s.pal.items {
			if it.cmd == panelDefs[p].cmd && it.enabled {
				found = true
			}
		}
		if !found {
			t.Errorf("the palette does not offer %q", title)
		}
		s.closePaletteForTest()
	}
	// Debug > Panels lists every panel command.
	in := map[ide.Command]bool{}
	for _, it := range s.panelMenuItems() {
		in[it.cmd] = true
	}
	for _, c := range ide.PanelCommands {
		if !in[c] {
			t.Errorf("%s is not in Debug > Panels", c)
		}
	}
}

func (s *state) closePaletteForTest() {
	s.pal.open = false
	s.refocus()
}

// A group shows the panel it showed last, also in the next debug session
// and after the session file was read back.
func TestGroupRemembersItsPanel(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	s.selectTab(tabLocals)
	r.frame()
	s.selectGroup(grpMemory)
	r.frame()
	if s.dbg.tab != tabMemory {
		t.Fatalf("Memory group opens %v", s.dbg.tab)
	}
	s.selectTab(tabHeat)
	r.frame()
	s.selectGroup(grpCPU)
	r.frame()
	if s.dbg.tab != tabLocals {
		t.Fatalf("CPU group opens %v, want Locals", s.dbg.tab)
	}
	// Another session: the dock opens with the CPU group's panel.
	s.disp.Do(ide.CmdStop)
	r.waitFor("ended", func() bool { r.frame(); return !s.dbgStatus.Active })
	r.startDebugging()
	r.waitFor("new dock", func() bool { r.frame(); return s.dbg != nil && s.dbgStatus.Active })
	if s.dbg.tab != tabLocals {
		t.Errorf("a new dock opens %v", s.dbg.tab)
	}
	s.selectGroup(grpMemory)
	if s.dbg.tab != tabHeat {
		t.Errorf("Memory group in a new dock opens %v", s.dbg.tab)
	}
	// The session file keeps them.
	s.captureView()
	if s.view == nil {
		t.Fatal("no view saved")
	}
	saved := append([]string(nil), s.view.Panels...)
	s.dockLast = [numGroups]dockTab{}
	s.applyPanels(saved)
	if s.dockLast[grpCPU] != tabLocals || s.dockLast[grpMemory] != tabHeat {
		t.Errorf("read back %v from %q", s.dockLast, saved)
	}
	// Unknown names are left out; a name at another group's place goes to
	// its own group when that has none.
	s.dockLast = [numGroups]dockTab{}
	s.applyPanels([]string{"heat", "nonsense"})
	if s.dockLast[grpCPU] != 0 || s.dockLast[grpMemory] != tabHeat {
		t.Errorf("names applied: %v", s.dockLast)
	}
	// A session file from the six groups: the Breakpoints group's panel goes
	// to CPU when CPU has none, else CPU keeps its own.
	old := []string{"", "memory", "io", "profile", "history", "points"}
	s.dockLast = [numGroups]dockTab{}
	s.applyPanels(old)
	if s.dockLast[grpCPU] != tabPoints || s.dockLast[grpTime] != tabHistory {
		t.Errorf("old file without a CPU panel: %v", s.dockLast)
	}
	old[0] = "locals"
	s.dockLast = [numGroups]dockTab{}
	s.applyPanels(old)
	if s.dockLast[grpCPU] != tabLocals {
		t.Errorf("old file with a CPU panel: %v", s.dockLast)
	}
}

// Breakpoints, watch expressions and snapshots show as counts on their
// panels and groups.
func TestDockBadges(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	if n := s.panelCount(tabPoints); n != 0 {
		t.Fatalf("points badge %d without breakpoints", n)
	}
	s.ctl.ToggleBreakpoint("a.bas", 2)
	s.ctl.ToggleBreakpoint("a.bas", 3)
	if err := s.ctl.Watches.Add("$0400"); err != nil {
		t.Fatal(err)
	}
	r.frame()
	if n := s.panelCount(tabPoints); n != 2 {
		t.Errorf("points badge %d, want 2", n)
	}
	if n := s.dockGroupCount(grpCPU); n != 3 {
		t.Errorf("CPU group badge %d, want 2 breakpoints + 1 watch", n)
	}
	if n := s.panelCount(tabWatch); n != 1 {
		t.Errorf("watch badge %d", n)
	}
	if n := s.dockGroupCount(grpMemory); n != 0 {
		t.Errorf("Memory group badge %d", n)
	}
	lbl := s.dbg.groupLabel(s, grpCPU, s.groupName(grpCPU), 3)
	if !strings.Contains(lbl, "3") {
		t.Errorf("screen reader label %q has no count", lbl)
	}
	if countText(7) != "7" || countText(250) != "99+" {
		t.Error("badge texts")
	}
	// The badge widens the group's tab.
	r.frame()
	with := s.dbg.groupRects[grpCPU].Dx()
	s.ctl.ToggleBreakpoint("a.bas", 2)
	s.ctl.ToggleBreakpoint("a.bas", 3)
	s.ctl.Watches.Remove(0)
	r.frame()
	if without := s.dbg.groupRects[grpCPU].Dx(); without >= with {
		t.Errorf("the badge takes no room: %d vs %d", with, without)
	}
}

// The registers card marks the values that changed since the last stop,
// the flags are cells that are on or off, and a click on one flips it.
func TestRegisterCards(t *testing.T) {
	r := newDebugRig(t)
	r.fake.SetRegs(debugger.Registers{A: 0x42, X: 2, Y: 3, SP: 0xF8, P: 0x81, Port1: 0x37, Raster: 100, Cycle: 7, HasRaster: true})
	r.startDebugging()
	r.stopAt(1)
	r.frame()
	s := r.s
	c := s.regCacheFor()
	byName := map[string]regCell{}
	for i := 0; i < c.n; i++ {
		byName[c.cells[i].name] = c.cells[i]
	}
	a := byName["A"]
	if a.hex != "$42" || a.dec != "66" || !a.changed {
		t.Errorf("A cell %+v", a) // the fake reports A as changed
	}
	if x := byName["X"]; x.changed || x.hex != "$02" {
		t.Errorf("X cell %+v", x)
	}
	if pc := byName["PC"]; len(pc.hex) != 5 || pc.hex[0] != '$' {
		t.Errorf("PC cell %+v", pc)
	}
	if !strings.Contains(c.raster, "100") || !strings.Contains(c.raster, "7") {
		t.Errorf("raster %q", c.raster)
	}
	on := map[string]bool{}
	for _, f := range c.flags {
		on[f.ch] = f.on
	}
	if !on["N"] || !on["C"] || on["Z"] || on["V"] {
		t.Errorf("flags %v for P=$81", on)
	}
	if c.flags[2].ch != "-" || !c.flags[2].unused {
		t.Errorf("bit 5 %+v", c.flags[2])
	}
	// A zone per flag but the unused bit; a click flips the flag.
	flags := 0
	var zf zone
	for _, z := range s.dbg.zones {
		if z.kind == zFlag {
			flags++
			if z.arg == 0x02 {
				zf = z
			}
		}
	}
	if flags != 7 {
		t.Errorf("%d flag zones", flags)
	}
	s.clickZone(zf)
	waitFake(t, "SetRegister P", func() bool { return r.fake.Count("SetRegister P 131") == 1 })
	// The changed cell is drawn with its tint: the cell's zone exists.
	found := false
	for _, z := range s.dbg.zones {
		if z.kind == zReg && z.arg == 2 {
			found = true
		}
	}
	if !found {
		t.Error("no zone for the A cell")
	}
}

// The registers column gives way in a narrow dock; the Registers panel of
// the CPU group shows them there, side by side when there is room.
func TestRegistersPanelWhenNarrow(t *testing.T) {
	r := newDockRig(t, image.Pt(500, 800))
	s := r.s
	if s.dbg.regsShown {
		t.Fatal("the registers column is drawn at 500 px")
	}
	s.selectTab(tabRegs)
	r.frame()
	r.frame()
	n := 0
	for _, z := range s.dbg.zones {
		if z.kind == zReg {
			n++
		}
	}
	if n == 0 {
		t.Fatal("the Registers panel has no register cells")
	}
	r.size = image.Pt(1600, 800)
	s.selectTab(tabStack)
	r.frame()
	r.frame()
	if !s.dbg.regsShown {
		t.Error("no registers column at 1600 px")
	}
}

// The empty states name the real keys of the active keymap.
func TestEmptyStatesNameTheKeys(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	s.selectTab(tabPoints)
	r.frame()
	r.frame()
	k := s.shortcut(ide.CmdToggleBreakpoint)
	if k == "" {
		t.Fatal("Toggle Breakpoint has no key")
	}
	if txt := s.dbg.emptyCache[tabPoints].text; !strings.Contains(txt, k) {
		t.Errorf("breakpoints empty state %q does not name %q", txt, k)
	}
	if !hasZone(s.dbg, zEmpty, int(s.pointsEmptyAct())) {
		t.Error("no Add breakpoint button in the empty state")
	}
	s.showPanel(tabSnapshots)
	r.frame()
	r.frame()
	save := s.shortcut(ide.CmdSnapshotSave)
	if txt := s.dbg.emptyCache[tabSnapshots].text; save != "" && !strings.Contains(txt, save) {
		t.Errorf("snapshots empty state %q does not name %q", txt, save)
	}
	if !hasZone(s.dbg, zEmpty, int(actSnapSave)) {
		t.Error("no Save snapshot button in the empty state")
	}
	s.selectTab(tabWatch)
	r.frame()
	if !hasZone(s.dbg, zEmpty, int(actWatchAdd)) {
		t.Error("no Add expression button in the Watch empty state")
	}
	// Running: the panels wait for a stop and offer Pause.
	s.selectTab(tabStack)
	s.disp.Do(ide.CmdContinue)
	r.waitFor("running", func() bool { r.frame(); return !s.dbgStatus.Stopped() })
	r.frame()
	if !hasZone(s.dbg, zEmpty, int(actPause)) {
		t.Error("no Pause button while running")
	}
}

func hasZone(d *debugUI, k zoneKind, arg int) bool {
	for _, z := range d.zones {
		if z.kind == k && z.arg == arg {
			return true
		}
	}
	return false
}

// A stopped dock that nothing changes asks for no frames.
func TestDockIdleAsksForNoFrames(t *testing.T) {
	r := newDockRig(t, image.Pt(1280, 800))
	for _, p := range []dockTab{tabStack, tabWatch, tabPoints} {
		r.s.selectTab(p)
		idle := false
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			r.frame()
			if _, ok := r.router.WakeupTime(); !ok {
				idle = true
				break
			}
		}
		if !idle {
			t.Errorf("panel %s: frames still due", panelDefs[p].id)
		}
	}
}

// Drawing the group row and the panel row makes no allocations once the
// texts are measured.
func TestDockChromeDoesNotAllocate(t *testing.T) {
	r := newDockRig(t, image.Pt(1280, 800))
	s := r.s
	d := s.dbg
	s.ctl.ToggleBreakpoint("a.bas", 2)
	s.selectTab(tabDisasm)
	r.frame()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1280, 300))}
	d.metric = unit.Metric{}
	d.measure(gtx, s.th, unit.Sp(12))
	pp := &dockPainter{gtx: gtx, th: s.th, d: d, size: unit.Sp(12)}
	draw := func() {
		ops.Reset()
		d.zones = d.zones[:0]
		s.layoutGroupRow(pp, 1280, d.groupH)
		s.layoutPanelRow(pp, 1280, d.groupH, d.panelH)
	}
	draw()
	draw()
	if n := quietAllocs(20, draw); n > 0 {
		t.Errorf("the dock's chrome allocates %v times a frame", n)
	}
	if n := quietAllocs(20, func() {
		_ = fitStrip(d.tabW, 0, d.actW, 20, 2, 10, 300, d.tabShow, d.actShow)
		_ = countText(42)
		d.acts = s.panelActs(tabHeat, d.acts[:0])
	}); n > 0 {
		t.Errorf("fitting the strip allocates %v times", n)
	}
}

func TestDockCellWidthStopsAtTheAreaEdge(t *testing.T) {
	for _, c := range []struct{ x, w, maxW, want int }{
		{10, 50, 0, 50}, {10, 50, 100, 50}, {80, 50, 100, 20}, {100, 50, 100, 0}, {120, 5, 100, -20},
	} {
		if got := cellW(c.x, c.w, c.maxW); got != c.want {
			t.Errorf("cellW(%d, %d, %d) = %d, want %d", c.x, c.w, c.maxW, got, c.want)
		}
	}
}

// The group commands show the dock group with its last panel.
func TestGroupCommandsSelectGroups(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	for i, c := range ide.GroupCommands {
		g := dockGroup(i)
		if !s.groupOn(g) {
			continue
		}
		s.dbg.hidden = true
		s.runCommand(c)
		r.frame()
		if s.dbg.hidden || panelGroup[s.dbg.tab] != g {
			t.Errorf("%s: hidden %v, tab %v", c, s.dbg.hidden, s.dbg.tab)
		}
	}
}

// The All scope of the Variables panel lists the sections that have rows; it
// asks for locals and globals.
func TestVariablesPanel(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	s.selectTab(tabVariables)
	if w := s.request().Want; w&ide.WantLocals == 0 || w&ide.WantVars == 0 {
		t.Fatalf("want %b", w)
	}
	snap := &ide.Snapshot{
		Locals: []ide.CVarRow{{Name: "i", Addr: 0x10, Data: []byte{1}}},
		CVars:  []ide.CVarRow{{Name: "g", Addr: 0x20, Data: []byte{2}}},
	}
	lines := s.variableLines(snap)
	var heads []string
	rows := 0
	for _, l := range lines {
		if l.draw == nil {
			heads = append(heads, l.heading)
		} else {
			rows++
		}
	}
	if got := strings.Join(heads, "|"); got != "Locals|Globals" || rows != 2 {
		t.Fatalf("headings %q, rows %d", got, rows)
	}
	r.frame() // the panel draws
}

// The All scope has the Watch section: heading, rows with edit and delete,
// and the panel's Add action.
func TestVariablesPanelWatch(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	s.selectTab(tabVariables)
	if err := s.ctl.Watches.Add("counter"); err != nil {
		t.Fatal(err)
	}
	snap := &ide.Snapshot{CVars: []ide.CVarRow{{Name: "g", Addr: 0x20, Data: []byte{2}}}}
	lines := s.variableLines(snap)
	var heads []string
	var del func()
	for _, l := range lines {
		if l.draw == nil {
			heads = append(heads, l.heading)
		}
		if l.del != nil {
			del = l.del
		}
	}
	if got := strings.Join(heads, "|"); got != "Globals|Watch" || del == nil {
		t.Fatalf("headings %q, del %v", got, del != nil)
	}
	add := false
	for _, a := range s.panelActs(tabVariables, nil) {
		add = add || a.id == actWatchAdd
	}
	if !add {
		t.Error("no Add action")
	}
	r.frame()
	del()
	if n := s.ctl.Watches.Len(); n != 0 {
		t.Errorf("%d watches left", n)
	}
}

// The heat map's Reset is off during a coverage run, with the reason the
// Profiler tab gives.
func TestHeatResetOffDuringCoverageRun(t *testing.T) {
	r := newDockRig(t, image.Pt(1280, 800))
	s := r.s
	find := func() dockAct {
		for _, a := range s.panelActs(tabHeat, nil) {
			if a.id == actHeatReset {
				return a
			}
		}
		t.Fatal("no reset action")
		return dockAct{}
	}
	s.dbg.retained = false
	s.dbgStatus.Active = true
	s.dbgStatus.State = debugger.Stopped
	s.dbgStatus.Coverage = ide.CoverageState{}
	if a := find(); !a.enabled || a.why != "" {
		t.Fatalf("idle: %+v", a)
	}
	s.dbgStatus.Coverage.Mode = ide.CoverageRunning
	if a := find(); a.enabled || a.why != "prof_off_coverage" {
		t.Fatalf("coverage run: %+v", a)
	}
}

// The Variables panel is one tab with a Locals / Globals / All switch: the
// old commands open it at their scope, the tab remembers the last scope, and
// Left and Right move the switch.
func TestVariablesScopeSwitch(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s, d := r.s, r.s.dbg
	r.frame()
	for _, p := range dockGroups[grpCPU].panels {
		if p == tabLocals || p == tabVars {
			t.Errorf("%v is a tab of its own", p)
		}
	}
	for _, c := range []struct {
		cmd  ide.Command
		want dockTab
	}{{ide.CmdPanelVars, tabVars}, {ide.CmdPanelLocals, tabLocals}, {ide.CmdPanelVariables, tabLocals}} { // the last: the last scope
		cmd, want := c.cmd, c.want
		s.selectTab(tabStack)
		d.hidden = true
		s.disp.Do(cmd)
		r.frame()
		if d.tab != want || d.hidden {
			t.Errorf("%s: tab %v hidden %v, want %v", cmd, d.tab, d.hidden, want)
		}
	}
	// The strip shows one entry, selected for every scope; a click brings
	// back the last scope.
	s.selectTab(tabVars)
	r.frame()
	if !s.panelOn(tabVariables) || d.panelRects[tabVariables].Empty() {
		t.Fatal("the Variables entry is not shown as selected")
	}
	s.selectTab(tabStack)
	s.clickZone(zone{kind: zPanel, arg: int(s.panelClick(tabVariables))})
	if d.tab != tabVars {
		t.Errorf("the strip entry opens %v, want Globals", d.tab)
	}
	// The switch parts and the keys.
	s.clickZone(zone{kind: zVarScope, arg: 2})
	if d.tab != tabVariables {
		t.Errorf("All: tab %v", d.tab)
	}
	s.cycleVarScope(-1)
	s.cycleVarScope(-1)
	s.cycleVarScope(-1) // stops at the first part
	if d.tab != tabLocals || s.varScopeTab() != tabLocals {
		t.Errorf("left: tab %v", d.tab)
	}
	r.frame()
	found := 0
	for _, z := range d.zones {
		if z.kind == zVarScope {
			found++
		}
	}
	if found != 3 {
		t.Errorf("%d switch parts drawn, want 3", found)
	}
	// Other tabs have no switch.
	s.selectTab(tabWatch)
	r.frame()
	for _, z := range d.zones {
		if z.kind == zVarScope {
			t.Fatal("the switch is drawn on the Watch tab")
		}
	}
}

// The Registers command shows the column (not a tab) in a wide dock, and the
// Registers tab appears only where the column does not fit.
func TestRegistersCommandWideAndNarrow(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s, d := r.s, r.s.dbg
	r.frame()
	if s.tabAvailable(tabRegs) || !d.panelRects[tabRegs].Empty() {
		t.Fatal("Registers is a tab in a wide dock")
	}
	s.selectTab(tabHeat) // no registers column here
	s.disp.Do(ide.CmdPanelRegs)
	r.frame()
	if panelGroup[d.tab] != grpCPU || d.tab == tabRegs || !d.regsShown {
		t.Errorf("wide: tab %v, column shown %v", d.tab, d.regsShown)
	}
	n := newDockRig(t, image.Pt(500, 800))
	n.frame()
	n.s.disp.Do(ide.CmdPanelRegs)
	n.frame()
	if n.s.dbg.tab != tabRegs || n.s.dbg.panelRects[tabRegs].Empty() {
		t.Errorf("narrow: tab %v", n.s.dbg.tab)
	}
}
