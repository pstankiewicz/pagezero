package emu

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
	"pagezero/internal/profiler"
	"pagezero/internal/vice/binmon"
	"pagezero/internal/vicline"
)

// The debugger on the built-in machine (docs/emulator.md, stage 1 item 4):
// the debugger UI's session (ide.DebugSession) driven directly through the
// machine's hooks, with no monitor protocol in between.
//
// Threading: the machine belongs to the session's goroutine. Every command
// is a closure queued with Session.Do and waited for; the hooks (OnExec and
// OnAccess) run on that goroutine and read tables only that goroutine
// writes. A hit looks at the points under the debugger's mutex; nothing else
// is shared. When a hook stops the CPU, the session's goroutine marks the
// machine held (it blocks on its channel like a paused one: no CPU, no
// timer) and the debugger publishes the stop from there. The hooks allocate
// nothing until a point is hit, so the frame loop stays allocation-free.

// Errors of the built-in debugger. errBuiltin wraps debugger.ErrUnsupported,
// so the IDE treats a missing feature like one VICE lacks.
var (
	errBuiltin = &unsupported{}
	// ErrBuiltinNoDrive: the built-in machine has no drive CPU.
	ErrBuiltinNoDrive = fmt.Errorf("%w: drive code (there is no 1541 CPU; debug it in VICE)", errBuiltin)
	// ErrBuiltinNoBasic: no BASIC debugging on the built-in machine.
	ErrBuiltinNoBasic = fmt.Errorf("%w: BASIC debugging (debug BASIC programs in VICE)", errBuiltin)
	// ErrAttached: the machine has a debugger already.
	ErrAttached = errors.New("emu: a debugger is attached to the machine already")
)

type unsupported struct{}

func (*unsupported) Error() string { return "not available on the built-in emulator" }
func (*unsupported) Is(target error) bool {
	return target == debugger.ErrUnsupported || target == debugger.ErrNotBuiltin
}

func notBuiltin(what string) error { return fmt.Errorf("%w: %s (use VICE)", errBuiltin, what) }

// DebugOptions configure a debugger.
type DebugOptions struct {
	// Lines maps source lines to addresses; optional.
	Lines debugger.Lines
	// LineTable makes the step commands go by source lines; optional.
	LineTable *debugger.LineTable
	// Hold stops the CPU at once (before the program is started): the
	// breakpoints are put in and Autostart lets it go.
	Hold bool
	// CallTimeout bounds each command; default 5 s.
	CallTimeout time.Duration
	// RasterLine is the line StepFrame runs to; default 0.
	RasterLine int
}

// Debugger is a debugging session on a Session's machine. Its methods are
// safe for concurrent use.
type Debugger struct {
	s   *Session
	opt DebugOptions
	h   *hooks // owned by the session's goroutine

	opMu sync.Mutex // serialises the commands

	mu      sync.Mutex
	state   debugger.State
	last    *debugger.Stop
	prev    *debugger.Registers
	seq     uint64
	lines   debugger.Lines
	table   *debugger.LineTable
	points  map[int]*bpoint
	nextID  int
	pages   map[memKey][]byte // memory read at this stop
	seen    map[memKey][]byte // memory as read at earlier stops
	closed  bool
	watchOn bool // the session's end is watched

	events *pump
	exited chan struct{}
	once   sync.Once
}

type memKey struct {
	bank byte
	page uint8
}

// bpoint is a breakpoint or watchpoint; guarded by Debugger.mu.
type bpoint struct {
	debugger.Point
	cond *cond
}

// Attach starts a debugger on the session's machine. The machine goes on
// running unless opt.Hold. Close ends it; Stop also pauses the machine.
func Attach(ctx context.Context, s *Session, opt DebugOptions) (*Debugger, error) {
	if s == nil {
		return nil, errors.New("emu: no session")
	}
	if opt.CallTimeout <= 0 {
		opt.CallTimeout = 5 * time.Second
	}
	d := &Debugger{s: s, opt: opt, state: debugger.Running, lines: opt.Lines, table: opt.LineTable,
		points: map[int]*bpoint{}, nextID: 1, pages: map[memKey][]byte{}, seen: map[memKey][]byte{},
		events: newPump(), exited: make(chan struct{})}
	d.h = &hooks{d: d}
	var busy error
	err := d.call(ctx, func(m *c64emu.Machine) {
		if s.onHalt != nil {
			busy = ErrAttached
			return
		}
		d.h.m = m
		d.h.execFn = d.h.exec
		d.h.accessFn = d.h.access
		d.h.base = m.Cycles()
		s.onHalt = d.h.halted
		s.onReset = d.h.reset
		d.h.refresh()
		if opt.Hold {
			s.held.Store(true)
			d.h.publish(debugger.ReasonPause)
		}
	})
	if err == nil {
		err = busy
	}
	if err != nil {
		d.events.abort()
		return nil, err
	}
	go d.watchEnd()
	return d, nil
}

