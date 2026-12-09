package ui

import (
	pzbuild "pagezero/internal/build"
	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/mcassist"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
)

// Run time errors in the editor: what the interpreter stopped a plain run
// of a BASIC program with (ide.Status.Runtime) is explained by
// basic.ExplainError and shown at its source line like the assistant's
// findings: underlined, in the Problems panel (tool "run"), with the quick
// fixes, one of them followed by a new run. It stays until the text of the
// line's document changes or the next run starts.

// runTool is the tool name of the run time errors' problems.
const runTool = "run"

// rtFind is a run time error explained in a document.
type rtFind struct {
	f    basic.Finding
	vars []string // "A = 15"
	ver  uint64   // the document's version it was made for
}

// keepRuntime keeps the run time errors made for version ver.
func keepRuntime(rt []rtFind, ver uint64) []rtFind {
	out := rt[:0]
	for _, r := range rt {
		if r.ver == ver {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// runtimeProblemsOf lists run time errors as problems of a file.
func runtimeProblemsOf(rt []rtFind, rel string) []problems.Problem {
	if rel == "" {
		return nil
	}
	var out []problems.Problem
	for _, r := range rt {
		sev, _ := assistSeverity(r.f.Severity)
		out = append(out, problems.Problem{File: rel, Line: r.f.Line + 1, Severity: sev,
			Message: r.f.Message, Tool: runTool, Key: r.f.Key, Arg: toolchain.PackArgs(r.f.Args)})
	}
	return out
}

// varsOf are the variables of a run time error, nil for another finding.
func (d *assistDoc) varsOf(f basic.Finding) []string {
	if f.Code != basic.CodeRuntime && !mcassist.IsRuntimeCode(f.Code) {
		return nil
	}
	for _, r := range d.rt {
		if r.f.Line == f.Line && r.f.Key == f.Key && r.f.Message == f.Message {
			return r.vars
		}
	}
	return nil
}

// runtimeError turns a stop the controller saw into what ExplainError takes.
func runtimeError(re ide.RuntimeEvent) basic.RuntimeError {
	e := basic.RuntimeError{Err: re.Err, Text: re.Text, Line: re.BasicLine,
		End: re.Kind == debugger.BasicRunEnd, Break: re.Kind == debugger.BasicRunBreak}
	for i := range re.Vars {
		v := &re.Vars[i]
		if v.Kind == basicvars.Func || v.Note != "" {
			continue
		}
		rv := basic.RuntimeVar{Name: v.Name, Array: v.IsArray(), Dims: v.Dims}
		if !rv.Array {
			rv.Text = v.Value.Text(false)
			switch v.Kind {
			case basicvars.Float:
				rv.Num, rv.IsNum = v.Value.Float, true
			case basicvars.Int:
				rv.Num, rv.IsNum = float64(v.Value.Int), true
			}
		}
		e.Vars = append(e.Vars, rv)
	}
	return e
}

// runtimePoll shows the stops of the last run when they changed.
func (s *state) runtimePoll(st ide.Status) {
	if st.RuntimeSeq == s.as.rtSeq {
		return
	}
	s.as.rtSeq = st.RuntimeSeq
	s.showRuntime(st)
}

// showRuntime replaces the run time errors shown by those of st.
func (s *state) showRuntime(st ide.Status) {
	changed := false
	for _, d := range s.as.docs {
		if d.rt != nil {
			d.rt = nil
			d.index()
			changed = true
		}
	}
	var last *basic.Finding
	var lastOD *openDoc
	var lastVars []string
	for _, re := range st.Runtime {
		var od *openDoc
		var f basic.Finding
		var vars []string
		if re.Machine != nil {
			od = s.machineDoc(re)
			f, vars = s.explainMachine(od, re, "")
		} else {
			od = s.runtimeDoc(re)
			f, vars = s.explainRuntime(st.Result, od, re)
		}
		last, lastOD, lastVars = &f, nil, vars
		if od == nil || f.Line < 0 {
			continue
		}
		d := s.assistFresh(od)
		if d == nil {
			continue
		}
		d.rt = append(d.rt, rtFind{f: f, vars: vars, ver: od.doc.Buf.Version()})
		d.index()
		lastOD, changed = od, true
	}
	if changed {
		s.lspRefreshDiags()
	}
	if last == nil {
		return
	}
	s.status = s.findingText(*last)
	if last.Severity != basic.Error || lastOD == nil {
		return
	}
	// an error: show its line and why
	s.show(lastOD)
	s.gotoLine(last.Line + 1)
	if s.userSettings().Debug.ErrorHelp {
		s.explainFinding(*last, lastVars)
	}
}

// runtimeDoc is the open document of a stop's source file, opened if need
// be; nil when it has none or it is not BASIC.
func (s *state) runtimeDoc(re ide.RuntimeEvent) *openDoc {
	if re.File == "" || s.ws.Project == nil {
		return nil
	}
	abs, err := s.ws.Project.Resolve(re.File)
	if err != nil {
		return nil
	}
	od, err := s.openFile(abs)
	if err != nil {
		return nil
	}
	if sbas, ok := assistLang(od); !ok || sbas != re.Structured {
		return nil
	}
	return od
}

// explainRuntime explains a stop in the window's language: on the source of
// a BASIC document, or on the listing of a structured BASIC build (then the
// finding is at the structured source line, with no fixes: they would edit
// the listing).
func (s *state) explainRuntime(res *pzbuild.Result, od *openDoc, re ide.RuntimeEvent) (basic.Finding, []string) {
	e := runtimeError(re)
	var d *basic.Dialect
	if res != nil && res.Dialect != "" {
		d, _ = basic.DialectByID(res.Dialect)
	}
	var src []byte
	switch {
	case re.Structured && res != nil:
		src = []byte(res.Listing)
	case !re.Structured && od != nil:
		src = od.doc.Buf.Bytes()
		if d == nil {
			d = basic.DialectForMachine(od.doc.Path, s.machineProfile())
		}
	}
	x := basic.ExplainError(src, d, e)
	f := x.Finding
	if re.Structured {
		f.Fixes = nil
		f.Line = -1
		if od != nil && re.Line > 0 {
			f.Line = re.Line - 1
		}
	} else if f.Line < 0 && od != nil && re.Line > 0 && len(f.Fixes) == 0 {
		f.Line = re.Line - 1 // the build's map knows the line, the text does not (changed since)
	}
	if od != nil && f.Line >= od.doc.Buf.Lines() {
		f.Line = -1
	}
	return f, x.Vars
}

// fixAndRun applies a fix of a run time error and runs the program again.
func (s *state) fixAndRun(od *openDoc, ver uint64, fx basic.Fix) {
	if s.applyFix(od, ver, fx) {
		s.startJob(jobRun)
	}
}
