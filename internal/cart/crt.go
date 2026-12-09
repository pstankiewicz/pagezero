// Package cart writes and reads C64 cartridge images in the .crt format
// (the VICE CRT format, version 1.0) without cartconv.
//
// A .crt file is a 64-byte header (signature, hardware type, EXROM and GAME
// lines, name) followed by CHIP packets: a 16-byte packet header (type, bank,
// load address, size) and the chip's bytes. Hardware types handled here:
//
//   - Normal cartridges (type 0): 8K (EXROM 0, GAME 1) and 16K (EXROM 0,
//     GAME 0) at $8000, and Ultimax (EXROM 1, GAME 0) with 8K at $8000 and
//     or 8K at $E000 (the reader also takes the 4K at $F000 of cartconv);
//   - Magic Desk (19): 8K banks at $8000, any power of two up to 64 banks;
//   - Ocean type 1 (5): 16, 32 or 64 banks of 8K ($8000; banks 16 to 31 of a
//     32-bank cartridge at $A000, as cartconv writes them); GAME is 1 for
//     64 banks;
//   - Dinamic (17): 16 banks of 8K at $8000 (128K), 8K mode;
//   - Fun Play / Power Play (7): 16 banks of 8K at $8000 (128K), 8K mode; the
//     bank numbers of the packets are the values written to $DE00 (see
//     FunplayBank);
//   - GMod2 (60): 64 banks of 8K at $8000 (512K flash), 8K mode;
//   - EasyFlash (32): up to 64 banks, each with an 8K ROML chip at $8000 and
//     an 8K ROMH chip at $A000 ($E000 is accepted when reading), flash chips.
//
// The layout the writer produces is byte for byte what VICE's cartconv writes
// for the same data (tests compare them when cartconv is installed). The
// reader validates everything: it never trusts a length, caps the file and
// the number of chips, and refuses layouts the hardware type does not allow.
package cart

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
)

// Hardware is the CRT hardware type of the header.
type Hardware uint16

// The hardware types this package handles.
const (
	Generic   Hardware = 0
	Ocean     Hardware = 5
	Funplay   Hardware = 7
	Dinamic   Hardware = 17
	MagicDesk Hardware = 19
	EasyFlash Hardware = 32
	GMod2     Hardware = 60
)

// ChipType is the type field of a CHIP packet.
type ChipType uint16

// Chip types.
const (
	ROM   ChipType = 0
	Flash ChipType = 2
)

// Limits. The biggest cartridge is an EasyFlash of 64 banks of 16K.
const (
	HeaderSize  = 0x40
	chipHeader  = 0x10
	MaxChips    = 128
	MaxFileSize = HeaderSize + MaxChips*(chipHeader+0x2000)
	MaxNameLen  = 32
	MaxBanks    = 64
	// BankSize is the size of one 8K chip, the unit of every bank.
	BankSize = 0x2000
	// Fill is the byte of flash and EPROM that holds no data.
	Fill = 0xFF
)

const signature = "C64 CARTRIDGE   "

// Chip is one CHIP packet.
type Chip struct {
	Type ChipType
	Bank uint16
	Addr uint16
	Data []byte
}

// Cartridge is the content of a .crt file.
type Cartridge struct {
	Hardware Hardware
	Exrom    byte
	Game     byte
	Name     string
	Chips    []Chip
}

// Code identifies a problem; it is also the ID of its localized message.
type Code string