// watchEnd reports the end of the machine's session (the ROMs were changed,
// the IDE is closing) and the end of the debugger.
func (d *Debugger) watchEnd() {
	select {
	case <-d.s.Done():
		d.mu.Lock()
		d.state = debugger.Exited
		d.mu.Unlock()
		d.events.push(debugger.Event{Kind: debugger.EventExited, State: debugger.Exited})
		d.end()
	case <-d.exited:
	}
}

func (d *Debugger) end() {
	d.once.Do(func() {
		close(d.exited)
		d.events.close()
	})
}

// call runs f on the machine's goroutine and waits for it.
func (d *Debugger) call(ctx context.Context, f func(m *c64emu.Machine)) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d.opt.CallTimeout)
		defer cancel()
	}
	done := make(chan struct{})
	if !d.s.Do(func(m *c64emu.Machine) {
		defer close(done)
		f(m)
	}) {
		return debugger.ErrExited
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-d.s.Done():
		return debugger.ErrExited
	}
}

// ---- ide.Session ----

// Stop ends the debugger and pauses the machine (the panel's Run goes on).
func (d *Debugger) Stop() error {
	d.Close()
	d.s.SetPaused(true)
	return nil
}

// Exited is closed when the debugger has ended (Stop, Close, or the
// machine's session ended).
func (d *Debugger) Exited() <-chan struct{} { return d.exited }

// ExitErr is nil: the built-in machine does not crash.
func (d *Debugger) ExitErr() error { return nil }

// Builtin marks the session as the built-in machine's for the IDE.
func (d *Debugger) Builtin() bool { return true }

// Output is empty: the built-in machine prints nothing.
func (d *Debugger) Output() string { return "" }

// ---- state ----

// Events delivers state changes and logpoint lines in order; closed when
// the debugger ends.
func (d *Debugger) Events() <-chan debugger.Event { return d.events.out }

// State is the current state.
func (d *Debugger) State() debugger.State {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state
}

// LastStop is the last stop, nil before the first.
func (d *Debugger) LastStop() *debugger.Stop {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.last
}

// Close detaches the debugger: the hooks go, a held machine runs on.
func (d *Debugger) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	d.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = d.call(ctx, func(m *c64emu.Machine) {
		m.OnExec, m.OnAccess = nil, nil
		if d.s.onHalt != nil && d.h.m == m {
			d.s.onHalt = nil
			d.s.onReset = nil
		}
		d.s.held.Store(false)
	})
	cancel()
	d.mu.Lock()
	if d.state != debugger.Exited {
		d.state = debugger.Exited
	}
	d.mu.Unlock()
	d.end()
	d.events.abort() // the reader has gone: nothing waits on it
}

func (d *Debugger) needStopped() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.closed || d.state == debugger.Exited:
		return debugger.ErrExited
	case d.state == debugger.Running:
		return debugger.ErrNotStopped
	}
	return nil
}

// setRunning is called on the goroutine just before the machine is let go.
func (d *Debugger) setRunning() {
	d.mu.Lock()
	d.state = debugger.Running
	for k, v := range d.pages {
		d.seen[k] = v
	}
	clear(d.pages)
	d.mu.Unlock()
	d.events.push(debugger.Event{Kind: debugger.EventResumed, State: debugger.Running})
}

// ---- run control ----

// run lets the held machine go with the goal g.
func (d *Debugger) run(ctx context.Context, g goal) error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if err := d.needStopped(); err != nil {
		return err
	}
	return d.call(ctx, func(m *c64emu.Machine) { d.h.release(g) })
}

// Continue lets a stopped program run.
func (d *Debugger) Continue(ctx context.Context) error {
	err := d.run(ctx, goal{})
	if errors.Is(err, debugger.ErrNotStopped) {
		return nil
	}
	return err
}

// Pause stops a running program between two frames.
func (d *Debugger) Pause(ctx context.Context) error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if d.State() != debugger.Running {
		return nil
	}
	return d.call(ctx, func(m *c64emu.Machine) {
		if d.s.held.Load() {
			return
		}
		d.s.held.Store(true)
		d.h.publish(debugger.ReasonPause)
	})
}

// StepInto runs one instruction (an interrupt sequence due first is
// entered: the stop is at the handler).
func (d *Debugger) StepInto(ctx context.Context) error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if err := d.needStopped(); err != nil {
		return err
	}
	return d.call(ctx, func(m *c64emu.Machine) {
		d.setRunning()
		d.h.step()
	})
}

