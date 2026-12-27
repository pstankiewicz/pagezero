package mcp

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"pagezero/internal/project"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

func TestC64Layout(t *testing.T) {
	ts := c64Layout(0x97, 0x15) // after a reset: bank 0, $0400, upper case ROM
	if ts.addr != 0x0400 || ts.cols != 40 || ts.rows != 25 || ts.lower || ts.charset != "rom upper" {
		t.Errorf("reset %+v", ts)
	}
	ts = c64Layout(0x97, 0x17)
	if !ts.lower || ts.charset != "rom lower" {
		t.Errorf("lower %+v", ts)
	}
	ts = c64Layout(0x95, 0x34) // bank 2 ($8000), screen $8C00, chars $9000 (ROM)
	if ts.addr != 0x8C00 || ts.charset != "rom upper" {
		t.Errorf("bank 2 %+v", ts)
	}
	ts = c64Layout(0x94, 0x1E) // bank 3 ($C000), screen $C400, chars $F800 (RAM)
	if ts.addr != 0xC400 || ts.charset != "ram $F800" {
		t.Errorf("bank 3 %+v", ts)
	}
}

func TestVIC20Layout(t *testing.T) {
	// an unexpanded VIC-20: $9002=$96, $9003=$2E, $9005=$F0: 22x23 at $1E00,
	// colour at $9600, upper case ROM at $8000
	ts := vic20Layout(0x96, 0x2E, 0xF0)
	if ts.cols != 22 || ts.rows != 23 || ts.addr != 0x1E00 || ts.colour != 0x9600 || ts.charset != "rom upper" {
		t.Errorf("unexpanded %+v", ts)
	}
	// 8K expansion: $9002=$16, $9005=$C0: screen $1000, colour $9400
	ts = vic20Layout(0x16, 0x2E, 0xC2)
	if ts.addr != 0x1000 || ts.colour != 0x9400 || !ts.lower {
		t.Errorf("expanded %+v", ts)
	}
}

func TestScreenGlyphs(t *testing.T) {
	codes := []byte{8, 9, 0x20, 0x80 | 1, 28, 0x40, 65}
	sh := shot{layout: textScreen{cols: 7, rows: 1}, codes: codes}
	if got := sh.lines()[0]; got != "HI A£─♠" {
		t.Errorf("upper %q", got)
	}
	sh.layout.lower = true
	if got := sh.lines()[0]; got != "hi a£─A" {
		t.Errorf("lower %q", got)
	}
	sh.shade = true
	if got := sh.lines()[0]; got != "hi a£▒A" {
		t.Errorf("lower shade %q", got)
	}
	sh.layout.lower = false
	if got := sh.lines()[0]; got != "HI A£▒▒" {
		t.Errorf("upper shade %q", got)
	}
	sh.shade = false
	sh.layout.lower = true
	if rev := sh.reverse(); len(rev) != 1 || rev[0] != "...#..." {
		t.Errorf("reverse %v", rev)
	}
	if !screenHas([]string{"  READY.  ", "x"}, "ready.") || screenHas([]string{"rea", "dy"}, "ready!") || !screenHas([]string{"   rea", "dy   "}, "ready") {
		t.Error("screenHas")
	}
}

// liveRig is a rig with a running debug session.
func liveRig(t *testing.T) *rig {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	r.dbg.Mem[0xDD00], r.dbg.Mem[0xD018] = 0x97, 0x15
	for i := 0; i < 1000; i++ {
		r.dbg.Mem[0x0400+i] = 0x20
	}
	copy(r.dbg.Mem[0x0400+40:], []byte{18, 5, 1, 4, 25, 46}) // READY.
	r.dbg.Mem[0x0400+80] = 0xA0                              // a reverse space: the cursor
	r.dbg.Mem[0xD800] = 0xFE
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 0x20, 0x08 // a program is loaded
	if run := r.ok("run", nil); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	return r
}

func TestScreenTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	if _, isErr, text := r.tool("screen", nil); !isErr || !strings.Contains(text, "run first") {
		t.Fatalf("no program: %q", text)
	}
	r = liveRig(t)
	sc := r.ok("screen", map[string]any{"colours": true, "codes": true})
	lines := sc["lines"].([]any)
	if len(lines) != 25 || lines[1] != "READY."+strings.Repeat(" ", 34) || sc["address"] != "$0400" || sc["charset"] != "rom upper" {
		t.Fatalf("screen %v", sc)
	}
	if rev := sc["reverse"].([]any); rev[2] != "#"+strings.Repeat(".", 39) {
		t.Errorf("reverse %v", rev[2])
	}
	if col := sc["colours"].([]any); !strings.HasPrefix(col[0].(string), "e") {
		t.Errorf("colours %v", col[0])
	}
	if codes := sc["codes"].([]any); !strings.HasPrefix(codes[1].(string), "1205010419") {
		t.Errorf("codes %v", codes[1])
	}

	// a screenshot goes into the build folder only
	r.dbg.Display = binmon.Display{DebugWidth: 4, DebugHeight: 2, InnerWidth: 4, InnerHeight: 2, BitsPerPixel: 8, Pixels: []byte{0, 1, 2, 3, 4, 5, 6, 7}}
	sc = r.ok("screen", map[string]any{"png": "build/shots/a.png"})
	if sc["png"] != "build/shots/a.png" {
		t.Fatalf("png %v", sc)
	}
	f, err := os.Open(filepath.Join(r.root, "build", "shots", "a.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil || img.Bounds().Dx() != 4 || img.Bounds().Dy() != 2 {
		t.Fatalf("png %v %v", err, img)
	}
	for _, bad := range []string{"a.png", "build/a.txt", "../build/a.png", "build/../../a.png", "/tmp/a.png", `C:\a.png`, "build/.git/a.png", "build"} {
		if _, isErr, text := r.tool("screen", map[string]any{"png": bad}); !isErr {
			t.Errorf("png %q accepted: %s", bad, text)
		}
	}
}

