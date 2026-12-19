// Package flow builds the Flow view of an assembly program: a static call
// graph of its routines and the chain of raster interrupt handlers. It has no
// UI code and reads no files: a caller gives it the instructions and labels
// of an assembled program (from the built-in assembler, or from the debug
// information and the program file of the last build) and gets a Graph and a
// Layout back.
//
// Everything is linear in the size of the program except the sorts, and every
// limit is a constant here.
package flow

import (
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/m6502"
)

// Limits.
const (
	// MaxInsns is the most instructions one analysis reads.
	MaxInsns = 300000
	// MaxRoutines is the most routines a graph keeps (by address).
	MaxRoutines = 4000
	// MaxEdges is the most edges a graph keeps.
	MaxEdges = 20000
)

// Source says where the instructions came from.
type Source uint8

// The sources.
const (
	// SourceBuiltin is an assembly with the built-in assembler.
	SourceBuiltin Source = iota + 1
	// SourceBuild is the program file and the debug information of the last
	// build of an external assembler.
	SourceBuild
)

// Insn is one instruction of the program.
type Insn struct {
	Addr   int
	Size   int
	Cycles int
	Op     byte
	Mn     string // upper case
	Mode   m6502.Mode
	// Arg is the operand: the value of an immediate, the address of an
	// absolute or zero page operand.
	Arg  int
	File string // project-relative; "" when unknown
	Line int    // 1-based; 0 when unknown
}

// Label is a named address.
type Label struct {
	Name  string
	Addr  int
	File  string
	Line  int
	Local bool
}

// Input is what the analysis reads.
type Input struct {
	Insns  []Insn
	Labels []Label
	// Start is the address the program starts at (the SYS target), or -1.
	Start  int
	Source Source
}

// Role bits of a node.
const (
	RoleEntry    uint8 = 1 << iota // the program start
	RoleCalled                     // the target of a JSR
	RoleJumped                     // the target of a JMP from another routine
	RoleIRQ                        // an IRQ handler
	RoleNMI                        // an NMI handler
	RoleBRK                        // a BRK handler
	RoleExternal                   // outside the program (the KERNAL)
)

// Node is one routine.
type Node struct {
	ID    int
	Name  string
	Addr  int
	File  string
	Line  int // 1-based, 0 when unknown
	Roles uint8
	// Bytes and Cycles are the sum over the routine's instructions; Cycles
	// are base cycles, every instruction counted once.
	Bytes, Cycles, Insns int
	// Raster is the raster line a handler runs at, when the code that
	// installed it set $D012 (HasRaster).
	Raster    int
	HasRaster bool
	// Meas is the measured run of the routine, set by Overlay.
	Meas *Measure
}

// EdgeKind is what an edge is.
type EdgeKind uint8

// The edge kinds.
const (
	EdgeCall   EdgeKind = iota + 1 // JSR
	EdgeJump                       // JMP to another routine
	EdgeVector                     // stores the address of a handler in an interrupt vector
)

// Edge is a relation between two routines. Sites of the same kind between
// the same routines are one edge.
type Edge struct {
	From, To int
	Kind     EdgeKind
	// Count is how many sites there are.
	Count int
	// Vector is "IRQ", "NMI" or "BRK" for a vector edge.
	Vector string
	// Raster is the line the installing code set in $D012 (vector edges).
	Raster    int
	HasRaster bool
	// File and Line are the first site.
	File string
	Line int
}

// Step is one handler of a chain.
type Step struct {
	Node      int
	From      int // the routine that installed it
	Raster    int
	HasRaster bool
}

// Chain is the interrupt handlers of one vector in the order they chain.
type Chain struct {
	Vector string
	Steps  []Step
	// Loops says the last handler installs one that is already in the chain
	// (the usual frame loop).
	Loops bool
}

// Graph is the result of the analysis.
type Graph struct {
	Source Source
	Nodes  []Node
	Edges  []Edge
	Chains []Chain
	// Out and In list the edge indexes of every node, in edge order.
	Out, In [][]int
	// Order lists the node IDs from the entry points outwards (breadth
	// first); Rank is the position of a node in it.
	Order, Rank []int
	// Entry is the node of the program start, or -1.
	Entry int
	// Truncated says a limit cut routines or edges.
	Truncated bool
}

type vecInfo struct {
	name string
	role uint8
}

