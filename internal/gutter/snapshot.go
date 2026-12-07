package gutter

import (
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

// Cell is what the gutter shows for one source line.
type Cell struct {
	// OK says the line produced code or data.
	OK bool
	// Addr is the address of the first byte.
	Addr int
	// Bytes is the number of bytes the line produced.
	Bytes int
	// Cycles is the base cycle count of an instruction, 0 for data.
	Cycles int
	// Plus says the instruction can take more cycles (page cross, branch).
	Plus bool
}

// cell is Cell packed to 8 bytes: a big file has many lines.
type cell struct {
	addr   uint32 // 0 when the line has nothing; the address is stored +1
	bytes  uint16
	cycles uint8
	plus   bool
}

func (c cell) get() Cell {
	if c.addr == 0 {
		return Cell{}
	}
	return Cell{OK: true, Addr: int(c.addr - 1), Bytes: int(c.bytes), Cycles: int(c.cycles), Plus: c.plus}
}

// Snapshot is the gutter data of one assembly. It is read-only once
// published.
type Snapshot struct {
	// Gen is the Touch generation the job was started at.
	Gen uint64
	// Entry is the source the assembly started from.
	Entry string
	// Errors is how many error diagnostics the assembly had.
	Errors int
	// TooBig says the sources were over MaxSourceBytes: nothing is shown.
	TooBig bool

	files map[string][]cell // by key(path), index = 0-based line
	names map[string]string // key(path) -> the path as the assembly named it
	syms  map[string]Sym
}

// Cell returns what to show for a 0-based line of a project-relative file.
// Lines the assembly did not reach, and lines with an error, show nothing.
func (s *Snapshot) Cell(file string, line int) Cell {
	if s == nil || line < 0 {
		return Cell{}
	}
	cs := s.files[key(file)]
	if line >= len(cs) {
		return Cell{}
	}
	return cs[line].get()
}

// Has reports whether the assembly read the file.
func (s *Snapshot) Has(file string) bool {
	if s == nil {
		return false
	}
	_, ok := s.files[key(file)]
	return ok
}

// LineAt finds the source line whose bytes include addr: the project-relative
// file and the 1-based line. Where lines of several files cover it, the file
// with the smallest name wins, so the answer is stable. It reads every cell
// once, so it is for a command, not for a frame.
func (s *Snapshot) LineAt(addr int) (file string, line int, ok bool) {
	if s == nil || addr < 0 || addr > 0xFFFF {
		return "", 0, false
	}
	best := ""
	bestLine := 0
	for k, cs := range s.files {
		for i, c := range cs {
			if c.addr == 0 || c.bytes == 0 {
				continue
			}
			a := int(c.addr - 1)
			if addr >= a && addr < a+int(c.bytes) && (best == "" || k < best) {
				best, bestLine = k, i+1
				break
			}
		}
	}
	if best == "" {
		return "", 0, false
	}
	return s.names[best], bestLine, true
}

// maxLines bounds the line numbers kept for one file (a line number outside
// it never comes from a source of the size limit).
const maxLines = 1 << 22

// newSnapshot turns an assembly into per-line cells in one pass over its
// items and diagnostics.
//
// A line that ran several times (a macro body, a loop body) shows its first
// run. The line of a macro call, which produces nothing itself, shows the
// total of the call. Lines with an error show nothing.
func newSnapshot(r *zpasm.Result, entry string, gen uint64) *Snapshot {
	sn := &Snapshot{Gen: gen, Entry: entry, Errors: r.Errors(), files: make(map[string][]cell, len(r.Files))}
	sn.names = make(map[string]string, len(r.Files))
	for _, f := range r.Files {
		sn.files[key(f)] = nil
		sn.names[key(f)] = f
	}
	set := func(file string, line int, c cell, overwrite bool) {
		if line < 1 || line > maxLines {
			return
		}
		k := key(file)
		cs := sn.files[k]
		if line > len(cs) {
			cs = append(cs, make([]cell, line-len(cs))...)
			sn.files[k] = cs
		}
		if overwrite || cs[line-1].addr == 0 {
			cs[line-1] = c
		}
	}

	type site struct {
		file string
		line int
	}
	sums := map[site]*cell{}
	for i := range r.Items {
		it := &r.Items[i]
		c := cell{addr: uint32(max(it.Addr, 0)) + 1, bytes: uint16(min(len(it.Bytes), 0xFFFF))}
		if it.Kind == zpasm.ItemInstr {
			c.cycles = uint8(it.Cycles)
			c.plus = it.Extra != m6502.ExtraNone
		}
		set(it.File, it.Line, c, false)

		// The outermost macro call this item belongs to.
		var root *zpasm.Expansion
		for e := it.Exp; e != nil; e = e.Parent {
			root = e
		}
		if root != nil && root.Kind == "macro" && root.File != "" {
			k := site{key(root.File), root.Line}
			s := sums[k]
			if s == nil {
				s = &cell{addr: c.addr}
				sums[k] = s
			}
			s.bytes = uint16(min(int(s.bytes)+int(c.bytes), 0xFFFF))
			s.cycles = uint8(min(int(s.cycles)+int(c.cycles), 255))
			s.plus = s.plus || c.plus
		}
	}
	for k, s := range sums {
		set(k.file, k.line, *s, false)
	}

	// Lines with errors show nothing; the diagnostics live elsewhere.
	for _, d := range r.Diagnostics {
		if d.Severity != zpasm.SevError || d.Line < 1 || d.Line > maxLines {
			continue
		}
		if cs := sn.files[key(d.File)]; d.Line <= len(cs) {
			cs[d.Line-1] = cell{}
		}
	}
	// The symbols, for the memory cell documentation: a label or constant
	// that stands for an address is looked up by name.
	for _, l := range r.Labels {
		if len(sn.syms) >= maxSyms {
			break
		}
		if l.Local {
			continue
		}
		if sn.syms == nil {
			sn.syms = map[string]Sym{}
		}
		if _, dup := sn.syms[l.Name]; !dup {
			sn.syms[l.Name] = Sym{Value: l.Value, Label: l.Addr}
		}
	}
	return sn
}

// maxSyms bounds the symbols a snapshot keeps.
const maxSyms = 20000

// Sym is a symbol of the assembled program: a label (an address of the
// program) or a constant.
type Sym struct {
	Value int64
	Label bool
}

// Symbol finds a global symbol of the assembly by name.
func (s *Snapshot) Symbol(name string) (Sym, bool) {
	if s == nil {
		return Sym{}, false
	}
	v, ok := s.syms[name]
	return v, ok
}