func TestWaitForScreen(t *testing.T) {
	r := liveRig(t)
	got := r.ok("wait_for_screen", map[string]any{"text": "ready.", "timeout_seconds": 2})
	if got["found"] != true {
		t.Fatalf("%v", got)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		r.dbg.WriteMemory(context.Background(), "", 0x0400+120, []byte{7, 1, 13, 5, 32, 15, 22, 5, 18})
	}()
	got = r.ok("wait_for_screen", map[string]any{"text": "GAME OVER", "timeout_seconds": 5})
	if got["found"] != true {
		t.Fatalf("late text %v", got)
	}
	start := time.Now()
	got = r.ok("wait_for_screen", map[string]any{"text": "never", "timeout_seconds": 1})
	if got["found"] != false || time.Since(start) > 4*time.Second {
		t.Fatalf("missing text %v", got)
	}
	for _, bad := range []map[string]any{{"text": ""}, {"text": "a\nb"}, {"text": "x", "timeout_seconds": 601}} {
		if _, isErr, _ := r.tool("wait_for_screen", bad); !isErr {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestStopAtReady(t *testing.T) {
	r := liveRigWith(t, map[string]any{"stop_at_ready": true})
	if n := r.dbg.Count(`AddBreakpoint :0 basic=false cond="@cpu:$3a != $ff" ignore=0 log="" off=false addr=$A84B`); n != 1 {
		t.Fatalf("end hook not set: %v", r.dbg.Calls())
	}
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 30, 0
	go func() {
		for r.dbg.Count("RunTo a480") == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		r.dbg.StopAt(0xA480, debugger.ReasonRunTo, "", 0)
	}()
	r.dbg.StopAt(0xA84B, debugger.ReasonBreakpoint, "", 0)
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 5})
	if ws["reason"] != "BASIC ready" || ws["ended"] != "END" || ws["basic_line"].(float64) != 30 || ws["ready"] != true || ws["pc"] != "$A480" {
		t.Fatalf("wait_stop %v", ws)
	}
	// a run time error also goes on to READY
	r.ok("resume", nil)
	go func() {
		for r.dbg.Count("RunTo a480") < 2 {
			time.Sleep(5 * time.Millisecond)
		}
		r.dbg.StopAt(0xA480, debugger.ReasonRunTo, "", 0)
	}()
	r.dbg.StopAt(0xA437, debugger.ReasonBasicError, "", 0)
	ws = r.ok("wait_stop", map[string]any{"timeout_seconds": 5})
	if ws["reason"] != "BASIC ready" || ws["ended"] != "error" || ws["ready"] != true {
		t.Fatalf("error %v", ws)
	}
	if _, isErr, text := r.tool("run", map[string]any{"stop_at_ready": true, "debug": false}); !isErr || !strings.Contains(text, "debugger") {
		t.Errorf("plain run with stop_at_ready: %q", text)
	}
}

func TestUntilReadyArmsTheHook(t *testing.T) {
	r := liveRig(t)
	if ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 1, "until_ready": true}); ws["timed_out"] != true {
		t.Fatalf("%v", ws)
	}
	if r.dbg.Count("AddBreakpoint") != 1 || !strings.Contains(strings.Join(r.dbg.Calls(), "\n"), "addr=$A84B") {
		t.Fatalf("calls %v", r.dbg.Calls())
	}
}

// closeGate puts the start gate back to "the program has not started": run
// waits for the start and so opens it before a test can look.
func closeGate(r *rig) {
	r.srv.cmu.Lock()
	r.srv.gateOpen = false
	r.srv.cmu.Unlock()
}

func liveRigWith(t *testing.T, runArgs map[string]any) *rig {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{})
	r.init()
	if run := r.ok("run", runArgs); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	return r
}

