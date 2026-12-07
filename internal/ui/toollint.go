package ui

import (
	"pagezero/internal/gfx/source"
	"pagezero/internal/gutter"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
	"pagezero/internal/tools"
	"pagezero/internal/zpasm"
)

// runLint checks the shown assembler file for slow code (package tools) and
// lists the findings in the Problems panel as warnings and infos. It
// assembles with the built-in assembler (ACME and 64tass syntax), the way the
// gutter columns do, so the numbers are the ones of the assembled program.
func (s *state) runLint() {
	t := s.fgroup().cur()
	if t == nil || !isAsm(t.od) {
		s.status = s.tr.T("lint_not_asm")
		return
	}
	od := t.od
	var r *zpasm.Result
	rel := s.relPath(od)
	if rel != "" {
		buf, big := s.gutBuffers()
		r = gutter.Assemble(gutter.Job{Project: s.ws.Project, Doc: rel, Buffers: buf, TooBig: big})
	} else {
		text := string(od.doc.Buf.Bytes())
		d := zpasm.ACME
		if source.DialectFor(od.doc.Path, text) == source.Tass64 {
			d = zpasm.Tass64
		}
		r = zpasm.Assemble(zpasm.Options{Dialect: d, Entry: "lint.asm", Files: zpasm.MapSource{"lint.asm": text}})
	}
	if r == nil {
		s.status = s.tr.T("lint_cannot")
		return
	}
	if !r.OK() {
		s.status = s.tr.T("lint_errors")
		return
	}
	var ps []problems.Problem
	for _, f := range tools.Lint(r) {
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

func (s *state) clearLint() {
	s.lint = nil
	s.lspRefreshDiags()
}
