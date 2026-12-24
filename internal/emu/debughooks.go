package emu

import (
	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/vice/binmon"
)

// The machine's side of the debugger: everything here runs on the session's
// goroutine only.

type goalKind uint8

const (
	goalNone   goalKind = iota
	goalOver            // the return of a JSR: PC == addr with SP back at sp
	goalOut             // an RTS or RTI that leaves SP above sp
	goalRunTo           // PC is one of addrs
	goalRaster          // the raster enters line
	goalLine            // PC is a line start of the set (a line step runs on)
)

// goal is what a run command stops at besides the points.
type goal struct {
	kind     goalKind
	addr     uint16
	sp       uint8
	addrs    []uint16
	line     int
	lastLine int
	set      *addrSet
}

// addrSet is a bitmap of the 64 K addresses.
type addrSet [1024]uint64

func (b *addrSet) has(a uint16) bool { return b[a>>6]&(1<<(a&63)) != 0 }
func (b *addrSet) add(a uint16)      { b[a>>6] |= 1 << (a & 63) }

type watchRange struct {
	lo, hi uint16
	mode   binmon.CPUOp
}

// pending is why a hook stopped the CPU.
type pending struct {
	set    bool
	reason debugger.Reason
	ids    []int
	access *debugger.Access
	from   uint16
}

type hooks struct {
	d        *Debugger
	m        *c64emu.Machine
	execFn   func(uint16) bool
	accessFn func(uint16, byte, bool) bool

	xset, load, store         addrSet
	hasExec, hasLoad, hasStor bool
	watching                  bool // OnAccess is in
	needOp                    bool // the opcode of every instruction is noted

	goal        goal
	stops       debugger.InterruptStops
	startAddr   uint16
	startWait   bool // watchpoints wait until PC reaches startAddr
	stopAtStart bool
	skipPC      uint16 // the first instruction of a run does not hit its own breakpoint
	skipOnce    bool
	single      bool // a single step: the first instruction runs, the next stops
	singleRan   bool

	curPC, curLen uint16 // the instruction being run (its fetches are no loads)
	curNext       bool   // it makes a dummy read of the byte after it
	instr         uint64 // instructions seen while watching
	hitInstr      uint64 // the instruction of the last watch hit
	hitStop       bool
	lastOp        byte

	base       uint64 // the stopwatch's zero
	prevCycles uint64
	havePrev   bool
	pend       pending
	lineAbort  bool // a line step was cut short by another stop
}

var decoder = debugger.DefaultDecoder{}

func stopsAny(s debugger.InterruptStops) bool { return s.IRQ || s.NMI || s.BRK }

// refresh puts in the hooks that are needed, and only those.
func (h *hooks) refresh() {
	m := h.m
	if m == nil {
		return
	}
	h.watching = (h.hasLoad || h.hasStor) && !h.startWait
	h.needOp = h.goal.kind == goalOut || h.stops.BRK
	if h.hasExec || h.watching || h.goal.kind != goalNone || stopsAny(h.stops) || h.startWait || h.single || h.skipOnce {
		m.OnExec = h.execFn
	} else {
		m.OnExec = nil
	}
	if h.watching {
		m.OnAccess = h.accessFn
	} else {
		m.OnAccess = nil
	}
}

// setTables takes the enabled points' addresses.
func (h *hooks) setTables(exec []uint16, watches []watchRange) {
	h.xset, h.load, h.store = addrSet{}, addrSet{}, addrSet{}
	h.hasExec, h.hasLoad, h.hasStor = false, false, false
	for _, a := range exec {
		h.xset.add(a)
		h.hasExec = true
	}
	for _, w := range watches {
		for a := uint32(w.lo); a <= uint32(w.hi); a++ {
			if w.mode&binmon.OpLoad != 0 {
				h.load.add(uint16(a))
				h.hasLoad = true
			}
			if w.mode&binmon.OpStore != 0 {
				h.store.add(uint16(a))
				h.hasStor = true
			}
			if w.mode&binmon.OpExec != 0 {
				h.xset.add(uint16(a))
				h.hasExec = true
			}
		}
	}
	h.refresh()
}

// stop records why the CPU stops and asks the machine to stop.
func (h *hooks) stop(reason debugger.Reason) bool {
	h.pend.set, h.pend.reason = true, reason
	return true
}