// vectors maps the address of the low byte of an interrupt vector.
var vectors = map[int]vecInfo{
	0x0314: {"IRQ", RoleIRQ}, 0xFFFE: {"IRQ", RoleIRQ},
	0x0316: {"BRK", RoleBRK},
	0x0318: {"NMI", RoleNMI}, 0xFFFA: {"NMI", RoleNMI},
}

// event is a vector installation found in the code.
type event struct {
	idx    int // the instruction (index in the sorted list) of the last store
	vec    int
	target int
}

type write struct{ idx, val int }

// Build analyses a program.
func Build(in Input) *Graph {
	g := &Graph{Source: in.Source, Entry: -1}
	insns := sortInsns(in.Insns)
	idxAt := make(map[int]int, len(insns))
	for i := range insns {
		idxAt[insns[i].Addr] = i
	}
	labelAt, anyLabel := indexLabels(in.Labels)

	events, d012, d011 := scan(insns, anyLabel)

	// Seeds: the addresses a routine starts at.
	seeds := map[int]uint8{}
	external := map[int]uint8{}
	if i, ok := idxAt[in.Start]; ok && in.Start >= 0 {
		seeds[insns[i].Addr] |= RoleEntry
	}
	for i := range insns {
		in := &insns[i]
		if in.Mn == "JSR" && in.Mode == m6502.Absolute {
			if _, ok := idxAt[in.Arg]; ok {
				seeds[in.Arg] |= RoleCalled
			}
		}
	}
	for _, e := range events {
		role := vectors[e.vec].role
		if _, ok := idxAt[e.target]; ok {
			seeds[e.target] |= role
		} else {
			external[e.target] |= role
		}
	}
	for i := range insns {
		in := &insns[i]
		if in.Mn != "JMP" || in.Mode != m6502.Absolute {
			continue
		}
		if _, ok := idxAt[in.Arg]; !ok {
			continue
		}
		if l, ok := labelAt[in.Arg]; ok && l.Name != "" && startsBlock(insns, idxAt[in.Arg]) {
			seeds[in.Arg] |= RoleJumped
		}
	}

	// Nodes by address.
	addrs := make([]int, 0, len(seeds))
	for a := range seeds {
		addrs = append(addrs, a)
	}
	sort.Ints(addrs)
	if len(addrs) > MaxRoutines {
		addrs, g.Truncated = addrs[:MaxRoutines], true
	}
	byAddr := make(map[int]int, len(addrs)+len(external))
	for _, a := range addrs {
		n := Node{ID: len(g.Nodes), Addr: a, Roles: seeds[a]}
		n.Name = nodeName(labelAt, a)
		i := idxAt[a]
		n.File, n.Line = insns[i].File, insns[i].Line
		if l, ok := labelAt[a]; ok && l.File != "" {
			n.File, n.Line = l.File, l.Line
		}
		byAddr[a] = n.ID
		g.Nodes = append(g.Nodes, n)
	}
	var ext []int
	for a := range external {
		ext = append(ext, a)
	}
	sort.Ints(ext)
	for _, a := range ext {
		n := Node{ID: len(g.Nodes), Addr: a, Roles: external[a] | RoleExternal, Name: fmt.Sprintf("$%04X", a)}
		byAddr[a] = n.ID
		g.Nodes = append(g.Nodes, n)
	}
	if id, ok := byAddr[in.Start]; ok && in.Start >= 0 {
		g.Entry = id
	}

	// Ownership: the nearest seed at or below an instruction's address.
	owner := make([]int, len(insns))
	cur := -1
	ni := 0
	for i := range insns {
		for ni < len(addrs) && addrs[ni] <= insns[i].Addr {
			cur = byAddr[addrs[ni]]
			ni++
		}
		owner[i] = cur
		if cur >= 0 {
			n := &g.Nodes[cur]
			n.Bytes += insns[i].Size
			n.Cycles += insns[i].Cycles
			n.Insns++
		}
	}
	ownerOfAddr := func(a int) int {
		if i, ok := idxAt[a]; ok {
			return owner[i]
		}
		return -1
	}

	// Edges.
	type ekey struct {
		from, to int
		kind     EdgeKind
		vec      string
	}
	emap := map[ekey]int{}
	add := func(k ekey, file string, line int) *Edge {
		if j, ok := emap[k]; ok {
			g.Edges[j].Count++
			return &g.Edges[j]
		}
		if len(g.Edges) >= MaxEdges {
			g.Truncated = true
			return nil
		}
		emap[k] = len(g.Edges)
		g.Edges = append(g.Edges, Edge{From: k.from, To: k.to, Kind: k.kind, Vector: k.vec, Count: 1, File: file, Line: line})
		return &g.Edges[len(g.Edges)-1]
	}
	for i := range insns {
		from := owner[i]
		if from < 0 {
			continue
		}
		in := &insns[i]
		if in.Mode != m6502.Absolute {
			continue
		}
		switch in.Mn {
		case "JSR":
			if to, ok := byAddr[in.Arg]; ok && g.Nodes[to].Roles&RoleExternal == 0 {
				add(ekey{from, to, EdgeCall, ""}, in.File, in.Line)
			}
		case "JMP":
			if to := ownerOfAddr(in.Arg); to >= 0 && to != from {
				add(ekey{from, to, EdgeJump, ""}, in.File, in.Line)
			}
		}
	}
	for _, e := range events {
		from := owner[e.idx]
		to, ok := byAddr[e.target]
		if from < 0 || !ok {
			continue
		}
		vi := vectors[e.vec]
		ed := add(ekey{from, to, EdgeVector, vi.name}, insns[e.idx].File, insns[e.idx].Line)
		if ed != nil && ed.Count == 1 {
			ed.Raster, ed.HasRaster = rasterFor(e.idx, owner, d012, d011)
		}
	}
	sort.SliceStable(g.Edges, func(a, b int) bool {
		x, y := &g.Edges[a], &g.Edges[b]
		switch {
		case x.From != y.From:
			return x.From < y.From
		case x.To != y.To:
			return x.To < y.To
		}
		return x.Kind < y.Kind
	})
	g.Out, g.In = make([][]int, len(g.Nodes)), make([][]int, len(g.Nodes))
	for i := range g.Edges {
		e := &g.Edges[i]
		g.Out[e.From] = append(g.Out[e.From], i)
		g.In[e.To] = append(g.In[e.To], i)
		if e.Kind == EdgeVector && e.HasRaster && !g.Nodes[e.To].HasRaster {
			g.Nodes[e.To].Raster, g.Nodes[e.To].HasRaster = e.Raster, true
		}
	}
	g.buildChains()
	g.buildOrder()
	return g
}

