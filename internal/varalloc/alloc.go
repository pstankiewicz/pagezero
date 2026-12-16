package varalloc

import (
	"fmt"
	"slices"
	"strconv"

	"pagezero/internal/memdoc"
	"pagezero/internal/toolchain"
)

// Owner says who uses a zero page cell besides the program.
type Owner uint8

// The owners of a zero page cell.
const (
	OwnerFree   Owner = iota // nobody: free for programs
	OwnerCPU                 // $00 and $01, the processor port
	OwnerKernal              // the KERNAL and the screen editor, keyboard, tape, RS-232
	OwnerBasic               // the BASIC interpreter
)

// SystemOwner is who uses a zero page cell of the C64: $00 and $01 the
// processor port, $03-$8F the BASIC interpreter and floating point work area
// ($FF is its number-to-text buffer), $90-$FA the KERNAL (the tape, serial,
// screen editor, keyboard and RS-232 cells, which includes the jiffy clock and
// the pointers the IRQ uses), and $02 with $FB-$FE free for programs. The
// descriptions of the cells are in the memory documentation (memdoc).
func SystemOwner(addr int) Owner {
	switch {
	case addr < 0 || addr > 0xFF:
		return OwnerFree
	case addr <= 1:
		return OwnerCPU
	case addr == 2:
		return OwnerFree
	case addr <= 0x8F:
		return OwnerBasic
	case addr <= 0xFA:
		return OwnerKernal
	case addr == 0xFF:
		return OwnerBasic
	}
	return OwnerFree
}

// Cell is the state of one zero page cell after Allocate.
type Cell struct {
	Sys Owner // who uses it on the machine (OwnerFree where nothing is known)
	// Reserved says the cell is not given out: the processor port, or a
	// KERNAL or BASIC cell that the file keeps, or a cell outside zp_start
	// and zp_end.
	Reserved bool
	Users    []int // indexes of Layout.Vars that are placed on the cell
}

// Layout is the result of Allocate.
type Layout struct {
	Spec    *Spec
	Machine string
	Vars    []Var // in declaration order, with Addr and Placed set
	ZP      [256]Cell
	// Known says the KERNAL and BASIC use of the zero page is known for the
	// machine (the C64); on others only $00 and $01 are kept.
	Known bool
	// Groups lists the group names in the order of first use; Groups[0] is
	// "" (no group).
	Groups []string
}

// GroupIndex is the index of a group in Groups.
func (l *Layout) GroupIndex(g string) int {
	if i := slices.Index(l.Groups, g); i >= 0 {
		return i
	}
	return 0
}

// shareable says whether variables of two groups may sit on the same cells:
// both groups are named in exclusive and they differ.
func (sp *Spec) shareable(a, b string) bool {
	return a != "" && b != "" && a != b && slices.Contains(sp.Exclusive, a) && slices.Contains(sp.Exclusive, b)
}

// zone is the cells of one kind during allocation.
type zone struct {
	sp      *Spec
	vars    []Var
	users   map[int][]int
	blocked func(addr int) bool
}

// free says whether a variable of group g may use the cell.
func (z *zone) free(addr int, g string) bool {
	if z.blocked(addr) {
		return false
	}
	for _, u := range z.users[addr] {
		if !z.sp.shareable(z.vars[u].Group, g) {
			return false
		}
	}
	return true
}

// fit finds the first address in [lo, hi] where size cells in a row are free
// for group g, or -1. It jumps past the last busy cell it meets, so it is
// linear in the number of cells.
func (z *zone) fit(lo, hi, size int, g string) int {
	for s := lo; s+size-1 <= hi; {
		busy := -1
		for a := s + size - 1; a >= s; a-- {
			if !z.free(a, g) {
				busy = a
				break
			}
		}
		if busy < 0 {
			return s
		}
		s = busy + 1
	}
	return -1
}

func (z *zone) put(addr, size, idx int) {
	for a := addr; a < addr+size; a++ {
		z.users[a] = append(z.users[a], idx)
	}
}