const (
	opJSR = 0x20
	opRTS = 0x60
	opRTI = 0x40
	opBRK = 0x00
)

// StepOver runs one instruction, a JSR with its subroutine.
func (d *Debugger) StepOver(ctx context.Context) error {
	st := d.LastStop()
	if err := d.needStopped(); err != nil || st == nil {
		if err == nil {
			err = debugger.ErrNotStopped
		}
		return err
	}
	var op byte
	if err := d.call(ctx, func(m *c64emu.Machine) { op = m.Peek(st.PC) }); err != nil {
		return err
	}
	if op != opJSR {
		return d.StepInto(ctx)
	}
	return d.run(ctx, goal{kind: goalOver, addr: st.PC + 3, sp: st.Registers.SP})
}

// StepOut runs until the current subroutine returns (an RTS or RTI that
// leaves the stack higher than now).
func (d *Debugger) StepOut(ctx context.Context) error {
	st := d.LastStop()
	if st == nil {
		return debugger.ErrNotStopped
	}
	return d.run(ctx, goal{kind: goalOut, sp: st.Registers.SP})
}

// CanStepLine reports whether the program is stopped on a line of the line
// table.
func (d *Debugger) CanStepLine() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.table.Empty() || d.state != debugger.Stopped || d.last == nil {
		return false
	}
	_, ok := d.table.LineAt(d.last.PC)
	return ok
}

// lineAdvance bounds a step over a JSR inside a line step (cycles): a
// subroutine that does not return in time (it waits for a key) lets the line
// step run on to the next line start.
const lineAdvance = 50 * c64emu.CyclesPerFrame

// StepLine steps by source lines with debugger.Step, run on the machine's
// goroutine; when the steps run out the program runs to the next line start.
func (d *Debugger) StepLine(ctx context.Context, mode debugger.StepMode) error {
	if _, err := debugger.ParseStepMode(string(mode)); err != nil {
		return err
	}
	d.mu.Lock()
	t := d.table
	d.mu.Unlock()
	if t.Empty() {
		return debugger.ErrNoLines
	}
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if err := d.needStopped(); err != nil {
		return err
	}
	return d.call(ctx, func(m *c64emu.Machine) {
		d.setRunning()
		d.h.lineStep(t, mode)
	})
}

// RunTo runs until PC reaches addr (a breakpoint on the way stops first).
func (d *Debugger) RunTo(ctx context.Context, addr uint16) error {
	return d.run(ctx, goal{kind: goalRunTo, addrs: []uint16{addr}})
}

// RunToLine runs to the code of a source line.
func (d *Debugger) RunToLine(ctx context.Context, file string, line int) error {
	d.mu.Lock()
	lines := d.lines
	d.mu.Unlock()
	if lines == nil {
		return debugger.ErrNoLines
	}
	as := lines.AddrsOf(file, line)
	if len(as) == 0 {
		return debugger.ErrNoCode
	}
	return d.run(ctx, goal{kind: goalRunTo, addrs: append([]uint16(nil), as...)})
}

// maxPRG caps the program file Autostart reads.
const maxPRG = 0x10000 + 2

// Autostart resets the machine, makes the program's folder (or the disk
// image) drive 8, loads the PRG (the first one of an image) and starts it with RUN or SYS once the KERNAL is ready; the held
// CPU goes on. Watchpoints wait until the program reaches its start.
func (d *Debugger) Autostart(ctx context.Context, path string, opt debugger.AutostartOptions) error {
	if opt.Inject {
		return notBuiltin("BASIC extensions")
	}
	var prg, image, name []byte
	var err error
	switch strings.ToLower(fileExt(path)) {
	case ".prg":
		prg, err = fsutil.ReadCapped(path, maxPRG)
		name, _ = disk.FromHostName(fileBase(path))
	case ".d64", ".d71", ".d81":
		image, name, prg, err = disk.ReadFirstProgram(path)
	default:
		return notBuiltin("starting " + fileExt(path) + " files under the debugger")
	}
	if err != nil {
		return err
	}
	if len(prg) < 3 {
		return errors.New("emu: the program file is empty")
	}
	load := uint16(prg[0]) | uint16(prg[1])<<8
	start, has := opt.StartAddr, opt.HasStartAddr
	if !has && load != 0x0801 {
		start, has = load, true
	}
	dir := fileDir(path)
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if d.State() == debugger.Exited {
		return debugger.ErrExited
	}
	var aerr error
	err = d.call(ctx, func(m *c64emu.Machine) {
		d.s.warp.Store(false)
		m.Reset()
		d.s.jammed.Store(false)
		if image != nil {
			_ = m.Drive().MountImageFile(path, image)
		} else {
			_ = m.Drive().MountFolder(dir)
		}
		if aerr = m.AutostartNamed(name, prg, c64emu.StartAuto, startSys(load, start, has)); aerr != nil {
			return
		}
		m.AutostartPreload(opt.Preload)
		d.h.base = m.Cycles()
		d.h.startAddr, d.h.startWait, d.h.stopAtStart = start, has, has && opt.StopAtStart
		if d.s.held.Load() {
			d.h.release(goal{})
		} else {
			d.h.refresh()
		}
	})
	if err == nil {
		err = aerr
	}
	return err
}

