package ide

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/debugger"
)

// TestRealWatchGfxMarks drives the new panels against a real VICE: watch
// expressions (registers, symbols, memory reads, formats), memory shown as
// graphics, and data marks in the disassembly.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealWatchGfxMarks -v
func TestRealWatchGfxMarks(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": acmeSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	for _, w := range []string{"X", "X + 1", "b($0801), hex", "w($0801)", "&loop, addr", "$0801, bytes 4", "p($0801)", "nosuch"} {
		if err := r.ctl.Watches.Add(w); err != nil {
			t.Fatal(err)
		}
	}
	r.ctl.ToggleBreakpoint("main.asm", 5)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.waitStop("the breakpoint", 0)
	d := r.ctl.Debug()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// A mark over the BASIC stub (bytes $0b $08 $0a $00 ...), as text and words.
	if err := r.ctl.DataMarks.Mark(0x0801, 0x0808, MarkWord); err != nil {
		t.Fatal(err)
	}
	snap := d.Fetch(ctx, Request{
		Want: WantWatch | WantDisasm | WantMemGfx, DisasmRows: 3, DisasmAt: true, DisasmFrom: 0x0801,
		Gfx: GfxRequest{Addr: 0x0801, Opts: memgfx.Options{Mode: memgfx.Chars, Cols: 2, Rows: 1, FG: 1}},
	})
	if len(snap.Watches) != 8 {
		t.Fatalf("watches %+v", snap.Watches)
	}
	byExpr := map[string]WatchRow{}
	for _, w := range snap.Watches {
		byExpr[w.Expr] = w
	}
	if v := byExpr["b($0801), hex"].Value; v != "$0B" {
		t.Errorf("b($0801) = %q", v)
	}
	if v := byExpr["w($0801)"].Value; !strings.HasPrefix(v, "$080B") {
		t.Errorf("w($0801) = %q", v)
	}
	if v := byExpr["$0801, bytes 4"].Value; v != "0B 08 0A 00" {
		t.Errorf("bytes = %q", v)
	}
	if v := byExpr["&loop, addr"].Value; !strings.HasPrefix(v, "$080F") || !strings.Contains(v, "loop") {
		t.Errorf("&loop = %q", v)
	}
	if v := byExpr["p($0801)"].Value; v == "" {
		t.Errorf("p: %+v", byExpr["p($0801)"])
	}
	if e := byExpr["nosuch"]; e.ErrKey != "watchx_unknown" {
		t.Errorf("nosuch: %+v", e)
	}
	if len(snap.Disasm) == 0 || snap.Disasm[0].Text != ".word $080b,$000a,$329e,$3630" {
		t.Errorf("marked disassembly: %+v", snap.Disasm)
	}
	if snap.Gfx == nil || snap.Gfx.Bounds().Dx() != 16 {
		t.Errorf("graphics: %v", snap.Gfx)
	}
	// X is the register at the stop; the next stop changes it and is marked.
	x0 := byExpr["X"].Value
	gen := r.ctl.Status().Debug.Gen
	d.Continue()
	r.waitStop("the second hit", gen)
	snap = d.Fetch(ctx, Request{Want: WantWatch})
	if got := snap.Watches[0]; got.Value == x0 || !got.Changed {
		t.Errorf("X did not change: %q -> %+v", x0, got)
	}
	_ = debugger.ReasonBreakpoint
	r.ctl.Stop()
}