// Allocate assigns the addresses. c64 says the machine is a C64, whose zero
// page use by the KERNAL and BASIC is known. Fixed variables are placed first
// (in declaration order), then the others in declaration order at the lowest
// free address, so the result depends on the file only. Variables of groups
// that are named in exclusive may share addresses.
func Allocate(sp *Spec, machine string, c64 bool) (*Layout, []toolchain.Diagnostic) {
	l := &Layout{Spec: sp, Machine: machine, Known: c64, Vars: slices.Clone(sp.Vars), Groups: []string{""}}
	var out []toolchain.Diagnostic
	for _, v := range l.Vars {
		if v.Group != "" && !slices.Contains(l.Groups, v.Group) {
			l.Groups = append(l.Groups, v.Group)
		}
	}
	for a := range l.ZP {
		own := OwnerFree
		if c64 || a <= 1 {
			own = SystemOwner(a)
		}
		l.ZP[a].Sys = own
		l.ZP[a].Reserved = own == OwnerCPU || own == OwnerKernal && sp.KeepKernal || own == OwnerBasic && sp.KeepBasic ||
			a < sp.ZPStart || a > sp.ZPEnd
	}
	if !c64 && len(sp.Vars) > 0 {
		out = append(out, diag(1, toolchain.Info, KeyMachine,
			"the zero page use of this machine is not known; only $00 and $01 are kept", machine))
	}
	zp := &zone{sp: sp, vars: l.Vars, users: map[int][]int{}, blocked: func(a int) bool { return a < 0 || a > 0xFF || l.ZP[a].Reserved }}
	ram := &zone{sp: sp, vars: l.Vars, users: map[int][]int{}, blocked: func(a int) bool { return a < 0x100 || a > 0xFFFF }}

	usable := func(v *Var) bool { return v.Name != "" && (v.Kind == ZP || v.Kind == RAM) }
	fixedPass := func(i int) {
		v := &l.Vars[i]
		end := v.Addr + v.Size - 1
		switch {
		case v.Kind == ZP && end > 0xFF:
			msg := fmt.Sprintf("%s at $%02X needs %d bytes and does not fit in the zero page", v.Name, v.Addr, v.Size)
			if v.Addr <= 0xFF && v.Size == 2 {
				msg = fmt.Sprintf("%s at $%02X would straddle $FF and $00 (a word or pointer cannot)", v.Name, v.Addr)
			}
			out = append(out, diag(v.Line, toolchain.Error, KeyZPRange, msg, v.Name, hex(v.Addr, 2), strconv.Itoa(v.Size)))
			return
		case v.Kind == RAM && v.Addr < 0x100:
			out = append(out, diag(v.Line, toolchain.Error, KeyRAMInZP,
				fmt.Sprintf("%s is a ram variable at $%02X, which is in the zero page; use kind zp", v.Name, v.Addr), v.Name, hex(v.Addr, 2)))
			return
		case end > 0xFFFF:
			out = append(out, diag(v.Line, toolchain.Error, KeyAddrEnd,
				fmt.Sprintf("%s at $%04X with %d bytes ends past $FFFF", v.Name, v.Addr, v.Size), v.Name, hex(v.Addr, 4), strconv.Itoa(v.Size)))
			return
		case v.Kind == RAM && sp.HasRAM && (v.Addr < sp.RAMStart || end > sp.RAMEnd):
			out = append(out, diag(v.Line, toolchain.Warning, KeyRAMOutside,
				fmt.Sprintf("%s at $%04X is outside the ram range $%04X-$%04X", v.Name, v.Addr, sp.RAMStart, sp.RAMEnd),
				v.Name, hex(v.Addr, 4), hex(sp.RAMStart, 4), hex(sp.RAMEnd, 4)))
		}
		z := ram
		if v.Kind == ZP {
			z = zp
		}
		// Overlaps with the fixed variables placed before.
		for a := v.Addr; a <= end; a++ {
			for _, u := range z.users[a] {
				o := &l.Vars[u]
				if sp.shareable(o.Group, v.Group) {
					continue
				}
				out = append(out, diag(v.Line, toolchain.Error, KeyOverlap,
					fmt.Sprintf("%s at %s overlaps %s (line %d)", v.Name, addrText(v.Kind, a), o.Name, o.Line),
					v.Name, o.Name, addrText(v.Kind, a), strconv.Itoa(o.Line)))
				return
			}
		}
		if v.Kind == ZP {
			warned := false
			for a := v.Addr; a <= end; a++ {
				c := l.ZP[a]
				switch {
				case c.Sys == OwnerCPU:
					out = append(out, diag(v.Line, toolchain.Error, KeyCPUPort,
						fmt.Sprintf("%s at $%02X is the processor port", v.Name, a), v.Name, hex(a, 2)))
					return
				case c.Reserved && c.Sys != OwnerFree && !warned:
					warned = true
					name, text := CellInfo(machine, a, "en")
					owner := map[Owner]string{OwnerKernal: "KERNAL", OwnerBasic: "BASIC"}[c.Sys]
					out = append(out, diag(v.Line, toolchain.Warning, KeyClash,
						fmt.Sprintf("%s at $%02X is used by %s (%s): %s", v.Name, a, owner, name, text),
						v.Name, hex(a, 2), owner, name))
				}
			}
		}
		v.Placed = true
		z.put(v.Addr, v.Size, i)
		if v.Kind == ZP {
			for a := v.Addr; a <= end && a <= 0xFF; a++ {
				l.ZP[a].Users = append(l.ZP[a].Users, i)
			}
		}
	}
	for i := range l.Vars {
		if v := &l.Vars[i]; usable(v) && v.Fixed {
			fixedPass(i)
		}
	}
	for i := range l.Vars {
		v := &l.Vars[i]
		if !usable(v) || v.Fixed {
			continue
		}
		if v.Kind == ZP {
			a := zp.fit(sp.ZPStart, sp.ZPEnd, v.Size, v.Group)
			if a < 0 {
				free, run := zpFree(zp, l, v.Group)
				out = append(out, diag(v.Line, toolchain.Error, KeyZPFull,
					fmt.Sprintf("the zero page is full: %s needs %d bytes in a row; %d cells are free, the longest run is %d", v.Name, v.Size, free, run),
					v.Name, strconv.Itoa(v.Size), strconv.Itoa(free), strconv.Itoa(run)))
				continue
			}
			v.Addr, v.Placed = a, true
			zp.put(a, v.Size, i)
			for c := a; c < a+v.Size; c++ {
				l.ZP[c].Users = append(l.ZP[c].Users, i)
			}
			continue
		}
		if !sp.HasRAM {
			out = append(out, diag(v.Line, toolchain.Error, KeyRAMNoRange,
				fmt.Sprintf("%s is a ram variable but the file declares no ram_start and ram_end", v.Name), v.Name))
			continue
		}
		a := ram.fit(sp.RAMStart, sp.RAMEnd, v.Size, v.Group)
		if a < 0 {
			out = append(out, diag(v.Line, toolchain.Error, KeyRAMFull,
				fmt.Sprintf("the ram range $%04X-$%04X is full: %s needs %d bytes", sp.RAMStart, sp.RAMEnd, v.Name, v.Size),
				v.Name, strconv.Itoa(v.Size), hex(sp.RAMStart, 4), hex(sp.RAMEnd, 4)))
			continue
		}
		v.Addr, v.Placed = a, true
		ram.put(a, v.Size, i)
	}
	for _, g := range sp.Exclusive {
		if !slices.Contains(l.Groups, g) {
			ln := sp.Lines["exclusive"]
			out = append(out, diag(ln, toolchain.Warning, KeyGroupUnused,
				fmt.Sprintf("the group %q in exclusive has no variable", g), g))
		}
	}
	return l, out
}

