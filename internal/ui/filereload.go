package ui

import (
	"pagezero/internal/editor/buffer"
	"pagezero/internal/localhist"
)

// File > Reload from Disk: the user takes the file of the shown tab from disk
// by choice (the outside-change toast and ":e!" were the only ways). A tab
// with unsaved changes asks first; the text it drops goes to the local
// history where the history keeps it.

// reloadTarget is what the shown tab can reload: a text document or one of
// the subjects of binguard.go. ok is false when the tab has no file on disk.
type reloadTarget struct {
	od  *openDoc
	bin *binSubject
}

func (s *state) curReloadTarget() (reloadTarget, bool) {
	t := s.fgroup().cur()
	switch {
	case t == nil:
	case t.od != nil:
		if extWatched(t.od) {
			return reloadTarget{od: t.od}, true
		}
	case t.bt != nil:
		b := s.hexSubject(t.bt)
		return reloadTarget{bin: &b}, true
	case t.gt != nil:
		if t.gt.link == nil && t.gt.bin == nil && t.gt.ed.File.Path != "" {
			b := s.gfxSubject(t.gt)
			return reloadTarget{bin: &b}, true
		}
	case t.dt != nil:
		b := s.diskSubject(t.dt.diskModel)
		return reloadTarget{bin: &b}, true
	}
	return reloadTarget{}, false
}

// reloadCmd is the command: it asks when the tab holds unsaved changes.
func (s *state) reloadCmd() {
	rt, ok := s.curReloadTarget()
	if !ok {
		s.status = s.tr.T("why_reload_none")
		return
	}
	if rt.od != nil {
		s.reloadDocCmd(rt.od)
		return
	}
	b := *rt.bin
	name := map[string]any{"Name": b.name()}
	run := func() {
		cur, ok := s.binSubjectOf(b.g)
		if !ok {
			return
		}
		if err := cur.reload(); err != nil {
			s.binReloadFailed(cur, err)
			return
		}
		if b.dirty {
			s.status = s.tr.TF("status_reloaded_dropped", name)
		} else {
			s.status = s.tr.TF("status_reloaded_disk", name)
		}
	}
	if !b.dirty {
		run()
		return
	}
	s.showModal(s.tr.T("reload_title"), s.tr.TF("reload_msg_off", name),
		modalBtn{label: s.tr.T("reload_yes"), danger: true, act: run},
		modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true, def: true})
}

// reloadDocCmd reloads a text tab from its file.
func (s *state) reloadDocCmd(od *openDoc) {
	name := map[string]any{"Name": s.extName(od)}
	run := func() {
		if !s.hasDocument(od) {
			return
		}
		now := statSig(od.doc.Path)
		data, err := readFileCapped(od.doc.Path)
		if err != nil {
			s.status = s.tr.TF("error_open", map[string]any{"Name": od.doc.Name(), "Err": s.osErrText(err)})
			return
		}
		dirty := od.doc.Buf.Modified()
		kept := s.histKeeps(od)
		if dirty {
			s.histKeepBuffer(od, localhist.ActionDiscard)
		}
		if !s.reloadDoc(od, buffer.New(data), now, true) {
			return // the not-text notice is the status
		}
		if dirty {
			s.status = s.reloadedLostMsg(kept, name)
		} else {
			s.status = s.tr.TF("status_reloaded_disk", name)
		}
	}
	if !od.doc.Buf.Modified() {
		run()
		return
	}
	msg := s.tr.TF("reload_msg_off", name)
	if s.histKeeps(od) {
		msg = s.tr.TF("reload_msg", name)
	}
	s.showModal(s.tr.T("reload_title"), msg,
		modalBtn{label: s.tr.T("reload_yes"), danger: true, act: run},
		modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true, def: true})
}

// reloadCmdWhy is the reason the command is disabled, "" when it can run.
func (s *state) reloadCmdWhy() string {
	if _, ok := s.curReloadTarget(); ok {
		return ""
	}
	return s.tr.T("why_reload_none")
}
