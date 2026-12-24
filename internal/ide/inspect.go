package ide

import (
	"context"
	"fmt"
	"image"
	"strings"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/c64/io"
	"pagezero/internal/c64/screen"
	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// Want says which parts of a [Snapshot] to read. The UI asks only for what
// its visible panels show.
type Want uint

// The parts of a snapshot.
const (
	WantRegs Want = 1 << iota
	WantStack
	WantDisasm
	WantMemory
	WantIO
	WantScreen
	WantVars
	WantPoints
	WantHistory
)

// Request is what to read.
type Request struct {
	Want Want
	// Memory: the address of the first byte and how many to read.
	MemAddr uint16
	MemLen  int
	// Disasm: how many instructions from PC, or from DisasmFrom when
	// DisasmAt is set.
	DisasmRows int
	DisasmAt   bool
	// Gfx and Heat say what WantMemGfx and WantHeat draw.
	Gfx        GfxRequest
	Heat       HeatRequest
	DisasmFrom uint16
	// History: how many instructions before the stop (default and maximum
	// as in the settings). It is read once per stop, see [Debug.Fetch].
	HistoryLen int
	// SIDChips: the addresses of the SID chips to read for WantSID (see
	// sidregs.go); none means the one at $D400.
	SIDChips []uint16
	// Live asks for the memory, screen and watch parts of a running program
	// (the live preview, the Watch tab): every read stops the program for a moment, so the UI
	// asks only at the rate of the user's setting.
	Live bool
	// Inline asks for the values of the lines near the stop (see
	// inlinevals.go): read together, once per request, after the registers.
	Inline []InlineSpan
}

// The parts of a snapshot added after the first panels: the watch
// expressions, the locals, the heat map and memory shown as graphics.
const (
	WantWatch Want = 1 << (10 + iota)
	WantLocals
	WantHeat
	WantMemGfx
)

// StackRow is one frame of the call stack, named.
type StackRow struct {
	Frame debugger.Frame
	Label string // label or function at the frame's address, with offset
}

// DisasmRow is one line of the disassembly.
type DisasmRow struct {
	m6502.Instr
	File    string
	Line    int
	HasLine bool
	Current bool // the instruction at PC
}

// MemSnap is a block of memory.
type MemSnap struct {
	Addr    uint16
	Data    []byte
	Changed []bool // changed since the previous stop
}

// IOChip is one chip's registers as read.
type IOChip struct {
	Chip *io.Chip
	Data []byte
}

// SymRow is a symbol near PC.
type SymRow struct {
	Name   string
	Addr   uint16
	Offset int // PC minus Addr for the symbol PC is in; 0 otherwise
	// Current is set on the symbol PC is in, also when PC is exactly on it.
	Current bool
}

// CVarRow is a C variable of the program with the bytes it holds.
type CVarRow struct {
	Name  string
	Func  string // the function a local belongs to; empty for a global
	Addr  uint16
	Data  []byte
	Local bool
	// Reg names the register Data was read from ("A": a parameter oscar64
	// passed in a register, at the first instruction of the function); Addr is
	// not where the value is then.
	Reg string
	// Unavailable is set for a variable that is not in memory at this stop
	// (a parameter passed in a register, inside the function); Data is empty.
	Unavailable bool
	// Gone is set with Unavailable for a variable the debug file has a location
	// list for, but none that covers this stop, or one that can not be read
	// safely (optimized out, an entry value, ...).
	Gone bool
}

// Snapshot is what the panels show for one stop. A part is nil when it was
// not asked for; Errs holds what failed, by part.
type Snapshot struct {
	Gen  uint64
	Stop *debugger.Stop
	// DriveUnit is the drive (8 to 11) the snapshot shows, or 0 for the
	// computer. A drive's snapshot has registers, disassembly, memory and
	// points only.
	DriveUnit int
	// Live is set on a snapshot read while the program ran (only Mem, Screen
	// and Watches are filled).
	Live   bool
	Regs   debugger.Registers
	Change debugger.RegChanged
	Stack  []StackRow
	Disasm []DisasmRow
	Mem    MemSnap
	IO     []IOChip
	Screen *image.NRGBA
	Vars   *basicvars.Result
	Syms   []SymRow
	// CVars are the C variables of the program, when the debug information
	// has them: the locals with static storage of the function PC is in, then
	// the globals.
	CVars []CVarRow
	// Locals are the locals and parameters of the function the stop is in
	// (WantLocals), as far as the debug information gives their places.
	Locals []CVarRow
	// Watches are the watch expressions of the project, evaluated at the
	// stop (WantWatch).
	Watches []WatchRow
	// Heat is the heat map (WantHeat) and HeatTotal the instructions counted
	// in it; Gfx is the memory drawn as graphics (WantMemGfx).
	Heat      *image.NRGBA
	HeatTotal uint64
	Gfx       *image.NRGBA
	// SID holds the registers of the SID chips asked for with WantSID.
	SID    []SIDRegs
	Points []debugger.Point
	// Inline holds the values of Request.Inline, in the same order (at most
	// MaxInlineSpans).
	Inline []InlineVal
	// History is the execution history before the stop, newest first. It is
	// empty with HistoryNone set when the debugger has no source for it (the
	// emulator was started without its text monitor).
	History     []HistoryRow
	HistoryNone bool
	// NoCharROM is set when the screen was drawn without glyphs because the
	// character ROM could not be read from VICE.
	NoCharROM bool
	// XWLost is set when the exact write count of the heat map ended without
	// being asked to (a new emulator refused its watchpoints): the layer
	// shows the counts so far and says to turn it off and on.
	XWLost bool
	// Errs holds the raw text of what could not be read; ErrKeys the id of
	// its translated sentence (see [ErrKey]).
	Errs    map[Want]string
	ErrKeys map[Want]string
}

func (s *Snapshot) fail(w Want, err error) {
	if s.Errs == nil {
		s.Errs = map[Want]string{}
	}
	if s.ErrKeys == nil {
		s.ErrKeys = map[Want]string{}
	}
	s.ErrKeys[w], s.Errs[w] = toolErr(err, "")
}

// Fetch reads what the request asks for from the stopped program. It makes
// its calls one after another with a timeout of its own; call it from a
// goroutine. It reads nothing when the program is running.
func (d *Debug) Fetch(ctx context.Context, req Request) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st := d.Status()
	snap := Snapshot{Gen: st.Gen, Stop: st.Stop}
	if req.Live && st.Active && st.State == debugger.Running && !st.Measure.Running {
		snap.Live = true
		d.fetchLive(ctx, req, &snap)
		return snap
	}
	if !st.Stopped() {
		return snap
	}
	if ds, ok := d.onDrive(); ok {
		d.fetchDrive(ctx, ds, req, &snap)
		return snap
	}
	if regs, ch, err := d.sess.Registers(); err == nil {
		snap.Regs, snap.Change = regs, ch
	} else {
		snap.fail(WantRegs, err)
	}
	if req.Want&WantPoints != 0 {
		snap.Points = d.sess.Points()
	}
	if len(req.Inline) > 0 && snap.Errs[WantRegs] == "" {
		d.fetchInline(ctx, req.Inline, snap.Regs, &snap)
	}
	if req.Want&WantStack != 0 {
		d.fetchStack(ctx, &snap)
	}
	if req.Want&WantDisasm != 0 {
		d.fetchDisasm(ctx, &snap, req.DisasmRows, req.DisasmAt, req.DisasmFrom)
	}
	if req.Want&WantHistory != 0 {
		d.fetchHistory(ctx, &snap, req.HistoryLen)
	}
	d.fetchMemory(ctx, req, &snap)
	if req.Want&WantIO != 0 {
		d.fetchIO(ctx, &snap)
	}
	if req.Want&WantSID != 0 {
		d.fetchSID(ctx, &snap, req.SIDChips)
	}
	if req.Want&WantScreen != 0 {
		d.fetchScreen(ctx, &snap)
	}
	if req.Want&WantHeat != 0 {
		d.fetchHeat(ctx, &snap, req.Heat)
	}
	if req.Want&WantMemGfx != 0 {
		d.fetchGfx(ctx, &snap, req.Gfx)
	}
	if req.Want&WantWatch != 0 {
		d.fetchWatches(ctx, &snap, false)
	}
	if req.Want&WantVars != 0 {
		d.fetchVars(ctx, &snap)
	}
	if req.Want&WantLocals != 0 {
		if snap.CVars == nil && !d.basic {
			d.fetchCVars(ctx, &snap)
		}
		for _, v := range snap.CVars {
			if v.Local {
				snap.Locals = append(snap.Locals, v)
			}
		}
	}
	return snap
}

