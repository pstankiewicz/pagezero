package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/editor/document"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/ultimate"
	"pagezero/internal/xmega65"
)

func (s *state) registerCommands() {
	s.registerDebugCommands()
	s.disp.On(ide.CmdBuild, func() { s.startJob(jobBuild) })
	s.disp.On(ide.CmdRebuild, func() { s.startJob(jobRebuild) })
	s.disp.On(ide.CmdRebuildAll, func() { s.startJob(jobRebuildAll) })
	s.disp.On(ide.CmdBuildComparePackers, s.comparePackers)
	s.disp.On(ide.CmdPrgExportListing, s.prgExportListing)
	s.disp.On(ide.CmdPrgExportSource, s.prgExportSource)
	s.disp.On(ide.CmdDriveCodeToggle, s.toggleDriveCode)
	s.disp.On(ide.CmdRun, s.runOrBuiltin)
	s.registerEmuCommands()
	s.disp.On(ide.CmdStop, s.stop)
	s.disp.On(ide.CmdRunUltimate, func() { s.startJob(jobUltimate) })
	s.disp.On(ide.CmdTestUltimate, s.testUltimate)
	s.disp.On(ide.CmdCheckUltimate, s.checkUltimate)
	s.hardwareCommands()
	s.disp.On(ide.CmdToggleProblems, s.toggleProblems)
	s.disp.On(ide.CmdProblemsTestsOnly, s.toggleTestsOnly)
	s.disp.On(ide.CmdLSPRestart, s.lspRestart)
	s.disp.On(ide.CmdTogglePreview, s.togglePreview)
	s.disp.On(ide.CmdPreviewOptimize, s.previewOptMenu)
	s.disp.On(ide.CmdNextProblem, func() { s.stepProblem(true) })
	s.disp.On(ide.CmdPrevProblem, func() { s.stepProblem(false) })
}

// discover looks for the project of an argument (a file or a folder) in a
// goroutine: it reads the file system, and startup must not wait for it.
// Without an argument there is nothing to look for.
func (s *state) discover(arg string) {
	s.arg = arg
	if arg == "" {
		s.wsLoaded = true
		return
	}
	ch := make(chan ide.Workspace, 1)
	s.wsCh = ch
	go func() {
		defer func() { _ = recover() }() // a bug here must not take the IDE down
		ch <- ide.Discover(arg)
		s.wake()
	}()
}

// poll takes in what the background goroutines have produced since the last
// frame: the project and the controller's status.
func (s *state) poll() {
	s.pollPack()
	s.pollXT()
	if s.histPeek().TakeDamaged() {
		s.notify(notice{kind: toastWarning, key: "hist-damaged", text: s.tr.T("hist_damaged_toast")})
	}
	if s.wsCh != nil {
		select {
		case ws := <-s.wsCh:
			s.wsCh = nil
			s.applyWorkspace(ws)
			s.touch()
		default:
		}
	}
	s.pollDebug()
	s.pollApply()
	s.sweepEncRunDirs()
	if err := s.ctl.MemoryError(); err != nil {
		if errors.Is(err, ide.ErrNoSession) {
			s.status = s.tr.T("gfx_live_no_session")
		} else {
			s.status = s.tr.TF("gfx_live_error", map[string]any{"Err": s.liveWriteText(err)})
		}
	}
	st := s.ctl.Status()
	s.guidePoll(st)
	s.tutPoll(st)
	if st.Seq == s.seq {
		s.oneShotNote = ""
		return
	}
	s.seq = st.Seq
	if st.Kind != s.lastKind {
		s.lastKind = st.Kind
		switch st.Kind {
		case ide.KindBuilt, ide.KindBuildFailed:
			// The build wrote its output: show it in the explorer.
			s.expRefresh()
		}
	}
	if st.DiagSeq != s.diagSeq {
		s.diagSeq = st.DiagSeq
		s.probs.Set(st.Diagnostics)
		s.buildSq.set(s, st.Diagnostics)
		s.probCols = nil
		if st.Kind == ide.KindBuildFailed && s.probs.Filtered() {
			s.probs.SetFilter(nil) // a failed build must not hide its errors
		}
		s.panel.reset()
		switch {
		case st.Errors > 0 && !s.panel.visible:
			s.panel.visible, s.panel.auto = true, true
		case st.Errors == 0 && st.Kind == ide.KindBuilt && s.panel.auto:
			// The build that opened the panel is fixed: close it unless the
			// user has used it since.
			s.panel.visible, s.panel.auto = false, false
		}
		if st.Kind == ide.KindBuildFailed && st.Errors > 0 {
			s.stepProblem(true) // the caret goes to the first error
		}
	}
	if txt := s.describe(st); !s.sameDebugText(st, txt) {
		s.status = txt
	}
	if s.oneShotNote != "" {
		s.status, s.oneShotNote = s.oneShotNote, ""
	}
	s.statusPoll(st)
	s.gameTestPoll(st)
	if !st.Busy {
		s.applyAsk = false // only the outcome of the command asks
	}
	s.xtNoteStatus(st)
	if st.Kind == ide.KindNoVice {
		s.viceRunFailed()
	}
	s.buildToast(st)
	s.runtimePoll(st)
	if st.Kind == ide.KindError && errors.Is(st.Err, pzbuild.ErrNeedsTrust) {
		s.askTrustToBuild(errors.Is(st.Err, pzbuild.ErrNeedsTrustTRSE), errors.Is(st.Err, pzbuild.ErrNeedsTrustProg8))
	}
}

