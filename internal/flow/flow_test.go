package flow

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

func asmGraph(t *testing.T, src string) *Graph {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: zpasm.MapSource{"main.asm": src}})
	if !r.OK() {
		t.Fatalf("assembly: %+v", r.Diagnostics)
	}
	return Build(FromZpasm(r, m6502.NMOS6502))
}

func node(t *testing.T, g *Graph, name string) *Node {
	t.Helper()
	for i := range g.Nodes {
		if g.Nodes[i].Name == name {
			return &g.Nodes[i]
		}
	}
	t.Fatalf("no node %q in %v", name, names(g))
	return nil
}

func names(g *Graph) []string {
	var o []string
	for _, n := range g.Nodes {
		o = append(o, n.Name)
	}
	return o
}

func edge(g *Graph, from, to string, k EdgeKind) *Edge {
	for i := range g.Edges {
		e := &g.Edges[i]
		if g.Nodes[e.From].Name == from && g.Nodes[e.To].Name == to && e.Kind == k {
			return e
		}
	}
	return nil
}

const callSrc = `*=$0801
!byte $0b,$08,$0a,$00,$9e
!text "2061"
!byte 0,0,0
start:
 jsr init
 jsr init
 jsr work
 jmp mainloop
init:
 lda #0
 rts
work:
 inx
 jmp helper
 rts
helper:
 iny
 rts
mainloop:
 jsr work
 jmp mainloop
`

func TestCallsJumpsAndEntry(t *testing.T) {
	g := asmGraph(t, callSrc)
	if g.Entry < 0 || g.Nodes[g.Entry].Name != "start" || g.Nodes[g.Entry].Roles&RoleEntry == 0 {
		t.Fatalf("entry %d in %v", g.Entry, names(g))
	}
	if e := edge(g, "start", "init", EdgeCall); e == nil || e.Count != 2 || e.Line == 0 {
		t.Errorf("start->init %+v", e)
	}
	if edge(g, "start", "work", EdgeCall) == nil || edge(g, "mainloop", "work", EdgeCall) == nil {
		t.Error("missing call edges")
	}
	if edge(g, "start", "mainloop", EdgeJump) == nil {
		t.Error("jmp to a block no code falls into is an edge")
	}
	if edge(g, "work", "helper", EdgeJump) == nil {
		t.Error("tail call is a dashed edge")
	}
	if edge(g, "mainloop", "mainloop", EdgeJump) != nil {
		t.Error("jmp inside the routine is not an edge")
	}
	if n := node(t, g, "init"); n.Bytes != 3 || n.Cycles != 8 || n.File != "main.asm" || n.Line == 0 {
		t.Errorf("init %+v", n)
	}
}

const irqSrc = `*=$0801
!byte $0b,$08,$0a,$00,$9e
!text "2061"
!byte 0,0,0
start:
 sei
 lda #<irq1
 sta $0314
 lda #>irq1
 sta $0315
 lda #50
 sta $d012
 lda #$1b
 sta $d011
 cli
 rts
irq1:
 lda #<irq2
 sta $0314
 lda #>irq2
 sta $0315
 lda #$f8
 sta $d012
 jmp $ea81
irq2:
 lda #<irq3
 ldx #>irq3
 sta $fffe
 stx $ffff
 lda #$80
 sta $d011
 lda #$10
 sta $d012
 jmp $ea81
irq3:
 lda #<irq1
 sta $0314
 lda #50
 sta $d012
 jmp $ea31
`