// The problems of this package.
const (
	CodeSignature  Code = "crt_bad_signature"
	CodeTruncated  Code = "crt_truncated"
	CodeTooBig     Code = "crt_too_big"
	CodeHeader     Code = "crt_bad_header"
	CodeName       Code = "crt_bad_name"
	CodeHardware   Code = "crt_bad_hardware"
	CodeMode       Code = "crt_bad_mode"
	CodeChip       Code = "crt_bad_chip"
	CodeSize       Code = "crt_bad_size"
	CodeAddress    Code = "crt_bad_address"
	CodeBank       Code = "crt_bad_bank"
	CodeDuplicate  Code = "crt_duplicate_chip"
	CodeMissing    Code = "crt_missing_bank"
	CodeNoChips    Code = "crt_no_chips"
	CodeTrailing   Code = "crt_trailing"
	CodeNoBoot     Code = "crt_no_boot"
	CodeOverlap    Code = "crt_overlap"
	CodeOutside    Code = "crt_outside"
	CodeBankCount  Code = "crt_bank_count"
	CodeUnknownTyp Code = "crt_unknown_type"
	CodeEAPI       Code = "crt_bad_eapi"
)

// Error is a problem with a cartridge. Arg is the one value of the message
// (a bank, an address, a size).
type Error struct {
	Code Code
	Arg  string
}

func (e *Error) Error() string {
	return "cartridge: " + english[e.Code] + argSuffix(e.Arg)
}

func argSuffix(arg string) string {
	if arg == "" {
		return ""
	}
	return ": " + arg
}

var english = map[Code]string{
	CodeSignature:  "not a .crt file (no C64 CARTRIDGE signature)",
	CodeTruncated:  "the file is cut short",
	CodeTooBig:     "too big",
	CodeHeader:     "bad header",
	CodeName:       "bad cartridge name",
	CodeHardware:   "unsupported hardware type",
	CodeMode:       "EXROM and GAME lines do not fit the hardware type",
	CodeChip:       "bad chip packet",
	CodeSize:       "bad chip size",
	CodeAddress:    "bad chip address",
	CodeBank:       "bad bank number",
	CodeDuplicate:  "two chips for the same place",
	CodeMissing:    "missing bank",
	CodeNoChips:    "no chips",
	CodeTrailing:   "unexpected data after the last chip",
	CodeNoBoot:     "an EasyFlash cartridge needs a ROMH chip in bank 0 (it boots from there)",
	CodeOverlap:    "two inputs overlap",
	CodeOutside:    "does not fit the cartridge's memory at that address",
	CodeBankCount:  "bad number of banks",
	CodeUnknownTyp: "unknown cartridge type",
	CodeEAPI:       "bad EasyFlash API image",
}

func fail(c Code, format string, args ...any) *Error {
	arg := format
	if len(args) > 0 {
		arg = fmt.Sprintf(format, args...)
	}
	return &Error{Code: c, Arg: arg}
}

// Write encodes c, after Validate.
func Write(c *Cartridge) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	size := HeaderSize
	for _, ch := range c.Chips {
		size += chipHeader + len(ch.Data)
	}
	out := make([]byte, HeaderSize, size)
	copy(out, signature)
	binary.BigEndian.PutUint32(out[0x10:], HeaderSize)
	binary.BigEndian.PutUint16(out[0x14:], 0x0100)
	binary.BigEndian.PutUint16(out[0x16:], uint16(c.Hardware))
	out[0x18], out[0x19] = c.Exrom, c.Game
	copy(out[0x20:0x40], c.Name)
	for _, ch := range c.Chips {
		var h [chipHeader]byte
		copy(h[:], "CHIP")
		binary.BigEndian.PutUint32(h[4:], uint32(chipHeader+len(ch.Data)))
		binary.BigEndian.PutUint16(h[8:], uint16(ch.Type))
		binary.BigEndian.PutUint16(h[10:], ch.Bank)
		binary.BigEndian.PutUint16(h[12:], ch.Addr)
		binary.BigEndian.PutUint16(h[14:], uint16(len(ch.Data)))
		out = append(out, h[:]...)
		out = append(out, ch.Data...)
	}
	return out, nil
}

