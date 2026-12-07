package ui

import (
	"path/filepath"
	"strings"
	"testing"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
	"pagezero/internal/toolchain"
)

func badSubscript(seq uint64) ide.Status {
	return ide.Status{RuntimeSeq: seq, Runtime: []ide.RuntimeEvent{{
		Kind: debugger.BasicRunError, Err: 18, Text: "?BAD SUBSCRIPT ERROR", BasicLine: 20, File: "a.bas", Line: 2,
		Vars: []basicvars.Var{{Name: "I", Kind: basicvars.Float, Value: basicvars.Value{Kind: basicvars.Float, Float: 15}}},
	}}}
}

func TestRuntimeErrorShownAtItsLine(t *testing.T) {
	h := assistHarness(t, "10 i=15\n20 a(i)=1\n30 end\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && d.ver != noVersion })
	h.s.runtimePoll(badSubscript(1))
	want := "?BAD SUBSCRIPT ERROR IN 20: array A has 11 elements (0 to 10), the index was 15"
	if h.s.status != want {
		t.Fatalf("status %q", h.s.status)
	}
	od := h.curOD()
	sq := h.s.lspSquiggles(od, 1, nil)
	if len(sq) == 0 || sq[0].End != -1 {
		t.Fatalf("squiggles %+v", sq)
	}
	var found bool
	for i := range h.s.probs.Len() {
		p := h.s.probs.At(i)
		if p.Tool == runTool && p.Line == 2 && p.Severity == toolchain.Error && p.Key == "bas_rt_subscript" {
			found = true
		}
	}
	if !found {
		t.Fatal("no run problem")
	}
	if !h.s.ed.Bulb(1) {
		t.Fatal("no lightbulb on the line")
	}
	md := h.s.help.md
	for _, w := range []string{want, "`I = 15`", "Add DIM A(15) at the start"} {
		if !strings.Contains(md, w) {
			t.Errorf("help lacks %q:\n%s", w, md)
		}
	}
	if line, _ := od.doc.Buf.LineOf(h.s.ed.CaretOffset()); line != 1 {
		t.Fatalf("caret on line %d", line)
	}
	// the same sequence is not shown again; a new run (no stops) clears it
	h.s.runtimePoll(ide.Status{RuntimeSeq: 2})
	if sq := h.s.lspSquiggles(od, 1, nil); len(sq) != 0 {
		t.Fatalf("squiggles after the next run %+v", sq)
	}
}

func TestRuntimeFixAndRunAgain(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         "10 i=15\n20 a(i)=1\n30 end\n",
	})
	deps, launches := fakeDeps(t, true)
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("the project", func() bool { return h.s.wsLoaded && h.s.doc != nil && h.s.doc.Name() == "a.bas" })
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && d.ver != noVersion })
	h.s.runtimePoll(badSubscript(1))
	h.s.ed.SetCaret(h.s.doc.Buf.LineStart(1))
	h.s.quickFix()
	pop := h.s.menu.pop
	if pop == nil {
		t.Fatal("no menu")
	}
	var run *menuItem
	for i := range pop.items {
		if pop.items[i].label == "Add DIM A(15) at the start, then run again" {
			run = &pop.items[i]
		}
	}
	if run == nil {
		t.Fatalf("no fix and run item in %+v", pop.items)
	}
	run.act()
	h.s.closeMenus()
	if got := string(h.s.doc.Buf.Bytes()); got != "10 dim a(15):i=15\n20 a(i)=1\n30 end\n" {
		t.Fatalf("text %q", got)
	}
	// the edit took the run time error away
	if d := h.s.assistFresh(h.curOD()); len(d.rt) != 0 {
		t.Fatalf("run time errors after the edit: %+v", d.rt)
	}
	if h.s.lastJob != jobRun {
		t.Fatal("the program was not run again")
	}
	h.waitFor("running", func() bool { return strings.HasPrefix(h.s.status, "Running in VICE") })
	if *launches != 1 {
		t.Fatalf("%d launches", *launches)
	}
	h.s.stop()
	h.waitFor("stopped", func() bool { return h.s.status == "Stopped" })
}

func TestRuntimeEndIsInfo(t *testing.T) {
	h := assistHarness(t, "10 print 1\n20 end\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && d.ver != noVersion })
	h.s.help.visible = false
	h.s.runtimePoll(ide.Status{RuntimeSeq: 1, Runtime: []ide.RuntimeEvent{{
		Kind: debugger.BasicRunEnd, Text: "END", BasicLine: 20, File: "a.bas", Line: 2}}})
	if h.s.status != "the program ended with END in line 20" {
		t.Fatalf("status %q", h.s.status)
	}
	d := h.assistOf()
	if len(d.rt) != 1 || d.rt[0].f.Severity != basic.Info || d.rt[0].f.Line != 1 {
		t.Fatalf("rt %+v", d.rt)
	}
	if h.s.help.visible {
		t.Fatal("END opened the help panel")
	}
}

func TestRuntimeStructuredUsesListing(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.sbas\"]\n",
		"a.sbas":        "x = 0\nprint 1 / x\n",
	})
	h := newHarness(t, filepath.Join(root, "a.sbas"), nil)
	h.waitFor("the file", func() bool { return h.s.doc != nil && h.s.doc.Name() == "a.sbas" })
	res := &ide.Status{Result: &pzbuild.Result{Listing: "10 x=0\n20 print 1/x\n"}, RuntimeSeq: 1, Runtime: []ide.RuntimeEvent{{
		Kind: debugger.BasicRunError, Err: 20, Text: "?DIVISION BY ZERO ERROR", BasicLine: 20, File: "a.sbas", Line: 2, Structured: true}}}
	h.s.runtimePoll(*res)
	if h.s.status != "?DIVISION BY ZERO ERROR IN 20: X is 0 here" {
		t.Fatalf("status %q", h.s.status)
	}
	d := h.assistOf()
	if d == nil || len(d.rt) != 1 || d.rt[0].f.Line != 1 || len(d.rt[0].f.Fixes) != 0 {
		t.Fatalf("rt %+v", d)
	}
}
