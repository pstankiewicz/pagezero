package mcp

import (
	"fmt"

	"pagezero/internal/ide"
)

// The stack part of basic_heap: the 6502 stack ($0100-$01FF) of a stopped
// C64. BASIC V2 keeps its FOR and GOSUB frames in it, and a program that
// nests too deep stops with ?OUT OF MEMORY while the heap has room.
//
// A GOSUB frame (5 bytes, lowest address first, followed by the 2 bytes
// $E9 $A7 of the interpreter's own return address): token $8D, the line
// (CURLIN) low and high, the text pointer (TXTPTR) low and high. A FOR frame
// (18 bytes): token $81, the address of the loop variable's value low and
// high, the step (5 bytes), the sign of the step ($01 or $FF), the limit (5
// bytes), the line low and high and the text pointer (high byte first). The
// layout was read from a running VICE.

const (
	stackBase      = 0x0100
	stackBasicEnd  = 0xFB // the frames end below $01FB (the last frame byte is $01FA)
	forFrameSize   = 18
	gosubSize      = 5
	stackFramesMax = 60 // frames listed
	stackNameMax   = 16 // loop variable names looked up
	// The mark: the pattern fills $0110 up to the live stack minus a
	// margin. Below $0110 the tape and number conversion scratch lives.
	stackMarkFloor  = 0x10
	stackMarkMargin = 8
	stackMarkByte   = 0x55
	// stackLowFree is the free stack bytes under which a stop with
	// ?OUT OF MEMORY is blamed on the stack.
	stackLowFree = 16
)

type stackFrame struct {
	Kind    string // "for", "gosub"
	Offset  int    // low-page offset of the token
	Line    int    // the BASIC line the frame was made at; -1 direct mode
	VarPtr  int    // for: where the loop variable's value is
	StepNeg bool
}

func validLine(lo, hi byte) (int, bool) {
	if hi == 0xFF {
		return -1, true
	}
	n := int(hi)<<8 | int(lo)
	return n, n <= 63999
}

// frameAt parses the frame whose token is at offset i of the stack page,
// ending at or below limit; ok is false for anything that is no frame.
func frameAt(page []byte, i, limit int) (f stackFrame, size int, ok bool) {
	switch page[i] {
	case 0x8D:
		if i+gosubSize > limit {
			return f, 0, false
		}
		line, ok := validLine(page[i+1], page[i+2])
		if !ok || page[i+4] < 0x02 {
			return f, 0, false
		}
		// the GOSUB statement leaves the dispatcher's return address
		// ($A7E8 pushed, bytes E9 A7) above its frame
		size = gosubSize
		if i+gosubSize+2 <= limit && page[i+gosubSize] == 0xE9 && page[i+gosubSize+1] == 0xA7 {
			size += 2
		}
		return stackFrame{Kind: "gosub", Offset: i, Line: line}, size, true
	case 0x81:
		if i+forFrameSize > limit {
			return f, 0, false
		}
		line, ok := validLine(page[i+14], page[i+15])
		sign := page[i+8]
		ptr := int(page[i+2])<<8 | int(page[i+1])
		if !ok || page[i+16] < 0x02 || sign != 0x01 && sign != 0xFF || ptr < 0x0200 {
			return f, 0, false
		}
		return stackFrame{Kind: "for", Offset: i, Line: line, VarPtr: ptr, StepNeg: sign == 0xFF}, forFrameSize, true
	}
	return f, 0, false
}

// basicFrames finds the FOR and GOSUB frames in the stack page (256 bytes),
// innermost first. The frames end below $01FB and tile up to it, but below
// them the CPU keeps return addresses and temporaries, so the walk goes up
// from the stack pointer and takes the lowest start from which the frames
// fit exactly. ok is false when none does (the program is in the middle of
// a push, or the stack holds no BASIC). The walk is bounded: at most 256
// starts of at most 51 frames.
func basicFrames(page []byte, sp int) (frames []stackFrame, ok bool) {
	if len(page) < 0x100 || sp < 0 || sp > 0xFF {
		return nil, false
	}
	for start := sp + 1; start <= stackBasicEnd; start++ {
		var fs []stackFrame
		i := start
		for i < stackBasicEnd {
			f, n, good := frameAt(page, i, stackBasicEnd)
			if !good {
				break
			}
			fs = append(fs, f)
			i += n
		}
		if i == stackBasicEnd {
			return fs, true
		}
	}
	return nil, false
}

