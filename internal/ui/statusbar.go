package ui

import (
	"gioui.org/unit"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/editor/vim"
	"pagezero/internal/fsutil"
	"pagezero/internal/gitrepo"
	"pagezero/internal/ide"
	"pagezero/internal/lsp"
	"pagezero/internal/ui/icons"
)

// The status bar has three parts. At the left the state of the build or
// the session, with an icon (ready, building with a spinner that turns only
// while the work runs, built and how long it took, the build failed, the
// program runs, the debugger stopped, a game test is recorded) and the
// problem counts, which open the Problems panel. In the middle the latest
// message, unless the left part already says it. At the right the caret's
// line and column, the line endings, the language, the memory the last
// build fills and the Git branch, which opens the Git panel. A part that
// does something lights up under the pointer; every part with a tooltip
// names what it is and the key of its command. During a debug session the
// bar takes the theme's StatusDebug colour. Parts at the right are left out,
// least important first, when the window is narrow.

const statusBarDp = 24

// memRange is the memory a built PRG fills.
type memRange struct {
	lo, hi uint16
	n      int
	ok     bool
}

// statusUI is the status bar's state.
type statusUI struct {
	segs map[string]*btnState
	// rects are the parts drawn in the last frame by ID, in window
	// coordinates (tests).
	rects map[string]image.Rectangle
	// hover shows the tooltip of a part at once (tests).
	hover string
	// ctlMsg is the message poll made of the controller's status last: the
	// middle leaves it out where the left part says the same.
	ctlMsg string
	// noResult says the controller's last build is from another project.
	noResult bool
	mem      memRange
	// branch is the Git branch of branchDir's repository ("" for none);
	// branchDirty asks to read it again (a new folder, the window got the
	// focus, the Git panel changed something).
	branch, branchDir string
	branchDirty       bool
	gitSt             *gitrepo.Status
	sessSeen          bool
}

func (u *statusUI) stateFor(id string) *btnState {
	if u.segs == nil {
		u.segs = map[string]*btnState{}
	}
	st := u.segs[id]
	if st == nil {
		st = new(btnState)
		u.segs[id] = st
	}
	return st
}

// statusPoll takes in a new controller status.
func (s *state) statusPoll(st ide.Status) {
	s.sbar.ctlMsg = s.status
	if run := s.ctl.SessionRunning(); run != s.sbar.sessSeen {
		s.sbar.sessSeen = run
		s.hwInvalidate() // the settings file may have been edited
	}
	switch st.Kind {
	case ide.KindBuilt, ide.KindBuildFailed:
		s.sbar.mem = memOf(st.Result)
		s.sbar.noResult = false
	}
}

// memOf is the memory a build's PRG fills (its load address and the bytes
// after the two of the address); none for other outputs.
func memOf(r *pzbuild.Result) memRange {
	if r == nil || !r.OK || !strings.EqualFold(filepath.Ext(r.Output), ".prg") || r.Size <= 2 {
		return memRange{}
	}
	n := r.Size - 2
	hi := min(int(r.LoadAddress)+n-1, 0xFFFF)
	return memRange{lo: r.LoadAddress, hi: uint16(hi), n: n, ok: true}
}

// sbSeg is a part of the status bar.
type sbSeg struct {
	id      string
	icon    icons.Icon
	iconCol color.NRGBA
	spin    bool // the icon turns (work under way)
	text    string
	// icon2 and text2 follow text (the warnings after the errors).
	icon2    icons.Icon
	icon2Col color.NRGBA
	text2    string
	tip      string // the tooltip's name ("" for none)
	keys     string
	act      func()
	keep     int  // parts at the right with a lower keep go first
	short    bool // drawn without its text (a narrow window)
}

// durationText is a build time: milliseconds below a second, else seconds
// with one decimal in the language's notation.
func (s *state) durationText(d time.Duration) string {
	if d < time.Second {
		return strconv.FormatInt(max(d.Milliseconds(), 0), 10) + " ms"
	}
	t := strconv.FormatFloat(d.Seconds(), 'f', 1, 64)
	if s.langIs("pl") {
		t = strings.Replace(t, ".", ",", 1)
	}
	return t + " s"
}

