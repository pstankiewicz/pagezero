package ui

import (
	"path/filepath"
	"strconv"
	"strings"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/comal"
	"pagezero/internal/lang/forth"
	"pagezero/internal/lang/logo"
	"pagezero/internal/lang/mcassist"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/langedit"
	"pagezero/internal/m6502"
	"pagezero/internal/project"
)

// The machine code assistant in the editor: assembler and C documents are
// checked by mcassist a moment after the typing stops, through the same
// plumbing as the BASIC assistant (assist.go): underlines, lightbulb, Quick
// Fix, the Problems panel and the help panel. Its run time errors come from
// the watch of a plain run (assistrun.go).

// mcKind says what the machine code assistant checks a document as: "asm",
// "c", or "" for another document.
func mcKind(od *openDoc) string {
	switch od.doc.Lang.ID {
	case "asm":
		return "asm"
	case "c":
		return "c"
	case "forth":
		return "forth"
	case "logo":
		return "logo"
	case "comal":
		return "comal"
	case "pascal":
		return "pascal"
	}
	return ""
}

// mcCheck runs the checks of the document's kind now, on the caller's thread.
func (s *state) mcCheck(od *openDoc, kind string, src []byte) []basic.Finding {
	return mcRun(kind, s.ws.Project, od.doc.Path, src, openFiles{s}, &s.as.scope)
}

// mcRun runs the checks of a kind on a source. It touches no window state:
// the files come from fs, so it can run on a worker.
func mcRun(kind string, p *project.Project, path string, src []byte, fs pzbuild.Files, scope *pzbuild.MachineScope) []basic.Finding {
	if kind == "c" {
		return mcassist.C(src)
	}
	if kind == "forth" {
		return forth.Check(src)
	}
	if kind == "logo" {
		return logo.Check(src)
	}
	if kind == "comal" {
		return comal.Check(src)
	}
	if kind == "pascal" {
		return pascal.Check(src)
	}
	return mcassist.Asm(src, asmOptionsFor(p, path, src, fs, scope))
}

// asmOptions are the options for checking an assembler document. When the
// document belongs to an assembler target, the assistant knows the target's
// assembler and sees all its files together (the names the other files
// define, a CPU directive in one of them): see pzbuild.MachineScope. A file of
// no target is checked for what its own text shows only.
func (s *state) asmOptions(od *openDoc, src []byte) mcassist.AsmOptions {
	return asmOptionsFor(s.ws.Project, od.doc.Path, src, openFiles{s}, &s.as.scope)
}

func asmOptionsFor(p *project.Project, path string, src []byte, fs pzbuild.Files, scope *pzbuild.MachineScope) mcassist.AsmOptions {
	if p == nil || path == "" {
		opt := mcassist.AsmOptions{Complete: true, Dialect: mcassist.Detect(src)}
		if ext := strings.ToLower(filepath.Ext(path)); ext == ".inc" || ext == ".i" {
			opt.Complete = false
		}
		return opt
	}
	cpu, _ := m6502.ParseCPU(pzbuild.MachineCPU(p)) // the 65C02 of an X16 project
	if opt, ok := scope.AsmOptions(p, path, src, fs); ok {
		opt.NotC64 = !p.IsC64()
		opt.CPU = cpu
		return opt
	}
	opt := mcassist.AsmOptions{Dialect: mcassist.Detect(src), NotC64: !p.IsC64(), CPU: cpu}
	for i := range p.Targets {
		if d := mcassist.DialectOf(p.Targets[i].Assembler); d != mcassist.Generic && opt.Dialect == mcassist.Generic {
			opt.Dialect = d
		}
	}
	return opt
}

// openFiles reads the files of a target from the open documents, so that
// text not yet saved counts, and from disk.
type openFiles struct{ s *state }

func (f openFiles) doc(abs string) *openDoc {
	for _, od := range f.s.docs {
		if od.doc.Path != "" && (od.doc.Path == abs || project.FoldCase() && strings.EqualFold(od.doc.Path, abs)) {
			return od
		}
	}
	return nil
}

// Stamp implements pzbuild.Files.
func (f openFiles) Stamp(abs string) (string, bool) {
	if od := f.doc(abs); od != nil {
		return "b" + strconv.FormatUint(uint64(od.doc.Buf.Version()), 36), true
	}
	return pzbuild.DiskFiles{}.Stamp(abs)
}

// Read implements pzbuild.Files.
func (f openFiles) Read(abs string) ([]byte, bool) {
	if od := f.doc(abs); od != nil {
		return od.doc.Buf.Bytes(), true
	}
	return pzbuild.DiskFiles{}.Read(abs)
}

