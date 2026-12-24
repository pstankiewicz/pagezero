package debugger

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/vice/binmon"
)

// State of the debugged machine.
type State int

// States. A session starts Running (the launcher lets VICE go) and ends
// Exited. While Stopped, VICE's monitor holds the CPU and the inspection
// calls (registers, memory, stack) answer from the stop.
const (
	Running State = iota
	Stopped
	Exited
)

func (s State) String() string {
	switch s {
	case Running:
		return "running"
	case Stopped:
		return "stopped"
	case Exited:
		return "exited"
	}
	return fmt.Sprintf("state(%d)", int(s))
}

// Reason is why the CPU stopped.
type Reason int

// Stop reasons.
const (
	ReasonOther      Reason = iota // stopped by something else (a command typed in VICE's monitor)
	ReasonPause                    // the user asked
	ReasonBreakpoint               // an execution breakpoint (or BASIC line breakpoint)
	ReasonWatchpoint               // a read/write/execute watchpoint
	ReasonStep                     // a step into, over or out finished
	ReasonRunTo                    // run to cursor arrived
	ReasonBRK                      // a BRK instruction entered the IRQ vector
	ReasonIRQ                      // IRQ entry
	ReasonNMI                      // NMI entry
	ReasonJAM                      // an illegal opcode locked the CPU
	ReasonRaster                   // a raster line (also: one frame)
	ReasonBasicLine                // a new BASIC line is about to run
	ReasonBasicError               // the BASIC interpreter raised an error
	ReasonStart                    // the program reached its start address
	ReasonBasicVar                 // a watched BASIC variable changed
	ReasonRewind                   // a rewind command arrived here (see StepBack)
)

var reasonNames = [...]string{
	"other", "pause", "breakpoint", "watchpoint", "step", "run to cursor", "BRK", "IRQ", "NMI",
	"JAM", "raster line", "BASIC line", "BASIC error", "program start", "BASIC variable", "rewind",
}

func (r Reason) String() string {
	if r >= 0 && int(r) < len(reasonNames) {
		return reasonNames[r]
	}
	return fmt.Sprintf("reason(%d)", int(r))
}

// Flags of the 6502 status register.
const (
	FlagC uint8 = 1 << iota
	FlagZ
	FlagI
	FlagD
	FlagB
	FlagU // unused, always 1
	FlagV
	FlagN
)

// Registers of the CPU (and the VIC's raster position) at a stop.
type Registers struct {
	A, X, Y, SP uint8
	PC          uint16
	P           uint8  // status flags, see FlagC...
	Port0       uint8  // $00, data direction of the 6510 port
	Port1       uint8  // $01, memory configuration
	Raster      uint16 // raster line (LIN), when the machine reports it
	Cycle       uint16 // cycle within the line (CYC)
	HasRaster   bool
	// The 45GS02 (MEGA65) has more: Z, the base page B (the high byte of
	// the zero page) and the high byte of the stack pointer, SPH. Has45GS02
	// says they are set; Port0 and Port1 are not reported then.
	Z, B      uint8
	SPH       uint8
	Has45GS02 bool
}

// FlagString renders P as NV-BDIZC, a letter set to lower case when the flag
// is clear (and "-" for the unused bit).
func (r Registers) FlagString() string {
	const names = "NV-BDIZC"
	out := make([]byte, 8)
	for i := 0; i < 8; i++ {
		bit := uint8(0x80) >> uint(i)
		switch {
		case names[i] == '-':
			out[i] = '-'
		case r.P&bit != 0:
			out[i] = names[i]
		default:
			out[i] = names[i] + 'a' - 'A'
		}
	}
	return string(out)
}

// RegChanged tells which registers differ from the previous stop.
type RegChanged struct {
	A, X, Y, SP, PC bool
	Flags           uint8 // bit mask of the flags that differ
	Z, B            bool  // the 45GS02's (SP covers SPH too)
}

// Any reports whether anything changed.
func (c RegChanged) Any() bool {
	return c.A || c.X || c.Y || c.SP || c.PC || c.Flags != 0 || c.Z || c.B
}

// Access describes the instruction that a watchpoint stopped after. VICE
// stops after a load or store, so the instruction ended at PC; it is found by
// decoding the bytes before PC, which is exact when the instruction ran
// straight into PC (not when a jump landed there).
type Access struct {
	PC    uint16 // address of the accessing instruction
	Addr  uint16 // the address it touched
	Write bool
	Read  bool
}