// startSys is the SYS address Autostart types: the start of a machine code
// program loaded outside BASIC, 0 (the load address) otherwise.
func startSys(load, start uint16, has bool) uint16 {
	if load == 0x0801 || !has {
		return 0
	}
	return start
}

func fileExt(p string) string {
	for i := len(p) - 1; i >= 0 && p[i] != '/' && p[i] != '\\'; i-- {
		if p[i] == '.' {
			return p[i:]
		}
	}
	return ""
}

func fileBase(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[i+1:]
		}
	}
	return p
}

func fileDir(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			if i == 0 || (i == 2 && p[1] == ':') {
				return p[:i+1]
			}
			return p[:i]
		}
	}
	return "."
}

// Reset resets the machine (always hard: the built-in machine has no soft
// reset). A stopped program stays stopped, at the reset vector.
func (d *Debugger) Reset(ctx context.Context, _ bool) error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if d.State() == debugger.Exited {
		return debugger.ErrExited
	}
	return d.call(ctx, func(*c64emu.Machine) { d.s.resetMachine() })
}

// StopOnBasicError is not offered: there is no BASIC debugging here.
func (d *Debugger) StopOnBasicError(_ context.Context, on bool) error {
	if !on {
		return nil
	}
	return ErrBuiltinNoBasic
}

// StopOnInterrupts picks the interrupt entries that stop the program.
func (d *Debugger) StopOnInterrupts(ctx context.Context, want debugger.InterruptStops) error {
	return d.call(ctx, func(m *c64emu.Machine) {
		d.h.stops = want
		d.h.refresh()
	})
}

// RunToRaster runs until the raster reaches a line: 0 to 311 on a PAL
// machine, 0 to 262 on an NTSC one.
func (d *Debugger) RunToRaster(ctx context.Context, line int) error {
	if n := d.s.Lines(); line < 0 || line >= n {
		return fmt.Errorf("emu: raster line %d is not in 0-%d", line, n-1)
	}
	return d.run(ctx, goal{kind: goalRaster, line: line, lastLine: -1})
}

// StepFrame runs to the raster line of the next frame (DebugOptions.RasterLine).
func (d *Debugger) StepFrame(ctx context.Context) error {
	return d.RunToRaster(ctx, d.opt.RasterLine)
}

// BasicStep is not offered.
func (d *Debugger) BasicStep(context.Context) error { return ErrBuiltinNoBasic }

// ReadVariables reads the bytes of variables from the CPU's view.
func (d *Debugger) ReadVariables(ctx context.Context, specs []debugger.VarSpec) ([][]byte, error) {
	if len(specs) > debugger.MaxVariables {
		specs = specs[:debugger.MaxVariables]
	}
	out := make([][]byte, 0, len(specs))
	for _, v := range specs {
		n := max(1, min(v.Size, debugger.MaxVariableBytes))
		n = min(n, 0x10000-int(v.Addr))
		mv, err := d.ReadMemory(ctx, debugger.BankCPU, v.Addr, n)
		if err != nil {
			return out, err
		}
		out = append(out, mv.Data)
	}
	return out, nil
}

// ---- registers and memory ----

// Registers are those of the last stop.
func (d *Debugger) Registers() (debugger.Registers, debugger.RegChanged, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state != debugger.Stopped || d.last == nil {
		return debugger.Registers{}, debugger.RegChanged{}, debugger.ErrNotStopped
	}
	return d.last.Registers, d.last.Changed, nil
}

// SetRegister sets A, X, Y, SP, PC, P (or FL), or the processor port
// (00 and 01) of the stopped CPU.
func (d *Debugger) SetRegister(ctx context.Context, name string, value uint16) error {
	n := strings.ToUpper(strings.TrimSpace(name))
	switch n {
	case "A", "X", "Y", "SP", "P", "FL", "00", "01":
		if value > 0xFF {
			return fmt.Errorf("debugger: %s is 8 bits, %#x does not fit", n, value)
		}
	case "PC":
	default:
		return fmt.Errorf("debugger: unknown register %q", name)
	}
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if err := d.needStopped(); err != nil {
		return err
	}
	return d.call(ctx, func(m *c64emu.Machine) {
		r := m.Registers()
		v := byte(value)
		switch n {
		case "A":
			r.A = v
		case "X":
			r.X = v
		case "Y":
			r.Y = v
		case "SP":
			r.SP = v
		case "P", "FL":
			r.P = v
		case "PC":
			r.PC = value
		case "00":
			m.Poke(0, v)
		case "01":
			m.Poke(1, v)
		}
		m.SetRegisters(r)
		d.h.amend()
	})
}

