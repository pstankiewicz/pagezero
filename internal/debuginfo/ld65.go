package debuginfo

import (
	"sort"
)

// maxVariables bounds the variables taken from one debug file.
const maxVariables = 4096

// dataSegments hold variables; cc65's own zero page variables (sp, ptr1 ...)
// are imported, so they have no value in the program's modules and are not
// listed.
var dataSegments = map[string]bool{"DATA": true, "BSS": true, "RODATA": true, "ZEROPAGE": true, "ZP": true}

type ldSpan struct{ seg, start, size int64 }

type ldSeg struct {
	name        string
	start, size int64
	writable    bool // type=rw, bss or zp
}

type ldLine struct {
	file, line int64
	typ        int64
	spans      [2]int32 // [from, to) in the span id pool
}

type ldScope struct {
	id        int64
	name, typ string
	spans     [2]int32
}

type ldCSym struct {
	name, class string
	scope, sym  int64 // -1 when absent
	offs        int64
	hasOffs     bool
}

type ldSym struct {
	id           int64
	name, typ    string
	val, size    int64
	hasVal, hasS bool
	seg, scope   int64
	hasSeg       bool
}

// fields calls fn for each key=value pair of an ld65 record. A value may be
// quoted with backslash escapes. The scan is linear.
func fields(rest []byte, fn func(key, val []byte)) {
	i := 0
	for i < len(rest) {
		for i < len(rest) && (rest[i] == ',' || isSpace(rest[i])) {
			i++
		}
		k := i
		for i < len(rest) && rest[i] != '=' && rest[i] != ',' {
			i++
		}
		if i >= len(rest) || rest[i] != '=' {
			continue // a key without a value: skip it
		}
		key := rest[k:i]
		i++ // '='
		var val []byte
		if i < len(rest) && rest[i] == '"' {
			i++
			v := i
			for i < len(rest) && rest[i] != '"' {
				if rest[i] == '\\' && i+1 < len(rest) {
					i++
				}
				i++
			}
			val = rest[v:min(i, len(rest))]
			if i < len(rest) {
				i++ // closing quote
			}
		} else {
			v := i
			for i < len(rest) && rest[i] != ',' {
				i++
			}
			val = rest[v:i]
		}
		fn(key, val)
	}
}

// unquote removes backslash escapes of a quoted ld65 value.
func unquote(v []byte) string {
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' {
			out := make([]byte, 0, len(v))
			out = append(out, v[:i]...)
			for ; i < len(v); i++ {
				if v[i] == '\\' && i+1 < len(v) {
					i++
				}
				out = append(out, v[i])
			}
			return string(out)
		}
	}
	return string(v)
}

