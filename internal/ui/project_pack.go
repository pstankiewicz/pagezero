package ui

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"pagezero/internal/crashlog"
	"pagezero/internal/ide"
	"pagezero/internal/portable"
	"pagezero/internal/problems"
	"pagezero/internal/pzpack"
	"pagezero/internal/search"
	"pagezero/internal/toolchain"
)

// The project package (.pzproj) and the portability check. Both read the
// whole project folder, so they run off the UI goroutine; what they produce
// is posted back through packState.ch and taken in by pollPack.

type packState struct {
	ch     chan func()
	jobs   atomic.Int64     // jobs started and not yet taken in by pollPack (tests wait on it)
	issues []portable.Issue // the last check
}

// bg runs work in a goroutine; the function it returns runs on the UI
// goroutine at the next frame. A panic in work is logged with its stack in
// crash.log and said in a message that names the job (R65E-P2); the job is
// named after the function that called bg.
func (s *state) bg(work func() func()) { s.bgNamed(bgCallerName(2), work, nil) }

// bgOnPanic is bg with onPanic, which runs on the UI goroutine after a panic
// in work, so the caller can leave a waiting state.
func (s *state) bgOnPanic(work func() func(), onPanic func()) {
	s.bgNamed(bgCallerName(2), work, onPanic)
}

// bgNamed is bg for the job named job (see bgJobLabel).
func (s *state) bgNamed(job string, work func() func(), onPanic func()) {
	if s.pk.ch == nil {
		s.pk.ch = make(chan func(), 8)
	}
	ch, wake := s.pk.ch, s.wake
	dir := ""
	if s.cfg != nil {
		dir = s.cfg.Dir
	}
	s.pk.jobs.Add(1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				rec := fmt.Sprintf("%s: background job %s panicked: %s\n%s\n", time.Now().Format(time.RFC3339), job, capText(fmt.Sprint(r), 300), debug.Stack())
				logged := crashlog.Append(dir, rec) == nil
				ch <- func() {
					s.bgPanicked(job, logged, dir)
					if onPanic != nil {
						onPanic()
					}
				}
				if wake != nil {
					wake()
				}
			}
		}()
		f := work()
		ch <- f
		if wake != nil {
			wake()
		}
	}()
}

// bgFailedToast is the key of the message about a failed background job.
const bgFailedToast = "bg-failed"

// bgPanicked says that the job failed, with an action that opens crash.log
// when the stack went there.
func (s *state) bgPanicked(job string, logged bool, dir string) {
	n := notice{kind: toastError, key: bgFailedToast, sticky: true}
	label := s.bgJobLabel(job)
	if logged {
		n.text = s.tr.TF("bg_failed", map[string]any{"Job": label})
		path := filepath.Join(dir, crashlog.Name)
		n.acts = []toastAct{{label: s.tr.T("crash_open_log"), primary: true, act: func() { s.openPath(path) }}}
	} else {
		n.text = s.tr.TF("bg_failed_nolog", map[string]any{"Job": label})
	}
	s.notify(n)
}

// bgCallerName is the name of the function skip frames up (see bgJobName).
func bgCallerName(skip int) string {
	pc, _, _, ok := runtime.Caller(skip)
	if !ok {
		return ""
	}
	f := runtime.FuncForPC(pc)
	if f == nil {
		return ""
	}
	return bgJobName(f.Name())
}

// bgJobName takes the method or function name out of a full Go name
// ("pagezero/internal/ui.(*state).settingsReload.func1" is
// "settingsReload").
func bgJobName(full string) string {
	if i := strings.LastIndexByte(full, '/'); i >= 0 {
		full = full[i+1:]
	}
	if i := strings.Index(full, ")."); i >= 0 {
		full = full[i+2:]
	} else if i := strings.IndexByte(full, '.'); i >= 0 {
		full = full[i+1:]
	}
	if i := strings.IndexByte(full, '.'); i >= 0 {
		full = full[:i]
	}
	return full
}

