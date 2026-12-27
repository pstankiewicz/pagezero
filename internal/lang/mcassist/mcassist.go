// Package mcassist is the machine code assistant: the checks that guide a
// programmer of 6502 assembler and of C while the text is typed, and the
// explanation of what goes wrong when the program runs. It is the sibling of
// the BASIC assistant (internal/lang/basic): a finding is the same value
// (basic.Finding, with the message key, the reason, the help topic and the
// quick fixes), so the editor, the Problems panel and the Quick Fix menu
// treat both alike.
//
// Everything is made of hand-written scanners that are linear in the size of
// the source, and the larger walks are bounded. A check that cannot be sure
// stays silent or says "may": a false alarm costs more trust than a missed
// one. No regular expressions.
package mcassist

import (
	"fmt"
	"sort"

	"pagezero/internal/lang/basic"
)

// The types of a finding are those of the BASIC assistant.
type (
	// Finding is a diagnostic with its reason, help topic and quick fixes.
	Finding = basic.Finding
	// Fix is a quick fix.
	Fix = basic.Fix
	// Edit replaces a stretch of the source.
	Edit = basic.Edit
	// Severity ranks a finding.
	Severity = basic.Severity
)

// Severities.
const (
	Error   = basic.Error
	Warning = basic.Warning
	Info    = basic.Info
)

// Limits of the assistant.
const (
	// MaxBytes is the largest source the checks read; a longer one gets no
	// findings.
	MaxBytes = 1 << 20
	// MaxFindings bounds the findings of one source, so that a pasted
	// table of bad lines cannot flood the panel.
	MaxFindings = 500
	// maxBodyLines bounds how far a check follows a routine from its label.
	maxBodyLines = 400
)

// Codes of the findings of assembler sources.
const (
	CodeBranchRange   = "mc-branch-range"   // a branch farther than -128..+127
	CodeImm16         = "mc-imm-16bit"      // #$1234
	CodeMissingHash   = "mc-missing-hash"   // lda 5 where lda #5 was meant
	CodeZPPointerFF   = "mc-zp-pointer-ff"  // (zp),y at $FF wraps inside the zero page
	CodeZPPointerBig  = "mc-zp-pointer-big" // (zp),y with an address above $FF
	CodeJmpIndirect   = "mc-jmp-indirect"   // JMP ($xxFF)
	CodeAbsForZP      = "mc-abs-for-zp"     // $0020 where $20 is shorter
	CodeWriteReadOnly = "mc-write-readonly" // a store to a read-only register
	CodeWriteUnused   = "mc-write-unused"   // a store where no register is
	CodeWriteROM      = "mc-write-rom"      // a store under a ROM
	CodeNoRTS         = "mc-no-rts"         // a subroutine that runs on
	CodeDupLabel      = "mc-dup-label"      // a label defined twice
	CodeUndefLabel    = "mc-undef-label"    // a label that is not defined
	CodeUnreachable   = "mc-unreachable"    // code after JMP, RTS or RTI
	CodeIRQSave       = "mc-irq-save"       // a handler that does not save a register
	CodeIRQAckVIC     = "mc-irq-ack-vic"    // no write to $D019
	CodeIRQAckCIA     = "mc-irq-ack-cia"    // no read of $DC0D
	CodeIRQRTI        = "mc-irq-rti"        // RTI at the end of a KERNAL IRQ hook
	CodeStack         = "mc-stack"          // PHA without PLA
	CodeSMC           = "mc-smc"            // a store into the middle of an instruction
	CodeIllegal       = "mc-illegal"        // an undocumented opcode the assembler refuses
	CodeSegment       = "mc-segment"        // a segment under the BASIC ROM or I/O
	CodeNoOrigin      = "mc-no-origin"      // code or data before any start address
)

