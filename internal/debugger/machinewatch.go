package debugger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"pagezero/internal/vice/binmon"
)

// The machine code watch: what a plain run (no debug session) of an
// assembler or C program needs to report the ways a 6502 program goes wrong
// at run time. Like the BASIC watch it is light: a few checkpoints, no
// breakpoints, no history. The CPU stops at a checkpoint, the watch reads
// the registers and a little memory, decides whether it is an error, and
// lets the program go on.
//
//	JAM            VICE's jam event: the CPU is locked, nothing to resume
//	BRK            a checkpoint in the KERNAL's BRK/RESTORE routine ($FE66);
//	               the B flag of the pushed status tells BRK from RESTORE
//	stack          a store checkpoint in the lowest bytes of the stack page
//	               while SP is low (overflow), and a load checkpoint at $0100
//	               while SP is about to wrap (underflow)
//	bad jump       execute checkpoints over the RAM the program did not load;
//	               a hit counts only when the bytes there are still what they
//	               were before the program started
//	I/O execution  an execute checkpoint over $D000-$DFFF; a hit counts only
//	               when $01 shows the I/O area
//
// Everything read from VICE is bounded and checked.

// MachineKind says how a machine code program went wrong.
type MachineKind uint8

// The kinds of run time errors of a machine code program.
const (
	MachineJAM MachineKind = iota + 1
	MachineBRK
	MachineStackOver
	MachineStackUnder
	MachineBadJump
	MachineBadReturn
	MachineIOExec
)

// MachineEvent is one error the watch saw.
type MachineEvent struct {
	Kind        MachineKind
	PC          uint16 // where the CPU was (of BRK: the BRK instruction)
	Opcode      byte
	A, X, Y, SP uint8
	Flags       uint8
	Stack       []byte // the top of the stack, lowest address first, at most MaxMachineStack bytes
	Caller      int    // the address a JSR came from (return address - 2), -1 unknown
	// From is the address of the instruction that led to a jump, return or
	// execution in I/O space (a JMP, JSR, RTS, RTI, ...), from the CPU history
	// of VICE; -1 when unknown.
	From          int
	StackPointers bool // Stack holds data
}

// MaxMachineStack bounds MachineEvent.Stack.
const MaxMachineStack = 16

// MachineWatchOptions configure a machine code watch.
type MachineWatchOptions struct {
	// Loaded are the address ranges [Lo, Hi] the program puts in memory;
	// jumping elsewhere in RAM is an error.
	Loaded [][2]uint16
	// Notify is called (from the watch's goroutine) for every error.
	Notify func(MachineEvent)
	// CallTimeout bounds each command; default 5 s.
	CallTimeout time.Duration
	// Lock, when set, is held while a stop at a checkpoint is handled, up to
	// the Resume (see BasicWatchOptions.Lock). A stop that is not the
	// watch's own (another job's command) is looked at without it, because
	// that job holds it.
	Lock sync.Locker
}

const (
	// stackLow is the SP at or below which a push is reported as an overflow.
	stackLow = 0x08
	// maxMachineEvents bounds the errors one watch reports.
	maxMachineEvents = 16
	// maxMachineStops bounds the stops a watch handles, so that a program
	// that runs in an unloaded range on purpose cannot keep it busy for ever.
	maxMachineStops = 4000
	brkRoutine      = 0xFE66
)

type mcpRange struct{ lo, hi uint16 }

// MachineWatch is a running machine code watch.
type MachineWatch struct {
	c    *binmon.Client
	opt  MachineWatchOptions
	regs map[string]uint8 // register name -> id

	mu     sync.Mutex
	closed bool
	stops  int
	events int
	seen   map[[2]uint16]bool
	snap   []byte
	exec   map[uint32]mcpRange // the execute checkpoints over RAM
	brkCP  uint32
	ioCP   uint32
	ovfCP  uint32
	undCP  uint32
	done   chan struct{}
	quit   chan struct{} // closed by Release
	once   sync.Once
}

