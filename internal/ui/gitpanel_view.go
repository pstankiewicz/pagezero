package ui

import (
	"image"
	"image/color"
	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// gitRows is how many rows of list the panel shows.
const gitRows = 9

// gitNoteRows is how many rows the message line of the panel has.
const gitNoteRows = 2

// gitNoteMaxRows is how many rows a long note may take. The note wraps by
// measured width, so the next step it names stays visible.
const gitNoteMaxRows = 6

func (gp *gitPanel) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: &gp.tag},
		pointer.Filter{Target: &gp.tag, Kinds: pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{
		key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
		key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter, key.NameSpace, key.NameDeleteForward,
		key.NameDeleteBackward, key.NameEscape, key.NameTab, "O", "N", "R", "A", "U",
	} {
		fs = append(fs, key.Filter{Focus: &gp.tag, Name: n})
	}
	fs = append(fs, key.Filter{Focus: &gp.tag, Name: key.NameTab, Required: key.ModShift})
	return fs
}

// listLen and the selection of the tab shown.
func (gp *gitPanel) listLen() int {
	switch gp.tab {
	case gitTabBranches:
		return len(gp.branches)
	case gitTabHistory:
		return len(gp.commits)
	case gitTabTags:
		return len(gp.tags)
	case gitTabStash:
		return len(gp.stashes)
	case gitTabModules:
		return len(gp.mods)
	}
	return len(gp.rows)
}

func (gp *gitPanel) selp() (sel, top *int) {
	switch gp.tab {
	case gitTabBranches:
		return &gp.bsel, &gp.btop
	case gitTabHistory:
		return &gp.csel, &gp.ctop
	case gitTabTags:
		return &gp.tsel, &gp.ttop
	case gitTabStash:
		return &gp.ssel, &gp.stop
	case gitTabModules:
		return &gp.msel, &gp.mtop
	}
	return &gp.sel, &gp.top
}

// visibleRows is how many list rows the tab has room for.
// showDiverged says the Merge and Rebase banner is drawn: the branch is both
// ahead of and behind the remote (the header says so), or a pull was refused
// and the remote is still ahead of the branch.
func (gp *gitPanel) showDiverged() bool {
	st := gp.st
	if st == nil || st.Operation != "" || st.Behind == 0 {
		return false
	}
	return gp.diverged || st.Ahead > 0
}

// nlist is the number of list rows the panel has now.
func (gp *gitPanel) nlist() int {
	if gp.listRows <= 0 {
		return gitRows
	}
	return gp.listRows
}

func (gp *gitPanel) visibleRows() int {
	n := gp.nlist()
	if gp.tab != gitTabChanges {
		n -= 1 + gp.footExtra // the rows of buttons
		return max(n, 1)
	} else {
		if gp.st != nil && gp.st.Operation != "" {
			n -= 1 + gp.opExtra
		}
		if gp.showDiverged() {
			n--
		}
	}
	return n
}

func (gp *gitPanel) move(d int) {
	sel, top := gp.selp()
	n := gp.listLen()
	if n == 0 {
		return
	}
	*sel = min(max(*sel+d, 0), n-1)
	gp.reveal()
	_ = top
}

func (gp *gitPanel) reveal() {
	sel, top := gp.selp()
	vis := gp.visibleRows()
	if *sel < *top {
		*top = *sel
	}
	if *sel >= *top+vis {
		*top = *sel - vis + 1
	}
}

func (gp *gitPanel) scroll(d int) {
	_, top := gp.selp()
	*top = min(max(*top+d, 0), max(gp.listLen()-gp.visibleRows(), 0))
}

// The arg of a git zone that is a list row: a double click on it acts as
// Enter does (gitZoneRow), or opens the diff of the file entry (gitZoneFile).
const (
	gitZoneRow = 1 + iota
	gitZoneFile
)

// gitPress is a primary click at pos (panel coordinates).
func (s *state) gitPress(pos image.Point, now time.Time) {
	gp := &s.gp
	for i := len(gp.zones) - 1; i >= 0; i-- {
		if z := gp.zones[i]; pos.In(z.r) {
			z.act()
			s.gitRowClick(z, now)
			return
		}
	}
}

// gitRowClick counts a click on a list row; the second click of a double
// click acts on the row.
func (s *state) gitRowClick(z zone, now time.Time) {
	gp := &s.gp
	if z.arg != gitZoneRow && z.arg != gitZoneFile {
		return
	}
	if !gp.clicks.click(int(gp.tab)<<20|z.arg<<16|z.r.Min.Y, now) {
		return
	}
	if z.arg == gitZoneFile {
		s.gitOpenHistFile()
		return
	}
	if gp.tab == gitTabChanges && z.arg == gitZoneRow && gp.sel < len(gp.rows) && gp.rows[gp.sel].header {
		return // a section header stages all only by its button or Enter
	}
	s.gitActivate()
}

// handle takes in the input of the last frame.
func (s *state) gitHandle(gtx layout.Context) {
	gp := &s.gp
	for {
		ev, ok := gtx.Event(gp.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State == key.Press {
				s.gitKey(ev)
			}
		case pointer.Event:
			switch ev.Kind {
			case pointer.Move, pointer.Enter:
				gp.mouse, gp.mouseIn = ev.Position.Round(), true
			case pointer.Leave:
				gp.mouseIn = false
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: &gp.tag})
				if ev.Buttons == pointer.ButtonSecondary {
					s.gitRightClick(ev.Position.Round())
					continue
				}
				if ev.Buttons != pointer.ButtonPrimary {
					continue
				}
				s.gitPress(ev.Position.Round(), gtx.Now)
			case pointer.Scroll:
				if dx := int(ev.Scroll.X); gp.tab == gitTabHistory && (dx != 0 || ev.Modifiers.Contain(key.ModShift) && ev.Scroll.Y != 0) {
					if dx == 0 {
						dx = int(ev.Scroll.Y)
					}
					step := 4
					if dx < 0 {
						step = -4
					}
					if s.gitHistWheelX(ev.Position.Round().X, step) {
						break
					}
				}
				d := 0
				switch {
				case ev.Scroll.Y > 0:
					d = 3
				case ev.Scroll.Y < 0:
					d = -3
				}
				if d != 0 && !(gp.tab == gitTabHistory && s.gitHistWheel(ev.Position.Round().X, d)) {
					gp.scroll(d)
				}
			}
		}
	}
}

func (s *state) gitKey(ev key.Event) {
	gp := &s.gp
	vis := gp.visibleRows()
	switch ev.Name {
	case key.NameUpArrow:
		gp.move(-1)
		gp.skipHeader(-1)
	case key.NameDownArrow:
		gp.move(1)
		gp.skipHeader(1)
	case key.NamePageUp:
		gp.move(-vis)
	case key.NamePageDown:
		gp.move(vis)
	case key.NameHome:
		gp.move(-1 << 20)
		gp.skipHeader(1)
	case key.NameEnd:
		gp.move(1 << 20)
	case key.NameLeftArrow:
		gp.setTab(gitTab((int(gp.tab) + int(gitTabCount) - 1) % int(gitTabCount)))
	case key.NameRightArrow:
		gp.setTab(gitTab((int(gp.tab) + 1) % int(gitTabCount)))
	case key.NameEscape:
		s.focus = true
	case key.NameTab:
		if gp.tab == gitTabChanges {
			if ev.Modifiers.Contain(key.ModShift) {
				gp.amendFocus = true // the ring runs backwards: list, Amend, message box
			} else {
				gp.commitFocus = true
			}
		}
		if gp.tab != gitTabChanges {
			s.gitTabOutside(ev.Modifiers.Contain(key.ModShift))
		}
	case "R":
		gp.dirty = true
	case "N":
		switch gp.tab {
		case gitTabTags:
			s.gitNewTag()
		case gitTabStash:
			s.gitStashNew()
		default:
			s.gitNewBranch()
		}
	case key.NameReturn, key.NameEnter:
		s.gitActivate()
	case key.NameSpace:
		if gp.tab == gitTabChanges && gp.sel < len(gp.rows) {
			s.gitToggleStage(gp.rows[gp.sel])
		}
	case key.NameDeleteForward, key.NameDeleteBackward:
		switch gp.tab {
		case gitTabChanges:
			if gp.sel < len(gp.rows) {
				s.gitDiscard(gp.rows[gp.sel])
			}
		case gitTabBranches:
			if gp.bsel < len(gp.branches) {
				s.gitDeleteBranch(gp.branches[gp.bsel])
			}
		case gitTabTags:
			s.gitDeleteTag()
		case gitTabStash:
			s.gitStashOp("drop")
		}
	case "O":
		if gp.tab == gitTabChanges && gp.sel < len(gp.rows) {
			s.gitOpenFile(gp.rows[gp.sel])
		}
		if gp.tab == gitTabHistory {
			s.gitOpenHistFile()
		}
	case "A":
		if gp.tab == gitTabChanges {
			s.gitStageAll()
		}
	case "U":
		if gp.tab == gitTabChanges {
			s.gitUnstageAll()
		}
	}
}