func TestScreenPNGAndCharsetRemarks(t *testing.T) {
	if pngMachineRefusal("vic20") == "" || pngMachineRefusal("c64") != "" {
		t.Error("png machine refusal")
	}
	ts := vic20Layout(0x96, 0x2E, 0xF1)
	if ts.charset != "rom upper (reversed)" || ts.lower {
		t.Errorf("nibble 1 %+v", ts)
	}
	ts = vic20Layout(0x96, 0x2E, 0xF3)
	if ts.charset != "rom lower (reversed)" || !ts.lower {
		t.Errorf("nibble 3 %+v", ts)
	}
	if !hasBuildPrefix("build/a.png") || hasBuildPrefix("build/") || hasBuildPrefix("src/a.png") {
		t.Error("build prefix")
	}
	if project.FoldCase() != hasBuildPrefix("BUILD/a.png") {
		t.Error("BUILD/ follows the file system's case rule")
	}
}

// The stop at READY is per run: stop and a run without it take it out, and
// a breakpoint of the agent's own is never changed.
func TestStopAtReadyIsPerRun(t *testing.T) {
	r := liveRigWith(t, map[string]any{"stop_at_ready": true})
	bps := &r.srv.controller().Breakpoints
	if _, ok := bps.GetAddr(0xA84B); !ok || r.srv.readyAt.end == 0 {
		t.Fatal("not armed")
	}
	r.ok("stop", nil)
	if _, ok := bps.GetAddr(0xA84B); ok || r.srv.readyAt.end != 0 {
		t.Fatalf("stop left it: %v %+v", bps.List(), r.srv.readyAt)
	}
	// armed again, then a plain run
	r.ok("run", map[string]any{"stop_at_ready": true})
	r.ok("stop", nil)
	r.ok("run", map[string]any{"stop_at_ready": true})
	r.ok("wait_stop", map[string]any{"timeout_seconds": 1, "until_ready": true})
	r.ok("stop", nil)
	r.ok("run", nil)
	if _, ok := bps.GetAddr(0xA84B); ok || r.srv.readyAt.end != 0 {
		t.Fatalf("plain run kept it: %v", bps.List())
	}
	r.ok("stop", nil)
	// the agent's own breakpoint: refused, kept as it was
	r.ok("set_breakpoint", map[string]any{"address": 0xA84B})
	if _, isErr, text := r.tool("run", map[string]any{"stop_at_ready": true}); !isErr || !strings.Contains(text, "already") {
		t.Fatalf("own breakpoint: %v %q", isErr, text)
	}
	if b, ok := bps.GetAddr(0xA84B); !ok || b.Condition != "" {
		t.Fatalf("own breakpoint changed: %+v", b)
	}
	r.ok("stop", nil)
	if _, ok := bps.GetAddr(0xA84B); !ok {
		t.Error("stop removed the agent's breakpoint")
	}
}

func TestReadyHooksCurrentMachines(t *testing.T) {
	if _, err := readyHooksFor("c64"); err != nil {
		t.Error(err)
	}
	if _, err := readyHooksFor("vic20"); err == nil || !strings.Contains(err.Error(), "C64 only") {
		t.Errorf("vic20: %v", err)
	}
}

// The graphics characters of the frame glyphs the owner listed, and the
// table: every code has a glyph, only the dither patterns stay "▒".
func TestGraphicsGlyphs(t *testing.T) {
	for code, want := range map[byte]rune{64: '─', 93: '│', 107: '├', 91: '┼', 113: '┴', 110: '┐', 112: '┌', 109: '└', 125: '┘', 114: '┬', 115: '┤',
		65: '♠', 83: '♥', 88: '♣', 90: '♦', 81: '●', 87: '○', 77: '╲', 78: '╱', 86: '╳', 94: 'π', 97: '▌', 98: '▄', 99: '▔', 100: '▁',
		118: '▐', 120: '▀', 123: '▖', 108: '▗', 126: '▘', 124: '▝', 127: '▚', 96: ' ', 102: '▒', 85: '╭'} {
		if got := screenGlyph(code, false, true); got != want {
			t.Errorf("upper %d: %c, want %c", code, got, want)
		}
		if got := screenGlyph(code|0x80, false, true); got != want {
			t.Errorf("upper reverse %d: %c", code, got)
		}
		if code < 65 || code > 90 { // the lower case set has letters at 65-90
			if got := screenGlyph(code, true, true); code != 94 && got != want {
				t.Errorf("lower %d: %c, want %c", code, got, want)
			}
		}
		if got := screenGlyph(code, false, false); got != '▒' && code != 96 {
			t.Errorf("shade %d: %c", code, got)
		}
	}
	// the lower case set differs at $5E, $5F, $69 and $7A
	for code, want := range map[byte]rune{94: '▒', 95: '▒', 105: '▒', 122: '✓'} {
		if got := screenGlyph(code, true, true); got != want {
			t.Errorf("lower %d: %c, want %c", code, got, want)
		}
	}
	shades := 0
	for c := 64; c < 128; c++ {
		if screenGlyph(byte(c), false, true) == '▒' {
			shades++
		}
	}
	if shades != 3 { // $5C, $66 and $68
		t.Errorf("%d codes stay ▒ in the upper set", shades)
	}
}