func sortInsns(in []Insn) []Insn {
	if len(in) > MaxInsns {
		in = in[:MaxInsns]
	}
	out := append([]Insn(nil), in...)
	sort.SliceStable(out, func(a, b int) bool { return out[a].Addr < out[b].Addr })
	// One instruction per address: the first one wins (a macro run twice).
	w := 0
	for i := range out {
		if w > 0 && out[w-1].Addr == out[i].Addr {
			continue
		}
		out[w] = out[i]
		w++
	}
	return out[:w]
}

// indexLabels returns the first global label of every address and the set of
// all label addresses.
func indexLabels(ls []Label) (global map[int]Label, any map[int]bool) {
	global, any = map[int]Label{}, map[int]bool{}
	for _, l := range ls {
		if l.Name == "" {
			continue
		}
		any[l.Addr] = true
		if l.Local {
			continue
		}
		if old, ok := global[l.Addr]; !ok || l.Name < old.Name && old.File == l.File && old.Line == l.Line {
			global[l.Addr] = l
		}
	}
	return global, any
}

func nodeName(labelAt map[int]Label, a int) string {
	if l, ok := labelAt[a]; ok {
		return l.Name
	}
	return fmt.Sprintf("$%04X", a)
}

// startsBlock says nothing falls into the instruction: it is the first one,
// follows a gap, or follows an RTS, RTI or JMP.
func startsBlock(insns []Insn, i int) bool {
	if i == 0 {
		return true
	}
	p := &insns[i-1]
	if p.Addr+p.Size != insns[i].Addr {
		return true
	}
	switch p.Mn {
	case "RTS", "RTI", "JMP", "BRK":
		return true
	}
	return false
}

