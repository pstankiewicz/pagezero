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
// beyond their size, inlined-subroutine records. llvm-mos is not installed
// where this was written, so the reader is tested on ELF files built by the
// tests in the layout clang writes for this target (see dwarf_test.go), not on
// the compiler's own files.

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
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

	if syms, err := f.Symbols(); err == nil {
		for _, s := range syms {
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
	b.readDwarf(d)
}

// dwarfLocation decodes the two location expressions that matter: a fixed
// address (DW_OP_addr) and an offset from the frame base (DW_OP_fbreg).
func dwarfLocation(v any) (addr uint16, hasAddr bool, off int, hasOff bool) {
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

func (b *Builder) readDwarf(d *dwarf.Data) {
	rd := d.Reader()
	depth := 0
	funcDepth := 0 // depth of the children of the current subprogram, 0 outside one
	curFunc := ""
	compDir := ""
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
			b.dwarfLines(d, e, compDir)
		case dwarf.TagSubprogram:
			name, _ := e.Val(dwarf.AttrName).(string)
			lo, hi, ok := dwarfRange(e)
			if ok && name != "" && len(name) <= maxName && lo > 0 && lo <= 0xFFFF && len(b.funcs) < MaxRecords {
				b.funcs = append(b.funcs, Function{Name: name, Start: uint16(lo), End: uint16(min(hi, 0x10000))})
				if e.Children {
					funcDepth, curFunc = depth+1, name
				}
			}
		case dwarf.TagLexDwarfBlock, dwarf.TagInlinedSubroutine, dwarf.TagNamespace:
		case dwarf.TagVariable, dwarf.TagFormalParameter:
			name, _ := e.Val(dwarf.AttrName).(string)
			addr, hasAddr, off, hasOff := dwarfLocation(e.Val(dwarf.AttrLocation))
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
				b.locals = append(b.locals, Local{Name: name, Func: curFunc, Class: class, Offset: off, HasOffset: hasOff, Addr: addr, HasAddr: hasAddr, Size: size})
			case curFunc == "" && hasAddr && addr != 0 && size > 0 && len(b.vars) < maxVariables:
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