// zpFree counts the free cells for a group and the longest run of them.
func zpFree(z *zone, l *Layout, g string) (free, run int) {
	cur := 0
	for a := l.Spec.ZPStart; a <= l.Spec.ZPEnd; a++ {
		if z.free(a, g) {
			free++
			cur++
			run = max(run, cur)
		} else {
			cur = 0
		}
	}
	return free, run
}

func hex(v, digits int) string {
	s := strconv.FormatInt(int64(v), 16)
	for len(s) < digits {
		s = "0" + s
	}
	return "$" + upper(s)
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func addrText(k Kind, a int) string {
	if k == ZP {
		return hex(a, 2)
	}
	return hex(a, 4)
}

// CellInfo is the code name and the description (in lang, "en" or "pl") that
// the memory documentation has for a zero page cell of a machine; both are
// empty when it has none.
func CellInfo(machine string, addr int, lang string) (name, text string) {
	set, ok := memdoc.For(machine)
	if !ok || addr < 0 || addr > 0xFFFF {
		return "", ""
	}
	c := set.Cell(uint16(addr))
	d, ok := c.Doc(memdoc.LayerRAM)
	if !ok || d.Entry == nil {
		return c.Name(), ""
	}
	return d.Entry.Name, d.Entry.Text(lang)
}
