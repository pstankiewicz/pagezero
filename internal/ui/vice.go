package ui

import (
	"errors"
	"fmt"
	"image"
	"path"
	"strconv"

	"gioui.org/io/key"

	"pagezero/internal/ide"
	"pagezero/internal/snapshot"
)

// This file connects Apply Changes and the VICE snapshots to the window: the
// commands, the status messages and the Snapshots tab of the debug dock.

func (s *state) registerViceCommands() {
	s.disp.On(ide.CmdApplyChanges, func() { s.applyChanges(ide.ReloadOptions{Setting: true}) })
	s.disp.On(ide.CmdApplyChangesJump, s.askApplyJump)
	s.disp.On(ide.CmdRestartProgram, s.restartProgram)
	s.disp.On(ide.CmdToggleViceSound, s.toggleViceSound)
	s.disp.On(ide.CmdSnapshotSave, s.askSnapshotSave)
	s.disp.On(ide.CmdSnapshotRestore, s.restoreLatestSnapshot)
	s.disp.On(ide.CmdSnapshotList, s.showSnapshots)
	s.disp.On(ide.CmdSnapshotRename, func() {
		if e, ok := s.selectedSnapshot(); ok {
			s.askSnapshotName(e)
		}
	})
	s.disp.On(ide.CmdSnapshotNote, func() {
		if e, ok := s.selectedSnapshot(); ok {
			s.askSnapshotNote(e)
		}
	})
	s.disp.On(ide.CmdSnapshotDelete, func() {
		if e, ok := s.selectedSnapshot(); ok {
			s.deleteSnapshot(e.ID)
		}
	})
}

// applyChanges saves the open files and writes what changed into the running
// program (Apply Changes to Running Program). An unsafe change is refused; the
// strip above the status bar then offers Restart Program (and, for data the
// program writes to, to apply it anyway). opt.Setting continues at
// emulator.hot_reload_jump of the settings, opt.Jump at an address or label.
func (s *state) applyChanges(opt ide.ReloadOptions) {
	if !s.ctl.SessionRunning() {
		s.status = s.tr.TF("status_apply_no_session", s.runKeys())
		return
	}
	if !s.saveAllThen(func() { s.applyChanges(opt) }) {
		return
	}
	switch err := s.ctl.ApplyChanges(opt); {
	case err == nil:
		s.applyAsk, s.applyOpt = true, opt
		s.poll()
	case errors.Is(err, ide.ErrBusy):
		s.status = s.tr.T("status_build_busy")
	default:
		s.status = s.tr.TF("status_apply_no_session", s.runKeys())
	}
}

// applySaved is called after a project file was saved: with [run]
// hot_reload_on_save the changes go into the running program at the next
// poll (one apply for a burst of saves). A refusal is only reported.
func (s *state) applySaved(od *openDoc) {
	if s.relPath(od) != "" && s.ctl.SessionRunning() {
		s.applyPending = true
	}
}

// pollApply starts a pending apply on save; while a job runs it waits.
func (s *state) pollApply() {
	if !s.applyPending {
		return
	}
	if err := s.ctl.ApplyOnSave(); !errors.Is(err, ide.ErrBusy) {
		s.applyPending = false
	}
}

// askApplyRefused offers what can be done about a refused change.
func (s *state) askApplyRefused(r ide.ReloadInfo) {
	btns := []askButton{{label: s.tr.T("apply_btn_restart"), act: s.restartProgram}}
	if r.Reason.Forceable() {
		opt := s.applyOpt
		opt.Force = true
		btns = append(btns, askButton{label: s.tr.T("apply_btn_force"), act: func() { s.applyChanges(opt) }})
	}
	btns = append(btns, askButton{label: s.tr.T("apply_btn_cancel"), act: func() {}})
	label := s.tr.TF("apply_ask_refused", map[string]any{"Why": s.reloadWhy(r), "Fix": s.reloadFix(r)})
	s.ask(label, "", btns, nil)
	if a := s.askWithLabel(label); a != nil {
		a.enterDefault = true // Enter restarts, the first button
	}
}