// wait_for_screen does not match before the program of the run has started.
func TestWaitForScreenGate(t *testing.T) {
	r := liveRig(t)
	closeGate(r)
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 0x03, 0x08 // nothing loaded yet: the boot screen
	clear(r.dbg.Mem[0x0801:0x0809])               // the fake already holds the program: the boot has not
	got := r.ok("wait_for_screen", map[string]any{"text": "ready.", "timeout_seconds": 1})
	if got["found"] != false || got["started"] != false || got["message"] == nil {
		t.Fatalf("before the start %v", got)
	}
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 0x20, 0x08 // loaded, RUN waits in the keyboard buffer
	r.dbg.Mem[0xC6], r.dbg.Mem[0x3A] = 4, 0xFF    // direct mode
	if got = r.ok("wait_for_screen", map[string]any{"text": "ready.", "timeout_seconds": 1}); got["found"] != false {
		t.Fatalf("RUN not consumed %v", got)
	}
	r.dbg.Mem[0xC6] = 0
	if got = r.ok("wait_for_screen", map[string]any{"text": "ready.", "timeout_seconds": 1}); got["found"] != true {
		t.Fatalf("after the start %v", got)
	}
	// once started it stays so, even if the memory changes
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 0, 0
	if got = r.ok("wait_for_screen", map[string]any{"text": "ready.", "timeout_seconds": 1}); got["found"] != true {
		t.Fatalf("latched %v", got)
	}
	if _, isErr, _ := r.tool("wait_for_screen", map[string]any{"text": "x", "graphics": "bogus"}); !isErr {
		t.Error("bad graphics accepted")
	}
}

// A stopped program's screenshot is VICE's last frame, cut to the visible
// 320x200 like a running one's, with a note; when VICE's frame cannot be
// read it is drawn from memory (also 320x200), with source and note saying so.
func TestScreenPNGStopped(t *testing.T) {
	for _, c := range []struct {
		name   string
		d      binmon.Display
		source string
		note   string
	}{
		{"vice", fakeDisplay(312, 2), "vice", "raster split"},
		{"memory", binmon.Display{DebugWidth: 4, DebugHeight: 2, InnerWidth: 4, InnerHeight: 2, BitsPerPixel: 16, Pixels: make([]byte, 16)}, "memory", "cannot show raster splits"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := liveRig(t)
			r.dbg.Display = c.d
			r.dbg.StopAt(0x0900, debugger.ReasonRunTo, "", 0)
			r.ok("wait_stop", map[string]any{"timeout_seconds": 5})
			sc := r.ok("screen", map[string]any{"png": "build/stopped.png"})
			if sc["png"] != "build/stopped.png" || sc["source"] != c.source || !strings.Contains(sc["note"].(string), c.note) {
				t.Fatalf("png %v", sc)
			}
			f, err := os.Open(filepath.Join(r.root, "build", "stopped.png"))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
				t.Fatalf("png %v %v", err, img.Bounds())
			}
		})
	}
}

// wait_stop until_ready: a program that ended before the stop was armed is
// seen at once, and nothing stays armed.
func TestUntilReadyAlreadyEnded(t *testing.T) {
	r := liveRig(t)
	r.dbg.Mem[0x3A], r.dbg.Mem[0xC6] = 0xFF, 0 // direct mode: the program ended
	start := time.Now()
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 10, "until_ready": true})
	if ws["reason"] != "BASIC ready" || ws["already_ready"] != true || ws["timed_out"] != false || time.Since(start) > 3*time.Second {
		t.Fatalf("%v after %v", ws, time.Since(start))
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(0xA84B); ok {
		t.Error("the stop at READY stayed armed")
	}
}

// On timeout the stop at READY is removed, so the END of the next RUN does
// not stop early; a new call arms it again.
func TestUntilReadyTimeoutDisarms(t *testing.T) {
	r := liveRig(t)
	r.dbg.Mem[0x3A] = 0 // a program is running
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 1, "until_ready": true})
	if ws["timed_out"] != true || ws["ready_stop_disarmed"] != true || ws["message"] == nil {
		t.Fatalf("%v", ws)
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(0xA84B); ok {
		t.Fatal("the stop at READY stayed armed after the timeout")
	}
	ws = r.ok("wait_stop", map[string]any{"timeout_seconds": 1, "until_ready": true})
	if ws["timed_out"] != true {
		t.Fatalf("second wait %v", ws)
	}
}

// A machine code program at $0801 that uses $2D/$2E as its own zero page:
// VARTAB says nothing, but its bytes are in RAM and RUN was taken.
func TestWaitForScreenGateMachineCode(t *testing.T) {
	r := liveRig(t)
	closeGate(r)
	r.srv.cmu.Lock()
	head, end := append([]byte(nil), r.srv.gateHead...), r.srv.gateEnd
	r.srv.cmu.Unlock()
	if len(head) == 0 || end <= 0x0801 {
		t.Fatalf("gate does not know the program: %v %d", head, end)
	}
	args := map[string]any{"text": "ready.", "timeout_seconds": 1}
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 0, 0 // the program's own zero page
	r.dbg.Mem[0x3A], r.dbg.Mem[0xC6] = 0, 0 // CURLIN is line 10, RUN taken
	// nothing of the program in RAM: the boot screen
	clear(r.dbg.Mem[0x0801:0x0809])
	if got := r.ok("wait_for_screen", args); got["found"] != false || got["started"] != false {
		t.Fatalf("garbage RAM %v head %v", got, head)
	}
	copy(r.dbg.Mem[0x0801:], head)
	r.dbg.Mem[0xC6] = 4 // RUN still in the buffer
	if got := r.ok("wait_for_screen", args); got["found"] != false {
		t.Fatalf("RUN not consumed %v", got)
	}
	r.dbg.Mem[0xC6] = 0
	if got := r.ok("wait_for_screen", args); got["found"] != true {
		t.Fatalf("machine code program %v", got)
	}
}