// applyWorkspace is called on the UI goroutine when discovery is done.
func (s *state) applyWorkspace(ws ide.Workspace) {
	if dir := s.trustAskDir; dir != "" {
		s.trustAskDir = ""
		defer s.askTrustAtOpen(dir, ws)
	}
	if f := s.afterLoad; f != nil {
		s.afterLoad = nil
		defer f()
	}
	s.ws, s.wsLoaded = ws, true
	s.tbar.pin, s.tbar.ultimate = "", false // the choices of the selector are per project
	s.sbar.mem, s.sbar.noResult = memRange{}, true
	s.sbar.branchDirty = true
	root := s.workspaceRoot(ws, s.arg)
	s.emuProjectChanged(root)
	s.noteFolderBackups(root)
	rs := s.sess.Workspace(root)
	var open []string
	if rs != nil {
		open = rs.Expanded
	}
	s.setExplorerRoot(root, open)
	if root != "" {
		s.sess.Last = root
		s.recordRecent(root, true)
	}
	s.ctl.Breakpoints.SetProject(ws.Project) // its drive code makes drive breakpoints
	s.gfxKinds = nil
	if rs != nil && len(rs.GfxKinds) > 0 {
		s.gfxKinds = make(map[string]string, len(rs.GfxKinds))
		for k, v := range rs.GfxKinds {
			s.gfxKinds[k] = v
		}
	}
	if rs != nil {
		s.ctl.Breakpoints.Restore(rs.Breakpoints)
		s.ctl.Watches.Restore(rs.Watches)
		s.ctl.Bookmarks.Restore(rs.Bookmarks)
		s.ctl.DataMarks.Restore(rs.DataMarks)
		s.view = rs.DebugView
		s.tbar.pin, s.tbar.ultimate = rs.Target, rs.RunUltimate
		s.dockLast = [numGroups]dockTab{}
		if rs.DebugView != nil {
			s.applyPanels(rs.DebugView.Panels)
		}
	}
	restored := rs != nil && s.isPristine() && s.restoreTabs(rs)
	if ws.Err != nil {
		s.status = s.tr.TF("error_project", map[string]any{"Dir": ws.Root})
		s.probs.Set(projectProblems(ws.Err))
		// One click to the file, at the mistake: the project is not loaded,
		// so the path comes from the folder.
		var acts []toastAct
		if isTomlErr(ws.Err) { // an unreadable folder has no file to open
			file := filepath.Join(ws.Root, project.FileName)
			line, col := tomlErrPos(ws.Err, s.readTomlFile(ws.Root))
			acts = []toastAct{{
				label: s.tr.T("toml_open_action"), primary: true,
				act: func() {
					if s.openPath(file) {
						if t := s.fgroup().cur(); t != nil && t.od != nil {
							gotoPos(t.ed, line-1, col)
						}
					}
				},
			}}
		}
		s.notify(notice{kind: toastError, key: "toml-edit", text: s.status, acts: acts})
		s.panel.reset()
		s.panel.visible = true
		return
	}
	if ws.File == "" {
		return
	}
	switch {
	case restored && s.argExplicit:
		// The user named a file or project: show it among the restored tabs.
		if od, err := s.openFile(ws.File); err == nil {
			s.show(od)
		}
	case restored:
		// The remembered tabs stay as they were.
	case s.isPristine() && s.cur.doc.Path == "":
		// A project folder: show its first source, unless the user has
		// begun working in the meantime.
		if od, err := s.openFile(ws.File); err != nil {
			s.status = s.tr.TF("error_open", map[string]any{"Name": ws.File, "Err": s.osErrText(err)})
		} else {
			s.replacePristine(od)
			s.show(od)
			s.status = ""
		}
	}
}

