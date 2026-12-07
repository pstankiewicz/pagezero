package ide

import (
	"context"

	"pagezero/internal/c64/io"
	"pagezero/internal/debugger"
)

// WantSID asks for the registers of the SID chips (Request.SIDChips). It is
// read from VICE's I/O area, where the monitor gives the value last written to
// each of the write-only registers (checked against VICE 3.10 in
// debugger/real_sid_test.go). A chip that VICE does not have at an address
// (it needs -sidextra and the address of the chip) gives what the I/O area
// holds there, which is not a SID.
const WantSID Want = 1 << 9

// MaxSIDChips bounds the chips read at a stop.
const MaxSIDChips = 4

// sidRegCount is the number of registers read of a chip: $D400 to $D418 and
// the four read-only ones.
const sidRegCount = 0x1D

// SIDRegs is one chip's registers at a stop, decoded as the I/O panel does
// ([io.DecodeVoice], [io.DecodeFilter]).
type SIDRegs struct {
	Addr   uint16
	Regs   [sidRegCount]byte
	Voices [3]io.Voice
	Filter io.Filter
	// Changed marks the registers that differ from the previous stop's read of
	// the same chip.
	Changed [sidRegCount]bool
}

// DecodeSID decodes the registers of a chip read at addr.
func DecodeSID(addr uint16, data []byte) SIDRegs {
	r := SIDRegs{Addr: addr}
	copy(r.Regs[:], data)
	for v := range r.Voices {
		r.Voices[v] = io.DecodeVoice(r.Regs[:], v)
	}
	r.Filter = io.DecodeFilter(r.Regs[:])
	return r
}

func (d *Debug) fetchSID(ctx context.Context, snap *Snapshot, chips []uint16) {
	if len(chips) == 0 {
		chips = []uint16{0xD400}
	}
	if len(chips) > MaxSIDChips {
		chips = chips[:MaxSIDChips]
	}
	for _, a := range chips {
		if a < 0xD400 || a > 0xDFE0 {
			continue
		}
		mv, err := d.sess.ReadMemory(ctx, debugger.BankIO, a, sidRegCount)
		if err != nil {
			snap.fail(WantSID, err)
			return
		}
		r := DecodeSID(a, mv.Data)
		for i := range r.Changed {
			r.Changed[i] = i < len(mv.Changed) && mv.Changed[i]
		}
		snap.SID = append(snap.SID, r)
	}
}