// restartProgram resets the emulator and runs the last program again; with
// no emulator running it is a plain Run. Open files are saved first, as for
// Run and Apply Changes.
func (s *state) restartProgram() {
	if s.recordingBlocks() {
		return
	}
	if !s.saveAllThen(s.restartProgram) {
		return
	}
	switch err := s.ctl.Restart(); {
	case err == nil:
		s.poll()
	case errors.Is(err, ide.ErrBusy):
		s.status = s.tr.T("status_build_busy")
	case errors.Is(err, ide.ErrNoSession):
		s.startJob(jobRun)
	default:
		s.status = s.errText(err)
	}
}

// toggleViceSound mutes or unmutes VICE.
func (s *state) toggleViceSound() {
	on, applied, err := s.ctl.ToggleSound()
	switch {
	case err != nil:
		s.status = s.tr.TF("status_vice_sound_failed", map[string]any{"Err": s.errText(err)})
	case on && applied:
		s.status = s.tr.T("status_vice_sound_on")
	case applied:
		s.status = s.tr.T("status_vice_sound_off")
	case on:
		s.status = s.tr.T("status_vice_sound_on_next")
	default:
		s.status = s.tr.T("status_vice_sound_off_next")
	}
}

// askApplyJump asks where to continue and applies the changes (Apply Changes
// and Jump); it works in a plain run and while debugging.
func (s *state) askApplyJump() {
	if !s.ctl.SessionRunning() {
		s.status = s.tr.TF("status_apply_no_session", s.runKeys())
		return
	}
	s.ask(s.tr.T("apply_prompt_jump"), "", nil, func(text string) {
		s.applyChanges(ide.ReloadOptions{Jump: text})
	})
}

// snapStore opens the snapshot store of the project.
func (s *state) snapStore() *snapshot.Store {
	if s.ws.Project == nil {
		return nil
	}
	st, err := snapshot.Open(s.ws.Project.Root)
	if err != nil {
		return nil
	}
	return st
}

// snapshotDefaultName is the name the save field starts with: "Snapshot 3 -
// main.asm:42", the number after the snapshots there are, and where the
// program stands when it is stopped on a line of the source.
func (s *state) snapshotDefaultName() string {
	s.snapDirty = true // another save may have finished
	name := s.tr.TF("snap_default_name", map[string]any{"N": len(s.snapshotList()) + 1})
	if st := s.dbgStatus.Stop; s.dbgStatus.Stopped() && st != nil {
		switch {
		case st.HasLine:
			name += " - " + path.Base(st.File) + ":" + strconv.Itoa(st.Line)
		case st.BasicLine > 0:
			name += " - " + s.tr.TF("snap_default_basic", map[string]any{"Line": st.BasicLine})
		}
	}
	return name
}

// askSnapshotSave opens the name field, filled with snapshotDefaultName:
// Enter saves the snapshot under it, Escape saves nothing.
func (s *state) askSnapshotSave() {
	if s.snapStore() == nil || !s.ctl.SessionRunning() {
		s.status = s.tr.TF("status_snapshot_no_session", s.runKeys())
		return
	}
	s.ask(s.tr.T("dbg_prompt_snap_save"), s.snapshotDefaultName(), nil, s.saveSnapshot)
	s.gfx.ask.allowEmpty = true // an empty name is a time stamp
}

func (s *state) saveSnapshot(name string) {
	st := s.snapStore()
	if st == nil {
		s.status = s.tr.TF("status_snapshot_no_session", s.runKeys())
		return
	}
	s.snapDirty = true
	s.snapshotErr(s.ctl.SaveSnapshot(st, name, ""))
}

func (s *state) restoreLatestSnapshot() {
	st := s.snapStore()
	if st == nil {
		s.status = s.tr.TF("status_snapshot_no_session", s.runKeys())
		return
	}
	e, err := st.Latest()
	if err != nil {
		s.status = s.tr.T("status_snapshot_none")
		return
	}
	s.restoreSnapshot(e.ID)
}