// A stop at READY that run armed stays armed when a wait_stop until_ready
// times out; the wait's own is removed (TestUntilReadyTimeoutDisarms).
func TestUntilReadyTimeoutKeepsRunsStop(t *testing.T) {
	r := liveRigWith(t, map[string]any{"stop_at_ready": true})
	r.dbg.Mem[0x3A] = 0
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 1, "until_ready": true})
	if ws["timed_out"] != true || ws["ready_stop_disarmed"] != false || !strings.Contains(ws["message"].(string), "stays armed") {
		t.Fatalf("%v", ws)
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(0xA84B); !ok || r.srv.readyAt.end == 0 {
		t.Fatal("the run's stop at READY was removed")
	}
}

// run warp: the speed limit goes off through the monitor; stop ends it with
// the emulator, so a later run has nothing to undo.
func TestRunWarp(t *testing.T) {
	r := liveRigWith(t, map[string]any{"warp": true})
	if len(r.warps) != 1 || !r.warps[0] {
		t.Fatalf("warps %v", r.warps)
	}
	r.ok("stop", nil)
	r.ok("run", nil)
	if len(r.warps) != 1 {
		t.Fatalf("stop forgets the warp: %v", r.warps)
	}
}

// wait_for_screen stable_ms: a match counts once the screen has stayed the
// same for that long; a screen that keeps changing never settles.
func TestWaitForScreenStable(t *testing.T) {
	r := liveRig(t)
	got := r.ok("wait_for_screen", map[string]any{"text": "ready.", "stable_ms": 400, "timeout_seconds": 5})
	if got["found"] != true || got["stable"] != true || got["seconds"].(float64) < 0.4 {
		t.Fatalf("settled %v", got)
	}
	if got = r.ok("wait_for_screen", map[string]any{"stable_ms": 300, "timeout_seconds": 5}); got["found"] != true {
		t.Fatalf("no text %v", got)
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := byte(0); ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				_ = r.dbg.WriteMemory(context.Background(), debugger.BankRAM, 0x0400+500, []byte{i})
			}
		}
	}()
	got = r.ok("wait_for_screen", map[string]any{"text": "ready.", "stable_ms": 1000, "timeout_seconds": 2})
	close(stop)
	<-done
	if got["found"] != false {
		t.Fatalf("changing screen %v", got)
	}
	if _, isErr, _ := r.tool("wait_for_screen", map[string]any{}); !isErr {
		t.Error("neither text nor stable_ms accepted")
	}
}

// type wait "read": returns when the program is at a key wait again.
func TestTypeWaitRead(t *testing.T) {
	r := liveRig(t)
	go func() {
		for r.dbg.Count("AddBreakpoint") < 2 { // the hooks are in
			time.Sleep(2 * time.Millisecond)
		}
		r.dbg.StopAt(hookGetin, debugger.ReasonBreakpoint, "", 0)
	}()
	out := r.ok("type", map[string]any{"text": "x", "wait": "read", "timeout_seconds": 5})
	if out["waiting"] != true || out["typed"].(float64) != 1 {
		t.Fatalf("%v", out)
	}
	for _, ad := range []uint16{hookGetin, hookInput} {
		if _, ok := r.srv.controller().Breakpoints.GetAddr(ad); ok {
			t.Errorf("breakpoint %04X stayed", ad)
		}
	}
	// nothing waits: it says so after the timeout
	out = r.ok("type", map[string]any{"text": "y", "wait": "read", "timeout_seconds": 1})
	if out["waiting"] != false || out["message"] == nil {
		t.Fatalf("%v", out)
	}
	if _, isErr, _ := r.tool("type", map[string]any{"text": "y", "wait": "no"}); !isErr {
		t.Error("bad wait accepted")
	}
}