// ParseLd65DbgFile reads the debug file of ld65 (--dbgfile, version 2): a
// line based file of "record<TAB>key=value,key=value" records. It gives the
// C and assembly lines of every address (a C line wins over an assembly
// line), the labels, the segments, and the C functions and global variables.
// Unknown records and keys are skipped, so newer files read too; records
// that do not make sense (a span of an unknown segment, an id that is not a
// number) are dropped. File names are resolved by the Builder's Resolver, so
// the lines of library modules, which are not in the project, are dropped.
func (b *Builder) ParseLd65DbgFile(data []byte) {
	files := map[int64]string{}
	spans := map[int64]ldSpan{}
	segs := map[int64]ldSeg{}
	var lines []ldLine
	var scopes []ldScope
	var syms []ldSym
	var csyms []ldCSym
	pool := []int32{} // span ids of lines and scopes
	over := false
	room := func(n int) bool { // true when there is room
		if n >= MaxRecords {
			over = true
			return false
		}
		return true
	}

	skipped := eachLine(data, func(_ int, raw []byte) bool {
		kind, rest := nextField(raw)
		switch string(kind) {
		case "file", "span", "seg", "line", "scope", "sym", "csym":
		default:
			return true
		}
		var (
			id, start, size, seg, file, line, scopeID, val int64 = -1, -1, -1, -1, -1, -1, -1, -1
			name, typ, class                               string
			hasName, hasOffs                               bool
			offs, symRef                                   int64 = 0, -1
			lineType                                       int64
			spanList                                       []byte
		)
		fields(rest, func(k, v []byte) {
			switch string(k) {
			case "id":
				if n, ok := parseNumber(v); ok {
					id = n
				}
			case "name":
				name, hasName = unquote(v), true
			case "type":
				typ = string(v)
				if n, ok := parseNumber(v); ok {
					lineType = n // a line's type is a number: 1 for a C line
				}
			case "start":
				if n, ok := parseNumber(v); ok {
					start = n
				}
			case "size":
				if n, ok := parseNumber(v); ok {
					size = n
				}
			case "seg":
				if n, ok := parseNumber(v); ok {
					seg = n
				}
			case "file":
				if n, ok := parseNumber(v); ok {
					file = n
				}
			case "line":
				if n, ok := parseNumber(v); ok {
					line = n
				}
			case "scope":
				if n, ok := parseNumber(v); ok {
					scopeID = n
				}
			case "val":
				if n, ok := parseNumber(v); ok {
					val = n
				}
			case "sym":
				if n, ok := parseNumber(v); ok {
					symRef = n
				}
			case "span":
				spanList = v
			case "sc":
				class = string(v)
			case "offs":
				if n, ok := parseNumber(v); ok {
					offs, hasOffs = n, true
				}
			}
		})
		if id < 0 {
			return true
		}
		switch string(kind) {
		case "file":
			if hasName && room(len(files)) {
				files[id] = name
			}
		case "span":
			if seg >= 0 && start >= 0 && size >= 0 && room(len(spans)) {
				spans[id] = ldSpan{seg, start, size}
			}
		case "seg":
			if start >= 0 && room(len(segs)) {
				segs[id] = ldSeg{name, start, max(size, 0), typ != "" && typ != "ro"}
			}
		case "line":
			if file >= 0 && line >= 0 && len(spanList) > 0 && room(len(lines)) {
				from := int32(len(pool))
				pool = appendIDs(pool, spanList)
				lines = append(lines, ldLine{file, line, lineType, [2]int32{from, int32(len(pool))}})
			}
		case "scope":
			if room(len(scopes)) {
				from := int32(len(pool))
				pool = appendIDs(pool, spanList)
				scopes = append(scopes, ldScope{id: id, name: name, typ: typ, spans: [2]int32{from, int32(len(pool))}})
			}
		case "csym":
			if hasName && room(len(csyms)) {
				csyms = append(csyms, ldCSym{name: name, class: class, scope: scopeID, sym: symRef, offs: offs, hasOffs: hasOffs})
			}
		case "sym":
			if room(len(syms)) {
				s := ldSym{id: id, name: name, typ: typ, seg: seg, scope: scopeID, hasSeg: seg >= 0}
				if val >= 0 {
					s.val, s.hasVal = val, true
				}
				if size >= 0 {
					s.size, s.hasS = size, true
				}
				syms = append(syms, s)
			}
		}
		return !over
	})
	if skipped > 0 {
		b.Warn("ld65 debug file: skipped overlong lines")
	}
	if over {
		b.limit("debug file records")
	}

	// where gives the address range of a span.
	where := func(id int32) (Range, bool) {
		sp, ok := spans[int64(id)]
		if !ok || sp.size <= 0 {
			return Range{}, false
		}
		sg, ok := segs[sp.seg]
		if !ok {
			return Range{}, false
		}
		start := sg.start + sp.start
		if start < 0 || start >= 0x10000 {
			return Range{}, false
		}
		return Range{uint32(start), uint32(min(start+sp.size, 0x10000))}, true
	}

	for _, l := range lines {
		if l.line < 1 {
			continue
		}
		name, ok := files[l.file]
		if !ok {
			continue
		}
		var rs []Range
		for _, id := range pool[l.spans[0]:l.spans[1]] {
			if r, ok := where(id); ok {
				rs = append(rs, r)
			}
		}
		sort.Slice(rs, func(i, j int) bool {
			return rs[i].Start < rs[j].Start || rs[i].Start == rs[j].Start && rs[i].End < rs[j].End
		})
		prio := 1 // an assembly line
		if l.typ == 1 {
			prio = 2 // a C line
		}
		for i, r := range rs {
			if i > 0 && r == rs[i-1] {
				continue
			}
			b.AddLine(Line{File: name, Line: int(l.line), Start: r.Start, End: r.End, Prio: prio})
		}
	}

	for _, sg := range segs {
		if sg.name != "" {
			b.AddSegment(Segment{Name: sg.name, Start: uint32(min(sg.start, 0x10000)), Size: uint32(min(sg.size, 0x10000)), Writable: sg.writable})
		}
	}
	// segments come from a map: order them so that equal input gives equal output
	sort.SliceStable(b.segs, func(i, j int) bool {
		x, y := b.segs[i], b.segs[j]
		return x.Start < y.Start || x.Start == y.Start && x.Name < y.Name
	})

	scopeName := map[int64]string{}
	for _, sc := range scopes {
		scopeName[sc.id] = sc.name
	}
	symByName := map[string]ldSym{}
	for _, s := range syms {
		if _, dup := symByName[s.name]; !dup {
			symByName[s.name] = s
		}
	}
	for _, s := range syms {
		if s.typ != "lab" || !s.hasVal || s.val < 0 || s.val > 0xFFFF {
			continue
		}
		sym := Symbol{Name: s.name, Addr: uint16(s.val), Scope: scopeName[s.scope]}
		if s.hasS {
			sym.Size = int(min(s.size, 0x10000))
		}
		if s.hasSeg {
			sym.Segment = segs[s.seg].name
		}
		b.AddSymbol(sym)
	}
	for _, sc := range scopes {
		if sc.typ != "scope" || len(sc.name) < 2 || sc.name[0] != '_' {
			continue
		}
		var lo, hi int64 = 1 << 30, -1
		for _, id := range pool[sc.spans[0]:sc.spans[1]] {
			if r, ok := where(id); ok {
				lo, hi = min(lo, int64(r.Start)), max(hi, int64(r.End))
			}
		}
		if hi < 0 {
			sym, ok := symByName[sc.name]
			if !ok || !sym.hasVal || !sym.hasS || sym.size <= 0 {
				continue
			}
			lo, hi = sym.val, sym.val+sym.size
		}
		if lo < 0 || lo > 0xFFFF {
			continue
		}
		b.funcs = append(b.funcs, Function{Name: sc.name[1:], Start: uint16(lo), End: uint16(min(hi, 0x10000))})
	}
	b.vars = append(b.vars, ldVariables(syms, segs, spans)...)
	b.locals = append(b.locals, ldLocals(csyms, scopeName, syms)...)
}

