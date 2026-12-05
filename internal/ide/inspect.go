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
	// Disasm: how many instructions from PC.
	DisasmRows int
	// History: how many instructions before the stop (default and maximum
	// as in the settings). It is read once per stop, see [Debug.Fetch].
	HistoryLen int
}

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
}

// Snapshot is what the panels show for one stop. A part is nil when it was
// not asked for; Errs holds what failed, by part.
type Snapshot struct {
	Gen    uint64
	Stop   *debugger.Stop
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
	CVars  []CVarRow
	Points []debugger.Point
	// History is the execution history before the stop, newest first. It is
	// empty with HistoryNone set when the debugger has no source for it (the
	// emulator was started without its text monitor).
	History     []HistoryRow
	HistoryNone bool
	// NoCharROM is set when the screen was drawn without glyphs because the
	// character ROM could not be read from VICE.
	NoCharROM bool
	Errs      map[Want]string
}

func (s *Snapshot) fail(w Want, err error) {
	if s.Errs == nil {
		s.Errs = map[Want]string{}
	}
	s.Errs[w] = clip(err.Error())
}

// Fetch reads what the request asks for from the stopped program. It makes
// its calls one after another with a timeout of its own; call it from a
// goroutine. It reads nothing when the program is running.
func (d *Debug) Fetch(ctx context.Context, req Request) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st := d.Status()
	snap := Snapshot{Gen: st.Gen, Stop: st.Stop}
	if !st.Stopped() {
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
	if req.Want&WantStack != 0 {
		d.fetchStack(ctx, &snap)
	}
	if req.Want&WantDisasm != 0 {
		d.fetchDisasm(ctx, &snap, req.DisasmRows)
	}
	if req.Want&WantHistory != 0 {
		d.fetchHistory(ctx, &snap, req.HistoryLen)
	}
	if req.Want&WantMemory != 0 && req.MemLen > 0 {
		n := min(req.MemLen, 0x10000-int(req.MemAddr))
		mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, req.MemAddr, n)
		if err != nil {
			snap.fail(WantMemory, err)
		} else {
			snap.Mem = MemSnap{Addr: req.MemAddr, Data: mv.Data, Changed: mv.Changed}
		}
	}
	if req.Want&WantIO != 0 {
		d.fetchIO(ctx, &snap)
	}
	if req.Want&WantScreen != 0 {
		d.fetchScreen(ctx, &snap)
	}
	if req.Want&WantVars != 0 {
		d.fetchVars(ctx, &snap)
	}
	return snap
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
	if d.info == nil {
		return ""
	}
	if f, ok := d.info.FunctionAt(addr); ok {
		if off := int(addr) - int(f.Start); off > 0 {
			return fmt.Sprintf("%s+%d", f.Name, off)
		}
		return f.Name
	}
	if s, off, ok := d.info.Symbol(addr); ok && off < 0x100 {
		if off > 0 {
			return fmt.Sprintf("%s+%d", s.Name, off)
		}
		return s.Name
	}
	return ""
}

func (d *Debug) fetchDisasm(ctx context.Context, snap *Snapshot, rows int) {
	if rows <= 0 {
		return
	}
	pc := snap.Regs.PC
	n := min(rows*3, 0x10000-int(pc))
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, pc, n)
	if err != nil {
		snap.fail(WantDisasm, err)
		return
	}
	var labels func(uint16) (string, bool)
	if d.info != nil {
		labels = d.info.LabelAt
	}
	ins := m6502.Disassemble(mv.Data, pc, rows, labels)
	snap.Disasm = make([]DisasmRow, len(ins))
	for i, in := range ins {
		r := DisasmRow{Instr: in, Current: in.Addr == pc}
		if d.info != nil {
			if loc, ok := d.info.LineAt(in.Addr); ok {
				r.File, r.Line, r.HasLine = loc.File, loc.Line, true
			}
		}
		snap.Disasm[i] = r
	}
}

// ioBlocks are the I/O areas read for the I/O panel.
var ioBlocks = []struct {
	chip func() *io.Chip
	base uint16
	n    int
}{
	{func() *io.Chip { return io.VIC }, 0xD000, 0x2F},
	{func() *io.Chip { return io.SID }, 0xD400, 0x1D},
	{func() *io.Chip { return io.CIA1 }, 0xDC00, 0x10},
	{func() *io.Chip { return io.CIA2 }, 0xDD00, 0x10},
}

func (d *Debug) fetchIO(ctx context.Context, snap *Snapshot) {
	port := []byte{snap.Regs.Port0, snap.Regs.Port1}
	snap.IO = append(snap.IO, IOChip{Chip: io.Port, Data: port})
	for _, b := range ioBlocks {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankIO, b.base, b.n)
		if err != nil {
			snap.fail(WantIO, err)
			return
		}
		snap.IO = append(snap.IO, IOChip{Chip: b.chip(), Data: mv.Data})
	}
}