// projectProblems turns a project loading error into problems of
// pagezero.toml.
func projectProblems(err error) []problems.Problem {
	var ve *project.ValidationError
	if errors.As(err, &ve) {
		ps := make([]problems.Problem, len(ve.Issues))
		for i, is := range ve.Issues {
			ps[i] = problems.Problem{File: project.FileName, Severity: toolchain.Error, Message: is.String(), Tool: "pagezero", Key: is.Key, Arg: is.Arg, Line: is.Line, Col: is.Col}
		}
		return ps
	}
	return []problems.Problem{{File: project.FileName, Severity: toolchain.Error, Message: err.Error(), Tool: "pagezero"}}
}

// What startJob does with the project.
type jobKind int

const (
	jobBuild jobKind = iota
	jobRun
	jobDebug
	jobUltimate
	jobRebuild    // build the target again even when nothing changed
	jobRebuildAll // build every target of the project again
	jobHardware   // build, then send to real hardware (hardware.go)
	// jobDebugBuiltin debugs on the built-in emulator's machine
	// (emu_debug.go); the machine must exist.
	jobDebugBuiltin
)

// startJob saves the open files and starts a build, a build and run, or a
// build and debug.
func (s *state) startJob(kind jobKind) { s.startJobNet(kind, false) }

// mega65GOOS is the system the MEGA65 debugger's warning is shown for;
// tests force another.
var mega65GOOS = runtime.GOOS

// mega65NetWarning shows, before a MEGA65 debug start on Windows (once per
// run of the IDE: Continue is remembered until the IDE ends), that
// Xemu's monitor port is reachable from the local network while debugging
// (Xemu binds it on all interfaces; the owner approved this exception to
// the 127.0.0.1 rule with this warning). Continue runs then. It reports
// whether the warning is shown.
func (s *state) mega65NetWarning(kind jobKind, then func()) bool {
	if kind != jobDebug || s.mega65Warned || s.ws.Project == nil || !xmega65.NetworkExposed(mega65GOOS) {
		return false
	}
	if m, ok := s.ws.Project.MachineProfile(); !ok || m.Emulator != machine.EmulatorMEGA65 {
		return false
	}
	s.showModal(s.tr.T("mega65_net_title"), s.tr.T("mega65_net_message"),
		modalBtn{label: s.tr.T("mega65_net_continue"), act: func() { s.mega65Warned = true; then() }},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true, def: true})
	return true
}

// recordingBlocks is the one guard of every start of a build or an emulator:
// while a game test is recorded the recorder owns the emulator, so nothing
// else may start one. It says so in the status line and reports true.
func (s *state) recordingBlocks() bool {
	if s.gt.rec == nil {
		return false
	}
	s.status = s.tr.T("why_recording")
	return true
}

// startJobNet is startJob; netOK says the user accepted the MEGA65
// debugger's network port for this start.
func (s *state) startJobNet(kind jobKind, netOK bool) {
	if s.recordingBlocks() {
		return
	}
	switch {
	case !s.wsLoaded:
		s.status = s.tr.T("status_loading_project")
		return
	case s.ws.Project == nil:
		if !s.offerProjectFile(kind) {
			s.status = s.tr.T("status_no_target")
		}
		return
	}
	s.xt.retry.on = false // a new start replaces a job that waited for a tool
	if !s.saveAllThen(func() { s.startJobNet(kind, netOK) }) {
		return
	}
	if !netOK && s.mega65NetWarning(kind, func() { s.startJobNet(kind, true) }) {
		return
	}
	if kind == jobDebugBuiltin && s.emu.sess == nil {
		s.emuDebugBuiltin(s.emu.dbgFallback) // the machine starts first
		return
	}
	job := ide.Job{MEGA65Network: netOK, Project: s.ws.Project, Target: s.buildTarget(), Run: kind == jobRun, Debug: kind == jobDebug || kind == jobDebugBuiltin, Ultimate: kind == jobUltimate,
		Hardware: s.hwJobKind(kind), HWFolder: s.hw.folder,
		Rebuild: kind == jobRebuild || kind == jobRebuildAll, RebuildAll: kind == jobRebuildAll,
		Trusted: s.trustedBy(s.ws.Project.Root) != ""}
	if kind == jobDebugBuiltin {
		job.Builtin, job.BuiltinFallback = s.emuBuiltinAttach(), s.emu.dbgFallback
	}
	s.lastJob = kind
	if err := s.ctl.Start(job); err != nil {
		if errors.Is(err, ide.ErrBusy) {
			s.status = s.tr.T("status_build_busy")
		} else {
			s.status = s.tr.TF("status_build_error", map[string]any{"Err": s.compilerErrText(err)})
		}
		return
	}
	s.emu.dbgPending = kind == jobDebugBuiltin
	s.poll() // show "building" at once
}

