package cart

import (
	"fmt"
	"sort"
)

// Kind is a cartridge type a project can ask for.
type Kind string

// The kinds, as written in pagezero.toml.
const (
	Kind8K        Kind = "8k"
	Kind16K       Kind = "16k"
	KindUltimax   Kind = "ultimax"
	KindMagicDesk Kind = "magic-desk"
	KindEasyFlash Kind = "easyflash"
	KindOcean     Kind = "ocean"
	KindDinamic   Kind = "dinamic"
	KindFunplay   Kind = "funplay"
	KindGMod2     Kind = "gmod2"
)

// Kinds lists every kind.
func Kinds() []Kind {
	return []Kind{Kind8K, Kind16K, KindUltimax, KindMagicDesk, KindEasyFlash, KindOcean, KindDinamic, KindFunplay, KindGMod2}
}

// ParseKind finds a kind by its name.
func ParseKind(s string) (Kind, bool) {
	for _, k := range Kinds() {
		if string(k) == s {
			return k, true
		}
	}
	return "", false
}

// Chip names an input can ask for: the ROML chip ($8000) or the ROMH chip
// ($A000, $E000 in Ultimax).
const (
	ChipROML = "roml"
	ChipROMH = "romh"
)

// window is a stretch of the CPU's address space that one 8K chip appears in.
type window struct {
	name  string
	base  int // where the chip is mapped
	alias int // a second address the same chip also appears at; 0 for none
}

const winSize = BankSize

// layout describes the memory of a kind.
type layout struct {
	hw        Hardware
	exrom     byte
	game      byte
	maxBank   int // highest bank number + 1
	wins      []window
	spanROMLH bool // an input may run from the end of ROML into ROMH (contiguous 16K)
	chipType  ChipType
}

func layoutOf(k Kind) (layout, bool) {
	roml := window{name: ChipROML, base: 0x8000}
	switch k {
	case Kind8K:
		return layout{hw: Generic, exrom: 0, game: 1, maxBank: 1, wins: []window{roml}}, true
	case Kind16K:
		return layout{hw: Generic, exrom: 0, game: 0, maxBank: 1, spanROMLH: true,
			wins: []window{roml, {name: ChipROMH, base: 0xA000}}}, true
	case KindUltimax:
		return layout{hw: Generic, exrom: 1, game: 0, maxBank: 1,
			wins: []window{roml, {name: ChipROMH, base: 0xE000}}}, true
	case KindMagicDesk:
		return layout{hw: MagicDesk, exrom: 0, game: 1, maxBank: MaxBanks, wins: []window{roml}}, true
	case KindOcean:
		roml.alias = 0xA000
		return layout{hw: Ocean, exrom: 0, game: 0, maxBank: MaxBanks, wins: []window{roml}}, true
	case KindDinamic:
		return layout{hw: Dinamic, exrom: 0, game: 1, maxBank: 16, wins: []window{roml}}, true
	case KindFunplay:
		return layout{hw: Funplay, exrom: 0, game: 1, maxBank: 16, wins: []window{roml}}, true
	case KindGMod2:
		return layout{hw: GMod2, exrom: 0, game: 1, maxBank: 64, chipType: Flash, wins: []window{roml}}, true
	case KindEasyFlash:
		return layout{hw: EasyFlash, exrom: 1, game: 0, maxBank: MaxBanks, spanROMLH: true, chipType: Flash,
			wins: []window{roml, {name: ChipROMH, base: 0xA000, alias: 0xE000}}}, true
	}
	return layout{}, false
}

// Placement is what one input occupies: the bank, the CPU addresses [Start,
// End) it was placed at and a name for the memory map.
type Placement struct {
	Bank       int
	Chip       string // "roml" or "romh"; the chip it starts in
	Start, End int
	Name       string
}

// Builder puts the bytes of a cartridge in place. Everything not covered by
// an input is filled with $FF, as in an erased flash chip.
type Builder struct {
	kind   Kind
	lay    layout
	name   string
	chips  map[chipKey]*chipBuf
	places []Placement
}

type chipKey struct {
	bank int
	win  int
}

type chipBuf struct {
	data []byte
	used []bool
}