// run ti: TI is written when the autostart stops at BASIC's RUN, and the
// hook is gone after; without the stop it is written late.
func TestRunTI(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	go func() {
		for r.dbg.Count("AddBreakpoint") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		r.dbg.StopAt(hookRun, debugger.ReasonBreakpoint, "", 0)
	}()
	run := r.ok("run", map[string]any{"ti": 0x010203})
	if run["ti_applied"] != "before RUN" || run["ti"].(float64) != 0x010203 {
		t.Fatalf("%v", run)
	}
	v, _ := r.dbg.ReadMemory(context.Background(), debugger.BankRAM, 0xA0, 3)
	if !bytes.Equal(v.Data, []byte{1, 2, 3}) {
		t.Errorf("TI bytes %v", v.Data)
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(hookRun); ok {
		t.Error("the RUN hook stayed")
	}
	r.ok("stop", nil)
	for _, bad := range []any{-1, 5184000, "now", 1.5, true} {
		if _, isErr, _ := r.tool("run", map[string]any{"ti": bad}); !isErr {
			t.Errorf("ti %v accepted", bad)
		}
	}
	if v, use, msg := parseTI([]byte(`"random"`)); !use || msg != "" || v > maxTI {
		t.Errorf("random %d %v %q", v, use, msg)
	}
	if _, use, _ := parseTI(nil); use {
		t.Error("no ti means unchanged")
	}
}

// run says when the autostart did not start the program, and type does not
// type before the program has started.
func TestAutostartNotStarted(t *testing.T) {
	old, oldBoot := autostartWait, bootWait
	autostartWait, bootWait = 300*time.Millisecond, 600*time.Millisecond
	defer func() { autostartWait, bootWait = old, oldBoot }()
	r := newRig(t, opts{})
	r.init()
	// the fake puts the program in memory, but BASIC stays in direct mode
	// with RUN waiting: nothing ran
	_ = r.dbg.WriteMemory(context.Background(), debugger.BankRAM, 0x3A, []byte{0xFF})
	_ = r.dbg.WriteMemory(context.Background(), debugger.BankRAM, 0xC6, []byte{3})
	_, isErr, text := r.tool("run", nil)
	if !isErr || !strings.Contains(text, `"autostart":"not started"`) || !strings.Contains(text, `"started":false`) {
		t.Fatalf("%q", text)
	}
	if _, isErr, text := r.tool("type", map[string]any{"text": "x", "timeout_seconds": 1}); !isErr || !strings.Contains(text, "not started") {
		t.Fatalf("type before the start: %v %q", isErr, text)
	}
}

// R69-B2: a breakpoint that stops the boot ends run's wait at once; run
// reports the start and the stop, never "not started".
func TestRunStoppedDuringBoot(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	// BASIC never leaves direct mode with RUN waiting: the gate stays shut
	_ = r.dbg.WriteMemory(context.Background(), debugger.BankRAM, 0x3A, []byte{0xFF})
	_ = r.dbg.WriteMemory(context.Background(), debugger.BankRAM, 0xC6, []byte{3})
	go func() {
		time.Sleep(600 * time.Millisecond)
		r.dbg.StopAt(0xEA31, debugger.ReasonBreakpoint, "", 0)
	}()
	start := time.Now()
	run := r.ok("run", nil)
	if run["started"] != true || run["autostart"] != nil || time.Since(start) > 10*time.Second {
		t.Fatalf("run %v after %v", run, time.Since(start))
	}
	sess, _ := run["session"].(map[string]any)
	if sess == nil || sess["state"] != "stopped" {
		t.Fatalf("session %v", run["session"])
	}
}

// R69-B3: the blinking cursor does not break stable_ms.
func TestWaitForScreenStableIgnoresCursor(t *testing.T) {
	r := liveRig(t)
	r.dbg.Mem[0xD3], r.dbg.Mem[0xD6] = 0, 2 // the cursor cell is the reverse space at row 2
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for on := false; ; on = !on {
			select {
			case <-stop:
				return
			case <-time.After(30 * time.Millisecond):
				c := byte(0x20)
				if on {
					c = 0xA0
				}
				_ = r.dbg.WriteMemory(context.Background(), debugger.BankRAM, 0x0400+80, []byte{c})
			}
		}
	}()
	got := r.ok("wait_for_screen", map[string]any{"text": "ready.", "stable_ms": 500, "timeout_seconds": 5})
	close(stop)
	<-done
	if got["found"] != true || got["stable"] != true {
		t.Fatalf("blinking cursor %v", got)
	}
}

// R69-P1: a stop at READY that a wait_stop armed and left behind (the wait
// ended on another stop) is removed, and a later wait does not take it for
// run's.
func TestUntilReadyLeftoverIsNotRuns(t *testing.T) {
	r := liveRig(t)
	bps := &r.srv.controller().Breakpoints
	r.dbg.Mem[0x3A] = 0
	go func() {
		time.Sleep(200 * time.Millisecond)
		r.dbg.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
	}()
	ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 5, "until_ready": true})
	if ws["timed_out"] != false {
		t.Fatalf("first wait %v", ws)
	}
	if _, ok := bps.GetAddr(0xA84B); ok || r.srv.readyAt.end != 0 {
		t.Fatalf("leftover stop at READY: %v", bps.List())
	}
	r.ok("resume", nil)
	ws = r.ok("wait_stop", map[string]any{"timeout_seconds": 1, "until_ready": true})
	if ws["timed_out"] != true || ws["ready_stop_disarmed"] != true || strings.Contains(ws["message"].(string), "run armed") {
		t.Fatalf("second wait %v", ws)
	}
	if _, ok := bps.GetAddr(0xA84B); ok {
		t.Fatal("the wait's own stop stayed")
	}
}