// saveAll writes every changed item of the unsaved-work registry that has a
// file (documents, graphics, hex and disk tabs, effects): a build reads the
// files from disk, and an include may be open in the background. Every
// document goes through saveDoc, so each one asks what a single Save asks;
// the first question or error stops the walk, and the answer resumes the
// flow in s.ext.then.
func (s *state) saveAll() bool {
	for _, w := range s.unsavedItems() {
		if !w.Dirty() {
			continue
		}
		if !w.Save(nil) { // an Untitled item is skipped (reported as done)
			return false // a question or an error; the answer resumes the flow
		}
	}
	return true
}

// testUltimate checks the connection to the Ultimate of the settings.
func (s *state) testUltimate() {
	if err := s.ctl.TestUltimate(); err != nil {
		s.status = s.tr.T("status_build_busy")
		return
	}
	s.poll()
}

// checkUltimate resets the Ultimate, runs a tiny program and checks it ran.
func (s *state) checkUltimate() {
	if err := s.ctl.CheckUltimate(); err != nil {
		s.status = s.tr.T("status_build_busy")
		return
	}
	s.poll()
}

func (s *state) stop() {
	if !s.ctl.Stop() {
		s.status = s.tr.T("status_nothing_running")
	}
}

// describe turns the controller's status into the status bar message.
func (s *state) describe(st ide.Status) string {
	switch st.Kind {
	case ide.KindBuilding:
		return s.tr.TF("status_building", map[string]any{"Name": st.Target})
	case ide.KindBuilt:
		r := st.Result
		data := map[string]any{
			"Name": st.Target, "Size": r.Size, "Addr": fmt.Sprintf("%04X", r.LoadAddress), "Warnings": st.Warnings,
		}
		if r.Language == project.LangDisk && r.Tool == "tape" {
			data["Files"] = r.Files
			if st.Warnings > 0 {
				return s.tr.TF("status_build_tape_warnings", data)
			}
			return s.tr.TF("status_build_tape", data)
		}
		if r.Language == project.LangDisk || r.Language == project.LangForth || r.Language == project.LangLogo || r.Language == project.LangComal || r.Language == project.LangPascal {
			data["Files"], data["Free"] = r.Files, r.BlocksFree
			if st.Warnings > 0 {
				return s.tr.TF("status_build_disk_warnings", data)
			}
			return s.tr.TF("status_build_disk", data)
		}
		if r.Language == project.LangCart {
			data["Banks"] = r.Banks
			if st.Warnings > 0 {
				return s.tr.TF("status_build_crt_warnings", data)
			}
			return s.tr.TF("status_build_crt", data)
		}
		if r.PackedFrom > 0 {
			data["From"], data["To"] = r.PackedFrom, r.PackedTo
			data["Percent"] = packPercent(r.PackedFrom, r.PackedTo)
			switch {
			case r.Skipped:
				return s.tr.TF("status_build_uptodate_packed", data)
			case st.Warnings > 0:
				return s.tr.TF("status_build_packed_warnings", data)
			}
			return s.tr.TF("status_build_packed", data)
		}
		if m := r.BasicMemory; m != nil && !r.Skipped {
			data["Free"] = m.Free
			if m.Free < 0 { // an uncertain estimate: say it as "over", not as a negative number
				data["Over"] = -m.Free
				if st.Warnings > 0 {
					return s.tr.TF("status_build_basic_over_warnings", data)
				}
				return s.tr.TF("status_build_basic_over", data)
			}
			if st.Warnings > 0 {
				return s.tr.TF("status_build_basic_warnings", data)
			}
			return s.tr.TF("status_build_basic", data)
		}
		switch {
		case r.Skipped:
			return s.tr.TF("status_build_uptodate", data)
		case st.Warnings > 0:
			return s.tr.TF("status_build_ok_warnings", data)
		}
		return s.tr.TF("status_build_ok", data)
	case ide.KindBuildFailed:
		return s.tr.TF("status_build_failed", map[string]any{"Errors": st.Errors})
	case ide.KindCancelled:
		return s.tr.T("status_build_cancelled")
	case ide.KindError:
		if errors.Is(st.Err, ide.ErrMEGA65MonitorLost) {
			return s.tr.T("status_mega65_monitor_lost")
		}
		if errors.Is(st.Err, ide.ErrVICEMonitorLost) {
			return s.tr.T("status_vice_monitor_lost")
		}
		// A failure after the build is not a build error (audit 48, A48-P7).
		var nd *ide.NoDebugError
		if errors.As(st.Err, &nd) {
			data := s.runKeys()
			data["Name"] = nd.Name
			return s.tr.TF("status_no_debug", data)
		}
		var se *ide.SettingsError
		if errors.As(st.Err, &se) {
			return s.tr.TF("status_settings_error", map[string]any{"Path": se.Path, "Err": firstLine(se.Err)})
		}
		if m := s.builtinRefusalText(st.Err); m != "" {
			return m
		}
		var re *ide.RunError
		if errors.As(st.Err, &re) {
			if m, ok := s.preloadRunStatus(re.Err); ok {
				return m
			}
			return s.tr.TF("status_run_error", map[string]any{"Err": s.viceErrText(re.Err)})
		}
		return s.tr.TF("status_build_error", map[string]any{"Err": s.compilerErrLine(st.Err)})
	case ide.KindLaunching:
		if st.Builtin {
			return s.tr.T("status_builtin_launching")
		}
		if st.MEGA65 {
			return s.tr.T("status_mega65_launching")
		}
		if st.X16 {
			return s.tr.T("status_x16_launching")
		}
		if st.SysWaiting {
			return s.tr.T("status_sys_waiting")
		}
		if st.ReleaseFailed {
			return s.tr.T("status_release_failed")
		}
		return s.tr.T("status_launching")
	case ide.KindRunning:
		if st.MEGA65 && st.MEGA65Onboarding {
			return s.tr.T("status_mega65_onboarding")
		}
		if st.Debug.Active {
			if st.SysWaiting {
				return s.tr.T("status_sys_waiting")
			}
			// Advice about the start is for a program that runs; once it is
			// stopped the stop reason is what matters (audit 60c, B3).
			if st.NoStart && st.Debug.State != debugger.Stopped {
				return s.runningText(st) + " " + s.describeDebug(st.Debug)
			}
			if st.SysStarted {
				// Said once, with the first status of the session.
				args := map[string]any{"Hex": fmt.Sprintf("%04X", st.SysStart), "Dec": st.SysStart}
				return s.tr.TF("status_debug_started_sys", args) + " " + s.describeDebug(st.Debug)
			}
			if m := s.builtinFallbackText(st.BuiltinWhy); m != "" && st.Debug.State != debugger.Stopped {
				return m + " " + s.describeDebug(st.Debug)
			}
			return s.describeDebug(st.Debug)
		}
		if st.MEGA65 {
			return s.tr.T("status_mega65_running")
		}
		if st.X16 {
			return s.x16RunText(st)
		}
		return s.runningText(st)
	case ide.KindStopped:
		return s.tr.T("status_stopped")
	case ide.KindExited:
		if st.Builtin {
			return s.tr.T("status_builtin_ended")
		}
		if st.MEGA65 {
			return s.tr.T("status_mega65_exited")
		}
		if st.X16 {
			return s.tr.T("status_x16_exited")
		}
		return s.tr.T("status_vice_exited")
	case ide.KindCrashed:
		if st.MEGA65 {
			return s.tr.TF("status_mega65_failed", map[string]any{"Err": firstLine(st.Err)})
		}
		if st.X16 {
			return s.tr.TF("status_x16_failed", map[string]any{"Err": firstLine(st.Err)})
		}
		if txt, ok := s.viceStartText(st.Err); ok {
			return txt
		}
		return s.tr.TF("status_vice_failed", map[string]any{"Err": firstLine(st.Err)})
	case ide.KindSending:
		return s.tr.T("status_ultimate_sending")
	case ide.KindSent:
		switch st.Sent {
		case ultimate.KindCRT:
			return s.tr.T("status_ultimate_sent_crt") + s.passwordNote(st)
		case ultimate.KindDisk:
			return s.tr.T("status_ultimate_sent_disk") + s.passwordNote(st)
		}
		return s.tutKeys(s.tr.T("status_ultimate_sent")) + s.passwordNote(st)
	case ide.KindUltimateFailed:
		return s.tr.TF("status_ultimate_failed", map[string]any{"Err": s.ultimateErr(st.Err)}) + s.passwordNote(st)
	case ide.KindTesting:
		return s.tr.T("status_ultimate_testing")
	case ide.KindTestOK:
		return s.tr.TF("status_ultimate_ok", map[string]any{"Version": st.Version}) + s.passwordNote(st)
	case ide.KindChecking:
		return s.tr.T("status_ultimate_checking")
	case ide.KindCheckOK:
		return s.tr.TF("status_ultimate_check_ok", map[string]any{"Version": st.Version}) + s.passwordNote(st)
	case ide.KindNoUltimate:
		return s.tr.T("status_no_ultimate")
	case ide.KindNoVice:
		path := st.SettingsPath
		if path == "" {
			path = "settings.toml"
		}
		if st.MEGA65 {
			return s.tr.TF("status_no_xmega65", map[string]any{"Key": st.SettingsKey, "Path": path})
		}
		if st.X16 {
			return s.tr.TF("status_no_x16emu", map[string]any{"Key": st.SettingsKey, "Path": path})
		}
		return s.tr.TF("status_no_vice", map[string]any{"Key": st.SettingsKey, "Path": path})
	case ide.KindReloadRefused:
		return s.describeVice(st)
	case ide.KindReloaded, ide.KindReloadFailed,
		ide.KindSnapshotSaved, ide.KindSnapshotRestored, ide.KindSnapshotFailed:
		if st.Debug.Active && st.Debug.Stopped() {
			return s.describeDebug(st.Debug)
		}
		return s.describeVice(st)
	case ide.KindBadSIDChips:
		return s.tr.TF("status_sid_chips", map[string]any{"Why": s.chipErrText(st.Err)})
	case ide.KindNotC64:
		return s.tr.TF("status_not_c64", map[string]any{"Name": st.DialectName, "Machine": st.DialectMachine, "Project": st.MachineName})
	case ide.KindC64Only:
		data := map[string]any{"Name": st.DialectName, "Machine": st.MachineName}
		switch st.C64Only {
		case ide.C64OnlyDialect:
			return s.tr.TF("status_c64_only_dialect", data)
		case ide.C64OnlyBasicDebug:
			return s.tr.TF("status_c64_only_basic_debug", data)
		case ide.C64OnlyNotPRG:
			if st.MEGA65 {
				return s.tr.TF("status_mega65_not_prg", data)
			}
			return s.tr.TF("status_x16_not_prg", data)
		case ide.C64OnlyComma:
			return s.tr.T("status_x16_comma")
		case ide.C64OnlyOpenROMs:
			return s.tr.T("status_mega65_openroms")
		case ide.C64OnlyMEGA65Net:
			return s.tr.T("status_mega65_net_refused")
		case ide.C64OnlyHardware:
			return s.tr.TF("status_c64_only_hardware", data)
		}
		return s.tr.TF("status_c64_only_ultimate", data)
	case ide.KindHardware:
		return s.hwText(st.HW)
	case ide.KindNoDialect:
		data := map[string]any{"Name": st.DialectName, "Why": s.dialectWhy(st.DialectWhy)}
		if st.MEGA65 && st.DialectWhy == "" {
			return s.tr.TF("status_no_mega65_rom", data)
		}
		if st.DialectWhy != "" {
			return s.tr.TF("status_no_dialect_bad", data)
		}
		return s.tr.TF("status_no_dialect", data)
	}
	return ""
}