func TestIRQChain(t *testing.T) {
	g := asmGraph(t, irqSrc)
	for _, c := range [][2]string{{"start", "irq1"}, {"irq1", "irq2"}, {"irq2", "irq3"}, {"irq3", "irq1"}} {
		if edge(g, c[0], c[1], EdgeVector) == nil {
			t.Errorf("no vector edge %v in %v", c, g.Edges)
		}
	}
	if e := edge(g, "start", "irq1", EdgeVector); e.Vector != "IRQ" || !e.HasRaster || e.Raster != 50 {
		t.Errorf("start->irq1 %+v", e)
	}
	if e := edge(g, "irq1", "irq2", EdgeVector); e.Raster != 0xF8 {
		t.Errorf("irq1->irq2 line %d", e.Raster)
	}
	// $FFFE with the high bit of $D011 set in the same routine: line 256+16.
	if e := edge(g, "irq2", "irq3", EdgeVector); e.Raster != 0x110 {
		t.Errorf("irq2->irq3 line %d", e.Raster)
	}
	// A store of the low byte alone takes the high byte from an earlier store,
	// and with no $D011 store in the routine the latest earlier one counts
	// (irq2 left bit 7 set): line 256+50.
	if e := edge(g, "irq3", "irq1", EdgeVector); e == nil || e.Raster != 306 {
		t.Errorf("lo only store: %+v", e)
	}
	if n := node(t, g, "irq1"); n.Roles&RoleIRQ == 0 || !n.HasRaster || n.Raster != 50 {
		t.Errorf("irq1 %+v", n)
	}
	if len(g.Chains) != 1 {
		t.Fatalf("chains %+v", g.Chains)
	}
	c := g.Chains[0]
	var order []string
	for _, s := range c.Steps {
		order = append(order, g.Nodes[s.Node].Name)
	}
	if strings.Join(order, ",") != "irq1,irq2,irq3" || !c.Loops || c.Vector != "IRQ" {
		t.Errorf("chain %v loops=%v", order, c.Loops)
	}
}

func TestNMIAndExternalHandler(t *testing.T) {
	g := asmGraph(t, `*=$c000
start:
 lda #<nmi
 sta $0318
 lda #>nmi
 sta $0319
 lda #<$ea31
 sta $0314
 lda #>$ea31
 sta $0315
 rts
nmi:
 rti
`)
	if e := edge(g, "start", "nmi", EdgeVector); e == nil || e.Vector != "NMI" {
		t.Fatalf("nmi %v", g.Edges)
	}
	ext := node(t, g, "$EA31")
	if ext.Roles&RoleExternal == 0 || edge(g, "start", "$EA31", EdgeVector) == nil {
		t.Errorf("external %+v", ext)
	}
}

func TestSysTarget(t *testing.T) {
	if n, ok := SysTarget([]byte{0x0b, 8, 0x0a, 0, 0x9e, '2', '0', '6', '4', 0, 0, 0}); !ok || n != 2064 {
		t.Errorf("%d %v", n, ok)
	}
	if _, ok := SysTarget([]byte{1, 2, 3}); ok {
		t.Error("short")
	}
}

func TestOverlay(t *testing.T) {
	g := asmGraph(t, irqSrc)
	n := g.Overlay([]Measure{{Name: "x", Addr: node(t, g, "irq2").Addr, First: 248, Last: 250, Cycles: 90}, {Name: "none", Addr: 1}})
	if n != 1 || node(t, g, "irq2").Meas == nil || node(t, g, "irq2").Meas.Last != 250 || node(t, g, "irq1").Meas != nil {
		t.Errorf("overlay %d", n)
	}
	if g.Overlay(nil) != 0 || node(t, g, "irq2").Meas != nil {
		t.Error("overlay not cleared")
	}
}

func bigSource(n int) string {
	var b strings.Builder
	b.WriteString("*=$1000\nstart:\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, " jsr r%d\n", i)
	}
	b.WriteString(" rts\n")
	for i := 0; i < n; i++ {
		if i+1 < n {
			fmt.Fprintf(&b, "r%d:\n jsr r%d\n rts\n", i, i+1)
		} else {
			fmt.Fprintf(&b, "r%d:\n jsr start\n rts\n", i)
		}
	}
	return b.String()
}

