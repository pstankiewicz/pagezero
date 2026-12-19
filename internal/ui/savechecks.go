package ui

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"pagezero/internal/editor/document"
	"pagezero/internal/project"
)

// Questions and notices around a save of a tab's file: a link that leads out
// of the project, a read-only file, an Undo that went back past a reload from
// disk, a failed write, and mixed line endings.

// saveAsks looks at the file before a save. When the save needs an answer it
// asks and reports true: the save does not go on, and the answer saves by
// itself (like extBlocksSave). A link to a missing file only says so.
func (s *state) saveAsks(od *openDoc) bool {
	path := od.doc.Path
	name := od.doc.Name()
	target, link, err := document.ResolveLink(path)
	if err != nil {
		to, _ := os.Readlink(path)
		s.status = s.tr.TF("save_broken_link", map[string]any{"Name": name, "Target": to})
		s.saveAsToast(od)
		return true
	}
	args := map[string]any{"Name": name, "Target": target}
	askLink := link && s.ws.Project != nil && od.linkOK != target && s.projectFile(path) && !s.projectHolds(target)
	askRO := od.doc.ReadOnlyFile() && !od.roOK
	askUndo := od.reloadAt > 0 && od.doc.Buf.UndoLen() < od.reloadAt
	n := 0
	for _, b := range []bool{askLink, askRO, askUndo} {
		if b {
			n++
		}
	}
	switch {
	case n == 0:
		return false
	case n > 1:
		// One question lists every reason; Save answers all of them.
		var lines []string
		if askLink {
			lines = append(lines, s.tr.TF("save_multi_link", args))
		}
		if askRO {
			lines = append(lines, s.tr.TF("save_multi_ro", args))
		}
		if askUndo {
			if s.histKeepsFile(od) {
				lines = append(lines, s.tr.T("save_multi_undo"))
			} else {
				lines = append(lines, s.tr.T("save_multi_undo_off"))
			}
		}
		s.saveQuestion(od, s.tr.TF("save_multi_title", args), strings.Join(lines, "\n"), s.tr.T("save_multi_yes"),
			func() {
				if askLink {
					od.linkOK = target
				}
				if askRO {
					od.roOK = true
				}
				if askUndo {
					od.reloadAt = 0
				}
			})
	case askLink:
		s.saveQuestion(od, s.tr.T("save_link_title"), s.tr.TF("save_link_msg", args), s.tr.T("save_link_yes"),
			func() { od.linkOK = target })
	case askRO:
		s.saveQuestion(od, s.tr.T("save_ro_title"), s.tr.TF("save_ro_msg", args), s.tr.T("save_ro_yes"),
			func() { od.roOK = true })
	default:
		s.saveQuestion(od, s.tr.T("save_undo_title"), s.undoMsg(od), s.tr.T("save_undo_yes"),
			func() { od.reloadAt = 0 })
	}
	return true
}

// saveQuestion asks a Yes/Cancel question of a save; yes runs ok and saves
// again, carrying on the flow the save is part of.
func (s *state) saveQuestion(od *openDoc, title, msg, yes string, ok func()) {
	s.saveQuestionFn(title, msg, yes,
		func() bool {
			if !s.hasDocument(od) {
				return false
			}
			ok()
			return true
		}, func() bool { return s.saveDoc(od) })
}

// saveQuestionFn is saveQuestion for any saver: ok records the answer and
// reports whether the thing to save is still there; save then saves again.
func (s *state) saveQuestionFn(title, msg, yes string, ok func() bool, save func() bool) {
	then := s.ext.then
	s.ext.then = nil
	s.showModal(title, msg,
		modalBtn{label: yes, danger: true, act: func() {
			if !ok() {
				return
			}
			s.ext.then = then
			saved := save()
			s.ext.then = nil
			if saved && then != nil {
				s.extResume(then)
			}
		}},
		modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true, def: true})
}

// projectFile reports whether the path, as written, is under the project folder.
func (s *state) projectFile(path string) bool {
	_, ok := s.ws.Project.Rel(path)
	return ok
}

// projectHolds reports whether a resolved path is inside the project folder.
func (s *state) projectHolds(target string) bool {
	return project.Inside(s.ws.Project.Root, target)
}

// saveFailed says why a save failed. A folder that cannot be written and a
// file that cannot be written are told apart, with Save As as the way out.
func (s *state) saveFailed(od *openDoc, err error) {
	name := od.doc.Name()
	var te *document.TempError
	var en syscall.Errno
	denied := errors.Is(err, fs.ErrPermission) || (errors.As(err, &en) && errnoReadOnly(en))
	switch {
	case denied && errors.As(err, &te):
		s.status = s.tr.TF("error_save_folder", map[string]any{"Dir": te.Dir})
	case denied:
		s.status = s.tr.TF("error_save_file", map[string]any{"Name": name})
	default:
		s.status = s.tr.TF("error_save", map[string]any{"Name": name, "Err": s.osErrText(err)})
		return
	}
	s.saveAsToast(od)
}

// saveAsToast shows the status text of a failed save as a toast with the
// Save As action.
func (s *state) saveAsToast(od *openDoc) {
	s.notify(notice{kind: toastError, key: "save-fail", text: s.status, acts: []toastAct{{
		label: s.tr.T("save_as_action"), primary: true,
		act: func() {
			if s.hasDocument(od) {
				s.saveAsDoc(od, nil)
			}
		},
	}}})
}

// mixedNotice says that a save made the line endings uniform: always in the
// status, and once per tab as a toast.
func (s *state) mixedNotice(od *openDoc, mixed bool, eol string) {
	if !mixed {
		return
	}
	s.status = s.tr.TF("status_saved_mixed_eol", map[string]any{"EOL": eol})
	if od.mixedNoted {
		return
	}
	od.mixedNoted = true
	s.notify(notice{kind: toastInfo, key: "mixed-eol", text: s.tr.TF("save_mixed_eol", map[string]any{"EOL": eol})})
}

// undoMsg is the text of the question before a save over the version that
// came from outside: it promises the history only when it will keep it.
func (s *state) undoMsg(od *openDoc) string {
	if s.histKeepsFile(od) {
		return s.tr.T("save_undo_msg")
	}
	return s.tr.T("save_undo_msg_off")
}