func (s *state) restoreSnapshot(id string) {
	st := s.snapStore()
	if st == nil {
		return
	}
	// A snapshot holds the memory of the build it was taken with; after a
	// rebuild the restored state no longer matches the code, so ask first.
	if e, ok := s.snapshotEntry(id); ok && e.Build != "" {
		if cur := s.currentBuildStamp(); cur != "" && cur != e.Build {
			s.ask(s.tr.TF("snap_ask_old_build", map[string]any{"Name": snapLabel(e)}), "", []askButton{
				{label: s.tr.T("snap_btn_restore_anyway"), act: func() { s.snapshotErr(s.ctl.RestoreSnapshot(st, id)) }},
				{label: s.tr.T("btn_cancel"), act: func() {}},
			}, nil)
			return
		}
	}
	s.snapshotErr(s.ctl.RestoreSnapshot(st, id))
}

func (s *state) currentBuildStamp() string {
	if s.buildStamp != nil {
		return s.buildStamp()
	}
	return s.ctl.BuildStamp()
}

// snapshotEntry finds a snapshot of the project by ID.
func (s *state) snapshotEntry(id string) (snapshot.Entry, bool) {
	st := s.snapStore()
	if st == nil {
		return snapshot.Entry{}, false
	}
	list, err := st.List()
	if err != nil {
		return snapshot.Entry{}, false
	}
	for _, e := range list {
		if e.ID == id {
			return e, true
		}
	}
	return snapshot.Entry{}, false
}

// snapLabel is how a snapshot is named in a question.
func snapLabel(e snapshot.Entry) string {
	if e.Name != "" {
		return e.Name
	}
	return e.Time().Format(snapTimeLayout)
}

// snapshotErr shows why a snapshot job could not even start.
func (s *state) snapshotErr(err error) {
	switch {
	case err == nil:
		s.poll()
	case errors.Is(err, ide.ErrBusy):
		s.status = s.tr.T("status_build_busy")
	default:
		s.status = s.tr.TF("status_snapshot_no_session", s.runKeys())
	}
}

func (s *state) showSnapshots() {
	if s.dbg == nil {
		s.status = s.tr.TF("status_snapshot_no_session", s.runKeys())
		return
	}
	s.dbg.hidden = false
	s.snapDirty = true
	s.selectTab(tabSnapshots)
	s.dbg.focusReq = true // an explicit command takes the keyboard into the panel
}

// snapshotList returns the snapshots of the project, read again after
// something changed them.
func (s *state) snapshotList() []snapshot.Entry {
	if s.snapDirty {
		s.snapDirty = false
		s.snaps, s.snapsErr = nil, nil
		if st := s.snapStore(); st != nil {
			s.snaps, s.snapsErr = st.List()
		}
	}
	return s.snaps
}

// snapshotKey is a key of the Snapshots tab beside the list keys: F2 asks the
// name, Shift+F2 the note, Delete asks before it deletes. It says whether it
// took the key.
func (s *state) snapshotKey(ke key.Event) bool {
	switch ke.Name {
	case key.NameF2:
		if e, ok := s.selectedSnapshot(); ok {
			if ke.Modifiers.Contain(key.ModShift) {
				s.askSnapshotNote(e)
			} else {
				s.askSnapshotName(e)
			}
		}
		return true
	case key.NameDeleteForward, key.NameDeleteBackward:
		if e, ok := s.selectedSnapshot(); ok {
			s.deleteSnapshot(e.ID)
		}
		return true
	}
	return false
}

// selectedSnapshot is the snapshot the row selection of the Snapshots tab
// points at.
func (s *state) selectedSnapshot() (snapshot.Entry, bool) {
	if s.dbg == nil {
		return snapshot.Entry{}, false
	}
	i := s.dbg.sel[tabSnapshots] - 1
	list := s.snapshotList()
	if i < 0 || i >= len(list) {
		return snapshot.Entry{}, false
	}
	return list[i], true
}

