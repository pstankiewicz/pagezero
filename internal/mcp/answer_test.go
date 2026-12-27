package mcp

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// answer_keys: the fake program waits for a key at the GETIN hook four times;
// the answers cycle through the list, and the breakpoints are gone after.
func TestAnswerKeys(t *testing.T) {
	old := answerSettle
	answerSettle = 300 * time.Millisecond
	defer func() { answerSettle = old }()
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
			poke(0xC6, 0) // the program read it
			if i == 3 {
				return
			}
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

// fakeGetKey does what the KERNAL does when GETIN takes a key: the first key
// leaves the buffer and the rest moves up.
func fakeGetKey(r *rig) byte {
	ctx := context.Background()
	v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1)
	n := int(v.Data[0])
	if n == 0 {
		return 0
	}
	buf, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0x0277, 10)
	k := buf.Data[0]
	_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0x0277, buf.Data[1:])
	_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{byte(n - 1)})
	return k
}

func waitKeyFed(r *rig) {
	for {
		v, _ := r.dbg.ReadMemory(context.Background(), debugger.BankRAM, 0xC6, 1)
		if v.Data[0] != 0 {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// Feedback 56: the program takes the last key and computes for longer than a
// quiet screen used to be trusted for, then prints and waits again. The
// answer waits for that wait: its screen has the result, and the hooks are
// out before the program is let go, so it is not left stopped at one.
func TestAnswerKeysQuietScreenIsNotDone(t *testing.T) {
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
		waitKeyFed(r)
		fakeGetKey(r)
		time.Sleep(900 * time.Millisecond)                                                 // the day is computed, nothing printed
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0x0400+120, []byte{4, 1, 25, 32, 50}) // DAY 2
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"{return}"}, "max_answers": 1, "timeout_seconds": 5})
	<-fin
	if out["reason"] != "max_answers" || out["message"] != nil || out["answers"].(float64) != 1 || out["buffer_left"] != "" {
		t.Fatalf("%v", out)
	}
	if !strings.Contains(strings.Join(anyStrings(out["screen"]), "\n"), "DAY 2") {
		t.Errorf("screen from before the key was handled: %v", out["screen"])
	}
	// d.Continue runs on its own goroutine, so the tool can return before the
	// session has recorded the final Continue: wait for it (initial, feed, final).
	for end := time.Now().Add(5 * time.Second); r.dbg.Count("Continue") < 3 && time.Now().Before(end); {
		time.Sleep(2 * time.Millisecond)
	}
	calls := r.dbg.Calls()
	lastRemove, lastContinue := -1, -1
	for i, c := range calls {
		if strings.HasPrefix(c, "RemovePoint") {
			lastRemove = i
		}
		if c == "Continue" {
			lastContinue = i
		}
	}
	if lastRemove < 0 || lastContinue < lastRemove {
		t.Errorf("the program was let go before the hooks were out: %v", calls)
	}
}

// The time is up right after a key was fed and before the program read it:
// the key is taken back, and that answer is not counted.
func TestAnswerKeysTakesBackUnreadKey(t *testing.T) {
	r := liveRig(t)
	ctx := context.Background()
	go func() {
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
		// the program never comes to read it
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"{return}"}, "timeout_seconds": 1})
	if out["reason"] != "timeout" || out["answers"].(float64) != 0 || out["unfed_keys"].(float64) != 1 || out["buffer_left"] != "" {
		t.Fatalf("%v", out)
	}
	if v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1); v.Data[0] != 0 {
		t.Errorf("a fed key stayed in the buffer: $C6 = %d", v.Data[0])
	}
}

