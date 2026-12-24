package ui

import (
	"errors"
	"fmt"
	"image"
	"pagezero/internal/ui/icons"
	"strconv"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// Reverse debugging in the window: the commands and the Rewind tab of the
// dock (see docs/reverse-debugging.md).

func (s *state) registerRewindCommands() {
	s.disp.On(ide.CmdStepBack, func() { s.rewindCmd((*ide.Debug).StepBack) })
	s.disp.On(ide.CmdStepBackOver, func() { s.rewindCmd((*ide.Debug).StepBackOver) })
	s.disp.On(ide.CmdRunBack, s.runBack)
	s.disp.On(ide.CmdRewindList, s.showRewind)
	s.disp.On(ide.CmdUndoLastStep, s.undoLastStep)
	s.disp.On(ide.CmdLivePreview, s.toggleLivePreview)
	s.disp.On(ide.CmdApplyOnSave, s.toggleApplyOnSave)
}

// rewindRefusal says why a rewind command cannot run, "" when it can.
func (s *state) rewindRefusal() string {
	d := s.ctl.Debug()
	switch {
	case d == nil:
		return s.tr.TF("status_rewind_no_session", s.runKeys())
	case !d.CanRewind():
		return s.rewindOffText(d)
	case !s.dbgStatus.Stopped():
		return s.tr.T("status_rewind_running")
	}
	return ""
}

func (s *state) rewindCmd(f func(*ide.Debug) error) {
	if why := s.rewindRefusal(); why != "" {
		s.status = why
		return
	}
	if err := f(s.ctl.Debug()); err != nil {
		s.status = s.rewindErrText(err)
	}
}

// runBack goes back to the caret's line or a breakpoint.
func (s *state) runBack() {
	if why := s.rewindRefusal(); why != "" {
		s.status = why
		return
	}
	file, line := s.relPath(s.cur), 0
	if file != "" {
		l, _ := s.ed.Caret()
		line = l + 1
	}
	if err := s.ctl.Debug().RunBack(file, line); err != nil {
		s.status = s.rewindErrText(err)
	}
}

func (s *state) showRewind() {
	if s.dbg == nil {
		s.status = s.tr.TF("status_rewind_no_session", s.runKeys())
		return
	}
	s.dbg.hidden = false
	s.selectTab(tabRewind)
}

// rewindErrText is a rewind error in the UI's language.
func (s *state) rewindErrText(err error) string {
	if m, ok := s.rewindSentence(err); ok {
		return m
	}
	return s.tr.TF("status_rewind_failed", map[string]any{"Err": s.viceErrText(err)})
}

// rewindSentence is the sentence of a rewind error that has one of its own.
func (s *state) rewindSentence(err error) (string, bool) {
	switch {
	case errors.Is(err, ide.ErrNoRewind), errors.Is(err, debugger.ErrRewindOff):
		return s.tr.T("status_rewind_off"), true
	case errors.Is(err, ide.ErrRewindDrive):
		return s.tr.T("status_rewind_drive"), true
	case errors.Is(err, ide.ErrRewindDriveLine):
		return s.tr.T("status_rewind_drive_line"), true
	case errors.Is(err, debugger.ErrRewindDiverged):
		return s.tr.T("status_rewind_diverged"), true
	case errors.Is(err, debugger.ErrRewindNoEarlier):
		return s.tr.T("status_rewind_no_earlier"), true
	case errors.Is(err, debugger.ErrRewindNotFound):
		return s.tr.T("status_rewind_not_found"), true
	case errors.Is(err, debugger.ErrRewindTooFar):
		return s.tr.T("status_rewind_too_far"), true
	case errors.Is(err, debugger.ErrRewindUnknown):
		return s.tr.T("status_rewind_unknown"), true
	case errors.Is(err, ide.ErrNoUndo):
		return s.tr.T("status_undo_nothing"), true
	case errors.Is(err, debugger.ErrRewindNoEntry):
		return s.tr.T("status_rewind_no_entry"), true
	}
	return "", false
}

// layoutRewind draws the Rewind tab: the recorded points, newest first; a
// click selects one, a double click or Enter goes to it.
func (s *state) layoutRewind(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	dbg := s.ctl.Debug()
	if dbg != nil && dbg.Builtin() {
		s.layoutEmpty(pp, r, icons.History, s.tr.T("why_builtin"), emptyBtn{})
		return
	}
	if dbg == nil || !dbg.CanRewind() {
		s.layoutEmpty(pp, r, icons.History, s.tr.T("status_rewind_off"), emptyBtn{act: actOpenSettings, icon: icons.Settings})
		return
	}
	info := dbg.RewindInfo()
	head := s.tr.TF("dbg_rewind_head", map[string]any{
		"N": len(info.Entries), "MB": fmt.Sprintf("%.1f", float64(info.Bytes)/(1<<20)), "Cap": info.Cap >> 20,
	})
	pp.cols(0, 0, 0, head, tok().Accent)
	if e := s.dbgStatus.RewindErr; e != nil {
		tip := ""
		if _, own := s.rewindSentence(e); !own {
			tip = s.toolErrTip(ide.ErrKey(e), firstLine(e))
		}
		s.errCols(pp, 0, 0, len([]rune(head))+2, s.rewindErrText(e), tok().Error, tip)
	}
	s.rewindKeepSelection(info.Entries)
	if len(info.Entries) == 0 {
		s.layoutEmpty(pp, image.Rect(0, d.rowH, r.Dx(), r.Dy()), icons.Rewind, s.tr.T("dbg_rewind_empty"), emptyBtn{})
		return
	}
	visible := d.rows() - 1
	n := len(info.Entries)
	top := min(d.top[tabRewind], max(n-visible, 0))
	d.top[tabRewind] = top
	for i := 0; i < visible && top+i < n; i++ {
		e := info.Entries[n-1-top-i] // newest first
		row := i + 1
		id := e.ID
		rr := image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH)
		pp.listRow(top+i, n, rr, func() {
			if why := s.rewindRefusal(); why != "" {
				s.status = why
				return
			}
			if err := dbg.RewindTo(id); err != nil {
				s.status = s.rewindErrText(err)
			}
		})
		c := tok().Text
		mark := " "
		if info.Current == e.ID {
			mark, c = ">", tok().Changed
		}
		pp.cols(0, row, 0, mark, tok().Accent)
		pp.cols(0, row, 2, strconv.FormatUint(e.K, 10), tok().TextSecondary)
		pp.cols(0, row, 16, "$"+hex4(e.PC), c)
		pp.cols(0, row, 23, s.rewindKindText(e), c)
		if e.HasLine {
			pp.cols(0, row, 45, e.File+":"+strconv.Itoa(e.Line), tok().TextSecondary)
		}
	}
}

