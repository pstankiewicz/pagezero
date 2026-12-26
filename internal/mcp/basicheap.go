package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/profiler"
)

// The basic_heap tool: a read-only check of BASIC V2's memory of a stopped
// C64: the pointers at $2B-$38, the simple variable table (7 byte entries
// from VARTAB to ARYTAB), the array table (entries chained by their size from
// ARYTAB to STREND) and the string descriptors (length, pointer) of both,
// which must point into the string area (FRETOP to MEMSIZ) or into the
// program text (a literal). It reads through the debug session's memory read,
// so it works on VICE and on the built-in emulator.

const (
	heapProblemsMax = 20      // problems listed
	heapReadMax     = 1 << 16 // bytes read at most
	heapDimsMax     = 255
	heapTableMax    = 1000 // variables listed in order
)

// heapReader reads memory in pages of ide.MaxReadMemory and keeps them.
type heapReader struct {
	read  func(addr uint16, n int) ([]byte, error)
	pages map[int][]byte
	bytes int
}

const heapPage = ide.MaxReadMemory

var errHeapRead = errors.New("too much memory to read")

func (h *heapReader) at(a int) (byte, error) {
	if a < 0 || a > 0xFFFF {
		return 0, errors.New("address out of range")
	}
	p := a / heapPage
	pg, ok := h.pages[p]
	if !ok {
		if h.bytes+heapPage > heapReadMax {
			return 0, errHeapRead
		}
		base := p * heapPage
		n := min(heapPage, 0x10000-base)
		data, err := h.read(uint16(base), n)
		if err != nil {
			return 0, err
		}
		if len(data) < n {
			return 0, errors.New("short memory read")
		}
		pg = data
		h.pages[p] = pg
		h.bytes += heapPage
	}
	return pg[a-p*heapPage], nil
}

func (h *heapReader) word(a int) (int, error) {
	lo, err := h.at(a)
	if err != nil {
		return 0, err
	}
	hi, err := h.at(a + 1)
	if err != nil {
		return 0, err
	}
	return int(hi)<<8 | int(lo), nil
}

// heapCheck holds the pointers and collects the problems.
type heapCheck struct {
	h                                         *heapReader
	txttab, vartab, arytab, strend            int
	fretop, frespc, memsiz                    int
	problems                                  []string
	problemCount                              int
	strCount, strBytes, strLiteral, strBadPtr int
}

func (c *heapCheck) problem(format string, args ...any) {
	c.problemCount++
	if len(c.problems) < heapProblemsMax {
		c.problems = append(c.problems, fmt.Sprintf(format, args...))
	}
}

// descriptor checks the string descriptor at addr (length, pointer low and
// high) whose owner is named by what.
func (c *heapCheck) descriptor(addr int, what string) error {
	n, err := c.h.at(addr)
	if err != nil {
		return err
	}
	ptr, err := c.h.word(addr + 1)
	if err != nil {
		return err
	}
	c.strCount++
	if n == 0 {
		return nil
	}
	length := int(n)
	switch {
	case ptr >= c.fretop && ptr+length <= c.memsiz:
		c.strBytes += length
	case ptr >= c.txttab && ptr+length <= c.vartab:
		c.strLiteral++
	default:
		c.strBadPtr++
		c.problem("%s: string descriptor at $%04X has length %d and pointer $%04X, outside the string area $%04X-$%04X and the program $%04X-$%04X",
			what, addr, length, ptr, c.fretop, c.memsiz, c.txttab, c.vartab)
	}
	return nil
}

// basicName spells the two name bytes of a variable ("A", "A$", "A%",
// "AB(").
func basicName(b0, b1 byte) (name, kind string) {
	c0, c1 := b0&0x7F, b1&0x7F
	name = string(rune(c0))
	if c1 != 0 {
		name += string(rune(c1))
	}
	switch {
	case b0&0x80 != 0 && b1&0x80 != 0:
		return name + "%", "integer"
	case b1&0x80 != 0:
		return name + "$", "string"
	case b0&0x80 != 0:
		return name, "function"
	}
	return name, "real"
}

func printable(b byte) bool {
	c := b & 0x7F
	return c >= 0x30 && c <= 0x5A
}