// The program reads the first key of a two-key answer and never waits again:
// the second is taken back, the answer is not counted, and the note says the
// program did not wait for input again.
func TestAnswerKeysTakesBackRestOfAnswer(t *testing.T) {
	old := answerSettle
	answerSettle = 300 * time.Millisecond
	defer func() { answerSettle = old }()
	r := liveRig(t)
	ctx := context.Background()
	var got byte
	fin := make(chan struct{})
	go func() {
		defer close(fin)
		for r.dbg.Count("Continue") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{0})
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
		waitKeyFed(r)
		got = fakeGetKey(r)
	}()
	r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
	out := r.ok("answer_keys", map[string]any{"keys": []string{"n{return}"}, "max_answers": 1, "timeout_seconds": 5})
	<-fin
	msg, _ := out["message"].(string)
	if out["reason"] != "max_answers" || out["answers"].(float64) != 0 || out["unfed_keys"].(float64) != 1 ||
		out["buffer_left"] != "" || !strings.Contains(msg, "did not wait for input again") {
		t.Fatalf("%v", out)
	}
	if got != 'N' {
		t.Errorf("read %q", got)
	}
	if v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1); v.Data[0] != 0 {
		t.Errorf("a fed key stayed in the buffer: $C6 = %d", v.Data[0])
	}
}

// Keys in the buffer that the tool did not feed stay, and buffer_left names
// them in type notation.
func TestAnswerKeysBufferLeft(t *testing.T) {
	r := liveRig(t)
	ctx := context.Background()
	_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0x0277, []byte{'Q', 0x0d, 0x91})
	_ = r.dbg.WriteMemory(ctx, debugger.BankRAM, 0xC6, []byte{3})
	out := r.ok("answer_keys", map[string]any{"keys": []string{"a"}, "until_text": "ready.", "timeout_seconds": 5})
	if out["reason"] != "until_text" || out["buffer_left"] != "Q{return}{up}" || out["unfed_keys"] != nil {
		t.Fatalf("%v", out)
	}
	if v, _ := r.dbg.ReadMemory(ctx, debugger.BankRAM, 0xC6, 1); v.Data[0] != 3 {
		t.Errorf("$C6 = %d", v.Data[0])
	}
}

func TestUnreadFed(t *testing.T) {
	for _, c := range []struct {
		buf, fed string
		want     int
	}{
		{"", "AB", 0},
		{"B", "AB", 1},
		{"AB", "AB", 2},
		{"BQ", "AB", 1},  // a key behind the tool's is not its own
		{"Q", "AB", 0},   // the program read them all
		{"AAA", "AA", 2}, // never more than was fed
	} {
		if got := unreadFed([]byte(c.buf), []byte(c.fed)); got != c.want {
			t.Errorf("%q %q: %d, want %d", c.buf, c.fed, got, c.want)
		}
	}
}

func TestKeysText(t *testing.T) {
	keys := []byte{'A', ' ', 0x0d, 0x91, 0x5c, 0xff}
	got := keysText(keys)
	back, err := petsciiKeys(got)
	if err != nil || string(back) != string(keys) {
		t.Fatalf("%q does not read back: %v % x", got, err, back)
	}
	if !strings.HasPrefix(got, "A {return}{up}") {
		t.Errorf("%q", got)
	}
}

func anyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// The status is older than the session right after a stop (its event travels
// on a goroutine): answer_keys must let it catch up, else it takes the stop
// that was already there for a new one and ends with "stopped" at once.
func TestAnswerKeysWaitsForCurrentStatus(t *testing.T) {
	old := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(old)
	for i := 0; i < 20; i++ {
		r := liveRig(t)
		go func() {
			for r.dbg.Count("Continue") < 1 {
				time.Sleep(2 * time.Millisecond)
			}
			r.dbg.StopAt(0x0A00, debugger.ReasonBreakpoint, "", 0)
		}()
		r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
		out := r.ok("answer_keys", map[string]any{"keys": []string{"{return}"}, "timeout_seconds": 5})
		st, _ := out["state"].(map[string]any)
		if out["reason"] != "stopped" || st["pc"] != "$0A00" {
			t.Fatalf("round %d: %v", i, out)
		}
	}
}