func TestLayoutDeterministicAndCapped(t *testing.T) {
	g := asmGraph(t, bigSource(300))
	if len(g.Nodes) != 301 {
		t.Fatalf("nodes %d", len(g.Nodes))
	}
	a, b := g.Layout(DefaultLimit), g.Layout(DefaultLimit)
	if fmt.Sprint(a.Nodes, a.Layer, a.Row) != fmt.Sprint(b.Nodes, b.Layer, b.Row) {
		t.Error("layout differs between runs")
	}
	if a.Hidden != 0 || len(a.Nodes) != 301 {
		t.Errorf("hidden %d shown %d", a.Hidden, len(a.Nodes))
	}
	l := g.Layout(50)
	if l.Hidden != 251 || len(l.Nodes) != 50 || len(l.Edges) == 0 {
		t.Errorf("capped: hidden %d shown %d edges %d", l.Hidden, len(l.Nodes), len(l.Edges))
	}
	for _, ei := range l.Edges {
		e := g.Edges[ei]
		if !l.Shown(e.From) || !l.Shown(e.To) {
			t.Fatal("edge to a hidden node")
		}
	}
	// Entries are on the left; a cycle edge is marked back.
	if l.Layer[g.Entry] != 0 {
		t.Errorf("entry layer %d", l.Layer[g.Entry])
	}
	if got := g.LimitFor(g.Order[120], 50, 50); got != 150 {
		t.Errorf("LimitFor %d", got)
	}
	full := g.Layout(0)
	back := 0
	for ei := range full.Back {
		_ = ei
		back++
	}
	if back == 0 {
		t.Error("the call back to start is a back edge")
	}
	for i, e := range g.Edges {
		if !full.Back[i] && full.Layer[e.To] <= full.Layer[e.From] {
			t.Errorf("edge %d goes left without being back", i)
		}
	}
}

func TestFind(t *testing.T) {
	g := asmGraph(t, callSrc)
	if got := g.Find("INIT"); len(got) != 1 || g.Nodes[got[0]].Name != "init" {
		t.Errorf("%v", got)
	}
	if g.Find("") != nil || g.Find("zzz") != nil {
		t.Error("find")
	}
}

func TestLimitsOnGarbage(t *testing.T) {
	g := Build(Input{Start: -1})
	if len(g.Nodes) != 0 || g.Layout(0).Layers != 0 {
		t.Error("empty")
	}
}

// An external assembler's build: the program file and an address map.
func TestFromBuild(t *testing.T) {
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: zpasm.MapSource{"main.asm": callSrc}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: t.TempDir()})
	for _, it := range r.Items {
		b.AddLine(debuginfo.Line{File: it.File, Line: it.Line, Start: uint32(it.Addr), End: uint32(it.Addr + len(it.Bytes)), Data: it.Kind != zpasm.ItemInstr, Prio: 1})
	}
	for _, l := range r.Labels {
		if l.Addr {
			b.AddSymbol(debuginfo.Symbol{Name: l.Name, Addr: uint16(l.Value)})
		}
	}
	g := Build(FromBuild(b.Info(), r.PRG(), m6502.NMOS6502))
	if g.Source != SourceBuild || g.Entry < 0 || g.Nodes[g.Entry].Name != "start" {
		t.Fatalf("source %v entry %d %v", g.Source, g.Entry, names(g))
	}
	if edge(g, "start", "init", EdgeCall) == nil || edge(g, "work", "helper", EdgeJump) == nil {
		t.Errorf("edges %v", g.Edges)
	}
	if got := Build(FromBuild(nil, nil, m6502.NMOS6502)); len(got.Nodes) != 0 {
		t.Error("nil info")
	}
}

// A chain of nearly MaxRoutines routines lays out in linear time: the
// "Show more" step runs the layout on the UI thread (A13-S7).
func TestLayoutOfLongChainIsFast(t *testing.T) {
	g := asmGraph(t, bigSource(3900))
	if len(g.Nodes) < 3000 {
		t.Fatalf("nodes %d", len(g.Nodes))
	}
	start := time.Now()
	l := g.Layout(0)
	d := time.Since(start)
	if l.Layers < 3000 {
		t.Fatalf("layers %d", l.Layers)
	}
	// The quadratic version took seconds here; linear is a few milliseconds.
	if d > 200*time.Millisecond {
		t.Errorf("layout of %d routines took %v", len(g.Nodes), d)
	}
}
