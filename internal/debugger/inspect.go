package debugger

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/vice/binmon"
)

// ---- registers ----

// regMap knows the register ids of the machine; they differ between VICE
// machines and versions, so they are looked up by name.
type regMap struct {
	a, x, y, pc, sp, fl uint8
	lin, cyc, p0, p1    int // -1 when the machine has no such register
}

func newRegMap(meta []binmon.RegisterMeta) (regMap, error) {
	m := regMap{lin: -1, cyc: -1, p0: -1, p1: -1}
	need := map[string]*uint8{"A": &m.a, "X": &m.x, "Y": &m.y, "PC": &m.pc, "SP": &m.sp, "FL": &m.fl}
	found := map[string]bool{}
	for _, r := range meta {
		if dst, ok := need[r.Name]; ok {
			*dst = r.ID
			found[r.Name] = true
			continue
		}
		switch r.Name {
		case "LIN":
			m.lin = int(r.ID)
		case "CYC":
			m.cyc = int(r.ID)
		case "00":
			m.p0 = int(r.ID)
		case "01":
			m.p1 = int(r.ID)
		}
	}
	for name := range need {
		if !found[name] {
			return regMap{}, fmt.Errorf("debugger: VICE does not report register %s", name)
		}
	}
	return m, nil
}

// id resolves a register name accepted by SetRegister.
func (m regMap) id(name string) (id uint8, wide bool, ok bool) {
	switch strings.ToUpper(name) {
	case "A":
		return m.a, false, true
	case "X":
		return m.x, false, true
	case "Y":
		return m.y, false, true
	case "SP":
		return m.sp, false, true
	case "PC":
		return m.pc, true, true
	case "P", "FL":
		return m.fl, false, true
	}
	return 0, false, false
}

// convert turns VICE's register list into a Registers; a missing CPU
// register or a value too wide for its register is an error.
func (m regMap) convert(vals []binmon.RegisterValue) (Registers, error) {
	var r Registers
	var have [6]bool
	for _, v := range vals {
		id := int(v.ID)
		b := uint8(v.Value)
		wide := v.Value > 0xFF
		switch {
		case v.ID == m.pc:
			r.PC, have[0] = v.Value, true
		case v.ID == m.a:
			r.A, have[1] = b, true
		case v.ID == m.x:
			r.X, have[2] = b, true
		case v.ID == m.y:
			r.Y, have[3] = b, true
		case v.ID == m.sp:
			r.SP, have[4] = b, true
		case v.ID == m.fl:
			r.P, have[5] = b, true
		case id == m.lin:
			r.Raster, r.HasRaster = v.Value, true
			continue
		case id == m.cyc:
			r.Cycle = v.Value
			continue
		case id == m.p0:
			r.Port0 = b
		case id == m.p1:
			r.Port1 = b
		default:
			continue
		}
		if wide && v.ID != m.pc {
			return Registers{}, fmt.Errorf("debugger: register %d has the value %#x, more than 8 bits", v.ID, v.Value)
		}
	}
	for _, ok := range have {
		if !ok {
			return Registers{}, errors.New("debugger: VICE's registers lack a CPU register")
		}
	}
	return r, nil
}

// Registers returns the registers of the last stop and which of them changed
// since the stop before. The program must be stopped.
func (s *Session) Registers() (Registers, RegChanged, error) {
	st, err := s.stoppedStop()
	if err != nil {
		return Registers{}, RegChanged{}, err
	}
	return st.Registers, st.Changed, nil
}

func (s *Session) stoppedStop() (*Stop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.state {
	case Stopped:
		return s.last, nil
	case Exited:
		return nil, ErrExited
	}
	return nil, ErrNotStopped
}