// Read decodes and validates a .crt file.
func Read(data []byte) (*Cartridge, error) {
	if len(data) > MaxFileSize {
		return nil, fail(CodeTooBig, "%d bytes", len(data))
	}
	if len(data) < HeaderSize {
		if len(data) < len(signature) || string(data[:len(signature)]) != signature {
			return nil, &Error{Code: CodeSignature}
		}
		return nil, &Error{Code: CodeTruncated}
	}
	if string(data[:len(signature)]) != signature {
		return nil, &Error{Code: CodeSignature}
	}
	hlen := binary.BigEndian.Uint32(data[0x10:])
	if hlen < HeaderSize || int64(hlen) > int64(len(data)) {
		return nil, fail(CodeHeader, "header length %d", hlen)
	}
	if v := binary.BigEndian.Uint16(data[0x14:]); v != 0x0100 && v != 0x0101 {
		return nil, fail(CodeHeader, "version $%04X", v)
	}
	c := &Cartridge{
		Hardware: Hardware(binary.BigEndian.Uint16(data[0x16:])),
		Exrom:    data[0x18],
		Game:     data[0x19],
	}
	name := data[0x20:0x40]
	if i := bytes.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}
	for _, b := range name {
		if b < 0x20 || b > 0x7E {
			return nil, &Error{Code: CodeName}
		}
	}
	c.Name = string(name)

	rest := data[hlen:]
	for len(rest) > 0 {
		if len(c.Chips) >= MaxChips {
			return nil, fail(CodeChip, "more than %d chips", MaxChips)
		}
		n := len(c.Chips)
		if len(rest) < chipHeader {
			return nil, &Error{Code: CodeTruncated}
		}
		if string(rest[:4]) != "CHIP" {
			if n == 0 || allZero(rest) {
				return nil, fail(CodeChip, "packet %d", n)
			}
			return nil, &Error{Code: CodeTrailing}
		}
		total := binary.BigEndian.Uint32(rest[4:])
		size := int(binary.BigEndian.Uint16(rest[14:]))
		if int64(total) != int64(chipHeader+size) {
			return nil, fail(CodeChip, "packet %d: length %d does not fit size %d", n, total, size)
		}
		if len(rest) < chipHeader+size {
			return nil, &Error{Code: CodeTruncated}
		}
		c.Chips = append(c.Chips, Chip{
			Type: ChipType(binary.BigEndian.Uint16(rest[8:])),
			Bank: binary.BigEndian.Uint16(rest[10:]),
			Addr: binary.BigEndian.Uint16(rest[12:]),
			Data: append([]byte(nil), rest[chipHeader:chipHeader+size]...),
		})
		rest = rest[chipHeader+size:]
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func allZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

// Validate checks that c is a cartridge of a supported hardware type with the
// chips that type allows.
func (c *Cartridge) Validate() error {
	if len(c.Name) > MaxNameLen {
		return fail(CodeName, "longer than %d characters", MaxNameLen)
	}
	for i := 0; i < len(c.Name); i++ {
		if b := c.Name[i]; b < 0x20 || b > 0x7E {
			return fail(CodeName, "only printable ASCII is allowed")
		}
	}
	if len(c.Chips) == 0 {
		return &Error{Code: CodeNoChips}
	}
	if len(c.Chips) > MaxChips {
		return fail(CodeChip, "more than %d chips", MaxChips)
	}
	for i, ch := range c.Chips {
		if ch.Type != ROM && ch.Type != Flash {
			return fail(CodeChip, "chip %d: type %d (only ROM and flash)", i, ch.Type)
		}
	}
	switch c.Hardware {
	case Generic:
		return c.validateGeneric()
	case MagicDesk:
		if c.Exrom != 0 || c.Game != 1 {
			return fail(CodeMode, "EXROM %d, GAME %d", c.Exrom, c.Game)
		}
		n, err := c.uniformBanks(false)
		if err != nil {
			return err
		}
		if n&(n-1) != 0 {
			return fail(CodeBankCount, "%d (a power of two)", n)
		}
		return nil
	case Ocean:
		n, err := c.uniformBanks(true)
		if err != nil {
			return err
		}
		if n != 16 && n != 32 && n != 64 {
			return fail(CodeBankCount, "%d (16, 32 or 64)", n)
		}
		// 128K and 256K show 16K to the CPU, 512K only 8K (cartconv does the same).
		game := byte(0)
		if n == 64 {
			game = 1
		}
		if c.Exrom != 0 || c.Game != game {
			return fail(CodeMode, "EXROM %d, GAME %d", c.Exrom, c.Game)
		}
		return nil
	case Dinamic, GMod2:
		if c.Exrom != 0 || c.Game != 1 {
			return fail(CodeMode, "EXROM %d, GAME %d", c.Exrom, c.Game)
		}
		n, err := c.uniformBanks(false)
		if err != nil {
			return err
		}
		if want := fixedBanks(c.Hardware); n != want {
			return fail(CodeBankCount, "%d (%d)", n, want)
		}
		return nil
	case Funplay:
		return c.validateFunplay()
	case EasyFlash:
		return c.validateEasyFlash()
	}
	return fail(CodeHardware, "%d", uint16(c.Hardware))
}

// fixedBanks is the number of banks of a type that has exactly one size.
func fixedBanks(h Hardware) int {
	if h == GMod2 {
		return 64
	}
	return 16
}

// FunplayBank returns the bank number a Fun Play packet carries for the
// logical bank 0 to 15 (the 8K block at that position of the 128K image): the
// value written to $DE00 to select it, as cartconv writes it.
func FunplayBank(logical int) uint16 {
	return uint16(logical&7)<<3 | uint16(logical>>3&1)
}

func (c *Cartridge) validateFunplay() error {
	if c.Exrom != 0 || c.Game != 1 {
		return fail(CodeMode, "EXROM %d, GAME %d", c.Exrom, c.Game)
	}
	if len(c.Chips) != 16 {
		return fail(CodeBankCount, "%d (16)", len(c.Chips))
	}
	want := map[uint16]bool{}
	for i := 0; i < 16; i++ {
		want[FunplayBank(i)] = true
	}
	for _, ch := range c.Chips {
		if len(ch.Data) != BankSize {
			return fail(CodeSize, "bank %d: %d bytes (8192)", ch.Bank, len(ch.Data))
		}
		if ch.Addr != 0x8000 {
			return fail(CodeAddress, "bank %d at $%04X (expected $8000)", ch.Bank, ch.Addr)
		}
		if _, ok := want[ch.Bank]; !ok {
			if !isFunplayRegister(ch.Bank) {
				return fail(CodeBank, "%d (not a Fun Play bank number)", ch.Bank)
			}
			return fail(CodeDuplicate, "bank %d", ch.Bank)
		}
		delete(want, ch.Bank)
	}
	return nil
}

func isFunplayRegister(b uint16) bool { return b < 64 && b&7 < 2 }

func (c *Cartridge) validateGeneric() error {
	mode := [2]byte{c.Exrom, c.Game}
	for _, ch := range c.Chips {
		if ch.Bank != 0 {
			return fail(CodeBank, "%d (a plain cartridge has bank 0 only)", ch.Bank)
		}
	}
	type rng struct{ lo, hi int }
	var spans []rng
	for _, ch := range c.Chips {
		spans = append(spans, rng{int(ch.Addr), int(ch.Addr) + len(ch.Data)})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].lo < spans[j].lo })
	for i := 1; i < len(spans); i++ {
		if spans[i].lo < spans[i-1].hi {
			return fail(CodeDuplicate, "$%04X", spans[i].lo)
		}
	}
	has := func(addr, size int) bool {
		for _, s := range spans {
			if s.lo == addr && s.hi == addr+size {
				return true
			}
		}
		return false
	}
	switch mode {
	case [2]byte{0, 1}: // 8K
		if len(c.Chips) == 1 && has(0x8000, 0x2000) {
			return nil
		}
		return fail(CodeSize, "an 8K cartridge is one 8K chip at $8000")
	case [2]byte{0, 0}: // 16K
		if len(c.Chips) == 1 && has(0x8000, 0x4000) {
			return nil
		}
		if len(c.Chips) == 2 && has(0x8000, 0x2000) && has(0xA000, 0x2000) {
			return nil
		}
		return fail(CodeSize, "a 16K cartridge is one 16K chip at $8000 or two 8K chips at $8000 and $A000")
	case [2]byte{1, 0}: // Ultimax
		for _, ch := range c.Chips {
			a, n := int(ch.Addr), len(ch.Data)
			if !(a == 0x8000 && n == 0x2000 || a == 0xE000 && n == 0x2000 || a == 0xF000 && n == 0x1000) {
				return fail(CodeAddress, "$%04X, %d bytes (Ultimax has 8K at $8000 or $E000, 4K at $F000)", a, n)
			}
		}
		return nil
	}
	return fail(CodeMode, "EXROM %d, GAME %d", c.Exrom, c.Game)
}