// WatchMachine sets the watch's checkpoints and reads the memory the
// program will be compared with. The caller lets the CPU go with the command
// that starts the program. The watch reads the events of the client until
// Close or the end of the connection, so nothing else may.
func WatchMachine(ctx context.Context, c *binmon.Client, opt MachineWatchOptions) (*MachineWatch, error) {
	if c == nil {
		return nil, errors.New("debugger: nil client")
	}
	if opt.CallTimeout <= 0 {
		opt.CallTimeout = 5 * time.Second
	}
	w := &MachineWatch{c: c, opt: opt, regs: map[string]uint8{}, seen: map[[2]uint16]bool{},
		exec: map[uint32]mcpRange{}, done: make(chan struct{}), quit: make(chan struct{})}
	cctx, cancel := context.WithTimeout(ctx, 6*opt.CallTimeout)
	defer cancel()
	meta, err := c.RegistersAvailable(cctx, binmon.MemMain)
	if err != nil {
		return nil, fmt.Errorf("debugger: registers: %w", err)
	}
	for _, m := range meta {
		w.regs[strings.ToUpper(m.Name)] = m.ID
	}
	for _, n := range []string{"A", "X", "Y", "SP", "FL"} {
		if _, ok := w.regs[n]; !ok {
			return nil, fmt.Errorf("debugger: VICE names no %s register", n)
		}
	}
	// in pieces: the length field of a reply is 16 bits
	for lo := 0; lo < 0x10000; lo += 0x4000 {
		part, err := c.MemoryGet(cctx, binmon.MemoryRange{Space: binmon.MemMain, Start: uint16(lo), End: uint16(lo + 0x3FFF)})
		if err != nil || len(part) != 0x4000 {
			return nil, fmt.Errorf("debugger: reading memory: %v", err)
		}
		w.snap = append(w.snap, part...)
	}
	set := func(lo, hi uint16, op binmon.CPUOp, cond string) (uint32, error) {
		cp, err := c.CheckpointSet(cctx, binmon.CheckpointSpec{Start: lo, End: hi, Op: op, Stop: true, Enabled: true})
		if err != nil {
			return 0, err
		}
		if cond != "" {
			if err := c.ConditionSet(cctx, cp.Number, cond); err != nil {
				_ = c.CheckpointDelete(cctx, cp.Number)
				return 0, err
			}
		}
		return cp.Number, nil
	}
	if w.brkCP, err = set(brkRoutine, brkRoutine, binmon.OpExec, ""); err != nil {
		return nil, err
	}
	if w.ioCP, err = set(0xD000, 0xDFFF, binmon.OpExec, ""); err != nil {
		return nil, err
	}
	// The stack checkpoints are a best effort: a VICE that refuses their
	// conditions still watches the rest.
	w.ovfCP, _ = set(0x0100, 0x0100+stackLow, binmon.OpStore, fmt.Sprintf("SP < $%02x", stackLow+1))
	w.undCP, _ = set(0x0100, 0x0100, binmon.OpLoad, "SP < $02")
	for _, r := range unloaded(opt.Loaded) {
		n, err := set(r.lo, r.hi, binmon.OpExec, "")
		if err != nil {
			return nil, err
		}
		w.exec[n] = r
	}
	go w.loop()
	return w, nil
}

// watchedRAM is the RAM a program may not run in unless it loaded the bytes:
// the zero page without BASIC's CHRGET, the stack, and the RAM from $0200 to
// $9FFF and $C000 to $CFFF. The ROMs and the I/O area have their own rules.
var watchedRAM = []mcpRange{{0x0000, 0x0072}, {0x008C, 0x01FF}, {0x0200, 0x9FFF}, {0xC000, 0xCFFF}}