// SetRegister writes a register (A, X, Y, SP, PC, P) of the stopped CPU. The
// current stop is replaced by one with the new values and reported again as
// an EventStopped.
func (s *Session) SetRegister(ctx context.Context, name string, value uint16) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	st, err := s.stoppedStop()
	if err != nil {
		return err
	}
	s.mu.Lock()
	id, wide, ok := s.b.regs.id(name)
	rm := s.b.regs
	c := s.b.c
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("debugger: unknown register %q", name)
	}
	if !wide && value > 0xFF {
		return fmt.Errorf("debugger: %s is 8 bits, %#x does not fit", strings.ToUpper(name), value)
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	vals, err := c.RegistersSet(cctx, binmon.MemMain, []binmon.RegisterValue{{ID: id, Value: value}})
	if err != nil {
		return err
	}
	regs, err := rm.convert(vals)
	if err != nil {
		return err
	}
	cp := *st
	cp.Registers = regs
	cp.PC = regs.PC
	cp.HasLine = false
	cp.File, cp.Line = "", 0
	if l := s.srcLines(); l != nil {
		if f, n, ok := l.LineAt(regs.PC); ok {
			cp.File, cp.Line, cp.HasLine = f, n, true
		}
	}
	s.mu.Lock()
	if s.state != Stopped {
		s.mu.Unlock()
		return ErrNotStopped
	}
	if s.baseRegs != nil {
		cp.Changed = diffRegs(*s.baseRegs, regs)
	}
	r := regs
	s.prevRegs = &r
	s.last = &cp
	s.cache.invalidateKeepSeen()
	s.mu.Unlock()
	s.broadcast()
	s.emit(Event{Kind: EventStopped, State: Stopped, Stop: &cp})
	s.rwModified(cctx, c)
	return nil
}

// ---- memory ----

// Memory banks of the C64 by the names VICE gives them.
const (
	BankCPU = "cpu" // what the CPU sees now (ROM, RAM and I/O as banked in)
	BankRAM = "ram" // the RAM under ROM and I/O
	BankROM = "rom"
	BankIO  = "io"
)

type cacheKey struct {
	bank uint16
	page uint8
}

const pageSize = 256

// memCache holds the pages read at the current stop, and the pages as they
// were when last read at an earlier stop (to mark changed bytes).
type memCache struct {
	pages map[cacheKey][]byte
	seen  map[cacheKey][]byte
}

// invalidate is called when the CPU runs: what was read becomes "seen".
func (m *memCache) invalidate() {
	if m.seen == nil {
		m.seen = map[cacheKey][]byte{}
	}
	for k, v := range m.pages {
		m.seen[k] = v
	}
	m.pages = map[cacheKey][]byte{}
}

// invalidateKeepSeen drops the pages of the current stop without touching
// what earlier stops saw (registers were edited: memory may follow).
func (m *memCache) invalidateKeepSeen() { m.pages = map[cacheKey][]byte{} }

// MemoryView is a read of memory. Changed[i] is true when byte i differs
// from what the same page held when it was last read at an earlier stop.
type MemoryView struct {
	Bank    string
	Addr    uint16
	Data    []byte
	Changed []bool
}

func (s *Session) bankID(name string) (uint16, error) {
	if name == "" {
		name = BankCPU
	}
	s.mu.Lock()
	id, ok := s.b.banks[name]
	if !ok && (name == BankRAM || name == BankIO) {
		// A machine without banking (xvic has only "default" and "cpu"):
		// its RAM and I/O are what the CPU sees.
		id, ok = s.b.banks[BankCPU]
	}
	s.mu.Unlock()
	if !ok {
		return 0, fmt.Errorf("debugger: VICE has no memory bank %q", name)
	}
	return id, nil
}

// ReadMemory reads n bytes from addr in a bank (BankCPU when empty). When the
// program is stopped the read is served from a page cache that is dropped
// when the CPU runs. Reading while the program runs pauses it for the read
// (no cache, no Changed).
func (s *Session) ReadMemory(ctx context.Context, bank string, addr uint16, n int) (MemoryView, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return MemoryView{}, fmt.Errorf("debugger: read of %d bytes at %s does not fit", n, hex4(addr))
	}
	id, err := s.bankID(bank)
	if err != nil {
		return MemoryView{}, err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return MemoryView{}, err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	s.mu.Lock()
	stopped := s.state == Stopped
	s.mu.Unlock()
	v := MemoryView{Bank: bank, Addr: addr}
	if !stopped {
		v.Data, err = c.MemoryGet(cctx, binmon.MemoryRange{Bank: id, Start: addr, End: addr + uint16(n-1)})
		return v, err
	}
	return s.cachedRead(cctx, c, id, v, n)
}