func (d *Debug) fetchMemory(ctx context.Context, req Request, snap *Snapshot) {
	if req.Want&WantMemory == 0 || req.MemLen <= 0 {
		return
	}
	n := min(req.MemLen, 0x10000-int(req.MemAddr))
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, req.MemAddr, n)
	if err != nil {
		snap.fail(WantMemory, err)
		return
	}
	snap.Mem = MemSnap{Addr: req.MemAddr, Data: mv.Data, Changed: mv.Changed}
}

// fetchLive reads the parts that make sense while the program runs.
func (d *Debug) fetchLive(ctx context.Context, req Request, snap *Snapshot) {
	d.fetchMemory(ctx, req, snap)
	if req.Want&WantScreen != 0 {
		d.fetchScreen(ctx, snap)
	}
	if req.Want&WantWatch != 0 {
		d.fetchWatches(ctx, snap, true)
	}
}

func (d *Debug) fetchStack(ctx context.Context, snap *Snapshot) {
	frames, err := d.sess.CallStack(ctx)
	if err != nil {
		snap.fail(WantStack, err)
		return
	}
	snap.Stack = make([]StackRow, len(frames))
	for i, f := range frames {
		snap.Stack[i] = StackRow{Frame: f, Label: d.nameOf(f.PC)}
	}
}

