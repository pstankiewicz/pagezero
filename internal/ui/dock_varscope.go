package ui

import (
	"image"

	"pagezero/internal/ui/kit"

	"gioui.org/layout"
)

// The Variables panel of the CPU group has one tab and a switch for its
// scope: Locals, Globals or All. Inside, the three scopes stay what they
// were, three views with their own scroll and selection, so the dock's tab
// is one of tabLocals, tabVars and tabVariables (All) and the tab strip
// shows them as one entry. The panel remembers the scope for the session.

// varScopes are the parts of the switch, left to right.
var varScopes = [3]dockTab{tabLocals, tabVars, tabVariables}

// isVarTab says a tab is a scope of the Variables panel.
func isVarTab(t dockTab) bool { return t == tabLocals || t == tabVars || t == tabVariables }

// varScopeTab is the scope the Variables panel shows when it is opened
// without one: the last one used, or All.
func (s *state) varScopeTab() dockTab {
	if isVarTab(s.varScope) {
		return s.varScope
	}
	return tabVariables
}

// panelOn says the tab strip's entry for p is the one shown.
func (s *state) panelOn(p dockTab) bool {
	return s.dbg != nil && s.panelKey(s.dbg.tab) == p
}

// panelKey is the strip entry of a tab: the scopes share the Variables one.
func (s *state) panelKey(t dockTab) dockTab {
	if isVarTab(t) {
		return tabVariables
	}
	return t
}

// panelClick is the tab a click on the strip entry p shows.
func (s *state) panelClick(p dockTab) dockTab {
	if p == tabVariables {
		return s.varScopeTab()
	}
	return p
}

// cycleVarScope moves the switch by dir (-1 or 1) and says it did.
func (s *state) cycleVarScope(dir int) {
	for i, t := range varScopes {
		if t == s.dbg.tab {
			if j := i + dir; j >= 0 && j < len(varScopes) {
				s.selectTab(varScopes[j])
			}
			return
		}
	}
}

// varScopeLabels are the translated parts of the switch.
func (s *state) varScopeLabels() [3]string {
	return [3]string{s.tr.T("dbg_tab_locals"), s.tr.T("dbg_tab_vars"), s.tr.T("dbg_vscope_all")}
}

// varScopePartW is the width of one part of the switch.
func (s *state) varScopePartW(gtx layout.Context) int {
	w := 0
	for _, l := range s.varScopeLabels() {
		w = max(w, s.textW(gtx, l, dockChromeSp))
	}
	return w + gtx.Dp(16)
}

// varScopeW is the width of the whole switch.
func (s *state) varScopeW(gtx layout.Context) int { return 3 * s.varScopePartW(gtx) }

// layoutVarScope draws the switch in r and makes its parts clickable.
func (s *state) layoutVarScope(pp *dockPainter, r image.Rectangle) {
	gtx, d := pp.gtx, s.dbg
	labels := s.varScopeLabels()
	var parts [3]image.Rectangle
	var looks [3]kit.Segment
	n := len(parts)
	for i := range parts {
		p := image.Rect(r.Min.X+r.Dx()*i/n, r.Min.Y, r.Min.X+r.Dx()*(i+1)/n, r.Max.Y)
		parts[i] = p
		looks[i] = kit.Segment{Selected: varScopes[i] == d.tab, Hover: d.mouse.In(p)}
	}
	fgs := kit.PaintSegments(gtx.Ops, gtx, r, parts[:], looks[:], nil)
	for i, l := range labels {
		p := parts[i]
		tw := s.textW(gtx, l, dockChromeSp)
		s.drawText(gtx, image.Pt(p.Min.X+(p.Dx()-tw)/2, p.Min.Y+s.vcenter(gtx, dockChromeSp, p.Dy())), l, dockChromeSp, fgs[i], p.Dx())
		pp.zoneK(p, zVarScope, i, sem{role: roleButton, label: l, selected: looks[i].Selected})
	}
}

// regsMinCols is how many glyph widths a dock needs for the registers column
// next to a panel; a narrower dock has the Registers panel instead.
const regsMinCols = 88

// regsNarrow says the dock is too narrow for the registers column, so the
// Registers panel is on the strip.
func (s *state) regsNarrow() bool {
	d := s.dbg
	return d != nil && d.dockW > 0 && d.dockW < regsMinCols*d.cw
}

// showRegisters is the Registers command: the registers are a column of
// the CPU, Memory and Chips panels, so it shows the column where there is
// one (bringing it back when collapsed), and the Registers panel where the
// dock is too narrow for it.
func (s *state) showRegisters() {
	d := s.dbg
	if s.regsNarrow() {
		s.selectTab(tabRegs)
		return
	}
	if !s.regsFit(d.dockW) {
		s.selectGroup(grpCPU)
	}
	if s.regsHidden() {
		s.toggleRegsColumn()
	}
	s.touch()
}