// Codes of the findings of C sources.
const (
	CodeCVolatile = "mc-c-volatile" // a pointer to hardware without volatile
	CodeCLocal    = "mc-c-local"    // a large local array
	CodeCLoop     = "mc-c-loop"     // an int counter where unsigned char does
	CodeCWrite    = "mc-c-write"    // an assignment to a read-only register or ROM
)

// english is the text of every message the assistant makes, by the key the
// UI translates. Each %s is one of the finding's Args in order. It is the
// fallback of the callers that have no translation (tests).
var english = map[string]string{
	// assembler
	"mc_branch_range":   "%s %s: the target is at least %s bytes away, but a branch reaches only -128 to +127",
	"mc_imm_16bit":      "#%s has the value %s, more than one byte: an immediate operand holds 0 to 255",
	"mc_missing_hash":   "%s %s reads the memory at that address; to load the number itself write #%s",
	"mc_zp_pointer_ff":  "(%s) is at $FF: the pointer's high byte comes from $00, not from the next page",
	"mc_zp_pointer_big": "(%s) must be on the zero page, but %s is above $FF",
	"mc_jmp_indirect":   "JMP (%s) with the pointer at the end of a page: the 6502 reads the high byte from the start of the same page",
	"mc_abs_for_zp":     "%s is written as an absolute address, but it is on the zero page: %s is one byte shorter and one cycle faster",
	"mc_write_readonly": "%s writes %s (%s), a read-only register: the write does nothing",
	"mc_write_unused":   "%s writes %s, where the chip has no register: the write does nothing",
	"mc_write_rom":      "%s writes %s, under the %s ROM: the byte goes to the RAM below, and a read gives the ROM unless it is switched off with $01",
	"mc_no_rts":         "%s is called with JSR but runs on into %s without an RTS",
	"mc_dup_label":      "%s is defined again (first on line %s)",
	"mc_undef_label":    "%s is not defined in this file",
	"mc_scope_include":  "Names are not checked for undefined labels: the include %s was not found. Build first if a tool writes it, or fix the path.",
	"mc_scope_unread":   "Names are not checked for undefined labels: %s could not be read.",
	"mc_scope_limit":    "Names are not checked for undefined labels: the target has more than %s files. Split it into smaller targets to check them.",
	"mc_scope_cut":      "Names are not checked for undefined labels: a file has more than %s includes. Split it or include less per file.",
	"mc_unreachable":    "this line follows %s with no label in between: nothing can run it",
	"mc_irq_save":       "the interrupt handler %s changes %s without saving it: the interrupted code finds it changed",
	"mc_irq_ack_vic":    "the interrupt handler %s never writes $D019: the raster interrupt is not acknowledged and fires again at once",
	"mc_irq_ack_cia":    "the interrupt handler %s never reads $DC0D: the CIA interrupt is not acknowledged and fires again at once",
	"mc_irq_rti":        "%s is called by the KERNAL's IRQ routine, which has pushed A, X and Y: RTI leaves them on the stack",
	"mc_stack":          "%s pushes more bytes than it pulls (by %s) before it returns: the return address is taken from the wrong place",
	"mc_smc":            "%s changes byte %s of the instruction at %s, which is not an operand byte",
	"mc_illegal":        "%s is an undocumented opcode, and %s does not assemble it in its default mode",
	"mc_no_origin":      "no start address: the first instruction or byte has no address to go to",
	"mc_segment_basic":  "code at %s lies under the BASIC ROM ($A000-$BFFF): the CPU sees the ROM there unless it is switched out with $01",
	"mc_segment_io":     "code at %s lies under the I/O area ($D000-$DFFF): the CPU sees the chips there unless they are switched out with $01",
	"mc_segment_kernal": "code at %s lies under the KERNAL ROM ($E000-$FFFF): the CPU sees the ROM there unless it is switched out with $01",
	"mc_segment_cross":  "the code from %s reaches %s, over the %s",
	// C
	"mc_c_volatile": "the pointer to %s (a hardware register) is not volatile: the compiler may drop, merge or reorder the accesses",
	"mc_c_local":    "the local array %s takes %s bytes: the C stack is small and an offset beyond 255 makes the code slow",
	"mc_c_loop":     "the loop counter %s is an int: unsigned char is faster and smaller on the 6502, and the loop ends at %s",
	"mc_c_write":    "%s: the write to %s (%s) does nothing",

	// reasons
	"mc_why_branch":   "A branch holds one signed byte: it reaches 128 bytes back and 127 forward. Farther, branch the other way around a JMP.",
	"mc_why_imm":      "An operand with # is the value itself and is one byte. # with < takes the low byte of a value, # with > the high byte.",
	"mc_why_hash":     "Without # the operand is an address: the CPU reads the memory there instead of using the number.",
	"mc_why_zp_wrap":  "A zero page pointer is read from two bytes of the zero page; at $FF the second byte is $00, not $0100.",
	"mc_why_zp_need":  "(zp),Y and (zp,X) take their pointer from the zero page, so the address must be $00 to $FF.",
	"mc_why_jmp_ind":  "The 6502 does not carry into the high byte of the address when it reads the pointer of JMP (addr): at $xxFF it takes the high byte from $xx00.",
	"mc_why_zp_short": "The zero page form of an instruction is one byte shorter and one cycle faster than the absolute form.",
	"mc_why_readonly": "Some chip registers only report a state; writing them changes nothing.",
	"mc_why_rom":      "The ROMs cover RAM at $A000, $D000 and $E000. A write goes to the RAM below, a read sees the ROM until $01 switches it off.",
	"mc_why_rts":      "JSR pushes a return address and only RTS takes it back. Without it the CPU runs on into whatever follows.",
	"mc_why_labels":   "A name stands for one address: the assembler stops at the second definition, and a name that is never defined has no address.",
	"mc_why_dead":     "After JMP, RTS or RTI the CPU never reaches the next instruction by itself; only a jump to a label there can.",
	"mc_why_irq_save": "An interrupt can come between any two instructions of the main program, which does not expect A, X or Y to change.",
	"mc_why_irq_ack":  "The chip keeps asking for the interrupt until the program acknowledges it: $D019 for the raster, $DC0D for the CIA timers.",
	"mc_why_irq_rti":  "The KERNAL pushes A, X and Y before it calls the hook; $EA81 pulls them and ends with RTI.",
	"mc_why_stack":    "RTS takes the top two bytes of the stack as the return address, so what the routine pushed must be pulled first.",
	"mc_why_smc":      "Code that changes its own operands patches the bytes after the opcode; a store at the opcode or past the instruction changes another instruction.",
	"mc_why_origin":   "The assembler places code at the program counter, and it has no value until the program sets it (for example *= $c000, where SYS 49152 starts it).",
	"mc_why_illegal":  "An assembler knows the undocumented opcodes only when a CPU directive asks for a 6502 with them.",
	"mc_why_segment":  "RAM under a ROM or the I/O area is reached only after a change of $01; code placed there does not run by itself.",
	"mc_why_c_vol":    "volatile tells the compiler that a read or a write has an effect of its own, so it may not remove or merge it.",
	"mc_why_c_local":  "The C stack of cc65 holds 2 KB by default; llvm-mos and oscar64 have small stacks too, and local data past offset 255 needs slow code.",
	"mc_why_c_loop":   "The 6502 works on bytes: a 16 bit counter costs about twice the code and time of an 8 bit one.",

	// fixes
	"mc_fix_far_branch": "Branch the other way (%s) around a JMP to %s",
	"mc_fix_imm_lo":     "Use #<%s (the low byte)",
	"mc_fix_imm_hi":     "Use #>%s (the high byte)",
	"mc_fix_hash":       "Write #%s",
	"mc_fix_zp":         "Write %s",
	"mc_fix_add_rts":    "Add RTS at the end of %s",
	"mc_fix_label":      "Change to %s",
	"mc_fix_ack_vic":    "Add ASL $D019 before the end of the handler",
	"mc_fix_ea81":       "End with JMP $EA81 instead of RTI",
	"mc_fix_origin":     "Add %s at the top",
	"mc_fix_cpu":        "Add %s at the top",
	"mc_fix_volatile":   "Add volatile",
	"mc_fix_static":     "Make %s static",
	"mc_fix_uchar":      "Use unsigned char",

	// run time errors (runtime.go)
	"mcrt_jam":          "the CPU locked up at %s: the JAM opcode $%s was executed",
	"mcrt_brk":          "BRK executed at %s: the program ran into a zero byte",
	"mcrt_stack_over":   "stack overflow near %s: the stack pointer is down to $%s of the 256 bytes",
	"mcrt_stack_under":  "stack underflow near %s: more was pulled than pushed (SP wrapped to $%s)",
	"mcrt_bad_jump":     "the CPU jumped to %s, memory the program never loaded or wrote",
	"mcrt_bad_rts":      "an RTS or RTI returned to %s, memory the program never loaded or wrote",
	"mcrt_io_exec":      "the CPU runs code in the I/O area at %s: those bytes are chip registers",
	"mcrt_why_jam":      "JAM (KIL) opcodes lock the CPU until a reset. The program ran into data, or into an address that holds none of its code.",
	"mcrt_why_brk":      "A zero byte is BRK: it enters the interrupt routine, which restarts BASIC. The program most likely ran past the end of its code into empty memory.",
	"mcrt_why_stack":    "The 6502 stack has 256 bytes at $0100 to $01FF. Deep or unbalanced recursion, or a PHA without its PLA in a loop, fills it, and a pointer that wraps overwrites the oldest return addresses.",
	"mcrt_why_under":    "The stack pointer wrapped past $FF: a PLA, PLP, RTS or RTI took more than the program had pushed, so it returns to garbage.",
	"mcrt_why_bad_jump": "Only the bytes of the program (and ROMs) hold code; a jump or a return to any other address runs what happens to be there.",
	"mcrt_why_io":       "With the I/O area switched in, $D000 to $DFFF are chip registers, not code: running there does unpredictable things.",
}