// nameOf names an address by its function or label, "name+off".
func (d *Debug) nameOf(addr uint16) string {
	if d.dinfo() == nil {
		return ""
	}
	if f, ok := d.dinfo().FunctionAt(addr); ok {
		if off := int(addr) - int(f.Start); off > 0 {
			return fmt.Sprintf("%s+%d", f.Name, off)
		}
		return f.Name
	}
	if s, off, ok := d.dinfo().Symbol(addr); ok && off < 0x100 {
		if off > 0 {
			return fmt.Sprintf("%s+%d", s.Name, off)
		}
		return s.Name
	}
	return ""
}

func (d *Debug) fetchDisasm(ctx context.Context, snap *Snapshot, rows int, at bool, fromAddr uint16) {
	if rows <= 0 {
		return
	}
	pc := snap.Regs.PC
	from := pc
	if at {
		from = fromAddr
	}
	n := min(rows*3, 0x10000-int(from))
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, from, n)
	if err != nil {
		snap.fail(WantDisasm, err)
		return
	}
	var labels func(uint16) (string, bool)
	if d.dinfo() != nil {
		labels = d.dinfo().LabelAt
	}
	var ins []m6502.Instr
	if cpu, ok := m6502.ParseCPU(d.mach.CPU); ok && cpu != m6502.NMOS6502 {
		ins = m6502.DisassembleCPU(cpu, mv.Data, from, rows, labels, newMarker(d.marks, d.dinfo()))
	} else {
		ins = m6502.DisassembleWith(mv.Data, from, rows, labels, newMarker(d.marks, d.dinfo()))
	}
	snap.Disasm = make([]DisasmRow, len(ins))
	for i, in := range ins {
		r := DisasmRow{Instr: in, Current: in.Addr == pc}
		if d.dinfo() != nil {
			if loc, ok := d.dinfo().LineAt(in.Addr); ok {
				r.File, r.Line, r.HasLine = loc.File, loc.Line, true
			}
		}
		snap.Disasm[i] = r
	}
}