// mcGroups maps the keys of the machine code assistant's findings to their
// group in the Problems panel.
var mcGroups = map[string]string{
	"mc_imm_16bit": "addressing", "mc_missing_hash": "addressing", "mc_zp_pointer_ff": "addressing",
	"mc_zp_pointer_big": "addressing", "mc_jmp_indirect": "addressing", "mc_abs_for_zp": "addressing",
	"mc_write_readonly": "memory", "mc_write_unused": "memory", "mc_write_rom": "memory", "mc_smc": "memory",
	"mc_segment_basic": "memory", "mc_segment_io": "memory", "mc_segment_kernal": "memory", "mc_segment_cross": "memory",
	"mc_branch_range": "flow", "mc_no_rts": "flow", "mc_unreachable": "flow", "mc_stack": "flow",
	"mc_dup_label": "labels", "mc_undef_label": "labels",
	"mc_scope_include": "labels", "mc_scope_unread": "labels", "mc_scope_limit": "labels", "mc_scope_cut": "labels",
	"mc_irq_save": "irq", "mc_irq_ack_vic": "irq", "mc_irq_ack_cia": "irq", "mc_irq_rti": "irq",
	"mc_illegal":    "cpu",
	"mc_c_volatile": "c", "mc_c_local": "c", "mc_c_loop": "c", "mc_c_write": "c",
}

// mcGroupTag is the tag of a machine code finding in the Problems panel, ""
// for a key that is not one of them.
func (s *state) mcGroupTag(key string) string {
	if strings.HasPrefix(key, "fth_") {
		return s.tr.T("fth_group")
	}
	if strings.HasPrefix(key, "lgo_") {
		return s.tr.T("lgo_group")
	}
	if strings.HasPrefix(key, "mcrt_") {
		return s.tr.T("assist_group_run")
	}
	switch mcGroups[key] {
	case "addressing":
		return s.tr.T("mc_group_addressing")
	case "memory":
		return s.tr.T("mc_group_memory")
	case "flow":
		return s.tr.T("mc_group_flow")
	case "labels":
		return s.tr.T("mc_group_labels")
	case "irq":
		return s.tr.T("mc_group_irq")
	case "cpu":
		return s.tr.T("mc_group_cpu")
	case "c":
		return s.tr.T("mc_group_c")
	}
	return ""
}

// isMCKey reports a message key of the machine code assistant.
func isMCKey(key string) bool {
	return strings.HasPrefix(key, "mc_") || strings.HasPrefix(key, "mcrt_") || strings.HasPrefix(key, "fth_")
}

// explainMachine explains an error of a machine code program: the finding
// at the source line the watch found (-1 when it found none) and the
// registers and the stack for the help panel. od is the open document of
// the line, nil without one.
func (s *state) explainMachine(od *openDoc, re ide.RuntimeEvent, label string) (basic.Finding, []string) {
	m := re.Machine
	e := mcassist.RuntimeError{Kind: mcassist.RuntimeKind(m.Kind), PC: int(m.PC), Opcode: m.Opcode,
		A: m.A, X: m.X, Y: m.Y, SP: m.SP, Flags: m.Flags, Stack: m.Stack, Caller: m.Caller, Label: label}
	line := -1
	var src []byte
	asmSource := false
	var opt mcassist.AsmOptions
	if od != nil {
		src = od.doc.Buf.Bytes()
		asmSource = mcKind(od) == "asm"
		if asmSource {
			opt = s.asmOptions(od, src)
		}
		if re.Line > 0 && re.Line <= od.doc.Buf.Lines() {
			line = re.Line - 1
		}
	}
	return mcassist.ExplainRuntime(src, asmSource, opt, e, line)
}

// machineDoc is the open document of a machine code error's source file,
// opened if need be; nil when it has none or it is not assembler or C.
func (s *state) machineDoc(re ide.RuntimeEvent) *openDoc {
	if re.File == "" || s.ws.Project == nil {
		return nil
	}
	abs, err := s.ws.Project.Resolve(re.File)
	if err != nil {
		return nil
	}
	od, err := s.openFile(abs)
	if err != nil || mcKind(od) == "" {
		return nil
	}
	return od
}

// ---- the checks on a worker ----

// A machine code check of a large file takes tens of milliseconds, so while
// typing it runs on a worker: the window copies what the check needs (the
// text and the open assembler documents), the worker returns the findings
// with the version they were made for, and the window uses them only if the
// document still has that version.