// uniformBanks checks the banks of a bank-switched cartridge of 8K chips, one
// per bank, numbered from 0 without gaps, and returns their number.
func (c *Cartridge) uniformBanks(oceanAddr bool) (int, error) {
	n := len(c.Chips)
	if n > MaxBanks {
		return 0, fail(CodeBankCount, "%d (at most %d)", n, MaxBanks)
	}
	seen := make([]bool, n)
	for _, ch := range c.Chips {
		if len(ch.Data) != BankSize {
			return 0, fail(CodeSize, "bank %d: %d bytes (8192)", ch.Bank, len(ch.Data))
		}
		if int(ch.Bank) >= n {
			return 0, fail(CodeMissing, "bank numbers must run from 0 to %d, found %d", n-1, ch.Bank)
		}
		if seen[ch.Bank] {
			return 0, fail(CodeDuplicate, "bank %d", ch.Bank)
		}
		seen[ch.Bank] = true
		want := uint16(0x8000)
		if oceanAddr && n == 32 && ch.Bank >= 16 {
			want = 0xA000
		}
		if ch.Addr != want {
			return 0, fail(CodeAddress, "bank %d at $%04X (expected $%04X)", ch.Bank, ch.Addr, want)
		}
	}
	return n, nil
}

func (c *Cartridge) validateEasyFlash() error {
	if c.Exrom != 1 || c.Game != 0 {
		return fail(CodeMode, "EXROM %d, GAME %d", c.Exrom, c.Game)
	}
	type key struct {
		bank uint16
		high bool
	}
	seen := map[key]bool{}
	for _, ch := range c.Chips {
		if ch.Bank >= MaxBanks {
			return fail(CodeBank, "%d (0 to %d)", ch.Bank, MaxBanks-1)
		}
		if len(ch.Data) != BankSize {
			return fail(CodeSize, "bank %d: %d bytes (8192)", ch.Bank, len(ch.Data))
		}
		var k key
		switch ch.Addr {
		case 0x8000:
			k = key{ch.Bank, false}
		case 0xA000, 0xE000:
			k = key{ch.Bank, true}
		default:
			return fail(CodeAddress, "bank %d at $%04X (ROML $8000, ROMH $A000 or $E000)", ch.Bank, ch.Addr)
		}
		if seen[k] {
			return fail(CodeDuplicate, "bank %d, $%04X", ch.Bank, ch.Addr)
		}
		seen[k] = true
	}
	return nil
}

// Bootable reports why a cartridge cannot start by itself, or nil. An
// EasyFlash cartridge starts in Ultimax mode from the ROMH chip of bank 0.
func (c *Cartridge) Bootable() error {
	if c.Hardware != EasyFlash {
		return nil
	}
	for _, ch := range c.Chips {
		if ch.Bank == 0 && (ch.Addr == 0xA000 || ch.Addr == 0xE000) {
			return nil
		}
	}
	return &Error{Code: CodeNoBoot}
}
