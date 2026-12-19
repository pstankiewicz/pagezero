// Package debuginfo is the one debug-information format of PageZero, the same
// for every language: which source line each address came from, which
// addresses a source line produced, and the labels, functions, variables and
// segments of the program.
//
// Loaders read what the tools write: the ACME report, the 64tass listing,
// VICE label files (also ld65's -Ln), the ld65 debug file, the KickAssembler
// debug dump, and, for the built-in compilers, the line table of the BASIC
// tokenizer with the structured-BASIC source map composed on top. All of
// them add to a Builder; Builder.Info makes the immutable, queryable Info.
//
// Everything a loader reads was written by another program, so every value is
// validated and bounded (see the limits in scan.go), parsers are hand-written
// and linear in the input, and file names are resolved lexically against the
// project (see Resolver): a name outside the project is dropped.
//
// The ld65 debug file loader and the listing loaders follow
// c64_asm/dbgfile.py and c64_asm/listing.py of the C64 Studio plugin for
// Untitled 3000 (MIT License, Copyright (c) 2026 Marcin Staniszczak and
// contributors); several tests are ported from the plugin's tests. See
// THIRD_PARTY_NOTICES.md for the license text.
package debuginfo

import (
	"container/heap"
	"sort"
	"strings"
	"sync"
)

// Loc is a place in a source file.
type Loc struct {
	File  string // project-relative, slash separated
	Line  int    // 1-based
	Col   int    // 1-based; 0 when the tool does not say
	Basic int    // BASIC line number when the address is in a BASIC program, else 0
	// Data is set when the listing marks the bytes as data, not code
	// (64tass does; ACME does not tell).
	Data bool
	// Via names the macro call or loop iteration the line was expanded
	// from ("macro ldax (main.asm:31)"), for tools that expand them (zpasm);
	// "" for a plain line.
	Via string
}

// Range is the address range [Start, End). End can be $10000.
type Range struct{ Start, End uint32 }

// Symbol is a label or another named address.
type Symbol struct {
	Name    string
	Addr    uint16
	Size    int    // bytes, 0 when unknown
	Scope   string // the enclosing scope's name; "" for a global
	Segment string // the segment it is in, when the tool says
}

// Segment is a named memory area of the program.
type Segment struct {
	Name  string
	Start uint32
	Size  uint32
	// Writable is set when the tool says the program writes to the segment
	// (ld65's types rw, bss and zp); false when it is read-only or the tool
	// does not say.
	Writable bool
}

// Function is a C function from a debug file.
type Function struct {
	Name       string // the C name, without ld65's leading underscore
	Start, End uint16 // End is exclusive; 0 means $10000
	// Body is the address of the first instruction that belongs to a source
	// line, after the prologue (oscar64; 0 when the file does not say).
	Body uint16
}

// Variable is a C global or static variable from a debug file.
type Variable struct {
	Name    string // the C name, without ld65's leading underscore
	Addr    uint16
	Size    int
	Segment string
}

// Local is a parameter or local variable of a C function, from a debug file
// that knows them (ld65's csym records, the JSON file of oscar64, DWARF).
type Local struct {
	Name  string
	Func  string // the C name of the function it belongs to
	Class string // "auto", "reg", "static", "param" ... as the tool says
	// Offset is where the variable is: for a stack variable the offset from
	// the stack pointer or frame base, for a register variable the offset of
	// its register. Valid when HasOffset.
	Offset    int
	HasOffset bool
	// Addr is the address of a variable with static storage. Valid when HasAddr.
	Addr    uint16
	HasAddr bool
	// FrameReg is the zero-page address of the 16-bit register (low byte
	// first) that holds the frame base the Offset is added to: llvm-mos
	// keeps its software stack pointer (RS0) in zero page. Valid when
	// HasFrameReg; without it Offset is relative to something the debugger
	// cannot read.
	FrameReg    uint16
	HasFrameReg bool
	// CellUnsure is set on the parameters of an oscar64 function: the compiler
	// may pass one in the A and X registers and never write the zero-page
	// cell the debug file names (Addr), or leave an unused one out. oscar64 has
	// no rule written down for this (the native optimizer decides per
	// function), so the function's code is what tells where a value is (see
	// the ide package, cparams.go).
	CellUnsure bool
	// Loc is the location of the variable by code address, from DWARF location
	// lists and expressions the older fields can not say (registers, pieces,
	// constants). When it is set it is the answer: an address with no range
	// has no value. Addr and Offset are not set then.
	Loc  *Location
	Size int // bytes, 0 when the tool does not say
	// CC65Frame marks a cc65 stack variable: Offset is relative to the frame
	// the compiler tracks (the software stack pointer after the callee pushed
	// its last argument) and the sizes come from the gaps between offsets,
	// since the debug file's type table is empty. See ide/cc65frame.go.
	CC65Frame bool
	// CC65RegArg marks the last argument of a cc65 function, which is passed
	// in registers and pushed first by the function itself: the debug file
	// gives it no offset; it is at offset 0 and its size is the bytes the
	// push moved the stack pointer by.
	CC65RegArg bool
	// RegBank marks a cc65 register variable (-Or): Offset is from the
	// zero-page register bank (the label "regbank").
	RegBank bool
}

