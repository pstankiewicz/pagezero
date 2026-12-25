package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// answer_keys: the fake program waits for a key at the GETIN hook four times;
// the answers cycle through the list, and the breakpoints are gone after.
func TestAnswerKeys(t *testing.T) {
	r := liveRig(t)
	var got []byte
	ctx := context.Background()
	peek := func(a uint16) byte {
		v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, a, 1)
		return v.Data[0]
	}
	poke := func(a uint16, b byte) { _ = r.dbg.WriteMemory(ctx, debugger.BankRAM, a, []byte{b}) }
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		for i := 0; i < 4; i++ {
			for r.dbg.Count("Continue") < i+1 { // the tool let the program go
				time.Sleep(2 * time.Millisecond)
			}
			poke(0xC6, 0)
			r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
			for peek(0xC6) == 0 {
				time.Sleep(2 * time.Millisecond)
			}
			got = append(got, peek(0x0277))
			if i == 3 {
				return
			}
			poke(0xC6, 0)
		}
	}()
	// the program is running: the first Continue comes with the tool's start
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"a", "{return}", "x"}, "max_answers": 4, "timeout_seconds": 5})
	if out["reason"] != "max_answers" {
		t.Fatalf("%v", out)
	}
	if out["answers"].(float64) != 4 || out["getin_waits"].(float64) != 4 {
		t.Fatalf("%v", out)
	}
	<-fin
	if string(got) != "A\rXA" {
		t.Errorf("answers %q", got)
	}
	for _, ad := range []uint16{hookGetin, hookInput} {
		if _, ok := r.srv.controller().Breakpoints.GetAddr(ad); ok {
			t.Errorf("breakpoint at %04X stayed", ad)
		}
	}
}

func TestAnswerKeysRefusals(t *testing.T) {
	r := liveRig(t)
	for name, args := range map[string]any{
		"empty":    map[string]any{"keys": []string{}},
		"bad key":  map[string]any{"keys": []string{"{nonsense}"}},
		"bad max":  map[string]any{"keys": []string{"a"}, "max_answers": 0 - 1},
		"bad time": map[string]any{"keys": []string{"a"}, "timeout_seconds": 500},
		"long":     map[string]any{"keys": []string{strings.Repeat("a", 65)}},
	} {
		if _, isErr, _ := r.tool("answer_keys", args); !isErr {
			t.Errorf("%s accepted", name)
		}
	}
	r.ok("set_breakpoint", map[string]any{"address": hookGetin})
	if _, isErr, text := r.tool("answer_keys", map[string]any{"keys": []string{"a"}}); !isErr || !strings.Contains(text, "already") {
		t.Errorf("own breakpoint: %v %q", isErr, text)
	}
}

// Until the text shows: no waits come, the screen does.
func TestAnswerKeysUntilText(t *testing.T) {
	r := liveRig(t)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"a"}, "until_text": "ready.", "timeout_seconds": 5})
	if out["reason"] != "until_text" || out["answers"].(float64) != 0 {
		t.Fatalf("%v", out)
	}
}
