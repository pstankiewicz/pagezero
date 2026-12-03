package debugger

// A small 6502 instruction classifier: the length of every opcode (the
// debugger steps over JSR with it) and, for the opcodes that touch memory,
// the addressing mode and whether they load, store or read-modify-write (to
// tell which instruction a watchpoint stopped after). It covers the
// undocumented opcodes with their usual lengths. It is deliberately not a
// disassembler: the m6502 package owns mnemonics and cycle counts.

type addrMode uint8

const (
	modeImp addrMode = iota // implied, accumulator, or no operand
	modeImm
	modeZP
	modeZPX
	modeZPY
	modeAbs
	modeAbsX
	modeAbsY
	modeInd // JMP (abs)
	modeIndX
	modeIndY
	modeRel
)

type accessClass uint8

const (
	accNone accessClass = iota // no data access (or only the stack)
	accLoad
	accStore
	accRMW
)

func modeLen(m addrMode) int {
	switch m {
	case modeImp:
		return 1
	case modeAbs, modeAbsX, modeAbsY, modeInd:
		return 3
	}
	return 2
}

// classify derives the addressing mode and access class from the bit pattern
// of the opcode (aaabbbcc).
func classify(op byte) (addrMode, accessClass) {
	aaa, bbb, cc := op>>5, (op>>2)&7, op&3
	switch op {
	case 0x00, 0x40, 0x60: // BRK, RTI, RTS
		return modeImp, accNone
	case 0x20, 0x4C: // JSR, JMP abs
		return modeAbs, accNone
	case 0x6C:
		return modeInd, accNone
	}
	switch cc {
	case 1:
		modes := [8]addrMode{modeIndX, modeZP, modeImm, modeAbs, modeIndY, modeZPX, modeAbsY, modeAbsX}
		m := modes[bbb]
		switch {
		case m == modeImm:
			return m, accNone
		case aaa == 4:
			return m, accStore
		}
		return m, accLoad
	case 2:
		switch bbb {
		case 0:
			if aaa >= 4 { // LDX #, NOP #
				return modeImm, accNone
			}
			return modeImp, accNone // JAM
		case 2, 4, 6:
			return modeImp, accNone // ASL A.., TXA/TAX.., JAM, TXS/TSX/NOP
		}
		m := map[byte]addrMode{1: modeZP, 3: modeAbs, 5: modeZPX, 7: modeAbsX}[bbb]
		if aaa == 4 || aaa == 5 {
			if m == modeZPX {
				m = modeZPY
			}
			if m == modeAbsX {
				m = modeAbsY
			}
		}
		switch aaa {
		case 4:
			return m, accStore
		case 5:
			return m, accLoad
		}
		return m, accRMW
	case 0:
		switch bbb {
		case 0:
			return modeImm, accNone
		case 2, 6:
			return modeImp, accNone
		case 4:
			return modeRel, accNone
		}
		m := map[byte]addrMode{1: modeZP, 3: modeAbs, 5: modeZPX, 7: modeAbsX}[bbb]
		if aaa == 4 {
			return m, accStore // STY, SHY
		}
		return m, accLoad // BIT, LDY, CPY, CPX, NOP
	}
	// cc == 3: the undocumented read-modify-write family and its relatives.
	modes := [8]addrMode{modeIndX, modeZP, modeImm, modeAbs, modeIndY, modeZPX, modeAbsY, modeAbsX}
	m := modes[bbb]
	if (aaa == 4 || aaa == 5) && m == modeZPX {
		m = modeZPY
	}
	if aaa == 5 && m == modeAbsX {
		m = modeAbsY
	}
	if aaa == 4 && m == modeAbsX {
		m = modeAbsY
	}
	switch {
	case m == modeImm:
		return m, accNone
	case aaa == 4:
		return m, accStore
	case aaa == 5:
		return m, accLoad
	}
	return m, accRMW
}

// DefaultDecoder is the Decoder used when Options.Decoder is nil.
type DefaultDecoder struct{}

// Len implements [Decoder]. BRK counts as one byte (the opcode itself).
func (DefaultDecoder) Len(op byte) int {
	m, _ := classify(op)
	return modeLen(m)
}

// effective computes the address an instruction at the stop accessed, from its
// operand bytes and the register values after it ran. zp reads a zero page
// byte for the indirect modes (zero page wraps).
func effective(m addrMode, operand []byte, x, y uint8, zp func(uint8) (uint8, bool)) (uint16, bool) {
	switch m {
	case modeZP:
		return uint16(operand[0]), true
	case modeZPX:
		return uint16(operand[0] + x), true
	case modeZPY:
		return uint16(operand[0] + y), true
	case modeAbs:
		return uint16(operand[0]) | uint16(operand[1])<<8, true
	case modeAbsX:
		return (uint16(operand[0]) | uint16(operand[1])<<8) + uint16(x), true
	case modeAbsY:
		return (uint16(operand[0]) | uint16(operand[1])<<8) + uint16(y), true
	case modeIndX, modeIndY:
		p := operand[0]
		if m == modeIndX {
			p += x
		}
		lo, ok1 := zp(p)
		hi, ok2 := zp(p + 1)
		if !ok1 || !ok2 {
			return 0, false
		}
		a := uint16(lo) | uint16(hi)<<8
		if m == modeIndY {
			a += uint16(y)
		}
		return a, true
	}
	return 0, false
}
