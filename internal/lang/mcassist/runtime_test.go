package mcassist

import (
	"strings"
	"testing"
)

func TestExplainRuntime(t *testing.T) {
	src := "  jsr sub\n  rts\nsub: lda #1\n  sta $d020\ntable: !byte 0\n"
	cases := []struct {
		kind RuntimeKind
		code string
		fix  bool
	}{
		{RTJam, CodeRTJam, true}, {RTBrk, CodeRTBrk, true}, {RTBadJump, CodeRTBadJump, true},
		{RTBadReturn, CodeRTBadReturn, true}, {RTStackOver, CodeRTStackOver, false},
		{RTStackUnder, CodeRTStackUnder, false}, {RTIOExec, CodeRTIOExec, false},
	}
	for _, c := range cases {
		f, vars := ExplainRuntime([]byte(src), true, AsmOptions{Dialect: ACME},
			RuntimeError{Kind: c.kind, PC: 0xC012, Opcode: 2, SP: 0x05, Caller: 0xC000, Stack: []byte{1, 2}}, 3)
		if f.Code != c.code || f.Severity != Error || f.Line != 3 || !IsRuntimeCode(f.Code) {
			t.Errorf("%v: %+v", c.kind, f)
		}
		if f.Message == "" || strings.Contains(f.Message, "%!") || f.Why == "" {
			t.Errorf("%v: message %q why %q", c.kind, f.Message, f.Why)
		}
		if (len(f.Fixes) > 0) != c.fix {
			t.Errorf("%v: fixes %v", c.kind, f.Fixes)
		}
		if len(vars) < 4 {
			t.Errorf("%v: vars %v", c.kind, vars)
		}
	}
	// no fixes for C, nor without a source line
	if f, _ := ExplainRuntime([]byte(src), false, AsmOptions{}, RuntimeError{Kind: RTJam}, 0); len(f.Fixes) != 0 {
		t.Error("fixes for C")
	}
	if f, _ := ExplainRuntime([]byte(src), true, AsmOptions{}, RuntimeError{Kind: RTJam}, -1); len(f.Fixes) != 0 {
		t.Error("fixes without a line")
	}
	f, _ := ExplainRuntime(nil, true, AsmOptions{}, RuntimeError{Kind: RTBrk, PC: 0xC000, Label: "main+3"}, 0)
	if !strings.Contains(f.Message, "main+3") {
		t.Error(f.Message)
	}
}