// x16RunText is the status of a run in x16emu: a plain run, or a debug run
// in x16emu's own debugger, which PageZero does not drive.
func (s *state) x16RunText(st ide.Status) string {
	switch {
	case st.X16Debug && st.X16HasAt:
		return s.tr.TF("status_x16_debug_at", map[string]any{"Addr": fmt.Sprintf("%04X", st.X16DebugAt)})
	case st.X16Debug:
		return s.tr.T("status_x16_debug")
	}
	return s.tr.T("status_x16_running")
}

// packPercent is the size after packing as a share of the size before, rounded
// to a whole percent ("62" for 1000 packed to 620 bytes).
func packPercent(from, to int) int {
	if from <= 0 {
		return 0
	}
	return (to*100 + from/2) / from
}

// passwordNote is a sentence (with a leading space) about where the Ultimate
// password is kept, when that is news or a problem; empty otherwise.
func (s *state) passwordNote(st ide.Status) string {
	switch {
	case st.PasswordWarn:
		return " " + s.tr.T("ultimate_note_store_failed")
	case st.Password == settings.PasswordMigrated:
		return " " + s.tr.T("ultimate_note_migrated")
	case st.Password == settings.PasswordInFile:
		return " " + s.tr.T("ultimate_note_in_file")
	}
	return ""
}

