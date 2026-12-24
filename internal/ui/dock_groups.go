package ui

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The dock's panels are in five groups, each answering one question:
//
//   - CPU: where is the program, what do its values hold and where will it
//     stop (registers on a dock too narrow for their column, call stack,
//     disassembly, variables with a Locals / Globals / All switch, watch
//     expressions, breakpoints with watchpoints and logs);
//   - Memory: what is in RAM (memory, the C64 screen, memory as graphics,
//     the heat map of accesses);
//   - Chips: what the chips are doing (I/O registers, SID, the VIC-II
//     register writes per raster line);
//   - Profiling: where the time goes and what ran (profiler, raster
//     timeline, coverage); these are also what a dock keeps after its
//     session;
//   - Time travel: how the program got here and the way back (the
//     instruction history, rewind, VICE snapshots).
//
// The first row of the dock has the groups (icon, name, a count badge), the
// second the selected group's panels and the actions of the panel shown;
// what does not fit goes into the "more" menu at the end of the panel tabs.
// A group remembers the panel it showed last, for the window's session.

type dockGroup int

const (
	grpCPU dockGroup = iota
	grpMemory
	grpChips
	grpProfiling
	grpTime
	numGroups
)

// groupDef is a group: its icon and its panels in order.
type groupDef struct {
	icon   icons.Icon
	panels []dockTab
}

var dockGroups = [numGroups]groupDef{
	grpCPU:       {icons.Cpu, []dockTab{tabRegs, tabStack, tabDisasm, tabVariables, tabWatch, tabPoints}},
	grpMemory:    {icons.MemoryStick, []dockTab{tabMemory, tabScreen, tabGfx, tabHeat}},
	grpChips:     {icons.CircuitBoard, []dockTab{tabIO, tabSID, tabVIC}},
	grpProfiling: {icons.Gauge, []dockTab{tabProfile, tabTimeline, tabCoverage}},
	grpTime:      {icons.History, []dockTab{tabHistory, tabRewind, tabSnapshots}},
}

// panelDef is a panel: a stable name (the session file, the tutorials),
// its command and the icon of its empty state.
type panelDef struct {
	id   string
	cmd  ide.Command
	icon icons.Icon
}

var panelDefs = [numTabs]panelDef{
	tabRegs:      {"regs", ide.CmdPanelRegs, icons.Cpu},
	tabStack:     {"stack", ide.CmdPanelStack, icons.Layers},
	tabDisasm:    {"disasm", ide.CmdPanelDisasm, icons.List},
	tabVariables: {"variables", ide.CmdPanelVariables, icons.List},
	tabLocals:    {"locals", ide.CmdPanelLocals, icons.List},
	tabVars:      {"vars", ide.CmdPanelVars, icons.List},
	tabWatch:     {"watch", ide.CmdPanelWatch, icons.Eye},
	tabMemory:    {"memory", ide.CmdPanelMemory, icons.MemoryStick},
	tabScreen:    {"screen", ide.CmdPanelScreen, icons.Monitor},
	tabGfx:       {"gfx", ide.CmdPanelGfx, icons.Image},
	tabHeat:      {"heat", ide.CmdPanelHeat, icons.Grid3x3},
	tabIO:        {"io", ide.CmdPanelIO, icons.CircuitBoard},
	tabSID:       {"sid", ide.CmdPanelSID, icons.Music},
	tabVIC:       {"vic", ide.CmdPanelVIC, icons.Monitor},
	tabProfile:   {"profile", ide.CmdPanelProfile, icons.Gauge},
	tabTimeline:  {"timeline", ide.CmdPanelTimeline, icons.Gauge},
	tabCoverage:  {"coverage", ide.CmdPanelCoverage, icons.CircleCheck},
	tabHistory:   {"history", ide.CmdPanelHistory, icons.History},
	tabRewind:    {"rewind", ide.CmdPanelRewind, icons.Rewind},
	tabSnapshots: {"snapshots", ide.CmdPanelSnapshots, icons.Camera},
	tabPoints:    {"points", ide.CmdPanelPoints, icons.CircleDot},
}

// panelGroup is the group of each panel.
var panelGroup = func() (g [numTabs]dockGroup) {
	for i, def := range dockGroups {
		for _, t := range def.panels {
			g[t] = dockGroup(i)
		}
	}
	// The scopes of the Variables panel are not tabs of their own, but they
	// belong to the CPU group.
	g[tabLocals], g[tabVars] = grpCPU, grpCPU
	return g
}()

// panelByID returns the panel with the stable name.
func panelByID(id string) (dockTab, bool) {
	for i, p := range panelDefs {
		if p.id == id {
			return dockTab(i), true
		}
	}
	return 0, false
}

// panelOfCommand returns the panel a panel command shows.
func panelOfCommand(c ide.Command) (dockTab, bool) {
	for i, p := range panelDefs {
		if p.cmd == c {
			return dockTab(i), true
		}
	}
	return 0, false
}

