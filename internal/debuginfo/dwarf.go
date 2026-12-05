package debuginfo

// DWARF in an ELF file, as llvm-mos writes it next to the PRG.
//
// The reader uses Go's debug/elf and debug/dwarf. What it takes: the line
// table (rows that start a statement become the C lines), the functions
// (DW_TAG_subprogram with low and high pc), global and static variables with
// a fixed address (DW_OP_addr), parameters and locals of functions, and the
// function and object symbols of the ELF symbol table as labels.
//
// Not used: discontiguous functions (DW_AT_ranges), location lists, types
// beyond their size, inlined-subroutine records. Checked against the files of
// llvm-mos SDK 23.4.0 (testdata/llvm_real): DWARF 5, address size 4 in the
// unit header, globals as DW_OP_addrx (via .debug_addr), locals as
// DW_OP_fbreg from the frame base DW_OP_regx RS0 (the software stack
// pointer in zero page).

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
)

// maxDwarfEntries bounds the debug entries one file is read for.
const maxDwarfEntries = 4 << 20

// ParseELFDwarf reads the symbols and DWARF information of a linked ELF file.
func (b *Builder) ParseELFDwarf(data []byte) {
	defer func() {
		if r := recover(); r != nil {
			b.Warn(fmt.Sprintf("ELF file: damaged DWARF data (%v)", r))
		}
	}()
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		b.Warn("ELF file: " + err.Error())
		return
	}
	defer f.Close()

	rc0 := uint16(0)
	rc := map[int]uint16{} // the imaginary registers: __rcN is a zero-page cell
	if syms, err := f.Symbols(); err == nil {
		for _, s := range syms {
			if n, ok := rcIndex(s.Name); ok && s.Value < 0x100 && len(rc) < maxLocRC {
				rc[n] = uint16(s.Value)
			}
			if s.Name == "__rc0" && s.Value > 0 && s.Value < 0x100 {
				rc0 = uint16(s.Value) // where llvm-mos puts its imaginary registers
			}
			switch elf.ST_TYPE(s.Info) {
			case elf.STT_FUNC, elf.STT_OBJECT, elf.STT_NOTYPE:
			default:
				continue
			}
			if s.Section == elf.SHN_UNDEF || s.Section >= elf.SHN_LORESERVE || s.Name == "" || s.Value > 0xFFFF || s.Size > 0x10000 {
				continue
			}
			b.AddSymbol(Symbol{Name: s.Name, Addr: uint16(s.Value), Size: int(s.Size)})
		}
	} else if !errors.Is(err, elf.ErrNoSymbols) {
		b.Warn("ELF symbols: " + err.Error())
	}

	d, err := f.DWARF()
	if err != nil {
		b.Warn("ELF DWARF: " + err.Error())
		return
	}
	var addrSec []byte
	if sec := f.Section(".debug_addr"); sec != nil && sec.Size <= 1<<24 {
		addrSec, _ = sec.Data()
	}
	secs := dwarfSections{}
	for _, name := range []string{".debug_loclists", ".debug_loc"} {
		if sec := f.Section(name); sec != nil && sec.Size <= 1<<24 {
			data, _ := sec.Data()
			if name == ".debug_loc" {
				secs.loc = data
			} else {
				secs.loclists = data
			}
		}
	}
	secs.addrSize = 4
	if f.Class == elf.ELFCLASS64 {
		secs.addrSize = 8
	}
	secs.rc = rc
	b.readDwarf(d, addrSec, rc0, secs)
}

// dwarfSections is what the reader takes from the ELF file besides the DWARF
// that Go decodes: the location lists and the imaginary register cells.
type dwarfSections struct {
	loclists, loc []byte
	addrSize      int
	rc            map[int]uint16
}