// fetchIO reads the I/O chips of the machine's profile for the I/O panel:
// the processor port from the CPU registers, every other chip's registers
// (one block, mirrors left out) from the I/O bank.
func (d *Debug) fetchIO(ctx context.Context, snap *Snapshot) {
	for _, c := range d.mach.IO {
		if isCPUPort(c) {
			snap.IO = append(snap.IO, IOChip{Chip: c, Data: []byte{snap.Regs.Port0, snap.Regs.Port1}})
			continue
		}
		mv, err := d.sess.ReadMemory(ctx, debugger.BankIO, c.Base, len(c.Regs))
		if err != nil {
			snap.fail(WantIO, err)
			return
		}
		snap.IO = append(snap.IO, IOChip{Chip: c, Data: mv.Data})
	}
}

// isCPUPort reports whether c is the 6510's processor port ($00/$01), which
// the monitor gives with the registers.
func isCPUPort(c *io.Chip) bool { return c.Base == 0 && c.Last == 1 }

// ErrNoScreenView is the Screen panel's error on a machine whose video chip
// it does not draw (the MEGA65's VIC-IV).
var ErrNoScreenView = fmt.Errorf("%w: the screen view draws VIC-II screens only", debugger.ErrUnsupported)

func (d *Debug) fetchScreen(ctx context.Context, snap *Snapshot) {
	if d.mach.Emulator == machine.EmulatorMEGA65 {
		snap.fail(WantScreen, ErrNoScreenView)
		return
	}
	vic, err := d.sess.ReadMemory(ctx, debugger.BankIO, 0xD000, 0x2F)
	if err != nil {
		snap.fail(WantScreen, err)
		return
	}
	cia, err := d.sess.ReadMemory(ctx, debugger.BankIO, 0xDD00, 1)
	if err != nil {
		snap.fail(WantScreen, err)
		return
	}
	colour, err := d.sess.ReadMemory(ctx, debugger.BankIO, 0xD800, 1000)
	if err != nil {
		snap.fail(WantScreen, err)
		return
	}
	// Only the 16 KiB the VIC sees is read, from RAM (never ROM or I/O).
	bank := 3 - int(cia.Data[0]&3)
	ram := make([]byte, 0x10000)
	mv, err := d.sess.ReadMemory(ctx, debugger.BankRAM, uint16(bank*0x4000), 0x4000)
	if err != nil {
		snap.fail(WantScreen, err)
		return
	}
	copy(ram[bank*0x4000:], mv.Data)

	// The character ROM is read from VICE once per session; it is never part
	// of this program.
	d.mu.Lock()
	rom := d.charROM
	d.mu.Unlock()
	if rom == nil {
		if cr, err := d.sess.ReadMemory(ctx, debugger.BankROM, 0xD000, 0x1000); err == nil && len(cr.Data) == 0x1000 {
			rom = cr.Data
			d.mu.Lock()
			d.charROM = rom
			d.mu.Unlock()
		} else {
			snap.NoCharROM = true
		}
	}
	snap.Screen = screen.Render(&screen.Snapshot{
		RAM: ram, VIC: vic.Data, ColorRAM: colour.Data, CIA2PortA: cia.Data[0], CharROM: rom,
	})
}

func (d *Debug) fetchVars(ctx context.Context, snap *Snapshot) {
	if !d.basic {
		if d.fetchCVars(ctx, snap) {
			return
		}
		d.fetchSymbols(snap)
		return
	}
	// The monitor's answer cannot declare 64 KiB in one piece: two halves.
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankRAM, base, 0x8000)
		if err != nil {
			snap.fail(WantVars, err)
			return
		}
		mem = append(mem, mv.Data...)
	}
	res, err := basicvars.Read(mem, nil)
	if err != nil {
		snap.fail(WantVars, err)
		return
	}
	snap.Vars = res
}