// bankOf maps a bank name to a condition bank.
func bankOf(name string) (byte, error) {
	switch name {
	case "", debugger.BankCPU:
		return bankCPU, nil
	case debugger.BankRAM:
		return bankRAM, nil
	case debugger.BankROM:
		return bankROM, nil
	case debugger.BankIO:
		return bankIO, nil
	}
	return 0, fmt.Errorf("emu: no memory bank %q", name)
}

func peekBank(m *c64emu.Machine, bank byte, addr uint16) byte {
	switch bank {
	case bankRAM:
		return m.PeekRAM(addr)
	case bankROM:
		return m.PeekROM(addr)
	case bankIO:
		return m.PeekIO(addr)
	}
	return m.Peek(addr)
}

func checkRange(addr uint16, n int) error {
	if n <= 0 || int(addr)+n > 0x10000 {
		return fmt.Errorf("emu: bad memory range $%04x+%d", addr, n)
	}
	return nil
}

// ReadMemory reads n bytes of a bank without side effects. At a stop the
// bytes that differ from what an earlier stop read are marked changed.
func (d *Debugger) ReadMemory(ctx context.Context, bank string, addr uint16, n int) (debugger.MemoryView, error) {
	b, err := bankOf(bank)
	if err != nil {
		return debugger.MemoryView{}, err
	}
	if err := checkRange(addr, n); err != nil {
		return debugger.MemoryView{}, err
	}
	first, last := addr>>8, (uint32(addr)+uint32(n)-1)>>8
	pages := make([][]byte, 0, last-uint32(first)+1)
	err = d.call(ctx, func(m *c64emu.Machine) {
		for p := uint32(first); p <= last; p++ {
			pg := make([]byte, 256)
			for i := range pg {
				pg[i] = peekBank(m, b, uint16(p<<8)+uint16(i))
			}
			pages = append(pages, pg)
		}
	})
	if err != nil {
		return debugger.MemoryView{}, err
	}
	data := make([]byte, n)
	ch := make([]bool, n)
	d.mu.Lock()
	stopped := d.state == debugger.Stopped
	for k, pg := range pages {
		key := memKey{bank: b, page: uint8(uint32(first) + uint32(k))}
		old := d.seen[key]
		if stopped {
			d.pages[key] = pg
		}
		for i := range pg {
			a := int(key.page)<<8 | i
			if a < int(addr) || a >= int(addr)+n {
				continue
			}
			data[a-int(addr)] = pg[i]
			ch[a-int(addr)] = old != nil && old[i] != pg[i]
		}
	}
	d.mu.Unlock()
	return debugger.MemoryView{Bank: bank, Addr: addr, Data: data, Changed: ch}, nil
}

func pokeBank(m *c64emu.Machine, bank byte, addr uint16, v byte) error {
	switch bank {
	case bankRAM:
		m.PokeRAM(addr, v)
	case bankIO:
		m.PokeIO(addr, v)
	case bankROM:
		return errors.New("emu: the ROM cannot be written")
	default:
		m.Poke(addr, v)
	}
	return nil
}

// WriteMemory writes bytes into a bank (the CPU's view writes as the CPU
// does: under a ROM into the RAM, in the I/O area to the chips).
func (d *Debugger) WriteMemory(ctx context.Context, bank string, addr uint16, data []byte) error {
	b, err := bankOf(bank)
	if err != nil {
		return err
	}
	if err := checkRange(addr, len(data)); err != nil {
		return err
	}
	if b == bankROM {
		return errors.New("emu: the ROM cannot be written")
	}
	buf := append([]byte(nil), data...)
	err = d.call(ctx, func(m *c64emu.Machine) {
		for i, v := range buf {
			_ = pokeBank(m, b, addr+uint16(i), v)
		}
	})
	if err != nil {
		return err
	}
	d.mu.Lock()
	clear(d.pages) // read again: the write may have side effects
	d.mu.Unlock()
	return nil
}