// R69-P4: a program that clears the zero page or overwrites its own start
// opens the gate once it was seen in RAM and RUN has left the buffer.
func TestWaitForScreenGateLatchedLoad(t *testing.T) {
	for _, name := range []string{"zeropage", "stub"} {
		t.Run(name, func(t *testing.T) {
			r := liveRig(t)
			closeGate(r)
			r.srv.cmu.Lock()
			head := append([]byte(nil), r.srv.gateHead...)
			r.srv.gateLoaded = false
			r.srv.cmu.Unlock()
			args := map[string]any{"text": "ready.", "timeout_seconds": 1}
			// loaded, RUN waits in the buffer, VARTAB does not tell
			r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 3, 8
			r.dbg.Mem[0x3A], r.dbg.Mem[0xC6] = 0xFF, 4
			copy(r.dbg.Mem[0x0801:], head)
			if got := r.ok("wait_for_screen", args); got["found"] != false {
				t.Fatalf("RUN pending %v", got)
			}
			// RUN taken, the program has wiped what the gate looks at
			r.dbg.Mem[0xC6] = 0
			if name == "zeropage" {
				r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 0, 0
			} else {
				clear(r.dbg.Mem[0x0801:0x0809])
			}
			if got := r.ok("wait_for_screen", args); got["found"] != true {
				t.Fatalf("started program %v", got)
			}
		})
	}
}

// R69-P4: "not started" is an error only when it is sure; when the program
// is in RAM and RUN was taken it is a warning, and type is not refused.
func TestAutostartUnconfirmedIsWarning(t *testing.T) {
	old, oldBoot := autostartWait, bootWait
	autostartWait, bootWait = 300*time.Millisecond, 600*time.Millisecond
	defer func() { autostartWait, bootWait = old, oldBoot }()
	r := newRig(t, opts{})
	r.init()
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = 3, 8
	r.dbg.Mem[0x3A], r.dbg.Mem[0xC6] = 0xFF, 0
	run, isErr, text := r.tool("run", nil)
	_ = run
	if isErr || !strings.Contains(text, `"autostart":"unconfirmed"`) || !strings.Contains(text, `"warning"`) || !strings.Contains(text, `"started":true`) {
		t.Fatalf("%v %q", isErr, text)
	}
	if _, isErr, text := r.tool("type", map[string]any{"text": "x", "timeout_seconds": 1}); isErr && strings.Contains(text, "not started") {
		t.Fatalf("type refused: %q", text)
	}
}

