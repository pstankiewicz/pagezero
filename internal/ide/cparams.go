package ide

import (
	"strings"

	"pagezero/internal/m6502"
)

// Parameters of oscar64 functions. The debug file names the zero-page cells
// of every parameter (P0 = $0D and up), but the compiler does not always pass
// them there: it can pass a lone parameter in the A and X registers, leave an
// unused one out, or give a parameter a cell the code never reads. There is no
// rule written down, so the function's code in memory is what tells. From it
// [analyzeCode] collects, for the zero-page cells and the registers A, X and Y:
// how each is first touched (read or written, in address order, up to the first
// branch for the registers), whether it is written anywhere, and whether the
// function calls anything. [placeParams] then says for each parameter whether
// a value can be shown, and the rules never guess:
//
//   - at the function's first instruction a cell holds the passed value when
//     the code reads it before writing it (every byte of the parameter);
//   - further in, the cell is still the parameter only when nothing in the
//     function writes it and the function calls nothing;
//   - a parameter whose cells the code does not read, and that is the only
//     such one, is in the registers when A (and X for two bytes) are what the
//     code reads first: its value is known at the first instruction only;
//   - anything else is "not available".

// maxCodeScan is how many bytes of a function are read for the analysis.
const maxCodeScan = 1024

// firstTouch says what a function's code does first with a cell or register.
type firstTouch uint8

const (
	touchNone  firstTouch = iota // not touched (up to the first branch, for a register)
	touchRead                    // read (also read-modify-write) before any write
	touchWrite                   // written before any read
)

// codeFacts is what the code of one function does with the zero page and the
// registers.
type codeFacts struct {
	cell    [256]firstTouch // first touch of each zero-page cell, in address order
	written [256]bool       // written anywhere in the function
	wild    bool            // an indexed zero-page access: any cell may be read or written
	calls   bool            // a JSR (or a JMP out of the function) is in it
	reg     [3]firstTouch   // A, X, Y until the first branch or call
	unsure  bool            // the scan met data or stopped early
	// writeEnd is, for each zero-page cell, the address after the first
	// instruction that writes it, if that is before the first branch, call or
	// return (0 when none does): where a prologue has set a register up (the
	// epilogue writes it again).
	writeEnd [256]uint16
	// indStores are the addresses after each store through a zero-page pointer
	// (STA, STX or STY (zp),Y) before the first branch, call or return, in
	// order: llvm-mos writes the arguments into their stack slots this way.
	indStores []uint16
}

const (
	regA = iota
	regX
	regY
)