// WithHalted runs f on the machine's goroutine, so the machine does not run
// meanwhile (a running program goes on afterwards).
func (d *Debugger) WithHalted(ctx context.Context, f func(debugger.Halted) error) error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	if d.State() == debugger.Exited {
		return debugger.ErrExited
	}
	var ferr error
	err := d.call(ctx, func(m *c64emu.Machine) {
		ferr = f(heldMachine{m})
		if d.s.held.Load() {
			d.h.amend()
		}
	})
	if err != nil {
		return err
	}
	d.mu.Lock()
	clear(d.pages)
	d.mu.Unlock()
	return ferr
}

type heldMachine struct{ m *c64emu.Machine }

func (h heldMachine) PC() (uint16, error) { return h.m.Registers().PC, nil }

func (h heldMachine) Read(bank string, addr uint16, n int) ([]byte, error) {
	b, err := bankOf(bank)
	if err != nil {
		return nil, err
	}
	if err := checkRange(addr, n); err != nil {
		return nil, err
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = peekBank(h.m, b, addr+uint16(i))
	}
	return out, nil
}

func (h heldMachine) Write(bank string, addr uint16, data []byte) error {
	b, err := bankOf(bank)
	if err != nil {
		return err
	}
	if err := checkRange(addr, len(data)); err != nil {
		return err
	}
	for i, v := range data {
		if err := pokeBank(h.m, b, addr+uint16(i), v); err != nil {
			return err
		}
	}
	return nil
}

// SetDebugInfo replaces the source information after Apply Changes.
func (d *Debugger) SetDebugInfo(lines, _ debugger.Lines, table *debugger.LineTable) {
	d.mu.Lock()
	d.lines, d.table = lines, table
	d.mu.Unlock()
}

// CallStack rebuilds the call stack from the return addresses on the stack.
func (d *Debugger) CallStack(ctx context.Context) ([]debugger.Frame, error) {
	st := d.LastStop()
	if err := d.needStopped(); err != nil || st == nil {
		if err == nil {
			err = debugger.ErrNotStopped
		}
		return nil, err
	}
	var stack, code []byte
	err := d.call(ctx, func(m *c64emu.Machine) {
		stack = make([]byte, 256)
		for i := range stack {
			stack[i] = m.Peek(0x0100 + uint16(i))
		}
		code = make([]byte, 0x10000)
		for i := range code {
			code[i] = m.Peek(uint16(i))
		}
	})
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	lines := d.lines
	d.mu.Unlock()
	read := func(a uint16, n int) ([]byte, bool) {
		if int(a)+n > len(code) {
			return nil, false
		}
		return code[a : int(a)+n], true
	}
	frames, ok := debugger.WalkCallStack(st.Registers, read, lines)
	if !ok {
		return nil, debugger.ErrNotStopped
	}
	return frames, nil
}

// ---- points ----

const maxIgnore = 0xFFFF

// AddBreakpoint adds an execution breakpoint (or logpoint) on an address or
// on the code of a source line.
func (d *Debugger) AddBreakpoint(ctx context.Context, spec debugger.BreakpointSpec) (debugger.Point, error) {
	switch {
	case spec.Basic:
		return debugger.Point{}, ErrBuiltinNoBasic
	case spec.Space != binmon.MemMain:
		return debugger.Point{}, ErrBuiltinNoDrive
	case spec.Ignore < 0 || spec.Ignore > maxIgnore:
		return debugger.Point{}, fmt.Errorf("debugger: ignore count %d out of range", spec.Ignore)
	}
	c, err := compileCond(spec.Condition)
	if err != nil {
		return debugger.Point{}, err
	}
	if spec.Log != "" {
		if err := debugger.ValidateLogTemplate(spec.Log); err != nil {
			return debugger.Point{}, err
		}
	}
	p := &bpoint{Point: debugger.Point{Kind: debugger.PointBreak, Ignore: spec.Ignore, Log: spec.Log, Enabled: !spec.Disabled}, cond: c}
	if c != nil {
		p.Condition = c.text
	}
	if spec.File != "" {
		d.mu.Lock()
		lines := d.lines
		d.mu.Unlock()
		if lines == nil {
			return debugger.Point{}, debugger.ErrNoLines
		}
		as := dedupe(lines.AddrsOf(spec.File, spec.Line))
		if len(as) == 0 {
			return debugger.Point{}, debugger.ErrNoCode
		}
		p.Addrs, p.File, p.Line = as, spec.File, spec.Line
	} else {
		p.Addrs = []uint16{spec.Addr}
	}
	return d.addPoint(ctx, p)
}