// ultimateErr is the reason an Ultimate call failed, in the UI's language
// where the error is one of the known ones.
func (s *state) ultimateErr(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ultimate.ErrUnauth):
		return s.tr.T("ultimate_err_password")
	case errors.Is(err, ultimate.ErrTimeout):
		return s.tr.T("ultimate_err_timeout")
	case errors.Is(err, ultimate.ErrTooLarge):
		return s.tr.T("ultimate_err_too_large")
	case errors.Is(err, ultimate.ErrBadFile):
		return s.tr.T("ultimate_err_bad_file")
	case errors.Is(err, ultimate.ErrRedirected):
		return s.tr.T("ultimate_err_redirect")
	case errors.Is(err, ultimate.ErrBigAnswer):
		return s.tr.T("ultimate_err_big_answer")
	case errors.Is(err, ultimate.ErrNoPrompt):
		return s.tr.T("ultimate_err_no_prompt")
	case errors.Is(err, ultimate.ErrNoAddress):
		return s.tr.T("ultimate_err_no_address")
	case errors.Is(err, ultimate.ErrCheckFailed):
		return s.tr.T("ultimate_err_check_failed")
	case errors.Is(err, ultimate.ErrRefused):
		return s.tr.T("ultimate_err_refused")
	case errors.Is(err, ultimate.ErrNoHost):
		return s.tr.T("ultimate_err_no_host")
	case errors.Is(err, ultimate.ErrNotLocal):
		return s.tr.T("ultimate_err_not_local")
	case errors.Is(err, ultimate.ErrBadPort):
		return s.tr.T("ultimate_err_bad_port")
	case errors.Is(err, ultimate.ErrBadAddress):
		return s.tr.T("ultimate_err_bad_address")
	case errors.Is(err, ultimate.ErrNetwork):
		return s.tr.T("ultimate_err_network")
	}
	var se *ultimate.StatusError
	if errors.As(err, &se) {
		return s.tr.TF("ultimate_err_status", map[string]any{"Code": se.Code})
	}
	return s.tr.T("ultimate_err_other")
}

