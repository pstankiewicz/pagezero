package ui

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/fsutil"
	"pagezero/internal/machine"
	"pagezero/internal/prgimport"
	"pagezero/internal/prginfo"
	"pagezero/internal/prgtrace"
	"pagezero/internal/settings"
)

// File > Open .prg as Project: a program file becomes an editable project.
// The user picks the .prg and a folder (a new subfolder when the folder is
// not empty), then one dialog asks for the assembler, the machine and whether
// to trace the program in VICE first. The work runs in the background; the result is
// taken in by pollPRGProject.

// prgProjectJob is what the background work needs.
type prgProjectJob struct {
	path  string // the .prg
	dir   string // the project folder (new or empty)
	opts  prgimport.Options
	trace int // seconds of trace in VICE, 0 for none
	exe   string
	ntsc  bool
	bopts pzbuild.Options
}

// prgProjectResult is what the background work gives back.
type prgProjectResult struct {
	rep *prgimport.Report
	err error
}

// prgProjectState lives in state.
type prgProjectState struct {
	ch   chan prgProjectResult
	busy bool
}

// prgProjectStart asks for the file, the folder and the options.
func (s *state) prgProjectStart() {
	if s.prgp.busy {
		s.status = s.tr.T("prgp_busy")
		return
	}
	s.ask1(s.dlg.chooseFile, func(path string) {
		s.ask1(s.dlg.chooseFolder, func(dir string) {
			s.prgProjectOptions(path, dir)
		})
	})
}

// The choices of the options dialog, in the order they are shown.
var (
	prgAssemblers = []string{prgimport.Builtin, prgimport.ACME, prgimport.Tass64}
	prgMachines   = []string{"", machine.C64.ID, machine.VIC20ID, machine.Plus4ID, machine.C128ID, machine.X16ID}
	prgTraces     = []int{0, 10, 30}
)

// prgDefaultTrace is the seconds of trace the dialog starts with when the
// user has not chosen yet.
const prgDefaultTrace = 10

// prgChoice is the index of v in list, or def when it is not there.
func prgChoice[T comparable](list []T, v T, def int) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return def
}

