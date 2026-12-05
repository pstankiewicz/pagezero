package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// The end-to-end tests of the debugger run a real VICE and a real assembler,
// and open an emulator window, so they run only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealDebug -v
//
// Sound is the dummy device, as in every test that starts VICE. They drive the
// debugger through the controller, the way the window does.

// acmeSource is a BASIC stub (10 SYS2061) and a loop. The line numbers matter:
// the tests set a breakpoint on line 5.
const acmeSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   ldx #0
loop    inx
        stx $d020
        jmp loop
`

type realDebug struct {
	t   *testing.T
	ctl *Controller
	prj *project.Project
}

func newRealDebug(t *testing.T, files map[string]string, toml string, tweak ...func(*settings.Settings)) *realDebug {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	files[project.FileName] = toml
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prj, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	deps := DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		for _, f := range tweak {
			f(&s)
		}
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		s, err := vice.Launch(ctx, cfg, prog)
		if err != nil {
			return nil, err
		}
		return s, nil
	}
	ctl := NewController(deps, nil)
	t.Cleanup(ctl.Shutdown)
	return &realDebug{t: t, ctl: ctl, prj: prj}
}

// waitStop waits for a stop newer than gen and returns the status.
func (r *realDebug) waitStop(what string, gen uint64) Status {
	r.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		st := r.ctl.Status()
		if st.Kind == KindError || st.Kind == KindCrashed || st.Kind == KindBuildFailed {
			r.t.Fatalf("waiting for %s: %+v %v", what, st.Kind, st.Err)
		}
		if st.Debug.Stopped() && st.Debug.Gen > gen && st.Debug.Stop != nil {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.t.Fatalf("timed out waiting for %s; status %+v", what, r.ctl.Status())
	return Status{}
}

func (r *realDebug) wantStop(what string, st Status, file string, line int, reason debugger.Reason) {
	r.t.Helper()
	s := st.Debug.Stop
	if !s.HasLine || s.File != file || s.Line != line || s.Reason != reason {
		r.t.Fatalf("%s: stopped at %s:%d (has line %v) for %v, want %s:%d for %v (PC %#04x)",
			what, s.File, s.Line, s.HasLine, s.Reason, file, line, reason, s.PC)
	}
}

func TestRealDebugAsm(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": acmeSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	// Line 5 is "loop inx"; line 6 is "stx $d020".
	if !r.ctl.ToggleBreakpoint("main.asm", 5) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the breakpoint", 0)
	r.wantStop("breakpoint", st, "main.asm", 5, debugger.ReasonBreakpoint)
	if st.Result == nil || st.Result.Profile != "debug" {
		t.Fatalf("not a debug build: %+v", st.Result)
	}
	if bp, _ := r.ctl.Breakpoints.Get("main.asm", 5); !bp.Resolved || bp.Err != "" {
		t.Fatalf("breakpoint %+v", bp)
	}
	d := r.ctl.Debug()

	// Everything the panels read works against the real monitor.
	snap := d.Fetch(context.Background(), Request{
		Want:    WantRegs | WantStack | WantDisasm | WantMemory | WantIO | WantScreen | WantVars | WantPoints,
		MemAddr: 0x080D, MemLen: 64, DisasmRows: 8,
	})
	if len(snap.Errs) != 0 {
		t.Fatalf("reading the panels failed: %v", snap.Errs)
	}
	if snap.Regs.PC != st.Debug.Stop.PC || len(snap.Disasm) == 0 || !snap.Disasm[0].Current || snap.Disasm[0].Text != "INX" {
		t.Fatalf("disassembly at PC: %+v (PC %#04x)", snap.Disasm, snap.Regs.PC)
	}
	if len(snap.Mem.Data) != 64 || snap.Mem.Data[0] != 0xA2 { // ldx #
		t.Fatalf("memory: % x", snap.Mem.Data)
	}
	if len(snap.IO) != 5 || snap.Screen == nil || len(snap.Syms) == 0 {
		t.Fatalf("io %d chips, screen %v, %d symbols", len(snap.IO), snap.Screen != nil, len(snap.Syms))
	}
	if snap.NoCharROM {
		t.Fatal("the character ROM could not be read from VICE")
	}
	// The picture shows the border colour the program has set by now.
	if b := snap.Screen.NRGBAAt(2, 2); b.A != 0xFF {
		t.Fatalf("border pixel %+v", b)
	}

	// Step over: the next line.
	gen := st.Debug.Gen
	d.StepOver()
	st = r.waitStop("step over", gen)
	r.wantStop("step over", st, "main.asm", 6, debugger.ReasonStep)

	// Continue: the loop comes round to the breakpoint again.
	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the breakpoint again", gen)
	r.wantStop("second hit", st, "main.asm", 5, debugger.ReasonBreakpoint)

	// The execution history comes from the text monitor VICE was started
	// with: the loop's last pass, newest first, with labels and source lines.
	snap = d.Fetch(context.Background(), Request{Want: WantHistory, HistoryLen: 16})
	if snap.HistoryNone || snap.Errs[WantHistory] != "" || len(snap.History) != 16 {
		t.Fatalf("history: none=%v err=%q rows=%d", snap.HistoryNone, snap.Errs[WantHistory], len(snap.History))
	}
	for i, want := range []struct {
		text string
		line int
	}{{"JMP loop", 7}, {"STX $d020", 6}, {"INX", 5}, {"LDX #$00", 4}} {
		h := snap.History[i]
		if h.Text != want.text || !h.HasLine || h.File != "main.asm" || h.Line != want.line {
			t.Fatalf("history row %d: %+v, want %q at line %d", i, h, want.text, want.line)
		}
	}
	if snap.History[2].Label != "loop" {
		t.Fatalf("the label of the loop: %+v", snap.History[2])
	}

	// A register and a memory edit take effect.
	d.SetRegister("X", 0x42)
	deadline := time.Now().Add(10 * time.Second)
	for {
		snap = d.Fetch(context.Background(), Request{Want: WantRegs})
		if snap.Regs.X == 0x42 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("X is %#02x after SetRegister", snap.Regs.X)
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.WriteMemory(0x0400, []byte{1, 2, 3})
	deadline = time.Now().Add(10 * time.Second)
	for {
		snap = d.Fetch(context.Background(), Request{Want: WantMemory, MemAddr: 0x0400, MemLen: 3})
		if len(snap.Mem.Data) == 3 && snap.Mem.Data[2] == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("memory is % x after WriteMemory", snap.Mem.Data)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
	for r.ctl.Status().Debug.Active {
		if time.Now().After(deadline.Add(20 * time.Second)) {
			t.Fatal("the session did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRealDebugBasic(t *testing.T) {
	r := newRealDebug(t, map[string]string{"a.bas": "10 a=1\n20 a=a+1\n30 goto 20\n"},
		"[[targets]]\nsources = [\"a.bas\"]\n")
	r.ctl.ToggleBreakpoint("a.bas", 2)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the BASIC breakpoint", 0)
	r.wantStop("breakpoint", st, "a.bas", 2, debugger.ReasonBreakpoint)
	if !st.Debug.Basic {
		t.Fatal("not marked as a BASIC program")
	}
	d := r.ctl.Debug()

	snap := d.Fetch(context.Background(), Request{Want: WantRegs | WantVars})
	if len(snap.Errs) != 0 || snap.Vars == nil {
		t.Fatalf("variables: %v %+v", snap.Errs, snap.Vars)
	}
	found := false
	for _, v := range snap.Vars.Vars {
		if v.Name == "A" && v.Value.Float == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("A=1 not among the variables: %+v", snap.Vars.Vars)
	}

	// Step goes by BASIC line.
	gen := st.Debug.Gen
	d.StepOver()
	st = r.waitStop("BASIC step", gen)
	r.wantStop("step", st, "a.bas", 3, debugger.ReasonBasicLine)

	// Continue: the loop goes back to line 2 and the breakpoint.
	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the breakpoint again", gen)
	r.wantStop("second hit", st, "a.bas", 2, debugger.ReasonBreakpoint)
	snap = d.Fetch(context.Background(), Request{Want: WantVars})
	for _, v := range snap.Vars.Vars {
		if v.Name == "A" && v.Value.Float != 2 {
			t.Fatalf("A=%v on the second pass, want 2", v.Value.Float)
		}
	}
}

// cycleSource switches the display off (no badline steals cycles) and masks
// interrupts, waits a few frames, and then runs a loop of known length and a
// routine of known length (see the tests below).
const cycleSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   sei
        lda #$0b
        sta $d011
        ldy #0
wait    ldx #0
w2      dex
        bne w2
        dey
        bne wait
begin   ldx #10
l       dex
        bne l
call    jsr sub
        jmp call
sub     ldx #5
s2      dex
        bne s2
        rts
`