// exec is OnExec.
func (h *hooks) exec(pc uint16) bool {
	m := h.m
	if h.watching {
		h.instr++
		op := m.Peek(pc)
		h.curPC, h.curLen = pc, uint16(decoder.Len(op))
		// One-byte instructions and the branches also read the byte after
		// them (a dummy read); for the others that byte is real data.
		h.curNext = h.curLen == 1 || op&0x1F == 0x10
	}
	if h.startWait && pc == h.startAddr {
		h.startWait = false
		h.refresh()
		if h.stopAtStart {
			h.stopAtStart = false
			return h.stop(debugger.ReasonStart)
		}
	}
	if h.single {
		if h.singleRan {
			return h.stop(debugger.ReasonStep)
		}
		h.singleRan = true
		h.note(pc)
		return false
	}
	skip := h.skipOnce && pc == h.skipPC
	h.skipOnce = false
	if stopsAny(h.stops) && !skip {
		switch kind, from := m.Entered(); {
		case kind == c64emu.IntIRQ && h.stops.IRQ:
			h.pend.from = from
			return h.stop(debugger.ReasonIRQ)
		case kind == c64emu.IntNMI && h.stops.NMI:
			h.pend.from = from
			return h.stop(debugger.ReasonNMI)
		case h.stops.BRK && h.lastOp == opBRK && kind == c64emu.IntNone:
			h.lastOp = 0xEA
			h.pend.from = h.curPCBRK(pc)
			return h.stop(debugger.ReasonBRK)
		}
	}
	if !skip && h.hasExec && h.xset.has(pc) && h.hitExec(pc) {
		return true
	}
	if !skip {
		if g := &h.goal; g.kind != goalNone && h.reached(g, pc) {
			reason := debugger.ReasonStep
			switch g.kind {
			case goalRunTo:
				reason = debugger.ReasonRunTo
			case goalRaster:
				reason = debugger.ReasonRaster
			}
			return h.stop(reason)
		}
	}
	h.note(pc)
	return false
}

// curPCBRK is where a BRK that entered the handler at pc was: the stacked
// return address minus two.
func (h *hooks) curPCBRK(uint16) uint16 {
	sp := h.m.Registers().SP
	lo := h.m.Peek(0x0100 + uint16(sp+2))
	hi := h.m.Peek(0x0100 + uint16(sp+3))
	return (uint16(hi)<<8 | uint16(lo)) - 2
}

// note keeps the opcode of the instruction about to run, when a goal or the
// BRK stop needs it.
func (h *hooks) note(pc uint16) {
	if h.needOp {
		h.lastOp = h.m.Peek(pc)
	}
}

func (h *hooks) reached(g *goal, pc uint16) bool {
	switch g.kind {
	case goalOver:
		return pc == g.addr && h.m.Registers().SP >= g.sp
	case goalOut:
		return (h.lastOp == opRTS || h.lastOp == opRTI) && h.m.Registers().SP > g.sp
	case goalRunTo:
		for _, a := range g.addrs {
			if a == pc {
				return true
			}
		}
	case goalRaster:
		line, _ := h.m.Position()
		prev := g.lastLine
		g.lastLine = line
		return prev >= 0 && linePassed(prev, line, g.line)
	case goalLine:
		return g.set.has(pc)
	}
	return false
}

// linePassed reports whether the raster went from line prev to line now
// across or onto target (it may wrap at the end of the frame). The raster is
// seen at instruction starts only, so a line with no instruction start on it
// (a badline with all sprites) is caught at the next start after it, not a
// frame later.
func linePassed(prev, now, target int) bool {
	switch {
	case prev == now:
		return false
	case prev < now:
		return prev < target && target <= now
	}
	return target > prev || target <= now
}