// applyFailedText is the status of an Apply Changes that failed: one that
// stopped part way or whose jump failed says what is in memory (audit 48,
// A48-P6, A48-R1); the error is a sentence with the next step.
func (s *state) applyFailedText(err error) string {
	var me *ide.MsgError
	detail := s.viceErrText(err)
	if errors.As(err, &me) {
		detail = s.errText(err)
	}
	var part *ide.ReloadPartialError
	var jump *ide.ReloadJumpError
	switch {
	case errors.As(err, &part):
		return s.tr.TF("status_apply_partial", map[string]any{"Done": part.Done, "Total": part.Total, "Err": s.viceErrText(part.Err)})
	case errors.As(err, &jump):
		return s.tr.TF("status_apply_jump_failed", map[string]any{"Addr": fmt.Sprintf("%04X", jump.Addr), "Err": s.viceErrText(jump.Err)})
	}
	return s.tr.TF("status_apply_failed", map[string]any{"Err": detail})
}

// snapshotErrText is a snapshot error in the UI's language.
func (s *state) snapshotErrText(err error) string {
	switch {
	case errors.Is(err, snapshot.ErrNotFound):
		return s.tr.T("snap_err_not_found")
	case errors.Is(err, snapshot.ErrFull):
		return s.tr.T("snap_err_full")
	case errors.Is(err, snapshot.ErrOutside):
		return s.tr.T("snap_err_outside")
	case errors.Is(err, ide.ErrNoSession):
		return s.tr.TF("status_snapshot_no_session", s.runKeys())
	}
	return s.viceErrText(err)
}

// reloadWhy is the reason Apply Changes refused.
func (s *state) reloadWhy(info ide.ReloadInfo) string {
	data := map[string]any{"Name": info.Detail, "At": fmt.Sprintf("%04X", info.At), "To": fmt.Sprintf("%04X", info.To),
		"From": fmt.Sprintf("%04X", info.At)}
	switch info.Reason {
	case ide.ReloadPacked:
		return s.tr.T("reload_why_packed")
	case ide.ReloadLabelMoved:
		return s.tr.TF("reload_why_label", data)
	case ide.ReloadPC:
		return s.tr.TF("reload_why_pc", data)
	case ide.ReloadIRQ:
		return s.tr.TF("reload_why_irq", data)
	case ide.ReloadWritable:
		if info.Detail == "" {
			return s.tr.TF("reload_why_writable_anon", data)
		}
		return s.tr.TF("reload_why_writable", data)
	case ide.ReloadRuntimeData:
		return s.tr.TF("reload_why_runtime", data)
	case ide.ReloadBASIC:
		return s.tr.T("reload_why_basic")
	case ide.ReloadLoadAddress:
		return s.tr.T("reload_why_load")
	case ide.ReloadSize:
		return s.tr.T("reload_why_size")
	case ide.ReloadSegments:
		return s.tr.T("reload_why_segments")
	}
	return s.tr.T("reload_why_image")
}

// reloadFix is the one-line "what to change" for a refused Apply Changes.
func (s *state) reloadFix(info ide.ReloadInfo) string {
	data := map[string]any{"At": fmt.Sprintf("%04X", info.At)}
	switch info.Reason {
	case ide.ReloadBASIC:
		return s.tr.T("reload_fix_basic")
	case ide.ReloadPacked:
		return s.tr.T("reload_fix_packed")
	case ide.ReloadNoImage:
		return s.tr.T("reload_fix_image")
	case ide.ReloadPC, ide.ReloadIRQ:
		return s.tr.TF("reload_fix_pc", data)
	case ide.ReloadWritable, ide.ReloadRuntimeData:
		return s.tr.T("reload_fix_data")
	}
	return s.tr.T("reload_fix_layout")
}