// Location is where a variable is, by code address (a pointer in Local keeps
// Local comparable).
type Location struct{ Ranges []LocRange }

// UsesFrame reports whether a piece is relative to the frame register.
func (l *Location) UsesFrame() bool {
	if l == nil {
		return false
	}
	for _, r := range l.Ranges {
		for _, p := range r.Pieces {
			if p.Kind == PieceFrame {
				return true
			}
		}
	}
	return false
}

// Line is what a loader gives the Builder for one range of addresses.
type Line struct {
	File       string // as the tool printed it; resolved by the Builder's Resolver
	Line       int    // 1-based
	Col        int
	Start, End uint32 // [Start, End)
	Basic      int    // BASIC line number, or 0
	Data       bool
	// Prio decides which line an address belongs to when ranges overlap:
	// the higher Prio wins, then the smaller range, then the one added first
	// (ld65 gives its C lines Prio 2 over its assembly lines, Prio 1).
	Prio int
	// Via is the expansion the line came from, see Loc.Via.
	Via string
}

type entry struct {
	start, end uint32
	file       int32
	line, col  int32
	basic      int32
	prio       int8
	data       bool
	seq        int32
	via        int32 // index in the Builder's and Info's vias; 0 none
}

// Builder collects what the loaders read. The zero value is not usable;
// call NewBuilder.
type Builder struct {
	res      Resolver
	files    []string
	fileIdx  map[string]int // key (folded when res.FoldCase) -> index
	resolved map[string]int // raw name -> file index, -1 for unusable
	ents     []entry
	syms     []Symbol
	segs     []Segment
	funcs    []Function
	vars     []Variable
	locals   []Local
	warns    []string
	capped   map[string]bool
	vias     []string // expansion texts; index 0 is ""
	viaIdx   map[string]int32
}

// NewBuilder returns a Builder that resolves file names with r.
func NewBuilder(r Resolver) *Builder {
	return &Builder{
		res:      r,
		fileIdx:  map[string]int{},
		resolved: map[string]int{},
		capped:   map[string]bool{},
		vias:     []string{""},
		viaIdx:   map[string]int32{},
	}
}

// Warn records a message about something dropped or unreadable; at most 50
// are kept.
func (b *Builder) Warn(msg string) {
	if len(b.warns) < maxWarnings {
		b.warns = append(b.warns, msg)
	}
}

// limit reports (once per name) that a limit was hit.
func (b *Builder) limit(name string) {
	if !b.capped[name] {
		b.capped[name] = true
		b.Warn("too many " + name + ": the rest is ignored")
	}
}

// fileID returns the index of the project file behind a raw name, or -1.
func (b *Builder) fileID(raw string) int {
	if id, ok := b.resolved[raw]; ok {
		return id
	}
	id := -1
	if rel, ok := b.res.Resolve(raw); ok {
		key := rel
		if b.res.FoldCase {
			key = strings.ToLower(rel)
		}
		if i, seen := b.fileIdx[key]; seen {
			id = i
		} else if len(b.files) < MaxFiles {
			id = len(b.files)
			b.files = append(b.files, rel)
			b.fileIdx[key] = id
		} else {
			b.limit("files")
		}
	}
	if len(b.resolved) < MaxFiles*4 {
		b.resolved[raw] = id
	}
	return id
}