// panelName is the translated title of a panel. Every message is named by
// a literal, so the translation checks can see it is used.
func (s *state) panelName(t dockTab) string {
	switch t {
	case tabRegs:
		return s.tr.T("dbg_tab_regs")
	case tabStack:
		return s.tr.T("dbg_tab_stack")
	case tabDisasm:
		return s.tr.T("dbg_tab_disasm")
	case tabVariables:
		return s.tr.T("dbg_tab_variables")
	case tabLocals:
		return s.tr.T("dbg_tab_locals")
	case tabVars:
		return s.tr.T("dbg_tab_vars")
	case tabWatch:
		return s.tr.T("dbg_tab_watch")
	case tabMemory:
		return s.tr.T("dbg_tab_memory")
	case tabScreen:
		return s.tr.T("dbg_tab_screen")
	case tabGfx:
		return s.tr.T("dbg_tab_gfx")
	case tabHeat:
		return s.tr.T("dbg_tab_heat")
	case tabIO:
		return s.tr.T("dbg_tab_io")
	case tabSID:
		return s.tr.T("dbg_tab_sid")
	case tabVIC:
		return s.tr.T("dbg_tab_vic")
	case tabProfile:
		return s.tr.T("dbg_tab_profile")
	case tabTimeline:
		return s.tr.T("dbg_tab_timeline")
	case tabCoverage:
		return s.tr.T("dbg_tab_coverage")
	case tabHistory:
		return s.tr.T("dbg_tab_history")
	case tabRewind:
		return s.tr.T("dbg_tab_rewind")
	case tabSnapshots:
		return s.tr.T("dbg_tab_snapshots")
	}
	return s.tr.T("dbg_tab_points")
}

// groupName is the translated name of a group.
func (s *state) groupName(g dockGroup) string {
	switch g {
	case grpCPU:
		return s.tr.T("dbg_group_cpu")
	case grpMemory:
		return s.tr.T("dbg_group_memory")
	case grpChips:
		return s.tr.T("dbg_group_chips")
	case grpProfiling:
		return s.tr.T("dbg_group_profiling")
	case grpTime:
	}
	return s.tr.T("dbg_group_time")
}

// actLabel is the translated label of a panel action.
func (s *state) actLabel(id actID) string {
	switch id {
	case actDisasmGoto, actMemGoto:
		return s.tr.T("dbg_act_goto")
	case actDisasmPC:
		return s.tr.T("dbg_act_pc")
	case actMemBytes:
		return s.tr.T("dbg_act_mem_bytes")
	case actWatchAdd:
		return s.tr.T("dbg_act_watch_add")
	case actPointAdd:
		return s.tr.T("dbg_act_point_add")
	case actSnapSave:
		return s.tr.T("dbg_act_snap_save")
	case actHeatFade:
		return s.tr.T("dbg_heat_fade")
	case actHeatReset:
		return s.tr.T("dbg_heat_reset")
	case actDebug:
		return s.tr.T("dbg_act_debug")
	case actPause:
		return s.tr.T("dbg_act_pause")
	case actLivePreview:
		return s.tr.T("dbg_act_live_preview")
	case actBreakAtCursor:
		return s.tr.T("dbg_act_break_at_cursor")
	case actOpenSettings:
		return s.tr.T("dbg_act_open_settings")
	}
	return ""
}

// groupOn reports whether a group has a panel the project's machine has.
func (s *state) groupOn(g dockGroup) bool {
	for _, t := range dockGroups[g].panels {
		if s.tabAvailable(t) {
			return true
		}
	}
	return false
}

// groupPanel is the panel a click on a group shows: the one it showed last,
// or its first.
func (s *state) groupPanel(g dockGroup) dockTab {
	if t := s.dockLast[g]; panelGroup[t] == g && s.tabAvailable(t) {
		return t
	}
	for _, t := range dockGroups[g].panels {
		if s.tabAvailable(t) {
			return t
		}
	}
	return tabStack
}

// selectGroup shows a group with the panel it showed last.
func (s *state) selectGroup(g dockGroup) { s.selectTab(s.groupPanel(g)) }

// ensureIdleDock makes a dock when none exists (no session, no kept
// results): the Debug menu's Panels open panels without a session, and each
// shows its empty state with the button that starts one.
func (s *state) ensureIdleDock() {
	if s.dbg != nil {
		return
	}
	d := newDebugUI()
	d.retained, d.idle = true, true
	d.tab = s.groupPanel(grpCPU)
	if s.view != nil {
		d.hg.apply(*s.view)
	}
	s.dbg = d
}

// inDock reports whether the keyboard is in the dock: its own tag, its
// splitter or one of its editors.
func (d *debugUI) inDock(gtx layout.Context) bool {
	return gtx.Focused(&d.tag) || gtx.Focused(&d.addr.ed) || gtx.Focused(&d.me.tag) || gtx.Focused(&d.prompt.ed) || gtx.Focused(&d.bar.tag)
}

// idleDockFrame closes the idle dock when the keyboard has left it or Escape
// was pressed in it. A dock of a session, or one that keeps results, is
// never closed here. The dock stays while a menu is open, while it is hidden
// and while a command is still asking for the keyboard.
func (s *state) idleDockFrame(gtx layout.Context) {
	d := s.dbg
	if d == nil || !d.idle {
		return
	}
	if s.keep.any() || s.dbgStatus.Active {
		d.hadFocus, d.closeReq = false, false
		return
	}
	switch {
	case d.closeReq:
	case d.focusReq || d.hidden || s.menu.active():
		return
	case d.inDock(gtx):
		d.hadFocus = true
		return
	case !d.hadFocus:
		return
	}
	s.captureView()
	s.dbg = nil
	s.focus = true // the keyboard goes back to the editor
}

