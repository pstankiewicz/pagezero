package ide

import (
	"context"
	"os/exec"
	"slices"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/vice"
)

// Extra SID chips in a real VICE: started with -sidextra 2 and the addresses
// of the second and third chip, a program writes different registers to each
// of three chips, and the SID registers view (WantSID, the data of the SID tab
// of the debug dock) reads every chip. PageZero itself does not add the
// -sidextra options (see docs/music.md); the test passes them through the
// launch hook.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealSIDChips -v
const sidChipsSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   lda #$10
        sta $d400
        lda #$01
        sta $d401
        lda #$20
        sta $d420
        lda #$02
        sta $d421
        lda #$30
        sta $d440
        lda #$03
        sta $d441
        lda #$41
        sta $d404
        sta $d424
        sta $d444
        lda #$0f
        sta $d418
        sta $d438
        sta $d458
        lda #$a1
        sta $d417
        lda #$b2
        sta $d437
        lda #$c4
        sta $d457
loop    jmp loop
`

// The extra chips given to VICE by hand, through the launch hook, to see that
// the SID registers view reads every chip.
func TestRealSIDChips(t *testing.T) {
	realSIDChips(t, map[string]string{"main.asm": sidChipsSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n",
		[]string{"-sidextra", "2", "-sid2address", "0xd420", "-sid3address", "0xd440"})
}

// The project gives them: sid_chips has the second chip and the tune's header
// the third, and PageZero starts VICE with -sidextra and the addresses by
// itself.
func TestRealSIDChipsFromTheProject(t *testing.T) {
	realSIDChips(t, map[string]string{"main.asm": sidChipsSource, "t.sid": string(psid4(0, 0x44))},
		"sid_chips = [0xD420]\n[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n\n[[music]]\nfile = \"t.sid\"\n", nil)
}

func realSIDChips(t *testing.T, files map[string]string, toml string, extra []string) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, files, toml)
	launch := r.ctl.deps.Launch
	r.ctl.deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
		cfg.ExtraArgs = append(cfg.ExtraArgs, extra...)
		return launch(ctx, cfg, prog)
	}
	// "loop jmp loop" is line 30 of the source.
	const loopLine = 30
	if !r.ctl.ToggleBreakpoint("main.asm", loopLine) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("the loop", 0)
	r.wantStop("loop", st, "main.asm", loopLine, debugger.ReasonBreakpoint)

	more, err := ProjectSIDChips(r.prj)
	if err != nil {
		t.Fatal(err)
	}
	chips := append([]uint16{0xD400}, more...)
	if extra != nil {
		chips = []uint16{0xD400, 0xD420, 0xD440}
	}
	slices.Sort(chips)
	snap := r.ctl.Debug().Fetch(context.Background(), Request{Want: WantSID, SIDChips: chips})
	if len(snap.Errs) != 0 {
		t.Fatalf("reading the SIDs failed: %v", snap.Errs)
	}
	if len(snap.SID) != 3 {
		t.Fatalf("%d chips read, want 3", len(snap.SID))
	}
	for n, c := range snap.SID {
		if c.Addr != chips[n] {
			t.Errorf("chip %d at $%04X, want $%04X", n, c.Addr, chips[n])
		}
		v := c.Voices[0]
		wantFreq := uint16(n+1)<<8 | uint16(n+1)<<4 // $0110, $0220, $0330
		if v.Freq != wantFreq || !v.Gate || v.Waveform != "pulse" {
			t.Errorf("chip %d voice 1: %+v, want frequency %d, pulse, gate", n, v, wantFreq)
		}
		if c.Filter.Volume != 15 {
			t.Errorf("chip %d volume %d", n, c.Filter.Volume)
		}
		if got, want := c.Regs[0x17], []byte{0xA1, 0xB2, 0xC4}[n]; got != want {
			t.Errorf("chip %d: $17 is %02X, want %02X", n, got, want)
		}
	}
}