// skipHeader moves off a group header in the direction d.
func (gp *gitPanel) skipHeader(d int) {
	if gp.tab != gitTabChanges {
		return
	}
	for gp.sel >= 0 && gp.sel < len(gp.rows) && gp.rows[gp.sel].header {
		next := gp.sel + d
		if next < 0 || next >= len(gp.rows) {
			if d < 0 && gp.sel+1 < len(gp.rows) {
				gp.sel++
			}
			break
		}
		gp.sel = next
	}
	gp.reveal()
}

func (gp *gitPanel) setTab(t gitTab) {
	if gp.tab != t {
		gp.tab = t
		gp.dirty = true
	}
}

// gitActivate is Enter: the diff of a file, switch to a branch, show a commit.
func (s *state) gitActivate() {
	gp := &s.gp
	switch gp.tab {
	case gitTabChanges:
		if gp.sel < len(gp.rows) {
			r := gp.rows[gp.sel]
			if r.header {
				s.gitToggleStage(r)
			} else {
				s.gitOpenDiff(r)
			}
		}
	case gitTabBranches:
		if gp.bsel < len(gp.branches) {
			s.gitSwitch(gp.branches[gp.bsel])
		}
	case gitTabHistory:
		if gp.csel < len(gp.commits) {
			s.gitShowCommit(gp.commits[gp.csel])
		}
	case gitTabTags:
		s.gitTagShow()
	case gitTabStash:
		s.gitStashShow()
	case gitTabModules:
		s.gitSubmodulesAsk()
	}
}

// ---- drawing ----

func gitCodeColour(code byte) color.NRGBA {
	switch code {
	case 'D', 'U':
		return tok().Error
	case 'A', '?':
		return tok().Symbol
	}
	return tok().Changed
}

// gitCodeIcon draws the status of a file as an icon in the colour of its
// letter, with a tooltip that names it ("Modified", "Untracked").
func (s *state) gitCodeIcon(gtx layout.Context, key string, x, y, rowH int, code byte) {
	gp := &s.gp
	ic, tip := icons.Pencil, s.tr.T("git_code_modified")
	switch code {
	case 'A':
		ic, tip = icons.Plus, s.tr.T("git_code_added")
	case 'D':
		ic, tip = icons.Minus, s.tr.T("git_code_deleted")
	case '?':
		ic, tip = icons.CircleHelp, s.tr.T("git_code_untracked")
	case 'U':
		ic, tip = icons.TriangleAlert, s.tr.T("git_code_conflict")
	case 'R':
		ic, tip = icons.ArrowRight, s.tr.T("git_code_renamed")
	case 'C':
		ic, tip = icons.Copy, s.tr.T("git_code_copied")
	}
	is := gtx.Dp(14)
	icons.Draw(gtx.Ops, ic, image.Rect(x, y+(rowH-is)/2, x+is, y+(rowH+is)/2), gitCodeColour(code))
	r := image.Rect(x, y, x+is+gtx.Dp(2), y+rowH)
	semOnly(gtx, r, sem{label: tip})
	if gp.tips == nil {
		gp.tips = map[string]*btnState{}
	}
	st := gp.tips[key]
	if st == nil {
		st = new(btnState)
		gp.tips[key] = st
	}
	in := gp.mouseIn && gp.mouse.In(r)
	if in && !st.hover {
		st.since = gtx.Now
	}
	st.hover = in
	s.hoverTip(gtx, st, r, tip, "", false)
}