// ldLocals lists the C symbols that belong to a function: its parameters and
// local variables. cc65 writes a "csym" record for each; a variable on the
// software stack has an offset (relative to the stack pointer after the
// function's prologue), a register variable the offset of its zero page
// register, a static one the label of its storage. The function's own record
// (named like its scope) is not a local.
func ldLocals(csyms []ldCSym, scopeName map[int64]string, syms []ldSym) []Local {
	symByID := map[int64]ldSym{}
	for _, s := range syms {
		symByID[s.id] = s
	}
	var out []Local
	for _, c := range csyms {
		sc := scopeName[c.scope]
		if len(sc) < 2 || sc[0] != '_' || c.name == sc[1:] {
			continue
		}
		l := Local{Name: c.name, Func: sc[1:], Class: c.class, Offset: int(max(min(c.offs, 1<<20), -1<<20)), HasOffset: c.hasOffs}
		if s, ok := symByID[c.sym]; ok && s.hasVal && s.val >= 0 && s.val <= 0xFFFF {
			l.Addr, l.HasAddr = uint16(s.val), true
		}
		out = append(out, l)
		if len(out) >= maxVariables {
			break
		}
	}
	markCC65Frames(out)
	return out
}

// markCC65Frames marks the stack variables of each function (class auto with
// an offset) and gives them sizes. In cc65 the locals sit below the frame
// (offsets -n .. -1, the topmost ends at 0) and the stack arguments above it
// (the first at 1), so a local reaches up to the next higher offset, and an
// argument up to the next one; the last argument's size is not known.
func markCC65Frames(ls []Local) {
	for i := range ls {
		if ls[i].Class == "reg" && ls[i].HasOffset && !ls[i].HasAddr {
			ls[i].RegBank = true // a register variable (-Or): in the register bank
			// they are placed downward from the top of the bank (6 bytes), so one
			// reaches up to the next one above it
			top := 6
			for j := range ls {
				if ls[j].Func == ls[i].Func && ls[j].Class == "reg" && ls[j].HasOffset && ls[j].Offset > ls[i].Offset && ls[j].Offset < top {
					top = ls[j].Offset
				}
			}
			ls[i].Size = max(min(top-ls[i].Offset, 6), 0)
			continue
		}
		if ls[i].Class == "auto" && !ls[i].HasOffset && !ls[i].HasAddr {
			ls[i].CC65Frame, ls[i].CC65RegArg = true, true // the argument passed in registers
			ls[i].HasOffset, ls[i].Offset = true, 0
			continue
		}
		if ls[i].Class != "auto" || !ls[i].HasOffset {
			continue
		}
		fn := ls[i].Func
		// the nearest offset above this one in the same function
		next, found := 0, false
		if ls[i].Offset < 0 {
			next, found = 0, true
		}
		for j := range ls {
			if ls[j].Func == fn && ls[j].Class == "auto" && ls[j].HasOffset && ls[j].Offset > ls[i].Offset && (!found || ls[j].Offset < next) {
				if ls[i].Offset < 0 && ls[j].Offset > 0 {
					continue // an argument is not the end of a local
				}
				next, found = ls[j].Offset, true
			}
		}
		ls[i].CC65Frame = true
		if found {
			ls[i].Size = min(next-ls[i].Offset, 64)
		}
	}
}

