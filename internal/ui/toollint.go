package ui

import (
	"strings"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/fsutil"
	"pagezero/internal/gfx/source"
	"pagezero/internal/gutter"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
	"pagezero/internal/tools"
	"pagezero/internal/zpasm"
)

// runLint checks the shown assembler file for slow code (package tools) and
// lists the findings in the Problems panel as warnings and infos.
//
// The program is assembled with the built-in assembler (ACME and 64tass
// syntax) when it can, the way the gutter columns do. For a project of any
// other assembler (KickAssembler, ca65, DASM), or one the built-in assembler
// cannot read, the check uses the last build: the program file the real
// assembler wrote and the address-to-source map read from its listing, label
// or debug file. Unused labels are found in the sources, whatever the
// assembler.
func (s *state) runLint() {
	t := s.fgroup().cur()
	if t == nil || !isAsm(t.od) {
		s.status = s.tr.T("lint_not_asm")
		return
	}
	od := t.od
	rel := s.relPath(od)
	cpu := s.cpuVariant()
	var (
		finds []tools.Finding
		files []string
		read  func(string) (string, bool)
	)
	var r *zpasm.Result
	if rel != "" {
		buf, big := s.gutBuffers()
		r = gutter.Assemble(gutter.Job{Project: s.ws.Project, Doc: rel, Buffers: buf, TooBig: big})
		read = s.lintReader(buf)
	} else {
		text := string(od.doc.Buf.Bytes())
		d := zpasm.ACME
		if source.DialectFor(od.doc.Path, text) == source.Tass64 {
			d = zpasm.Tass64
		}
		r = zpasm.Assemble(zpasm.Options{Dialect: d, Entry: "lint.asm", Files: zpasm.MapSource{"lint.asm": text}, CPU: cpu})
		read = func(string) (string, bool) { return text, true }
	}
	switch {
	case r != nil && r.OK():
		finds, files = tools.LintCPU(cpu, r), r.Files
	case rel != "" && s.ws.Project != nil:
		res := s.ctl.Status().Result
		if res == nil || !res.OK || res.Output == "" || res.Debug == nil || res.Language != project.LangASM {
			s.status = s.tr.T("lint_build_first")
			return
		}
		prg, err := fsutil.ReadRegular(res.Output)
		if err != nil || len(prg) > 0x10002 {
			s.status = s.tr.T("lint_build_first")
			return
		}
		lines := map[string][]string{}
		isInstr := func(file string, line int) bool {
			ls, ok := lines[file]
			if !ok {
				txt, _ := read(file)
				ls = strings.Split(txt, "\n")
				lines[file] = ls
			}
			return line >= 1 && line <= len(ls) && tools.LineStartsInstruction(strings.TrimRight(ls[line-1], "\r"))
		}
		finds, files = tools.LintBinaryCPU(cpu, prg, res.Debug, isInstr), res.Debug.Files()
	default:
		s.status = s.tr.T("lint_errors")
		return
	}
	finds = append(finds, tools.UnusedLabels(files, read)...)
	var ps []problems.Problem
	for _, f := range finds {
		sev := toolchain.Info
		if f.Warning {
			sev = toolchain.Warning
		}
		file := f.File
		if rel == "" {
			file = ""
		}
		ps = append(ps, problems.Problem{File: file, Line: f.Line, Col: f.Col, Severity: sev, Message: f.Text,
			Tool: "pagezero", Key: f.Code, Arg: toolchain.PackArgs(f.Args)})
	}
	s.lint = ps
	s.lspRefreshDiags()
	s.panel.visible = true
	s.status = s.tr.TF("lint_done", map[string]any{"N": len(ps)})
}

// lintReader reads a project source: an unsaved buffer first, else the file.
func (s *state) lintReader(buf map[string]string) func(string) (string, bool) {
	src := pzbuild.ProjectSource(s.ws.Project)
	return func(name string) (string, bool) {
		if t, ok := buf[name]; ok {
			return t, true
		}
		b, err := src.ReadFile(name)
		if err != nil || len(b) > 1<<20 {
			return "", false
		}
		return string(b), true
	}
}

func (s *state) clearLint() {
	s.lint = nil
	s.lspRefreshDiags()
}