// describeVice is the status text of the reload and snapshot kinds.
func (s *state) describeVice(st ide.Status) string {
	switch st.Kind {
	case ide.KindReloaded:
		r := st.Reload
		data := map[string]any{"Bytes": r.Bytes, "Chunks": r.Chunks, "Addr": fmt.Sprintf("%04X", r.Jump)}
		switch {
		case r.Jumped:
			return s.tr.TF("status_apply_ok_jump", data)
		case r.Bytes == 0:
			return s.tr.T("status_apply_nothing")
		case r.Forced:
			return s.tr.TF("status_apply_ok_forced", data)
		}
		return s.tr.TF("status_apply_ok", data)
	case ide.KindReloadRefused:
		if s.applyAsk {
			s.applyAsk = false
			s.askApplyRefused(st.Reload)
		}
		return s.tr.TF("status_apply_refused", map[string]any{"Why": s.reloadWhy(st.Reload), "Fix": s.reloadFix(st.Reload)})
	case ide.KindReloadFailed:
		return s.applyFailedText(st.Err)
	case ide.KindSnapshotSaved:
		s.snapDirty = true
		return s.tr.TF("status_snapshot_saved", map[string]any{"Name": st.Snapshot})
	case ide.KindSnapshotRestored:
		return s.tr.TF("status_snapshot_restored", map[string]any{"Name": st.Snapshot})
	case ide.KindSnapshotFailed:
		return s.tr.TF("status_snapshot_failed", map[string]any{"Err": s.snapshotErrText(st.Err)})
	}
	return ""
}

// layoutSnapshots draws the Snapshots tab: one row per snapshot, newest
// first, with the actions at the right.
func (s *state) layoutSnapshots(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	list := s.snapshotList()
	switch {
	case s.snapsErr != nil:
		pp.cols(0, 0, 0, s.snapshotErrText(s.snapsErr), tok().Error)
	case len(list) == 0:
		s.emptySnapshots(pp, r)
		return
	default:
		pp.cols(0, 0, 0, s.tr.TF("dbg_snap_count", map[string]any{"N": len(list)}), tok().TextSecondary)
	}
	visible := d.rows() - 1
	top := min(d.top[tabSnapshots], max(len(list)-visible, 0))
	d.top[tabSnapshots] = top
	// The time and the name keep their width; the note takes what is left;
	// the actions are at the right edge. Text that does not fit ends in an
	// ellipsis and the tooltip of the cell has all of it.
	cols := r.Dx() / d.cw
	cl := snapColumns(cols)
	const cTime = 0
	wTime, cName, wName, cNote, cAct, wNote := cl.wTime, cl.cName, cl.wName, cl.cNote, cl.cAct, cl.wNote
	cell := func(row, col, w int, act func()) image.Rectangle {
		x := col * d.cw
		rc := image.Rect(x, row*d.rowH, x+w*d.cw, (row+1)*d.rowH)
		pp.zone(rc, act)
		return rc
	}
	tip := func(rc image.Rectangle, full string, fits bool) {
		if !fits {
			s.dockTip(pp, rc.Add(pp.org), d.mouse.In(rc.Add(pp.org)), clipRunes(full, snapTipRunes))
		}
	}
	for i := 0; i < visible && top+i < len(list); i++ {
		e := list[top+i]
		row := i + 1
		pp.listRow(top+i, len(list), image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH), func() { s.restoreSnapshot(e.ID) })
		pp.text(cTime*d.cw, row*d.rowH, wTime*d.cw, e.Time().Format(snapTimeLayout), tok().TextSecondary)
		name := e.Name
		if name == "" {
			name = "-"
		}
		pp.text(cName*d.cw, row*d.rowH, wName*d.cw, name, tok().Text)
		tip(cell(row, cName, wName, func() { s.askSnapshotName(e) }), name, len([]rune(name)) <= wName)
		note := e.Note
		if note == "" {
			note = "-"
		}
		pp.text(cNote*d.cw, row*d.rowH, wNote*d.cw, note, tok().TextSecondary)
		tip(cell(row, cNote, wNote, func() { s.askSnapshotNote(e) }), note, len([]rune(note)) <= wNote)
		pp.cols(0, row, cAct, s.tr.T("dbg_btn_restore"), tok().Accent)
		rr := cell(row, cAct, 8, func() { s.restoreSnapshot(e.ID) })
		if top+i == 0 {
			// The newest one is what the restore key brings back.
			if k := s.shortcut(ide.CmdSnapshotRestore); k != "" {
				s.dockTip(pp, rr.Add(pp.org), d.mouse.In(rr.Add(pp.org)), s.tr.TF("dbg_snap_restore_newest", map[string]any{"Key": k}))
			}
		}
		pp.cols(0, row, cAct+9, s.tr.T("dbg_btn_delete"), tok().TextSecondary)
		cell(row, cAct+9, 6, func() { s.deleteSnapshot(e.ID) })
	}
}

