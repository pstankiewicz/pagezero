package ide

import (
	"os/exec"
	"testing"
	"time"

	"pagezero/internal/gfx/source"
	"pagezero/internal/tools"
)

// TestRealMultiplexerRuns assembles the multiplexer skeleton, wraps it in a
// small main program that sorts every frame and counts, and runs it in a
// real VICE. The program must keep running (a BRK or JAM stops the counter)
// and the raster interrupt must hand sprite pointers out. Run with
// PAGEZERO_VICE_TESTS=1; skipped without VICE or ACME.
func TestRealMultiplexerRuns(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	mux, err := tools.MuxSkeleton(tools.MuxSpec{Dialect: source.ACME, Count: 12, Screen: 0x0400})
	if err != nil {
		t.Fatal(err)
	}
	// 12 sprites spread over the screen; the main loop waits for the frame
	// end (raster line $F8), sorts and counts at $C100.
	src := `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
        jsr mux_init
        ldx #0
fill    txa
        asl
        asl
        asl
        clc
        adc #60
        sta spr_y,x
        txa
        asl
        asl
        asl
        asl
        clc
        adc #30
        sta spr_x,x
        lda #0
        sta spr_xh,x
        lda #192
        sta spr_ptr,x
        inx
        cpx #12
        bne fill
        lda #0
        sta $c100
frame   lda $d012
        cmp #$f8
        bne frame
        jsr mux_sort
        inc $c100
wait    lda $d012
        cmp #$f8
        beq wait
        jmp frame
` + mux
	r := newRealDebug(t, map[string]string{"main.asm": src},
		"[[targets]]\nname = \"main\"\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true}); err != nil {
		t.Fatal(err)
	}
	read := r.plainReader()
	// The counter moves: the program booted and keeps running.
	deadline := time.Now().Add(40 * time.Second)
	var first byte
	for time.Now().Before(deadline) {
		if first = read(0xC100); first != 0 && first != 0xFE && first != 0xFF {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if first == 0 || first == 0xFE || first == 0xFF {
		t.Fatalf("the program never started: counter %#02x", first)
	}
	time.Sleep(2 * time.Second)
	later := read(0xC100)
	if later == first {
		t.Fatalf("the program stopped (BRK or JAM?): counter stays %#02x, status %+v", first, r.ctl.Status())
	}
	if st := r.ctl.Status(); st.Kind == KindError || st.Kind == KindCrashed {
		t.Fatalf("status %+v", st)
	}
	// The interrupt put the pointers of the first sprites in screen memory.
	if p := read(0x07F8); p != 192 {
		t.Fatalf("sprite pointer 0 is %d, want 192: the raster interrupt did not run", p)
	}
}