// showPanel is a panel command: it shows the dock and the panel.
func (s *state) showPanel(t dockTab) {
	s.ensureIdleDock()
	if s.dbg == nil {
		return
	}
	s.dbg.hidden = false
	s.dbg.focusReq = true // a command takes the keyboard into the panel (6.2)
	switch t {
	case tabSnapshots:
		s.snapDirty = true
	case tabRegs:
		s.showRegisters()
		return
	case tabVariables:
		t = s.varScopeTab() // the Variables command keeps the last scope
	}
	s.selectTab(t)
}

// focusDock is the Focus Debugger Dock command: it shows the dock if it is
// hidden and moves the keyboard into the tab that is shown.
func (s *state) focusDock() {
	if s.dbg == nil {
		return
	}
	s.dbg.hidden = false
	s.dbg.focusReq = true
}

func (s *state) registerPanelCommands() {
	for i, c := range ide.GroupCommands {
		g := dockGroup(i)
		s.disp.On(c, func() { s.showGroup(g) })
	}
	for _, c := range ide.PanelCommands {
		t, _ := panelOfCommand(c)
		s.disp.On(c, func() { s.showPanel(t) })
	}
}

// showGroup is a group command: it shows the dock and the group's panel.
func (s *state) showGroup(g dockGroup) {
	s.ensureIdleDock()
	if s.dbg == nil || !s.groupOn(g) {
		return
	}
	s.dbg.hidden = false
	s.dbg.focusReq = true
	s.selectGroup(g)
}

// panelMenuItems is Debug > Panels: the group commands, then the panel
// commands with a separator between the groups.
func (s *state) panelMenuItems() []menuItem {
	var out []menuItem
	for _, c := range ide.GroupCommands {
		out = append(out, menuItem{cmd: c})
	}
	out = append(out, sepItem...)
	for g, def := range dockGroups {
		if g > 0 {
			out = append(out, sepItem...)
		}
		for _, t := range def.panels {
			out = append(out, menuItem{cmd: panelDefs[t].cmd})
			if t == tabVariables {
				// The scopes of the panel keep their entries.
				out = append(out, menuItem{cmd: panelDefs[tabLocals].cmd}, menuItem{cmd: panelDefs[tabVars].cmd})
			}
		}
	}
	return out
}

// panelCmdEnabled says whether a panel command can run: while there is a
// dock and the machine has the panel.
func (s *state) panelCmdEnabled(c ide.Command) (enabled, ok bool) {
	t, ok := panelOfCommand(c)
	if !ok {
		return false, false
	}
	if t == tabRegs {
		return true, true // the registers are always somewhere in the dock
	}
	return s.tabAvailable(t), true
}

// rememberPanel records the panel shown as its group's last one; the
// window's session keeps it.
func (s *state) rememberPanel(t dockTab) {
	g := panelGroup[t]
	if s.dockLast[g] != t {
		s.dockLast[g] = t
		s.touch()
	}
}

// exportPanels is the last panel of each group by stable name, for the
// session file ("" for a group that has none).
func (s *state) exportPanels() []string {
	out := make([]string, numGroups)
	any := false
	for g := range numGroups {
		if t := s.dockLast[g]; panelGroup[t] == g {
			out[g] = panelDefs[t].id
			any = true
		}
	}
	if !any {
		return nil
	}
	return out
}

// applyPanels takes the last panels from the session file. A name at the
// place of its own group is taken first; a name elsewhere (a file from a
// version with other groups, such as the Breakpoints group that is now part
// of CPU) is taken for its group when that group has none yet. Names it
// does not know are left out.
func (s *state) applyPanels(ids []string) {
	var set [numGroups]bool
	for g := 0; g < len(ids) && g < int(numGroups); g++ {
		if t, ok := panelByID(ids[g]); ok && panelGroup[t] == dockGroup(g) {
			s.dockLast[g], set[g] = t, true
		}
	}
	for _, id := range ids {
		if t, ok := panelByID(id); ok && !set[panelGroup[t]] {
			s.dockLast[panelGroup[t]], set[panelGroup[t]] = t, true
		}
	}
}

// ---- badges ----

// countTexts are the badge texts of small numbers, made once.
var countTexts = func() (out [100]string) {
	for i := range out {
		out[i] = strconv.Itoa(i)
	}
	return out
}()

// countText is the text of a badge: the number, or 99+.
func countText(n int) string {
	if n >= len(countTexts) {
		return "99+"
	}
	return countTexts[max(n, 0)]
}

// panelCount is the badge of a panel: breakpoints and watchpoints, watch
// expressions, snapshots; 0 for none.
func (s *state) panelCount(t dockTab) int {
	switch t {
	case tabPoints:
		n := s.ctl.Breakpoints.Len()
		if d := s.dbg; d != nil && d.have {
			n += d.watchpoints()
		}
		return n
	case tabWatch:
		return s.ctl.Watches.Len()
	case tabSnapshots:
		if s.dbg == nil || s.dbg.retained {
			return 0
		}
		return len(s.snapshotList())
	}
	return 0
}

