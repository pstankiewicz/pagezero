package addrref

import (
	"sort"

	"pagezero/internal/machine"
)

// basicMemory reports whether a POKE to a can overwrite a variable on the
// machine m: the pointers of the BASIC memory map in the zero page (TXTTAB,
// VARTAB, ARYTAB, STREND, FRETOP, MEMSIZ) and the RAM from the start of the
// program to the top of BASIC (program, variables, arrays and strings share
// it). On the C64: $2B-$38 and $0801-$9FFF.
func basicMemory(m *machine.Profile, a int64) bool {
	if m == nil {
		m = &machine.C64
	}
	return a >= int64(m.BasicPointersLo) && a <= int64(m.BasicPointersHi) ||
		a >= int64(m.BasicStart) && a < int64(m.BasicEnd)
}

// before reports whether the position (l1, c1) comes before (l2, c2).
func before(l1, c1, l2, c2 int) bool { return l1 < l2 || l1 == l2 && c1 < c2 }

// disturbedBy says why a statement that runs between the assignment df and
// the use may change the variable without assigning it, "" when none can:
//
//   - "load": a LOAD runs between them. It replaces the program, and the
//     variables may be overwritten by the longer program that is loaded.
//   - "poke": a POKE runs between them whose address is not known statically
//     or lies in the memory of the program, its variables, arrays and strings
//     or in the pointers of the BASIC memory map.
//
// A statement runs between when it is in the text between them, or anywhere
// in the program when a jump from the lines between leaves them (a GOSUB to
// a routine further down). The statement that holds the use is not counted:
// the address of a POKE is read before it writes.
func (e *ev) disturbedBy(df *def) string {
	d := e.doc
	if d == nil || len(d.events) == 0 {
		return ""
	}
	all := d.outsideJump(df.line, e.useLine)
	i := 0
	if !all {
		i = sort.Search(len(d.events), func(k int) bool {
			return before(df.line, df.col, d.events[k].line, d.events[k].col)
		})
	}
	for ; i < len(d.events); i++ {
		ev := &d.events[i]
		if !all && !before(ev.line, ev.col, e.useLine, e.useCol) {
			break
		}
		if ev.line == e.useLine && ev.col < e.useCol && e.useCol < ev.end {
			continue // the statement of the use itself
		}
		if ev.load {
			return "load"
		}
		if !e.spend() || e.depth >= maxDepth {
			return "poke"
		}
		sub := e.sub()
		sub.useLine, sub.useCol = ev.line, ev.col
		v := sub.evalTokens(ev.toks)
		if !v.ok {
			return "poke"
		}
		a := int64(v.v)
		if basicMemory(d.mach, a) {
			return "poke"
		}
	}
	return ""
}