// fetchSymbols lists the symbols around PC: the ones before it (the routine
// it is in) and after it.
func (d *Debug) fetchSymbols(snap *Snapshot) {
	if d.dinfo() == nil {
		return
	}
	pc := snap.Regs.PC
	syms := d.dinfo().Symbols()
	lo, hi := 0, len(syms)
	for lo < hi { // first symbol above PC
		m := (lo + hi) / 2
		if syms[m].Addr > pc {
			hi = m
		} else {
			lo = m + 1
		}
	}
	from := max(lo-6, 0)
	to := min(lo+6, len(syms))
	for _, s := range syms[from:to] {
		snap.Syms = append(snap.Syms, SymRow{Name: s.Name, Addr: s.Addr, Offset: 0})
	}
	if s, off, ok := d.dinfo().Symbol(pc); ok {
		for i := range snap.Syms {
			if snap.Syms[i].Addr == s.Addr && snap.Syms[i].Name == s.Name {
				snap.Syms[i].Offset = off
				snap.Syms[i].Current = true
			}
		}
	}
}

// fetchCVars reads the C variables the debug information knows: the locals of
// the current function that have an address (static storage) or an offset
// from a frame register the debugger can read (llvm-mos: its software stack
// pointer, in zero page), then the globals, at most debugger.MaxVariables of
// them. A local that the compiler keeps in a register, or whose frame is not
// set up yet (the first instructions of a function), has no row or a wrong
// value; the debug file does not say where it is live. It reports whether there was anything to
// show.
func (d *Debug) fetchCVars(ctx context.Context, snap *Snapshot) bool {
	if d.dinfo() == nil {
		return false
	}
	var rows []CVarRow
	var sizes []int // bytes to read per row; 0 for a row that is not read from memory
	add := func(name, fn string, addr uint16, size int, local bool) {
		if len(rows) < debugger.MaxVariables {
			rows = append(rows, CVarRow{Name: name, Func: fn, Addr: addr, Local: local})
			sizes = append(sizes, max(size, 1))
		}
	}
	if f, ok := d.dinfo().FunctionAt(snap.Regs.PC); ok {
		locals := d.dinfo().LocalsOf(f.Name)
		bases := d.frameBases(ctx, locals)
		frame := d.frameReadiness(ctx, f, locals)
		callsKnown, calls := false, true
		params := d.paramPlaces(ctx, f, locals, snap.Regs.PC)
		var cc cc65State
		for i, l := range locals {
			switch {
			case l.CC65Frame:
				if len(rows) >= debugger.MaxVariables {
					break
				}
				if !cc.done {
					cc.frame, cc.ok = d.cc65Base(ctx, f, snap.Regs.PC, locals)
					cc.done = true
				}
				size := l.Size
				if cc.ok {
					switch {
					case l.CC65RegArg:
						size = cc.frame.argSize
					case size < 1 && l.Offset > 0 && cc.frame.argsKnown:
						// the highest argument: what the function pops, less the
						// arguments below it
						size = min(cc.frame.argsTotal-(l.Offset-cc.frame.argSize), 64)
					}
				}
				if !cc.ok || size < 1 {
					rows = append(rows, CVarRow{Name: l.Name, Func: f.Name, Local: true, Unavailable: true, Gone: true})
					sizes = append(sizes, 0)
					break
				}
				add(l.Name, f.Name, uint16(int(cc.frame.base)+l.Offset), size, true)
			case l.RegBank:
				if len(rows) >= debugger.MaxVariables {
					break
				}
				if rb, ok := d.regBank(); ok && l.Size > 0 && int(rb)+l.Offset+l.Size <= 0x100 {
					add(l.Name, f.Name, rb+uint16(l.Offset), l.Size, true)
				} else {
					rows = append(rows, CVarRow{Name: l.Name, Func: f.Name, Local: true, Unavailable: true, Gone: true})
					sizes = append(sizes, 0)
				}
			case l.Loc != nil:
				if len(rows) >= debugger.MaxVariables {
					break
				}
				hide := !frame.ready(l, snap.Regs.PC)
				if !callsKnown {
					callsKnown, calls = true, d.functionCalls(ctx, f)
				}
				rows, sizes = append(rows, d.locRow(ctx, snap, f, l, bases, hide, calls)), append(sizes, 0)
			case l.HasAddr && l.CellUnsure:
				switch shown := params[i]; shown {
				case paramCells:
					add(l.Name, f.Name, l.Addr, l.Size, true)
				case paramRegs, paramMissing:
					if len(rows) >= debugger.MaxVariables {
						break
					}
					row := CVarRow{Name: l.Name, Func: f.Name, Addr: l.Addr, Local: true, Unavailable: true}
					if shown == paramRegs {
						row.Unavailable, row.Reg, row.Data = false, "A", []byte{snap.Regs.A}
						if l.Size == 2 {
							row.Reg, row.Data = "A,X", []byte{snap.Regs.A, snap.Regs.X}
						}
					}
					rows, sizes = append(rows, row), append(sizes, 0)
				}
			case l.HasAddr:
				add(l.Name, f.Name, l.Addr, l.Size, true)
			case l.HasOffset && l.HasFrameReg:
				if !frame.ready(l, snap.Regs.PC) {
					// the frame register is not set up, or the argument not stored
					// into its slot yet
					if len(rows) < debugger.MaxVariables {
						rows = append(rows, CVarRow{Name: l.Name, Func: f.Name, Local: true, Unavailable: true, Gone: true})
						sizes = append(sizes, 0)
					}
					break
				}
				if base, ok := bases[l.FrameReg]; ok {
					add(l.Name, f.Name, uint16(int(base)+l.Offset), l.Size, true)
				}
			}
		}
	}
	for _, v := range d.dinfo().Variables {
		add(v.Name, "", v.Addr, v.Size, false)
	}
	if len(rows) == 0 {
		return false
	}
	var specs []debugger.VarSpec
	for i, n := range sizes {
		if n > 0 {
			specs = append(specs, debugger.VarSpec{Addr: rows[i].Addr, Size: n})
		}
	}
	data, err := d.sess.ReadVariables(ctx, specs)
	if err != nil {
		snap.fail(WantVars, err)
		return true
	}
	k := 0
	for i := range rows {
		if sizes[i] == 0 {
			continue
		}
		if k < len(data) {
			rows[i].Data = data[k]
		}
		k++
	}
	snap.CVars = rows
	return true
}