// isWatchpoint reports whether a point of the debugger is a watchpoint (of
// an address range or a BASIC variable).
func isWatchpoint(k debugger.PointKind) bool {
	return k == debugger.PointWatch || k == debugger.PointBasicVar
}

// watchpoints counts the watchpoints of the last snapshot.
func (d *debugUI) watchpoints() int {
	n := 0
	for i := range d.snap.Points {
		if isWatchpoint(d.snap.Points[i].Kind) {
			n++
		}
	}
	return n
}

// dockGroupCount is the badge of a group: the sum of its panels' badges.
func (s *state) dockGroupCount(g dockGroup) int {
	n := 0
	for _, t := range dockGroups[g].panels {
		if s.tabAvailable(t) {
			n += s.panelCount(t)
		}
	}
	return n
}

const (
	dockChromeSp = unit.Sp(12)
	badgeSp      = unit.Sp(10)
	groupRowDp   = 28
	panelRowDp   = 26
)

// badgeW is the width of a badge with n, 0 for none.
func (s *state) badgeW(gtx layout.Context, n int) int {
	if n <= 0 {
		return 0
	}
	return max(s.textW(gtx, countText(n), badgeSp)+gtx.Dp(8), gtx.Dp(16))
}

// drawBadge draws a badge with n whose left edge is x, centred on cy.
func (s *state) drawBadge(gtx layout.Context, x, cy, n int, strong bool) {
	if n <= 0 {
		return
	}
	t := theme.Active()
	w, h := s.badgeW(gtx, n), gtx.Dp(15)
	r := image.Rect(x, cy-h/2, x+w, cy-h/2+h)
	bg, fg := t.Pressed, t.Text
	if strong {
		bg, fg = t.AccentFill, t.OnAccent
	}
	kit.FillRRect(gtx.Ops, r, h/2, bg)
	txt := countText(n)
	tw := s.textW(gtx, txt, badgeSp)
	s.drawText(gtx, image.Pt(r.Min.X+(w-tw)/2, r.Min.Y+s.vcenter(gtx, badgeSp, h)), txt, badgeSp, fg, 0)
}

// ---- the group row ----

// groupFit is how the group row fits: with all names, only the selected
// group's name, or icons only.
type groupFit uint8

const (
	groupNames groupFit = iota
	groupSelName
	groupIcons
)

// groupItemW is the width of a group's tab in a fit.
func (s *state) groupItemW(gtx layout.Context, g dockGroup, fit groupFit, sel bool) int {
	p := groupPad(gtx, fit)
	w := p + gtx.Dp(kit.SmallIc) + p
	if fit == groupNames || fit == groupSelName && sel {
		w += gtx.Dp(6) + s.textW(gtx, s.groupName(g), dockChromeSp)
	}
	if n := s.dockGroupCount(g); n > 0 {
		w += gtx.Dp(5) + s.badgeW(gtx, n)
	}
	return w
}

// groupPad is the space left and right of a group's icon and name: less
// when only icons are shown.
func groupPad(gtx layout.Context, fit groupFit) int {
	if fit == groupIcons {
		return gtx.Dp(5)
	}
	return gtx.Dp(10)
}

// layoutGroupRow draws the groups at the top of the dock, h pixels high.
func (s *state) layoutGroupRow(pp *dockPainter, width, h int) {
	gtx := pp.gtx
	d := s.dbg
	t := theme.Active()
	pp.fill(image.Rect(0, 0, width, h), t.Chrome)
	pp.fill(image.Rect(0, h-1, width, h), t.Border)
	cur := panelGroup[d.tab]
	x0, gap := gtx.Dp(4), gtx.Dp(2)
	fit := groupNames
	for ; fit < groupIcons; fit++ {
		total := x0
		for g := range numGroups {
			if s.groupOn(g) {
				total += s.groupItemW(gtx, g, fit, g == cur) + gap
			}
		}
		if total <= width-gtx.Dp(6) {
			break
		}
	}
	d.groupFit = fit
	x := x0
	ic := gtx.Dp(kit.SmallIc)
	for g := range numGroups {
		d.groupRects[g] = image.Rectangle{}
		if !s.groupOn(g) {
			continue
		}
		sel := g == cur
		w := s.groupItemW(gtx, g, fit, sel)
		r := image.Rect(x, gtx.Dp(3), x+w, h-1)
		d.groupRects[g] = r
		hover := d.mouse.In(r)
		if hover && !sel {
			kit.FillRRect(gtx.Ops, r.Inset(1), gtx.Dp(theme.RadiusButton-2), t.Hover)
		}
		fg, icc := t.TextSecondary, t.TextSecondary
		if sel || hover {
			fg = t.Text
		}
		if sel {
			icc = t.Accent
			x0, x1 := d.groupInd.At(gtx, int(g), r.Min.X+gtx.Dp(4), r.Max.X-gtx.Dp(4))
			pp.fill(image.Rect(x0, h-1-gtx.Dp(2), x1, h-1), t.Accent)
		}
		cy := (r.Min.Y + r.Max.Y) / 2
		cx := x + groupPad(gtx, fit)
		icons.Draw(gtx.Ops, dockGroups[g].icon, image.Rect(cx, cy-ic/2, cx+ic, cy-ic/2+ic), icc)
		cx += ic
		name := s.groupName(g)
		if fit == groupNames || fit == groupSelName && sel {
			cx += gtx.Dp(6)
			cx += s.drawText(gtx, image.Pt(cx, cy-s.textH(gtx, dockChromeSp)/2), name, dockChromeSp, fg, 0)
		}
		n := s.dockGroupCount(g)
		if n > 0 {
			s.drawBadge(gtx, cx+gtx.Dp(5), cy, n, false)
		}
		pp.zoneK(r, zGroup, int(g), sem{role: roleTab, label: d.groupLabel(s, g, name, n), selected: sel})
		x += w + gap
	}
}