// layoutGit draws the panel.
func (s *state) layoutGit(gtx layout.Context) layout.Dimensions {
	gp := &s.gp
	gp.rowH = gtx.Dp(20)
	rowH := gp.rowH
	if gp.focusReq {
		gp.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &gp.tag})
	}
	if gp.commitFocus && gp.state == gpsOK && gp.tab == gitTabChanges {
		gp.commitFocus = false
		gtx.Execute(key.FocusCmd{Tag: &gp.msg})
	}
	if gp.listFocus {
		gp.listFocus = false
		gtx.Execute(key.FocusCmd{Tag: &gp.tag})
	}
	if gp.amendFocus && gp.state == gpsOK && gp.tab == gitTabChanges {
		gp.amendFocus = false
		gtx.Execute(key.FocusCmd{Tag: &gp.amendTag})
	}
	s.gitHandle(gtx)
	s.gitContextMenu(gtx)
	s.gitRingKeys(gtx)
	// Ctrl/Cmd+Enter in the message box commits, with Shift it pushes too.
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &gp.msg, Name: key.NameReturn, Required: key.ModShortcut},
			key.Filter{Focus: &gp.msg, Name: key.NameEnter, Required: key.ModShortcut},
			key.Filter{Focus: &gp.msg, Name: key.NameReturn, Required: key.ModShortcut | key.ModShift},
			key.Filter{Focus: &gp.msg, Name: key.NameEnter, Required: key.ModShortcut | key.ModShift})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press && gp.state == gpsOK {
			s.gitCommitWith(ke.Modifiers.Contain(key.ModShift))
		}
	}
	gp.zones = gp.zones[:0]

	pad := gtx.Dp(8)
	sp := shellTextSp
	ok := gp.state == gpsOK
	busyName, busyNet := s.gitBusy()
	busy := busyName != ""
	width := gtx.Constraints.Max.X

	// What the header holds: the tabs, the operations and the branch line.
	var names []string
	if ok {
		names = []string{s.tr.T("git_tab_changes"), s.tr.T("git_tab_branches"), s.tr.T("git_tab_history"), s.tr.T("git_tab_tags"), s.tr.T("git_tab_stash"), s.tr.T("git_tab_modules")}
		if gp.st != nil && gp.st.Total() > 0 {
			names[0] = s.tr.TF("git_tab_changes_n", map[string]any{"N": gp.st.Total()})
		}
	}
	var btns []gitHeadBtn
	switch {
	case busy:
		if busyNet {
			btns = append(btns, gitHeadBtn{label: s.tr.T("btn_cancel"), on: true, act: s.gitCancel})
		}
	case ok:
		btns = append(btns,
			gitHeadBtn{label: s.tr.T("git_btn_refresh"), on: true, act: func() { gp.dirty = true }},
			gitHeadBtn{label: s.tr.T("git_btn_push"), on: true, act: s.gitPush, cmd: ide.CmdGitPush},
			gitHeadBtn{label: s.tr.T("git_btn_pull"), on: true, act: s.gitPull, cmd: ide.CmdGitPull},
			gitHeadBtn{label: s.tr.T("git_btn_fetch"), on: true, act: s.gitFetch, cmd: ide.CmdGitFetch})
	}
	total := 0
	for _, b := range btns {
		total += s.btnW(gtx, btnSpec{label: b.label, size: kit.Small}) + gtx.Dp(4)
	}
	closeW := gtx.Dp(26)
	// The tabs wrap into rows when they do not fit; the operations and the
	// branch line share the row of the tabs only when there is room for
	// them, else they get a row of their own (never drawn over one another).
	tabW := make([]int, len(names))
	tabsW := 0
	for i, n := range names {
		tabW[i] = s.textW(gtx, n, sp) + 2*gtx.Dp(8)
		tabsW += tabW[i] + gtx.Dp(2)
	}
	if !ok {
		tabsW = s.textW(gtx, s.tr.T("git_title"), sp) + pad
	}
	tabRowH := rowH + gtx.Dp(2)
	tabRow, tabRows := wrapRows(tabW, gtx.Dp(2), width-pad-closeW)
	if !ok {
		tabRows = 1
	}
	single := tabRows == 1 && pad+tabsW+total+closeW+gtx.Dp(120) <= width
	headH := tabRows * tabRowH
	if !single {
		headH += rowH
	}
	// A short column shrinks the list, never below four rows (the message
	// box needs them); the selected row stays in view.
	gp.footExtra = 0
	if ok && gp.tab != gitTabChanges {
		gp.footExtra = wrapExtra(s.gitFootWidths(gtx), gtx.Dp(4), width-pad)
	}
	gp.opExtra = 0
	if ok && gp.tab == gitTabChanges && gp.st != nil && gp.st.Operation != "" {
		// The banner of an operation in progress: its text takes a row of
		// its own above the buttons when it does not fit beside them.
		bw := s.btnW(gtx, btnSpec{label: s.tr.T("git_btn_continue"), size: kit.Small}) + s.btnW(gtx, btnSpec{label: s.tr.T("git_btn_abort"), size: kit.Small}) + gtx.Dp(4)
		msg := s.tr.TF("git_in_progress", map[string]any{"Op": gp.st.Operation})
		if s.textW(gtx, msg, sp) > width*58/100-2*pad-bw {
			gp.opExtra = len(s.wrapWords(gtx, msg, width*58/100-2*pad))
		}
	}
	gp.noteLines = gp.noteLines[:0]
	for _, para := range strings.Split(gp.note, "\n") {
		if w := s.wrapWords(gtx, para, width-2*pad); len(w) > 0 {
			gp.noteLines = append(gp.noteLines, w...)
		} else if para != "" {
			gp.noteLines = append(gp.noteLines, para)
		}
	}
	if n := len(gp.noteLines); n > gitNoteMaxRows {
		// Too long for the rows: keep the start and the end (the next step
		// is there), and mark the cut in the line between.
		keep := append([]string{}, gp.noteLines[:2]...)
		keep = append(keep, "...")
		gp.noteLines = append(keep, gp.noteLines[n-(gitNoteMaxRows-3):]...)
	}
	noteRows := min(max(len(gp.noteLines), gitNoteRows), gitNoteMaxRows)
	gp.noteRows = noteRows
	gp.listRows = min(max((gtx.Constraints.Max.Y-headH-noteRows*rowH)/rowH, 4+gp.footExtra+gp.opExtra), gitRows)
	gp.reveal()
	size := image.Pt(width, headH+gp.nlist()*rowH+noteRows*rowH)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	fill(gtx, image.Rect(0, 0, size.X, headH), tok().Chrome)
	panelSem(s.tr.T("a11y_panel_git"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &gp.tag)

	// gp.selRow is the selected row once it is drawn; text on it keeps AA
	// contrast against the selection fill.
	gp.selRow = image.Rectangle{}
	text := func(x, y, w int, txt string, c color.NRGBA) {
		gp.spy("text", image.Rect(x, y, x+min(w, s.textW(gtx, txt, sp)), y+rowH))
		if y >= gp.selRow.Min.Y && y < gp.selRow.Max.Y {
			c = tok().OnSelection(c)
		}
		s.drawText(gtx, image.Pt(x, y+s.vcenter(gtx, sp, rowH)), txt, sp, c, w)
	}
	// rowZone is a list row: a click selects it, a double click acts on it
	// as Enter does.
	rowZone := func(r image.Rectangle, act func()) {
		z := zoneOf(r, act)
		z.arg = gitZoneRow
		gp.zones = append(gp.zones, z)
	}
	zone := func(r image.Rectangle, act func()) { gp.zones = append(gp.zones, zoneOf(r, act)) }
	// button draws a button with its left edge at x and returns its right
	// edge.
	button := func(x, y int, label string, on bool, act func()) int {
		b := btnSpec{label: label, size: kit.Small, off: !on}
		w := s.btnW(gtx, b)
		r := image.Rect(x, y+gtx.Dp(1), x+w, y+rowH-gtx.Dp(1))
		if gp.drawAmend {
			// The Amend toggle is a stop of the keyboard ring.
			b.focused = gtx.Source.Focused(&gp.amendTag)
			func() {
				defer op.Offset(r.Min).Push(gtx.Ops).Pop()
				defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
				sem{label: label}.add(gtx.Ops)
				event.Op(gtx.Ops, &gp.amendTag)
			}()
		}
		gp.spy("button", r)
		s.paintBtn(gtx, r, b, gp.mouseIn && gp.mouse.In(r), false)
		if on {
			zone(r, act)
		}
		return r.Max.X + gtx.Dp(4)
	}

	x := pad
	if ok {
		for i, n := range names {
			t := gitTab(i)
			w := tabW[i]
			if i == 0 || tabRow[i] != tabRow[i-1] {
				x = pad
			}
			y := tabRow[i] * tabRowH
			r := image.Rect(x, y, x+w, y+tabRowH)
			gp.spy("tab", r)
			c := tok().TextSecondary
			switch {
			case t == gp.tab:
				fill(gtx, image.Rect(r.Min.X, r.Max.Y-gtx.Dp(2), r.Max.X, r.Max.Y), tok().Accent)
				c = tok().Text
			case gp.mouseIn && gp.mouse.In(r):
				c = tok().Text
			}
			text(x+gtx.Dp(8), y+1, w, n, c)
			zone(r, func() { gp.setTab(t); gp.reveal() })
			x += w + gtx.Dp(2)
		}
	} else {
		text(x, 1, size.X/3, s.tr.T("git_title"), tok().Text)
		x += s.textW(gtx, s.tr.T("git_title"), sp) + pad
	}
	// Right to left: close, then the operations.
	rx := size.X - closeW
	cr := image.Rect(rx+gtx.Dp(2), (tabRowH-gtx.Dp(20))/2, rx+gtx.Dp(22), (tabRowH-gtx.Dp(20))/2+gtx.Dp(20))
	s.paintBtn(gtx, cr, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small}, gp.mouseIn && gp.mouse.In(cr), false)
	zone(image.Rect(rx, 0, size.X, tabRowH), func() { gp.visible = false; s.focus = true })
	// The icon-only close button: a name for screen readers and a tooltip.
	closeName := s.tr.T("btn_close")
	semOnly(gtx, cr, sem{role: roleButton, label: closeName})
	if gp.tips == nil {
		gp.tips = map[string]*btnState{}
	}
	cst := gp.tips["\x00close"]
	if cst == nil {
		cst = new(btnState)
		gp.tips["\x00close"] = cst
	}
	if in := gp.mouseIn && gp.mouse.In(cr); in && !cst.hover {
		cst.since = gtx.Now
		cst.hover = true
	} else if !in {
		cst.hover = false
	}
	closeTip := func() { s.hoverTip(gtx, cst, cr, closeName, "", false) }
	ctlY := 0
	infoX := x
	if !single {
		// The operations and the branch line on a row below the tabs.
		ctlY = tabRows * tabRowH
		rx = size.X - pad
		infoX = 0
	}
	bx := rx - total
	type gitTip struct {
		st         *btnState
		r          image.Rectangle
		name, keys string
	}
	var tips []gitTip
	infoMax := bx - infoX - pad
	for i := len(btns) - 1; i >= 0; i-- {
		b := btns[i]
		if k := s.shortcut(b.cmd); b.cmd != "" && k != "" {
			// The key of the command, shown after the pointer rests on the
			// button (the panel hit-tests by hand, so it keeps its own state).
			w := s.btnW(gtx, btnSpec{label: b.label, size: kit.Small})
			r := image.Rect(bx, ctlY+gtx.Dp(1), bx+w, ctlY+rowH-gtx.Dp(1))
			if gp.tips == nil {
				gp.tips = map[string]*btnState{}
			}
			st := gp.tips[b.label]
			if st == nil {
				st = new(btnState)
				gp.tips[b.label] = st
			}
			in := gp.mouseIn && gp.mouse.In(r)
			if in && !st.hover {
				st.since = gtx.Now
			}
			st.hover = in
			tips = append(tips, gitTip{st, r, b.label, k})
		}
		bx = button(bx, ctlY, b.label, b.on, b.act)
	}
	for _, tp := range tips { // after every button, so none paints over a tip
		s.hoverTip(gtx, tp.st, tp.r, tp.name, tp.keys, false)
	}
	closeTip()
	if busy {
		text(infoX, ctlY+1, max(infoMax, 0), s.tr.TF("git_working", map[string]any{"Op": busyName}), tok().Accent)
	} else if ok && gp.st != nil {
		info := s.gitBranchInfo()
		iw := max(infoMax-pad, 0)
		text(infoX+pad, ctlY+1, iw, info, tok().Text)
		if s.textW(gtx, info, sp) > iw {
			// Cut with an ellipsis: the whole line in a tooltip and for a
			// screen reader.
			r := image.Rect(infoX+pad, ctlY, infoX+pad+iw, ctlY+rowH)
			semOnly(gtx, r, sem{label: info})
			if gp.tips == nil {
				gp.tips = map[string]*btnState{}
			}
			st := gp.tips["\x00branch"]
			if st == nil {
				st = new(btnState)
				gp.tips["\x00branch"] = st
			}
			in := gp.mouseIn && gp.mouse.In(r)
			if in && !st.hover {
				st.since = gtx.Now
			}
			st.hover = in
			s.hoverTip(gtx, st, r, info, "", false)
		}
	}

	top := headH
	if !ok {
		s.gitLayoutState(gtx, top, size.X, text, button)
	} else {
		switch gp.tab {
		case gitTabChanges:
			s.gitLayoutChanges(gtx, top, size.X, text, button, rowZone)
		case gitTabBranches:
			s.gitLayoutBranches(gtx, top, size.X, text, button, rowZone)
		case gitTabTags:
			s.gitLayoutTags(gtx, top, size.X, text, button, rowZone)
		case gitTabStash:
			s.gitLayoutStash(gtx, top, size.X, text, button, rowZone)
		case gitTabModules:
			s.gitLayoutModules(gtx, top, size.X, text, button, rowZone)
		default:
			s.gitLayoutHistory(gtx, top, size.X, text, button, rowZone)
		}
	}

	// The message line.
	ny := headH + gp.nlist()*rowH
	fill(gtx, image.Rect(0, ny, size.X, ny+1), tok().Border)
	c := tok().TextSecondary
	if gp.noteBad {
		c = tok().Error
	}
	for i, l := range gp.noteLines {
		if i >= gp.noteRows {
			break
		}
		text(pad, ny+i*rowH, size.X-2*pad, l, c)
	}
	return layout.Dimensions{Size: size}
}