// Keys lists every message key of the assistant, sorted, for the tests that
// check the UI has a translation for each.
func Keys() []string {
	out := make([]string, 0, len(english))
	for k := range english {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// MessageText returns the English text of a message key with its arguments.
func MessageText(key string, args ...string) string {
	if len(args) == 0 {
		return english[key]
	}
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = a
	}
	return fmt.Sprintf(english[key], vals...)
}

// mk builds a finding at a place of a line: columns are bytes of the line,
// 0-based; end is the column after the last byte.
func mk(line, col, end int, sev Severity, code, key, why, help string, args ...string) Finding {
	f := Finding{
		Diagnostic: basic.Diagnostic{Line: line, Col: col, End: end, Severity: sev, Code: code,
			Message: MessageText(key, args...), Key: key, Args: args},
		WhyKey: why, Help: help, Addr: -1,
	}
	if why != "" {
		f.Why = MessageText(why)
	}
	return f
}

// newFix builds a fix from its message key and the edits.
func newFix(key string, edits []Edit, args ...string) Fix {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].Start < edits[j].Start })
	return Fix{Key: key, Args: args, Title: MessageText(key, args...), Edits: edits}
}

func sortFindings(out []Finding) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Col < out[j].Col
	})
}

// finish sorts the findings and keeps the first MaxFindings.
func finish(out []Finding) []Finding {
	sortFindings(out)
	if len(out) > MaxFindings {
		out = out[:MaxFindings]
	}
	return out
}

// hex4 writes a value as $XXXX.
func hex4(v int) string { return fmt.Sprintf("$%04X", v&0xFFFF) }

// hex2 writes a value as $XX.
func hex2(v int) string { return fmt.Sprintf("$%02X", v&0xFF) }