// groupLabel is what a screen reader says about a group's tab: its name
// and its count. It is made only when the count changes.
func (d *debugUI) groupLabel(s *state, g dockGroup, name string, n int) string {
	c := &d.grpSem[g]
	if c.name != name || c.n != n || c.text == "" {
		c.name, c.n = name, n
		c.text = name
		if n > 0 {
			c.text = s.tr.TF("dbg_badge_label", map[string]any{"Name": name, "N": n})
		}
	}
	return c.text
}

// semCache is a screen reader label kept while what it says is unchanged.
type semCache struct {
	name string
	n    int
	text string
}

// ---- the panel row ----

// fitStrip decides what of the panel row is shown in avail pixels: the
// panel tabs (tabW, the selected one is sel, -1 for none), the actions at
// the right (actW) and, when not all fit, the "more" button (moreW). The
// selected tab is always shown; then the actions, then the other tabs, in
// order, as long as they fit. It fills tabShow and actShow and reports
// whether the "more" button is needed.
func fitStrip(tabW []int, sel int, actW []int, moreW, gap, sepW, avail int, tabShow, actShow []bool) bool {
	total := 0
	for i, w := range tabW {
		if i > 0 {
			total += gap
		}
		total += w
	}
	for i, w := range actW {
		if i == 0 {
			total += sepW
		} else {
			total += gap
		}
		total += w
	}
	if total <= avail {
		for i := range tabShow {
			tabShow[i] = true
		}
		for i := range actShow {
			actShow[i] = true
		}
		return false
	}
	for i := range tabShow {
		tabShow[i] = false
	}
	for i := range actShow {
		actShow[i] = false
	}
	used := moreW + gap
	if sel >= 0 && sel < len(tabW) {
		tabShow[sel] = true
		used += tabW[sel]
	}
	for i, w := range actW {
		need := w + gap
		if i == 0 {
			need = w + sepW
		}
		if used+need > avail {
			break
		}
		actShow[i] = true
		used += need
	}
	for i, w := range tabW {
		if i == sel {
			continue
		}
		if used+w+gap > avail {
			break
		}
		tabShow[i] = true
		used += w + gap
	}
	return true
}

// panelTabW is the width of a panel's tab.
func (s *state) panelTabW(gtx layout.Context, t dockTab) int {
	w := 2*gtx.Dp(10) + s.textW(gtx, s.panelName(t), dockChromeSp)
	if n := s.panelCount(t); n > 0 {
		w += gtx.Dp(5) + s.badgeW(gtx, n)
	}
	return w
}

// actSpec is the button of a panel action.
func (s *state) actSpec(a dockAct) btnSpec {
	b := btnSpec{label: s.actLabel(a.id), icon: a.icon, size: kit.Small, variant: kit.Ghost, off: !a.enabled, on: a.on, textSp: dockChromeSp}
	if a.toggle {
		b.variant = kit.Toggle
	}
	return b
}