func dedupe(a []uint16) []uint16 {
	out := append([]uint16(nil), a...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	k := 0
	for i, v := range out {
		if i == 0 || v != out[k-1] {
			out[k] = v
			k++
		}
	}
	return out[:k]
}

// AddWatchpoint adds a load, store or execute watchpoint on a range.
func (d *Debugger) AddWatchpoint(ctx context.Context, spec debugger.WatchSpec) (debugger.Point, error) {
	n := spec.Len
	if n == 0 {
		n = 1
	}
	switch {
	case n < 0 || int(spec.Addr)+n > 0x10000:
		return debugger.Point{}, fmt.Errorf("debugger: watch range $%04x+%d does not fit", spec.Addr, n)
	case spec.Mode < 1 || spec.Mode > 7:
		return debugger.Point{}, fmt.Errorf("debugger: invalid watch mode %d", spec.Mode)
	case spec.Ignore < 0 || spec.Ignore > maxIgnore:
		return debugger.Point{}, fmt.Errorf("debugger: ignore count %d out of range", spec.Ignore)
	}
	c, err := compileCond(spec.Condition)
	if err != nil {
		return debugger.Point{}, err
	}
	p := &bpoint{Point: debugger.Point{Kind: debugger.PointWatch, Start: spec.Addr, End: spec.Addr + uint16(n-1),
		Mode: spec.Mode, Ignore: spec.Ignore, Enabled: !spec.Disabled}, cond: c}
	if c != nil {
		p.Condition = c.text
	}
	return d.addPoint(ctx, p)
}

func (d *Debugger) addPoint(ctx context.Context, p *bpoint) (debugger.Point, error) {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return debugger.Point{}, debugger.ErrExited
	}
	p.ID = d.nextID
	d.nextID++
	d.points[p.ID] = p
	out := p.snapshot()
	d.mu.Unlock()
	if err := d.rebuild(ctx); err != nil {
		return out, err
	}
	d.events.push(debugger.Event{Kind: debugger.EventPointsChanged, State: d.State()})
	return out, nil
}

func (p *bpoint) snapshot() debugger.Point {
	q := p.Point
	q.Addrs = append([]uint16(nil), p.Addrs...)
	return q
}

// rebuild gives the hooks the new tables.
func (d *Debugger) rebuild(ctx context.Context) error {
	d.mu.Lock()
	var exec []uint16
	var watches []watchRange
	for _, p := range d.points {
		if !p.Enabled {
			continue
		}
		switch p.Kind {
		case debugger.PointBreak:
			exec = append(exec, p.Addrs...)
		case debugger.PointWatch:
			watches = append(watches, watchRange{lo: p.Start, hi: p.End, mode: p.Mode})
		}
	}
	d.mu.Unlock()
	return d.call(ctx, func(m *c64emu.Machine) { d.h.setTables(exec, watches) })
}

// AddBasicVarWatch is not offered.
func (d *Debugger) AddBasicVarWatch(context.Context, debugger.BasicVarSpec) (debugger.Point, error) {
	return debugger.Point{}, ErrBuiltinNoBasic
}

// RemovePoint removes a point.
func (d *Debugger) RemovePoint(ctx context.Context, id int) error {
	d.mu.Lock()
	_, ok := d.points[id]
	delete(d.points, id)
	d.mu.Unlock()
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	err := d.rebuild(ctx)
	d.events.push(debugger.Event{Kind: debugger.EventPointsChanged, State: d.State()})
	return err
}

// SetPointEnabled turns a point on or off.
func (d *Debugger) SetPointEnabled(ctx context.Context, id int, enabled bool) error {
	d.mu.Lock()
	p, ok := d.points[id]
	if ok {
		p.Enabled = enabled
	}
	d.mu.Unlock()
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	err := d.rebuild(ctx)
	d.events.push(debugger.Event{Kind: debugger.EventPointsChanged, State: d.State()})
	return err
}

// SetPointCondition replaces a point's condition ("" removes it).
func (d *Debugger) SetPointCondition(_ context.Context, id int, text string) error {
	c, err := compileCond(text)
	if err != nil {
		return err
	}
	d.mu.Lock()
	p, ok := d.points[id]
	if ok {
		p.cond, p.Condition = c, ""
		if c != nil {
			p.Condition = c.text
		}
	}
	d.mu.Unlock()
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	d.events.push(debugger.Event{Kind: debugger.EventPointsChanged, State: d.State()})
	return nil
}