func (s *Session) cachedRead(ctx context.Context, c *binmon.Client, bank uint16, v MemoryView, n int) (MemoryView, error) {
	first, last := int(v.Addr)>>8, (int(v.Addr)+n-1)>>8
	lo, hi := -1, -1
	s.mu.Lock()
	for p := first; p <= last; p++ {
		if _, ok := s.cache.pages[cacheKey{bank, uint8(p)}]; !ok {
			if lo < 0 {
				lo = p
			}
			hi = p
		}
	}
	s.mu.Unlock()
	if lo >= 0 {
		start, end := uint16(lo<<8), uint16(hi<<8|0xFF)
		data, err := c.MemoryGet(ctx, binmon.MemoryRange{Bank: bank, Start: start, End: end})
		if err != nil {
			return MemoryView{}, err
		}
		s.mu.Lock()
		if s.state == Stopped {
			for p := lo; p <= hi; p++ {
				page := append([]byte(nil), data[(p-lo)*pageSize:(p-lo+1)*pageSize]...)
				s.cache.pages[cacheKey{bank, uint8(p)}] = page
			}
		}
		s.mu.Unlock()
		if s.State() != Stopped {
			return MemoryView{}, ErrNotStopped
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v.Data = make([]byte, 0, n)
	v.Changed = make([]bool, 0, n)
	for a := int(v.Addr); a < int(v.Addr)+n; a++ {
		k := cacheKey{bank, uint8(a >> 8)}
		page := s.cache.pages[k]
		if page == nil {
			return MemoryView{}, ErrNotStopped
		}
		b := page[a&0xFF]
		v.Data = append(v.Data, b)
		old := s.cache.seen[k]
		v.Changed = append(v.Changed, old != nil && old[a&0xFF] != b)
	}
	return v, nil
}

// WriteMemory writes bytes to a bank of the stopped or running machine
// (running: the CPU is paused for the write).
func (s *Session) WriteMemory(ctx context.Context, bank string, addr uint16, data []byte) error {
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return fmt.Errorf("debugger: write of %d bytes at %s does not fit", len(data), hex4(addr))
	}
	id, err := s.bankID(bank)
	if err != nil {
		return err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	if err := c.MemorySet(cctx, binmon.MemMain, id, addr, data, false); err != nil {
		return err
	}
	s.mu.Lock()
	for a := int(addr); a < int(addr)+len(data); a++ {
		k := cacheKey{id, uint8(a >> 8)}
		if page := s.cache.pages[k]; page != nil {
			page[a&0xFF] = data[a-int(addr)]
		}
	}
	s.mu.Unlock()
	s.rwModified(cctx, c)
	return nil
}

// Halted is what a short job sees of a CPU held in the monitor (see
// WithHalted): the program counter and the memory of any bank.
type Halted interface {
	PC() (uint16, error)
	Read(bank string, addr uint16, n int) ([]byte, error)
	Write(bank string, addr uint16, data []byte) error
}

// WithHalted runs f while the monitor holds the CPU, so that what f reads and
// writes is one consistent moment of the program: a running program is paused
// for it (no stop is reported) and goes on afterwards; a stopped one stays
// stopped. f should be quick: the program does not run meanwhile.
func (s *Session) WithHalted(ctx context.Context, f func(h Halted) error) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	c, release, err := s.halted(ctx)
	defer release()
	if err != nil {
		return err
	}
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	h := &heldCPU{s: s, c: c, ctx: cctx}
	err = f(h)
	if h.wrote {
		s.rwModified(cctx, c)
	}
	return err
}

type heldCPU struct {
	s     *Session
	c     *binmon.Client
	ctx   context.Context
	wrote bool // memory was written: the rewind timeline needs a new point
}

func (h *heldCPU) PC() (uint16, error) {
	h.s.mu.Lock()
	b := h.s.b
	h.s.mu.Unlock()
	regs, err := h.s.stopRegisters(h.ctx, b, nil)
	return regs.PC, err
}

func (h *heldCPU) Read(bank string, addr uint16, n int) ([]byte, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("debugger: read of %d bytes at %s does not fit", n, hex4(addr))
	}
	id, err := h.s.bankID(bank)
	if err != nil {
		return nil, err
	}
	return h.c.MemoryGet(h.ctx, binmon.MemoryRange{Bank: id, Start: addr, End: addr + uint16(n-1)})
}