// layoutPanelRow draws the selected group's panels and the actions of the
// panel shown, from y0, h pixels high.
func (s *state) layoutPanelRow(pp *dockPainter, width, y0, h int) {
	gtx := pp.gtx
	d := s.dbg
	t := theme.Active()
	pp.fill(image.Rect(0, y0, width, y0+h), t.Base)
	pp.fill(image.Rect(0, y0+h-1, width, y0+h), t.Border)
	g := panelGroup[d.tab]

	d.rowTabs = d.rowTabs[:0]
	d.tabW = d.tabW[:0]
	sel := -1
	for _, p := range dockGroups[g].panels {
		if !s.tabAvailable(p) {
			continue
		}
		if s.panelOn(p) {
			sel = len(d.rowTabs)
		}
		d.rowTabs = append(d.rowTabs, p)
		d.tabW = append(d.tabW, s.panelTabW(gtx, p))
	}
	d.acts = s.panelActs(d.tab, d.acts[:0])
	d.actW = d.actW[:0]
	for _, a := range d.acts {
		d.actW = append(d.actW, s.btnW(gtx, s.actSpec(a)))
	}
	d.tabShow = resizeBools(d.tabShow, len(d.rowTabs))
	d.actShow = resizeBools(d.actShow, len(d.acts))
	pad, gap := gtx.Dp(6), gtx.Dp(2)
	moreW := kit.Height(gtx, kit.Small)
	avail := width - 2*pad
	segW := 0
	if isVarTab(d.tab) {
		segW = s.varScopeW(gtx)
		avail -= segW + gap
	}
	more := fitStrip(d.tabW, sel, d.actW, moreW, gap, gtx.Dp(12), avail, d.tabShow, d.actShow)
	if !more {
		d.moreOpen = false
	}

	single := len(d.rowTabs) == 1
	cy := y0 + (h-1)/2
	th := kit.Height(gtx, kit.Small)
	// The mark of the shown panel goes under the names and slides to a
	// newly shown one.
	if px := pad; sel >= 0 && !single && d.tabShow[sel] {
		for i := 0; i < sel; i++ {
			if d.tabShow[i] {
				px += d.tabW[i] + gap
			}
		}
		x0, x1 := d.panelInd.At(gtx, int(s.panelKey(d.tab)), px, px+d.tabW[sel])
		kit.FillRRect(gtx.Ops, image.Rect(x0, cy-th/2, x1, cy-th/2+th), gtx.Dp(theme.RadiusButton-2), t.Selection)
	} else {
		d.panelInd.Reset()
	}
	x := pad
	for i, p := range d.rowTabs {
		d.panelRects[p] = image.Rectangle{}
		if !d.tabShow[i] {
			continue
		}
		w := d.tabW[i]
		r := image.Rect(x, cy-th/2, x+w, cy-th/2+th)
		d.panelRects[p] = r
		on := s.panelOn(p)
		hover := d.mouse.In(r) && !single
		fg := t.TextSecondary
		switch {
		case single:
			fg = t.Text
		case on:
			fg = t.Text
		case hover:
			kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.RadiusButton-2), t.Hover)
			fg = t.Text
		}
		name := s.panelName(p)
		tx := r.Min.X + gtx.Dp(10)
		if single {
			tx = r.Min.X + gtx.Dp(2)
		}
		tx += s.drawText(gtx, image.Pt(tx, cy-s.textH(gtx, dockChromeSp)/2), name, dockChromeSp, fg, 0)
		n := s.panelCount(p)
		if n > 0 {
			s.drawBadge(gtx, tx+gtx.Dp(5), cy, n, false)
		}
		pp.zoneK(r, zPanel, int(s.panelClick(p)), sem{role: roleTab, label: d.panelLabel(s, p, name, n), selected: on})
		x += w + gap
	}
	d.moreRect = image.Rectangle{}
	if more {
		r := image.Rect(x, cy-th/2, x+moreW, cy-th/2+th)
		d.moreRect = r
		spec := btnSpec{icon: icons.Ellipsis, size: kit.Small, variant: kit.Ghost, on: d.moreOpen}
		s.paintBtn(gtx, r, spec, d.mouse.In(r), d.moreOpen)
		pp.zoneK(r, zMore, 0, sem{role: roleButton, label: s.tr.T("dbg_more"), selected: d.moreOpen})
	}
	// The actions, right-aligned.
	ax := width - pad
	if cap(d.actRects) < len(d.acts) {
		d.actRects = make([]image.Rectangle, len(d.acts))
	}
	d.actRects = d.actRects[:len(d.acts)]
	for i := len(d.acts) - 1; i >= 0; i-- {
		d.actRects[i] = image.Rectangle{}
		if !d.actShow[i] {
			continue
		}
		a := d.acts[i]
		w := d.actW[i]
		r := image.Rect(ax-w, cy-th/2, ax, cy-th/2+th)
		d.actRects[i] = r
		spec := s.actSpec(a)
		s.paintBtn(gtx, r, spec, a.enabled && d.mouse.In(r), false)
		desc := sem{role: roleButton, label: spec.label, disabled: !a.enabled, selected: a.on}
		if a.toggle {
			desc.role = roleCheck
		}
		if !a.enabled && a.why != "" {
			why := s.tr.T(a.why)
			desc.desc = why
			s.dockTip(pp, r, d.mouse.In(r), why)
		} else if a.enabled && a.id == actMemBytes {
			tip := s.tr.T("dbg_act_mem_bytes_tip")
			desc.desc = tip
			s.dockTip(pp, r, d.mouse.In(r), tip)
		}
		if a.enabled {
			pp.zoneK(r, zAction, i, desc)
		} else {
			semOnly(gtx, r, desc)
		}
		ax -= w + gap
	}
	if segW > 0 {
		s.layoutVarScope(pp, image.Rect(ax-segW, cy-th/2, ax, cy-th/2+th))
	}
}

// panelLabel is a panel tab's screen reader label, made when its count
// changes.
func (d *debugUI) panelLabel(s *state, t dockTab, name string, n int) string {
	c := &d.panelSem[t]
	if c.name != name || c.n != n || c.text == "" {
		c.name, c.n = name, n
		c.text = name
		if n > 0 {
			c.text = s.tr.TF("dbg_badge_label", map[string]any{"Name": name, "N": n})
		}
	}
	return c.text
}

func resizeBools(b []bool, n int) []bool {
	if cap(b) < n {
		return make([]bool, n)
	}
	return b[:n]
}

// ---- the "more" menu ----

// moreItem is a row of the "more" menu: a hidden panel or a hidden action
// (act >= 0), or a separator.
type moreItem struct {
	tab dockTab
	act int
	sep bool
}

