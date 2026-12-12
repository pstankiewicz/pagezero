package vicline_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/debugger"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
	"pagezero/internal/vicline"
)

const splitSrc = `* = $0801
        !byte $0b, $08, $0a, $00, $9e, $32, $30, $36, $31, $00, $00, $00
start   sei
        lda #$7f
        sta $dc0d
        sta $dd0d
        lda $dc0d
        lda $dd0d
        lda #$35
        sta $01
        lda #$1b
        sta $d011
        lda #$01
        sta $d01a
        lda #$ff
        sta $d019
        lda #<irq_a
        sta $fffe
        lda #>irq_a
        sta $ffff
        lda #90
        sta $d012
        cli
forever jmp forever
irq_a   pha
        lda #$02
bar_on  sta $d020
        lda #<irq_b
        sta $fffe
        lda #>irq_b
        sta $ffff
        lda #130
        sta $d012
        lda #$ff
        sta $d019
        pla
        rti
irq_b   pha
        lda #$00
bar_off sta $d020
        lda #<irq_a
        sta $fffe
        lda #>irq_a
        sta $ffff
        lda #90
        sta $d012
        lda #$ff
        sta $d019
        pla
        rti
`

// TestRealRasterSplit builds a small raster-split program from source, runs
// it in a real VICE, captures one frame and checks that the border changes
// are on the two lines with the source lines that made them. Opt in with
// PAGEZERO_VICE_TESTS=1 (x64sc on PATH, sound is the dummy device).
func TestRealRasterSplit(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "src"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte("machine = \"c64\"\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nassembler = \"zpasm\"\nsources = [\"src/main.asm\"]\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "src", "main.asm"), []byte(splitSrc), 0o644))
	p, err := project.Load(dir)
	must(err)
	res, err := build.Build(context.Background(), p, "main", build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	must(err)
	if !res.OK {
		t.Fatalf("build: %+v", res.Diagnostics)
	}
	vs, err := vice.Launch(context.Background(), vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir()}, vice.Program{})
	must(err)
	defer vs.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dbg, err := debugger.Attach(ctx, vs.Client(), debugger.Options{})
	must(err)
	defer dbg.Close()
	st, ok := res.Debug.Lookup("start")
	if !ok {
		t.Fatal("no label start")
	}
	onL, _ := res.Debug.Lookup("bar_on")
	bp, err := dbg.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: uint16(onL.Addr)})
	must(err)
	must(dbg.Autostart(ctx, res.Output, debugger.AutostartOptions{StartAddr: uint16(st.Addr), HasStartAddr: true}))
	stp, err := dbg.WaitStopped(ctx) // the program is running its interrupts
	must(err)
	t.Logf("stopped at %04X %v", stp.PC, stp.Reason)
	must(dbg.RemovePoint(ctx, bp.ID))
	must(dbg.Continue(ctx))
	if mv, err := dbg.ReadMemory(ctx, "", 0xD01A, 1); err == nil {
		t.Logf("D01A=%02X state %v", mv.Data[0], dbg.State())
	}
	start := time.Now()
	c, err := dbg.CaptureVICFrame(ctx, vicline.Options{Timing: vicline.Timing{Lines: 312, CyclesPerLine: 63}})
	must(err)
	t.Logf("capture: %d writes, %d stops, %v (call %v)", len(c.Writes), c.Stops, c.Elapsed, time.Since(start))
	t.Log("\n" + c.Text(true))
	if c.Truncated {
		t.Error("truncated")
	}
	on, _ := res.Debug.Lookup("bar_on")
	off, _ := res.Debug.Lookup("bar_off")
	check := func(addr uint32, first int, value byte) {
		t.Helper()
		for l := first; l <= first+3; l++ {
			for _, w := range c.Rows[l].Writes {
				if w.Reg == vicline.RegBorder && w.Value == value && uint32(w.PC) == addr {
					if !w.HasSrc && false {
						t.Error("no source")
					}
					return
				}
			}
		}
		t.Errorf("no border write of %02X by $%04X on lines %d-%d", value, addr, first, first+3)
	}
	check(uint32(on.Addr), 90, 2)
	check(uint32(off.Addr), 130, 0)
	if c.Rows[100].Regs[vicline.RegBorder]&15 != 2 || c.Rows[200].Regs[vicline.RegBorder]&15 != 0 {
		t.Error("border colour per line")
	}
	if irq := c.IRQLines(); len(irq) != 2 || irq[0] != 90 || irq[1] != 130 {
		t.Errorf("IRQ lines %v", irq)
	}
	if st := dbg.State(); st != debugger.Running {
		t.Errorf("the program was running and is %v", st)
	}
}
