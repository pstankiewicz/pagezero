package sfx

import (
	"os"
	"os/exec"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/sid"
)

// The BASIC export is tokenized with the built-in tokenizer and run as an
// RSID BASIC tune on the real BASIC and KERNAL of the user's VICE (opt-in:
// PAGEZERO_VICE_TESTS=1). BASIC is slow, so a tick may take more than a
// frame: the writes are compared as one ordered list per effect, not frame
// by frame.
func TestBASICPlayerOnTheRealROMs(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") == "" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run with the ROMs of the local VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("VICE (x64sc) is not installed")
	}
	roms, err := sid.LoadROMs(exe)
	if err != nil {
		t.Skip("ROMs:", err)
	}
	b := &Bank{Effects: []Effect{blip(), boom()}}
	for idx, e := range b.Effects {
		src, err := Export(b, Options{Target: TargetBASIC, AutoPlay: idx})
		if err != nil {
			t.Fatal(err)
		}
		prg, _, diags := basic.Tokenize([]byte(src), basic.Options{})
		if prg == nil {
			t.Fatalf("%s: tokenizer: %v", e.Name, diags)
		}
		hdr := sidHeader(0x0801, prg[2:])
		tune, err := sid.Parse(hdr)
		if err != nil {
			t.Fatal(err)
		}
		rc := &recChip{}
		eng, err := sid.NewEngine(tune, sid.Config{ROMs: roms, NewChip: func(sid.Model) (sid.Chip, error) { return rc, nil }})
		if err != nil {
			t.Fatal(err)
		}
		if err := eng.Start(1); err != nil {
			eng.Close()
			t.Fatal(err)
		}
		base := len(rc.writes) // the KERNAL's boot writes come first
		var want []reg
		for _, f := range expectFrames(e, ClockPAL) {
			want = append(want, f...)
		}
		// Run until the effect's writes are all in, with a generous limit
		// (the DIM and the READ of the data take a few seconds of C64 time).
		for f := 0; f < 3000 && len(rc.writes)-base < len(want); f++ {
			if _, err := eng.RunFrame(); err != nil {
				t.Fatal(err)
			}
		}
		eng.Close()
		got := rc.writes[base:]
		if len(got) != len(want) {
			t.Fatalf("%s: %d writes, want %d", e.Name, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: write %d is %v, want %v", e.Name, i, got[i], want[i])
			}
		}
	}
}

// sidHeader makes an RSID BASIC file: the program loads at $0801 and BASIC
// runs it.
func sidHeader(load int, data []byte) []byte {
	hdr := make([]byte, 0x7C)
	copy(hdr, "RSID")
	put16 := func(o, v int) { hdr[o], hdr[o+1] = byte(v>>8), byte(v) }
	put16(4, 2)
	put16(6, 0x7C)
	put16(8, load)
	put16(10, load)
	put16(14, 1)
	put16(16, 1)
	put16(0x76, 2|1<<2) // BASIC, PAL
	return append(hdr, data...)
}