// stateSeg is the left part: the state of the build or the session.
func (s *state) stateSeg() sbSeg {
	st := s.ctl.Status()
	g := sbSeg{id: "state", tip: s.sbar.ctlMsg}
	emu := emulatorName(s.machineProfile())
	switch {
	case s.gt.rec != nil:
		g.icon, g.iconCol, g.text = icons.CircleDot, tok().Error, s.tr.T("sb_recording")
		g.tip, g.keys = s.cmdTitle(ide.CmdGameTestStop), s.shortcut(ide.CmdGameTestStop)
	case s.dbgStatus.Active:
		g.icon, g.iconCol, g.text = icons.Bug, tok().Hue.Orange, s.debugBarState()
		if g.text == "" {
			g.text = s.tr.T("dbgbar_state_running")
		}
	case st.Busy:
		g.icon, g.iconCol, g.spin = icons.LoaderCircle, tok().Accent, true
		switch st.Kind {
		case ide.KindBuilding:
			g.text = s.tr.TF("sb_building", map[string]any{"Name": st.Target})
		case ide.KindLaunching:
			g.text = s.tr.TF("sb_starting", map[string]any{"Emulator": emu})
		default:
			g.text = s.tr.T("sb_working")
		}
		g.tip, g.keys = s.cmdTitle(ide.CmdStop), s.shortcut(ide.CmdStop)
	case st.Running || s.ctl.SessionRunning():
		g.icon, g.iconCol, g.text = icons.Play, tok().OK, s.tr.TF("sb_running", map[string]any{"Emulator": emu})
		g.tip, g.keys = s.cmdTitle(ide.CmdStop), s.shortcut(ide.CmdStop)
	case st.Kind == ide.KindCrashed:
		g.icon, g.iconCol, g.text = icons.CircleX, tok().Error, s.tr.TF("sb_emu_failed", map[string]any{"Emulator": emu})
	case st.Kind == ide.KindError:
		g.icon, g.iconCol, g.text = icons.CircleAlert, tok().Error, s.tr.T("sb_build_error")
	case st.Result != nil && !s.sbar.noResult && !st.Result.OK:
		g.icon, g.iconCol, g.text = icons.CircleX, tok().Error, s.tr.T("sb_build_failed")
		g.act = s.openProblems
		g.tip, g.keys = s.cmdTitle(ide.CmdToggleProblems), s.shortcut(ide.CmdToggleProblems)
	case st.Result != nil && !s.sbar.noResult:
		g.icon, g.iconCol, g.text = icons.CircleCheck, tok().OK, s.tr.TF("sb_built", map[string]any{"Time": s.durationText(st.Result.Duration)})
		if g.tip == "" {
			g.tip, g.keys = s.cmdTitle(ide.CmdBuild), s.shortcut(ide.CmdBuild)
		}
	case s.ws.Project == nil:
		g.icon, g.iconCol, g.text = icons.Circle, tok().TextSecondary, s.tr.T("sb_no_project")
	default:
		g.icon, g.iconCol, g.text = icons.Circle, tok().TextSecondary, s.tr.T("sb_ready")
		g.tip, g.keys = s.cmdTitle(ide.CmdBuild), s.shortcut(ide.CmdBuild)
	}
	return g
}

// problemsSeg is the problem counts, when there are problems or a build
// of the project has run; ok is false when there is none.
func (s *state) problemsSeg() (sbSeg, bool) {
	st := s.ctl.Status()
	if s.probs.Len() == 0 && (st.Result == nil || s.sbar.noResult) {
		return sbSeg{}, false
	}
	e, w := s.probs.Errors, s.probs.Warnings
	g := sbSeg{id: "problems", icon: icons.CircleX, iconCol: tok().TextSecondary, text: strconv.Itoa(e),
		icon2: icons.TriangleAlert, icon2Col: tok().TextSecondary, text2: strconv.Itoa(w),
		tip:  s.tr.TF("sb_problems_tip", map[string]any{"Errors": e, "Warnings": w}),
		keys: s.shortcut(ide.CmdToggleProblems), act: s.openProblems}
	if e > 0 {
		g.iconCol = tok().Error
	}
	if w > 0 {
		g.icon2Col = tok().Warning
	}
	return g, true
}

// openProblems shows the Problems panel and gives it the keyboard.
func (s *state) openProblems() {
	s.panel.auto = false
	if !s.panel.visible {
		s.toggleProblems()
		return
	}
	s.panel.focusReq = true
}