// firstLine is the first line of an error, bounded: errors from tools can be
// long and have several lines, and the status bar has one.
// compilerErrLine is the first line of err, in the UI's language when err says
// that a C compiler or one of its parts is missing.
func (s *state) compilerErrLine(err error) string {
	if txt, ok := s.compilerProblemText(err); ok {
		return txt
	}
	return firstLine(err)
}

func firstLine(err error) string {
	if err == nil {
		return ""
	}
	l := err.Error()
	if i := strings.IndexByte(l, '\n'); i >= 0 {
		l = l[:i]
	}
	if r := []rune(l); len(r) > 200 {
		l = string(r[:200]) + "…"
	}
	return l
}

func (s *state) toggleProblems() {
	s.panel.auto = false
	s.panel.visible = !s.panel.visible
	if s.panel.visible {
		s.panel.focusReq = true
	} else {
		s.focus = true
	}
}

// stepProblem goes to the next or previous problem, wrapping round.
func (s *state) stepProblem(next bool) {
	var p problems.Problem
	var ok bool
	if next {
		p, ok = s.probs.Next()
	} else {
		p, ok = s.probs.Prev()
	}
	if !ok {
		return
	}
	s.panel.reveal(s.probs.Selected())
	s.jump(p)
}

// afterPanel handles what the panel reported while it was laid out.
func (s *state) afterPanel(gtx layout.Context) {
	if s.panel.closeReq {
		s.panel.closeReq = false
		s.panel.visible, s.panel.auto = false, false
		s.focus = true
		gtx.Execute(op.InvalidateCmd{})
	}
	if s.panel.fixReq {
		s.panel.fixReq = false
		s.panelQuickFix()
		gtx.Execute(op.InvalidateCmd{})
	}
	if s.panel.copyReq {
		s.panel.copyReq = false
		s.panelCopy(false)
		gtx.Execute(op.InvalidateCmd{})
	}
	if s.panel.menuReq {
		s.panel.menuReq = false
		s.panelMenu(s.panel.org.Add(s.panel.menuAt))
		gtx.Execute(op.InvalidateCmd{})
	}
	if i := s.panel.activated; i >= 0 {
		s.panel.activated = -1
		s.probs.Select(i)
		if p, ok := s.probs.Current(); ok && s.jump(p) {
			s.explainProblem(p)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// panelQuickFix is Quick Fix with the keyboard in the Problems panel: it
// acts on the selected row, not on the caret's line. A portability issue is
// fixed at once; any other row is shown in the editor and its fixes are
// offered there.
func (s *state) panelQuickFix() {
	p, ok := s.probs.Current()
	if !ok {
		s.status = s.tr.T("assist_no_fix")
		return
	}
	if it, ok := s.issueOf(p); ok && it.Fix != nil {
		s.portFixSelected()
		return
	}
	if s.jump(p) {
		s.quickFixAtCaret()
	}
}

// jump shows the place of a problem in the editor, opening its file.
func (s *state) jump(p problems.Problem) bool {
	abs, ok := s.scriptProblemPath(p)
	if !ok {
		abs, ok = s.snippetProblemPath(p)
	}
	if !ok {
		abs, ok = s.macroProblemPath(p)
	}
	if !ok {
		if p.File == "" || s.ws.Project == nil {
			return false
		}
		var err error
		abs, err = s.ws.Project.Resolve(p.File)
		if err != nil {
			s.status = s.tr.TF("error_open", map[string]any{"Name": p.File, "Err": s.osErrText(err)})
			return false
		}
	}
	od, err := s.openFile(abs)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": p.File, "Err": s.osErrText(err)})
		return false
	}
	s.show(od)
	if p.Line <= 0 {
		return true
	}
	ed := s.ed // the focused group's view of od
	buf := od.doc.Buf
	line := min(p.Line, buf.Lines()) - 1
	off := buf.LineStart(line)
	end := buf.LineEnd(line)
	if p.Col > 1 {
		off = min(off+p.Col-1, end)
		for off > buf.LineStart(line) && off < end && buf.ByteAt(off)&0xc0 == 0x80 {
			off-- // not inside a UTF-8 sequence
		}
	}
	ed.SetCaret(off)
	return true
}

// openFile returns the open document for a file, opening it when needed.
func (s *state) openFile(path string) (*openDoc, error) {
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	for _, d := range s.docs {
		if d.doc.Path == "" {
			continue
		}
		if ds, err := os.Stat(d.doc.Path); err == nil && os.SameFile(st, ds) {
			return d, nil
		}
	}
	doc, err := document.Open(path)
	if err != nil {
		return nil, err
	}
	if doc.NotText != "" {
		s.notTextNotice(doc)
	}
	return s.add(doc), nil
}

// notTextNotice tells that a file opened read-only because a text save would
// change its bytes, and offers the hex tab.
func (s *state) notTextNotice(doc *document.Document) {
	path := doc.Path
	s.status = s.notTextMsg(doc)
	s.notify(notice{kind: toastWarning, key: "not-text:" + path, text: s.status, acts: []toastAct{{
		label: s.tr.T("notext_open_hex"), primary: true,
		act: func() { s.openBin(path, false) },
	}}})
}

// curNotText is the document of the shown tab when its file is not text
// (read-only, never written back), else nil.
func (s *state) curNotText() *document.Document {
	if t := s.fgroup().cur(); t != nil && t.od != nil && t.od.doc.NotText != "" {
		return t.od.doc
	}
	return nil
}

// notTextMsg says why the document is read-only.
func (s *state) notTextMsg(doc *document.Document) string {
	args := map[string]any{"Name": doc.Name()}
	switch doc.NotText {
	case "utf16":
		return s.tr.TF("notext_utf16", args)
	case "utf32":
		return s.tr.TF("notext_utf32", args)
	}
	return s.tr.TF("notext_nul", args)
}

// dialectWhy says in words why a BASIC extension image is unusable.
func (s *state) dialectWhy(code string) string {
	switch code {
	case settings.DialectWhyRelative:
		return s.tr.T("status_dialect_why_relative")
	case settings.DialectWhyUnreadable:
		return s.tr.T("status_dialect_why_unreadable")
	case settings.DialectWhyNotFile:
		return s.tr.T("status_dialect_why_not_file")
	case settings.DialectWhyTooBig:
		return s.tr.T("status_dialect_why_too_big")
	case settings.DialectWhyEmpty:
		return s.tr.T("status_dialect_why_empty")
	}
	return code
}

// runningText is the status of a plain run: where a program without a BASIC
// SYS line was started, or what to do when it was not.
func (s *state) runningText(st ide.Status) string {
	args := map[string]any{"Hex": fmt.Sprintf("%04X", st.SysStart), "Dec": st.SysStart}
	switch {
	case st.SysStarted:
		return s.tr.TF("status_started_sys", args)
	case st.NoStart && st.SysUnder:
		return s.tr.TF("status_sys_under", args)
	case st.NoStart && st.SysStart != 0:
		return s.tr.TF("status_sys_not_in_memory", args)
	case st.NoStart:
		return s.tr.T("status_no_start")
	}
	return s.tr.T("status_running")
}

// sameDebugText reports a status event of a running debug session that says
// what the last one did ("Debugging: running." again, from a late state
// event). It must not wipe the message a command put in the status bar in
// between, such as "There is no snapshot yet." (docs/ux-principles.md: a
// message stays until something new has to be said).
func (s *state) sameDebugText(st ide.Status, txt string) bool {
	if !st.Debug.Active || st.Kind != ide.KindRunning {
		s.lastDescribed = ""
		return false
	}
	same := txt == s.lastDescribed
	s.lastDescribed = txt
	return same
}