// bgJobLabel is the translated name of a job, by the function that starts
// it (see bgJobName).
func (s *state) bgJobLabel(job string) string {
	switch job {
	case "startAnimCapture":
		return s.tr.T("job_capture")
	case "runAsmTestsOf", "runGameTests", "startRecording":
		return s.tr.T("job_tests")
	case "memCommitNow":
		return s.tr.T("job_memory")
	case "setDebugTarget", "offerTrueDrive":
		return s.tr.T("job_drive")
	case "extStamp", "extCheck":
		return s.tr.T("job_disk")
	case "flowReload":
		return s.tr.T("job_flow")
	case "doImportForeign", "doImport":
		return s.tr.T("job_import")
	case "doExport":
		return s.tr.T("job_export")
	case "languageRecheck":
		return s.tr.T("job_language")
	case "histVersionBytes", "histMove":
		return s.tr.T("job_history")
	case "macroPersist":
		return s.tr.T("job_macro")
	case "trackerUnset", "musicTracker", "musicOnFocus":
		return s.tr.T("job_music")
	case "comparePackers":
		return s.tr.T("job_packers")
	case "portCheck":
		return s.tr.T("job_portable")
	case "scratchRun":
		return s.tr.T("job_scratch")
	case "settingsReload", "settingsOpenFile", "saveSetting":
		return s.tr.T("job_settings")
	case "tomlFollow", "sideFilesFollow":
		return s.tr.T("job_follow")
	case "trustRecheck":
		return s.tr.T("job_trust")
	case "varsReload":
		return s.tr.T("job_vars")
	case "xrayReload":
		return s.tr.T("job_xray")
	case "xtUsePath":
		return s.tr.T("job_tools")
	}
	return s.tr.T("job_other")
}

// pollPack runs what the background jobs have finished.
func (s *state) pollPack() {
	for {
		select {
		case f := <-s.pk.ch:
			f()
			s.pk.jobs.Add(-1)
		default:
			return
		}
	}
}

func (s *state) registerProjectCommands() {
	d := &s.disp
	d.On(ide.CmdProjectExport, s.projectExport)
	d.On(ide.CmdProjectImport, s.projectImport)
	d.On(ide.CmdFileImportProject, s.importForeignProject)
	d.On(ide.CmdProjectPortability, func() { s.portCheck(nil) })
	d.On(ide.CmdProjectPortFix, s.portFixAll)
	d.On(ide.CmdSettingsOpen, s.openSettings)
	d.On(ide.CmdToolsWindow, func() { s.openTools("") })
}

func (s *state) projectCmdTitle(c ide.Command) (string, bool) {
	switch c {
	case ide.CmdProjectExport:
		return s.tr.T("cmd_project_export"), true
	case ide.CmdProjectImport:
		return s.tr.T("cmd_project_import"), true
	case ide.CmdFileImportProject:
		return s.tr.T("cmd_file_importProject"), true
	case ide.CmdProjectPortability:
		return s.tr.T("cmd_project_portability"), true
	case ide.CmdProjectPortFix:
		return s.tr.T("cmd_project_portabilityFix"), true
	case ide.CmdSettingsOpen:
		return s.tr.T("cmd_settings_open"), true
	case ide.CmdToolsWindow:
		return s.tr.T("cmd_tools_window"), true
	}
	return "", false
}

// ---- the portability check ----

func portSeverity(v portable.Severity) toolchain.Severity {
	switch v {
	case portable.Error:
		return toolchain.Error
	case portable.Warning:
		return toolchain.Warning
	}
	return toolchain.Info
}

func portKey(k portable.Kind) string { return "port_" + string(k) }

// portProblems turns the issues into entries of the Problems panel.
func portProblems(is []portable.Issue) []problems.Problem {
	out := make([]problems.Problem, len(is))
	for i, it := range is {
		arg := it.Arg
		if it.Kind == portable.KindCase {
			arg = it.File
		}
		out[i] = problems.Problem{File: it.File, Line: it.Line, Col: it.Col, Severity: portSeverity(it.Severity),
			Message: string(it.Kind) + " " + it.Arg, Tool: "portability", Key: portKey(it.Kind), Arg: arg}
	}
	return out
}