// openGitPanel shows the Git panel.
func (s *state) openGitPanel() {
	if !s.gp.visible {
		s.toggleGit()
	}
}

// rightSegs are the parts at the right, left to right.
func (s *state) rightSegs() (segs []sbSeg, vm *vim.Machine, msg string) {
	msg = s.status
	text := func(id, t string, keep int) sbSeg { return sbSeg{id: id, text: t, keep: keep} }
	if t := s.disk.cur; t != nil {
		segs = append(segs, text("kind", t.kindLabel(), 5))
		switch {
		case !t.writable():
			segs = append(segs, text("ro", s.tr.T("status_read_only"), 6))
		case t.modified():
			segs = append(segs, text("modified", s.tr.T("status_modified"), 6))
		}
	} else if t := s.curGfx(); t != nil && s.gfx.imp == nil {
		// The editor's own message (why an edit was refused) wins.
		if m := s.curView().Status(); m != "" {
			msg = m
		} else if m := t.ed.Status(); m != "" {
			msg = m
		}
		for i, g := range s.gfxStatus(t) {
			segs = append(segs, text("gfx"+strconv.Itoa(i), g, 5))
		}
	} else {
		line, col := s.ed.Caret()
		if vm = s.ed.Vim(); vm != nil {
			segs = append(segs, text("vim", s.vimModeText(vm), 8))
		}
		if n := s.ed.CaretCount(); n > 1 {
			// Several carets: say how many; a click goes back to one.
			msg := s.tr.TF("status_carets", map[string]any{"N": n})
			if plCount(n) == 2 {
				msg = s.tr.TF("status_carets_many", map[string]any{"N": n})
			}
			c := text("carets", msg, 7)
			c.tip, c.keys = s.tr.T("sb_carets_tip"), s.shortcut(ide.CmdEditCollapseCarets)
			c.act = func() { s.disp.Do(ide.CmdEditCollapseCarets) }
			segs = append(segs, c)
		}
		pos := text("pos", s.tr.TF("status_position", map[string]any{"Line": line + 1, "Col": col + 1}), 9)
		pos.tip, pos.keys, pos.act = s.cmdTitle(ide.CmdGoLine), s.shortcut(ide.CmdGoLine), func() { s.disp.Do(ide.CmdGoLine) }
		eol := text("eol", s.doc.Buf.EOL().String(), 3)
		eol.tip = s.tr.T("sb_eol_tip")
		name := s.doc.Lang.Name
		if name == "" {
			name = s.tr.T("lang_plain_text")
		}
		lang := text("lang", name, 5)
		lang.tip = s.tr.T("sb_lang_tip")
		segs = append(segs, pos, eol, lang)
		if n := s.conflictCount(); n > 0 {
			c := text("conflicts", s.tr.TF("status_conflicts", map[string]any{"N": n}), 6)
			c.tip, c.keys = s.tr.T("sb_conflicts_tip"), s.shortcut(ide.CmdGitNextConflict)
			c.act = func() { s.disp.Do(ide.CmdGitNextConflict) }
			segs = append(segs, c)
		}
		if s.doc.Buf.Modified() {
			segs = append(segs, text("modified", s.tr.T("status_modified"), 6))
		}
		if t := s.lspStatusText(); t != "" {
			g := text("lsp", t, 2)
			if s.lsp.stat.State == lsp.StateFailed {
				g.tip, g.keys, g.act = s.tr.T("lsp_restart_tip"), s.shortcut(ide.CmdLSPRestart), func() { s.disp.Do(ide.CmdLSPRestart) }
			}
			segs = append(segs, g)
		}
		if s.docTrusted(s.cur) {
			segs = append(segs, text("trust", s.tr.T("status_trust_badge"), 1))
		}
	}
	if m := s.sbar.mem; m.ok && s.ws.Project != nil {
		g := sbSeg{id: "mem", text: s.tr.TF("sb_mem", map[string]any{"Lo": hex4(m.lo), "Hi": hex4(m.hi), "N": m.n}), keep: 4,
			tip: s.tr.T("sb_mem_tip"), keys: s.shortcut(ide.CmdToggleMemMap), act: func() { s.disp.Do(ide.CmdToggleMemMap) }}
		segs = append(segs, g)
	}
	if g, ok := s.autoApplySeg(); ok {
		segs = append(segs, g)
	}
	if b := s.sbar.branch; b != "" {
		segs = append(segs, sbSeg{id: "branch", icon: icons.GitBranch, iconCol: tok().TextSecondary, text: b, keep: 7,
			tip: s.tr.T("sb_branch_tip"), keys: s.shortcut(ide.CmdGitToggle), act: s.openGitPanel})
	}
	if g, ok := s.macroSeg(); ok {
		segs = append([]sbSeg{g}, segs...)
	}
	return segs, vm, msg
}