// rcIndex reads N from "__rcN".
func rcIndex(name string) (int, bool) {
	if len(name) < 5 || len(name) > 8 || name[:4] != "__rc" {
		return 0, false
	}
	n := 0
	for _, c := range []byte(name[4:]) {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// readLocation decodes the DW_AT_location (or DW_AT_const_value) of a variable
// entry that the plain fixed-address and frame-offset forms do not cover.
func readLocation(e *dwarf.Entry, size int, cuLow uint64, loclistsBase int64, addrx func(uint64) (uint64, bool), secs dwarfSections) []LocRange {
	env := &locEnv{addrx: addrx, rc: secs.rc, addrSize: secs.addrSize}
	whole := func(ps []LocPiece) []LocRange { return []LocRange{{Lo: 0, Hi: 0x10000, Pieces: ps}} }
	if fl := e.AttrField(dwarf.AttrLocation); fl != nil {
		switch v := fl.Val.(type) {
		case []byte:
			if ps, ok := evalLoc(v, size, env); ok {
				return whole(ps)
			}
			return whole([]LocPiece{{Kind: PieceNone, Size: max(size, 1)}})
		case uint64: // DW_FORM_loclistx: an index into the unit's offsets
			base := uint64(loclistsBase)
			at := base + v*4
			if loclistsBase <= 0 || v > 1<<20 || at+4 > uint64(len(secs.loclists)) {
				return nil
			}
			off := base + uint64(binary.LittleEndian.Uint32(secs.loclists[at:]))
			return parseLocList(secs.loclists, off, cuLow, size, env)
		case int64: // DW_FORM_sec_offset
			if v < 0 {
				return nil
			}
			if secs.loclists != nil {
				return parseLocList(secs.loclists, uint64(v), cuLow, size, env)
			}
			return parseLocListV4(secs.loc, uint64(v), cuLow, size, env)
		}
		return nil
	}
	switch v := e.Val(dwarf.AttrConstValue).(type) {
	case int64:
		return whole([]LocPiece{{Kind: PieceConst, Size: max(size, 1), Const: uint64(v)}})
	case uint64:
		return whole([]LocPiece{{Kind: PieceConst, Size: max(size, 1), Const: v}})
	}
	return nil
}

// dwarfRS0 is the DWARF number llvm-mos gives its imaginary 16-bit register
// RS0 (the software stack pointer); RS1 and up follow it. RSn is the pair of
// bytes __rc(2n), __rc(2n+1) in zero page. Checked on llvm-mos SDK 23.4.0,
// where every function has the frame base DW_OP_regx RS0.
const dwarfRS0 = 0x30000

// dwarfFrameReg decodes a frame base of the form DW_OP_regx RSn and returns
// the zero-page address of the register, given the address of __rc0.
func dwarfFrameReg(v any, rc0 uint16) (uint16, bool) {
	e, ok := v.([]byte)
	if !ok || len(e) < 2 || e[0] != 0x90 || rc0 == 0 { // DW_OP_regx
		return 0, false
	}
	var n uint64
	var shift uint
	for i := 1; i < len(e) && shift < 28; i++ {
		n |= uint64(e[i]&0x7f) << shift
		shift += 7
		if e[i]&0x80 == 0 {
			if n < dwarfRS0 || n >= dwarfRS0+120 {
				return 0, false
			}
			return rc0 + uint16(n-dwarfRS0)*2, true
		}
	}
	return 0, false
}

// debugAddrLookup returns the reader of DW_OP_addrx operands for a unit whose
// DW_AT_addr_base is base: llvm-mos (DWARF 5) writes the address of a global
// into .debug_addr and names it by index. The header before base holds the
// size of an address; the table is read as little endian.
func debugAddrLookup(sec []byte, base uint64) func(idx uint64) (uint64, bool) {
	return func(idx uint64) (uint64, bool) {
		if base < 8 || base > uint64(len(sec)) {
			return 0, false
		}
		size := uint64(sec[base-2])
		if size < 1 || size > 8 || idx > 1<<20 {
			return 0, false
		}
		off := base + idx*size
		if off+size > uint64(len(sec)) {
			return 0, false
		}
		var a uint64
		for i := size; i > 0; i-- {
			a = a<<8 | uint64(sec[off+i-1])
		}
		return a, true
	}
}

// dwarfLocation decodes the two location expressions that matter: a fixed
// address (DW_OP_addr) and an offset from the frame base (DW_OP_fbreg).
func dwarfLocation(v any, addrx func(uint64) (uint64, bool)) (addr uint16, hasAddr bool, off int, hasOff bool) {
	e, ok := v.([]byte)
	if !ok || len(e) < 2 {
		return
	}
	switch e[0] {
	case 0x03: // DW_OP_addr, then an address of the target's size
		n := len(e) - 1
		if n < 1 || n > 8 {
			return
		}
		var a uint64
		for i := n; i >= 1; i-- {
			a = a<<8 | uint64(e[i])
		}
		if a <= 0xFFFF {
			return uint16(a), true, 0, false
		}
	case 0xa1: // DW_OP_addrx, then an unsigned LEB128 index into .debug_addr
		if addrx == nil {
			return
		}
		var idx uint64
		var shift uint
		for i := 1; i < len(e) && shift < 28; i++ {
			idx |= uint64(e[i]&0x7f) << shift
			shift += 7
			if e[i]&0x80 == 0 {
				if a, ok := addrx(idx); ok && a <= 0xFFFF {
					return uint16(a), true, 0, false
				}
				return
			}
		}
	case 0x91: // DW_OP_fbreg, then a signed LEB128
		var x int64
		var shift uint
		for i := 1; i < len(e) && shift < 56; i++ {
			x |= int64(e[i]&0x7f) << shift
			shift += 7
			if e[i]&0x80 == 0 {
				if e[i]&0x40 != 0 {
					x |= -1 << shift
				}
				if x > -1<<20 && x < 1<<20 {
					return 0, false, int(x), true
				}
				return
			}
		}
	}
	return
}

// dwarfRange returns the address range of a subprogram entry.
func dwarfRange(e *dwarf.Entry) (lo, hi uint64, ok bool) {
	lo, ok = e.Val(dwarf.AttrLowpc).(uint64)
	if !ok {
		return 0, 0, false
	}
	f := e.AttrField(dwarf.AttrHighpc)
	if f == nil {
		return 0, 0, false
	}
	switch v := f.Val.(type) {
	case uint64:
		if f.Class == dwarf.ClassAddress {
			hi = v
		} else {
			hi = lo + v
		}
	case int64:
		if v < 0 {
			return 0, 0, false
		}
		hi = lo + uint64(v)
	default:
		return 0, 0, false
	}
	return lo, hi, hi > lo
}

func (b *Builder) readDwarf(d *dwarf.Data, addrSec []byte, rc0 uint16, secs dwarfSections) {
	cuLow := uint64(0)
	loclistsBase := int64(0)
	var addrx func(uint64) (uint64, bool)
	var frameReg uint16
	hasFrameReg := false
	rd := d.Reader()
	depth := 0
	funcDepth := 0 // depth of the children of the current subprogram, 0 outside one
	curFunc := ""
	compDir := ""
	inProject := true // the unit's source file is a project file
	n := 0
	for {
		e, err := rd.Next()
		if err != nil {
			b.Warn("ELF DWARF: " + err.Error())
			return
		}
		if e == nil {
			return
		}
		if n++; n > maxDwarfEntries {
			b.limit("DWARF entries")
			return
		}
		if e.Tag == 0 { // the end of a list of children
			depth--
			if funcDepth > 0 && depth < funcDepth {
				funcDepth, curFunc = 0, ""
			}
			continue
		}
		descend := e.Children
		switch e.Tag {
		case dwarf.TagCompileUnit:
			compDir, _ = e.Val(dwarf.AttrCompDir).(string)
			inProject = true
			cuLow, _ = e.Val(dwarf.AttrLowpc).(uint64)
			loclistsBase, _ = e.Val(0x8c).(int64) // DW_AT_loclists_base
			if name, _ := e.Val(dwarf.AttrName).(string); name != "" {
				if compDir != "" && !isAbsName(name) {
					name = path.Join(slashed(compDir), slashed(name))
				}
				_, inProject = b.res.Resolve(name)
			}
			addrx = nil
			if base, ok := e.Val(dwarf.AttrAddrBase).(int64); ok && base > 0 && addrSec != nil {
				addrx = debugAddrLookup(addrSec, uint64(base))
			}
			b.dwarfLines(d, e, compDir)
		case dwarf.TagSubprogram:
			name, _ := e.Val(dwarf.AttrName).(string)
			lo, hi, ok := dwarfRange(e)
			if ok && name != "" && len(name) <= maxName && lo > 0 && lo <= 0xFFFF && len(b.funcs) < MaxRecords {
				b.funcs = append(b.funcs, Function{Name: name, Start: uint16(lo), End: uint16(min(hi, 0x10000))})
				if e.Children {
					funcDepth, curFunc = depth+1, name
					frameReg, hasFrameReg = dwarfFrameReg(e.Val(dwarf.AttrFrameBase), rc0)
				}
			}
		case dwarf.TagLexDwarfBlock, dwarf.TagInlinedSubroutine, dwarf.TagNamespace:
		case dwarf.TagVariable, dwarf.TagFormalParameter:
			name, _ := e.Val(dwarf.AttrName).(string)
			addr, hasAddr, off, hasOff := dwarfLocation(e.Val(dwarf.AttrLocation), addrx)
			if name == "" || len(name) > maxName {
				break
			}
			size := dwarfSize(d, e)
			switch {
			case curFunc != "" && len(b.locals) < MaxRecords:
				class := "local"
				if e.Tag == dwarf.TagFormalParameter {
					class = "param"
				} else if hasAddr {
					class = "static"
				}
				l := Local{Name: name, Func: curFunc, Class: class, Offset: off, HasOffset: hasOff, Addr: addr, HasAddr: hasAddr, Size: size,
					FrameReg: frameReg, HasFrameReg: hasOff && hasFrameReg}
				if !hasAddr && !hasOff {
					if rs := readLocation(e, size, cuLow, loclistsBase, addrx, secs); len(rs) > 0 {
						l.Loc = &Location{Ranges: rs}
					}
					l.FrameReg, l.HasFrameReg = frameReg, hasFrameReg
				}
				b.locals = append(b.locals, l)
			case curFunc == "" && inProject && hasAddr && addr != 0 && size > 0 && len(b.vars) < maxVariables:
				b.vars = append(b.vars, Variable{Name: name, Addr: addr, Size: size})
			}
		default:
			if e.Children {
				// types and the like: nothing of interest below
				rd.SkipChildren()
				descend = false
			}
		}
		if descend {
			depth++
		}
	}
}

// dwarfSize returns the size in bytes of the type of a variable entry, or 0.
func dwarfSize(d *dwarf.Data, e *dwarf.Entry) (size int) {
	off, ok := e.Val(dwarf.AttrType).(dwarf.Offset)
	if !ok {
		return 0
	}
	defer func() {
		if recover() != nil {
			size = 0
		}
	}()
	t, err := d.Type(off)
	if err != nil || t == nil {
		return 0
	}
	// The unit header says the address size is 4 (llvm-mos), so Go sizes a
	// pointer at 4 bytes; the 6502 has 2-byte pointers. Look through typedefs
	// and qualifiers (const, volatile) to the pointer.
	for u := t; u != nil; {
		switch x := u.(type) {
		case *dwarf.TypedefType:
			u = x.Type
			continue
		case *dwarf.QualType:
			u = x.Type
			continue
		case *dwarf.PtrType:
			return 2
		}
		break
	}
	if s := t.Size(); s > 0 && s <= 0x10000 {
		return int(s)
	}
	return 0
}

// dwarfLines adds the rows of the line table of one compilation unit. A row
// covers the addresses up to the next statement row (or the end of its
// sequence); rows that do not start a statement belong to the row before.
// Rows at address 0 are what the linker leaves for discarded code.
func (b *Builder) dwarfLines(d *dwarf.Data, cu *dwarf.Entry, compDir string) {
	lr, err := d.LineReader(cu)
	if err != nil || lr == nil {
		return
	}
	type row struct {
		addr      uint64
		file      string
		line, col int
	}
	var prev *row
	emit := func(end uint64) {
		if prev == nil || prev.addr == 0 || prev.addr >= 0x10000 || end <= prev.addr || prev.line < 1 || prev.file == "" {
			return
		}
		name := prev.file
		if compDir != "" && !isAbsName(name) {
			name = path.Join(slashed(compDir), slashed(name))
		}
		b.AddLine(Line{File: name, Line: prev.line, Col: prev.col, Start: uint32(prev.addr), End: uint32(min(end, 0x10000))})
	}
	var le dwarf.LineEntry
	for i := 0; i < MaxEntries*2; i++ {
		if err := lr.Next(&le); err != nil {
			if !errors.Is(err, io.EOF) {
				b.Warn("ELF line table: " + err.Error())
			}
			return
		}
		if le.EndSequence {
			emit(le.Address)
			prev = nil
			continue
		}
		if !le.IsStmt || le.File == nil {
			continue
		}
		if prev != nil && le.Address != prev.addr {
			emit(le.Address)
		}
		prev = &row{le.Address, le.File.Name, le.Line, le.Column}
	}
}

// isAbsName reports whether a file name from DWARF is absolute (Unix or
// Windows style).
func isAbsName(p string) bool {
	return len(p) > 0 && (p[0] == '/' || p[0] == '\\') || volume(slashed(p)) != ""
}