// hitExec handles a breakpoint, logpoint or exec watchpoint at pc.
func (h *hooks) hitExec(pc uint16) bool {
	d := h.d
	stop, watch := false, false
	h.pend.ids = h.pend.ids[:0]
	d.mu.Lock()
	for _, p := range d.points {
		if !p.Enabled {
			continue
		}
		switch p.Kind {
		case debugger.PointBreak:
			if !hasAddr(p.Addrs, pc) {
				continue
			}
		case debugger.PointWatch:
			if p.Mode&binmon.OpExec == 0 || pc < p.Start || pc > p.End {
				continue
			}
		default:
			continue
		}
		if !p.cond.eval(h) {
			continue
		}
		p.Hits++
		if p.Log != "" {
			h.log(p)
			continue
		}
		if p.Hits <= p.Ignore {
			continue
		}
		stop = true
		watch = watch || p.Kind == debugger.PointWatch
		h.pend.ids = append(h.pend.ids, p.ID)
	}
	d.mu.Unlock()
	if !stop {
		return false
	}
	if watch {
		h.pend.access = &debugger.Access{PC: pc, Addr: pc}
		return h.stop(debugger.ReasonWatchpoint)
	}
	return h.stop(debugger.ReasonBreakpoint)
}

func hasAddr(as []uint16, a uint16) bool {
	for _, v := range as {
		if v == a {
			return true
		}
	}
	return false
}

// log prints a logpoint's line (the caller holds d.mu).
func (h *hooks) log(p *bpoint) {
	msg, err := debugger.FormatLog(p.Log, h.registers(), func(addr uint16, n int) ([]byte, error) {
		out := make([]byte, n)
		for i := range out {
			out[i] = h.m.Peek(addr + uint16(i))
		}
		return out, nil
	})
	if err != nil {
		h.d.events.push(debugger.Event{Kind: debugger.EventError, State: debugger.Running, Err: err})
		return
	}
	h.d.events.push(debugger.Event{Kind: debugger.EventLog, State: debugger.Running, Message: msg, PointID: p.ID})
}

// access is OnAccess.
func (h *hooks) access(addr uint16, _ byte, write bool) bool {
	if write {
		if !h.store.has(addr) {
			return false
		}
	} else if off := addr - h.curPC; !h.load.has(addr) || off < h.curLen || off == h.curLen && h.curNext {
		// Not watched, or the instruction's own fetch: its bytes and the
		// dummy read of the byte after them (one-byte instructions and
		// branches read it).
		return false
	}
	if h.instr == h.hitInstr {
		return h.hitStop // a read-modify-write or an indexed dummy access: one hit
	}
	h.hitInstr = h.instr
	h.hitStop = h.hitWatch(addr, write)
	return h.hitStop
}

func (h *hooks) hitWatch(addr uint16, write bool) bool {
	d := h.d
	op := binmon.OpLoad
	if write {
		op = binmon.OpStore
	}
	stop := false
	h.pend.ids = h.pend.ids[:0]
	d.mu.Lock()
	for _, p := range d.points {
		if !p.Enabled || p.Kind != debugger.PointWatch || p.Mode&op == 0 || addr < p.Start || addr > p.End {
			continue
		}
		if !p.cond.eval(h) {
			continue
		}
		p.Hits++
		if p.Hits <= p.Ignore {
			continue
		}
		stop = true
		h.pend.ids = append(h.pend.ids, p.ID)
	}
	d.mu.Unlock()
	if !stop {
		return false
	}
	h.pend.access = &debugger.Access{PC: h.curPC, Addr: addr, Write: write, Read: !write}
	return h.stop(debugger.ReasonWatchpoint)
}

// reg and mem make the hooks a condEnv.
func (h *hooks) reg(r condReg) int {
	regs := h.m.Registers()
	switch r {
	case regA:
		return int(regs.A)
	case regX:
		return int(regs.X)
	case regY:
		return int(regs.Y)
	case regSP:
		return int(regs.SP)
	case regPC:
		return int(regs.PC)
	case regFL:
		return int(regs.P)
	case regRL:
		line, _ := h.m.Position()
		return line
	case regCY:
		_, cy := h.m.Position()
		return cy
	}
	return 0
}

func (h *hooks) mem(bank byte, addr uint16) int { return int(peekBank(h.m, bank, addr)) }

func (h *hooks) registers() debugger.Registers {
	m := h.m
	r := m.Registers()
	ddr, port := m.Port()
	line, cyc := m.Position()
	return debugger.Registers{A: r.A, X: r.X, Y: r.Y, SP: r.SP, PC: r.PC, P: r.P, Port0: ddr, Port1: port,
		Raster: uint16(line), Cycle: uint16(cyc), HasRaster: true}
}