// NewBuilder starts a cartridge of the kind with a name of up to 32 ASCII
// characters.
func NewBuilder(kind Kind, name string) (*Builder, error) {
	lay, ok := layoutOf(kind)
	if !ok {
		return nil, fail(CodeUnknownTyp, "%q", string(kind))
	}
	if len(name) > MaxNameLen {
		return nil, fail(CodeName, "longer than %d characters", MaxNameLen)
	}
	for i := 0; i < len(name); i++ {
		if b := name[i]; b < 0x20 || b > 0x7E {
			return nil, fail(CodeName, "only printable ASCII is allowed")
		}
	}
	return &Builder{kind: kind, lay: lay, name: name, chips: map[chipKey]*chipBuf{}}, nil
}

// Kind returns the kind of the cartridge.
func (b *Builder) Kind() Kind { return b.kind }

// Placements returns what was placed, in the order of Place.
func (b *Builder) Placements() []Placement { return append([]Placement(nil), b.places...) }

// Window returns the first CPU address and the length of the memory a chip of
// the kind has in a bank: ok is false for a chip the kind does not have.
func Window(kind Kind, chip string) (start, size int, ok bool) {
	lay, found := layoutOf(kind)
	if !found {
		return 0, 0, false
	}
	for _, w := range lay.wins {
		if w.name == chip {
			return w.base, winSize, true
		}
	}
	return 0, 0, false
}

// Capacity returns how many bytes one input may hold when it starts at the
// start of the chip of the kind: 8K, or 16K where ROML runs on into ROMH
// (a 16K cartridge, EasyFlash) and chip is "roml" or empty. 0 for a chip the
// kind does not have.
func Capacity(kind Kind, chip string) int {
	lay, ok := layoutOf(kind)
	if !ok {
		return 0
	}
	if chip == "" {
		chip = ChipROML
	}
	if _, _, has := Window(kind, chip); !has {
		return 0
	}
	if lay.spanROMLH && chip == ChipROML {
		return 2 * winSize
	}
	return winSize
}

// MaxBank returns the highest bank number of the kind.
func MaxBank(kind Kind) int {
	lay, ok := layoutOf(kind)
	if !ok {
		return 0
	}
	return lay.maxBank - 1
}

// Place puts data at the CPU address addr of a bank. chip may be empty (the
// address decides) or name the chip the data must lie in. The data has to
// fit the memory of the cartridge at that address; a 16K cartridge and an
// EasyFlash bank take data that runs from ROML into ROMH. Two inputs must not
// share a byte of the same bank. Nothing is changed when Place fails.
func (b *Builder) Place(bank int, chip string, addr int, data []byte, name string) error {
	if bank < 0 || bank >= b.lay.maxBank {
		return fail(CodeBank, "%d (0 to %d)", bank, b.lay.maxBank-1)
	}
	if len(data) == 0 {
		return nil
	}
	first, off := b.find(addr)
	if first < 0 {
		return fail(CodeOutside, "$%04X", addr)
	}
	if chip != "" && b.lay.wins[first].name != chip {
		return fail(CodeOutside, "$%04X is not in %s", addr, chip)
	}
	type piece struct{ win, off, n int }
	var pieces []piece
	n := min(winSize-off, len(data))
	pieces = append(pieces, piece{first, off, n})
	if rest := len(data) - n; rest > 0 {
		// Only the end of ROML runs on into ROMH, and only in a cartridge
		// where the two are one contiguous 16K.
		l := b.lay
		if !l.spanROMLH || first != 0 || len(l.wins) < 2 || l.wins[1].base != l.wins[0].base+winSize ||
			off+n != winSize || rest > winSize || addr < l.wins[0].base || addr >= l.wins[0].base+winSize {
			return fail(CodeOutside, "$%04X, %d bytes", addr, len(data))
		}
		pieces = append(pieces, piece{1, 0, rest})
	}
	at := addr
	for _, p := range pieces {
		if c := b.chips[chipKey{bank, p.win}]; c != nil {
			for i := 0; i < p.n; i++ {
				if c.used[p.off+i] {
					return fail(CodeOverlap, "bank %d, $%04X", bank, at+i)
				}
			}
		}
		at += p.n
	}
	pos := 0
	for _, p := range pieces {
		buf := b.buf(bank, p.win)
		for i := 0; i < p.n; i++ {
			buf.used[p.off+i] = true
		}
		copy(buf.data[p.off:], data[pos:pos+p.n])
		pos += p.n
	}
	b.places = append(b.places, Placement{Bank: bank, Chip: b.lay.wins[first].name, Start: addr, End: addr + len(data), Name: name})
	return nil
}