// analyzeBasicHeap reads the tables through read and returns the report. A
// problem in the data is a finding, not an error; the error is for a memory
// read that failed.
func analyzeBasicHeap(read func(addr uint16, n int) ([]byte, error)) (map[string]any, error) {
	h := &heapReader{read: read, pages: map[int][]byte{}}
	c := &heapCheck{h: h}
	ptrs := []*int{&c.txttab, &c.vartab, &c.arytab, &c.strend, &c.fretop, &c.frespc, &c.memsiz}
	for i, p := range ptrs {
		v, err := h.word(0x2B + 2*i)
		if err != nil {
			return nil, err
		}
		*p = v
	}
	ptrOut := map[string]any{}
	for i, name := range []string{"txttab", "vartab", "arytab", "strend", "fretop", "frespc", "memsiz"} {
		ptrOut[name] = fmt.Sprintf("$%04X", *ptrs[i])
	}
	out := map[string]any{"pointers": ptrOut}
	finish := func() (map[string]any, error) {
		out["problem_count"] = c.problemCount
		out["problems"] = c.problems
		if c.problemCount > len(c.problems) {
			out["problems_cut"] = c.problemCount - len(c.problems)
		}
		out["ok"] = c.problemCount == 0
		return out, nil
	}
	ordered := c.txttab <= c.vartab && c.vartab <= c.arytab && c.arytab <= c.strend &&
		c.strend <= c.fretop && c.fretop <= c.memsiz && c.txttab >= 0x0200
	if !ordered {
		c.problem("the BASIC pointers are not in order TXTTAB <= VARTAB <= ARYTAB <= STREND <= FRETOP <= MEMSIZ (%v)", ptrOut)
		return finish()
	}
	out["program_bytes"] = c.vartab - c.txttab
	out["free_bytes"] = c.fretop - c.strend

	// simple variables
	vars := map[string]int{}
	if (c.arytab-c.vartab)%7 != 0 {
		c.problem("the variable table $%04X-$%04X is %d bytes, not a multiple of 7", c.vartab, c.arytab, c.arytab-c.vartab)
	}
	var table []map[string]any
	for a := c.vartab; a+7 <= c.arytab; a += 7 {
		b0, err := h.at(a)
		if err != nil {
			return nil, err
		}
		b1, err := h.at(a + 1)
		if err != nil {
			return nil, err
		}
		name, kind := basicName(b0, b1)
		vars[kind]++
		if len(table) < heapTableMax && printable(b0) && (b1&0x7F == 0 || printable(b1)) {
			shown := name
			if kind == "function" {
				shown = "FN" + name
			}
			table = append(table, map[string]any{"position": (a - c.vartab) / 7, "name": shown, "type": kind, "address": fmt.Sprintf("$%04X", a)})
		}
		if !printable(b0) || b1&0x7F != 0 && !printable(b1) {
			c.problem("variable at $%04X has the name bytes $%02X $%02X, which are no BASIC name", a, b0, b1)
			continue
		}
		if kind == "string" {
			if err := c.descriptor(a+2, "variable "+name); err != nil {
				return nil, err
			}
		}
	}
	out["variables"] = map[string]any{"count": (c.arytab - c.vartab) / 7, "by_type": vars, "bytes": c.arytab - c.vartab,
		"table": table}
	if n := (c.arytab - c.vartab) / 7; n > len(table) {
		out["variables"].(map[string]any)["table_cut"] = n - len(table)
	}

	// arrays
	arrays := map[string]int{}
	narr := 0
	a := c.arytab
	for a < c.strend {
		if a+7 > c.strend {
			c.problem("the array table has %d bytes left before STREND at $%04X, too few for an array header", c.strend-a, a)
			break
		}
		b0, err := h.at(a)
		if err != nil {
			return nil, err
		}
		b1, err := h.at(a + 1)
		if err != nil {
			return nil, err
		}
		size, err := h.word(a + 2)
		if err != nil {
			return nil, err
		}
		nd, err := h.at(a + 4)
		if err != nil {
			return nil, err
		}
		name, kind := basicName(b0, b1)
		narr++
		arrays[kind]++
		label := "array " + name + "("
		if !printable(b0) || b1&0x7F != 0 && !printable(b1) || kind == "function" {
			c.problem("array at $%04X has the name bytes $%02X $%02X, which are no array name", a, b0, b1)
			break
		}
		if nd == 0 || int(nd) > heapDimsMax || 5+2*int(nd) > size {
			c.problem("%s) at $%04X has %d dimensions and size %d", label, a, nd, size)
			break
		}
		elems := 1
		okDims := true
		for i := 0; i < int(nd); i++ {
			dhi, err := h.at(a + 5 + 2*i)
			if err != nil {
				return nil, err
			}
			dlo, err := h.at(a + 6 + 2*i)
			if err != nil {
				return nil, err
			}
			d := int(dhi)<<8 | int(dlo)
			if d == 0 || elems*d > 0x10000 {
				okDims = false
				break
			}
			elems *= d
		}
		if !okDims {
			c.problem("%s) at $%04X has a dimension of 0 or more elements than memory holds", label, a)
			break
		}
		esize := 5
		switch kind {
		case "integer":
			esize = 2
		case "string":
			esize = 3
		}
		if want := 5 + 2*int(nd) + elems*esize; size != want {
			c.problem("%s) at $%04X says its size is %d bytes, its %d dimensions and %d elements need %d", label, a, size, nd, elems, want)
			break
		}
		if a+size > c.strend {
			c.problem("%s) at $%04X ends at $%04X, past STREND $%04X: the chained array sizes do not add up", label, a, a+size, c.strend)
			break
		}
		if kind == "string" {
			base := a + 5 + 2*int(nd)
			for i := 0; i < elems; i++ {
				if err := c.descriptor(base+3*i, fmt.Sprintf("%s) element %d", label, i)); err != nil {
					return nil, err
				}
			}
		}
		a += size
	}
	if a != c.strend && c.problemCount == 0 {
		c.problem("the array table ends at $%04X, STREND is $%04X", a, c.strend)
	}
	out["arrays"] = map[string]any{"count": narr, "by_type": arrays, "bytes": c.strend - c.arytab}
	out["strings"] = map[string]any{
		"descriptors": c.strCount, "in_string_area_bytes": c.strBytes, "in_program": c.strLiteral, "bad_pointers": c.strBadPtr,
		"string_area_bytes": c.memsiz - c.fretop,
	}
	return finish()
}

