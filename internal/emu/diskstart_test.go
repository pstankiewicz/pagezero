package emu

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/disk"
)

// writeD64 builds a synthetic D64 with the given PRG files, in order.
func writeD64(t testing.TB, dir string, files map[string][]byte, order ...string) string {
	t.Helper()
	w, err := disk.New(disk.Options{Name: "TEST", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range order {
		if err := w.Add(n, disk.PRG, files[n]); err != nil {
			t.Fatal(err)
		}
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "game.d64")
	if err := os.WriteFile(p, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// A disk image is mounted as drive 8 and its first PRG is what starts.
func TestBuiltinAutostartDiskImage(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	first := append([]byte{0x00, 0x10}, testProg...)
	files := map[string][]byte{"FIRST": first, "SECOND": {0x01, 0x08, 0x60}}
	p := writeD64(t, t.TempDir(), files, "FIRST", "SECOND")
	if err := d.Autostart(ctx, p, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	if d.State() != debugger.Running {
		t.Fatalf("state %v", d.State())
	}
	mounted := make(chan bool, 1)
	d.s.Do(func(m *c64emu.Machine) {
		img, _ := m.Drive().ImageBytes()
		mounted <- len(img) > 0 && m.Drive().Mounted()
	})
	if !<-mounted {
		t.Fatal("the image is not in drive 8")
	}
}

func TestBuiltinAutostartDiskImageErrors(t *testing.T) {
	_, d := debugSetup(t, DebugOptions{})
	ctx := ctxT(t)
	empty := writeD64(t, t.TempDir(), nil)
	if err := d.Autostart(ctx, empty, debugger.AutostartOptions{}); !errors.Is(err, disk.ErrNoProgram) {
		t.Errorf("empty disk: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.d64")
	if err := os.WriteFile(bad, []byte("not a disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Autostart(ctx, bad, debugger.AutostartOptions{}); err == nil {
		t.Error("a damaged image started")
	}
	if err := d.Autostart(ctx, filepath.Join(t.TempDir(), "x.t64"), debugger.AutostartOptions{}); !errors.Is(err, debugger.ErrUnsupported) {
		t.Errorf("tape: %v", err)
	}
}

// With the real KERNAL the first PRG of the image starts and the debugger
// stops at its start and then at a breakpoint inside it.
func TestRealDebugAutostartDiskImage(t *testing.T) {
	roms := realROMs(t)
	s, err := NewSession(Config{ROMs: roms}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d, err := Attach(ctxT(t), s, DebugOptions{Hold: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	waitStop(t, d, debugger.ReasonPause)
	ctx := ctxT(t)

	a := &asm{}
	a.op(0xA2, 0x00)
	loop := a.pc()
	a.op(0xE8)
	stx := a.pc()
	a.op(0x8E, 0x00, 0x20)
	a.jmp(loop)
	other := &asm{}
	other.op(0xA9, 0x01, 0x8D, 0x00, 0x30, 0x60)
	files := map[string][]byte{"LOOP": a.prg(), "OTHER": other.prg()}
	p := writeD64(t, t.TempDir(), files, "LOOP", "OTHER")
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: stx}); err != nil {
		t.Fatal(err)
	}
	opt := debugger.AutostartOptions{StartAddr: 0x080D, HasStartAddr: true, StopAtStart: true}
	if err := d.Autostart(ctx, p, opt); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonStart)
	if st.PC != 0x080D {
		t.Fatalf("start stop at $%04X", st.PC)
	}
	if err := d.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonBreakpoint)
	if st.PC != stx || st.Registers.X != 1 {
		t.Fatalf("stop at $%04X X=%d, want $%04X X=1", st.PC, st.Registers.X, stx)
	}
	if err := d.Stop(); err != nil {
		t.Fatal(err)
	}
}