// PlaceSpread cuts data into pieces of one chip (8K) and puts them at the
// start of the chip (chip empty means ROML) of consecutive banks, from bank
// on, one bank after the other; the last piece may be shorter. It fails when
// the data runs past the last bank of the kind or a piece overlaps another
// input. Nothing is changed when it fails. Every piece is one placement.
func (b *Builder) PlaceSpread(bank int, chip string, data []byte, name string) error {
	if chip == "" {
		chip = ChipROML
	}
	win := -1
	for i, w := range b.lay.wins {
		if w.name == chip {
			win = i
		}
	}
	if win < 0 {
		return fail(CodeOutside, "%s is not a chip of this cartridge", chip)
	}
	if bank < 0 || bank >= b.lay.maxBank {
		return fail(CodeBank, "%d (0 to %d)", bank, b.lay.maxBank-1)
	}
	n := (len(data) + winSize - 1) / winSize
	if last := bank + n - 1; n > 0 && last >= b.lay.maxBank {
		return fail(CodeBank, "%d (0 to %d): %d bytes from bank %d need banks up to %d", last, b.lay.maxBank-1, len(data), bank, last)
	}
	base := b.lay.wins[win].base
	for i := 0; i < n; i++ {
		c := b.chips[chipKey{bank + i, win}]
		if c == nil {
			continue
		}
		for j := 0; j < min(winSize, len(data)-i*winSize); j++ {
			if c.used[j] {
				return fail(CodeOverlap, "bank %d, $%04X", bank+i, base+j)
			}
		}
	}
	for i := 0; i < n; i++ {
		piece := data[i*winSize : min(len(data), (i+1)*winSize)]
		if err := b.Place(bank+i, chip, base, piece, name); err != nil {
			return err // not reached: every piece was checked
		}
	}
	return nil
}

// find returns the window an address lies in and its offset in the chip.
func (b *Builder) find(addr int) (win, off int) {
	for i, w := range b.lay.wins {
		if addr >= w.base && addr < w.base+winSize {
			return i, addr - w.base
		}
		if w.alias != 0 && addr >= w.alias && addr < w.alias+winSize {
			return i, addr - w.alias
		}
	}
	return -1, 0
}

func (b *Builder) buf(bank, win int) *chipBuf {
	k := chipKey{bank, win}
	if c := b.chips[k]; c != nil {
		return c
	}
	c := &chipBuf{data: make([]byte, winSize), used: make([]bool, winSize)}
	for i := range c.data {
		c.data[i] = Fill
	}
	b.chips[k] = c
	return c
}