// halted is the session's onHalt: a hook stopped the frame, or the CPU
// jammed.
func (h *hooks) halted(r c64emu.StopReason) {
	if r == c64emu.StopJam {
		h.publish(debugger.ReasonJAM)
		return
	}
	reason := debugger.ReasonOther
	if h.pend.set {
		reason = h.pend.reason
	}
	h.publish(reason)
}

// reset is the session's onReset: the machine was reset under the debugger.
// The stopwatch starts again and the wait for the program's start is over;
// a held machine publishes its stop at the reset vector.
func (h *hooks) reset() {
	h.base = h.m.Cycles()
	h.havePrev = false
	h.startWait = false
	if h.d.s.held.Load() {
		h.publish(debugger.ReasonOther)
		return
	}
	h.refresh()
}

// release lets the held machine run with a goal.
func (h *hooks) release(g goal) {
	h.d.setRunning()
	h.letGo(g)
}

func (h *hooks) letGo(g goal) {
	h.goal = g
	h.m.ClearSkip()
	h.skipPC, h.skipOnce = h.m.Registers().PC, true
	h.lastOp = 0xEA
	h.pend = pending{ids: h.pend.ids[:0]}
	h.refresh()
	// The debugger's Continue runs the machine whoever stopped it: the
	// panel's Pause is the debugger's under a debug session, so no second
	// flag keeps it stopped.
	h.d.s.paused.Store(false)
	h.d.s.held.Store(false)
}

// step runs one instruction of the held machine and publishes the stop.
func (h *hooks) step() {
	r := h.single1()
	switch {
	case r == c64emu.StopJam:
		h.publish(debugger.ReasonJAM)
	case h.pend.set:
		h.publish(h.pend.reason)
	default:
		h.publish(debugger.ReasonStep)
	}
	h.d.s.publish()
}

// single1 runs one instruction (or the interrupt sequence that is due).
func (h *hooks) single1() c64emu.StopReason {
	h.pend = pending{ids: h.pend.ids[:0]}
	h.single, h.singleRan = true, false
	h.m.ClearSkip()
	h.refresh()
	r := h.m.RunCycles(1)
	h.single = false
	h.refresh()
	return r
}

// lineMachine is the machine as debugger.Step sees it.
type lineMachine struct{ h *hooks }

func (l lineMachine) Regs() (uint16, uint8) {
	r := l.h.m.Registers()
	return r.PC, r.SP
}

func (l lineMachine) Read(addr uint16, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = l.h.m.Peek(addr + uint16(i))
	}
	return out
}

// Advance runs one instruction; over a JSR it runs the subroutine to its
// return, at most lineAdvance cycles. A stop of another kind (a watchpoint,
// a JAM, a breakpoint in the subroutine) ends the line step.
func (l lineMachine) Advance(over bool) bool {
	h := l.h
	if h.lineAbort {
		return true
	}
	r := h.m.Registers()
	if !over || h.m.Peek(r.PC) != opJSR {
		res := h.single1()
		if res == c64emu.StopJam || h.pend.set && h.pend.reason != debugger.ReasonStep {
			h.lineAbort = true
			if res == c64emu.StopJam {
				h.pend.set, h.pend.reason = true, debugger.ReasonJAM
			}
		}
		return true
	}
	h.pend = pending{ids: h.pend.ids[:0]}
	h.goal = goal{kind: goalOver, addr: r.PC + 3, sp: r.SP}
	h.m.ClearSkip()
	h.skipPC, h.skipOnce = r.PC, true
	h.refresh()
	res := h.m.RunCycles(lineAdvance)
	h.goal = goal{}
	h.refresh()
	switch {
	case res == c64emu.StopJam:
		h.lineAbort = true
		h.pend.set, h.pend.reason = true, debugger.ReasonJAM
		return true
	case res == c64emu.StopNone:
		return false // the subroutine did not return in time
	case h.pend.reason != debugger.ReasonStep:
		h.lineAbort = true
	}
	return true
}