// portCheck scans the project and shows the findings in the Problems panel;
// then, when not nil, runs with them.
func (s *state) portCheck(then func([]portable.Issue)) {
	p := s.ws.Project
	if p == nil || s.ws.Implicit {
		s.status = s.tr.T("status_pack_no_project")
		return
	}
	root := p.Root
	s.status = s.tr.T("status_port_checking")
	s.bg(func() func() {
		is, err := portable.Check(root)
		return func() {
			if err != nil {
				s.status = s.tr.TF("status_port_failed", map[string]any{"Err": s.osErrText(err)})
				return
			}
			s.pk.issues = is
			s.probs.Set(portProblems(is))
			s.panel.reset()
			s.panel.visible = len(is) > 0
			fix := 0
			for _, it := range is {
				if it.Fix != nil {
					fix++
				}
			}
			if len(is) == 0 {
				s.status = s.tr.T("status_port_clean")
			} else {
				s.status = s.tutKeys(s.tr.TF("status_port_found", map[string]any{"N": len(is), "Fix": fix}))
			}
			if then != nil {
				then(is)
			}
		}
	})
}

// issueOf finds the issue a Problems row stands for.
func (s *state) issueOf(p problems.Problem) (portable.Issue, bool) {
	for _, it := range s.pk.issues {
		if it.File == p.File && it.Line == p.Line && it.Col == p.Col && portKey(it.Kind) == p.Key {
			return it, true
		}
	}
	return portable.Issue{}, false
}

// portFixSelected applies the quick fix of the selected problem.
func (s *state) portFixSelected() {
	p, ok := s.probs.Current()
	if !ok || s.ws.Project == nil {
		return
	}
	it, ok := s.issueOf(p)
	if !ok || it.Fix == nil {
		s.status = s.tr.T("status_port_no_fix")
		return
	}
	s.portApply([]portable.Issue{it})
}

func (s *state) portFixAll() {
	if s.ws.Project == nil {
		return
	}
	s.portApply(s.pk.issues)
}

// portApply applies the fixes of issues through the write guard: a file with
// unsaved edits in a tab refuses the whole step, every file about to be
// rewritten goes to the local history first, a clean tab takes the new text,
// and the toast offers the bulk undo (as Replace in Files does).
func (s *state) portApply(issues []portable.Issue) {
	root := s.ws.Project.Root
	var rels, paths []string
	seen := map[string]bool{}
	for _, it := range issues {
		if it.Fix == nil || seen[it.File] {
			continue
		}
		seen[it.File] = true
		rels = append(rels, it.File)
		paths = append(paths, filepath.Join(root, filepath.FromSlash(it.File)))
	}
	before := snapshotRaw(root, rels)
	n := 0
	var ferr error
	err := s.guardedWriteSet(paths, func() error {
		n, ferr = portable.FixAll(root, issues)
		return ferr
	})
	if isWriteRefused(err) {
		return // the guard put the reason on the status line
	}
	u := s.beginBulk("fix", root, false)
	for _, rel := range rels {
		after, e := search.ReadRaw(root, rel)
		old, kept := before[rel]
		if e != nil || !kept || bytes.Equal(after, old) {
			if e == nil && kept {
				continue
			}
			u.lost++
			continue
		}
		u.addFile(rel, old, search.Sum(after))
	}
	if err != nil {
		s.status = s.tr.TF("status_port_fix_failed", map[string]any{"Err": s.osErrText(err)})
		if !u.empty() {
			s.bulkToast(s.status)
		}
		s.reloadProject()
		return
	}
	s.afterPortFix(n)
}

// afterPortFix reloads what the fix changed and checks again.
func (s *state) afterPortFix(n int) {
	s.reloadProject()
	s.portCheck(func([]portable.Issue) { s.bulkToast(s.tr.TF("status_port_fixed", map[string]any{"N": n})) })
}

// ---- export and import ----