// analyzeCode reads the instructions of a function (code, loaded at start).
func analyzeCode(code []byte, start uint16) codeFacts {
	var f codeFacts
	regOpen := true // still before the first branch, call or return
	ins := m6502.Disassemble(code, start, len(code), nil)
	for _, in := range ins {
		if in.Data || len(in.Text) < 3 {
			f.unsure = true
			break
		}
		mn := in.Text[:3]
		operand := ""
		if len(in.Text) > 4 {
			operand = in.Text[4:]
		}
		indexedX := strings.HasSuffix(operand, ",X") || strings.HasSuffix(operand, ",X)")
		indexedY := strings.HasSuffix(operand, ",Y")
		flow := false
		switch mn {
		case "JSR":
			f.calls, flow = true, true
		case "JMP":
			f.calls, flow = true, true // a jump out may be a call that never comes back
		case "RTS", "RTI", "BRK", "BCC", "BCS", "BEQ", "BNE", "BMI", "BPL", "BVC", "BVS":
			flow = true
		}

		// registers: reads first, then writes, only before the first branch
		if regOpen {
			read := func(r int) {
				if f.reg[r] == touchNone {
					f.reg[r] = touchRead
				}
			}
			write := func(r int) {
				if f.reg[r] == touchNone {
					f.reg[r] = touchWrite
				}
			}
			switch mn {
			case "STA", "ADC", "SBC", "AND", "ORA", "EOR", "CMP", "BIT", "PHA", "TAX", "TAY":
				read(regA)
			case "ASL", "LSR", "ROL", "ROR":
				if operand == "A" {
					read(regA)
				}
			}
			switch mn {
			case "STX", "CPX", "INX", "DEX", "TXA", "TXS":
				read(regX)
			}
			switch mn {
			case "STY", "CPY", "INY", "DEY", "TYA":
				read(regY)
			}
			if indexedX {
				read(regX)
			}
			if indexedY {
				read(regY)
			}
			switch mn {
			case "LDA", "TXA", "TYA", "PLA":
				write(regA)
			case "LDX", "TAX", "TSX":
				write(regX)
			case "LDY", "TAY":
				write(regY)
			}
			if flow {
				regOpen = false
			}
		}

		// zero-page cells
		if in.HasTarget && in.Target < 0x100 && !flow && operand != "" && operand[0] != '#' && !strings.HasPrefix(operand, "(") {
			c := in.Target
			if indexedX || indexedY {
				f.wild = true
				continue
			}
			var rd, wr bool
			switch mn {
			case "LDA", "LDX", "LDY", "ADC", "SBC", "AND", "ORA", "EOR", "CMP", "CPX", "CPY", "BIT":
				rd = true
			case "STA", "STX", "STY":
				wr = true
			case "INC", "DEC", "ASL", "LSR", "ROL", "ROR":
				rd, wr = true, true
			}
			if rd && f.cell[c] == touchNone {
				f.cell[c] = touchRead
			}
			if wr {
				if regOpen && f.writeEnd[c] == 0 {
					f.writeEnd[c] = in.Addr + uint16(in.Size)
				}
				if f.cell[c] == touchNone {
					f.cell[c] = touchWrite
				}
				f.written[c] = true
			}
		} else if strings.HasPrefix(operand, "(") && in.HasTarget && in.Target < 0x100 {
			if regOpen && (mn == "STA" || mn == "STX" || mn == "STY") && strings.HasSuffix(operand, "),Y") && len(f.indStores) < 64 {
				f.indStores = append(f.indStores, in.Addr+uint16(in.Size))
			}
			// a pointer in zero page: its two cells are read
			for c := in.Target; c <= in.Target+1 && c < 0x100; c++ {
				if f.cell[c] == touchNone {
					f.cell[c] = touchRead
				}
			}
		}
	}
	return f
}

// paramShown is what [placeParams] decides for one parameter.
type paramShown int

const (
	paramHidden  paramShown = iota // no row
	paramCells                     // the value is in the cells of the debug file
	paramRegs                      // the value is in A (and X) at the first instruction
	paramMissing                   // a row that says the value is not available
)

// placeParams decides for each parameter (size and first cell of each) of a
// function whether its value can be shown at this stop.
func placeParams(f *codeFacts, params []paramSlot, atEntry bool) []paramShown {
	out := make([]paramShown, len(params))
	unread := -1
	nUnread := 0
	for i, p := range params {
		if p.size < 1 || p.addr+p.size > 0x100 {
			out[i] = paramMissing
			continue
		}
		allRead := true
		for c := p.addr; c < p.addr+p.size; c++ {
			if f.cell[c] != touchRead {
				allRead = false
			}
		}
		switch {
		case allRead && f.wild:
			out[i] = paramMissing // an indexed access may have written it
		case allRead && atEntry:
			out[i] = paramCells
		case allRead:
			still := !f.calls && !f.unsure
			for c := p.addr; c < p.addr+p.size; c++ {
				if f.written[c] {
					still = false
				}
			}
			if still {
				out[i] = paramCells
			} else {
				out[i] = paramMissing
			}
		default:
			out[i] = paramMissing
			unread, nUnread = i, nUnread+1
		}
	}
	// A lone parameter whose cells the code does not read came in registers when
	// the code reads exactly A (one byte) or A and X (two bytes) first.
	if nUnread == 1 && atEntry && !f.unsure {
		p := params[unread]
		want := [3]firstTouch{}
		if p.size == 1 || p.size == 2 {
			want[regA] = touchRead
			if p.size == 2 {
				want[regX] = touchRead
			}
			got := f.reg
			for r := range got {
				if got[r] != touchRead {
					got[r] = touchNone
				}
			}
			if got == want {
				out[unread] = paramRegs
			}
		}
	}
	return out
}

// paramSlot is the place the debug file gives a parameter.
type paramSlot struct {
	addr, size int
}
