package ide

import (
	"fmt"
	"testing"
	"time"
)

// Apply Changes to Running Program against a real VICE:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealApplyChanges -v
//
// The program sets the border colour from a constant in a loop and counts the
// loops in $C102; $C101 counts its starts. After the constant changes in the
// source and the change is applied, the border has the new colour, the start
// count is still 1 (no reset, no restart) and the loop count keeps moving.

const applySrc = `COLOR = %d
* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
        lda #0
        sta $c101
        sta $c102
        inc $c101
loop    lda #COLOR
        sta $d020
        sta $c100
        inc $c102
        jmp loop
`

func testApplyChanges(t *testing.T, debug bool) {
	r := newRealDebug(t, map[string]string{"main.asm": fmt.Sprintf(applySrc, 2)}, reloadProject)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true, Debug: debug}); err != nil {
		t.Fatal(err)
	}
	read := r.plainReader()
	if debug {
		read = r.debugReader()
	}
	r.waitMem("start", read, 0xC100, 2)
	r.waitMem("start count", read, 0xC101, 1)

	writeFile(t, r.prj.Root, "main.asm", fmt.Sprintf(applySrc, 5))
	seq := r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitKind("apply", KindReloaded, seq)
	if st.Reload.Bytes != 1 || st.Reload.Chunks != 1 || !st.Reload.Strict {
		t.Fatalf("apply %+v", st.Reload)
	}
	r.waitMem("new colour used", read, 0xC100, 5)
	deadline := time.Now().Add(10 * time.Second)
	for read(0xD020)&0x0F != 5 {
		if time.Now().After(deadline) {
			t.Fatalf("border is $%02X", read(0xD020))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := read(0xC101); got != 1 {
		t.Fatalf("the program was restarted (start count %d)", got)
	}
	// The program kept running: the loop count moves.
	a := read(0xC102)
	deadline = time.Now().Add(10 * time.Second)
	for read(0xC102) == a {
		if time.Now().After(deadline) {
			t.Fatal("the loop count does not move: the program stopped")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st := r.ctl.Status(); !st.Running || len(st.Diagnostics) == 0 || st.Diagnostics[len(st.Diagnostics)-1].Key != "hot_patch_applied" {
		t.Fatalf("status %+v", st)
	}

	// A bigger program is refused, nothing restarts: the old program runs on.
	writeFile(t, r.prj.Root, "main.asm", fmt.Sprintf(applySrc, 7)+"        nop\n")
	seq = r.ctl.Status().Seq
	if err := r.ctl.HotReload(ReloadOptions{Strict: true}); err != nil {
		t.Fatal(err)
	}
	st = r.waitKind("refused", KindReloadRefused, seq)
	if st.Reload.Reason != ReloadSize {
		t.Fatalf("refused %+v", st.Reload)
	}
	time.Sleep(100 * time.Millisecond)
	if got, start := read(0xC100), read(0xC101); got != 5 || start != 1 {
		t.Fatalf("after a refusal: colour %d, start count %d", got, start)
	}
}

func TestRealApplyChangesPlain(t *testing.T) { testApplyChanges(t, false) }
func TestRealApplyChangesDebug(t *testing.T) { testApplyChanges(t, true) }