// AddLine records that the addresses [Start, End) came from a source line.
// It reports whether the line was kept: a line of a file outside the project,
// an empty or invalid range or a line number below 1 is dropped.
func (b *Builder) AddLine(l Line) bool {
	if l.Line < 1 || l.Line > 1<<30 || l.Start >= l.End || l.Start >= 0x10000 || l.Col < 0 || l.Col > 1<<30 {
		return false
	}
	if l.End > 0x10000 {
		l.End = 0x10000
	}
	id := b.fileID(l.File)
	if id < 0 {
		return false
	}
	if len(b.ents) >= MaxEntries {
		b.limit("source line ranges")
		return false
	}
	b.ents = append(b.ents, entry{
		start: l.Start, end: l.End, file: int32(id), line: int32(l.Line), col: int32(l.Col),
		basic: int32(max(0, min(l.Basic, 1<<30))), prio: int8(max(-100, min(l.Prio, 100))), data: l.Data,
		seq: int32(len(b.ents)), via: b.viaID(l.Via),
	})
	return true
}

// viaID interns an expansion text.
func (b *Builder) viaID(v string) int32 {
	if v == "" {
		return 0
	}
	if id, ok := b.viaIdx[v]; ok {
		return id
	}
	if len(b.vias) >= MaxRecords {
		return 0
	}
	id := int32(len(b.vias))
	b.vias = append(b.vias, v)
	b.viaIdx[v] = id
	return id
}

// AddSymbol records a symbol. Names over 256 bytes, empty names and
// addresses over $FFFF are dropped.
func (b *Builder) AddSymbol(s Symbol) bool {
	if s.Name == "" || len(s.Name) > maxName || s.Size < 0 {
		return false
	}
	if len(b.syms) >= MaxSymbols {
		b.limit("symbols")
		return false
	}
	b.syms = append(b.syms, s)
	return true
}

// AddSegment records a segment.
func (b *Builder) AddSegment(s Segment) bool {
	if s.Start >= 0x10000 || len(s.Name) > maxName {
		return false
	}
	if len(b.segs) >= MaxRecords {
		b.limit("segments")
		return false
	}
	if s.Size > 0x10000-s.Start {
		s.Size = 0x10000 - s.Start
	}
	b.segs = append(b.segs, s)
	return true
}

// Stamp identifies the state of a source file: its size and modification time
// in nanoseconds since the Unix epoch.
type Stamp struct {
	Size    int64
	ModTime int64
}

// Info is the debug information of one build. It is immutable after Info
// returns it, so it is safe for concurrent reads.
type Info struct {
	// Warnings lists what the loaders dropped or could not read (bounded).
	Warnings []string
	// Functions and Variables come from debug files that know C (ld65), in
	// address order.
	Functions []Function
	Variables []Variable
	// Locals are the parameters and local variables of the C functions, in
	// the order the tool listed them (only debug files that know them).
	Locals []Local
	// Stamps says what each source file was like when the build read it, set
	// by the build (not by the loaders): the editor shows no address for a
	// file that has changed since. Nil when not recorded.
	Stamps map[string]Stamp

	files   []string
	fileIdx map[string]int
	fold    bool
	ents    []entry
	byLine  []int32 // indexes into ents sorted by (file, line, start)
	spans   []span  // addresses -> entry, sorted, not overlapping
	syms    []Symbol
	byName  map[string][]int32 // name -> indexes into syms
	segs    []Segment
	basic   map[int32][]Range
	vias    []string

	// mu guards files, fileIdx, orig and gen, which RenameFile changes after
	// the build.
	mu   sync.RWMutex
	orig []string // the file names as the build had them; nil until a rename
	gen  uint64
}

// span is a stretch of addresses that belongs to one entry.
type span struct {
	start, end uint32
	ent        int32
}