func (s *state) projectExport() {
	p := s.ws.Project
	if p == nil || s.ws.Implicit {
		s.status = s.tr.T("status_pack_no_project")
		return
	}
	if !s.saveAllThen(s.projectExport) {
		return
	}
	root, name := p.Root, p.Name
	if name == "" {
		name = filepath.Base(root)
	}
	choose := func() {
		s.ask1(func() (string, error) {
			if s.dlg.saveFile == nil {
				return "", errors.New("no dialog")
			}
			return s.dlg.saveFile(filepath.Base(root) + pzpack.Ext)
		}, func(out string) { s.doExport(root, out, name) })
	}
	s.portCheck(func(is []portable.Issue) {
		bad := 0
		for _, it := range is {
			if it.Severity == portable.Error {
				bad++
			}
		}
		if bad == 0 {
			choose()
			return
		}
		s.showModal(s.tr.T("pack_ask_title"), s.tr.TF("pack_ask_msg", map[string]any{"N": bad}),
			modalBtn{label: s.tr.T("pack_ask_export"), act: choose},
			modalBtn{label: s.tr.T("pack_ask_cancel"), def: true, cancel: true})
	})
}

func (s *state) doExport(root, out, name string) {
	s.status = s.tr.T("status_pack_exporting")
	s.bg(func() func() {
		res, err := pzpack.ExportFile(root, out, name)
		return func() {
			if err != nil {
				s.status = s.tr.TF("status_pack_export_failed", map[string]any{"Err": s.osErrText(err)})
				return
			}
			s.tut.exports++
			s.status = s.tr.TF("status_pack_exported", map[string]any{"File": filepath.Base(out), "Files": len(res.Manifest.Files), "Skipped": len(res.Skipped)})
			s.notifyWritten(out, false)
			s.recordRecent(out, false)
		}
	})
}

func (s *state) projectImport() {
	s.ask1(s.dlg.chooseFile, func(pkg string) {
		s.ask1(s.dlg.chooseFolder, func(dest string) { s.doImport(pkg, dest) })
	})
}

func (s *state) doImport(pkg, dest string) {
	s.status = s.tr.T("status_pack_importing")
	s.bg(func() func() {
		man, err := pzpack.Import(pkg, dest)
		return func() {
			switch {
			case errors.Is(err, pzpack.ErrNotEmpty):
				s.status = s.tr.T("status_pack_not_empty")
			case err != nil:
				s.status = s.tr.TF("status_pack_import_failed", map[string]any{"Err": s.osErrText(err)})
			default:
				s.status = s.tr.TF("status_pack_imported", map[string]any{"Name": man.Name, "Files": len(man.Files)})
				s.openFolderPath(dest)
			}
		}
	})
}

// portMessage words the portability problems.
func (s *state) portMessage(key, arg string) (string, bool) {
	args := map[string]any{"Value": arg}
	switch key {
	case "port_absolute":
		return s.tr.TF("port_absolute", args), true
	case "port_drive":
		return s.tr.TF("port_drive", args), true
	case "port_home":
		return s.tr.TF("port_home", args), true
	case "port_tool":
		return s.tr.TF("port_tool", args), true
	case "port_escape":
		return s.tr.TF("port_escape", args), true
	case "port_backslash":
		return s.tr.TF("port_backslash", args), true
	case "port_case":
		return s.tr.TF("port_case", args), true
	case "port_name":
		return s.tr.TF("port_name", args), true
	case "port_symlink":
		return s.tr.TF("port_symlink", args), true
	case "port_program":
		return s.tr.TF("port_program", args), true
	case "port_eol":
		return s.tr.TF("port_eol", args), true
	case "port_eolattrs":
		return s.tr.T("port_eolattrs"), true
	case "port_more":
		return s.tr.T("port_more"), true
	}
	return "", false
}

// crashReportToast is the key of the message about a crash of the last run.
const crashReportToast = "crash-last-run"

// crashReport says that the last run closed unexpectedly, with an action that
// opens crash.log (R65E-P6).
func (s *state) crashReport(path string) {
	s.notify(notice{kind: toastWarning, key: crashReportToast, sticky: true, text: s.tr.T("crash_last_run"),
		acts: []toastAct{{label: s.tr.T("crash_open_log"), primary: true, act: func() { s.openPath(path) }}}})
}