// scan walks the instructions in address order tracking the immediate values
// of A, X and Y, and returns the interrupt vector installations and the
// stores to $D012 and $D011 with a known value.
func scan(insns []Insn, labels map[int]bool) (events []event, d012, d011 []write) {
	type reg struct {
		v  int
		ok bool
	}
	var a, x, y reg
	type pend struct {
		lo, hi int // -1 when not stored
		idx    int
	}
	pends := map[int]*pend{}
	lastHi := map[int]int{}
	flush := func() {
		for v, p := range pends {
			if p.lo >= 0 && p.hi < 0 {
				if h, ok := lastHi[v]; ok {
					events = append(events, event{idx: p.idx, vec: v, target: h<<8 | p.lo})
				}
			}
			delete(pends, v)
		}
	}
	reset := func() { a, x, y = reg{}, reg{}, reg{} }
	store := func(i, addr int, r reg) {
		if !r.ok {
			return
		}
		switch addr {
		case 0xD012:
			d012 = append(d012, write{i, r.v})
			return
		case 0xD011:
			d011 = append(d011, write{i, r.v})
			return
		}
		base, hi := addr, false
		if _, ok := vectors[addr]; !ok {
			if _, ok := vectors[addr-1]; !ok {
				return
			}
			base, hi = addr-1, true
		}
		p := pends[base]
		if p == nil {
			p = &pend{lo: -1, hi: -1}
			pends[base] = p
		}
		if hi {
			p.hi = r.v
			lastHi[base] = r.v
		} else {
			p.lo = r.v
		}
		p.idx = i
		if p.lo >= 0 && p.hi >= 0 {
			events = append(events, event{idx: i, vec: base, target: p.hi<<8 | p.lo})
			delete(pends, base)
		}
	}
	for i := range insns {
		in := &insns[i]
		if labels[in.Addr] {
			flush()
			reset()
		}
		abs := in.Mode == m6502.Absolute
		switch in.Mn {
		case "LDA":
			a = reg{in.Arg & 0xFF, in.Mode == m6502.Immediate}
		case "LDX":
			x = reg{in.Arg & 0xFF, in.Mode == m6502.Immediate}
		case "LDY":
			y = reg{in.Arg & 0xFF, in.Mode == m6502.Immediate}
		case "TAX":
			x = a
		case "TAY":
			y = a
		case "TXA":
			a = x
		case "TYA":
			a = y
		case "INX":
			x.v = (x.v + 1) & 0xFF
		case "DEX":
			x.v = (x.v - 1) & 0xFF
		case "INY":
			y.v = (y.v + 1) & 0xFF
		case "DEY":
			y.v = (y.v - 1) & 0xFF
		case "STA":
			if abs {
				store(i, in.Arg, a)
			}
		case "STX":
			if abs {
				store(i, in.Arg, x)
			}
		case "STY":
			if abs {
				store(i, in.Arg, y)
			}
		case "CMP", "CPX", "CPY", "BIT", "NOP", "SEI", "CLI", "SEC", "CLC", "SED", "CLD", "CLV", "PHA", "PHP", "PLP", "INC", "DEC",
			"BEQ", "BNE", "BCC", "BCS", "BMI", "BPL", "BVC", "BVS", "BRA":
		case "ASL", "LSR", "ROL", "ROR":
			if in.Mode == m6502.Accumulator || in.Mode == m6502.Implied {
				a.ok = false
			}
		case "JSR", "JMP", "RTS", "RTI", "BRK":
			flush()
			reset()
		default:
			reset()
		}
	}
	flush()
	sort.SliceStable(events, func(i, j int) bool { return events[i].idx < events[j].idx })
	return events, d012, d011
}

