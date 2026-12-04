// Package elftest builds the ELF file that the tests of the llvm-mos
// support read: an ELF32 little-endian executable for the 6502 (machine
// 0x1966, as llvm-mos sets it) with DWARF 5 as current clang writes it for
// this target (address size 2, a v5 line table with inline path strings, a
// compile unit with a comp dir, subprograms with low_pc and a constant
// high_pc, variables with exprloc locations) and an ELF symbol table.
//
// llvm-mos was not installed where this was written: the file is what clang
// is documented to write, not what an llvm-mos run wrote. The program it
// describes is
//
//	src/main.c   10-12  main  080D-0834   locals i (frame -1), scratch (static 0A9B)
//	             5-6    bump  0834-0848   parameter n
//
// plus the globals counter (0A98, 1 byte) and total (0A99, 2 bytes).
package elftest

import "encoding/binary"

type buf struct{ b []byte }

func (w *buf) u8(v ...byte)   { w.b = append(w.b, v...) }
func (w *buf) u16(v uint16)   { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *buf) u32(v uint32)   { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *buf) str(s string)   { w.b = append(append(w.b, s...), 0) }
func (w *buf) bytes(v []byte) { w.b = append(w.b, v...) }
func (w *buf) uleb(v uint64) {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			w.b = append(w.b, c|0x80)
			continue
		}
		w.b = append(w.b, c)
		return
	}
}
func (w *buf) sleb(v int64) {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if v == 0 && c&0x40 == 0 || v == -1 && c&0x40 != 0 {
			w.b = append(w.b, c)
			return
		}
		w.b = append(w.b, c|0x80)
	}
}

const (
	tagCU, tagBase, tagVar, tagSub, tagParam, tagStruct, tagMember, tagBlock = 0x11, 0x24, 0x34, 0x2e, 0x05, 0x13, 0x0d, 0x0b
	atName, atType, atLoc, atLow, atHigh                                     = 0x03, 0x49, 0x02, 0x11, 0x12
	atStmt, atComp, atProd, atLang, atSize, atEnc, atMemLoc                  = 0x10, 0x1b, 0x25, 0x13, 0x0b, 0x3e, 0x38
	fString, fData1, fData2, fData4, fAddr, fRef4, fExpr, fSecOff            = 0x08, 0x0b, 0x05, 0x06, 0x01, 0x13, 0x18, 0x17
)

// dwarfAbbrev returns the .debug_abbrev section.
func dwarfAbbrev() []byte {
	var w buf
	abbrev := func(code, tag uint64, children bool, pairs ...uint64) {
		w.uleb(code)
		w.uleb(tag)
		if children {
			w.u8(1)
		} else {
			w.u8(0)
		}
		for _, p := range pairs {
			w.uleb(p)
		}
		w.u8(0, 0)
	}
	abbrev(1, tagCU, true, atProd, fString, atLang, fData2, atName, fString, atStmt, fSecOff, atComp, fString, atLow, fAddr, atHigh, fData4)
	abbrev(2, tagBase, false, atName, fString, atSize, fData1, atEnc, fData1)
	abbrev(3, tagVar, false, atName, fString, atType, fRef4, atLoc, fExpr)
	abbrev(4, tagSub, true, atName, fString, atLow, fAddr, atHigh, fData2)
	abbrev(5, tagParam, false, atName, fString, atType, fRef4, atLoc, fExpr)
	abbrev(6, tagStruct, true, atName, fString, atSize, fData1)
	abbrev(7, tagMember, false, atName, fString, atType, fRef4, atMemLoc, fData1)
	abbrev(8, tagBlock, true, atLow, fAddr, atHigh, fData2)
	w.u8(0)
	return w.b
}