type gitTextFn func(x, y, w int, txt string, c color.NRGBA)
type gitButtonFn func(x, y int, label string, on bool, act func()) int
type gitZoneFn func(r image.Rectangle, act func())

// gitBranchInfo is "main  ahead 1, behind 2  (origin/main)".
func (s *state) gitBranchInfo() string {
	st := s.gp.st
	var b strings.Builder
	switch {
	case st.Detached:
		b.WriteString(s.tr.T("git_detached"))
	case st.Initial && st.Branch != "":
		b.WriteString(s.tr.TF("git_branch_initial", map[string]any{"Name": st.Branch}))
	default:
		b.WriteString(st.Branch)
	}
	if st.Upstream != "" {
		b.WriteString("  " + s.tr.TF("git_upstream", map[string]any{"Name": st.Upstream}))
		if st.HasAB {
			b.WriteString("  " + s.tr.TF("git_ahead_behind", map[string]any{"Ahead": st.Ahead, "Behind": st.Behind}))
		}
	}
	if st.Operation != "" {
		b.WriteString("  [" + st.Operation + "]")
	}
	return b.String()
}

// gitLayoutState draws what the panel says when there is no repository to
// show.
func (s *state) gitLayoutState(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn) {
	gp := &s.gp
	pad := gtx.Dp(8)
	rowH := gp.rowH
	var msg string
	var btns [][2]any
	switch gp.state {
	case gpsNoFolder:
		msg = s.tr.T("git_state_no_folder")
		btns = append(btns, [2]any{s.tr.T("git_btn_clone"), s.gitClone})
	case gpsNoGit:
		msg = s.tr.T("git_state_no_git")
	case gpsUntrusted:
		msg = s.tr.TF("git_state_untrusted", map[string]any{"Dir": gp.root})
		btns = append(btns, [2]any{s.tr.T("git_btn_trust"), s.trustFolder})
		btns = append(btns, [2]any{s.tr.T("git_btn_clone"), s.gitClone})
	case gpsNotRepo:
		msg = s.tr.TF("git_state_not_repo", map[string]any{"Dir": gp.root})
		btns = append(btns, [2]any{s.tr.T("git_btn_init"), s.gitInit})
		btns = append(btns, [2]any{s.tr.T("git_btn_clone"), s.gitClone})
	case gpsError:
		msg = gp.errText
		btns = append(btns, [2]any{s.tr.T("git_btn_refresh"), func() { gp.dirty = true }})
	default:
		msg = s.tr.T("git_state_loading")
	}
	y := top + rowH/2
	for _, para := range strings.Split(msg, "\n") {
		for _, l := range s.wrapWords(gtx, para, w-2*pad) {
			text(pad, y, w-2*pad, l, tok().Text)
			y += rowH
		}
	}
	y += rowH / 2
	x := pad
	for _, b := range btns {
		x = button(x, y, b[0].(string), true, b[1].(func()))
	}
	if gp.state == gpsUntrusted {
		hy := y + rowH + rowH/2
		for _, l := range s.wrapWords(gtx, s.tr.T("git_state_untrusted_hint"), w-2*pad) {
			text(pad, hy, w-2*pad, l, tok().TextSecondary)
			hy += rowH
		}
	}
}