// unloaded removes the loaded ranges from the watched RAM.
func unloaded(loaded [][2]uint16) []mcpRange {
	cur := append([]mcpRange(nil), watchedRAM...)
	for _, l := range loaded {
		var next []mcpRange
		for _, r := range cur {
			if l[1] < r.lo || l[0] > r.hi {
				next = append(next, r)
				continue
			}
			if l[0] > r.lo {
				next = append(next, mcpRange{r.lo, l[0] - 1})
			}
			if l[1] < r.hi {
				next = append(next, mcpRange{l[1] + 1, r.hi})
			}
		}
		cur = next
		if len(cur) > 64 {
			break
		}
	}
	return cur
}

// Done is closed when the watch has stopped reading events.
func (w *MachineWatch) Done() <-chan struct{} { return w.done }

// Close stops reporting; the checkpoints stay in VICE (the emulator is
// usually being stopped) and the watch goes on reading the client's events,
// letting the CPU go at its checkpoints. Use Release when the emulator runs
// on with another watch.
func (w *MachineWatch) Close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
}

// Release ends the watch so that another one can take over the emulator
// (a run that reuses it): the watch stops reading the client's events, once
// a stop it is handling is done, and deletes its checkpoints. A watch that
// was only closed would go on taking the events the next watch waits for.
// The deletions halt the CPU; the caller lets it go.
func (w *MachineWatch) Release(ctx context.Context) error {
	w.Close()
	w.once.Do(func() { close(w.quit) })
	select {
	case <-w.done:
	case <-ctx.Done():
		return fmt.Errorf("debugger: releasing the watch: %w", ctx.Err())
	}
	// The loop has ended: nothing else touches the checkpoint fields.
	cps := []uint32{w.brkCP, w.ioCP, w.ovfCP, w.undCP}
	for n := range w.exec {
		cps = append(cps, n)
	}
	w.brkCP, w.ioCP, w.ovfCP, w.undCP = 0, 0, 0, 0
	w.exec = map[uint32]mcpRange{}
	return deleteCheckpoints(ctx, w.c, cps)
}

// deleteCheckpoints deletes the checkpoints (0 is none), all of them even
// when one fails; it returns the first error.
func deleteCheckpoints(ctx context.Context, c *binmon.Client, cps []uint32) error {
	var first error
	for _, n := range cps {
		if n == 0 {
			continue
		}
		if err := c.CheckpointDelete(ctx, n); err != nil && first == nil {
			first = fmt.Errorf("debugger: deleting checkpoint %d: %w", n, err)
		}
	}
	return first
}

func (w *MachineWatch) loop() {
	defer close(w.done)
	hits := map[uint32]bool{}
	var regs []binmon.RegisterValue
	jam := -1
	events := w.c.Events()
	for {
		var m binmon.Message
		var ok bool
		select {
		case <-w.quit:
			return
		case m, ok = <-events:
		}
		if !ok {
			return
		}
		ev, err := binmon.DecodeEvent(m)
		if err != nil {
			continue
		}
		switch e := ev.(type) {
		case binmon.CheckpointHit:
			if e.Checkpoint.Hit {
				hits[e.Checkpoint.Number] = true
			}
		case binmon.RegistersEvent:
			regs = e.Registers
		case binmon.Jam:
			jam = int(e.PC)
		case binmon.Stopped:
			w.stopped(hits, regs, jam, e.PC)
			hits, regs, jam = map[uint32]bool{}, nil, -1
		case binmon.Resumed:
			hits, jam = map[uint32]bool{}, -1
		}
	}
}

// reg reads a register from an event's list.
func (w *MachineWatch) reg(rs []binmon.RegisterValue, name string) uint16 {
	id := w.regs[name]
	for _, r := range rs {
		if r.ID == id {
			return r.Value
		}
	}
	return 0
}

