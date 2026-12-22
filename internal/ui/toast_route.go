package ui

import (
	"errors"
	"strings"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/ide"
	"pagezero/internal/ultimate"
)

// Which messages become toasts. Results of long actions and failures of
// outside programs are toasts (they keep the status bar's text too, which
// the bar leaves out while the toast shows); everything short and
// transient stays in the status bar only:
//
//   - a build with errors: error toast "Show Problems" only while the
//     Problems panel is closed (closes when a build succeeds); a build that took longer than taskToastAfter: success toast
//   - the emulator stopped unexpectedly, a build that could not run: error
//     toast (with "Install or Locate" when a tool is missing)
//   - files an action wrote (graphics, tile and disk exports, a project
//     pack, a listing or disassembly, a game test recording, the coverage
//     file): success toast with "Open Folder" and, for text files, "Open
//     File"
//   - Git network jobs (fetch, pull, push, clone): success or error toast,
//     errors with "Open Git Panel"
//   - tool installs: success toast, or error toast with "Show Log"

// buildToast follows the controller's status (poll calls it on a new one).
func (s *state) buildToast(st ide.Status) {
	if st.Busy {
		return
	}
	switch st.Kind {
	case ide.KindBuildFailed:
		if s.panel.visible {
			// The open Problems panel says it already.
			s.dropToastKey("build")
			return
		}
		s.notify(notice{kind: toastError, key: "build", text: s.status,
			acts: []toastAct{{label: s.tr.T("toast_show_problems"), act: s.openProblems, primary: true}}})
	case ide.KindBuilt:
		s.dropToastKey("build")
		if r := st.Result; r != nil && !r.Skipped && r.Duration >= taskToastAfter {
			s.notify(notice{kind: toastSuccess, key: "build", text: s.status})
		}
	case ide.KindCrashed:
		s.notify(notice{kind: toastError, key: "build", text: s.status})
	case ide.KindHardware:
		s.hwFollow(st.HW)
	case ide.KindNoUltimate:
		s.notify(notice{kind: toastError, key: "build", text: s.status,
			acts: []toastAct{s.openSettingsAct(setUltHost)}})
	case ide.KindUltimateFailed:
		// A failure that is not one of the cases below (refused, no route,
		// a bad answer) is mostly a wrong address: Settings first, the test
		// second.
		act := toastAct{label: s.tr.T("toast_test_ultimate"), act: s.testUltimate}
		acts := []toastAct{s.openSettingsAct(setUltHost), act}
		switch {
		case errors.Is(st.Err, ultimate.ErrUnauth):
			acts = []toastAct{s.openSettingsAct(setUltPassword)}
		case errors.Is(st.Err, ultimate.ErrNoAddress):
			acts = []toastAct{s.openSettingsAct(setUltHost)}
		case errors.Is(st.Err, ultimate.ErrTimeout):
			// The next step is the timeout or the address; the test is second.
			acts = []toastAct{s.openSettingsAct(setUltTimeout), act}
		}
		s.notify(notice{kind: toastError, key: "build", text: s.status, acts: acts})
	case ide.KindNoDialect:
		// A missing image or ROM: the Tools window locates it.
		s.notify(notice{kind: toastError, key: "build", text: s.status, acts: []toastAct{s.openToolsAct(s.xt.missing)}})
	case ide.KindC64Only:
		if st.C64Only == ide.C64OnlyOpenROMs {
			s.notify(notice{kind: toastError, key: "build", text: s.status, acts: []toastAct{s.openToolsAct("mega65_rom")}})
		}
	case ide.KindError:
		if errors.Is(st.Err, pzbuild.ErrNeedsTrust) {
			return // a dialog asks
		}
		n := notice{kind: toastError, key: "build", text: s.status}
		if id := s.xt.missing; id != "" {
			n.acts = []toastAct{{label: s.tr.T("xt_missing_link"), act: func() { s.openTools(id) }, primary: true}}
		} else if s.mentionsTools(s.status) {
			n.acts = []toastAct{{label: s.tr.T("toast_open_tools"), act: func() { s.openTools("") }, primary: true}}
		}
		s.notify(n)
	}
}

// openSettingsAct is the toast action "Open Settings" with the row of the
// given kind selected (the settings file for keys the dialog has no row for).
func (s *state) openSettingsAct(kind int) toastAct {
	return toastAct{label: s.tr.T("toast_open_settings"), primary: true, act: func() {
		if s.closeDialogsForToast() {
			s.openSettingsAt(kind)
		}
	}}
}

// openToolsAct is the toast action "Open Tools" with the tool id selected.
func (s *state) openToolsAct(id string) toastAct {
	return toastAct{label: s.tr.T("toast_open_tools"), primary: true, act: func() {
		if s.closeDialogsForToast() {
			s.openTools(id)
		}
	}}
}

// dialogOpen reports whether a dialog or a question over the whole window is
// open: the window's commands do not run behind it (handleKeys) and Alt does
// not focus the menu bar. The Encyclopedia, the help and the tutorial are
// panels beside the editor, not dialogs: the editor stays usable while they
// are open.
func (s *state) dialogOpen() bool {
	return s.modal != nil || s.td != nil || s.setd.open || s.xt.open || s.exw.open ||
		s.np.open || s.rw.open || s.disk.rel.open
}

// closeDialogsForToast makes room for a dialog that a toast action opens:
// one dialog at a time (ux-principles 3.3 and 6.2). The windows that hold no
// answer are closed (focus returns through their close); a question or a
// tool dialog is never dropped by a click on a toast, so the action is
// refused and says so, as the palette refuses its commands. It reports
// whether the action may go on.
func (s *state) closeDialogsForToast() bool {
	if s.modal != nil || s.td != nil {
		s.status = s.tr.T("status_close_dialog_first")
		return false
	}
	switch {
	case s.setd.open:
		s.closeSettings()
	case s.xt.open:
		s.closeTools()
	case s.exw.open:
		s.closeExamples()
	case s.np.open:
		s.closeNewProject()
	case s.rw.open:
		s.closeRoutines()
	case s.disk.rel.open:
		s.closeRelForm()
	}
	return true
}

// mentionsTools reports that a message sends the user to the Tools window
// (it names the menu path, tools_window_ref), so its toast offers "Open
// Tools".
func (s *state) mentionsTools(msg string) bool {
	return strings.Contains(msg, s.tr.T("tools_window_ref"))
}

// notifyWritten shows that an action wrote a file: the toast's text is the
// status message, its actions open the folder and, when text is set, the
// file in the editor.
func (s *state) notifyWritten(path string, text bool) { s.notifyWrittenWith(path, text, nil) }

// notifyWrittenWith is notifyWritten with more actions, shown first.
func (s *state) notifyWrittenWith(path string, text bool, extra []toastAct) {
	if path == "" {
		return
	}
	acts := []toastAct{{label: s.tr.T("toast_open_folder"), act: func() {
		s.revealPath(path)
	}}}
	if text {
		acts = append([]toastAct{{label: s.tr.T("toast_open_file"), act: func() { s.openPath(path) }, primary: true}}, acts...)
	}
	if len(extra) > 0 {
		acts = append(append([]toastAct(nil), extra...), acts...)
	}
	s.notify(notice{kind: toastSuccess, text: s.status, acts: acts})
}
