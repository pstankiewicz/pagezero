package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lang/mcassist"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
)

func asmHarness(t *testing.T, src string) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\nassembler = \"acme\"\n",
		"a.asm":         src,
	})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("the file", func() bool { return h.s.doc != nil && h.s.doc.Name() == "a.asm" })
	return h
}

func TestMCMessagesTranslate(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, k := range mcassist.Keys() {
			txt, ok := s.assistText(k, []string{"a", "b", "c"})
			if !ok || txt == "" || txt == k || strings.Contains(txt, "<no value>") {
				t.Errorf("%s %s: %q %v", lang, k, txt, ok)
			}
			if d, ok := s.diagMessage(k, []string{"a", "b", "c"}); !ok || d != txt {
				t.Errorf("%s %s: diag %q %v", lang, k, d, ok)
			}
		}
	}
}

func TestMCProblemToolGroups(t *testing.T) {
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	for key := range mcGroups {
		if s.mcGroupTag(key) == "" {
			t.Errorf("%s has no group", key)
		}
	}
	if got := s.problemTool(problems.Problem{Key: "mcrt_jam", Tool: "run"}); got == "" || got == "mcrt_jam" {
		t.Errorf("mcrt_jam: %q", got)
	}
	if got := s.problemTool(problems.Problem{Key: "mc_branch_range", Tool: "assist"}); got == "assist" || got == "" {
		t.Errorf("mc_branch_range: %q", got)
	}
}

func TestAsmAssistWhileTyping(t *testing.T) {
	h := asmHarness(t, "* = $0801\nstart lda #$00\n sta $d020\n bne far\n"+strings.Repeat(" nop\n", 200)+"far rts\n")
	h.waitFor("the check", func() bool {
		d := h.assistOf()
		if d == nil {
			return false
		}
		for _, f := range d.finds {
			if f.Code == mcassist.CodeBranchRange {
				return true
			}
		}
		return false
	})
	found := false
	for i := range h.s.probs.Len() {
		p := h.s.probs.At(i)
		if p.Key == "mc_branch_range" && p.File == "a.asm" {
			found = true
		}
	}
	if !found {
		t.Fatal("no branch problem")
	}
}

func TestMachineRuntimeErrorShown(t *testing.T) {
	h := asmHarness(t, "* = $0801\nstart lda #$00\n !byte $02\n rts\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && d.ver != noVersion })
	st := ide.Status{RuntimeSeq: 1, Runtime: []ide.RuntimeEvent{{
		File: "a.asm", Line: 3, BasicLine: -1,
		Machine: &debugger.MachineEvent{Kind: debugger.MachineJAM, PC: 0x0810, Opcode: 0x02, A: 1, SP: 0xF0, Flags: 0x24, Caller: -1},
	}}}
	h.s.runtimePoll(st)
	var found bool
	for i := range h.s.probs.Len() {
		p := h.s.probs.At(i)
		if p.Tool == runTool && p.Line == 3 && p.Severity == toolchain.Error && p.Key == "mcrt_jam" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no run problem, status %q", h.s.status)
	}
	if !strings.Contains(h.s.help.md, "A") || !strings.Contains(h.s.help.md, "Registers") {
		t.Errorf("help lacks registers:\n%s", h.s.help.md)
	}
	h.s.runtimePoll(ide.Status{RuntimeSeq: 2})
}

// Many assembler documents opened at once are checked by at most mcWorkers
// workers, which share one copy of each text; the copies go when all
// checks are done, and every document gets its findings.
func TestMachineChecksAreBounded(t *testing.T) {
	files := map[string]string{"pagezero.toml": "[[targets]]\nsources = [\"a0.asm\"]\nassembler = \"acme\"\n"}
	const n = 8
	for i := range n {
		files[fmt.Sprintf("a%d.asm", i)] = "* = $0801\n lda #$1234\n rts\n"
	}
	root := writeProject(t, files)
	h := newHarness(t, filepath.Join(root, "a0.asm"), nil)
	h.waitFor("the file", func() bool { return h.s.doc != nil && h.s.doc.Name() == "a0.asm" })
	for i := 1; i < n; i++ {
		if !h.s.openPath(filepath.Join(root, fmt.Sprintf("a%d.asm", i))) {
			t.Fatalf("cannot open a%d.asm: %s", i, h.s.status)
		}
	}
	most := 0
	h.waitFor("all checks", func() bool {
		most = max(most, h.s.as.running)
		if h.s.as.running > 0 {
			return false
		}
		for _, od := range h.s.docs {
			if d := h.s.as.docs[od]; mcKind(od) == "asm" && (d == nil || d.ver == noVersion) {
				return false
			}
		}
		return true
	})
	if most > mcWorkers {
		t.Errorf("%d checks ran at once, want at most %d", most, mcWorkers)
	}
	if h.s.as.snaps != nil {
		t.Errorf("%d text copies kept after the checks", len(h.s.as.snaps))
	}
	for _, od := range h.s.docs {
		found := false
		for _, f := range h.s.as.docs[od].finds {
			found = found || f.Code == mcassist.CodeImm16
		}
		if mcKind(od) == "asm" && !found {
			t.Errorf("%s: no finding", od.doc.Name())
		}
	}
}

// A check made for an older text is dropped, never shown on the newer one.
func TestMachineCheckResultOfAnOldTextIsDropped(t *testing.T) {
	h := asmHarness(t, "* = $0801\n rts\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && d.ver != noVersion && d.job == nil })
	od, d := h.curOD(), h.assistOf()
	buf := od.doc.Buf
	if _, err := buf.Edit(buf.Len(), buf.Len(), []byte(" lda #$1234\n"), 0); err != nil {
		t.Fatal(err)
	}
	h.s.mcStart(od, d)
	job := d.job
	if job == nil {
		t.Fatal("no job started")
	}
	if _, err := buf.Edit(buf.Len()-len(" lda #$1234\n"), buf.Len(), nil, 0); err != nil {
		t.Fatal(err)
	}
	h.waitFor("a check of the final text", func() bool {
		d := h.assistOf()
		return d.job == nil && d.ver == buf.Version()
	})
	for _, f := range d.finds {
		if f.Code == mcassist.CodeImm16 {
			t.Fatalf("a finding of the old text is shown: %+v", f)
		}
	}
	if job.ver == buf.Version() {
		t.Fatal("the text did not change")
	}
}

func TestAsmAssistSeesTheWholeTarget(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"main.asm\"]\nassembler = \"acme\"\n",
		"main.asm":      "* = $0801\nentry jsr lib\n rts\n !source \"lib.asm\"\n",
		"lib.asm":       "lib jsr entry\n jsr missing\n lax $10\n rts\n",
	})
	h := newHarness(t, filepath.Join(root, "lib.asm"), nil)
	h.waitFor("the check", func() bool {
		d := h.assistOf()
		return d != nil && d.ver != noVersion
	})
	d := h.assistOf()
	var undef []string
	var illegal int
	for _, f := range d.finds {
		switch f.Code {
		case mcassist.CodeUndefLabel:
			undef = append(undef, f.Args[0])
		case mcassist.CodeIllegal:
			illegal++
		}
	}
	if len(undef) != 1 || undef[0] != "missing" || illegal != 1 {
		t.Fatalf("undefined %v, illegal %d (%+v)", undef, illegal, d.finds)
	}
}