// layoutMoreMenu draws the open "more" menu under its button, over the
// panel; it is drawn last, so its rows take the clicks.
func (s *state) layoutMoreMenu(pp *dockPainter, width, height int) {
	d := s.dbg
	if !d.moreOpen || d.moreRect.Empty() {
		d.moreFade.Snap(false)
		return
	}
	gtx := pp.gtx
	t := theme.Active()
	d.menu = d.menu[:0]
	for i, p := range d.rowTabs {
		if !d.tabShow[i] {
			d.menu = append(d.menu, moreItem{tab: p, act: -1})
		}
	}
	hiddenActs := false
	for i := range d.acts {
		if !d.actShow[i] {
			if !hiddenActs && len(d.menu) > 0 {
				d.menu = append(d.menu, moreItem{sep: true, act: -1})
			}
			hiddenActs = true
			d.menu = append(d.menu, moreItem{act: i})
		}
	}
	if len(d.menu) == 0 {
		d.moreOpen = false
		return
	}
	rowH, sepH, pad := gtx.Dp(24), gtx.Dp(9), gtx.Dp(4)
	w, h := gtx.Dp(120), 2*pad
	for _, it := range d.menu {
		switch {
		case it.sep:
			h += sepH
		case it.act >= 0:
			w = max(w, s.textW(gtx, s.actLabel(d.acts[it.act].id), dockChromeSp)+gtx.Dp(40))
			h += rowH
		default:
			w = max(w, s.textW(gtx, s.panelName(it.tab), dockChromeSp)+gtx.Dp(32)+s.badgeW(gtx, s.panelCount(it.tab)))
			h += rowH
		}
	}
	w = min(w, width-2*pad)
	x := min(d.moreRect.Min.X, width-pad-w)
	x = max(x, pad)
	y := d.moreRect.Max.Y + gtx.Dp(2)
	h = min(h, max(height-y-pad, rowH+2*pad))
	box := image.Rect(x, y, x+w, y+h)
	d.menuRect = box
	if v := d.moreFade.Animate(gtx, true); v < 1 {
		defer paint.PushOpacity(gtx.Ops, v).Pop()
	}
	kit.Card(gtx.Ops, gtx, box)
	// The card takes the clicks under it (a click between rows does nothing).
	pp.zoneK(box, zMoreBox, 0, sem{})
	ry := y + pad
	for i, it := range d.menu {
		if ry+rowH > box.Max.Y-pad+1 && !it.sep {
			break
		}
		if it.sep {
			pp.fill(image.Rect(x+pad, ry+sepH/2, box.Max.X-pad, ry+sepH/2+1), t.Border)
			ry += sepH
			continue
		}
		r := image.Rect(x+pad, ry, box.Max.X-pad, ry+rowH)
		enabled := it.act < 0 || d.acts[it.act].enabled
		if enabled && d.mouse.In(r) {
			kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.RadiusSmall), t.Hover)
		}
		cy := ry + rowH/2
		var label string
		fg := t.Text
		if it.act >= 0 {
			a := d.acts[it.act]
			label = s.actLabel(a.id)
			if !enabled {
				fg = t.TextDisabled
			}
			ic := gtx.Dp(kit.SmallIc)
			icons.Draw(gtx.Ops, a.icon, image.Rect(r.Min.X+gtx.Dp(6), cy-ic/2, r.Min.X+gtx.Dp(6)+ic, cy-ic/2+ic), fg)
			s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(26), cy-s.textH(gtx, dockChromeSp)/2), label, dockChromeSp, fg, r.Max.X-r.Min.X-gtx.Dp(28))
		} else {
			label = s.panelName(it.tab)
			tx := r.Min.X + gtx.Dp(26)
			tx += s.drawText(gtx, image.Pt(tx, cy-s.textH(gtx, dockChromeSp)/2), label, dockChromeSp, fg, 0)
			if n := s.panelCount(it.tab); n > 0 {
				s.drawBadge(gtx, tx+gtx.Dp(5), cy, n, false)
			}
		}
		desc := sem{role: roleButton, label: label, disabled: !enabled}
		if enabled {
			pp.zoneK(r, zMoreItem, i, desc)
		} else {
			semOnly(gtx, r, desc)
		}
		ry += rowH
	}
}

// ---- panel actions ----

// actID names a panel action; runDockAct runs it.
type actID uint8

const (
	actNone actID = iota
	actDisasmGoto
	actDisasmPC
	actMemGoto
	actMemBytes
	actWatchAdd
	actPointAdd
	actSnapSave
	actHeatFade
	actHeatReset
	actDebug
	actPause
	actLivePreview
	actBreakAtCursor // toggles a breakpoint on the caret line of the editor
	actOpenSettings  // Settings, at the row of the panel's option (the Rewind tab: Rewind)
)

// dockAct is an action of the panel row.
type dockAct struct {
	id      actID
	icon    icons.Icon
	enabled bool
	toggle  bool // drawn as a toggle, on when on is set
	on      bool
	// why is the i18n key of the reason the action is off (shown as its tip
	// and as its screen reader description); empty for no reason to give.
	why string
}

