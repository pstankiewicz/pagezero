package mcassist

import (
	"fmt"
	"strings"
)

// Explaining a run time error of a machine code program: the watch of the
// run (debugger.WatchMachine) says what the CPU did and where; the source
// and the assistant's own checks give the line's fixes.

// RuntimeKind says how the program went wrong; the numbers are those of
// debugger.MachineKind.
type RuntimeKind uint8

// The kinds of run time errors.
const (
	RTJam RuntimeKind = iota + 1
	RTBrk
	RTStackOver
	RTStackUnder
	RTBadJump
	RTBadReturn
	RTIOExec
)

// Codes of the findings made from a run time error.
const (
	CodeRTJam        = "mc-rt-jam"
	CodeRTBrk        = "mc-rt-brk"
	CodeRTStackOver  = "mc-rt-stack-over"
	CodeRTStackUnder = "mc-rt-stack-under"
	CodeRTBadJump    = "mc-rt-bad-jump"
	CodeRTBadReturn  = "mc-rt-bad-return"
	CodeRTIOExec     = "mc-rt-io-exec"
)

// maxStackShown bounds the bytes of the stack an explanation lists.
const maxStackShown = 16

// RuntimeError is what the watch saw. Label names the PC as the source
// does ("main+3"); it may be empty.
type RuntimeError struct {
	Kind        RuntimeKind
	PC          int
	Opcode      byte
	A, X, Y, SP uint8
	Flags       uint8
	Stack       []byte // the top of the stack, lowest address first
	Caller      int    // the address of the JSR that led here, -1 unknown
	Label       string
}

// IsRuntimeCode reports a code of a finding made from a run time error.
func IsRuntimeCode(code string) bool { return strings.HasPrefix(code, "mc-rt-") }

// ExplainRuntime explains an error of a program whose source is src (an
// assembler source when asmSource, else C; the fixes come only from the
// assembler checks). line is the 0-based source line the error is shown at,
// -1 for none. The strings are the values of the registers and of the stack
// for the help panel.
func ExplainRuntime(src []byte, asmSource bool, opt AsmOptions, e RuntimeError, line int) (Finding, []string) {
	loc := e.Label
	if loc == "" {
		loc = hex4(e.PC)
	}
	var f Finding
	switch e.Kind {
	case RTJam:
		f = mk(line, 0, -1, Error, CodeRTJam, "mcrt_jam", "mcrt_why_jam", "", loc, strings.TrimPrefix(hex2(int(e.Opcode)), "$"))
	case RTBrk:
		f = mk(line, 0, -1, Error, CodeRTBrk, "mcrt_brk", "mcrt_why_brk", "", loc)
	case RTStackOver:
		f = mk(line, 0, -1, Error, CodeRTStackOver, "mcrt_stack_over", "mcrt_why_stack", "", loc, strings.TrimPrefix(hex2(int(e.SP)), "$"))
	case RTStackUnder:
		f = mk(line, 0, -1, Error, CodeRTStackUnder, "mcrt_stack_under", "mcrt_why_under", "", loc, strings.TrimPrefix(hex2(int(e.SP)), "$"))
	case RTBadReturn:
		f = mk(line, 0, -1, Error, CodeRTBadReturn, "mcrt_bad_rts", "mcrt_why_bad_jump", "", hex4(e.PC))
	case RTIOExec:
		f = mk(line, 0, -1, Error, CodeRTIOExec, "mcrt_io_exec", "mcrt_why_io", "", hex4(e.PC))
		f.Addr = e.PC
	default:
		f = mk(line, 0, -1, Error, CodeRTBadJump, "mcrt_bad_jump", "mcrt_why_bad_jump", "", hex4(e.PC))
	}
	if asmSource && len(src) > 0 && line >= 0 {
		var want string
		switch e.Kind {
		case RTJam, RTBrk, RTBadJump, RTBadReturn:
			want = CodeNoRTS // a routine that ran on into data or empty memory
		}
		if want != "" {
			for _, s := range Asm(src, opt) {
				if s.Code == want {
					f.Fixes = append(f.Fixes, s.Fixes...)
					if len(f.Fixes) >= 3 {
						break
					}
				}
			}
		}
	}
	vars := []string{
		fmt.Sprintf("A = %s  X = %s  Y = %s", hex2(int(e.A)), hex2(int(e.X)), hex2(int(e.Y))),
		fmt.Sprintf("SP = %s  P = %s", hex2(int(e.SP)), flagText(e.Flags)),
		"PC = " + hex4(e.PC),
	}
	if e.Caller >= 0 {
		vars = append(vars, "JSR at "+hex4(e.Caller))
	}
	if n := len(e.Stack); n > 0 {
		var b strings.Builder
		b.WriteString("stack:")
		for i, v := range e.Stack {
			if i >= maxStackShown {
				break
			}
			b.WriteString(" " + hex2(int(v)))
		}
		vars = append(vars, b.String())
	}
	return f, vars
}

// flagText writes the status register as NV-BDIZC, a letter for a set flag
// and a dot for a clear one.
func flagText(p uint8) string {
	const names = "NV-BDIZC"
	b := make([]byte, 8)
	for i := 0; i < 8; i++ {
		if p&(0x80>>uint(i)) != 0 {
			b[i] = names[i]
		} else {
			b[i] = '.'
		}
	}
	return string(b)
}
