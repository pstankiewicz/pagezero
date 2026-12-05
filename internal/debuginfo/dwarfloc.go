package debuginfo

// DWARF location descriptions of llvm-mos: location lists (DWARF 5
// .debug_loclists, DWARF 4 .debug_loc) and the expressions in them, decoded
// into [LocPiece]s that the debugger can read at a stop. Only what is safe to
// evaluate is accepted; an expression with anything else (entry values,
// arithmetic, dereferences, other registers) makes that range "not available",
// never a guess. Everything is linear in the input and capped.
//
// What llvm-mos 23.4.0 writes (checked on real files):
//
//	DW_OP_reg0, reg1, reg2   the CPU registers A, X, Y
//	DW_OP_regx 0x2000n       RCn, the 8-bit imaginary register in zero page
//	DW_OP_regx 0x3000n       RSn, the 16-bit imaginary register (RC2n, RC2n+1)
//	DW_OP_fbreg, DW_OP_addr, DW_OP_addrx
//	DW_OP_constu/consts/litN DW_OP_stack_value   a constant
//	DW_OP_piece              the parts of a value in different places; a piece
//	                         with no location before it is optimized out
//	DW_AT_const_value        a parameter the compiler folded to a constant

import (
	"encoding/binary"
)

// PieceKind says where a part of a variable is.
type PieceKind uint8

// Piece kinds.
const (
	PieceNone  PieceKind = iota // optimized out: no value
	PieceCPU                    // the A, X or Y register (Reg 0 to 2)
	PieceZP                     // zero-page cells of an imaginary register (Addr)
	PieceMem                    // memory at a fixed address (Addr)
	PieceFrame                  // memory at the frame register's value plus Off
	PieceConst                  // the constant Const
)

// LocPiece is Size bytes of a variable and where they are.
type LocPiece struct {
	Kind  PieceKind
	Size  int
	Reg   uint8
	Addr  uint16
	Off   int
	Const uint64
}

// LocRange is the location of a variable for the code addresses [Lo, Hi).
// Pieces are in order, lowest bytes first.
type LocRange struct {
	Lo, Hi uint32
	Pieces []LocPiece
}

// Limits of the decoder.
const (
	maxLocRanges  = 64
	maxLocPieces  = 8
	maxLocExprLen = 256
	maxLocBytes   = 1 << 16 // bytes of one list read
	maxLocValue   = 64      // bytes in all pieces of one value
	maxLocRC      = 256
)

// locEnv is what a decoder needs from the ELF file.
type locEnv struct {
	addrx    func(uint64) (uint64, bool) // DW_OP_addrx and the *x list entries
	rc       map[int]uint16              // zero-page address of the symbol __rcN
	addrSize int                         // size of an address in the debug sections
}

const (
	dwarfRC0 = 0x20000 // DW_OP_regx number of RC0
)

type locReader struct {
	b []byte
	i int
}

func (r *locReader) byte() (byte, bool) {
	if r.i >= len(r.b) {
		return 0, false
	}
	c := r.b[r.i]
	r.i++
	return c, true
}

func (r *locReader) uleb() (uint64, bool) {
	var x uint64
	for shift := uint(0); shift < 64; shift += 7 {
		c, ok := r.byte()
		if !ok {
			return 0, false
		}
		x |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			return x, true
		}
	}
	return 0, false
}

func (r *locReader) sleb() (int64, bool) {
	var x int64
	for shift := uint(0); shift < 64; shift += 7 {
		c, ok := r.byte()
		if !ok {
			return 0, false
		}
		x |= int64(c&0x7f) << shift
		if c&0x80 == 0 {
			if shift+7 < 64 && c&0x40 != 0 {
				x |= -1 << (shift + 7)
			}
			return x, true
		}
	}
	return 0, false
}

func (r *locReader) uint(n int) (uint64, bool) {
	if n < 1 || n > 8 || r.i+n > len(r.b) {
		return 0, false
	}
	var x uint64
	for k := n - 1; k >= 0; k-- {
		x = x<<8 | uint64(r.b[r.i+k])
	}
	r.i += n
	return x, true
}