// emuKeysHint is msg, or, when msg is empty and the C64 screen has the
// keyboard, the line that says how to get out (the panel says it too, but a
// first-time user may not look there). A real message always wins.
func (s *state) emuKeysHint(msg string) string {
	if msg != "" || !s.emu.visible {
		return msg
	}
	if t := s.emuStateText(); t == s.tr.T("emu_has_keys") {
		return t
	}
	return msg
}

// msgCovered says the left part already shows what a message says: the
// message the controller's state gave, for a build, a start, a plain run,
// a running debug session, or a build whose memory the right part shows.
func (s *state) msgCovered(msg string) bool {
	if msg == "" || msg != s.sbar.ctlMsg {
		return false
	}
	st := s.ctl.Status()
	switch st.Kind {
	case ide.KindBuilding, ide.KindLaunching, ide.KindBuildFailed:
		return true
	case ide.KindRunning:
		if st.Debug.Active {
			return st.Debug.State == debugger.Running && !st.Debug.Measure.Running
		}
		return !st.X16Debug && !st.MEGA65Onboarding
	case ide.KindStopped:
		// The left part says "Ready" once nothing runs.
		return !s.dbgStatus.Active && !st.Busy
	case ide.KindBuilt:
		r := st.Result
		return s.sbar.mem.ok && r != nil && r.PackedFrom == 0 && !r.Skipped
	}
	return false
}

// toastSays reports a visible toast whose text is the message: the middle
// leaves it out.
func (s *state) toastSays(msg string) bool {
	if msg == "" {
		return false
	}
	u := &s.toasts
	for i := len(u.list) - 1; i >= max(len(u.list)-toastMaxShown, 0); i-- {
		if u.list[i].text == msg {
			return true
		}
	}
	return false
}

// segW is a part's width.
func (s *state) segW(gtx layout.Context, g sbSeg) int {
	pad, ic, gap := gtx.Dp(7), gtx.Dp(13), gtx.Dp(4)
	w := 2 * pad
	if g.icon != icons.None {
		w += ic
		if g.text != "" && !g.short {
			w += gap
		}
	}
	if !g.short {
		w += s.textW(gtx, g.text, shellTextSp)
	}
	if g.icon2 != icons.None {
		w += gtx.Dp(8) + ic + gap + s.textW(gtx, g.text2, shellTextSp)
	}
	return w
}