// snapTimeLayout is how the time column of the Snapshots tab reads.
const snapTimeLayout = "2006-01-02 15:04"

// snapCols are the character columns of the Snapshots tab.
type snapCols struct{ wTime, cName, wName, cNote, cAct, wNote int }

// snapColumns sizes the columns from the text they hold: the time column is
// as wide as the formatted time plus a gap (a cell exactly as wide as its
// text ends in an ellipsis), so a longer layout widens it by itself.
func snapColumns(cols int) snapCols {
	var c snapCols
	c.wTime = len([]rune(snapTimeLayout)) + 2
	c.cName = c.wTime
	c.wName = 26
	c.cNote = c.cName + c.wName + 1
	c.cAct = max(cols-17, c.cNote+10) // two columns of margin at the right edge
	c.wNote = c.cAct - c.cNote - 1
	return c
}

// snapTipRunes is the most of a name or a note a tooltip shows (a note may be
// 1000 characters long, the tooltip is one line).
const snapTipRunes = 200

func (s *state) askSnapshotName(e snapshot.Entry) {
	s.dbg.ask(s.tr.T("dbg_prompt_snap_name"), e.Name, func(t string) {
		if st := s.snapStore(); st != nil {
			if err := st.Rename(e.ID, t); err != nil {
				s.dbg.note = s.snapshotErrText(err)
			}
		}
		s.snapDirty = true
	})
}

func (s *state) askSnapshotNote(e snapshot.Entry) {
	s.dbg.ask(s.tr.T("dbg_prompt_snap_note"), e.Note, func(t string) {
		if st := s.snapStore(); st != nil {
			if err := st.SetNote(e.ID, t); err != nil {
				s.dbg.note = s.snapshotErrText(err)
			}
		}
		s.snapDirty = true
	})
}

// deleteSnapshot asks, then deletes: the file cannot be brought back.
func (s *state) deleteSnapshot(id string) {
	name := id
	if e, ok := s.snapshotEntry(id); ok {
		name = snapLabel(e)
	}
	s.ask(s.tr.TF("snap_ask_delete", map[string]any{"Name": name}), "", []askButton{
		{label: s.tr.T("snap_btn_delete"), act: func() { s.deleteSnapshotNow(id) }},
		{label: s.tr.T("btn_cancel"), act: func() {}},
	}, nil)
}

func (s *state) deleteSnapshotNow(id string) {
	if st := s.snapStore(); st != nil {
		if err := st.Delete(id); err != nil {
			s.dbg.note = s.snapshotErrText(err)
		}
	}
	s.snapDirty = true
}

// runKeys are the keys of Start Debugging and Build and Run for a message,
// from the active keymap (they differ between the OSes).
func (s *state) runKeys() map[string]any {
	return map[string]any{"Debug": s.keyOrTitle(ide.CmdDebug), "Run": s.keyOrTitle(ide.CmdRun)}
}

// keyOrTitle is a command's key, or its menu title when it has none.
func (s *state) keyOrTitle(c ide.Command) string {
	if k := s.shortcut(c); k != "" {
		return k
	}
	return s.cmdTitle(c)
}