// evalLoc decodes a location expression for a variable of size bytes.
func evalLoc(expr []byte, size int, env *locEnv) ([]LocPiece, bool) {
	if len(expr) == 0 || len(expr) > maxLocExprLen {
		return nil, false
	}
	r := &locReader{b: expr}
	var pieces []LocPiece
	var stack []uint64
	var cur *LocPiece
	total := 0
	emit := func(sz int) bool {
		if sz < 1 || sz > maxLocValue || len(pieces) >= maxLocPieces {
			return false
		}
		p := LocPiece{Kind: PieceNone}
		if cur != nil {
			p = *cur
		}
		p.Size = sz
		if total += sz; total > maxLocValue {
			return false
		}
		switch p.Kind {
		case PieceCPU:
			if sz != 1 {
				return false
			}
		case PieceZP:
			if sz > 2 {
				return false
			}
		}
		pieces = append(pieces, p)
		cur, stack = nil, stack[:0]
		return true
	}
	for r.i < len(expr) {
		op, _ := r.byte()
		switch {
		case op >= 0x50 && op <= 0x6f: // DW_OP_reg0 .. reg31
			if op > 0x52 || cur != nil {
				return nil, false
			}
			cur = &LocPiece{Kind: PieceCPU, Reg: op - 0x50}
		case op == 0x90: // DW_OP_regx
			n, ok := r.uleb()
			if !ok || cur != nil {
				return nil, false
			}
			p := LocPiece{Kind: PieceZP}
			switch {
			case n >= dwarfRC0 && n < dwarfRC0+maxLocRC:
				a, ok := env.rc[int(n-dwarfRC0)]
				if !ok {
					return nil, false
				}
				p.Addr = a
			case n >= dwarfRS0 && n < dwarfRS0+maxLocRC/2:
				a, ok := env.rc[int(n-dwarfRS0)*2]
				if !ok {
					return nil, false
				}
				if b, ok := env.rc[int(n-dwarfRS0)*2+1]; !ok || b != a+1 {
					return nil, false
				}
				p.Addr = a
			default:
				return nil, false
			}
			cur = &p
		case op == 0x91: // DW_OP_fbreg
			x, ok := r.sleb()
			if !ok || cur != nil || x < -1<<20 || x > 1<<20 {
				return nil, false
			}
			cur = &LocPiece{Kind: PieceFrame, Off: int(x)}
		case op == 0x03: // DW_OP_addr
			a, ok := r.uint(env.addrSize)
			if !ok || cur != nil || a > 0xFFFF {
				return nil, false
			}
			cur = &LocPiece{Kind: PieceMem, Addr: uint16(a)}
		case op == 0xa1: // DW_OP_addrx
			idx, ok := r.uleb()
			if !ok || cur != nil || env.addrx == nil {
				return nil, false
			}
			a, ok := env.addrx(idx)
			if !ok || a > 0xFFFF {
				return nil, false
			}
			cur = &LocPiece{Kind: PieceMem, Addr: uint16(a)}
		case op >= 0x30 && op <= 0x4f: // DW_OP_lit0 .. lit31
			if len(stack) >= 4 {
				return nil, false
			}
			stack = append(stack, uint64(op-0x30))
		case op == 0x10: // DW_OP_constu
			x, ok := r.uleb()
			if !ok || len(stack) >= 4 {
				return nil, false
			}
			stack = append(stack, x)
		case op == 0x11: // DW_OP_consts
			x, ok := r.sleb()
			if !ok || len(stack) >= 4 {
				return nil, false
			}
			stack = append(stack, uint64(x))
		case op == 0x9f: // DW_OP_stack_value
			if len(stack) != 1 || cur != nil {
				return nil, false
			}
			cur = &LocPiece{Kind: PieceConst, Const: stack[0]}
			stack = stack[:0]
		case op == 0x9e: // DW_OP_implicit_value
			n, ok := r.uleb()
			if !ok || n < 1 || n > 8 || r.i+int(n) > len(expr) || cur != nil {
				return nil, false
			}
			v, _ := r.uint(int(n))
			cur = &LocPiece{Kind: PieceConst, Const: v}
		case op == 0x93: // DW_OP_piece
			n, ok := r.uleb()
			if !ok || n < 1 || n > maxLocValue || len(stack) != 0 || !emit(int(n)) {
				return nil, false
			}
		default: // entry values, arithmetic, dereferences, bit pieces ...
			return nil, false
		}
	}
	if cur != nil || len(stack) != 0 {
		if len(pieces) != 0 || size < 1 || len(stack) != 0 || !emit(size) {
			return nil, false
		}
	}
	if len(pieces) == 0 {
		return nil, false
	}
	return pieces, true
}