// rewindKeepSelection keeps the selection on the same Rewind point (by ID)
// when the list changes: a change the user made since the last frame is read
// from the rows drawn then; a point that is gone clears the selection.
func (s *state) rewindKeepSelection(entries []debugger.RewindEntry) {
	d := s.dbg
	if sel := d.sel[tabRewind]; sel != d.rwSel {
		d.rwSelID = 0
		if sel >= 1 && sel <= len(d.rwRows) {
			d.rwSelID = d.rwRows[sel-1]
		}
	}
	d.rwRows = d.rwRows[:0]
	row := 0
	for i := len(entries) - 1; i >= 0; i-- { // newest first
		d.rwRows = append(d.rwRows, entries[i].ID)
		if d.rwSelID != 0 && entries[i].ID == d.rwSelID {
			row = len(d.rwRows)
		}
	}
	if row == 0 {
		d.rwSelID = 0
	}
	d.sel[tabRewind], d.rwSel = row, row
}

func (s *state) rewindKindText(e debugger.RewindEntry) string {
	switch e.Kind {
	case debugger.RewindPeriodic:
		return s.tr.T("dbg_rewind_periodic")
	case debugger.RewindEdit:
		return s.tr.T("dbg_rewind_edit")
	}
	return clipRunes(s.reasonText(e.Reason), 20)
}
