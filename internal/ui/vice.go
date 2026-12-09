package ui

import (
	"errors"
	"fmt"
	"image"

	"pagezero/internal/ide"
	"pagezero/internal/snapshot"
)

// This file connects hot reload and the VICE snapshots to the window: the
// commands, the status messages and the Snapshots tab of the debug dock.

func (s *state) registerViceCommands() {
	s.disp.On(ide.CmdHotReload, func() { s.hotReload(ide.ReloadOptions{Setting: true}) })
	s.disp.On(ide.CmdHotReloadJump, s.askReloadJump)
	s.disp.On(ide.CmdRestartProgram, s.restartProgram)
	s.disp.On(ide.CmdApplyChanges, func() { s.applyChanges(false) })
	s.disp.On(ide.CmdToggleViceSound, s.toggleViceSound)
	s.disp.On(ide.CmdSnapshotSave, func() { s.saveSnapshot("") })
	s.disp.On(ide.CmdSnapshotRestore, s.restoreLatestSnapshot)
	s.disp.On(ide.CmdSnapshotList, s.showSnapshots)
}

func (s *state) hotReload(opt ide.ReloadOptions) {
	switch err := s.ctl.HotReload(opt); {
	case err == nil:
		s.poll()
	case errors.Is(err, ide.ErrBusy):
		s.status = s.tr.T("status_build_busy")
	default:
		s.status = s.tr.TF("status_reload_no_session", s.runKeys())
	}
}

// applyChanges saves the open files and writes what changed into the running
// program (Apply Changes to Running Program). An unsafe change is refused; the
// strip above the status bar then offers Restart Program (and, for data the
// program writes to, to apply it anyway).
func (s *state) applyChanges(force bool) {
	if !s.ctl.SessionRunning() {
		s.status = s.tr.TF("status_apply_no_session", s.runKeys())
		return
	}
	if !s.saveAll() {
		return
	}
	switch err := s.ctl.HotReload(ide.ReloadOptions{Strict: true, Force: force}); {
	case err == nil:
		s.applyAsk = true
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
		btns = append(btns, askButton{label: s.tr.T("apply_btn_force"), act: func() { s.applyChanges(true) }})
	}
	btns = append(btns, askButton{label: s.tr.T("apply_btn_cancel"), act: func() {}})
	s.ask(s.tr.TF("apply_ask_refused", map[string]any{"Why": s.reloadWhy(r)}), "", btns, nil)
}

// restartProgram resets the emulator and runs the last program again; with
// no emulator running it is a plain Run.
func (s *state) restartProgram() {
	switch err := s.ctl.Restart(); {
	case err == nil:
		s.poll()
	case errors.Is(err, ide.ErrBusy):
		s.status = s.tr.T("status_build_busy")
	default:
		s.startJob(jobRun)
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

// askReloadJump asks where to continue and reloads.
func (s *state) askReloadJump() {
	if s.dbg == nil || s.ctl.Debug() == nil {
		s.status = s.tr.TF("status_reload_no_session", s.runKeys())
		return
	}
	s.dbg.hidden = false
	s.dbg.ask(s.tr.T("dbg_prompt_reload_jump"), "", func(text string) {
		s.dbg.note = ""
		s.hotReload(ide.ReloadOptions{Jump: text})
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
	s.snapshotErr(s.ctl.RestoreSnapshot(st, id))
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
	return firstLine(err)
}

// reloadWhy is the reason a hot reload was not possible.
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

// describeVice is the status text of the reload and snapshot kinds.
func (s *state) describeVice(st ide.Status) string {
	switch st.Kind {
	case ide.KindReloaded:
		r := st.Reload
		data := map[string]any{"Bytes": r.Bytes, "Chunks": r.Chunks, "Addr": fmt.Sprintf("%04X", r.Jump)}
		switch {
		case r.Strict && r.Bytes == 0:
			return s.tr.T("status_apply_nothing")
		case r.Strict && r.Forced:
			return s.tr.TF("status_apply_ok_forced", data)
		case r.Strict:
			return s.tr.TF("status_apply_ok", data)
		case r.Bytes == 0 && !r.Jumped:
			return s.tr.T("status_reload_nothing")
		case r.Jumped:
			return s.tr.TF("status_reload_ok_jump", data)
		}
		return s.tr.TF("status_reload_ok", data)
	case ide.KindReloadRestarted:
		return s.tr.TF("status_reload_restarted", map[string]any{"Why": s.reloadWhy(st.Reload)})
	case ide.KindReloadRefused:
		if s.applyAsk {
			s.applyAsk = false
			s.askApplyRefused(st.Reload)
		}
		return s.tr.TF("status_apply_refused", map[string]any{"Why": s.reloadWhy(st.Reload)})
	case ide.KindReloadFailed:
		return s.tr.TF("status_reload_failed", map[string]any{"Err": s.errText(st.Err)})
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
	head := "[+ " + s.tr.T("dbg_btn_snap_save") + "]"
	pp.cols(0, 0, 0, head, colAccent)
	pp.zone(image.Rect(0, 0, len(head)*d.cw, d.rowH), func() { s.saveSnapshot("") })
	switch {
	case s.snapsErr != nil:
		pp.cols(0, 0, len(head)+2, s.snapshotErrText(s.snapsErr), colError)
	case len(list) == 0:
		pp.cols(0, 0, len(head)+2, s.tr.T("dbg_snap_empty"), colDim)
	default:
		pp.cols(0, 0, len(head)+2, s.tr.TF("dbg_snap_count", map[string]any{"N": len(list)}), colDim)
	}
	visible := dockRows - 1
	top := min(d.top[tabSnapshots], max(len(list)-visible, 0))
	d.top[tabSnapshots] = top
	const cTime, cName, cNote, cAct = 0, 20, 42, 66
	cell := func(row, col, w int, act func()) {
		x := col * d.cw
		pp.zone(image.Rect(x, row*d.rowH, x+w*d.cw, (row+1)*d.rowH), act)
	}
	for i := 0; i < visible && top+i < len(list); i++ {
		e := list[top+i]
		row := i + 1
		pp.cols(0, row, cTime, e.Time().Format("2006-01-02 15:04:05"), colDim)
		pp.cols(0, row, cName, clipRunes(e.Name, 20), colText)
		cell(row, cName, 20, func() { s.askSnapshotName(e) })
		note := e.Note
		if note == "" {
			note = "-"
		}
		pp.cols(0, row, cNote, clipRunes(note, 22), colDim)
		cell(row, cNote, 22, func() { s.askSnapshotNote(e) })
		pp.cols(0, row, cAct, s.tr.T("dbg_btn_restore"), colAccent)
		cell(row, cAct, 8, func() { s.restoreSnapshot(e.ID) })
		pp.cols(0, row, cAct+9, s.tr.T("dbg_btn_delete"), colDim)
		cell(row, cAct+9, 6, func() { s.deleteSnapshot(e.ID) })
	}
}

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

func (s *state) deleteSnapshot(id string) {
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