// statusBar draws the bar at org (window coordinates).
func (s *state) statusBar(gtx layout.Context, org image.Point) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(statusBarDp))
	fill(gtx, image.Rectangle{Max: size}, s.statusFill())
	fill(gtx, image.Rect(0, 0, size.X, 1), tok().Border)
	u := &s.sbar
	if u.rects == nil {
		u.rects = map[string]image.Rectangle{}
	}
	clear(u.rects)
	s.branchFrame()

	left := []sbSeg{s.stateSeg()}
	if g, ok := s.problemsSeg(); ok {
		left = append(left, g)
	}
	if ts := s.tasks(); len(ts) > 0 {
		if g, ok := s.taskSeg(ts); ok {
			left = append(left, g)
		}
	}
	right, vm, msg := s.rightSegs()
	if s.msgCovered(msg) || s.toastSays(msg) {
		msg = ""
	}
	msg = s.emuKeysHint(msg)
	msg = strings.ReplaceAll(msg, "\n", " ")

	width := size.X
	if lw := s.xtMissingLink(gtx, size); lw > 0 {
		width -= lw
	}
	semOnly(gtx, image.Rectangle{Max: size}, sem{label: s.tr.T("a11y_status"), desc: strings.TrimSpace(left[0].text + "   " + msg)})

	// Fit: the middle keeps at least minMid; parts at the right go, least
	// important first, then the state loses its text.
	minMid := gtx.Dp(80)
	total := func() int {
		n := 0
		for _, g := range left {
			n += s.segW(gtx, g)
		}
		for _, g := range right {
			n += s.segW(gtx, g)
		}
		return n
	}
	for total()+minMid > width && len(right) > 0 {
		low := 0
		for i, g := range right {
			if g.keep < right[low].keep {
				low = i
			}
		}
		right = append(right[:low], right[low+1:]...)
	}
	if total()+minMid > width {
		left[0].short = true
	}

	x := 0
	for _, g := range left {
		w := s.segW(gtx, g)
		s.drawSeg(gtx, org, g, image.Rect(x, 0, x+w, size.Y))
		x += w
	}
	rx := width
	for i := len(right) - 1; i >= 0; i-- {
		w := s.segW(gtx, right[i])
		rx -= w
		s.drawSeg(gtx, org, right[i], image.Rect(rx, 0, rx+w, size.Y))
	}
	// The middle: the message, or the Vim command line.
	mid := image.Rect(x+gtx.Dp(6), 0, max(rx-gtx.Dp(6), x+gtx.Dp(6)), size.Y)
	if mid.Dx() > 0 {
		func() {
			defer op.Offset(mid.Min).Push(gtx.Ops).Pop()
			defer clip.Rect{Max: mid.Size()}.Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(mid.Size())
			if vm != nil {
				y := s.vcenter(g, shellTextSp, mid.Dy())
				stack := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
				_, ok := s.vimStatusLeft(g, vm)
				stack.Pop()
				if ok {
					return
				}
			}
			s.drawText(g, image.Pt(0, s.vcenter(g, shellTextSp, mid.Dy())), msg, shellTextSp, tok().Text, mid.Dx())
		}()
		if vm == nil {
			s.cutTip(gtx, s.sbar.stateFor("msg"), mid, msg, shellTextSp)
		}
	}
	return layout.Dimensions{Size: size}
}

// statusFill is the bar's colour: StatusDebug in a debug session.
func (s *state) statusFill() color.NRGBA {
	if s.dbgStatus.Active {
		return tok().StatusDebug
	}
	return tok().Chrome
}

// drawSeg draws a part at r and handles its pointer.
func (s *state) drawSeg(gtx layout.Context, org image.Point, g sbSeg, r image.Rectangle) {
	u := &s.sbar
	u.rects[g.id] = r.Add(org)
	if g.tip != "" || g.act != nil {
		st := u.stateFor(g.id)
		if u.hover == g.id && !st.hover {
			st.hover, st.since = true, gtx.Now.Add(-tipDelay)
		}
		label := g.tip
		if label == "" {
			label = g.text
		}
		if s.pressArea(gtx, st, r, g.act == nil, sem{role: roleButton, label: label, desc: strings.TrimSpace(g.text + " " + g.text2), disabled: g.act == nil}) {
			g.act()
		}
		if g.act != nil && st.hover {
			fill(gtx, r, tok().Hover)
		}
		if g.tip != "" {
			s.hoverTip(gtx, st, r, g.tip, g.keys, true)
		}
	}
	pad, ic, gap := gtx.Dp(7), gtx.Dp(13), gtx.Dp(4)
	x := r.Min.X + pad
	cy := r.Dy() / 2
	if g.icon != icons.None {
		box := image.Rect(x, cy-ic/2, x+ic, cy-ic/2+ic)
		col := g.iconCol
		if col.A == 0 {
			col = tok().TextSecondary
		}
		if g.spin {
			s.spinIcon(gtx, g.icon, box, col)
		} else {
			icons.Draw(gtx.Ops, g.icon, box, col)
		}
		x += ic
		if g.text != "" && !g.short {
			x += gap
		}
	}
	ty := s.vcenter(gtx, shellTextSp, r.Dy())
	if !g.short {
		x += s.drawText(gtx, image.Pt(x, ty), g.text, shellTextSp, tok().Text, 0)
	}
	if g.icon2 != icons.None {
		x += gtx.Dp(8)
		icons.Draw(gtx.Ops, g.icon2, image.Rect(x, cy-ic/2, x+ic, cy-ic/2+ic), g.icon2Col)
		x += ic + gap
		s.drawText(gtx, image.Pt(x, ty), g.text2, shellTextSp, tok().Text, 0)
	}
}

