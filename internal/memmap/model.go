// Package memmap is the model behind the visual memory map: the segments of
// a built project placed in the machine's address space, classified as code,
// data, graphics, music, screen or character set, with the collisions between
// them, the ROM that covers RAM under the current banking and the VIC bank.
//
// Everything that depends on the machine comes from machine.Profile. The
// model is computed on demand from a finished build (Build); nothing here
// runs by itself. Origins.go turns a drag of a segment into an edit of the
// source text.
package memmap

import (
	"fmt"
	"sort"

	"pagezero/internal/machine"
)

// Limits that bound the model whatever the input says.
const (
	MaxSegments   = 4096
	MaxCollisions = 256
)

// Kind classifies a segment.
type Kind uint8

// The kinds, in the order of the legend.
const (
	KindCode Kind = iota
	KindData
	KindGraphics
	KindMusic
	KindScreen
	KindCharset
	numKinds
)

// Kinds lists every kind in legend order.
func Kinds() []Kind {
	out := make([]Kind, numKinds)
	for i := range out {
		out[i] = Kind(i)
	}
	return out
}

// ID is the stable name of the kind ("code", "data", ...), also the suffix of
// its message ID.
func (k Kind) ID() string {
	switch k {
	case KindCode:
		return "code"
	case KindData:
		return "data"
	case KindGraphics:
		return "graphics"
	case KindMusic:
		return "music"
	case KindScreen:
		return "screen"
	case KindCharset:
		return "charset"
	}
	return "data"
}

// Segment is a stretch of the address space that belongs to the program.
type Segment struct {
	Name       string
	Kind       Kind
	Start, End uint32 // [Start, End); End can be $10000
	// File and Line say where it comes from in the source (project-relative,
	// slash separated); Line 0 means unknown. EndLine is the line of its
	// last byte in the same file, 0 when that is unknown or in another file.
	File          string
	Line, EndLine int
	// Tune is set for a tune of the project: Init and Play are its routines
	// (Play is 0 when it has none). The UI words them.
	Tune       bool
	Init, Play uint16

	// Collides is set when another segment covers some of its addresses.
	Collides bool
	// Cart is set for an input of a cartridge (ROM of the cartridge, not RAM).
	Cart bool
	// UnderROM lists the IDs of the ROM areas that are visible to the CPU
	// over this segment with the current banking (the program's bytes are in
	// RAM underneath).
	UnderROM []string
	// OutsideVIC is set for screen, character set and graphics segments that
	// the VIC cannot see in the current VIC bank.
	OutsideVIC bool
}

// Size returns the number of bytes.
func (s Segment) Size() uint32 { return s.End - s.Start }

// CartSegment is an input of a cartridge bank.
type CartSegment struct {
	Bank int
	Segment
}

// Collision is an address range covered by two segments.
type Collision struct {
	A, B       int // indexes into Map.Segments
	Start, End uint32
}

// ROMState is a ROM area under the current banking.
type ROMState struct {
	ID         string
	Start, End uint32
	Visible    bool
}

// VIC is the part of the address space the VIC sees.
type VIC struct {
	Bank       int
	Start, End uint32 // the bank
	// CharROM is set when the VIC sees the character ROM at [CharStart,
	// CharEnd) of this bank instead of RAM.
	CharROM            bool
	CharStart, CharEnd uint32
}

// Map is the memory map of one build.
type Map struct {
	Machine    string
	Port       byte
	Size       uint32
	Segments   []Segment // sorted by Start, then End
	Collisions []Collision
	ROMs       []ROMState
	Reserved   []machine.Region
	VIC        VIC
	// Truncated is set when a limit cut the segments or the collisions.
	Truncated bool
}

// Banking returns the state of every ROM area of the machine when the
// processor port holds port.
func Banking(p machine.Profile, port byte) []ROMState {
	m := p.Memory
	out := make([]ROMState, 0, len(m.ROMs))
	for _, r := range m.ROMs {
		out = append(out, ROMState{ID: r.ID, Start: r.Start, End: r.End, Visible: r.VisibleAt(port, m.PortMask)})
	}
	return out
}

// BankFromReg returns the VIC bank selected by the value of the bank
// register (the two low bits, inverted on the C64).
func BankFromReg(p machine.Profile, v byte) int {
	n := p.Memory.VICBanks
	if n <= 0 {
		return 0
	}
	return n - 1 - int(v)&(n-1)
}