// prgProjectOptions is the one dialog after the native pickers: assembler,
// machine and, when VICE is set up, the trace. It starts with what the user
// chose last time (kept in the session); Import starts the work.
func (s *state) prgProjectOptions(path, parent string) {
	o := prgimport.Options{Source: filepath.Base(path), Name: prgimport.ProjectName(filepath.Base(path))}
	dir := prgimport.TargetDir(parent, o.Name)
	var asm, mach int
	trace := prgChoice(prgTraces, prgDefaultTrace, 0)
	if s.sess != nil {
		asm = prgChoice(prgAssemblers, s.sess.PRGAssembler, 0)
		mach = prgChoice(prgMachines, s.sess.PRGMachine, 0)
		switch {
		case s.sess.PRGTrace < 0:
			trace = 0
		case s.sess.PRGTrace > 0:
			trace = prgChoice(prgTraces, s.sess.PRGTrace, trace)
		}
	}
	oa := &modalOpt{label: s.tr.T("prgp_pick_asm"), sel: asm, choices: []string{s.tr.T("prgp_asm_builtin"), "ACME", "64tass"}}
	om := &modalOpt{label: s.tr.T("prgp_pick_machine"), sel: mach,
		choices: []string{s.tr.T("prgp_machine_auto"), "C64", "VIC-20", "Plus/4", "C128", "X16"}}
	opts := []*modalOpt{oa, om}
	var ot *modalOpt
	if s.prgViceExe("") != "" {
		ot = &modalOpt{label: s.tr.T("prgp_pick_trace"), sel: trace, choices: make([]string, len(prgTraces))}
		for i, n := range prgTraces {
			ot.choices[i] = s.tr.T("prgp_trace_off")
			if n > 0 {
				ot.choices[i] = s.tr.TF("prgp_trace_n", map[string]any{"N": n})
			}
		}
		opts = append(opts, ot)
	}
	msg := s.tr.TF("prgp_options_msg", map[string]any{"Name": filepath.Base(path), "Dir": dir})
	if ot != nil {
		msg += "\n" + s.tr.T("prgp_trace_help")
	}
	s.showModalOpts(s.tr.T("cmd_file_prgToProject"), msg, opts,
		modalBtn{label: s.tr.T("prgp_import"), def: true, act: func() {
			o.Assembler, o.Machine = prgAssemblers[oa.sel], prgMachines[om.sel]
			n := 0
			if ot != nil {
				n = prgTraces[ot.sel]
			}
			if s.sess != nil {
				s.sess.PRGAssembler, s.sess.PRGMachine = o.Assembler, o.Machine
				if ot != nil {
					s.sess.PRGTrace = n
					if n == 0 {
						s.sess.PRGTrace = -1
					}
				}
				s.touch()
			}
			s.prgProjectRun(path, dir, o, n)
		}},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// prgViceExe is the emulator for a machine ("" for the one the program
// looks like) when the user has VICE set up, else "".
func (s *state) prgViceExe(id string) string {
	if s.lsp.load == nil {
		return ""
	}
	set, err := s.lsp.load()
	if err != nil {
		return ""
	}
	exe, _ := prgViceFor(set, id)
	return exe
}

// prgViceFor resolves the emulator program of a machine ("" is the C64).
func prgViceFor(set settings.Settings, id string) (string, machine.Profile) {
	prof := machine.C64
	if p, ok := machine.Target(id); ok && id != "" {
		prof = p
	}
	if !prof.IsVICE() {
		return "", prof
	}
	exe, err := set.ViceProgram(prof.ID, prof.ViceBinary)
	if err != nil {
		return "", prof
	}
	return exe, prof
}

// prgProjectRun starts the background work.
func (s *state) prgProjectRun(path, dir string, o prgimport.Options, trace int) {
	job := &prgProjectJob{path: path, dir: dir, opts: o, trace: trace}
	var set settings.Settings
	if s.lsp.load != nil {
		if v, err := s.lsp.load(); err == nil {
			set = v
		}
	} else {
		set = settings.Default()
	}
	prog := pzbuild.ResolvePrograms(set)
	job.bopts = pzbuild.Options{Settings: set, Programs: &prog, Compilers: builtin.Compilers()}
	job.exe, _ = prgViceFor(set, o.Machine)
	job.ntsc = set.Emulator.NTSC()
	if job.exe == "" {
		job.trace = 0
	}
	if s.prgp.ch == nil {
		s.prgp.ch = make(chan prgProjectResult, 1)
	}
	s.prgp.busy = true
	s.status = s.tr.TF("prgp_working", map[string]any{"Name": filepath.Base(path)})
	wake := s.wake
	ch := s.prgp.ch
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- prgProjectResult{err: errors.New("internal error")}
			}
			if wake != nil {
				wake()
			}
		}()
		rep, err := runPRGProject(context.Background(), job)
		ch <- prgProjectResult{rep: rep, err: err}
	}()
}

// runPRGProject reads the program, traces it when asked, and imports it.
func runPRGProject(ctx context.Context, j *prgProjectJob) (*prgimport.Report, error) {
	f, err := fsutil.OpenRegular(j.path)
	if err != nil {
		return nil, err
	}
	prg, err := io.ReadAll(io.LimitReader(f, prginfo.MaxSize+1))
	f.Close()
	if err != nil {
		return nil, err
	}
	o := j.opts
	if j.trace > 0 {
		// The machine is needed for the emulator: let the import guess it.
		p, err := prgimport.Convert(prg, o)
		if err != nil {
			return nil, err
		}
		o.Traced = true
		prof, _ := machine.Target(p.Machine)
		exe, _ := prgViceFor(j.bopts.Settings, p.Machine)
		tctx, cancel := context.WithTimeout(ctx, time.Duration(j.trace+120)*time.Second)
		addrs, terr := prgtrace.Run(tctx, j.path, prgtrace.Config{Exe: exe, Machine: prof, NTSC: j.ntsc, Seconds: j.trace})
		cancel()
		if terr != nil {
			o.TraceFailed = true
		}
		o.Executed = addrs
	}
	return prgimport.Import(ctx, prg, j.dir, o, j.bopts)
}