// Stop describes one stop of the CPU. It is immutable once published.
type Stop struct {
	Seq       uint64
	Reason    Reason
	PC        uint16
	Registers Registers
	Changed   RegChanged

	// Points are the ids of the breakpoints, watchpoints and logpoints whose
	// checkpoints fired in this stop and that were not ignored.
	Points []int
	Access *Access // for a watchpoint stop, when found

	// Source position of PC (through the Lines of the session) when known.
	File    string
	Line    int
	HasLine bool

	// For ReasonBasicLine and ReasonBasicError: the BASIC line being run, as
	// the interpreter reports it, and (on an error) its number and text.
	BasicLine  int
	BasicError int
	BasicText  string
	// For ReasonIRQ, ReasonNMI and ReasonBRK: where the interrupted code
	// resumes (BRK: the address of the BRK instruction).
	InterruptedPC uint16

	// Cycle counter (a text monitor must be configured, see Options.Clock).
	// Cycles is the stopwatch at the stop, CyclesSince the cycles since the
	// previous stop (HasSince: there was one with a count, and the stopwatch
	// was not reset between them).
	Cycles      uint64
	CyclesSince uint64
	HasCycles   bool
	HasSince    bool

	// Space is the CPU the stop is shown for: the computer, or the drive
	// that is the session's target (see drive.go). With HasDrive, Drive holds
	// that drive's registers (Registers stays the computer's), DriveChanged
	// what changed since the drive's previous stop, and File and Line are
	// the drive code's line.
	Space        binmon.MemSpace
	Drive        Registers
	DriveChanged RegChanged
	HasDrive     bool
	// With HasDrive: the computer's source line at the same stop (where
	// Registers.PC is), so that both CPUs' positions can be shown.
	HostFile    string
	HostLine    int
	HasHostLine bool
}

// EventKind distinguishes the events of a session.
type EventKind int

// Event kinds.
const (
	EventStopped EventKind = iota // Stop is set
	EventResumed
	EventExited // Err says why (nil: the user closed VICE)
	EventLog    // a logpoint fired: Message
	EventError  // a non-fatal problem inside the session
	EventPointsChanged
)

// Event is what a session reports on [Session.Events].
type Event struct {
	Kind    EventKind
	State   State
	Stop    *Stop
	Message string // EventLog: the formatted text
	PointID int    // EventLog: the logpoint
	Err     error
}

// Errors of the session.
var (
	ErrNotStopped  = errors.New("debugger: the program is running")
	ErrNotRunning  = errors.New("debugger: the program is not running")
	ErrExited      = errors.New("debugger: the emulator has exited")
	ErrNoCode      = errors.New("debugger: no code at that line")
	ErrNoSuchPoint = errors.New("debugger: no such breakpoint")
	ErrUnsupported = errors.New("debugger: not supported by this machine or VICE version")
	// ErrNotBuiltin is matched (errors.Is) by what the built-in emulator's
	// debugger does not do; it is also ErrUnsupported.
	ErrNotBuiltin = errors.New("debugger: not available on the built-in emulator")
	ErrNoLines    = errors.New("debugger: no line information")
	ErrNoBasic    = errors.New("debugger: not in the BASIC interpreter")
	// ErrNoHalt: VICE did not halt the CPU when asked to, again and again.
	ErrNoHalt = errors.New("debugger: VICE does not stop")
)

// Lines maps source lines to code addresses and back. The package that reads
// the build's debug information implements it. For BASIC programs the same
// interface is used with BASIC line numbers in place of addresses (see
// [Options.BasicLines]).
type Lines interface {
	// AddrsOf returns the addresses of the code generated for a source line;
	// none when the line has no code.
	AddrsOf(file string, line int) []uint16
	// LineAt returns the source line that the address belongs to.
	LineAt(addr uint16) (file string, line int, ok bool)
}

// Decoder knows the length of 6502 instructions.
type Decoder interface {
	// Len is the length in bytes (1 to 3) of the instruction with opcode op.
	Len(op byte) int
}

func hex4(v uint16) string { return fmt.Sprintf("$%04x", v) }

func joinInts(v []int) string {
	var sb strings.Builder
	for i, n := range v {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprint(&sb, n)
	}
	return sb.String()
}
