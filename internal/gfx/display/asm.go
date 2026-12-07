// Package display builds runnable C64 programs ("displayers") that show a
// picture made in the graphics editors: hires and multicolour bitmaps, text
// screens in all three text modes, charsets, sprites and the FLI family.
//
// A displayer is a .prg: a BASIC SYS line, the display code assembled with
// the built-in assembler (zpasm), and the picture data at the addresses the
// VIC-II reads it from. No ROM data is ever included; a text screen is shown
// with the character set the caller gives.
//
// The FLI and NUFLI displayers are cycle exact for PAL machines (63 cycles
// per line, 312 lines). Their code is generated per picture: the 200 lines
// are unrolled, each with the $D018 value of its line (and in FLI the line
// background, in NUFLI the sprite colours that change) as immediates.
package display

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/zpasm"
)

// Load is where every displayer starts: the BASIC stub.
const Load = 0x0801

// SysAddr is the address the BASIC stub jumps to.
const SysAddr = 0x0810

// memory is the 64 KB the program is built in.
type memory struct {
	mem    [0x10000]byte
	lo, hi int // used range [lo, hi)
}

func newMemory() *memory { return &memory{lo: 0x10000} }

// put copies b to addr.
func (m *memory) put(addr int, b []byte) error {
	if addr < Load || addr+len(b) > 0x10000 {
		return fmt.Errorf("display: %d bytes at $%04X do not fit in memory", len(b), addr)
	}
	if len(b) == 0 {
		return nil
	}
	copy(m.mem[addr:], b)
	m.lo = min(m.lo, addr)
	m.hi = max(m.hi, addr+len(b))
	return nil
}

// prg is the memory from the first used byte as a .prg file.
func (m *memory) prg() []byte {
	out := make([]byte, 0, m.hi-m.lo+2)
	out = append(out, byte(m.lo), byte(m.lo>>8))
	return append(out, m.mem[m.lo:m.hi]...)
}

// bytes returns the memory in [lo, hi).
func (m *memory) bytes(lo, hi int) []byte { return m.mem[lo:hi] }

// assemble assembles ACME source and puts the result into memory. The
// source must start at Load.
func (m *memory) assemble(src string) (map[string]int, error) {
	res := zpasm.Assemble(zpasm.Options{
		Dialect: zpasm.ACME, Entry: "display.asm",
		Files: zpasm.MapSource{"display.asm": src},
	})
	if !res.OK() {
		var sb strings.Builder
		for _, d := range res.Diagnostics {
			if d.Severity == zpasm.SevError {
				fmt.Fprintf(&sb, "%s\n", d)
			}
		}
		return nil, errors.New("display: assembling the displayer failed: " + strings.TrimSpace(sb.String()))
	}
	if err := m.put(res.Start, res.Image()); err != nil {
		return nil, err
	}
	labels := map[string]int{}
	for _, l := range res.Labels {
		labels[l.Name] = int(l.Value)
	}
	return labels, nil
}

// basicStub is "10 SYS 2064" for SysAddr, as ACME source.
const basicStub = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$34,$00,$00,$00
* = $0810
`

// bank is the VIC-II bank value for $DD00 (bits 0-1, inverted address bits)
// of the bank that starts at addr.
func bankBits(addr int) int { return 3 - addr>>14 }
