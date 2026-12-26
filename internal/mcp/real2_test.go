package mcp

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Real-VICE tests of the tools that drive the keyboard and the clock:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run RealDrive -v

func screenText(sc map[string]any) string {
	var b strings.Builder
	for _, l := range sc["lines"].([]any) {
		b.WriteString(l.(string) + "\n")
	}
	return b.String()
}

func driveRig(t *testing.T, basic string) *rig {
	return realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     basic,
		"src/game.asm":  realGame,
	})
}

func TestRealDriveAnswerKeysGet(t *testing.T) {
	r := driveRig(t, "10 get a$:if a$=\"\" then 10\n20 n=n+1:print \"got\";a$;n\n30 if n<3 then 10\n40 print \"done\"\n50 goto 50\n")
	if run := r.ok("run", map[string]any{"warp": true}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	out := r.ok("answer_keys", map[string]any{"keys": []string{"a", "b", "c"}, "until_text": "done", "timeout_seconds": 60})
	if out["reason"] != "until_text" || out["answers"].(float64) != 3 {
		t.Fatalf("%v", out)
	}
	text := strings.Join(toStrings(out["screen"]), "\n")
	if !strings.Contains(text, "GOTA 1") || !strings.Contains(text, "GOTB 2") || !strings.Contains(text, "GOTC 3") {
		t.Fatalf("screen\n%s", text)
	}
}

// R71-B1: the program ends right after the last key; the answer reports the
// stop at READY, not a screen that kept changing.
func TestRealDriveAnswerKeysStopAfterLastKey(t *testing.T) {
	r := driveRig(t, "10 get a$:if a$=\"\" goto 10\n20 print \"got \";a$\n30 end\n")
	if run := r.ok("run", map[string]any{"stop_at_ready": true}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	out := r.ok("answer_keys", map[string]any{"keys": []string{"v"}, "max_answers": 1, "timeout_seconds": 60})
	if msg, _ := out["message"].(string); strings.Contains(msg, "kept changing") || out["state"] == nil {
		t.Fatalf("%v", out)
	}
}

func TestRealDriveAnswerKeysInput(t *testing.T) {
	r := driveRig(t, "10 input a$:print \"i=\";a$:n=n+1:if n<3 then 10\n20 print \"fin\"\n30 goto 30\n")
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	out := r.ok("answer_keys", map[string]any{"keys": []string{"xy{return}", "z{return}"}, "until_text": "fin", "timeout_seconds": 60})
	if out["reason"] != "until_text" || out["input_waits"].(float64) < 3 {
		t.Fatalf("%v", out)
	}
	text := strings.Join(toStrings(out["screen"]), "\n")
	if !strings.Contains(text, "I=XY") || !strings.Contains(text, "I=Z") {
		t.Fatalf("screen\n%s", text)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// ti: the program sees the clock the run asked for (hours of the jiffy clock).
func TestRealDriveTI(t *testing.T) {
	prog := "10 print \"hr\";int(ti/216000);\"x\"\n20 goto 20\n"
	r := driveRig(t, prog)
	run := r.ok("run", map[string]any{"ti": 5 * 216000})
	if run["started"] != true || run["ti_applied"] != "before RUN" {
		t.Fatalf("run %v", run)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "hr 5 x", "timeout_seconds": 30}); got["found"] != true {
		t.Fatalf("hours %v", got)
	}
	r.ok("stop", nil)
	run = r.ok("run", map[string]any{"ti": "random"})
	ti, _ := run["ti"].(float64)
	if run["started"] != true || run["ti_applied"] != "before RUN" || ti < 0 || ti > maxTI {
		t.Fatalf("random run %v", run)
	}
	want := fmt.Sprintf("hr %d x", int(ti)/216000)
	if got := r.ok("wait_for_screen", map[string]any{"text": want, "timeout_seconds": 30}); got["found"] != true {
		t.Fatalf("random hours %s: %v", want, got)
	}
}

// Item 36: run does not return before the program started, so keys typed
// right after it do not spoil the autostart.
func TestRealDriveTypeAfterRun(t *testing.T) {
	r := driveRig(t, "10 print \"alive\"\n20 get a$:if a$=\"\" then 20\n30 print \"key\";a$\n40 goto 40\n")
	run := r.ok("run", nil)
	if run["started"] != true || run["autostart"] != nil {
		t.Fatalf("run %v", run)
	}
	if got := r.ok("type", map[string]any{"text": "q", "wait": "read"}); got["typed"].(float64) != 1 {
		t.Fatalf("type %v", got)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "keyq", "timeout_seconds": 20}); got["found"] != true {
		t.Fatalf("key %v", got)
	}
	// stop and run again at once: the second autostart starts too
	r.ok("stop", nil)
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("second run %v", run)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "alive", "timeout_seconds": 20}); got["found"] != true {
		t.Fatalf("alive %v", got)
	}
}