func (h *heldCPU) Write(bank string, addr uint16, data []byte) error {
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return fmt.Errorf("debugger: write of %d bytes at %s does not fit", len(data), hex4(addr))
	}
	id, err := h.s.bankID(bank)
	if err != nil {
		return err
	}
	if err := h.c.MemorySet(h.ctx, binmon.MemMain, id, addr, data, false); err != nil {
		return err
	}
	h.wrote = true
	h.s.mu.Lock()
	for a := int(addr); a < int(addr)+len(data); a++ {
		k := cacheKey{id, uint8(a >> 8)}
		if page := h.s.cache.pages[k]; page != nil {
			page[a&0xFF] = data[a-int(addr)]
		}
	}
	// The same cells may be cached through another bank (the CPU's view of
	// the RAM just written): those pages are read again.
	for k := range h.s.cache.pages {
		if k.bank != id && int(k.page) >= int(addr)>>8 && int(k.page) <= (int(addr)+len(data)-1)>>8 {
			delete(h.s.cache.pages, k)
		}
	}
	h.s.mu.Unlock()
	return nil
}

// readCPU reads CPU-visible memory through the cache while stopped (used by
// the stack and access analysis). The caller holds opMu or runs on the event
// loop with the CPU halted.
func (s *Session) readCPU(ctx context.Context, c *binmon.Client, b *binding, addr uint16, n int) ([]byte, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("debugger: read of %d bytes at %s does not fit", n, hex4(addr))
	}
	return c.MemoryGet(ctx, binmon.MemoryRange{Bank: b.banks[BankCPU], Start: addr, End: addr + uint16(n-1)})
}

// ---- call stack ----

// Frame is one entry of the reconstructed call stack.
type Frame struct {
	// PC is where the frame is executing: the current PC for the innermost
	// frame, the return address of the call it made for the others.
	PC uint16
	// CallSite is the address of the JSR that made the call whose return
	// address is PC (zero for the innermost frame).
	CallSite uint16
	// Entry is the start of the routine the frame belongs to, known from the
	// JSR that called it; false for the outermost frame.
	Entry    uint16
	HasEntry bool
	// StackAddr is where the return address sits on the stack (zero for the
	// innermost frame).
	StackAddr uint16
	// Source position of the call site (of PC for the innermost frame).
	File    string
	Line    int
	HasLine bool
}

const maxFrames = 64

// CallStack rebuilds the call stack of the stopped program from the return
// addresses of JSR on the hardware stack, like a debugger without frame
// pointers has to. It scans $0100-$01FF upwards from SP and accepts a pair of
// bytes as a return address when the three bytes before the address it names
// hold a JSR whose operand is the target. It cannot tell a pushed value
// that looks like such an address from a real one, does not understand
// interrupt frames, and sees nothing of subroutines entered by JMP or by
// PHA/PHA/RTS tricks.
func (s *Session) CallStack(ctx context.Context) ([]Frame, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	st, err := s.stoppedStop()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	c := s.b.c
	id := s.b.banks[BankCPU]
	s.mu.Unlock()
	cctx, cancel := s.callCtx(ctx)
	defer cancel()
	read := func(a uint16, n int) ([]byte, bool) {
		v, err := s.cachedRead(cctx, c, id, MemoryView{Addr: a}, n)
		return v.Data, err == nil
	}
	frames, ok := WalkCallStack(st.Registers, read, s.srcLines())
	if !ok {
		return nil, ErrNotStopped
	}
	return frames, nil
}