// panelActs appends the actions of a panel to dst.
func (s *state) panelActs(t dockTab, dst []dockAct) []dockAct {
	d := s.dbg
	live := !d.retained && s.dbgStatus.Active
	stopped := live && s.dbgStatus.Stopped()
	switch t {
	case tabDisasm:
		dst = append(dst,
			dockAct{id: actDisasmGoto, icon: icons.Search, enabled: stopped},
			dockAct{id: actDisasmPC, icon: icons.ArrowRightToLine, enabled: stopped && d.disAt})
	case tabMemory:
		dst = append(dst,
			dockAct{id: actMemGoto, icon: icons.Search, enabled: live},
			dockAct{id: actMemBytes, icon: icons.Keyboard, enabled: stopped && d.snap.DriveUnit == 0})
	case tabVariables:
		dst = append(dst, dockAct{id: actWatchAdd, icon: icons.Plus, enabled: live})
	case tabWatch:
		if len(s.ctl.Watches.List()) == 0 {
			break // the empty state has the same button in the middle
		}
		dst = append(dst, dockAct{id: actWatchAdd, icon: icons.Plus, enabled: live})
	case tabPoints:
		dst = append(dst, dockAct{id: actPointAdd, icon: icons.Plus, enabled: stopped})
	case tabSnapshots:
		dst = append(dst, dockAct{id: actSnapSave, icon: icons.Camera, enabled: live})
	case tabHeat:
		// A coverage run counts with the same hit counters: a reset would
		// spoil it (see the Profiler tab).
		cs := s.dbgStatus.Coverage
		covRun := live && (cs.Mode == ide.CoverageRunning || cs.Busy)
		reset := dockAct{id: actHeatReset, icon: icons.RotateCcw, enabled: stopped && !covRun}
		if covRun {
			reset.why = "prof_off_coverage"
		}
		dst = append(dst, dockAct{id: actHeatFade, icon: icons.Eye, enabled: live, toggle: true, on: d.hg.heatFade}, reset)
	}
	return dst
}

// runDockAct runs a panel action.
func (s *state) runDockAct(id actID) {
	d := s.dbg
	switch id {
	case actDisasmGoto:
		s.askDisasmAddr()
	case actDisasmPC:
		d.disAt = false
		s.refreshDebug()
	case actMemGoto:
		s.askMemAddr()
	case actMemBytes:
		addr := d.memAddr
		if d.me.on {
			addr = d.me.addr
		}
		s.askMemByte(addr, d.snap.Mem)
	case actWatchAdd:
		s.askWatchExpr(-1, "")
	case actPointAdd:
		s.askWatch()
	case actSnapSave:
		s.askSnapshotSave()
	case actHeatFade:
		d.hg.heatFade = !d.hg.heatFade
		s.refreshDebug()
	case actHeatReset:
		d.hg.heatReset = true
		s.refreshDebug()
	case actDebug:
		s.disp.Do(ide.CmdDebug)
	case actPause:
		s.disp.Do(ide.CmdPause)
	case actLivePreview:
		s.disp.Do(ide.CmdLivePreview)
	case actBreakAtCursor:
		s.disp.Do(ide.CmdToggleBreakpoint)
	case actOpenSettings:
		s.openSettingsAt(setRewind)
	}
}

// ---- zones ----

// zoneKind says what a click on a zone without its own function does.
type zoneKind uint8

const (
	zFunc zoneKind = iota // the zone's act
	zGroup
	zPanel
	zMore
	zMoreItem
	zMoreBox
	zAction
	zEmpty    // the button of an empty state: arg is an actID
	zReg      // a register of the registers cards: arg is its index
	zFlag     // a flag cell: arg is its bit mask
	zRow      // a row of a dock list: arg is its index, act the double click
	zVarScope // a part of the Variables switch: arg is the index in varScopes
)

// zoneK makes the rectangle clickable with a kind instead of a function, so
// the chrome of the dock makes no closures in a frame.
func (p *dockPainter) zoneK(r image.Rectangle, kind zoneKind, arg int, d sem) {
	p.d.zones = append(p.d.zones, zone{r: r.Add(p.org), kind: kind, arg: arg})
	semOnly(p.gtx, r.Add(p.org), d)
}

// clickZone runs a zone. While the "more" menu is open a click outside it
// only closes it.
func (s *state) clickZone(z zone) {
	d := s.dbg
	if d.moreOpen && z.kind != zMore && z.kind != zMoreItem && z.kind != zMoreBox {
		d.moreOpen = false
		return
	}
	switch z.kind {
	case zFunc:
		if z.act != nil {
			z.act()
		}
	case zGroup:
		s.selectGroup(dockGroup(z.arg))
	case zPanel:
		s.selectTab(dockTab(z.arg))
	case zVarScope:
		s.selectTab(varScopes[z.arg])
	case zMore:
		d.moreOpen = !d.moreOpen
	case zMoreItem:
		d.moreOpen = false
		if z.arg < len(d.menu) {
			it := d.menu[z.arg]
			if it.act >= 0 && it.act < len(d.acts) {
				s.runDockAct(d.acts[it.act].id)
			} else if it.act < 0 && !it.sep {
				s.selectTab(s.panelClick(it.tab))
			}
		}
	case zAction:
		if z.arg < len(d.acts) {
			s.runDockAct(d.acts[z.arg].id)
		}
	case zEmpty:
		s.runDockAct(actID(z.arg))
	case zReg:
		s.editRegisterAt(z.arg)
	case zFlag:
		s.toggleFlag(uint8(z.arg))
	case zRow:
		s.dockRowClick(z)
	}
}