// rasterFor finds the raster line the routine around instruction idx set:
// the $D012 store nearest to it in the same routine, and the high bit from
// the nearest $D011 store (in the routine, else the latest one before it).
func rasterFor(idx int, owner []int, d012, d011 []write) (line int, ok bool) {
	near := func(ws []write, same bool) (write, bool) {
		best, found := write{}, false
		for _, w := range ws {
			if same && owner[w.idx] != owner[idx] {
				continue
			}
			if !found || abs(w.idx-idx) < abs(best.idx-idx) {
				best, found = w, true
			}
		}
		return best, found
	}
	w, found := near(d012, true)
	if !found {
		return 0, false
	}
	line = w.val
	hw, hok := near(d011, true)
	if !hok {
		for _, c := range d011 {
			if c.idx <= idx {
				hw, hok = c, true
			}
		}
	}
	if hok && hw.val&0x80 != 0 {
		line |= 0x100
	}
	return line, true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// buildChains orders the handlers of every interrupt vector.
func (g *Graph) buildChains() {
	for _, vec := range []string{"IRQ", "NMI", "BRK"} {
		var es []int
		handler := map[int]bool{}
		for i := range g.Edges {
			if g.Edges[i].Kind == EdgeVector && g.Edges[i].Vector == vec {
				es = append(es, i)
				handler[g.Edges[i].To] = true
			}
		}
		if len(es) == 0 {
			continue
		}
		next := map[int][]int{} // installer -> its vector edges
		var roots []int
		seenRoot := map[int]bool{}
		for _, i := range es {
			e := &g.Edges[i]
			next[e.From] = append(next[e.From], i)
			if !handler[e.From] && !seenRoot[e.From] {
				seenRoot[e.From] = true
				roots = append(roots, e.From)
			}
		}
		ch := Chain{Vector: vec}
		seen := map[int]bool{}
		var visit func(from int)
		// An iterative walk would do, but a chain is one step per handler and
		// handlers are capped, so the depth stays small.
		visit = func(from int) {
			for _, i := range next[from] {
				e := &g.Edges[i]
				if seen[e.To] {
					ch.Loops = true
					continue
				}
				seen[e.To] = true
				ch.Steps = append(ch.Steps, Step{Node: e.To, From: from, Raster: e.Raster, HasRaster: e.HasRaster})
				if len(ch.Steps) < MaxRoutines {
					visit(e.To)
				}
			}
		}
		for _, r := range roots {
			visit(r)
		}
		if len(ch.Steps) == 0 { // a closed loop of handlers with no outside installer
			first := g.Edges[es[0]].To
			seen[first] = true
			e0 := &g.Edges[es[0]]
			ch.Steps = append(ch.Steps, Step{Node: first, From: e0.From, Raster: e0.Raster, HasRaster: e0.HasRaster})
			visit(first)
		}
		g.Chains = append(g.Chains, ch)
	}
}

// buildOrder fills Order and Rank: entry points first, then breadth first
// along the edges, then what is left by address.
func (g *Graph) buildOrder() {
	n := len(g.Nodes)
	g.Rank = make([]int, n)
	for i := range g.Rank {
		g.Rank[i] = -1
	}
	var queue []int
	push := func(id int) {
		if g.Rank[id] == -1 {
			g.Rank[id] = -2 // queued
			queue = append(queue, id)
		}
	}
	roots := func(f func(*Node) bool) {
		for i := range g.Nodes {
			if f(&g.Nodes[i]) {
				push(i)
			}
		}
	}
	if g.Entry >= 0 {
		push(g.Entry)
	}
	roots(func(n *Node) bool {
		return n.Roles&(RoleEntry|RoleIRQ|RoleNMI|RoleBRK) != 0 && n.Roles&RoleExternal == 0
	})
	roots(func(n *Node) bool { return len(g.In[n.ID]) == 0 })
	h := 0
	drain := func() {
		for ; h < len(queue); h++ {
			id := queue[h]
			g.Order = append(g.Order, id)
			g.Rank[id] = len(g.Order) - 1
			for _, e := range g.Out[id] {
				push(g.Edges[e].To)
			}
		}
	}
	drain()
	for id := range g.Nodes { // what is left: a cycle with no way in
		if g.Rank[id] == -1 {
			push(id)
			drain()
		}
	}
}

// Find returns the nodes whose name or file contains q, without case, in
// graph order.
func (g *Graph) Find(q string) []int {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	var out []int
	for _, id := range g.Order {
		n := &g.Nodes[id]
		if strings.Contains(strings.ToLower(n.Name), q) || strings.Contains(strings.ToLower(n.File), q) {
			out = append(out, id)
		}
	}
	return out
}

// SysTarget reads the BASIC stub "SYS nnnn" from the image of a program
// that loads at $0801 (img starts at the load address).
func SysTarget(img []byte) (int, bool) {
	if len(img) < 8 || img[4] != 0x9E {
		return 0, false
	}
	i := 5
	for i < len(img) && img[i] == ' ' {
		i++
	}
	n, digits := 0, 0
	for i < len(img) && img[i] >= '0' && img[i] <= '9' && digits < 6 {
		n = n*10 + int(img[i]-'0')
		digits++
		i++
	}
	if digits == 0 || n > 0xFFFF {
		return 0, false
	}
	return n, true
}

// MapFiles renames the files the routines and the edges name: f gives the new
// name of a file and whether it changed.
func (g *Graph) MapFiles(f func(string) (string, bool)) {
	if g == nil {
		return
	}
	for i := range g.Nodes {
		if n, ok := f(g.Nodes[i].File); ok {
			g.Nodes[i].File = n
		}
	}
	for i := range g.Edges {
		if n, ok := f(g.Edges[i].File); ok {
			g.Edges[i].File = n
		}
	}
}