// WalkCallStack rebuilds the call stack from the registers of a stop and
// the machine's memory as [Session.CallStack] describes; read gives n bytes
// of the CPU's view at an address (false: the memory could not be read).
// lines, when not nil, gives the source positions. It reports false when a
// read failed.
func WalkCallStack(regs Registers, read func(addr uint16, n int) ([]byte, bool), lines Lines) ([]Frame, bool) {
	var calls []Frame // innermost first; PC = return address, Entry = JSR target
	sp := int(regs.SP) + 1
	lookups := 0
	for sp+1 <= 0xFF && len(calls) < maxFrames && lookups < 128 {
		pair, ok := read(0x0100+uint16(sp), 2)
		if !ok {
			return nil, false
		}
		w := uint16(pair[0]) | uint16(pair[1])<<8
		if w < 2 || w >= 0xFFFF { // JSR at w-2 needs room; ra = w+1 must exist
			sp++
			continue
		}
		lookups++
		code, ok := read(w-2, 3)
		if !ok {
			return nil, false
		}
		if code[0] != 0x20 {
			sp++
			continue
		}
		calls = append(calls, Frame{
			PC: w + 1, CallSite: w - 2, Entry: uint16(code[1]) | uint16(code[2])<<8, HasEntry: true,
			StackAddr: 0x0100 + uint16(sp),
		})
		sp += 2
	}
	frames := make([]Frame, 0, len(calls)+1)
	top := Frame{PC: regs.PC}
	if len(calls) > 0 {
		top.Entry, top.HasEntry = calls[0].Entry, true
	}
	frames = append(frames, top)
	for i, f := range calls {
		fr := Frame{PC: f.PC, CallSite: f.CallSite, StackAddr: f.StackAddr}
		if i+1 < len(calls) {
			fr.Entry, fr.HasEntry = calls[i+1].Entry, true
		}
		frames = append(frames, fr)
	}
	if l := lines; l != nil {
		for i := range frames {
			a := frames[i].CallSite
			if i == 0 {
				a = frames[i].PC
			}
			if f, n, ok := l.LineAt(a); ok {
				frames[i].File, frames[i].Line, frames[i].HasLine = f, n, true
			}
		}
	}
	return frames, true
}

// LineAt maps an address to a source line through the session's Lines.
func (s *Session) LineAt(addr uint16) (file string, line int, ok bool) {
	if s.srcLines() == nil {
		return "", 0, false
	}
	return s.srcLines().LineAt(addr)
}

// ---- the instruction a watchpoint stopped after ----

// findAccess decodes the bytes before PC. It runs on the event loop with the
// CPU halted.
func (s *Session) findAccess(ctx context.Context, c *binmon.Client, b *binding, regs Registers, p *point) *Access {
	if p.Mode&binmon.OpExec != 0 && p.Mode&(binmon.OpLoad|binmon.OpStore) == 0 {
		return &Access{PC: regs.PC, Addr: regs.PC}
	}
	back := 3
	if int(regs.PC) < back {
		back = int(regs.PC)
	}
	if back == 0 {
		return nil
	}
	buf, err := s.readCPU(ctx, c, b, regs.PC-uint16(back), back)
	if err != nil {
		return nil
	}
	zp := func(a uint8) (uint8, bool) {
		v, err := s.readCPU(ctx, c, b, uint16(a), 1)
		if err != nil {
			return 0, false
		}
		return v[0], true
	}
	for size := 3; size >= 1; size-- {
		if size > back {
			continue
		}
		code := buf[back-size:]
		mode, class := classify(code[0])
		if class == accNone || modeLen(mode) != size || size == 1 {
			continue
		}
		addr, ok := effective(mode, code[1:], regs.X, regs.Y, zp)
		if !ok || addr < p.Start || addr > p.End {
			continue
		}
		read := class == accLoad || class == accRMW
		write := class == accStore || class == accRMW
		if (p.Mode&binmon.OpLoad != 0 && read) || (p.Mode&binmon.OpStore != 0 && write) {
			return &Access{PC: regs.PC - uint16(size), Addr: addr, Read: read, Write: write}
		}
	}
	return nil
}