// warp in run and in wait_for_screen: a slow program (a long FOR loop) is
// done in a few seconds, and the wait puts the speed back.
func TestRealDriveWarp(t *testing.T) {
	r := driveRig(t, "10 for i=1 to 4000:next\n20 print \"loopdone\"\n30 goto 30\n")
	run := r.ok("run", map[string]any{"warp": true})
	if run["started"] != true || run["warp"] != true {
		t.Fatalf("run %v", run)
	}
	start := time.Now()
	if got := r.ok("wait_for_screen", map[string]any{"text": "loopdone", "timeout_seconds": 60}); got["found"] != true {
		t.Fatalf("done %v", got)
	}
	warped := time.Since(start)
	r.ok("stop", nil)
	r.ok("run", nil)
	if got := r.ok("wait_for_screen", map[string]any{"text": "loopdone", "timeout_seconds": 120, "warp": true}); got["found"] != true {
		t.Fatalf("wait warp %v", got)
	}
	t.Logf("run warp: %v", warped)
}

// R69-B2: a breakpoint in the KERNAL IRQ stops the boot; run returns at once
// with the stop, not "not started" after two minutes.
func TestRealDriveRunBreakpointDuringBoot(t *testing.T) {
	r := driveRig(t, "10 print \"hello\"\n20 goto 20\n")
	r.ok("set_breakpoint", map[string]any{"address": 0xEA31})
	start := time.Now()
	run := r.ok("run", nil)
	if run["started"] != true || run["autostart"] != nil || time.Since(start) > 30*time.Second {
		t.Fatalf("run %v after %v", run, time.Since(start))
	}
	if sess, _ := run["session"].(map[string]any); sess == nil || sess["state"] != "stopped" {
		t.Fatalf("session %v", run["session"])
	}
}

// R69-B3: stable_ms settles at INPUT although the cursor blinks.
func TestRealDriveStableAtInput(t *testing.T) {
	r := driveRig(t, "10 print \"hello\"\n20 input a$\n")
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	got := r.ok("wait_for_screen", map[string]any{"text": "hello", "stable_ms": 1000, "timeout_seconds": 20})
	if got["found"] != true || got["stable"] != true {
		t.Fatalf("stable %v", got)
	}
}

// Item 39: ti random with warp leaves the program running.
func TestRealDriveTIWarp(t *testing.T) {
	r := driveRig(t, "10 print \"hr\";int(ti/216000);\"x\"\n20 goto 20\n")
	run := r.ok("run", map[string]any{"ti": "random", "warp": true})
	t.Logf("run %v", run)
	if run["started"] != true {
		t.Fatalf("run %v", run)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "hr", "timeout_seconds": 30}); got["found"] != true {
		t.Fatalf("screen %v", got)
	}
}

// R70-B1: run with ti continues once; a breakpoint at line 20 stops the
// program every time.
func TestRealDriveTIKeepsBreakpoint(t *testing.T) {
	r := driveRig(t, "10 a=ti\n20 print a\n30 goto 30\n")
	r.ok("set_breakpoint", map[string]any{"file": "src/a.bas", "line": 2})
	for i := range 10 {
		run := r.ok("run", map[string]any{"ti": 1000})
		if run["started"] != true {
			t.Fatalf("round %d: run %v", i, run)
		}
		ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 15})
		if ws["timed_out"] != false {
			t.Fatalf("round %d: the breakpoint was let go: %v", i, ws)
		}
		r.ok("stop", nil)
	}
}