// paramPlaces looks at the code of the function the stop is in and says, for
// each of its locals (by index), whether a value of an oscar64 parameter can be
// shown; the other locals are paramHidden.
func (d *Debug) paramPlaces(ctx context.Context, f debuginfo.Function, locals []debuginfo.Local, pc uint16) []paramShown {
	var idx []int
	var cells []paramSlot
	for i, l := range locals {
		if l.HasAddr && l.CellUnsure {
			idx = append(idx, i)
			cells = append(cells, paramSlot{addr: int(l.Addr), size: max(l.Size, 1)})
		}
	}
	out := make([]paramShown, len(locals))
	if len(idx) == 0 {
		return out
	}
	end := int(f.End)
	if f.End == 0 {
		end = 0x10000
	}
	n := min(end-int(f.Start), maxCodeScan)
	var facts codeFacts
	facts.unsure = true // the code could not be read: nothing is shown as a value
	if n > 0 {
		if mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, f.Start, n); err == nil && len(mv.Data) > 0 {
			facts = analyzeCode(mv.Data, f.Start)
		}
	}
	for k, shown := range placeParams(&facts, cells, pc == f.Start) {
		out[idx[k]] = shown
	}
	return out
}

// frameState says from which address on the frame-relative variables of a
// function can be read.
type frameState struct {
	known      bool
	locals     uint16 // the frame register is set up from here on
	params     uint16 // and the arguments are stored in their slots from here on
	paramsKnow bool   // the stores of all arguments were found
	// gaps are address ranges [lo, hi) where the frame register is being
	// changed back (an epilogue): nothing is shown there.
	gaps [][2]uint16
}

