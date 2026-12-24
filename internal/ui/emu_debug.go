package ui

import (
	"context"
	"errors"
	"path/filepath"

	"pagezero/internal/debugger"
	"pagezero/internal/emu"
	"pagezero/internal/ide"
)

// Debugging on the built-in emulator (docs/emulator.md): Debug in Built-in
// Emulator, or Debug when the run target is "builtin", builds like Debug and
// runs the program under the debugger on the panel's machine. The debug
// dock, the breakpoints and the editor work as with VICE; what only VICE has
// (rewind, snapshots, the profiler, coverage, the timeline and the VIC
// capture, function timing, drive debugging) is disabled with a reason.

// emuDebugBuiltin starts the machine if needed, shows the panel and starts
// the debug job. fallback lets the controller use VICE for what the
// built-in machine cannot debug (Debug following the run target).
func (s *state) emuDebugBuiltin(fallback bool) {
	if s.recordingBlocks() {
		return
	}
	if s.wsLoaded && s.ws.Project != nil && !s.machineProfile().IsC64() {
		if fallback {
			s.startJob(jobDebug)
			return
		}
		s.status = s.tr.T("emu_c64_only")
		return
	}
	u := &s.emu
	u.dbgFallback = fallback
	if !u.visible {
		s.emuShow()
	}
	if u.sess == nil {
		s.emuStart(func(*emu.Session) { s.startJob(jobDebugBuiltin) })
		return
	}
	s.startJob(jobDebugBuiltin)
}

// emuBuiltinAttach is the controller's attach for the panel's machine. It
// runs on the controller's goroutine and uses only the session's own
// goroutine-safe methods.
func (s *state) emuBuiltinAttach() ide.BuiltinAttach {
	sess := s.emu.sess
	if sess == nil {
		return nil
	}
	return func(ctx context.Context, opt debugger.Options) (ide.DebugSession, ide.Session, error) {
		d, err := emu.Attach(ctx, sess, emu.DebugOptions{Lines: opt.Lines, LineTable: opt.LineTable, Hold: true, RasterLine: opt.RasterLine})
		if err != nil {
			return nil, nil, err
		}
		sess.SetPaused(false)
		return d, d, nil
	}
}

// builtinDebugging reports whether the debug session is on the built-in
// machine.
func (s *state) builtinDebugging() bool { return s.dbgStatus.Active && s.dbgStatus.Builtin }

// builtinOff lists the debugger's commands only VICE has.
func builtinOff(c ide.Command) bool {
	switch c {
	case ide.CmdStepBack, ide.CmdStepBackOver, ide.CmdRunBack, ide.CmdRewindList, ide.CmdUndoLastStep,
		ide.CmdSnapshotSave, ide.CmdSnapshotRestore, ide.CmdSnapshotList,
		ide.CmdMeasureFunction, ide.CmdProfileStart, ide.CmdProfileStop, ide.CmdProfileSnapshot, ide.CmdCoverageStart,
		ide.CmdTimelineCapture, ide.CmdCaptureVICFrame, ide.CmdDebugSwitchTarget:
		return true
	}
	return false
}

// emuDebugFrame follows a debug run on the built-in machine: once it runs,
// the panel's info line names the program folder that is drive 8.
func (s *state) emuDebugFrame() {
	u := &s.emu
	if !u.dbgPending {
		return
	}
	st := s.ctl.Status()
	if st.Busy || st.Kind == ide.KindLaunching {
		return
	}
	u.dbgPending = false
	if st.Kind != ide.KindRunning || !st.Builtin || st.Result == nil {
		return
	}
	s.emuMounted(filepath.Base(st.Result.Output), filepath.Dir(st.Result.Output))
}

// builtinRefusalText is the sentence for a debug start the built-in machine
// refused, or "".
func (s *state) builtinRefusalText(err error) string {
	switch {
	case errors.Is(err, ide.ErrBuiltinBasic):
		return s.tr.T("status_builtin_basic")
	case errors.Is(err, ide.ErrBuiltinNotPRG):
		return s.tr.T("status_builtin_not_prg")
	case errors.Is(err, ide.ErrBuiltinExtension):
		return s.tr.T("status_builtin_extension")
	case errors.Is(err, ide.ErrBuiltinMachine):
		return s.tr.T("emu_c64_only")
	case errors.Is(err, emu.ErrAttached):
		return s.tr.T("status_builtin_attached")
	}
	return ""
}

// builtinFallbackText says why Debug went to VICE although the run target is
// the built-in emulator, or "".
func (s *state) builtinFallbackText(err error) string {
	switch {
	case errors.Is(err, ide.ErrBuiltinBasic):
		return s.tr.T("status_builtin_fb_basic")
	case errors.Is(err, ide.ErrBuiltinNotPRG):
		return s.tr.T("status_builtin_fb_not_prg")
	case errors.Is(err, ide.ErrBuiltinExtension):
		return s.tr.T("status_builtin_fb_extension")
	}
	return ""
}

// rewindOffText is why the debug bar's Step Back does nothing.
func (s *state) rewindOffText(d *ide.Debug) string {
	if d.Builtin() {
		return s.tr.T("why_builtin")
	}
	return s.tr.T("status_rewind_off")
}