// R70-B2, R70-B3: stopped at READY, the output is on the screen and keys go
// into the buffer, as in 1.10.0.
func TestRealDriveStoppedScreenAndType(t *testing.T) {
	r := driveRig(t, "10 print \"hello\"\n")
	r.ok("run", map[string]any{"stop_at_ready": true})
	if ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 30}); ws["timed_out"] != false {
		t.Fatalf("wait_stop %v", ws)
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "hello"}); got["found"] != true {
		t.Fatalf("wait_for_screen %v", got)
	}
	if got := r.ok("type", map[string]any{"text": "list\n"}); got["typed"].(float64) != 5 {
		t.Fatalf("type %v", got)
	}
}

// Feedback 56: a game loop with two GETs; RETURN at the first ends a day
// that is computed for about half a second before it prints. After every call
// all answers were read (days plus ignored keys), the screen shows the last
// day, nothing is left in the buffer, and the program runs: it is not left
// stopped at a hook.
func TestRealDriveAnswerKeysNoLeftover(t *testing.T) {
	r := driveRig(t, "5 poke 49152,0:poke 49153,0\n10 get a$:if a$=\"\" then 40\n20 if a$=chr$(13) then gosub 100\n"+
		"40 get b$:if b$=\"\" then 10\n50 poke 49153,peek(49153)+1:goto 10\n"+
		"100 d=d+1:poke 49152,d:for i=1 to 400:next:print \"day\";d:return\n")
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	total := 0
	for i := 0; i < 6; i++ {
		out := r.ok("answer_keys", map[string]any{"keys": []string{"{return}"}, "max_answers": 3 + i%2, "timeout_seconds": 30})
		if out["reason"] != "max_answers" || out["message"] != nil || out["buffer_left"] != "" || out["unfed_keys"] != nil {
			t.Fatalf("call %d: %v", i, out)
		}
		total += int(out["answers"].(float64))
		if p := r.ok("pause", nil); p["reason"] != "pause" {
			t.Fatalf("call %d: the program was left stopped: %v", i, p)
		}
		m := r.ok("read_memory", map[string]any{"address": "$C000", "length": 2})
		kb := r.ok("read_memory", map[string]any{"address": "$00C6", "length": 1})
		r.ok("resume", nil)
		var days, other int
		fmt.Sscanf(m["hex"].(string), "%02x%02x", &days, &other)
		if days+other != total || kb["hex"] != "00" {
			t.Fatalf("call %d: %d days + %d other keys, %d answers; $C6 %v", i, days, other, total, kb["hex"])
		}
		sc := toStrings(out["screen"])
		if last := sc[len(sc)-1]; last != fmt.Sprintf("DAY %d", days) {
			t.Fatalf("call %d: screen ends with %q, %d days", i, last, days)
		}
	}
	r.ok("stop", nil)
}

// Feedback 59: {stop} breaks a running BASIC program into direct mode, where
// variables are set by name, and {stop}{return} still types the RETURN.
func TestRealDriveTypeStopKey(t *testing.T) {
	r := driveRig(t, "10 n=n+1\n20 goto 10\n")
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	got := r.ok("type", map[string]any{"text": "{stop}"})
	if got["stop_pressed"] != float64(1) {
		t.Fatalf("type %v", got)
	}
	if f := r.ok("wait_for_screen", map[string]any{"text": "BREAK IN", "timeout_seconds": 30}); f["found"] != true {
		t.Fatalf("no BREAK IN: %v", f)
	}
	r.ok("type", map[string]any{"text": "n=12345{return}print n{return}"})
	if f := r.ok("wait_for_screen", map[string]any{"text": "12345", "timeout_seconds": 30}); f["found"] != true {
		t.Fatalf("direct mode: %v", f)
	}
}