// stackReport builds the "stack" object for a stopped C64 with the stack
// pointer sp. basic says that BASIC V2 runs (the frames are read then).
// name gives the name bytes of a variable whose value is at ptr.
func stackReport(read func(addr uint16, n int) ([]byte, error), sp int, basic bool, name func(ptr int) (string, bool)) (map[string]any, error) {
	page, err := read(stackBase, 0x100)
	if err != nil {
		return nil, err
	}
	if len(page) < 0x100 {
		return nil, fmt.Errorf("short memory read")
	}
	free := sp + 1
	out := map[string]any{
		"sp": fmt.Sprintf("$%02X", sp), "used_bytes": 0xFF - sp, "free_bytes": free,
	}
	if free < stackLowFree {
		out["note"] = fmt.Sprintf("The CPU stack is nearly full (%d bytes free). A ?OUT OF MEMORY now comes from the stack (too many nested GOSUB or FOR, or a deep expression), not from the heap.", free)
	}
	if !basic {
		return out, nil
	}
	frames, ok := basicFrames(page, sp)
	out["frames_found"] = ok
	if !ok {
		out["frames_note"] = "The bytes above SP do not tile into FOR/GOSUB frames up to $01FB (the program is mid-push, or no BASIC runs)."
		return out, nil
	}
	list := []map[string]any{}
	nFor, nGosub, names := 0, 0, 0
	for _, f := range frames {
		if f.Kind == "for" {
			nFor++
		} else {
			nGosub++
		}
		if len(list) >= stackFramesMax {
			continue
		}
		m := map[string]any{"kind": f.Kind, "at": fmt.Sprintf("$%04X", stackBase+f.Offset)}
		if f.Line >= 0 {
			m["line"] = f.Line
		}
		if f.Kind == "for" {
			if f.StepNeg {
				m["step"] = "negative"
			}
			if names < stackNameMax && name != nil {
				names++
				if n, ok := name(f.VarPtr); ok {
					m["variable"] = n
				}
			}
		}
		list = append(list, m)
	}
	out["for_frames"], out["gosub_frames"] = nFor, nGosub
	out["frames"] = list // innermost first
	if len(frames) > len(list) {
		out["frames_cut"] = len(frames) - len(list)
	}
	return out, nil
}

// stackMark is a pattern fill of the unused stack (see markStack).
type stackMark struct {
	d        *ide.Debug
	restarts uint64
	lo, hi   int // the filled low-page offsets, inclusive
}

// markRange is the part of the stack below sp that markStack fills; ok is
// false when sp leaves no room.
func markRange(sp int) (lo, hi int, ok bool) {
	lo, hi = stackMarkFloor, sp-stackMarkMargin
	return lo, hi, hi >= lo+16
}

// lowWater reads the mark back: the deepest modified byte of the filled
// range gives the lowest stack pointer seen (an estimate: a byte the
// program wrote with the pattern value itself counts as untouched).
func lowWater(m *stackMark, page []byte) map[string]any {
	out := map[string]any{
		"mark_from": fmt.Sprintf("$%04X", stackBase+m.lo), "mark_to": fmt.Sprintf("$%04X", stackBase+m.hi),
		"estimate": true,
	}
	for i := m.lo; i <= m.hi && i < len(page); i++ {
		if page[i] != stackMarkByte {
			sp := i - 1
			out["lowest_sp"] = fmt.Sprintf("$%02X", sp)
			out["min_free_bytes"] = sp + 1
			if i == m.lo {
				out["note"] = fmt.Sprintf("The stack reached the lowest marked byte $%04X: it may have gone deeper.", stackBase+i)
			}
			return out
		}
	}
	out["lowest_sp"] = fmt.Sprintf("$%02X", m.hi)
	out["min_free_bytes"] = m.hi + 1
	out["note"] = fmt.Sprintf("The stack never went below $%04X since the mark.", stackBase+m.hi+1)
	return out
}