// dwarfInfo returns the .debug_info section: one compile unit for src/main.c.
func dwarfInfo(compDir string) []byte {
	var body buf
	body.u16(5) // version
	body.u8(1)  // DW_UT_compile
	body.u8(2)  // address size
	body.u32(0) // abbrev offset
	die := func(code uint64) { body.uleb(code) }
	expr := func(b ...byte) { body.uleb(uint64(len(b))); body.u8(b...) }

	die(1)
	body.str("clang version 19.0.0 (llvm-mos)")
	body.u16(0x1d) // C11
	body.str("src/main.c")
	body.u32(0)
	body.str(compDir)
	body.u16(0x080d)
	body.u32(0x0a3b - 0x080d)

	ucharOff := len(body.b) + 4 // offsets are from the unit start, the length field included
	die(2)
	body.str("unsigned char")
	body.u8(1, 8)
	intOff := len(body.b) + 4
	die(2)
	body.str("int")
	body.u8(2, 5)

	die(6) // struct S { int x; }, skipped by the reader
	body.str("S")
	body.u8(2)
	die(7)
	body.str("x")
	body.u32(uint32(intOff))
	body.u8(0)
	body.u8(0)

	die(3)
	body.str("counter")
	body.u32(uint32(ucharOff))
	expr(0x03, 0x98, 0x0a)
	die(3)
	body.str("total")
	body.u32(uint32(intOff))
	expr(0x03, 0x99, 0x0a)

	die(4) // main
	body.str("main")
	body.u16(0x080d)
	body.u16(0x27)
	die(3)
	body.str("i")
	body.u32(uint32(ucharOff))
	expr(0x91, 0x7f) // fbreg -1
	die(8)
	body.u16(0x0816)
	body.u16(0x0a)
	die(3)
	body.str("scratch")
	body.u32(uint32(intOff))
	expr(0x03, 0x9b, 0x0a) // a static local
	body.u8(0)             // end of the block
	body.u8(0)             // end of main

	die(4) // bump
	body.str("bump")
	body.u16(0x0834)
	body.u16(0x14)
	die(5)
	body.str("n")
	body.u32(uint32(ucharOff))
	expr(0x91, 0x00)
	body.u8(0)

	die(4) // a function the linker discarded
	body.str("dead")
	body.u16(0)
	body.u16(0x10)
	die(3)
	body.str("ghost")
	body.u32(uint32(intOff))
	expr(0x03, 0x00, 0x00)
	body.u8(0)

	body.u8(0) // end of the unit

	var w buf
	w.u32(uint32(len(body.b)))
	w.bytes(body.b)
	return w.b
}

// dwarfLine returns the .debug_line section (DWARF 5).
func dwarfLine(compDir string) []byte {
	var h buf          // after header_length
	h.u8(1, 1, 1)      // min inst length, max ops, default is_stmt
	h.u8(0xfb, 14, 13) // line base -5, line range, opcode base
	h.u8(0, 1, 1, 1, 1, 0, 0, 0, 1, 0, 0, 1)
	h.u8(1) // directory entry formats
	h.uleb(1)
	h.uleb(fString) // DW_LNCT_path, string
	h.uleb(2)       // two directories
	h.str(compDir)
	h.str("src")
	h.u8(2) // file entry formats
	h.uleb(1)
	h.uleb(fString)
	h.uleb(2)
	h.uleb(0x0f) // DW_LNCT_directory_index, udata
	h.uleb(2)
	h.str("src/main.c")
	h.uleb(0)
	h.str("main.c")
	h.uleb(1)

	var p buf // the program
	setAddr := func(a uint16) { p.u8(0, 3, 2); p.u16(a) }
	advLine := func(n int64) { p.u8(3); p.sleb(n) }
	advPC := func(n uint64) { p.u8(2); p.uleb(n) }
	endSeq := func() { p.u8(0, 1, 1) }

	setAddr(0x080d) // main
	advLine(9)
	p.u8(1) // copy: 080d line 10
	advPC(9)
	advLine(1)
	p.u8(1) // 0816 line 11
	p.u8(6) // negate is_stmt
	advPC(2)
	p.u8(1) // 0818 line 11, not a statement
	p.u8(6)
	advPC(13)
	advLine(1)
	p.u8(1) // 0825 line 12
	advPC(15)
	endSeq() // 0834

	setAddr(0x0834) // bump
	advLine(4)
	p.u8(1) // line 5
	advPC(10)
	advLine(1)
	p.u8(1) // 083e line 6
	advPC(10)
	endSeq() // 0848

	setAddr(0) // discarded code
	advLine(20)
	p.u8(1)
	advPC(4)
	endSeq()

	var w buf
	w.u32(uint32(2 + 1 + 1 + 4 + len(h.b) + len(p.b))) // unit_length counts everything after itself
	w.u16(5)
	w.u8(2, 0) // address size, segment selector size
	w.u32(uint32(len(h.b)))
	w.bytes(h.b)
	w.bytes(p.b)
	return w.b
}