func sourceLine(t *testing.T, src, prefix string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.HasPrefix(l, prefix) {
			return i + 1
		}
	}
	t.Fatalf("no line starting with %q", prefix)
	return 0
}

// TestRealDebugCycles checks the stopwatch end to end through the controller:
// the cycles between two breakpoints of a loop of known length (LDX #10;
// DEX; BNE: 2 + 10*5 - 1 = 51), the reset, and the one-click measurement of
// a routine (LDX #5; DEX; BNE; RTS: 2 + 5*5 - 1 + 6 = 32).
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealDebugCycles -v
func TestRealDebugCycles(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": cycleSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	begin, call := sourceLine(t, cycleSource, "begin"), sourceLine(t, cycleSource, "call")
	r.ctl.ToggleBreakpoint("main.asm", begin)
	r.ctl.ToggleBreakpoint("main.asm", call)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the first breakpoint", 0)
	r.wantStop("begin", st, "main.asm", begin, debugger.ReasonBreakpoint)
	if !st.Debug.Stop.HasCycles {
		t.Fatalf("no cycle count at the first stop: %+v", st.Debug.Stop)
	}
	d := r.ctl.Debug()
	gen := st.Debug.Gen
	d.Continue()
	st = r.waitStop("the second breakpoint", gen)
	r.wantStop("call", st, "main.asm", call, debugger.ReasonBreakpoint)
	cost, ok := st.Debug.StopCost()
	t.Logf("begin to call: %+v", cost)
	if !ok || cost.Cycles != 51 || cost.Lines < 0.8 || cost.Lines > 0.82 {
		t.Fatalf("the loop took %+v, want 51 cycles", cost)
	}

	// Measure the routine from its label.
	tg, ok := TargetNamed(d.Info(), "sub")
	if !ok {
		t.Fatal("no symbol sub")
	}
	t.Logf("target %+v", tg)
	d.SetMeasureCalls(3)
	d.Measure(tg)
	deadline := time.Now().Add(60 * time.Second)
	for !r.ctl.Status().Debug.Measure.Done {
		if time.Now().After(deadline) {
			t.Fatalf("no result: %+v", r.ctl.Status().Debug.Measure)
		}
		time.Sleep(10 * time.Millisecond)
	}
	m := r.ctl.Status().Debug.Measure
	t.Logf("measure: %+v", m)
	if m.Err != "" || len(m.Result.Samples) != 3 || m.Result.Min != 32 || m.Result.Max != 32 {
		t.Fatalf("%+v", m)
	}
	if !d.Status().Stopped() {
		t.Fatalf("state %v after the measurement", d.Status().State)
	}
}
