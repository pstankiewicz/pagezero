package lspserver

import (
	"path/filepath"
	"strings"

	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/symidx"
	"pagezero/internal/zpasm"
)

// analysis is one run of the built-in assembler over a document, the one
// the gutter of the window shows: cycles, bytes and symbols per line, and
// the diagnostics.
type analysis struct {
	gen  uint64
	res  *zpasm.Result
	snap *gutter.Snapshot
}

// asmProject is the project the assembler works in for a document: the real
// one, or for a folder with no pagezero.toml a one-file project of the
// folder.
func (pr *proj) asmProject() *project.Project {
	if pr.p != nil {
		return pr.p
	}
	if pr.file == nil && pr.root != "" {
		p, err := ide.ImplicitProject(filepath.Join(pr.root, "pagezero-lsp.asm"))
		if err == nil {
			pr.file = p
		}
	}
	return pr.file
}

// builtin says the built-in assembler reads this document in the syntax the
// project builds it with.
func (s *Server) builtin(d *doc) bool {
	if d.lang != symidx.LangAsm || d.big || d.pr == nil || d.rel == "" || d.pr.err != nil {
		return false
	}
	head := d.t.s
	if len(head) > 32*1024 {
		head = head[:32*1024]
	}
	return builtinAsm(d.pr.assemblerOf(d.rel), head, d.ext)
}

// analyse runs the built-in assembler for a document, once per state of the
// texts; nil when it does not apply or has nothing to say.
func (s *Server) analyse(d *doc) *analysis {
	if !s.builtin(d) {
		return nil
	}
	if a := d.an; a != nil && a.gen == s.gen {
		return a
	}
	d.an = nil
	p := d.pr.asmProject()
	if p == nil {
		return nil
	}
	buf := map[string]string{}
	total, tooBig := 0, false
	for _, o := range s.docs {
		if o.pr != d.pr || o.lang != symidx.LangAsm || o.rel == "" || o.big {
			continue
		}
		if total += len(o.t.s); total > gutter.MaxSourceBytes {
			tooBig = true
			break
		}
		buf[o.rel] = o.t.s
	}
	res, snap := gutter.Analyze(gutter.Job{Project: p, Doc: d.rel, Buffers: buf, TooBig: tooBig})
	a := &analysis{gen: s.gen, res: res, snap: snap}
	d.an = a
	return a
}

// sameRel compares two project-relative paths the way the OS does.
func sameRel(a, b string) bool {
	if project.FoldCase() {
		return strings.EqualFold(a, b)
	}
	return a == b
}
