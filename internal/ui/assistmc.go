package ui

import (
	"path/filepath"
	"strconv"
	"strings"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/mcassist"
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
	}
	return ""
}

// mcCheck runs the checks of the document's kind.
func (s *state) mcCheck(od *openDoc, kind string, src []byte) []basic.Finding {
	if kind == "c" {
		return mcassist.C(src)
	}
	return mcassist.Asm(src, s.asmOptions(od, src))
}

// asmOptions are the options for checking an assembler document. When the
// document belongs to an assembler target, the assistant knows the target's
// assembler and sees all its files together (the names the other files
// define, a CPU directive in one of them): see pzbuild.MachineScope. A file of
// no target is checked for what its own text shows only.
func (s *state) asmOptions(od *openDoc, src []byte) mcassist.AsmOptions {
	p := s.ws.Project
	if p == nil || od.doc.Path == "" {
		opt := mcassist.AsmOptions{Complete: true, Dialect: mcassist.Detect(src)}
		if ext := strings.ToLower(filepath.Ext(od.doc.Path)); ext == ".inc" || ext == ".i" {
			opt.Complete = false
		}
		return opt
	}
	if opt, ok := s.as.scope.AsmOptions(p, od.doc.Path, src, openFiles{s}); ok {
		return opt
	}
	opt := mcassist.AsmOptions{Dialect: mcassist.Detect(src)}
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
	"mc_irq_save": "irq", "mc_irq_ack_vic": "irq", "mc_irq_ack_cia": "irq", "mc_irq_rti": "irq",
	"mc_illegal":    "cpu",
	"mc_c_volatile": "c", "mc_c_local": "c", "mc_c_loop": "c", "mc_c_write": "c",
}

// mcGroupTag is the tag of a machine code finding in the Problems panel, ""
// for a key that is not one of them.
func (s *state) mcGroupTag(key string) string {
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
	return strings.HasPrefix(key, "mc_") || strings.HasPrefix(key, "mcrt_")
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