// ready reports whether a frame-relative local can be read at pc.
func (f frameState) ready(l debuginfo.Local, pc uint16) bool {
	if !f.known || !(l.HasFrameReg) {
		return false
	}
	for _, g := range f.gaps {
		if pc >= g[0] && pc < g[1] {
			return false
		}
	}
	if l.Class == "param" {
		return f.paramsKnow && pc >= f.params
	}
	return pc >= f.locals
}

// frameReadiness reads the code of a function whose locals are relative to a
// frame register in zero page (llvm-mos at -O0) and finds when its prologue
// is done: the last write of the register before the first branch or call, and
// the stores through a zero-page pointer that write the arguments into their
// slots (as many bytes of stores as the parameters have bytes: checked on
// real code, where a 4-byte argument is written byte by byte after the line
// table's prologue_end). Before those addresses the slots hold the caller's
// data, so nothing is shown from them.
func (d *Debug) frameReadiness(ctx context.Context, f debuginfo.Function, locals []debuginfo.Local) frameState {
	var reg uint16
	haveReg := false
	nbytes := 0
	for _, l := range locals {
		if l.HasFrameReg && (l.HasOffset || l.Loc.UsesFrame()) {
			reg, haveReg = l.FrameReg, true
			if l.Class == "param" {
				nbytes += max(l.Size, 1)
			}
		}
	}
	if !haveReg || reg >= 0xFF {
		return frameState{}
	}
	end := int(f.End)
	if f.End == 0 {
		end = 0x10000
	}
	n := min(end-int(f.Start), maxCodeScan)
	if f.Body != 0 { // oscar64: the whole function is needed
		n = min(end-int(f.Start), maxFrameScan)
	}
	if n <= 0 {
		return frameState{}
	}
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, f.Start, n)
	if err != nil || len(mv.Data) == 0 {
		return frameState{}
	}
	if f.Body != 0 { // oscar64: the line table says where the prologue ends
		return oscarFrame(mv.Data, f, reg, n == end-int(f.Start))
	}
	facts := analyzeCode(mv.Data, f.Start)
	st := frameState{known: true, locals: max(facts.writeEnd[reg], facts.writeEnd[reg+1]), paramsKnow: true}
	if st.locals == 0 {
		return frameState{} // no write of the frame register found: nothing is proved
	}
	st.params = st.locals
	if nbytes > 0 {
		if len(facts.indStores) < nbytes {
			st.paramsKnow = false
		} else {
			st.params = max(st.params, facts.indStores[nbytes-1])
		}
	}
	return st
}

// frameBases reads the frame registers (16-bit values in zero page) the
// locals are relative to.
func (d *Debug) frameBases(ctx context.Context, locals []debuginfo.Local) map[uint16]uint16 {
	var regs []uint16
	var specs []debugger.VarSpec
	seen := map[uint16]bool{}
	for _, l := range locals {
		if (l.HasOffset || l.Loc.UsesFrame()) && l.HasFrameReg && !l.HasAddr && !seen[l.FrameReg] && len(regs) < 4 {
			seen[l.FrameReg] = true
			regs = append(regs, l.FrameReg)
			specs = append(specs, debugger.VarSpec{Addr: l.FrameReg, Size: 2})
		}
	}
	if len(specs) == 0 {
		return nil
	}
	data, err := d.sess.ReadVariables(ctx, specs)
	if err != nil {
		return nil
	}
	out := map[uint16]uint16{}
	for i, r := range regs {
		if i < len(data) && len(data[i]) == 2 {
			out[r] = uint16(data[i][0]) | uint16(data[i][1])<<8
		}
	}
	return out
}