// spinIcon draws an icon turned by the time of the frame and asks for the
// next frame: only while work runs, so an idle window draws nothing.
func (s *state) spinIcon(gtx layout.Context, ic icons.Icon, box image.Rectangle, col color.NRGBA) {
	a := float32(gtx.Now.UnixMilli()%1000) / 1000 * 2 * math.Pi
	c := f32.Pt(float32(box.Min.X+box.Max.X)/2, float32(box.Min.Y+box.Max.Y)/2)
	st := op.Affine(f32.Affine2D{}.Rotate(c, a)).Push(gtx.Ops)
	icons.Draw(gtx.Ops, ic, box, col)
	st.Pop()
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(spinFrame)})
}

// spinFrame is the time between the frames of a turning icon.
var spinFrame = 66 * time.Millisecond

// ---- the Git branch ----

// branchFrame reads the branch again when it is due: the folder changed,
// the window got the focus or the Git panel has a new status. It reads two
// small files and runs no program, so it works in untrusted folders too.
func (s *state) branchFrame() {
	u := &s.sbar
	dir := s.exp.rootPath()
	if dir == "" && s.doc != nil && s.doc.Path != "" {
		dir = filepath.Dir(s.doc.Path)
	}
	if dir != u.branchDir {
		u.branchDir, u.branchDirty = dir, true
	}
	if s.gp.st != u.gitSt {
		u.gitSt, u.branchDirty = s.gp.st, true
	}
	if !u.branchDirty {
		return
	}
	u.branchDirty = false
	u.branch = readBranch(dir)
}

// readBranch finds the Git repository that holds dir (dir or a folder
// above it) and returns the branch its HEAD names, the first seven digits
// of the commit when HEAD is detached, or "" when there is none or the
// files cannot be read. A ".git" file (a worktree or a submodule) names
// the repository's folder.
func readBranch(dir string) string {
	if dir == "" {
		return ""
	}
	d := filepath.Clean(dir)
	for i := 0; i < 64; i++ {
		p := filepath.Join(d, ".git")
		if fi, err := os.Stat(p); err == nil {
			gitDir := p
			if !fi.IsDir() {
				line := firstLineOf(readSmall(p, 1024))
				g, ok := strings.CutPrefix(line, "gitdir:")
				if !ok {
					return ""
				}
				g = strings.TrimSpace(g)
				if g == "" {
					return ""
				}
				if !filepath.IsAbs(g) {
					g = filepath.Join(d, g)
				}
				gitDir = g
			}
			return parseHead(readSmall(filepath.Join(gitDir, "HEAD"), 512))
		}
		up := filepath.Dir(d)
		if up == d {
			break
		}
		d = up
	}
	return ""
}

// readSmall reads at most n bytes of a file; nil on an error.
func readSmall(path string, n int64) []byte {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, n))
	if err != nil {
		return nil
	}
	return b
}

func firstLineOf(b []byte) string {
	s := string(b)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// parseHead reads a HEAD file: "ref: refs/heads/<branch>" or a commit.
// A name that is too long, not UTF-8 or has control characters is refused.
func parseHead(b []byte) string {
	line := firstLineOf(b)
	if name, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
		if name == "" || len(name) > 100 || !utf8.ValidString(name) {
			return ""
		}
		for _, r := range name {
			if unicode.IsControl(r) || unicode.IsSpace(r) {
				return ""
			}
		}
		return name
	}
	if len(line) >= 40 {
		for _, c := range line[:40] {
			if !strings.ContainsRune("0123456789abcdef", c) {
				return ""
			}
		}
		return line[:7]
	}
	return ""
}

// cutTip shows the full text txt in a tooltip while the pointer rests on r,
// when the text is wider than r and so ends with an ellipsis.
func (s *state) cutTip(gtx layout.Context, st *btnState, r image.Rectangle, txt string, size unit.Sp) {
	if txt == "" || s.textW(gtx, txt, size) <= r.Dx() {
		st.hover = false
		return
	}
	if s.sbar.hover == "msg" && !st.hover {
		st.hover, st.since = true, gtx.Now.Add(-tipDelay)
	}
	s.pressArea(gtx, st, r, true, sem{role: roleButton, label: txt})
	s.hoverTip(gtx, st, r, txt, "", true)
}
