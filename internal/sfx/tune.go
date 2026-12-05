package sfx

import (
	"errors"
	"fmt"

	"pagezero/internal/zpasm"
)

// tuneLoad is where the generated tune is loaded: init is at the load
// address and play three bytes after it.
const tuneLoad = 0x1000

// Tune builds a PSID file that plays one effect of the bank: init starts the
// effect and play runs the exported player once per frame. It is the exported
// assembler player itself, assembled with the built-in assembler, so what is
// played is what the export writes. The effect is over after its length in
// frames; the caller stops the player then.
func Tune(b *Bank, index int, clock int) ([]byte, error) {
	if b == nil || index < 0 || index >= len(b.Effects) {
		return nil, ErrNoEffects
	}
	player, err := Export(b, Options{Target: TargetACME, Clock: clock})
	if err != nil {
		return nil, err
	}
	src := fmt.Sprintf("* = $%04X\n        jmp au_init\n        jmp au_play\nau_init\n        jsr sfx_init\n        ldx #%d\n        jsr sfx_play\n        rts\nau_play\n        jmp sfx_tick\n", tuneLoad, index) + player
	res := zpasm.Assemble(zpasm.Options{
		Dialect: zpasm.ACME, Entry: "sfx.asm",
		Files: zpasm.MapSource{"sfx.asm": src},
	})
	if !res.OK() {
		for _, d := range res.Diagnostics {
			if d.Severity == zpasm.SevError {
				return nil, errors.New("sfx: " + d.String())
			}
		}
	}
	img := res.Image()
	if res.Start != tuneLoad || len(img) == 0 {
		return nil, errors.New("sfx: the player did not assemble at the expected address")
	}
	return psidFrom(tuneLoad, img, b.Effects[index].Name, clock), nil
}

// psidFrom wraps an image loaded at load, with init at load and play three
// bytes after it, in a PSID header.
func psidFrom(load int, img []byte, name string, clock int) []byte {
	hdr := make([]byte, 0x7C)
	copy(hdr, "PSID")
	put16 := func(o int, v int) { hdr[o], hdr[o+1] = byte(v>>8), byte(v) }
	put16(4, 2)
	put16(6, 0x7C)
	put16(8, load)
	put16(10, load)
	put16(12, load+3)
	put16(14, 1)
	put16(16, 1)
	copy(hdr[0x16:0x36], name)
	copy(hdr[0x36:0x56], "PageZero")
	clk := 1 // PAL
	if clock == ClockNTSC {
		clk = 2
	}
	put16(0x76, clk<<2)
	return append(hdr, img...)
}

// Frames is the number of frames an effect plays.
func Frames(e Effect) int { return min(max(e.Length, 1), MaxFrames) }
