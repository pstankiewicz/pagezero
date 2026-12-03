// Package live turns the change sets of the graphics models into writes to
// the memory of a running emulator: where each part of an asset lives on the
// C64 decides the address of each patch.
package live

import (
	"pagezero/internal/gfx"
)

// Unset marks a part that has no address; its patches are not written.
const Unset = -1

// Default addresses of the parts that are not the asset's own data: colour
// RAM and the VIC-II registers are fixed by the hardware, screen RAM
// defaults to the power-on position.
const (
	ColourRAM  = 0xD800
	VICBorder  = 0xD020 // regs[0]; regs[1..4] are $D021-$D024
	ScreenRAM  = 0x0400
	maxAddress = 0x10000
)

// Map says where the parts of an asset live in C64 memory.
type Map struct {
	Data, Screen, Colour, Regs int
}

// NewMap returns a map with the given address for the asset's main part
// (its data, or for a text screen its screen RAM) and the fixed addresses for
// the others.
func NewMap(main int, hasData bool) Map {
	m := Map{Data: Unset, Screen: ScreenRAM, Colour: ColourRAM, Regs: VICBorder}
	if hasData {
		m.Data = main
	} else {
		m.Screen = main
	}
	return m
}

// Write is one write to emulator memory.
type Write struct {
	Addr uint16
	Data []byte
}

func (m Map) base(p gfx.Part) int {
	switch p {
	case gfx.PartData:
		return m.Data
	case gfx.PartScreen:
		return m.Screen
	case gfx.PartColour:
		return m.Colour
	case gfx.PartRegs:
		return m.Regs
	}
	return Unset
}

// Writes returns the memory writes for the patches. Patches of parts without
// an address, and parts that would run past the end of memory, are left out.
func (m Map) Writes(patches []gfx.Patch) []Write {
	var out []Write
	for _, p := range patches {
		b := m.base(p.Part)
		if b < 0 || len(p.Bytes) == 0 {
			continue
		}
		a := b + p.Addr
		if a < 0 || a+len(p.Bytes) > maxAddress {
			continue
		}
		out = append(out, Write{Addr: uint16(a), Data: append([]byte(nil), p.Bytes...)})
	}
	return out
}

// All returns the writes that put the whole asset into memory, for when live
// editing is switched on. parts returns the bytes of a part (nil when the
// asset has none).
func (m Map) All(parts func(gfx.Part) []byte) []Write {
	var ps []gfx.Patch
	for _, p := range []gfx.Part{gfx.PartData, gfx.PartScreen, gfx.PartColour, gfx.PartRegs} {
		if b := parts(p); len(b) > 0 {
			ps = append(ps, gfx.Patch{Part: p, Addr: 0, Bytes: b})
		}
	}
	return m.Writes(ps)
}