// Info builds the queryable Info. The Builder can go on collecting and build
// another Info later.
func (b *Builder) Info() *Info {
	in := &Info{
		Warnings: append([]string(nil), b.warns...),
		files:    append([]string(nil), b.files...),
		fileIdx:  make(map[string]int, len(b.files)),
		fold:     b.res.FoldCase,
		ents:     append([]entry(nil), b.ents...),
		syms:     append([]Symbol(nil), b.syms...),
		segs:     append([]Segment(nil), b.segs...),
		vias:     append([]string(nil), b.vias...),
	}
	for i, f := range in.files {
		in.fileIdx[in.key(f)] = i
	}
	in.Functions = append([]Function(nil), b.funcs...)
	in.Variables = append([]Variable(nil), b.vars...)
	in.Locals = append([]Local(nil), b.locals...)
	sort.SliceStable(in.Functions, func(i, j int) bool { return in.Functions[i].Start < in.Functions[j].Start })
	sort.SliceStable(in.Variables, func(i, j int) bool { return in.Variables[i].Addr < in.Variables[j].Addr })
	sort.SliceStable(in.syms, func(i, j int) bool { return in.syms[i].Addr < in.syms[j].Addr })
	sort.SliceStable(in.segs, func(i, j int) bool { return in.segs[i].Start < in.segs[j].Start })
	in.byName = make(map[string][]int32, len(in.syms))
	for i, s := range in.syms {
		in.byName[s.Name] = append(in.byName[s.Name], int32(i))
	}
	in.indexLines()
	return in
}

func (in *Info) key(f string) string {
	if in.fold {
		return strings.ToLower(f)
	}
	return f
}

func (in *Info) indexLines() {
	n := len(in.ents)
	in.byLine = make([]int32, n)
	for i := range in.byLine {
		in.byLine[i] = int32(i)
	}
	sort.Slice(in.byLine, func(a, b int) bool {
		x, y := &in.ents[in.byLine[a]], &in.ents[in.byLine[b]]
		switch {
		case x.file != y.file:
			return x.file < y.file
		case x.line != y.line:
			return x.line < y.line
		case x.start != y.start:
			return x.start < y.start
		}
		return x.seq < y.seq
	})
	for i := range in.ents {
		if e := &in.ents[i]; e.basic > 0 {
			if in.basic == nil {
				in.basic = map[int32][]Range{}
			}
			in.basic[e.basic] = append(in.basic[e.basic], Range{e.start, e.end})
		}
	}
	for _, rs := range in.basic {
		sort.Slice(rs, func(i, j int) bool { return rs[i].Start < rs[j].Start })
	}
	in.flatten()
}

// better reports whether entry a owns an address in preference to b.
func better(a, b *entry) bool {
	switch {
	case a.prio != b.prio:
		return a.prio > b.prio
	case a.end-a.start != b.end-b.start:
		return a.end-a.start < b.end-b.start
	}
	return a.seq < b.seq
}

type entHeap struct {
	ents []entry
	idx  []int32
}

func (h *entHeap) Len() int           { return len(h.idx) }
func (h *entHeap) Less(i, j int) bool { return better(&h.ents[h.idx[i]], &h.ents[h.idx[j]]) }
func (h *entHeap) Swap(i, j int)      { h.idx[i], h.idx[j] = h.idx[j], h.idx[i] }
func (h *entHeap) Push(x any)         { h.idx = append(h.idx, x.(int32)) }
func (h *entHeap) Pop() any {
	n := len(h.idx) - 1
	x := h.idx[n]
	h.idx = h.idx[:n]
	return x
}

// flatten sweeps the address space once and records, for every stretch of
// addresses, the entry that wins there: O(n log n) however the ranges overlap.
func (in *Info) flatten() {
	n := len(in.ents)
	if n == 0 {
		return
	}
	order := make([]int32, n)
	for i := range order {
		order[i] = int32(i)
	}
	sort.Slice(order, func(a, b int) bool {
		x, y := &in.ents[order[a]], &in.ents[order[b]]
		if x.start != y.start {
			return x.start < y.start
		}
		return x.seq < y.seq
	})
	h := &entHeap{ents: in.ents}
	next := 0
	cur := in.ents[order[0]].start
	for next < n || h.Len() > 0 {
		for next < n && in.ents[order[next]].start <= cur {
			heap.Push(h, order[next])
			next++
		}
		for h.Len() > 0 && in.ents[h.idx[0]].end <= cur {
			heap.Pop(h)
		}
		if h.Len() == 0 {
			if next >= n {
				break
			}
			cur = in.ents[order[next]].start
			continue
		}
		top := h.idx[0]
		stop := in.ents[top].end
		if next < n {
			stop = min(stop, in.ents[order[next]].start)
		}
		if k := len(in.spans) - 1; k >= 0 && in.spans[k].ent == top && in.spans[k].end == cur {
			in.spans[k].end = stop
		} else {
			in.spans = append(in.spans, span{cur, stop, top})
		}
		cur = stop
	}
}