var toolBasicHeap = &tool{
	name: "basic_heap", title: "Check BASIC's variables, arrays and strings", readOnly: true,
	description: "Check the memory of BASIC V2 in the stopped C64 program (VICE or built-in emulator): the pointers at $2B-$38, " +
		"the variable table, the array table and the string descriptors. Reports the pointers, counts and sizes of variables " +
		"and arrays, the string area in use, the free bytes between STREND and FRETOP, and the first problems (at most 20): " +
		"pointers out of order, a name or size that does not fit, a string pointing outside the string area and the program, " +
		"array sizes that do not chain up to STREND. Useful for a program that hangs in garbage collection. Pause first. " +
		"The answer also has a stack object: the 6502 stack pointer, bytes used and free, and the FOR and GOSUB frames BASIC keeps there " +
		"(with line numbers), and a note when the stack is nearly full: ?OUT OF MEMORY with free heap then comes from the stack. " +
		"variables.table lists the simple variables in table order (BASIC searches it from the first entry, so the order sets the lookup cost; profile with the built-in emulator counts the lookups per variable). With mark true the unused stack is filled with a pattern; a later call reports the lowest stack pointer reached since (an estimate).",
	schema: obj(map[string]any{
		"mark": boolProp("Fill the unused stack ($0110 up to 8 bytes below SP) with $55 now, so that a later basic_heap reports the lowest stack pointer the program reached (an estimate). Needs a stopped BASIC program (refused for machine code, which may keep data in the low stack page)."),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Mark bool `json:"mark"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		d, r := s.session()
		if r != nil {
			return r
		}
		if id := d.MachineID(); id != "c64" {
			return errResult("basic_heap reads the C64's BASIC V2 tables only.")
		}
		out, err := analyzeBasicHeap(d.ReadMemory)
		if err != nil {
			if errors.Is(err, errHeapRead) {
				return errResult("The BASIC tables are larger than basic_heap reads (64 KiB).")
			}
			return errResult("Cannot read memory: " + cli.OneLine(err.Error(), 200) + ". Pause the program first.")
		}
		if sr := s.stackPart(d, a.Mark); sr != nil {
			out["stack"] = sr
		}
		return okResult(out)
	},
}

// stackPart is the "stack" object of basic_heap: the stack pointer, the free
// bytes, the BASIC frames and the low-water mark. nil when the program runs
// (the stack pointer is unknown); the mark needs a stop.
func (s *Server) stackPart(d *ide.Debug, mark bool) map[string]any {
	st := d.Status()
	if !st.Stopped() || st.Stop == nil {
		if mark {
			return map[string]any{"note": "The program runs: pause it, then call basic_heap with mark to mark the stack."}
		}
		return map[string]any{"note": "The program runs: pause it to read the stack pointer and the frames."}
	}
	sp := int(st.Stop.Registers.SP & 0xFF)
	name := func(ptr int) (string, bool) {
		if ptr < 2 || ptr > 0xFFFF {
			return "", false
		}
		b, err := d.ReadMemoryWithin(context.Background(), stopReadTimeout, uint16(ptr-2), 2)
		if err != nil || len(b) < 2 || !printable(b[0]) || b[1]&0x7F != 0 && !printable(b[1]) {
			return "", false
		}
		n, _ := basicName(b[0], b[1])
		return n, true
	}
	out, err := stackReport(d.ReadMemory, sp, st.Basic, name)
	if err != nil {
		return map[string]any{"note": "Cannot read the stack: " + cli.OneLine(err.Error(), 200)}
	}
	if m := s.stackMark; m != nil && m.d == d && m.restarts == st.Restarts {
		if page, err := d.ReadMemory(stackBase, 0x100); err == nil && len(page) == 0x100 {
			out["low_water"] = lowWater(m, page)
		}
	}
	if mark && !st.Basic {
		out["mark"] = "not set: the program is not BASIC, and the fill would overwrite the low stack page, which machine code may use for code or tables"
	} else if mark {
		lo, hi, ok := markRange(sp)
		if !ok {
			out["mark"] = "not set: the stack is too deep to leave room below it"
			return out
		}
		fill := bytes.Repeat([]byte{stackMarkByte}, hi-lo+1)
		if _, err := d.PokeMemory(uint16(stackBase+lo), fill); err != nil {
			out["mark"] = "not set: " + cli.OneLine(err.Error(), 200)
			return out
		}
		s.stackMark = &stackMark{d: d, restarts: st.Restarts, lo: lo, hi: hi}
		out["mark"] = fmt.Sprintf("set: $%04X-$%04X filled with $%02X; resume, then call basic_heap again to read the lowest SP", stackBase+lo, stackBase+hi, stackMarkByte)
		delete(out, "low_water")
	}
	return out
}

// stopReadTimeout bounds each optional memory read of a stop report: a slow
// monitor leaves the fields out instead of holding up the answer.
const stopReadTimeout = time.Second

// heapROMStop adds to a stop report the ROM routine the CPU is in (named as
// the profile tool names it) and, when BASIC runs, the current BASIC line
// (CURLIN, $39/$3A). Reads that fail or are slow leave the fields out. For a
// cartridge target the ROM banking is unknown, so no routine is named.
func heapROMStop(ctx context.Context, d *ide.Debug, m map[string]any, pc uint16, cart bool) {
	if d.MachineID() != "c64" {
		return
	}
	read := func(addr uint16, n int) ([]byte, error) {
		return d.ReadMemoryWithin(ctx, stopReadTimeout, addr, n)
	}
	inROM := pc >= 0xA000 && pc <= 0xBFFF || pc >= 0xE000
	if inROM && cart {
		inROM = false // ROMH/ROML of the cartridge may be banked in
	}
	if inROM {
		pio, err := read(0x01, 1)
		if err != nil {
			inROM = false
		} else if pc <= 0xBFFF && pio[0]&3 != 3 || pc >= 0xE000 && pio[0]&2 == 0 {
			inROM = false // RAM is banked in
		}
	}
	if inROM {
		if n := profiler.C64ROMNames(); n != nil {
			if name, start, ok := n.ROMRoutine(pc); ok {
				if name == fmt.Sprintf("$%04X", start) {
					m["rom_routine"] = name
				} else {
					m["rom_routine"] = fmt.Sprintf("%s $%04X", name, start)
				}
			}
		}
	}
	if d.Basic() {
		if cur, err := read(0x39, 2); err == nil && cur[1] != 0xFF {
			if line := int(cur[1])<<8 | int(cur[0]); line <= 63999 {
				m["basic_line"] = line
			}
		}
	}
}