// appendIDs appends the ids of "1+22+3" to dst. Anything that is not an
// ASCII number is skipped, so a stray character cannot make a wrong id.
func appendIDs(dst []int32, v []byte) []int32 {
	i := 0
	for i < len(v) {
		j := i
		for j < len(v) && v[j] != '+' {
			j++
		}
		if n, ok := parseDec(v[i:j]); ok {
			dst = append(dst, int32(n))
		}
		i = j + 1
	}
	return dst
}

// ldVariables lists the labels _name in data segments: C globals and file
// statics (function statics are Lxxxx labels and stay out). The size is the
// label's size, else a span of that segment starting there (cc65 makes one
// per variable), else up to the next label.
func ldVariables(syms []ldSym, segs map[int64]ldSeg, spans map[int64]ldSpan) []Variable {
	type label struct {
		addr int64
		name string
		seg  int64
		size int64 // 0: unknown
	}
	var labels []label
	allAddrs := map[int64][]int64{}
	for _, s := range syms {
		if s.typ != "lab" || !s.hasVal || !s.hasSeg {
			continue
		}
		allAddrs[s.seg] = append(allAddrs[s.seg], s.val)
		if sg, ok := segs[s.seg]; ok && dataSegments[sg.name] && len(s.name) > 0 && s.name[0] == '_' {
			sz := int64(0)
			if s.hasS {
				sz = s.size
			}
			labels = append(labels, label{s.val, s.name, s.seg, sz})
		}
	}
	type segAddr struct{ seg, addr int64 }
	spanSize := map[segAddr]int64{}
	for _, sp := range spans {
		sg, ok := segs[sp.seg]
		if !ok || sp.size <= 0 {
			continue
		}
		k := segAddr{sp.seg, sg.start + sp.start}
		if old, ok := spanSize[k]; !ok || sp.size < old {
			spanSize[k] = sp.size
		}
	}
	for seg, a := range allAddrs {
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		allAddrs[seg] = a
	}
	sort.SliceStable(labels, func(i, j int) bool {
		if labels[i].addr != labels[j].addr {
			return labels[i].addr < labels[j].addr
		}
		return labels[i].name < labels[j].name
	})
	var out []Variable
	type seenKey struct {
		name string
		addr int64
	}
	seen := map[seenKey]bool{}
	for _, l := range labels {
		k := seenKey{l.name, l.addr}
		if seen[k] || l.addr < 0 || l.addr > 0xFFFF {
			continue
		}
		seen[k] = true
		size := l.size
		if size <= 0 {
			size = spanSize[segAddr{l.seg, l.addr}]
		}
		if size <= 0 {
			sg := segs[l.seg]
			later := allAddrs[l.seg]
			i := sort.Search(len(later), func(i int) bool { return later[i] > l.addr })
			end := sg.start + sg.size
			if i < len(later) {
				end = later[i]
			}
			size = max(1, end-l.addr)
		}
		out = append(out, Variable{Name: l.name[1:], Addr: uint16(l.addr), Size: int(min(size, 0x10000)), Segment: segs[l.seg].name})
		if len(out) >= maxVariables {
			break
		}
	}
	return out
}