// SetPointIgnore sets how many hits go by before one stops.
func (d *Debugger) SetPointIgnore(id, n int) error {
	if n < 0 || n > maxIgnore {
		return fmt.Errorf("debugger: ignore count %d out of range", n)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.points[id]
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	p.Ignore, p.Hits = n, 0
	return nil
}

// SetPointLog makes a breakpoint a logpoint ("" makes it stop again).
func (d *Debugger) SetPointLog(id int, template string) error {
	if template != "" {
		if err := debugger.ValidateLogTemplate(template); err != nil {
			return err
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.points[id]
	if !ok {
		return debugger.ErrNoSuchPoint
	}
	if p.Kind != debugger.PointBreak && template != "" {
		return errors.New("debugger: only a breakpoint can log")
	}
	p.Log = template
	return nil
}

// Points lists the points by id.
func (d *Debugger) Points() []debugger.Point {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]debugger.Point, 0, len(d.points))
	for _, p := range d.points {
		out = append(out, p.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---- what the built-in machine does not have ----

// SaveSnapshot is not offered.
func (d *Debugger) SaveSnapshot(context.Context, string) error { return notBuiltin("snapshots") }

// LoadSnapshot is not offered.
func (d *Debugger) LoadSnapshot(context.Context, string) error { return notBuiltin("snapshots") }

// History is not offered.
func (d *Debugger) History(context.Context, int) (debugger.History, error) {
	return debugger.History{}, notBuiltin("execution history")
}

// ResetStopwatch zeroes the cycle count of the stops.
func (d *Debugger) ResetStopwatch(ctx context.Context) error {
	return d.call(ctx, func(m *c64emu.Machine) {
		d.h.base = m.Cycles()
		d.h.prevCycles = 0
		d.h.amend()
	})
}

// MeasureFunction is not offered.
func (d *Debugger) MeasureFunction(context.Context, debugger.MeasureSpec) (debugger.MeasureResult, error) {
	return debugger.MeasureResult{}, notBuiltin("function timing")
}

// StartWriteCount is not offered.
func (d *Debugger) StartWriteCount(context.Context, uint16, uint16) error {
	return notBuiltin("write counts")
}

// WriteCounts is not offered.
func (d *Debugger) WriteCounts(context.Context) (*debugger.WriteCounts, error) {
	return nil, notBuiltin("write counts")
}

// StopWriteCount is not offered.
func (d *Debugger) StopWriteCount(context.Context) (*debugger.WriteCounts, error) {
	return nil, notBuiltin("write counts")
}

// ProfileStart is not offered.
func (d *Debugger) ProfileStart(context.Context) error { return notBuiltin("the profiler") }

// ProfileCollect is not offered.
func (d *Debugger) ProfileCollect(context.Context, bool) (*profiler.Profile, error) {
	return nil, notBuiltin("the profiler")
}

// CoverageCollect is not offered.
func (d *Debugger) CoverageCollect(context.Context) (*profiler.Profile, error) {
	return nil, notBuiltin("code coverage")
}

// PrepareHistory is not offered.
func (d *Debugger) PrepareHistory(context.Context, int) (int, error) {
	return 0, notBuiltin("execution history")
}

// CaptureVICFrame is not offered.
func (d *Debugger) CaptureVICFrame(context.Context, vicline.Options) (*vicline.Capture, error) {
	return nil, notBuiltin("VIC frame capture")
}

// CaptureHistory is not offered.
func (d *Debugger) CaptureHistory(context.Context, int) (debugger.HistoryCapture, error) {
	return debugger.HistoryCapture{}, notBuiltin("execution history")
}

// ---- events ----

// pump delivers events in order without blocking the machine's goroutine.
// When the reader falls far behind, log lines and errors are dropped; the
// state events never are.
type pump struct {
	mu      sync.Mutex
	cond    *sync.Cond
	q       []debugger.Event
	closed  bool
	out     chan debugger.Event
	stopped chan struct{}
	once    sync.Once
}

const maxQueued = 4096

func newPump() *pump {
	p := &pump{out: make(chan debugger.Event, 64), stopped: make(chan struct{})}
	p.cond = sync.NewCond(&p.mu)
	go p.run()
	return p
}

func (p *pump) push(ev debugger.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if len(p.q) >= maxQueued && (ev.Kind == debugger.EventLog || ev.Kind == debugger.EventError) {
		return
	}
	p.q = append(p.q, ev)
	p.cond.Signal()
}

func (p *pump) close() {
	p.mu.Lock()
	p.closed = true
	p.cond.Broadcast()
	p.mu.Unlock()
}

// abort stops the delivery: a reader that went away must not keep the
// goroutine alive.
func (p *pump) abort() {
	p.close()
	p.once.Do(func() { close(p.stopped) })
}

func (p *pump) run() {
	defer close(p.out)
	for {
		p.mu.Lock()
		for len(p.q) == 0 && !p.closed {
			p.cond.Wait()
		}
		if len(p.q) == 0 {
			p.mu.Unlock()
			return
		}
		ev := p.q[0]
		p.q[0] = debugger.Event{}
		p.q = p.q[1:]
		p.mu.Unlock()
		select {
		case p.out <- ev:
		case <-p.stopped:
			return
		}
	}
}