// Cartridge assembles the chips of everything placed. It is the cartridge
// cartconv would write for the same bytes.
func (b *Builder) Cartridge() (*Cartridge, error) {
	if len(b.chips) == 0 {
		return nil, &Error{Code: CodeNoChips}
	}
	c := &Cartridge{Hardware: b.lay.hw, Exrom: b.lay.exrom, Game: b.lay.game, Name: b.name}
	ctype := b.lay.chipType
	maxBank := 0
	for k := range b.chips {
		maxBank = max(maxBank, k.bank)
	}
	switch b.kind {
	case Kind8K:
		c.Chips = []Chip{{Type: ctype, Addr: 0x8000, Data: b.buf(0, 0).data}}
	case Kind16K:
		data := make([]byte, 0, 2*winSize)
		data = append(data, b.buf(0, 0).data...)
		data = append(data, b.buf(0, 1).data...)
		c.Chips = []Chip{{Type: ctype, Addr: 0x8000, Data: data}}
	case KindUltimax:
		if k := (chipKey{0, 0}); b.chips[k] != nil {
			c.Chips = append(c.Chips, Chip{Type: ctype, Addr: 0x8000, Data: b.chips[k].data})
		}
		if k := (chipKey{0, 1}); b.chips[k] != nil {
			c.Chips = append(c.Chips, Chip{Type: ctype, Addr: 0xE000, Data: b.chips[k].data})
		}
	case KindDinamic, KindFunplay, KindGMod2:
		// Every bank is written, whole: the image has a fixed size. A Fun Play
		// packet carries the value written to $DE00, not the position.
		for bank := 0; bank < b.lay.maxBank; bank++ {
			num := uint16(bank)
			if b.kind == KindFunplay {
				num = FunplayBank(bank)
			}
			c.Chips = append(c.Chips, Chip{Type: ctype, Bank: num, Addr: 0x8000, Data: b.buf(bank, 0).data})
		}
	case KindMagicDesk, KindOcean:
		n := 1
		for n < maxBank+1 {
			n *= 2
		}
		if b.kind == KindOcean {
			n = max(n, 16)
		}
		for bank := 0; bank < n; bank++ {
			addr := uint16(0x8000)
			if b.kind == KindOcean && n == 32 && bank >= 16 {
				addr = 0xA000
			}
			c.Chips = append(c.Chips, Chip{Type: ctype, Bank: uint16(bank), Addr: addr, Data: b.buf(bank, 0).data})
		}
		if b.kind == KindOcean && n == 64 {
			c.Game = 1
		}
	case KindEasyFlash:
		if b.chips[chipKey{0, 1}] == nil {
			return nil, &Error{Code: CodeNoBoot}
		}
		banks := make([]int, 0, maxBank+1)
		seen := map[int]bool{}
		for k := range b.chips {
			if !seen[k.bank] {
				seen[k.bank] = true
				banks = append(banks, k.bank)
			}
		}
		sort.Ints(banks)
		for _, bank := range banks {
			c.Chips = append(c.Chips,
				Chip{Type: ctype, Bank: uint16(bank), Addr: 0x8000, Data: b.buf(bank, 0).data},
				Chip{Type: ctype, Bank: uint16(bank), Addr: 0xA000, Data: b.buf(bank, 1).data})
		}
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("internal error: %w", err)
	}
	if err := c.Bootable(); err != nil {
		return nil, err
	}
	return c, nil
}

// The EasyFlash API (EAPI) is code the programmer calls to write the flash.
// It is 768 bytes, built to run at $C000, and sits in the ROMH chip of bank 0
// at $B800 (offset $1800; $F800 in Ultimax mode). The image starts with the
// signature "eapi", in ASCII or in PETSCII ($45 $41 $50 $49). PageZero never carries it: the project supplies the file.
const (
	EAPISize = 768
	EAPIAddr = 0xB800
)

// ParseEAPI checks an EAPI image and returns its 768 bytes. The file may be
// the raw image or a PRG of it (a 2-byte load address of $C000 or $B800
// first). Anything else is refused.
func ParseEAPI(data []byte) ([]byte, error) {
	if len(data) == EAPISize+2 {
		if la := int(data[0]) | int(data[1])<<8; la != 0xC000 && la != EAPIAddr {
			return nil, fail(CodeEAPI, "load address $%04X (expected $C000)", la)
		}
		data = data[2:]
	}
	if len(data) != EAPISize {
		return nil, fail(CodeEAPI, "%d bytes (768, or 770 with a load address)", len(data))
	}
	if sig := string(data[:4]); sig != "eapi" && sig != "EAPI" {
		// "eapi" is $65 $61 $70 $69; !pet "eapi" gives $45 $41 $50 $49.
		return nil, fail(CodeEAPI, "no \"eapi\" signature at the start")
	}
	return data, nil
}

// PlaceEAPI puts the EasyFlash API image (see ParseEAPI) at $B800 of bank 0,
// in the ROMH chip. It only exists in an EasyFlash cartridge; its bytes must
// not overlap other inputs.
func (b *Builder) PlaceEAPI(image []byte) error {
	if b.kind != KindEasyFlash {
		return fail(CodeEAPI, "only an EasyFlash cartridge has it")
	}
	data, err := ParseEAPI(image)
	if err != nil {
		return err
	}
	return b.Place(0, ChipROMH, EAPIAddr, data, "EAPI")
}
