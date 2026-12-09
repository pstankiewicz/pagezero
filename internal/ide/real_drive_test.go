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
	"pagezero/internal/vice/binmon"
)

// TestRealDriveDebug debugs drive code end to end, with a real x64sc and
// true drive emulation:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealDriveDebug -v
//
// The C64 program uploads src/drive.asm (assembled at the drive's $0500
// with !pseudopc) with M-W, starts it with M-E and waits for the drive's
// answer on the command channel. The test stops on a line of the drive
// code, steps it, reads the drive's memory, removes the breakpoint, lets
// the drive run on and sees the C64 side finish.

const (
	realDriveMain = `        * = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
        * = $080d
start   lda #0
        sta $c000
        jsr $ffbd       ; SETNAM: no name
        lda #15
        ldx #8
        ldy #15
        jsr $ffba       ; SETLFS 15,8,15
        jsr $ffc0       ; OPEN
        ldx #15
        jsr $ffc9       ; CHKOUT
        ldy #0
mw      lda mwcmd,y
        jsr $ffd2
        iny
        cpy #mwlen
        bne mw
        jsr $ffcc       ; CLRCHN: the drive takes the M-W
        ldx #15
        jsr $ffc9
        ldy #0
me      lda mecmd,y
        jsr $ffd2
        iny
        cpy #5
        bne me
        jsr $ffcc       ; the drive runs the code
        ldx #15
        jsr $ffc6       ; CHKIN: the status comes once the code returned
rd      jsr $ffcf
        cmp #13
        bne rd
        jsr $ffcc
        lda #15
        jsr $ffc3       ; CLOSE
        lda #$42
        sta $c000
done    jmp done
mwcmd   !text "M-W"
        !byte $00,$05,drvend-drvstart
drvstart
!pseudopc $0500 {
!source "drive.asm"
}
drvend
mwlen = drvend - mwcmd
mecmd   !text "M-E"
        !byte $00,$05
`
	realDriveCode = `        lda #0
        sta $0300
        tax
dloop   inc $0300
        inx
        cpx #$10
        bne dloop
        rts
`
)

func TestRealDriveDebug(t *testing.T) {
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
	for name, body := range map[string]string{
		project.FileName: "[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n\n[debug]\ndrive_code = [\"src/drive.asm\"]\n",
		"src/main.asm":   realDriveMain,
		"src/drive.asm":  realDriveCode,
	} {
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
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		cfg.ExtraArgs = append(cfg.ExtraArgs, "-drive8truedrive", "-drive8type", "1541")
		return vice.Launch(ctx, cfg, prog)
	}
	ctl := NewController(deps, nil)
	t.Cleanup(ctl.Shutdown)
	r := &realDebug{t: t, ctl: ctl, prj: prj}

	lineOf := func(src, prefix string) int {
		for i, l := range strings.Split(src, "\n") {
			if strings.HasPrefix(l, prefix) {
				return i + 1
			}
		}
		t.Fatalf("no line %q", prefix)
		return 0
	}
	inxLine := lineOf(realDriveCode, "        inx")
	doneLine := lineOf(realDriveMain, "done")

	ctl.Breakpoints.SetProject(prj)
	if !ctl.ToggleBreakpoint("src/drive.asm", inxLine) || !ctl.ToggleBreakpoint("src/main.asm", doneLine) {
		t.Fatal("breakpoints not set")
	}
	if bp, _ := ctl.Breakpoints.Get("src/drive.asm", inxLine); bp.Unit != 8 {
		t.Fatalf("the drive line's breakpoint is for unit %d", bp.Unit)
	}
	if err := ctl.Start(Job{Project: prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}

	// 1. The drive stops on the line, after the first INC $0300.
	st := r.waitStop("the drive breakpoint", 0)
	s := st.Debug.Stop
	if !s.HasDrive || s.Space != binmon.MemDrive8 || s.File != "src/drive.asm" || s.Line != inxLine || s.Drive.PC < 0x0500 || s.Drive.PC > 0x0510 {
		t.Fatalf("drive stop %+v", s)
	}
	d := ctl.Debug()
	if d.TargetUnit() != 8 {
		t.Fatalf("target %d", d.TargetUnit())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	snap := d.Fetch(ctx, Request{Want: WantRegs | WantMemory | WantDisasm, MemAddr: 0x0300, MemLen: 1, DisasmRows: 4})
	if snap.DriveUnit != 8 || snap.Regs.X != 0 || len(snap.Mem.Data) != 1 || snap.Mem.Data[0] != 1 {
		t.Fatalf("drive snapshot regs %+v mem % x errs %v", snap.Regs, snap.Mem.Data, snap.Errs)
	}
	if len(snap.Disasm) == 0 || !snap.Disasm[0].Current || snap.Disasm[0].Line != inxLine {
		t.Fatalf("drive disassembly %+v", snap.Disasm)
	}

	// 2. One step of the drive: X is 1, the next line.
	gen := st.Debug.Gen
	d.StepInto()
	st = r.waitStop("the drive step", gen)
	s = st.Debug.Stop
	if !s.HasDrive || s.Line != inxLine+1 || s.Drive.X != 1 || s.Reason != debugger.ReasonStep {
		t.Fatalf("after the step %+v", s)
	}

	// 3. Off with the breakpoint; the drive runs to its RTS, the C64 reads
	// the status and stops at done with its marker set.
	if ctl.ToggleBreakpoint("src/drive.asm", inxLine) {
		t.Fatal("breakpoint not removed")
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(d.sess.Points()) != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond) // the removal reaches VICE
	}
	gen = st.Debug.Gen
	d.Continue()
	st = r.waitStop("the C64 side", gen)
	r.wantStop("done", st, "src/main.asm", doneLine, debugger.ReasonBreakpoint)
	if st.Debug.Stop.HasDrive || d.TargetUnit() != 0 {
		t.Fatalf("the computer's stop shows the drive: %+v", st.Debug.Stop)
	}
	snap = d.Fetch(ctx, Request{Want: WantRegs | WantMemory, MemAddr: 0xC000, MemLen: 1})
	if snap.DriveUnit != 0 || len(snap.Mem.Data) != 1 || snap.Mem.Data[0] != 0x42 {
		t.Fatalf("C64 marker % x errs %v", snap.Mem.Data, snap.Errs)
	}
}