// elfFile assembles the ELF32 file from the DWARF sections.
func File(compDir string, withDwarf bool) []byte {
	type sec struct {
		name        string
		typ, flags  uint32
		addr        uint32
		data        []byte
		link, info  uint32
		align, ents uint32
	}
	strtab := buf{b: []byte{0}}
	symName := func(s string) uint32 { o := uint32(len(strtab.b)); strtab.str(s); return o }
	var sym buf
	sym.bytes(make([]byte, 16)) // the null symbol
	addSym := func(name string, val, size uint32, info byte, shndx uint16) {
		sym.u32(symName(name))
		sym.u32(val)
		sym.u32(size)
		sym.u8(info, 0)
		sym.u16(shndx)
	}
	const textIdx = 1
	addSym("main", 0x080d, 0x27, 0x12, textIdx) // global FUNC
	addSym("bump", 0x0834, 0x14, 0x02, textIdx) // local FUNC
	addSym("counter", 0x0a98, 1, 0x11, textIdx) // global OBJECT
	addSym("__undefined", 0, 0, 0x10, 0)        // undefined: left out
	addSym("src/main.c", 0, 0, 0x04, 0xfff1)    // a FILE symbol: left out
	addSym("__far", 0x1_0000, 0, 0x10, textIdx) // beyond 64 KB: left out

	secs := []sec{
		{name: ".text", typ: 1, flags: 6, addr: 0x080d, data: make([]byte, 0x30)},
	}
	if withDwarf {
		secs = append(secs,
			sec{name: ".debug_abbrev", typ: 1, data: dwarfAbbrev()},
			sec{name: ".debug_info", typ: 1, data: dwarfInfo(compDir)},
			sec{name: ".debug_line", typ: 1, data: dwarfLine(compDir)},
		)
	}
	symIdx := uint32(len(secs) + 1)
	secs = append(secs,
		sec{name: ".symtab", typ: 2, data: sym.b, link: symIdx + 1, info: 1, align: 4, ents: 16},
		sec{name: ".strtab", typ: 3, data: strtab.b},
	)
	shstr := buf{b: []byte{0}}
	names := make([]uint32, len(secs)+1)
	for i, s := range secs {
		names[i+1] = uint32(len(shstr.b))
		shstr.str(s.name)
	}
	shName := uint32(len(shstr.b))
	shstr.str(".shstrtab")
	secs = append(secs, sec{name: ".shstrtab", typ: 3, data: shstr.b})
	names = append(names, shName)

	var out buf
	out.bytes(make([]byte, 52)) // header, filled in below
	offs := make([]uint32, len(secs)+1)
	for i, s := range secs {
		for len(out.b)%4 != 0 {
			out.u8(0)
		}
		offs[i+1] = uint32(len(out.b))
		out.bytes(s.data)
	}
	for len(out.b)%4 != 0 {
		out.u8(0)
	}
	shoff := uint32(len(out.b))
	out.bytes(make([]byte, 40)) // the null section
	for i, s := range secs {
		out.u32(names[i+1])
		out.u32(s.typ)
		out.u32(s.flags)
		out.u32(s.addr)
		out.u32(offs[i+1])
		out.u32(uint32(len(s.data)))
		out.u32(s.link)
		out.u32(s.info)
		out.u32(max(s.align, 1))
		out.u32(s.ents)
	}
	h := out.b[:52]
	copy(h, []byte{0x7f, 'E', 'L', 'F', 1, 1, 1, 0})
	binary.LittleEndian.PutUint16(h[16:], 2)      // ET_EXEC
	binary.LittleEndian.PutUint16(h[18:], 0x1966) // EM_MOS
	binary.LittleEndian.PutUint32(h[20:], 1)
	binary.LittleEndian.PutUint32(h[24:], 0x080d) // entry
	binary.LittleEndian.PutUint32(h[32:], shoff)
	binary.LittleEndian.PutUint16(h[40:], 52)
	binary.LittleEndian.PutUint16(h[46:], 40)
	binary.LittleEndian.PutUint16(h[48:], uint16(len(secs)+1))
	binary.LittleEndian.PutUint16(h[50:], uint16(len(secs)))
	return out.b
}