func (in *Info) loc(e *entry) Loc {
	in.mu.RLock()
	f := in.files[e.file]
	in.mu.RUnlock()
	return Loc{File: f, Line: int(e.line), Col: int(e.col), Basic: int(e.basic), Data: e.data, Via: in.vias[e.via]}
}

// LineAt returns the source line the byte at addr came from. Where ranges
// overlap the most specific one wins (see Line.Prio).
func (in *Info) LineAt(addr uint16) (Loc, bool) {
	a := uint32(addr)
	i := sort.Search(len(in.spans), func(i int) bool { return in.spans[i].start > a })
	if i == 0 || a >= in.spans[i-1].end {
		return Loc{}, false
	}
	return in.loc(&in.ents[in.spans[i-1].ent]), true
}

// AddrsOf returns the address ranges a source line produced, in address
// order (a line can have several: loops unrolled by a macro, the pieces of a
// C statement). file is a project-relative slash path. A line without code
// gives nil.
func (in *Info) AddrsOf(file string, line int) []Range {
	in.mu.RLock()
	fi, ok := in.fileIdx[in.key(strings.ReplaceAll(file, `\`, "/"))]
	in.mu.RUnlock()
	if !ok || line < 1 || line > 1<<30 {
		return nil
	}
	f, l := int32(fi), int32(line)
	lo := sort.Search(len(in.byLine), func(i int) bool {
		e := &in.ents[in.byLine[i]]
		return e.file > f || e.file == f && e.line >= l
	})
	var out []Range
	for i := lo; i < len(in.byLine); i++ {
		e := &in.ents[in.byLine[i]]
		if e.file != f || e.line != l {
			break
		}
		r := Range{e.start, e.end}
		if k := len(out) - 1; k >= 0 && out[k] == r {
			continue
		}
		out = append(out, r)
	}
	return out
}

// LineRange is the code of one source line: the addresses [Start, End) came
// from File:Line.
type LineRange struct {
	Start, End uint32
	Loc
}

// LineRanges returns the whole address map in address order, one range per
// stretch of addresses that belongs to one source line (where ranges overlap
// the most specific one wins, as LineAt does). It is the machine-readable
// "C line to address range" mapping: AddrsOf answers for one line, this
// lists them all. The result is new, the caller may change it.
func (in *Info) LineRanges() []LineRange {
	out := make([]LineRange, 0, len(in.spans))
	for _, s := range in.spans {
		out = append(out, LineRange{Start: s.start, End: s.end, Loc: in.loc(&in.ents[s.ent])})
	}
	return out
}

// LocalsOf returns the parameters and local variables of the C function with
// that name (without a leading underscore).
func (in *Info) LocalsOf(function string) []Local {
	var out []Local
	for _, l := range in.Locals {
		if l.Func == function {
			out = append(out, l)
		}
	}
	return out
}

// AddrsOfBasic returns the address ranges of a BASIC line number, or nil.
func (in *Info) AddrsOfBasic(number int) []Range {
	return in.basic[int32(number)]
}

// Files returns the project-relative paths of the source files that have
// lines, in the order they were first seen. Do not change the result.
func (in *Info) Files() []string {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return append([]string(nil), in.files...)
}

// RenameFile follows a rename of a project file or folder (project-relative
// slash paths) made after the build: the address map names the file by its new
// path until the next build replaces the map. It is safe to call while others
// read the map.
func (in *Info) RenameFile(from, to string) {
	if in == nil {
		return
	}
	from, to = strings.Trim(strings.ReplaceAll(from, `\`, "/"), "/"), strings.Trim(strings.ReplaceAll(to, `\`, "/"), "/")
	if from == "" || to == "" {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.orig == nil {
		in.orig = append([]string(nil), in.files...)
	}
	kf := in.key(from)
	changed := false
	for i, f := range in.files {
		k := in.key(f)
		switch {
		case k == kf:
			in.files[i] = to
		case strings.HasPrefix(k, kf+"/"):
			in.files[i] = to + f[len(from):]
		default:
			continue
		}
		changed = true
	}
	if !changed {
		return
	}
	in.gen++
	in.fileIdx = make(map[string]int, len(in.files))
	for i, f := range in.files {
		in.fileIdx[in.key(f)] = i
	}
}

// Generation changes whenever RenameFile changed a name; caches of answers
// from the map include it.
func (in *Info) Generation() uint64 {
	if in == nil {
		return 0
	}
	in.mu.RLock()
	defer in.mu.RUnlock()
	return in.gen
}

// StampOf returns what the build recorded for a file (by its current name,
// also after a rename).
func (in *Info) StampOf(rel string) (Stamp, bool) {
	in.mu.RLock()
	defer in.mu.RUnlock()
	if in.orig != nil {
		if i, ok := in.fileIdx[in.key(rel)]; ok {
			if st, ok := in.Stamps[in.orig[i]]; ok {
				return st, true
			}
		}
	}
	st, ok := in.Stamps[rel]
	return st, ok
}

// Symbol returns the nearest label at or before addr and the distance from
// it. Among several labels at one address the first one added wins.
func (in *Info) Symbol(addr uint16) (s Symbol, offset int, ok bool) {
	i := sort.Search(len(in.syms), func(i int) bool { return in.syms[i].Addr > addr })
	if i == 0 {
		return Symbol{}, 0, false
	}
	s = in.syms[i-1]
	// first of the labels at that address
	j := sort.Search(len(in.syms), func(i int) bool { return in.syms[i].Addr >= s.Addr })
	return in.syms[j], int(addr) - int(s.Addr), true
}

// SymbolsAt returns every symbol at exactly addr.
func (in *Info) SymbolsAt(addr uint16) []Symbol {
	lo := sort.Search(len(in.syms), func(i int) bool { return in.syms[i].Addr >= addr })
	hi := lo
	for hi < len(in.syms) && in.syms[hi].Addr == addr {
		hi++
	}
	if lo == hi {
		return nil
	}
	return in.syms[lo:hi:hi]
}

// LabelAt returns the name of the first symbol at exactly addr. Its
// signature fits m6502.Disassemble.
func (in *Info) LabelAt(addr uint16) (string, bool) {
	if s := in.SymbolsAt(addr); len(s) > 0 {
		return s[0].Name, true
	}
	return "", false
}

// Lookup finds a symbol by name. The name is tried as written, then with
// the leading underscore C compilers add.
func (in *Info) Lookup(name string) (Symbol, bool) {
	if all := in.LookupAll(name); len(all) > 0 {
		return all[0], true
	}
	return Symbol{}, false
}

// LookupAll returns every symbol of that name (local labels repeat in
// different scopes), as Lookup tries the name.
func (in *Info) LookupAll(name string) []Symbol {
	idx := in.byName[name]
	if len(idx) == 0 && name != "" && name[0] != '_' {
		idx = in.byName["_"+name]
	}
	out := make([]Symbol, len(idx))
	for i, k := range idx {
		out[i] = in.syms[k]
	}
	return out
}

// Symbols returns all symbols in address order. Do not change the result.
func (in *Info) Symbols() []Symbol { return in.syms }

// Segments returns the segments in address order. Do not change the result.
func (in *Info) Segments() []Segment { return in.segs }

// SegmentAt returns the segment that holds addr.
func (in *Info) SegmentAt(addr uint16) (Segment, bool) {
	a := uint32(addr)
	i := sort.Search(len(in.segs), func(i int) bool { return in.segs[i].Start > a })
	for j := i - 1; j >= 0 && j >= i-8; j-- { // overlaps are rare; look a few back
		if s := in.segs[j]; a < s.Start+s.Size {
			return s, true
		}
	}
	return Segment{}, false
}

// FunctionAt returns the C function that holds addr.
func (in *Info) FunctionAt(addr uint16) (Function, bool) {
	a := uint32(addr)
	i := sort.Search(len(in.Functions), func(i int) bool { return uint32(in.Functions[i].Start) > a })
	for j := i - 1; j >= 0 && j >= i-8; j-- {
		f := in.Functions[j]
		end := uint32(f.End)
		if end == 0 {
			end = 0x10000
		}
		if a < end {
			return f, true
		}
	}
	return Function{}, false
}

// NumLines is the number of source-line ranges, for sizing and tests.
func (in *Info) NumLines() int { return len(in.ents) }