// locRow evaluates a location from the DWARF location lists at this stop. The
// value is shown only when a range covers the stop's address and every piece
// of the variable can be read; otherwise the row says it is not available.
// hide leaves frame-relative pieces out (the frame is not set up yet). f is the
// function the stop is in.
func (d *Debug) locRow(ctx context.Context, snap *Snapshot, f debuginfo.Function, l debuginfo.Local, bases map[uint16]uint16, hide, calls bool) CVarRow {
	row := CVarRow{Name: l.Name, Func: l.Func, Local: true, Unavailable: true, Gone: true}
	var pieces []debuginfo.LocPiece
	for _, r := range l.Loc.Ranges {
		if uint32(snap.Regs.PC) >= r.Lo && uint32(snap.Regs.PC) < r.Hi {
			pieces = r.Pieces
			// The registers: the lists of llvm-mos keep a value in a register or
			// an imaginary register across a call, which clobbers it (real: a
			// parameter "in Y" and one in RC4 after a call to another function),
			// and a single location for the whole function holds at its first
			// instruction only. So a function that calls anything shows its
			// register values at the first instruction only, and one with a
			// single whole-function location too.
			whole := r.Lo == 0 && r.Hi == 0x10000
			if snap.Regs.PC != f.Start && (calls || whole) {
				for _, p := range pieces {
					if p.Kind == debuginfo.PieceCPU || p.Kind == debuginfo.PieceZP {
						return row
					}
				}
			}
			break
		}
	}
	if len(pieces) == 0 {
		return row
	}
	var data []byte
	var kinds []string
	for _, p := range pieces {
		n := p.Size
		if n < 1 || n > 64 || len(data)+n > 64 {
			return row
		}
		switch p.Kind {
		case debuginfo.PieceCPU:
			switch p.Reg {
			case 0:
				data = append(data, snap.Regs.A)
			case 1:
				data = append(data, snap.Regs.X)
			case 2:
				data = append(data, snap.Regs.Y)
			default:
				return row
			}
			kinds = append(kinds, [...]string{"A", "X", "Y"}[p.Reg])
		case debuginfo.PieceConst:
			for i := 0; i < n; i++ {
				data = append(data, byte(p.Const>>(8*uint(min(i, 7)))))
				if i >= 8 {
					data[len(data)-1] = byte(int64(p.Const) >> 63) // sign extension of a long constant
				}
			}
			kinds = append(kinds, "const")
		case debuginfo.PieceZP, debuginfo.PieceMem, debuginfo.PieceFrame:
			addr := int(p.Addr)
			if p.Kind == debuginfo.PieceFrame {
				base, ok := bases[l.FrameReg]
				if hide || !ok {
					return row
				}
				addr = int(base) + p.Off
			}
			if addr < 0 || addr+n > 0x10000 {
				return row
			}
			got, err := d.sess.ReadVariables(ctx, []debugger.VarSpec{{Addr: uint16(addr), Size: n}})
			if err != nil || len(got) != 1 || len(got[0]) != n {
				return row
			}
			data = append(data, got[0]...)
			if p.Kind == debuginfo.PieceZP {
				kinds = append(kinds, "reg")
			} else if len(pieces) == 1 {
				row.Addr = uint16(addr)
			} else {
				kinds = append(kinds, "mem")
			}
		default: // optimized out
			return row
		}
	}
	if l.Size > 0 && len(data) != l.Size {
		return row // some bytes have no location
	}
	row.Unavailable, row.Gone, row.Data = false, false, data
	if len(kinds) > 0 {
		row.Reg = strings.Join(kinds, ",")
	}
	return row
}

// functionCalls reports whether the code of a function calls (JSR) or jumps out
// (JMP); true when the code can not be read.
func (d *Debug) functionCalls(ctx context.Context, f debuginfo.Function) bool {
	end := int(f.End)
	if f.End == 0 {
		end = 0x10000
	}
	n := min(end-int(f.Start), maxCodeScan)
	if n <= 0 {
		return true
	}
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, f.Start, n)
	if err != nil || len(mv.Data) == 0 {
		return true
	}
	facts := analyzeCode(mv.Data, f.Start)
	return facts.calls || facts.unsure
}
