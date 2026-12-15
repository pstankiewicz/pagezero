package ui

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The start screen fills the editor area while nothing is open: no folder
// and only the empty Untitled document. It offers the five ways to begin
// and the recent folders. It draws only when the screen changes (the
// buttons ask for frames while the pointer is over them, like all buttons),
// has no timer, and is gone as soon as a folder or a file opens.

const (
	startMaxRecent = 5
	startActions   = 5
	startWidthDp   = 420
	startTitleSp   = unit.Sp(26)
)

// startUI is what the start screen keeps between frames.
type startUI struct {
	tag      hit
	btns     [startActions + startMaxRecent]btnState
	sel      int  // the row the keyboard is on
	focusReq bool // take the keyboard on the next frames
	tries    int
	shown    bool // was drawn in the last frame
	// typing is set by typed text and cleared by an arrow, Enter or a
	// click: while it is set Space is part of the typing and does not run
	// the selected action.
	typing bool
}

// startScreenOn reports whether the start screen replaces the editor: no
// folder is open and nothing else is.
func (s *state) startScreenOn() bool {
	return s.startScreenFits()
}

// startScreenFits is the test behind startScreenOn.
func (s *state) startScreenFits() bool {
	return s.exp.rootPath() == "" && s.isPristine() && s.fgroup().cur() != nil &&
		s.fgroup().cur().od != nil && s.fgroup().cur().od.doc.Path == ""
}

// startRecent is the recent folders the screen lists.
func (s *state) startRecent() []string {
	r := s.sess.RecentFolders
	if len(r) > startMaxRecent {
		r = r[:startMaxRecent]
	}
	return r
}

// startRun runs row i: one of the five actions, then a recent folder.
func (s *state) startRun(i int) {
	recent := s.startRecent()
	switch {
	case i == 0:
		s.runCommand(ide.CmdFileNewProject)
	case i == 1:
		s.runCommand(ide.CmdFileOpenFolder)
	case i == 2:
		s.runCommand(ide.CmdFileOpen)
	case i == 3:
		s.runCommand(ide.CmdHelpExamples)
	case i == 4:
		s.runCommand(ide.CmdHelpTutorials)
	case i-startActions < len(recent):
		s.openFolderPath(recent[i-startActions])
	}
}

// layoutStart draws the start screen over the editor area.
func (s *state) layoutStart(gtx layout.Context) {
	st := &s.start
	size := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	recent := s.startRecent()
	rows := startActions + len(recent)
	st.sel = min(max(st.sel, 0), rows-1)

	// The router knows the tag only after the frame that registered its
	// filters, so the request is repeated for a few frames until it holds.
	if st.focusReq {
		if gtx.Source.Focused(&st.tag) || st.tries >= 3 {
			st.focusReq, st.tries = false, 0
		} else {
			st.tries++
			gtx.Execute(key.FocusCmd{Tag: &st.tag})
		}
	}
	fs := []event.Filter{key.FocusFilter{Target: &st.tag}, key.Filter{Focus: &st.tag}}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: &st.tag, Name: n})
	}
	focused := gtx.Source.Focused(&st.tag)
	run := -1
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		if ee, ok := ev.(key.EditEvent); ok {
			// Typing does not turn the screen into an Untitled editor: the
			// screen is left by an action (its buttons, New File, Open); a
			// hint says so instead of the typing vanishing.
			if t := strings.TrimSpace(ee.Text); t != "" {
				st.typing = true
			}
			s.notify(notice{kind: toastInfo, key: "start_typed", text: s.tr.TF("start_typed_hint",
				map[string]any{"NewFile": s.keymap.Shortcut(ide.CmdFileNew)})})
			continue
		}
		ke, isKey := ev.(key.Event)
		if !isKey || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameUpArrow:
			st.sel, st.typing = (st.sel+rows-1)%rows, false
		case key.NameDownArrow:
			st.sel, st.typing = (st.sel+1)%rows, false
		case key.NameSpace:
			if !st.typing {
				run = st.sel
			}
		case key.NameReturn, key.NameEnter:
			st.typing = false
			run = st.sel
		}
	}

	// The whole screen is the keyboard's area; a click on it takes the focus.
	for _, pe := range areaS(gtx, &st.tag, image.Rectangle{Max: size}, pointer.Press, pointer.CursorDefault, sem{role: roleGroup, label: s.tr.T("start_title")}) {
		if pe.Kind == pointer.Press {
			st.typing = false
			gtx.Execute(key.FocusCmd{Tag: &st.tag})
		}
	}

	w := min(gtx.Dp(startWidthDp), size.X-gtx.Dp(32))
	if w < gtx.Dp(120) {
		w = max(size.X, 0)
	}
	x := (size.X - w) / 2
	btnH := kit.Height(gtx, kit.Regular) + gtx.Dp(4)
	gap := gtx.Dp(6)
	titleH := s.textH(gtx, startTitleSp)
	lineH := s.textH(gtx, shellTextSp)
	total := titleH + gtx.Dp(4) + lineH + gtx.Dp(20) + startActions*(btnH+gap)
	if len(recent) > 0 {
		total += gtx.Dp(14) + lineH + gtx.Dp(6) + len(recent)*(btnH+gap)
	}
	y := max((size.Y-total)/3, gtx.Dp(8))

	s.drawText(gtx, image.Pt(x, y), s.tr.T("start_title"), startTitleSp, tok().Text, w)
	y += titleH + gtx.Dp(4)
	s.drawText(gtx, image.Pt(x, y), s.tr.T("start_subtitle"), shellTextSp, tok().TextSecondary, w)
	y += lineH + gtx.Dp(20)

	one := func(i int, label string, ic icons.Icon, tip string, primary bool, cmd ide.Command) {
		b := btnSpec{label: label, icon: ic, size: kit.Regular, left: true, focused: focused && st.sel == i, tip: tip, noTip: tip == ""}
		if primary {
			b.variant = kit.Primary
		} else {
			b.variant = kit.Ghost
		}
		if s.btn(gtx, &st.btns[i], image.Rect(x, y, x+w, y+btnH), b) {
			st.sel = i
			run = i
		}
		// The key of the command, dimmed at the right end of the button.
		if cmd != "" {
			if k := s.shortcut(cmd); k != "" {
				kw := s.textW(gtx, k, tabTextSp)
				c := tok().TextSecondary
				if primary {
					// On the accent fill the dim colour is hard to read.
					_, c, _ = kit.Colors(kit.Look{Variant: kit.Primary})
				}
				s.drawText(gtx, image.Pt(x+w-kw-gtx.Dp(12), y+s.vcenter(gtx, tabTextSp, btnH)), k, tabTextSp, c, kw)
			}
		}
		y += btnH + gap
	}
	one(0, s.tr.T("start_new"), icons.Plus, "", true, ide.CmdFileNewProject)
	one(1, s.tr.T("start_open"), icons.FolderOpen, "", false, ide.CmdFileOpenFolder)
	one(2, s.tr.T("start_open_file"), icons.File, "", false, ide.CmdFileOpen)
	one(3, s.tr.T("start_example"), icons.Layers, "", false, "")
	one(4, s.tr.T("start_tutorial"), icons.BookOpen, "", false, "")
	if len(recent) > 0 {
		y += gtx.Dp(14)
		s.drawText(gtx, image.Pt(x, y), s.tr.T("start_recent"), shellTextSp, tok().TextSecondary, w)
		y += lineH + gtx.Dp(6)
		for i, p := range recent {
			one(startActions+i, pathLabel(p), icons.Folder, p, false, "")
		}
	}
	st.shown = true
	if run >= 0 {
		s.startRun(run)
	}
}