// mcJob is a check on a worker.
type mcJob struct {
	od   *openDoc
	kind string
	proj *project.Project
	path string
	ver  uint64
	src  []byte
	fs   snapFiles
}

// mcResult is a finished check.
type mcResult struct {
	job   *mcJob
	finds []basic.Finding
}

// snapFiles are copies of the open documents' texts, then the disk.
type snapFiles struct{ docs map[string]snapDoc }

type snapDoc struct {
	stamp string
	data  []byte
}

func snapKey(path string) string {
	if project.FoldCase() {
		return strings.ToLower(path)
	}
	return path
}

// Stamp implements pzbuild.Files.
func (f snapFiles) Stamp(abs string) (string, bool) {
	if d, ok := f.docs[snapKey(abs)]; ok {
		return d.stamp, true
	}
	return pzbuild.DiskFiles{}.Stamp(abs)
}

// Read implements pzbuild.Files.
func (f snapFiles) Read(abs string) ([]byte, bool) {
	if d, ok := f.docs[snapKey(abs)]; ok {
		return d.data, true
	}
	return pzbuild.DiskFiles{}.Read(abs)
}

// mcWorkers bounds the machine code checks that run at the same time. A
// project opened with many assembler and C files would otherwise start a
// check for each in one frame, each with its own working set.
const mcWorkers = 2

// mcSnap is a copy of an open document's text, shared by the checks that are
// started while the text does not change. The copies are dropped when no
// check runs.
type mcSnap struct {
	ver  uint64
	path string
	doc  snapDoc
}

// mcSnapshot returns the shared copy of an open document's text.
func (s *state) mcSnapshot(o *openDoc) snapDoc {
	v := o.doc.Buf.Version()
	if sn, ok := s.as.snaps[o]; ok && sn.ver == v && sn.path == o.doc.Path {
		return sn.doc
	}
	doc := snapDoc{"b" + strconv.FormatUint(v, 36), o.doc.Buf.Bytes()}
	if s.as.snaps == nil {
		s.as.snaps = map[*openDoc]mcSnap{}
	}
	s.as.snaps[o] = mcSnap{v, o.doc.Path, doc}
	return doc
}

// mcStart starts the check of a document on a worker, unless one is running
// for it or all workers are busy (a finished check wakes the window, and the
// next poll starts it then). The texts are shared with the worker, which only
// reads them.
func (s *state) mcStart(od *openDoc, d *assistDoc) {
	if d.job != nil || s.as.running >= mcWorkers {
		return // its result, or the next poll after it, goes on
	}
	job := &mcJob{od: od, kind: mcKind(od), proj: s.ws.Project, path: od.doc.Path, ver: od.doc.Buf.Version()}
	if job.kind == "asm" {
		self := s.mcSnapshot(od)
		job.src = self.data
		job.fs.docs = map[string]snapDoc{snapKey(job.path): self}
		for _, o := range s.docs {
			if o == od || o.doc.Path == "" || mcKind(o) != "asm" || o.doc.Buf.Len() > langedit.MaxLiveChars {
				continue
			}
			job.fs.docs[snapKey(o.doc.Path)] = s.mcSnapshot(o)
		}
	} else {
		job.src = od.doc.Buf.Bytes()
	}
	d.job = job
	s.as.running++
	wake := s.wake
	go func() {
		f := mcRun(job.kind, job.proj, job.path, job.src, job.fs, &s.as.scope)
		s.as.mu.Lock()
		s.as.done = append(s.as.done, mcResult{job, f})
		s.as.mu.Unlock()
		if wake != nil {
			wake()
		}
	}()
}

// mcApply takes in the results of finished checks; it reports a change.
func (s *state) mcApply() bool {
	s.as.mu.Lock()
	done := s.as.done
	s.as.done = nil
	s.as.mu.Unlock()
	changed := false
	s.as.running -= len(done)
	if s.as.running == 0 {
		s.as.snaps = nil
	}
	for _, r := range done {
		d := s.as.docs[r.job.od]
		if d == nil || d.job != r.job {
			continue
		}
		d.job = nil
		od := r.job.od
		if !s.hasDoc(od) || od.doc.Buf.Version() != r.job.ver || od.doc.Path != r.job.path || s.ws.Project != r.job.proj {
			continue // the text moved on: the poll starts the next check
		}
		d.finds = r.finds
		d.ver, d.seen, d.path, d.proj = r.job.ver, r.job.ver, r.job.path, r.job.proj
		d.rel = s.relPath(od)
		d.rt = keepRuntime(d.rt, d.ver)
		d.index()
		changed = true
	}
	return changed
}