// stopped handles a stop at one of the checkpoints, or a jam.
func (w *MachineWatch) stopped(hits map[uint32]bool, rs []binmon.RegisterValue, jam int, stopPC uint16) {
	w.mu.Lock()
	closed := w.closed
	w.stops++
	over := w.stops > maxMachineStops
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 6*w.opt.CallTimeout)
	defer cancel()
	if len(hits) == 0 && jam < 0 {
		// VICE may report a JAM as a plain stop: the opcode at the PC tells.
		// Any other stop is a command of the IDE itself, not ours.
		if !(stopPC < 0xA000 || stopPC >= 0xC000 && stopPC < 0xD000) {
			return // in a ROM: the system's own stops (and no command now: it could upset them)
		}
		b, err := w.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: stopPC, End: stopPC})
		if err != nil || len(b) != 1 || !isJAM(b[0]) {
			return
		}
		jam = int(stopPC)
	}
	if w.opt.Lock != nil {
		w.opt.Lock.Lock()
		defer w.opt.Lock.Unlock()
	}
	resume := true
	defer func() {
		if resume {
			_ = w.c.Resume(ctx)
		}
	}()
	if closed || over {
		return
	}
	if len(rs) == 0 {
		var err error
		if rs, err = w.c.Registers(ctx, binmon.MemMain); err != nil {
			return
		}
	}
	ev := MachineEvent{A: uint8(w.reg(rs, "A")), X: uint8(w.reg(rs, "X")), Y: uint8(w.reg(rs, "Y")),
		SP: uint8(w.reg(rs, "SP")), Flags: uint8(w.reg(rs, "FL")), PC: w.reg16(rs), Caller: -1, From: -1}
	if jam >= 0 {
		resume = false // a jammed CPU stays so
		ev.Kind, ev.PC = MachineJAM, uint16(jam)
		w.fill(ctx, &ev)
		w.report(ev)
		return
	}
	stack, _ := w.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0100, End: 0x01FF})
	if len(stack) != 0x100 {
		return
	}
	sp := int(ev.SP)
	top := func(n int) []byte {
		var out []byte
		for i := 1; i <= n && sp+i <= 0xFF; i++ {
			out = append(out, stack[sp+i])
		}
		return out
	}
	switch {
	case hits[w.brkCP]:
		// the KERNAL pushed A, X, Y; the status of the interrupt is above
		if sp+6 > 0xFF || stack[sp+4]&0x10 == 0 {
			return // RUN/STOP-RESTORE, not BRK
		}
		ev.Kind = MachineBRK
		ev.PC = uint16(stack[sp+5]) | uint16(stack[sp+6])<<8
		ev.PC -= 2
		ev.A, ev.X, ev.Y = stack[sp+3], stack[sp+2], stack[sp+1]
		ev.Flags = stack[sp+4]
		ev.Stack = top(MaxMachineStack)
		w.fill(ctx, &ev)
		w.report(ev)
	case hits[w.ovfCP] && w.ovfCP != 0:
		ev.Kind = MachineStackOver
		ev.Stack = top(MaxMachineStack)
		w.causing(ctx, &ev)
		w.fill(ctx, &ev)
		w.report(ev)
	case hits[w.undCP] && w.undCP != 0:
		ev.Kind = MachineStackUnder
		w.causing(ctx, &ev)
		w.fill(ctx, &ev)
		w.report(ev)
	case hits[w.ioCP]:
		p, err := w.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 1, End: 1})
		if err != nil || len(p) != 1 {
			return
		}
		if m := p[0] & 7; m&3 != 0 && m&4 != 0 {
			ev.Kind = MachineIOExec
			ev.Stack = top(MaxMachineStack)
			ev.From = w.previous(ctx)
			w.fill(ctx, &ev)
			w.report(ev)
			return
		}
		// RAM under the I/O area: the program uses it on purpose
		if w.c.CheckpointDelete(ctx, w.ioCP) == nil {
			w.ioCP = 0
		}
	default:
		for n, r := range w.exec {
			if !hits[n] {
				continue
			}
			pc := int(ev.PC)
			if pc+3 < 0x10000 && string(w.snap[pc:pc+4]) != w.live(ctx, pc) {
				w.split(ctx, n, r, ev.PC) // the program wrote there: it is code
				return
			}
			ev.Kind = MachineBadJump
			ev.Stack = top(MaxMachineStack)
			ev.From = w.previous(ctx)
			if sp+2 <= 0xFF {
				if sp >= 1 && (int(stack[sp-1])|int(stack[sp])<<8)+1 == pc {
					ev.Kind = MachineBadReturn // the bytes an RTS just pulled
				} else if sp >= 2 && int(stack[sp-1])|int(stack[sp])<<8 == pc {
					ev.Kind = MachineBadReturn // an RTI
				}
				if a := (int(stack[sp+1]) | int(stack[sp+2])<<8) + 1; a > 2 && a <= 0xFFFF {
					ev.Caller = a - 3 // the JSR before the return address
				}
			}
			w.fill(ctx, &ev)
			w.report(ev)
			return
		}
	}
}

