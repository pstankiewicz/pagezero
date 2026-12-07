package ide

import (
	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
)

// maxFrameScan bounds the code read to find the epilogue of an oscar64 function.
const maxFrameScan = 16 << 10

// oscarFrame says when the stack locals of an oscar64 function can be read.
// oscar64 keeps a software stack pointer (or, in a function with a large
// frame, a frame pointer) in a zero-page pair, reg; the debug file gives each
// local as an offset from it. The function's prologue lowers the pointer, so
// a local is right only from the first instruction of the first source line
// (f.Body) on, and not in the epilogue, which gives the pointer back: after
// the first write to reg (or reg+1) behind the body start, up to the last
// return of the function, nothing is shown. The code must be read in full and
// without data bytes; otherwise nothing is proved and no local is shown.
func oscarFrame(code []byte, f debuginfo.Function, reg uint16, whole bool) frameState {
	if !whole || reg == 0 || reg >= 0xFF || f.Body <= f.Start {
		return frameState{}
	}
	var gaps [][2]uint16
	gapFrom := uint32(0) // after the first write of the pair behind the body start
	for _, in := range m6502.Disassemble(code, f.Start, len(code), nil) {
		if in.Data || len(in.Text) < 3 {
			return frameState{}
		}
		next := uint32(in.Addr) + uint32(in.Size)
		mn := in.Text[:3]
		if in.Addr < f.Body {
			continue
		}
		if mn == "RTS" && gapFrom != 0 {
			if next > 0xFFFF {
				return frameState{}
			}
			gaps = append(gaps, [2]uint16{uint16(gapFrom), uint16(next)})
			gapFrom = 0
			continue
		}
		if !in.HasTarget || in.Target > 0xFF || len(in.Text) < 5 {
			continue
		}
		if op := in.Text[4:]; op[0] == '#' || op[0] == '(' {
			continue
		}
		switch mn {
		case "STA", "STX", "STY", "INC", "DEC", "ASL", "LSR", "ROL", "ROR":
			if (in.Target == reg || in.Target == reg+1) && gapFrom == 0 {
				gapFrom = next
			}
		}
	}
	if gapFrom != 0 {
		return frameState{} // the pointer is changed and no return follows
	}
	return frameState{known: true, locals: f.Body, params: f.Body, paramsKnow: true, gaps: gaps}
}