// gitLayoutChanges draws the list of changed files and the commit box.
func (s *state) gitLayoutChanges(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn, zone gitZoneFn) {
	gp := &s.gp
	rowH := gp.rowH
	pad := gtx.Dp(8)
	listW := w * 58 / 100
	y0 := top
	if st := gp.st; st != nil && st.Operation != "" {
		fill(gtx, image.Rect(0, y0, listW, y0+(1+gp.opExtra)*rowH), tok().Hover)
		msg := s.tr.TF("git_in_progress", map[string]any{"Op": st.Operation})
		cw := s.textW(gtx, s.tr.T("git_btn_continue"), shellTextSp) + 2*gtx.Dp(8)
		aw := s.textW(gtx, s.tr.T("git_btn_abort"), shellTextSp) + 2*gtx.Dp(8)
		by := y0 + gp.opExtra*rowH
		x := button(listW-gtx.Dp(8)-aw-cw-gtx.Dp(4), by, s.tr.T("git_btn_continue"), true, s.gitContinue)
		button(x, by, s.tr.T("git_btn_abort"), true, s.gitAbort)
		if gp.opExtra > 0 {
			for i, l := range s.wrapWords(gtx, msg, listW-2*pad) {
				text(pad, y0+i*rowH, max(listW-2*pad, 0), l, tok().Symbol)
			}
		} else {
			text(pad, y0, max(listW-pad-aw-cw-gtx.Dp(16), 0), msg, tok().Symbol)
		}
		y0 += (1 + gp.opExtra) * rowH
	}
	if gp.showDiverged() {
		fill(gtx, image.Rect(0, y0, listW, y0+rowH), tok().Hover)
		mw := s.textW(gtx, s.tr.T("git_btn_pull_merge"), shellTextSp) + 2*gtx.Dp(8)
		rw := s.textW(gtx, s.tr.T("git_btn_pull_rebase"), shellTextSp) + 2*gtx.Dp(8)
		x := button(listW-gtx.Dp(8)-mw-rw-gtx.Dp(4), y0, s.tr.T("git_btn_pull_merge"), true, s.gitPullMerge)
		button(x, y0, s.tr.T("git_btn_pull_rebase"), true, s.gitPullRebase)
		text(pad, y0, max(listW-pad-mw-rw-gtx.Dp(16), 0), s.tr.T("git_diverged_banner"), tok().Symbol)
		y0 += rowH
	}
	vis := gp.visibleRows()
	gp.top = min(max(gp.top, 0), max(len(gp.rows)-vis, 0))
	if len(gp.rows) == 0 {
		text(pad, y0, listW-pad, s.tr.T("git_clean"), tok().TextSecondary)
	}
	boxW := gtx.Dp(12)
	for i := 0; i < vis && gp.top+i < len(gp.rows); i++ {
		idx := gp.top + i
		r := gp.rows[idx]
		y := y0 + i*rowH
		row := image.Rect(0, y, listW, y+rowH)
		if idx == gp.sel {
			fill(gtx, row, tok().Selection)
			s.gp.selRow = row
		}
		if r.header {
			var name, act string
			switch r.group {
			case ggConflict:
				name, act = s.tr.T("git_group_conflict"), s.tr.T("git_btn_stage_all")
			case ggStaged:
				name, act = s.tr.T("git_group_staged"), s.tr.T("git_btn_unstage_all")
			case ggUnstaged:
				name, act = s.tr.T("git_group_unstaged"), s.tr.T("git_btn_stage_all")
			default:
				name, act = s.tr.T("git_group_untracked"), s.tr.T("git_btn_stage_all")
			}
			text(pad, y, listW/2, name+" ("+itoa(r.count)+")", tok().Accent)
			s.gitCutTip(gtx, "\x00cgroup"+itoa(i), pad, y, listW/2, name+" ("+itoa(r.count)+")")
			aw := s.textW(gtx, act, shellTextSp) + 2*gtx.Dp(8)
			grp := r.group
			ax := listW - aw - gtx.Dp(6)
			button(ax, y, act, true, func() {
				gp.sel = idx
				if grp == ggStaged {
					s.gitUnstageAll()
				} else {
					s.gitStageAll()
				}
			})
			zone(row, func() { gp.sel = idx })
			continue
		}
		// The box stages or unstages; the rest of the row selects.
		bx := image.Rect(pad, y+(rowH-boxW)/2, pad+boxW, y+(rowH+boxW)/2)
		outline(gtx, bx, tok().TextSecondary)
		if r.group == ggStaged {
			fill(gtx, bx.Inset(gtx.Dp(3)), tok().Accent)
		}
		zone(row, func() { gp.sel = idx })
		rr := r
		gp.zones = append(gp.zones, zoneOf(image.Rect(0, y, pad+boxW+gtx.Dp(4), y+rowH), func() { gp.sel = idx; s.gitToggleStage(rr) }))
		cx := pad + boxW + gtx.Dp(8)
		s.gitCodeIcon(gtx, "\x00ccode"+itoa(i), cx, y, rowH, r.e.Code)
		name := r.e.Path
		if r.e.Orig != "" {
			name = r.e.Orig + " -> " + r.e.Path
		}
		text(cx+gtx.Dp(18), y, listW-cx-gtx.Dp(22), name, tok().Text)
		s.gitCutTip(gtx, "\x00cfile"+itoa(i), cx+gtx.Dp(18), y, listW-cx-gtx.Dp(22), name)
	}
	if st := gp.st; st != nil && st.Truncated {
		text(pad, y0+(vis-1)*rowH, listW-pad, s.tr.T("git_truncated"), tok().Error)
	}

	// The commit box at the right.
	fill(gtx, image.Rect(listW, top, listW+1, top+gp.nlist()*rowH), tok().Border)
	bx := listW + pad
	bw := w - bx - pad
	text(bx, top, bw, s.tr.T("git_message_label"), tok().TextSecondary)
	canCommit := gp.st != nil
	commitLabel := s.tr.T("git_btn_commit")
	if s.gitCommitAll() {
		commitLabel = s.tr.T("git_btn_commit_all")
	}
	amendLabel := s.tr.T("git_amend_off")
	if gp.amend {
		amendLabel = s.tr.T("git_amend_on")
	}
	items := []gitFootBtn{
		{commitLabel, canCommit, s.gitCommit},
		{s.tr.T("git_btn_commit_push"), canCommit, s.gitCommitPush},
		{amendLabel, true, s.gitToggleAmend},
	}
	// The buttons wrap into more rows below the message box when the pane
	// is narrow.
	widths := make([]int, len(items))
	for i, it := range items {
		widths[i] = s.btnW(gtx, btnSpec{label: it.label, size: kit.Small})
	}
	brow, nrows := wrapRows(widths, gtx.Dp(4), bw)
	nrows = min(nrows, max(gp.nlist()-3, 1))
	er := image.Rect(bx, top+rowH, bx+bw, top+(gp.nlist()-nrows)*rowH-gtx.Dp(2))
	fill(gtx, er, tok().Raised)
	func() {
		defer op.Offset(er.Min.Add(image.Pt(gtx.Dp(4), gtx.Dp(4)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(er.Size().Sub(image.Pt(gtx.Dp(8), gtx.Dp(8))))
		gp.msg.SemanticLabel = s.tr.T("git_message_hint")
		m := material.Editor(s.th, &gp.msg, s.tr.T("git_message_hint"))
		m.TextSize = unit.Sp(13)
		m.Color = tok().Text
		m.Layout(g)
	}()
	x := bx
	for i, it := range items {
		if i > 0 && brow[i] != brow[i-1] {
			x = bx
		}
		gp.drawAmend = i == len(items)-1
		x = button(x, top+(gp.nlist()-nrows+min(brow[i], nrows-1))*rowH, it.label, it.on, it.act)
		gp.drawAmend = false
	}
}

// gitLayoutBranches draws the branches.
func (s *state) gitLayoutBranches(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn, zone gitZoneFn) {
	gp := &s.gp
	rowH, pad := gp.rowH, gtx.Dp(8)
	vis := gp.visibleRows()
	gp.btop = min(max(gp.btop, 0), max(len(gp.branches)-vis, 0))
	if len(gp.branches) == 0 {
		msg := s.tr.T("git_no_branches")
		if !gp.branchesRead {
			msg = s.tr.T("git_branches_loading")
		}
		text(pad, top, w-2*pad, msg, tok().TextSecondary)
	}
	for i := 0; i < vis && gp.btop+i < len(gp.branches); i++ {
		idx := gp.btop + i
		b := gp.branches[idx]
		y := top + i*rowH
		row := image.Rect(0, y, w, y+rowH)
		if idx == gp.bsel {
			fill(gtx, row, tok().Selection)
			s.gp.selRow = row
		}
		zone(row, func() { gp.bsel = idx })
		mark := " "
		if b.Current {
			mark = "*"
		}
		c := tok().Text
		if b.Remote {
			c = tok().TextSecondary
		}
		text(pad, y, gtx.Dp(14), mark, tok().Accent)
		text(pad+gtx.Dp(16), y, w/4, b.Name, c)
		s.gitCutTip(gtx, "\x00bname"+itoa(i), pad+gtx.Dp(16), y, w/4, b.Name)
		info := b.Hash + "  " + b.Subject
		if b.Upstream != "" {
			info = b.Upstream
			if b.Track != "" {
				info += " (" + b.Track + ")"
			}
			info += "  " + b.Hash + "  " + b.Subject
		}
		text(pad+gtx.Dp(16)+w/4, y, w-w/4-gtx.Dp(24)-pad, info, tok().TextSecondary)
		s.gitCutTip(gtx, "\x00binfo"+itoa(i), pad+gtx.Dp(16)+w/4, y, w-w/4-gtx.Dp(24)-pad, info)
	}
	by := top + vis*rowH
	fill(gtx, image.Rect(0, by, w, by+1), tok().Border)
	s.gitFootButtons(gtx, by, w, button)
}

// gitCanDeleteBranch says the selected branch may be deleted: it is a local
// branch and not the one checked out.
func (s *state) gitCanDeleteBranch() bool {
	gp := &s.gp
	if gp.bsel < 0 || gp.bsel >= len(gp.branches) {
		return false
	}
	b := gp.branches[gp.bsel]
	return !b.Remote && !b.Current
}

// gitDiffColour colours a line of a diff by its first character.
func gitDiffColour(l string) color.NRGBA {
	switch {
	case strings.HasPrefix(l, "+++ "), strings.HasPrefix(l, "--- "), strings.HasPrefix(l, "diff "):
		return tok().TextSecondary
	case strings.HasPrefix(l, "@@"):
		return tok().Accent
	case strings.HasPrefix(l, "+"):
		return tok().Symbol
	case strings.HasPrefix(l, "-"):
		return tok().Error
	}
	return tok().Text
}

// gitLayoutHistory draws the commits of the branch.
func (s *state) gitLayoutHistory(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn, zone gitZoneFn) {
	gp := &s.gp
	rowH, pad := gp.rowH, gtx.Dp(8)
	vis := gp.visibleRows()
	gp.ctop = min(max(gp.ctop, 0), max(len(gp.commits)-vis, 0))
	if len(gp.commits) == 0 {
		text(pad, top, w-2*pad, s.tr.T("git_no_commits"), tok().TextSecondary)
	}
	s.gitWantDetail()
	listW := w * 34 / 100
	filesW := w * 22 / 100
	hd := &gp.hd
	hd.filesX, hd.diffX = listW+1, listW+filesW+2
	hashW := gtx.Dp(64)
	tipped := false
	for i := 0; i < vis && gp.ctop+i < len(gp.commits); i++ {
		idx := gp.ctop + i
		cm := gp.commits[idx]
		y := top + i*rowH
		row := image.Rect(0, y, listW, y+rowH)
		if idx == gp.csel {
			fill(gtx, row, tok().Selection)
			s.gp.selRow = row
		}
		zone(row, func() { gp.csel = idx })
		x := pad
		text(x, y, hashW, cm.Short(), tok().Symbol)
		x += hashW + gtx.Dp(6)
		subj := cm.Subject
		if cm.Refs != "" {
			subj = "(" + cm.Refs + ") " + subj
		}
		text(x, y, listW-x-pad, subj, tok().Text)
		if sw := listW - x - pad; sw > 0 && s.textW(gtx, subj, shellTextSp) > sw {
			// Cut with an ellipsis: the whole line in a tooltip and for a
			// screen reader.
			r := image.Rect(x, y, x+sw, y+rowH)
			semOnly(gtx, r, sem{label: subj})
			if gp.mouseIn && gp.mouse.In(r) {
				if gp.tips == nil {
					gp.tips = map[string]*btnState{}
				}
				st := gp.tips["\x00commit"]
				if st == nil {
					st = new(btnState)
					gp.tips["\x00commit"] = st
				}
				if !st.hover {
					st.since = gtx.Now
				}
				st.hover = true
				s.hoverTip(gtx, st, r, subj, "", false)
				tipped = true
			}
		}
	}
	if !tipped {
		if st := gp.tips["\x00commit"]; st != nil {
			st.hover = false
		}
	}
	for _, x := range []int{listW, listW + filesW + 1} {
		fill(gtx, image.Rect(x, top, x+1, top+vis*rowH), tok().Border)
	}
	if hd.d == nil {
		msg := hd.err
		if msg == "" && len(gp.commits) > 0 {
			msg = s.tr.T("git_hist_loading")
		}
		text(hd.filesX+pad, top, w-hd.filesX-2*pad, msg, tok().TextSecondary)
	} else {
		fx := hd.filesX
		hd.ftop = min(max(hd.ftop, 0), max(hd.entries()-vis, 0))
		for i := 0; i < vis && hd.ftop+i < hd.entries(); i++ {
			idx := hd.ftop + i
			y := top + i*rowH
			row := image.Rect(fx, y, fx+filesW, y+rowH)
			if idx == hd.sel {
				fill(gtx, row, tok().Selection)
				s.gp.selRow = row
			}
			fz := zoneOf(row, func() { hd.selectEntry(idx, vis) })
			fz.arg = gitZoneFile
			gp.zones = append(gp.zones, fz)
			if idx == 0 {
				text(fx+pad, y, filesW-2*pad, s.tr.T("git_hist_message"), tok().Text)
				continue
			}
			f := hd.d.Files[idx-1]
			s.gitCodeIcon(gtx, "\x00hcode"+itoa(i), fx+pad/2, y, rowH, f.Status)
			text(fx+pad/2+gtx.Dp(14), y, filesW-pad-gtx.Dp(14), f.Path, tok().Text)
			s.gitCutTip(gtx, "\x00hfile"+itoa(i), fx+pad/2+gtx.Dp(14), y, filesW-pad-gtx.Dp(14), f.Path)
		}
		lines := hd.lines()
		hd.dtop = min(max(hd.dtop, 0), max(len(lines)-vis, 0))
		dx := hd.diffX
		// Sideways: not past the end of the longest visible line.
		longest := 0
		for i := 0; i < vis && hd.dtop+i < len(lines); i++ {
			longest = max(longest, utf8.RuneCountInString(lines[hd.dtop+i]))
		}
		hd.dleft = min(hd.dleft, max(longest-1, 0))
		for i := 0; i < vis && hd.dtop+i < len(lines); i++ {
			l := lines[hd.dtop+i]
			// The monospace font, as in the editor's diff tab: the UI font
			// draws "--" and "-0,0" like long dashes.
			gp.spy("text", image.Rect(dx+pad/2, top+i*rowH, w-pad, top+(i+1)*rowH))
			s.monoText(gtx, image.Pt(dx+pad/2, top+i*rowH+s.vcenter(gtx, shellTextSp, rowH)), diffCut(l, hd.dleft), shellTextSp, gitDiffColour(l), w-dx-pad)
		}
		if len(lines) == 0 {
			text(dx+pad/2, top, w-dx-pad, s.tr.T("git_diff_empty"), tok().TextSecondary)
		}
	}
	by := top + vis*rowH
	fill(gtx, image.Rect(0, by, w, by+1), tok().Border)
	x, ly := s.gitFootButtons(gtx, by, w, button)
	if gp.histRef != "" {
		text(x+pad, ly, max(w-x-2*pad, 0), s.tr.TF("git_hist_of", map[string]any{"Name": gp.histRef}), tok().Symbol)
	}
}

func zoneOf(r image.Rectangle, act func()) zone { return zone{r: r, act: act} }

// gitCutTip gives a cell of a list that the panel cut with an ellipsis (txt
// does not fit w) its whole text: for a screen reader and, while the pointer
// rests on it, in a tooltip. key names the column and row, so each cell keeps
// its own tooltip state (at most the visible rows of a few columns).
func (s *state) gitCutTip(gtx layout.Context, key string, x, y, w int, txt string) {
	gp := &s.gp
	if w <= 0 || s.textW(gtx, txt, shellTextSp) <= w {
		return
	}
	r := image.Rect(x, y, x+w, y+gp.rowH)
	semOnly(gtx, r, sem{label: txt})
	if gp.tips == nil {
		gp.tips = map[string]*btnState{}
	}
	st := gp.tips[key]
	if st == nil {
		st = new(btnState)
		gp.tips[key] = st
	}
	in := gp.mouseIn && gp.mouse.In(r)
	if in && !st.hover {
		st.since = gtx.Now
	}
	st.hover = in
	s.hoverTip(gtx, st, r, txt, "", false)
}

// itoa avoids importing strconv for one number.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [20]byte
	i := len(d)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		d[i] = '-'
	}
	return string(d[i:])
}

// gitLayoutTags draws the tags.
func (s *state) gitLayoutTags(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn, zone gitZoneFn) {
	gp := &s.gp
	rowH, pad := gp.rowH, gtx.Dp(8)
	vis := gp.visibleRows()
	gp.ttop = min(max(gp.ttop, 0), max(len(gp.tags)-vis, 0))
	if len(gp.tags) == 0 {
		text(pad, top, w-2*pad, s.tr.T("git_no_tags"), tok().TextSecondary)
	}
	for i := 0; i < vis && gp.ttop+i < len(gp.tags); i++ {
		idx := gp.ttop + i
		tg := gp.tags[idx]
		y := top + i*rowH
		row := image.Rect(0, y, w, y+rowH)
		if idx == gp.tsel {
			fill(gtx, row, tok().Selection)
			s.gp.selRow = row
		}
		zone(row, func() { gp.tsel = idx })
		kind := s.tr.T("git_tag_light")
		if tg.Annotated {
			kind = s.tr.T("git_tag_annotated_short")
		}
		text(pad, y, w/4, tg.Name, tok().Text)
		s.gitCutTip(gtx, "\x00tname"+itoa(i), pad, y, w/4, tg.Name)
		text(pad+w/4, y, gtx.Dp(90), kind, tok().TextSecondary)
		text(pad+w/4+gtx.Dp(96), y, gtx.Dp(70), tg.Hash, tok().Symbol)
		text(pad+w/4+gtx.Dp(172), y, w-w/4-gtx.Dp(180)-pad, tg.Subject, tok().Text)
		s.gitCutTip(gtx, "\x00tsubj"+itoa(i), pad+w/4+gtx.Dp(172), y, w-w/4-gtx.Dp(180)-pad, tg.Subject)
	}
	by := top + vis*rowH
	fill(gtx, image.Rect(0, by, w, by+1), tok().Border)
	s.gitFootButtons(gtx, by, w, button)
}

// gitLayoutStash draws the stash.
func (s *state) gitLayoutStash(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn, zone gitZoneFn) {
	gp := &s.gp
	rowH, pad := gp.rowH, gtx.Dp(8)
	vis := gp.visibleRows()
	gp.stop = min(max(gp.stop, 0), max(len(gp.stashes)-vis, 0))
	if len(gp.stashes) == 0 {
		text(pad, top, w-2*pad, s.tr.T("git_no_stashes"), tok().TextSecondary)
	}
	for i := 0; i < vis && gp.stop+i < len(gp.stashes); i++ {
		idx := gp.stop + i
		st := gp.stashes[idx]
		y := top + i*rowH
		row := image.Rect(0, y, w, y+rowH)
		if idx == gp.ssel {
			fill(gtx, row, tok().Selection)
			s.gp.selRow = row
		}
		zone(row, func() { gp.ssel = idx })
		text(pad, y, gtx.Dp(80), "stash@{"+itoa(st.Index)+"}", tok().Symbol)
		text(pad+gtx.Dp(86), y, w-gtx.Dp(94)-pad, st.Message, tok().Text)
		s.gitCutTip(gtx, "\x00smsg"+itoa(i), pad+gtx.Dp(86), y, w-gtx.Dp(94)-pad, st.Message)
	}
	by := top + vis*rowH
	fill(gtx, image.Rect(0, by, w, by+1), tok().Border)
	s.gitFootButtons(gtx, by, w, button)
}

// gitLayoutModules draws the submodules.
func (s *state) gitLayoutModules(gtx layout.Context, top, w int, text gitTextFn, button gitButtonFn, zone gitZoneFn) {
	gp := &s.gp
	rowH, pad := gp.rowH, gtx.Dp(8)
	vis := gp.visibleRows()
	gp.mtop = min(max(gp.mtop, 0), max(len(gp.mods)-vis, 0))
	if len(gp.mods) == 0 {
		text(pad, top, w-2*pad, s.tr.T("git_no_modules"), tok().TextSecondary)
	}
	for i := 0; i < vis && gp.mtop+i < len(gp.mods); i++ {
		idx := gp.mtop + i
		m := gp.mods[idx]
		y := top + i*rowH
		row := image.Rect(0, y, w, y+rowH)
		if idx == gp.msel {
			fill(gtx, row, tok().Selection)
			s.gp.selRow = row
		}
		zone(row, func() { gp.msel = idx })
		state, col := s.tr.T("git_mod_ok"), tok().TextSecondary
		switch m.State {
		case "uninit":
			state, col = s.tr.T("git_mod_uninit"), tok().Symbol
		case "modified":
			state, col = s.tr.T("git_mod_modified"), tok().Symbol
		case "conflict":
			state, col = s.tr.T("git_mod_conflict"), tok().Symbol
		}
		text(pad, y, w/3, m.Path, tok().Text)
		s.gitCutTip(gtx, "\x00mpath"+itoa(i), pad, y, w/3, m.Path)
		text(pad+w/3, y, gtx.Dp(120), state, col)
		text(pad+w/3+gtx.Dp(126), y, gtx.Dp(100), m.Hash[:min(len(m.Hash), 8)], tok().Symbol)
		text(pad+w/3+gtx.Dp(232), y, w-w/3-gtx.Dp(240)-pad, m.Desc, tok().TextSecondary)
		s.gitCutTip(gtx, "\x00mdesc"+itoa(i), pad+w/3+gtx.Dp(232), y, w-w/3-gtx.Dp(240)-pad, m.Desc)
	}
	by := top + vis*rowH
	fill(gtx, image.Rect(0, by, w, by+1), tok().Border)
	s.gitFootButtons(gtx, by, w, button)
}

// gitHeadBtn is an operation button of the header.
type gitHeadBtn struct {
	label string
	on    bool
	act   func()
	cmd   ide.Command // the command whose key the tooltip shows, if any
}

// gitFootBtn is a button of the row under a list.
type gitFootBtn struct {
	label string
	on    bool
	act   func()
}

// wrapRows puts items of the given widths, gap apart, into rows no wider
// than avail (an item wider than that gets a row of its own). It returns
// each item's row and the number of rows (at least 1).
func wrapRows(widths []int, gap, avail int) ([]int, int) {
	rows := make([]int, len(widths))
	row, x := 0, 0
	for i, w := range widths {
		if x > 0 && x+w > avail {
			row++
			x = 0
		}
		rows[i] = row
		x += w + gap
	}
	return rows, row + 1
}

// wrapExtra is how many rows beyond the first the items need.
func wrapExtra(widths []int, gap, avail int) int {
	_, n := wrapRows(widths, gap, avail)
	return n - 1
}

// gitFootItems are the buttons under the list of the current tab (every tab
// but the changes, whose buttons sit under the message box).
func (s *state) gitFootItems() []gitFootBtn {
	gp := &s.gp
	switch gp.tab {
	case gitTabBranches:
		has := gp.bsel < len(gp.branches)
		other := has && !gp.branches[min(gp.bsel, max(len(gp.branches)-1, 0))].Current
		return []gitFootBtn{
			{s.tr.T("git_btn_switch"), other, func() { s.gitActivate() }},
			{s.tr.T("git_btn_new_branch"), true, s.gitNewBranch},
			{s.tr.T("git_btn_branch_from_short"), has, func() { s.gitBranchFromSelected() }},
			{s.tr.T("git_btn_rename_branch"), has && !gp.branches[gp.bsel].Remote, func() { s.gitRenameSelected() }},
			{s.tr.T("git_btn_merge"), other, s.gitMergeSelected},
			{s.tr.T("git_btn_rebase"), other, s.gitRebaseSelected},
			{s.tr.T("git_btn_history_of"), has, s.gitHistoryOf},
			{s.tr.T("git_btn_delete_branch"), s.gitCanDeleteBranch(), func() {
				if gp.bsel < len(gp.branches) {
					s.gitDeleteBranch(gp.branches[gp.bsel])
				}
			}},
		}
	case gitTabTags:
		return []gitFootBtn{
			{s.tr.T("git_btn_new_tag"), true, s.gitNewTag},
			{s.tr.T("git_btn_checkout_tag"), gp.tsel < len(gp.tags), s.gitCheckoutSelectedTag},
			{s.tr.T("git_btn_branch_from_short"), gp.tsel < len(gp.tags), s.gitBranchFromSelectedTag},
			{s.tr.T("git_btn_delete_tag"), len(gp.tags) > 0, s.gitDeleteTag},
			{s.tr.T("git_btn_push_tags"), true, s.gitPushTags},
		}
	case gitTabStash:
		has := len(gp.stashes) > 0
		return []gitFootBtn{
			{s.tr.T("git_btn_stash_quick"), true, s.gitStashQuick},
			{s.tr.T("git_btn_stash_new"), true, s.gitStashNew},
			{s.tr.T("git_btn_stash_apply"), has, func() { s.gitStashOp("apply") }},
			{s.tr.T("git_btn_stash_pop"), has, func() { s.gitStashOp("pop") }},
			{s.tr.T("git_btn_drop_stash"), has, func() { s.gitStashOp("drop") }},
		}
	case gitTabModules:
		return []gitFootBtn{
			{s.tr.T("git_btn_mod_update"), true, func() { s.gitSubmodules(false) }},
			{s.tr.T("git_btn_mod_update_all"), true, func() { s.gitSubmodules(true) }},
			{s.tr.T("git_btn_mod_add"), true, s.gitSubmoduleAdd},
			{s.tr.T("git_btn_mod_remove"), len(gp.mods) > 0, s.gitSubmoduleRemove},
		}
	case gitTabHistory:
		has := len(gp.commits) > 0
		items := []gitFootBtn{
			{s.tr.T("git_btn_show_commit"), has, s.gitActivate},
			{s.tr.T("git_btn_open_file_diff"), len(gp.hd.lines()) > 0, s.gitOpenHistFile},
			{s.tr.T("git_btn_more"), gp.moreCommits, s.gitMoreCommits},
			{s.tr.T("git_btn_pick"), has && gp.histRef != "", func() { s.gitPickSelected(false) }},
			{s.tr.T("git_btn_revert"), has && gp.histRef == "", func() { s.gitPickSelected(true) }},
		}
		if gp.histRef != "" {
			items = append(items, gitFootBtn{s.tr.T("git_btn_hist_current"), true, func() { s.gitSetHistoryRef("") }})
		}
		return items
	}
	return nil
}

func (s *state) gitFootWidths(gtx layout.Context) []int {
	items := s.gitFootItems()
	w := make([]int, len(items))
	for i, it := range items {
		w[i] = s.btnW(gtx, btnSpec{label: it.label, size: kit.Small})
	}
	return w
}

// gitFootButtons draws the buttons under the list, wrapped into rows from
// by down. It returns the right edge of the last one and the y of its row.
func (s *state) gitFootButtons(gtx layout.Context, by, w int, button gitButtonFn) (int, int) {
	pad := gtx.Dp(8)
	items := s.gitFootItems()
	widths := s.gitFootWidths(gtx)
	rows, _ := wrapRows(widths, gtx.Dp(4), w-pad)
	x, y := pad, by
	for i, it := range items {
		if i > 0 && rows[i] != rows[i-1] {
			x = pad
		}
		y = by + rows[i]*s.gp.rowH
		x = button(x, y, it.label, it.on, it.act)
	}
	return x, y
}

// spy reports a drawn rectangle to a test.
func (gp *gitPanel) spy(kind string, r image.Rectangle) {
	if gitRectSpy != nil {
		gitRectSpy(kind, r)
	}
}

// gitRectSpy, when set (tests only), sees the rectangle of every tab,
// button and text the panel draws.
var gitRectSpy func(kind string, r image.Rectangle)

// wrapWords breaks txt at spaces into lines no wider than w (a word wider
// than that stays whole on a line of its own).
func (s *state) wrapWords(gtx layout.Context, txt string, w int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(txt) {
		try := word
		if cur != "" {
			try = cur + " " + word
		}
		if cur != "" && s.textW(gtx, try, shellTextSp) > w {
			lines = append(lines, cur)
			cur = word
			continue
		}
		cur = try
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// gitRightClick selects the list row under the pointer and asks for its
// menu; elsewhere a right click does nothing.
func (s *state) gitRightClick(pos image.Point) {
	gp := &s.gp
	switch gp.tab {
	case gitTabChanges, gitTabBranches, gitTabTags, gitTabStash:
	default:
		return
	}
	for i := len(gp.zones) - 1; i >= 0; i-- {
		if z := gp.zones[i]; pos.In(z.r) {
			if z.arg != gitZoneRow {
				return
			}
			z.act()
			gp.clicks.reset()
			if gp.menuRowOK() {
				gp.menuReq, gp.menuAt = true, pos
			}
			return
		}
	}
}

// menuRowOK says the selected row of the tab shown has a context menu.
func (gp *gitPanel) menuRowOK() bool {
	switch gp.tab {
	case gitTabChanges:
		return gp.sel >= 0 && gp.sel < len(gp.rows) && !gp.rows[gp.sel].header
	case gitTabBranches:
		return gp.bsel >= 0 && gp.bsel < len(gp.branches)
	case gitTabTags:
		return gp.tsel >= 0 && gp.tsel < len(gp.tags)
	case gitTabStash:
		return gp.ssel >= 0 && gp.ssel < len(gp.stashes)
	}
	return false
}

// gitKeyMenu is the context menu key (Shift+F10) of the list: the menu of the
// selected row, just under it.
func (s *state) gitKeyMenu() {
	gp := &s.gp
	if !gp.menuRowOK() || gp.selRow.Empty() {
		return
	}
	gp.menuReq, gp.menuAt = true, image.Pt(gp.selRow.Min.X+2*gp.rowH, gp.selRow.Max.Y)
}

// gitContextMenu opens the menu of the row a right click or the menu key
// asked for: the actions the row has as keys and buttons.
func (s *state) gitContextMenu(gtx layout.Context) {
	gp := &s.gp
	if !gp.menuReq {
		return
	}
	gp.menuReq = false
	if !gp.menuRowOK() {
		return
	}
	var items []menuItem
	switch gp.tab {
	case gitTabChanges:
		items = s.gitRowMenu(gp.rows[gp.sel])
	case gitTabBranches:
		items = s.gitBranchMenu(gp.branches[gp.bsel])
	case gitTabTags:
		items = s.gitTagMenu(gp.tags[gp.tsel])
	case gitTabStash:
		items = s.gitStashMenu(gp.stashes[gp.ssel])
	}
	s.openContext(items, s.stackAt(gp.yOff, gp.menuAt))
	gtx.Execute(op.InvalidateCmd{})
}

// gitRowMenu lists what a Changes row can do.
func (s *state) gitRowMenu(r gitRow) []menuItem {
	stage := s.tr.T("git_ctx_stage")
	if r.group == ggStaged {
		stage = s.tr.T("git_ctx_unstage")
	}
	items := []menuItem{
		{label: stage, act: func() { s.gitToggleStage(r) }},
		{label: s.tr.T("git_ctx_diff"), act: func() { s.gitOpenDiff(r) }},
		{label: s.tr.T("git_ctx_open"), act: func() { s.gitOpenFile(r) }},
	}
	if r.group == ggUnstaged || r.group == ggUntracked {
		items = append(items, menuItem{label: s.tr.T("git_ctx_discard"), act: func() { s.gitDiscard(r) }})
	}
	return items
}