// Item 39: a stop nobody asked for (the emulator halted at reset) while run
// waits for RUN does not stay: run says "late", takes the hook out and leaves
// the program running.
func TestRunTILateLeavesRunning(t *testing.T) {
	old := runHookWait
	runHookWait = 300 * time.Millisecond
	defer func() { runHookWait = old }()
	r := newRig(t, opts{})
	r.init()
	go func() {
		for r.dbg.Count("AddBreakpoint") < 1 {
			time.Sleep(2 * time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
		r.dbg.StopAt(0xFD75, debugger.ReasonOther, "", 0)
	}()
	run := r.ok("run", map[string]any{"ti": "random", "warp": true})
	if run["ti_applied"] != "late (RUN was not seen)" {
		t.Fatalf("%v", run)
	}
	if sess, _ := run["session"].(map[string]any); sess == nil || sess["state"] != "running" {
		t.Fatalf("the program is not running: %v", run["session"])
	}
	if _, ok := r.srv.controller().Breakpoints.GetAddr(hookRun); ok {
		t.Error("the RUN hook stayed")
	}
}

// Item 39 and R70-B2/B3: on a stopped emulator wait_for_screen reads the
// screen once (found answers as when it runs, a miss is refused at once) and
// type feeds the buffer as in 1.10.0, except with wait "read".
func TestStoppedEmulatorRefusesWaiting(t *testing.T) {
	r := liveRig(t)
	r.dbg.StopAt(0xFD75, debugger.ReasonOther, "", 0)
	// StopAt only queues the event: wait until the debug session has it.
	for d := r.srv.controller().Debug(); !d.Status().Stopped(); {
		time.Sleep(time.Millisecond)
	}
	begin := time.Now()
	_, isErr, text := r.tool("wait_for_screen", map[string]any{"text": "x", "timeout_seconds": 60})
	if !isErr || !strings.Contains(text, "emulator is stopped") || !strings.Contains(text, "$FD75") || !strings.Contains(text, "resume") {
		t.Errorf("miss: %v %q", isErr, text)
	}
	if time.Since(begin) > 2*time.Second {
		t.Error("wait_for_screen waited")
	}
	if got := r.ok("wait_for_screen", map[string]any{"text": "ready.", "timeout_seconds": 60}); got["found"] != true {
		t.Errorf("found on a stopped screen: %v", got)
	}
	if got := r.ok("wait_for_screen", map[string]any{"stable_ms": 300, "timeout_seconds": 60}); got["found"] != true || got["stable"] != true {
		t.Errorf("stable on a stopped screen: %v", got)
	}
	got := r.ok("type", map[string]any{"text": "abc"})
	if got["typed"].(float64) != 3 || got["left"].(float64) != 0 {
		t.Errorf("type: %v", got)
	}
	got = r.ok("type", map[string]any{"text": "abcdefghijklmnop"})
	if got["left"].(float64) == 0 || !strings.Contains(got["message"].(string), "resume") {
		t.Errorf("long type: %v", got)
	}
	_, isErr, text = r.tool("type", map[string]any{"text": "y", "wait": "read"})
	if !isErr || !strings.Contains(text, "emulator is stopped") {
		t.Errorf("wait read: %v %q", isErr, text)
	}
}

// R71-R1: a stop that comes while wait_for_screen waits ends the wait at once
// with the stopped answer.
func TestWaitForScreenEndsOnStop(t *testing.T) {
	r := liveRig(t)
	go func() {
		time.Sleep(300 * time.Millisecond)
		r.dbg.StopAt(0xFD75, debugger.ReasonBreakpoint, "", 0)
	}()
	begin := time.Now()
	_, isErr, text := r.tool("wait_for_screen", map[string]any{"text": "never", "timeout_seconds": 30})
	if !isErr || !strings.Contains(text, "emulator is stopped") || !strings.Contains(text, "$FD75") || !strings.Contains(text, "resume") {
		t.Errorf("%v %q", isErr, text)
	}
	if time.Since(begin) > 5*time.Second {
		t.Error("the wait went on after the stop")
	}
}

// R71-R3/P2/R4: stop-report fields. A cartridge run names no ROM routine;
// an unnamed ROM address is shown once; basic_line only for BASIC programs.
func TestStopReportROMFields(t *testing.T) {
	r := liveRig(t)
	d := r.srv.controller().Debug()
	ctx := context.Background()
	r.dbg.Mem[0x01] = 0x37
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 10, 0
	m := map[string]any{}
	heapROMStop(ctx, d, m, 0xEA31, false)
	if v, ok := m["rom_routine"].(string); ok && strings.Count(v, "$EA31") != 1 {
		t.Errorf("rom_routine %q", v)
	}
	if d.Basic() != (m["basic_line"] != nil) {
		t.Errorf("basic_line %v with Basic() %v", m["basic_line"], d.Basic())
	}
	m = map[string]any{}
	heapROMStop(ctx, d, m, 0xEA31, true)
	if m["rom_routine"] != nil {
		t.Errorf("cartridge run named a ROM routine: %v", m)
	}
	r.dbg.Mem[0x01] = 0x35 // I/O, no ROM
	m = map[string]any{}
	heapROMStop(ctx, d, m, 0xEA31, false)
	if m["rom_routine"] != nil {
		t.Errorf("RAM banked in: %v", m)
	}
}

// R70-B1: run with ti continues exactly once. A user breakpoint that stops
// the program right after the hook's Continue stays stopped.
func TestRunTIKeepsUserBreakpointAfterHook(t *testing.T) {
	for i := range 20 {
		r := newRig(t, opts{})
		r.init()
		go func() {
			for r.dbg.Count("AddBreakpoint") < 1 {
				time.Sleep(2 * time.Millisecond)
			}
			time.Sleep(20 * time.Millisecond)
			r.dbg.StopAt(hookRun, debugger.ReasonBreakpoint, "", 0)
			for r.dbg.Count("Continue") < 1 {
				time.Sleep(time.Millisecond)
			}
			r.dbg.StopAt(0x0810, debugger.ReasonBreakpoint, "", 0)
		}()
		run := r.ok("run", map[string]any{"ti": 5})
		if n := r.dbg.Count("Continue"); n != 1 {
			t.Fatalf("round %d: %d Continue calls, run %v", i, n, run)
		}
		_ = run
		ws := r.ok("wait_stop", map[string]any{"timeout_seconds": 3})
		if ws["timed_out"] != false {
			t.Fatalf("round %d: the user breakpoint was let go: %v", i, ws)
		}
		if n := r.dbg.Count("Continue"); n != 1 {
			t.Fatalf("round %d: %d Continue calls after the stop", i, n)
		}
		r.ok("stop", nil)
	}
}

// R70-P1: a breakpoint of the user's own at $A871 (run did not arm the hook)
// is never let go by settleRun; run's own hook stop is.
func TestSettleRunKeepsUserBreakpointAtRunHook(t *testing.T) {
	r := liveRig(t)
	d := r.srv.controller().Debug()
	r.dbg.StopAt(hookRun, debugger.ReasonBreakpoint, "", 0)
	for !d.Status().Stopped() {
		time.Sleep(time.Millisecond)
	}
	r.srv.settleRun(context.Background(), d, false, 0)
	if n := r.dbg.Count("Continue"); n != 0 || !d.Status().Stopped() {
		t.Fatalf("user breakpoint released: %d Continue calls", n)
	}
	r.srv.settleRun(context.Background(), d, true, 0)
	if n := r.dbg.Count("Continue"); n != 1 {
		t.Fatalf("run's own hook stop kept: %d Continue calls", n)
	}
}