// VICView returns the VIC's bank number bank of the machine.
func VICView(p machine.Profile, bank int) VIC {
	m := p.Memory
	if m.VICBanks <= 0 || m.VICBankSize == 0 {
		return VIC{Start: 0, End: m.Size}
	}
	bank = min(max(bank, 0), m.VICBanks-1)
	v := VIC{Bank: bank, Start: uint32(bank) * m.VICBankSize}
	v.End = v.Start + m.VICBankSize
	if m.VICCharEnd > m.VICCharStart && m.VICCharBanks>>uint(bank)&1 == 1 {
		v.CharROM = true
		v.CharStart, v.CharEnd = v.Start+m.VICCharStart, v.Start+m.VICCharEnd
	}
	return v
}

// ScreenAt and CharsetAt decode the VIC-II memory pointer register ($D018)
// in the VIC bank: the address of the text screen and of the character set.
func ScreenAt(p machine.Profile, bank int, d018 byte) uint32 {
	return VICView(p, bank).Start + uint32(d018>>4&15)*p.Memory.ScreenStep
}

// CharsetAt: see ScreenAt.
func CharsetAt(p machine.Profile, bank int, d018 byte) uint32 {
	return VICView(p, bank).Start + uint32(d018>>1&7)*p.Memory.CharsetStep
}

// finish sorts the segments, finds the collisions and applies the banking.
// segs must already be clamped to the address space.
func finish(p machine.Profile, segs []Segment, port byte, bank int) *Map {
	m := p.Memory
	mp := &Map{Machine: p.ID, Port: port, Size: m.Size, Reserved: m.Reserved}
	if len(segs) > MaxSegments {
		segs = segs[:MaxSegments]
		mp.Truncated = true
	}
	sort.SliceStable(segs, func(i, j int) bool {
		if segs[i].Start != segs[j].Start {
			return segs[i].Start < segs[j].Start
		}
		return segs[i].End < segs[j].End
	})
	mp.Segments = segs
	mp.ROMs = Banking(p, port)
	mp.VIC = VICView(p, bank)
	mp.Collisions, mp.Truncated = findCollisions(segs, mp.Truncated)
	for _, c := range mp.Collisions {
		segs[c.A].Collides = true
		segs[c.B].Collides = true
	}
	for i := range segs {
		s := &segs[i]
		for _, r := range mp.ROMs {
			if r.Visible && s.Start < r.End && r.Start < s.End {
				s.UnderROM = append(s.UnderROM, r.ID)
			}
		}
		switch s.Kind {
		case KindScreen, KindCharset, KindGraphics:
			if s.Start < mp.VIC.Start || s.End > mp.VIC.End {
				s.OutsideVIC = true
			}
		}
	}
	return mp
}

// findCollisions sweeps the sorted segments once. The active set only holds
// segments that reach past the current start, and the number of collisions
// is capped, so the work is bounded.
func findCollisions(segs []Segment, truncated bool) ([]Collision, bool) {
	var out []Collision
	var active []int
	for i, s := range segs {
		keep := active[:0]
		for _, j := range active {
			if segs[j].End > s.Start {
				keep = append(keep, j)
			}
		}
		active = keep
		for _, j := range active {
			if len(out) >= MaxCollisions {
				return out, true
			}
			lo, hi := max(segs[j].Start, s.Start), min(segs[j].End, s.End)
			if lo < hi {
				out = append(out, Collision{A: j, B: i, Start: lo, End: hi})
			}
		}
		if s.End > s.Start {
			active = append(active, i)
		}
	}
	return out, truncated
}

// Hex4 formats an address as $XXXX (five digits for $10000).
func Hex4(a uint32) string { return fmt.Sprintf("$%04X", a) }

// At returns the index of a segment that covers addr, or -1. When segments
// overlap, the one that starts last wins (it is drawn on top).
func (m *Map) At(addr uint32) int {
	i := sort.Search(len(m.Segments), func(i int) bool { return m.Segments[i].Start > addr })
	for k := i - 1; k >= 0 && k >= i-64; k-- {
		if m.Segments[k].End > addr {
			return k
		}
	}
	return -1
}

// MapFiles renames the files the segments name: f gives the new name of a
// file and whether it changed.
func (m *Map) MapFiles(f func(string) (string, bool)) {
	if m == nil {
		return
	}
	for i := range m.Segments {
		if n, ok := f(m.Segments[i].File); ok {
			m.Segments[i].File = n
		}
	}
}