// parseLocList decodes the DWARF 5 location list at offset off of
// .debug_loclists: ranges are relative to base (the unit's low_pc) unless a
// base address entry changes it. Ranges whose expression can not be evaluated
// are kept as optimized out, so that the debugger says "not available" there
// instead of using an older range.
func parseLocList(sec []byte, off uint64, base uint64, size int, env *locEnv) []LocRange {
	if off >= uint64(len(sec)) {
		return nil
	}
	end := min(uint64(len(sec)), off+maxLocBytes)
	r := &locReader{b: sec[:end], i: int(off)}
	var out []LocRange
	add := func(lo, hi uint64, expr []byte) {
		if hi <= lo || lo > 0xFFFF || len(out) >= maxLocRanges {
			return
		}
		ps, ok := evalLoc(expr, size, env)
		if !ok {
			ps = []LocPiece{{Kind: PieceNone, Size: max(size, 1)}}
		}
		out = append(out, LocRange{Lo: uint32(lo), Hi: uint32(min(hi, 0x10000)), Pieces: ps})
	}
	expr := func() ([]byte, bool) {
		n, ok := r.uleb()
		if !ok || n > maxLocExprLen || r.i+int(n) > len(r.b) {
			return nil, false
		}
		e := r.b[r.i : r.i+int(n)]
		r.i += int(n)
		return e, true
	}
	addrx := func() (uint64, bool) {
		idx, ok := r.uleb()
		if !ok || env.addrx == nil {
			return 0, false
		}
		return env.addrx(idx)
	}
	for steps := 0; steps < 4*maxLocRanges; steps++ {
		kind, ok := r.byte()
		if !ok {
			return out
		}
		switch kind {
		case 0: // DW_LLE_end_of_list
			return out
		case 1: // base_addressx
			a, ok := addrx()
			if !ok {
				return out
			}
			base = a
		case 2, 3: // startx_endx, startx_length
			lo, ok1 := addrx()
			var hi uint64
			var ok2 bool
			if kind == 2 {
				hi, ok2 = addrx()
			} else {
				var n uint64
				n, ok2 = r.uleb()
				hi = lo + n
			}
			e, ok3 := expr()
			if !ok1 || !ok2 || !ok3 {
				return out
			}
			add(lo, hi, e)
		case 4: // offset_pair
			a, ok1 := r.uleb()
			b, ok2 := r.uleb()
			e, ok3 := expr()
			if !ok1 || !ok2 || !ok3 {
				return out
			}
			add(base+a, base+b, e)
		case 5: // default_location: for every address not in another range
			if _, ok := expr(); !ok {
				return out
			}
		case 6: // base_address
			a, ok := r.uint(env.addrSize)
			if !ok {
				return out
			}
			base = a
		case 7, 8: // start_end, start_length
			lo, ok1 := r.uint(env.addrSize)
			var hi uint64
			var ok2 bool
			if kind == 7 {
				hi, ok2 = r.uint(env.addrSize)
			} else {
				var n uint64
				n, ok2 = r.uleb()
				hi = lo + n
			}
			e, ok3 := expr()
			if !ok1 || !ok2 || !ok3 {
				return out
			}
			add(lo, hi, e)
		default:
			return out
		}
	}
	return out
}

// parseLocListV4 decodes the DWARF 4 list at offset off of .debug_loc: pairs
// of addresses relative to base, a 2-byte length and the expression; a pair
// of the largest address then a new base; 0, 0 ends it.
func parseLocListV4(sec []byte, off uint64, base uint64, size int, env *locEnv) []LocRange {
	if off >= uint64(len(sec)) || env.addrSize < 1 || env.addrSize > 8 {
		return nil
	}
	end := min(uint64(len(sec)), off+maxLocBytes)
	r := &locReader{b: sec[:end], i: int(off)}
	maxAddr := uint64(1)<<(8*uint(env.addrSize)) - 1
	if env.addrSize == 8 {
		maxAddr = ^uint64(0)
	}
	var out []LocRange
	for steps := 0; steps < 4*maxLocRanges; steps++ {
		lo, ok1 := r.uint(env.addrSize)
		hi, ok2 := r.uint(env.addrSize)
		if !ok1 || !ok2 || (lo == 0 && hi == 0) {
			return out
		}
		if lo == maxAddr {
			base = hi
			continue
		}
		if r.i+2 > len(r.b) {
			return out
		}
		n := int(binary.LittleEndian.Uint16(r.b[r.i:]))
		r.i += 2
		if n > maxLocExprLen || r.i+n > len(r.b) {
			return out
		}
		e := r.b[r.i : r.i+n]
		r.i += n
		if hi <= lo || base+lo > 0xFFFF || len(out) >= maxLocRanges {
			continue
		}
		ps, ok := evalLoc(e, size, env)
		if !ok {
			ps = []LocPiece{{Kind: PieceNone, Size: max(size, 1)}}
		}
		out = append(out, LocRange{Lo: uint32(base + lo), Hi: uint32(min(base+hi, 0x10000)), Pieces: ps})
	}
	return out
}