// lineStep runs a line step (see Debugger.StepLine).
func (h *hooks) lineStep(t *debugger.LineTable, mode debugger.StepMode) {
	start := h.m.Registers().PC
	bps := map[uint16]bool{}
	h.d.mu.Lock()
	for _, p := range h.d.points {
		if p.Enabled && p.Kind == debugger.PointBreak && p.Log == "" {
			for _, a := range p.Addrs {
				bps[a] = true
			}
		}
	}
	h.d.mu.Unlock()
	h.lineAbort = false
	res, err := debugger.Step(lineMachine{h}, t, mode, bps, debugger.MaxLineSteps)
	switch {
	case h.lineAbort:
		h.lineAbort = false
		h.publish(h.pend.reason)
	case err != nil:
		h.d.events.push(debugger.Event{Kind: debugger.EventError, State: debugger.Running, Err: err})
		h.publish(debugger.ReasonOther)
	case res.Kind == debugger.StepStopped:
		reason := debugger.ReasonStep
		if h.pend.set && h.pend.reason == debugger.ReasonBreakpoint {
			reason = debugger.ReasonBreakpoint
		}
		h.publish(reason)
	default:
		// The steps ran out (a long loop in one line): run to the next
		// line start.
		set := &addrSet{}
		for _, a := range t.Checkpoints(mode, start) {
			set.add(a)
		}
		h.letGo(goal{kind: goalLine, set: set})
		return
	}
	h.d.s.publish()
}

// publish makes the stop of the machine as it is now.
func (h *hooks) publish(reason debugger.Reason) {
	m := h.m
	regs := h.registers()
	cycles := m.Cycles() - h.base
	st := &debugger.Stop{Reason: reason, PC: regs.PC, Registers: regs, Cycles: cycles, HasCycles: true}
	if h.havePrev && cycles >= h.prevCycles {
		st.CyclesSince, st.HasSince = cycles-h.prevCycles, true
	}
	h.prevCycles, h.havePrev = cycles, true
	if h.pend.set && len(h.pend.ids) > 0 {
		st.Points = append([]int(nil), h.pend.ids...)
	}
	if h.pend.set {
		st.Access = h.pend.access
	}
	switch reason {
	case debugger.ReasonIRQ, debugger.ReasonNMI, debugger.ReasonBRK:
		st.InterruptedPC = h.pend.from
	}
	h.pend = pending{ids: h.pend.ids[:0]}
	h.goal = goal{}
	h.single = false
	h.refresh()
	h.d.publishStop(st)
}

// amend publishes the last stop again with the registers as they are now
// (after a register write or a reset of the stopwatch).
func (h *hooks) amend() {
	d := h.d
	regs := h.registers()
	cycles := h.m.Cycles() - h.base
	d.mu.Lock()
	if d.last == nil || d.state != debugger.Stopped {
		d.mu.Unlock()
		return
	}
	cp := *d.last
	cp.Registers, cp.PC = regs, regs.PC
	cp.Cycles = cycles
	cp.File, cp.Line, cp.HasLine = "", 0, false
	if d.lines != nil {
		cp.File, cp.Line, cp.HasLine = lineOf(d.lines, regs.PC)
	}
	d.seq++
	cp.Seq = d.seq
	d.last = &cp
	clear(d.pages)
	d.mu.Unlock()
	h.prevCycles = cycles
	d.events.push(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: &cp})
}

func lineOf(l debugger.Lines, pc uint16) (string, int, bool) {
	f, n, ok := l.LineAt(pc)
	return f, n, ok
}

// publishStop records a stop and sends it.
func (d *Debugger) publishStop(st *debugger.Stop) {
	d.mu.Lock()
	d.seq++
	st.Seq = d.seq
	if d.prev != nil {
		st.Changed = changedRegs(*d.prev, st.Registers)
	}
	r := st.Registers
	d.prev = &r
	if d.lines != nil {
		st.File, st.Line, st.HasLine = lineOf(d.lines, st.PC)
	}
	d.state = debugger.Stopped
	d.last = st
	clear(d.pages)
	d.mu.Unlock()
	d.events.push(debugger.Event{Kind: debugger.EventStopped, State: debugger.Stopped, Stop: st})
}

func changedRegs(a, b debugger.Registers) debugger.RegChanged {
	return debugger.RegChanged{A: a.A != b.A, X: a.X != b.X, Y: a.Y != b.Y, SP: a.SP != b.SP, PC: a.PC != b.PC, Flags: a.P ^ b.P}
}