// previous is the address of the last instruction the CPU executed, from
// VICE's CPU history; -1 when it cannot say.
func (w *MachineWatch) previous(ctx context.Context) int {
	id, ok := w.regs["PC"]
	if !ok {
		return -1
	}
	h, err := w.c.CPUHistory(ctx, binmon.MemMain, 1)
	if err != nil || len(h) == 0 {
		return -1
	}
	if pc, ok := h[len(h)-1].Register(id); ok {
		return int(pc)
	}
	return -1
}

// causing moves the PC of a stack event back to the instruction that
// pushed or pulled: the checkpoint fires after the instruction completed.
func (w *MachineWatch) causing(ctx context.Context, ev *MachineEvent) {
	if pc := w.previous(ctx); pc >= 0 {
		ev.PC = uint16(pc)
	}
}

// reg16 reads the PC of a registers list.
func (w *MachineWatch) reg16(rs []binmon.RegisterValue) uint16 {
	if id, ok := w.regs["PC"]; ok {
		for _, r := range rs {
			if r.ID == id {
				return r.Value
			}
		}
	}
	return 0
}

// live reads the four bytes at pc as they are now.
func (w *MachineWatch) live(ctx context.Context, pc int) string {
	b, err := w.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: uint16(pc), End: uint16(pc + 3)})
	if err != nil {
		return string(w.snap[pc : pc+4]) // unknown: count it as untouched
	}
	return string(b)
}

// split takes the 256 byte page of pc out of a watched range.
func (w *MachineWatch) split(ctx context.Context, n uint32, r mcpRange, pc uint16) {
	_ = w.c.CheckpointDelete(ctx, n)
	w.mu.Lock()
	delete(w.exec, n)
	w.mu.Unlock()
	lo, hi := pc&0xFF00, pc|0x00FF
	parts := []mcpRange{}
	if lo > r.lo {
		parts = append(parts, mcpRange{r.lo, lo - 1})
	}
	if hi < r.hi {
		parts = append(parts, mcpRange{hi + 1, r.hi})
	}
	for _, p := range parts {
		cp, err := w.c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: p.lo, End: p.hi, Op: binmon.OpExec, Stop: true, Enabled: true})
		if err != nil {
			continue
		}
		w.mu.Lock()
		w.exec[cp.Number] = p
		w.mu.Unlock()
	}
}

// fill reads the opcode at the PC.
func (w *MachineWatch) fill(ctx context.Context, ev *MachineEvent) {
	if b, err := w.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: ev.PC, End: ev.PC}); err == nil && len(b) == 1 {
		ev.Opcode = b[0]
	}
}

// report hands an error to Notify, once for each kind and place.
func (w *MachineWatch) report(ev MachineEvent) {
	w.mu.Lock()
	key := [2]uint16{uint16(ev.Kind), ev.PC}
	dup := w.seen[key] || w.events >= maxMachineEvents
	if !dup {
		w.seen[key] = true
		w.events++
	}
	w.mu.Unlock()
	if !dup && w.opt.Notify != nil {
		w.opt.Notify(ev)
	}
}