// pollPRGProject takes in the result of the background work.
func (s *state) pollPRGProject() {
	if !s.prgp.busy {
		return
	}
	select {
	case r := <-s.prgp.ch:
		s.prgp.busy = false
		if r.err != nil {
			s.status = s.tr.TF("prgp_error", map[string]any{"Err": s.prgProjectErr(r.err)})
			return
		}
		s.prgProjectDone(r.rep)
	default:
	}
}

// prgProjectErr turns an error of package prgimport into text.
func (s *state) prgProjectErr(err error) string {
	switch {
	case errors.Is(err, prgimport.ErrTooShort):
		return s.tr.T("prgp_err_short")
	case errors.Is(err, prgimport.ErrNoData):
		return s.tr.T("prgp_err_nodata")
	case errors.Is(err, prgimport.ErrTooBig):
		return s.tr.T("prgp_err_big")
	case errors.Is(err, prgimport.ErrDirBusy):
		return s.tr.T("prgp_err_dir")
	}
	return err.Error()
}

// prgProjectDone opens the new project and says how the import went.
func (s *state) prgProjectDone(rep *prgimport.Report) {
	name := filepath.Base(rep.Dir)
	var msg string
	switch w := rep.Project.Warnings; {
	case rep.Verdict.Same && len(w) == 0:
		msg = s.tr.TF("prgp_done_same", map[string]any{"Name": name})
	case len(w) == 0:
		msg = s.tr.TF("prgp_done", map[string]any{"Name": name})
	default:
		msg = s.pluralWith("prgp_done_notes", len(w), map[string]any{"Name": name, "N": len(w), "First": s.prgWarning(w[0])})
	}
	main := rep.Main
	s.openFolderThen(rep.Dir, func() {
		s.status = msg // opening the folder clears the status line
		if od, err := s.openFile(main); err == nil {
			s.show(od)
		}
	})
}

// prgWarning is the translated text of a warning of the import.
func (s *state) prgWarning(w prgimport.Warning) string {
	d := map[string]any{"N": w.N, "Addr": strings.ToUpper(hexAddr(w.Addr))}
	switch w.ID {
	case "wrapped":
		return s.tr.TF("prgp_warn_wrapped", d)
	case "overlap":
		return s.pluralWith("prgp_warn_overlap", w.N, d)
	case "bad_opcode":
		return s.pluralWith("prgp_warn_bad_opcode", w.N, d)
	case "cut_off":
		return s.tr.TF("prgp_warn_cut_off", d)
	case "unknown_jump":
		return s.pluralWith("prgp_warn_unknown_jump", w.N, d)
	case "entry_outside":
		return s.tr.TF("prgp_warn_entry_outside", d)
	case "entry_assumed":
		return s.tr.TF("prgp_warn_entry_assumed", d)
	case "no_entry":
		return s.tr.TF("prgp_warn_no_entry", d)
	case "raw_code":
		return s.pluralWith("prgp_warn_raw_code", w.N, d)
	case "basic_not_exact":
		return s.tr.TF("prgp_warn_basic_not_exact", d)
	case "rebuild_differs":
		return s.tr.TF("prgp_warn_rebuild_differs", d)
	case "rebuild_failed":
		return s.tr.TF("prgp_warn_rebuild_failed", d)
	case "rebuild_skipped":
		return s.tr.TF("prgp_warn_rebuild_skipped", d)
	case "trace_failed":
		return s.tr.TF("prgp_warn_trace_failed", d)
	case "trace_empty":
		return s.tr.TF("prgp_warn_trace_empty", d)
	}
	return w.ID
}

func hexAddr(a uint16) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[a>>12&15], digits[a>>8&15], digits[a>>4&15], digits[a&15]})
}
