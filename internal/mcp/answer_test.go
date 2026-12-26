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

// until_text is on the screen when the program waits for the next key: that
// key is not fed (feedback item 54).
func TestAnswerKeysUntilTextBeforeFeeding(t *testing.T) {
	r := liveRig(t)
	ctx := context.Background()
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0x0400+80, []byte{7, 9, 22, 5, 63}) // GIVE?
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"n", "{return}"}, "until_text": "give?", "timeout_seconds": 5})
	<-fin
	if out["reason"] != "until_text" || out["answers"].(float64) != 0 || out["unfed_keys"] != nil {
		t.Fatalf("%v", out)
	}
	if !strings.Contains(strings.Join(anyStrings(out["screen"]), "\n"), "GIVE?") {
		t.Errorf("screen %v", out["screen"])
	}
	v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1)
	if v.Data[0] != 0 {
		t.Errorf("a key was fed: $C6 = %d", v.Data[0])
	}
}

// After the last answer the tool waits for the program to handle the key: the
// next key wait ends it, and the screen is the one after the key ran.
func TestAnswerKeysWaitsForLastKey(t *testing.T) {
	r := liveRig(t)
	ctx := context.Background()
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
		for {
			v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1)
			if v.Data[0] != 0 {
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
		// the program handles the key slowly, draws, and waits again
		time.Sleep(150 * time.Millisecond)
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0x0400+120, []byte{23, 15, 18, 11}) // WORK
		time.Sleep(50 * time.Millisecond)
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"v"}, "max_answers": 1, "timeout_seconds": 5})
	<-fin
	if out["reason"] != "max_answers" || out["message"] != nil {
		t.Fatalf("%v", out)
	}
	if !strings.Contains(strings.Join(anyStrings(out["screen"]), "\n"), "WORK") {
		t.Errorf("screen from before the key: %v", out["screen"])
	}
}

// A screen that never settles and a program that never waits again: the
// answer says the screen may be from before the last key.
func TestAnswerKeysUnsettledNote(t *testing.T) {
	old := answerSettle
	answerSettle = 300 * time.Millisecond
	defer func() { answerSettle = old }()
	r := liveRig(t)
	ctx := context.Background()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for i := byte(0); ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
				_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0x0400+200, []byte{i})
			}
		}
	}()
	go func() {
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"v"}, "max_answers": 1, "timeout_seconds": 5})
	msg, _ := out["message"].(string)
	if out["reason"] != "max_answers" || !strings.Contains(msg, "before the last key") {
		t.Fatalf("%v", out)
	}
}

// The program stops at a breakpoint of its own right after the last key: the
// answer reports the stop, not a screen that "kept changing".
func TestAnswerKeysStopAfterLastKey(t *testing.T) {
	r := liveRig(t)
	ctx := context.Background()
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
		for {
			v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1)
			if v.Data[0] != 0 {
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		r.dbg.StopAt(0x0812, debugger.ReasonBreakpoint, "", 0)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"v"}, "max_answers": 1, "timeout_seconds": 5})
	<-fin
	if out["reason"] != "stopped" || out["state"] == nil || out["message"] != nil {
		t.Fatalf("%v", out)
	}
}

func anyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}