func (d *Debug) fetchScreen(ctx context.Context, snap *Snapshot) {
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
	if d.info == nil {
		return
	}
	pc := snap.Regs.PC
	syms := d.info.Symbols()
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
	if s, off, ok := d.info.Symbol(pc); ok {
		for i := range snap.Syms {
			if snap.Syms[i].Addr == s.Addr && snap.Syms[i].Name == s.Name {
				snap.Syms[i].Offset = off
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
	if d.info == nil {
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
	if f, ok := d.info.FunctionAt(snap.Regs.PC); ok {
		locals := d.info.LocalsOf(f.Name)
		bases := d.frameBases(ctx, locals)
		for _, l := range locals {
			switch {
			case l.HasAddr && l.MaybeInA:
				switch d.regParam(ctx, f, l) {
				case paramInCell:
					add(l.Name, f.Name, l.Addr, l.Size, true)
				case paramInA:
					if len(rows) >= debugger.MaxVariables {
						break
					}
					row := CVarRow{Name: l.Name, Func: f.Name, Addr: l.Addr, Local: true, Unavailable: true}
					if snap.Regs.PC == f.Start {
						row.Unavailable, row.Reg, row.Data = false, "A", []byte{snap.Regs.A}
					}
					rows, sizes = append(rows, row), append(sizes, 0)
				}
				// otherwise it is not known where the value is: no row
			case l.HasAddr:
				add(l.Name, f.Name, l.Addr, l.Size, true)
			case l.HasOffset && l.HasFrameReg:
				if base, ok := bases[l.FrameReg]; ok {
					add(l.Name, f.Name, uint16(int(base)+l.Offset), l.Size, true)
				}
			}
		}
	}
	for _, v := range d.info.Variables {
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

// isFlow reports whether a mnemonic branches, jumps or calls.
func isFlow(mn string) bool {
	switch mn {
	case "JSR", "JMP", "BCC", "BCS", "BEQ", "BNE", "BMI", "BPL", "BVC", "BVS":
		return true
	}
	return false
}

// Where a one-byte first parameter of an oscar64 function is.
type paramPlace int

const (
	paramUnknown paramPlace = iota
	paramInCell             // in the zero-page cell the debug file names
	paramInA                // in the A register at the function's first instruction
)

// maxRegParamScan is how many bytes of a function are read to find out where
// its first parameter is.
const maxRegParamScan = 512

// regParam decides, from the function's code in memory, where the first
// one-byte parameter of an oscar64 function is. oscar64 passes it in the A
// register when the callee's code takes it from there, and then never writes
// the cell its debug file names. So:
//
//   - the code reads the cell (an instruction with that zero-page operand): the
//     caller stored the value, the cell is valid;
//   - else, when the first instruction that touches A reads it before the
//     function branches, calls or returns (STA, ADC, CMP, TAX ...): the
//     parameter came in A, and is known only at the first instruction;
//   - else not known (paramUnknown): never a guess.
func (d *Debug) regParam(ctx context.Context, f debuginfo.Function, l debuginfo.Local) paramPlace {
	end := int(f.End)
	if f.End == 0 {
		end = 0x10000
	}
	n := min(end-int(f.Start), maxRegParamScan)
	if n <= 0 || l.Addr > 0xFF {
		return paramUnknown
	}
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, f.Start, n)
	if err != nil || len(mv.Data) == 0 {
		return paramUnknown
	}
	ins := m6502.Disassemble(mv.Data, f.Start, len(mv.Data), nil)
	for _, in := range ins {
		// a plain read or write of the cell: not indexed, not a pointer, not a
		// branch or jump whose target happens to be the number
		if !in.Data && in.HasTarget && in.Target == l.Addr && len(in.Text) > 3 && !strings.ContainsAny(in.Text, ",(") && !isFlow(in.Text[:3]) {
			return paramInCell
		}
	}
	for _, in := range ins {
		if in.Data || len(in.Text) < 3 {
			return paramUnknown
		}
		switch mn := in.Text[:3]; mn {
		case "STA", "ADC", "SBC", "AND", "ORA", "EOR", "CMP", "TAX", "TAY", "PHA", "BIT":
			return paramInA
		case "ASL", "LSR", "ROL", "ROR":
			if in.Text == mn+" A" {
				return paramInA
			}
		case "LDA", "TXA", "TYA", "PLA":
			return paramUnknown // A is written before it is read
		case "JSR", "JMP", "RTS", "RTI", "BRK", "BCC", "BCS", "BEQ", "BNE", "BMI", "BPL", "BVC", "BVS":
			return paramUnknown
		}
	}
	return paramUnknown
}

// frameBases reads the frame registers (16-bit values in zero page) the
// locals are relative to.
func (d *Debug) frameBases(ctx context.Context, locals []debuginfo.Local) map[uint16]uint16 {
	var regs []uint16
	var specs []debugger.VarSpec
	seen := map[uint16]bool{}
	for _, l := range locals {
		if l.HasOffset && l.HasFrameReg && !l.HasAddr && !seen[l.FrameReg] && len(regs) < 4 {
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
