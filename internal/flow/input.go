package flow

import (
	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

// operand reads the operand of an instruction from its bytes.
func operand(b []byte) int {
	switch len(b) {
	case 2:
		return int(b[1])
	case 3:
		return int(b[1]) | int(b[2])<<8
	}
	return 0
}

// FromZpasm reads the instructions and labels of a built-in assembly. The
// program start is the SYS target of a BASIC stub at $0801, else the first
// instruction assembled.
func FromZpasm(r *zpasm.Result, cpu m6502.Variant) Input {
	in := Input{Start: -1, Source: SourceBuiltin}
	if r == nil {
		return in
	}
	for i := range r.Items {
		it := &r.Items[i]
		if it.Kind != zpasm.ItemInstr || len(it.Bytes) == 0 || len(in.Insns) >= MaxInsns {
			continue
		}
		op := m6502.LookupCPU(cpu, it.Bytes[0])
		in.Insns = append(in.Insns, Insn{
			Addr: it.Addr, Size: len(it.Bytes), Cycles: it.Cycles, Op: it.Bytes[0],
			Mn: it.Mnemonic, Mode: op.Mode, Arg: operand(it.Bytes), File: it.File, Line: it.Line,
		})
	}
	for _, l := range r.Labels {
		if l.Addr {
			in.Labels = append(in.Labels, Label{Name: l.Name, Addr: int(l.Value), File: l.File, Line: l.Line, Local: l.Local})
		}
	}
	if len(in.Insns) > 0 {
		in.Start = in.Insns[0].Addr
	}
	if r.Start == 0x0801 {
		if t, ok := SysTarget(r.Image()); ok {
			in.Start = t
		}
	}
	return in
}

// FromBuild reads the program file of the last build (prg starts with the
// load address) and its debug information: the address map says which bytes
// are code and where they came from.
func FromBuild(info *debuginfo.Info, prg []byte, cpu m6502.Variant) Input {
	in := Input{Start: -1, Source: SourceBuild}
	if info == nil || len(prg) < 3 {
		return in
	}
	load := int(prg[0]) | int(prg[1])<<8
	img := prg[2:]
	if load+len(img) > 0x10000 {
		img = img[:0x10000-load]
	}
	mem := make([]byte, 0x10000)
	copy(mem[load:], img)
	for _, rg := range info.LineRanges() {
		if rg.Data || int(rg.Start) < load || int(rg.End) > load+len(img) || rg.End <= rg.Start {
			continue
		}
		n := int(rg.End - rg.Start)
		for _, d := range m6502.DisassembleCPU(cpu, mem[rg.Start:], uint16(rg.Start), n, nil, nil) {
			if int(d.Addr) >= int(rg.End) {
				break
			}
			if d.Data || len(in.Insns) >= MaxInsns {
				continue
			}
			in.Insns = append(in.Insns, Insn{
				Addr: int(d.Addr), Size: d.Size, Cycles: int(d.Op.Cycles), Op: d.Op.Code, Mn: d.Op.Mnemonic,
				Mode: d.Op.Mode, Arg: int(d.Operand), File: rg.File, Line: rg.Line,
			})
		}
	}
	for _, s := range info.Symbols() {
		l := Label{Name: s.Name, Addr: int(s.Addr), Local: s.Scope != ""}
		if loc, ok := info.LineAt(s.Addr); ok {
			l.File, l.Line = loc.File, loc.Line
		}
		in.Labels = append(in.Labels, l)
	}
	if len(in.Insns) > 0 {
		in.Start = in.Insns[0].Addr
	}
	if load == 0x0801 {
		if t, ok := SysTarget(img); ok {
			in.Start = t
		}
	}
	return in
}
