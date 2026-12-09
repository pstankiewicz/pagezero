package vicline

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeMon is a fake monitor: a program of timed VIC stores, a memory and a
// script of what the CPU registers hold at each store.
type fakeMon struct {
	mem     [0x10000]byte
	events  []fakeEvent
	next    int
	begun   bool
	ended   bool
	failAt  int // Next fails with this error at that index (when failErr is set)
	failErr error
	block   bool // Next waits for the context
	reads   int
	noRead  bool
}

type fakeEvent struct {
	line, cycle int
	pc          uint16
	addr        uint16
	op          byte // opcode at pc
	a, x, y     uint8
	port1       uint8
	noAccess    bool
	set         func(m *fakeMon) // the memory after the store
}

func (f *fakeMon) Begin(context.Context) error { f.begun = true; return nil }
func (f *fakeMon) End()                        { f.ended = true }
func (f *fakeMon) FrameStart(context.Context) error {
	f.next = 0
	return nil
}

func (f *fakeMon) Read(_ context.Context, addr uint16, n int) ([]byte, error) {
	f.reads++
	if f.noRead {
		return nil, errors.New("read failed")
	}
	return append([]byte(nil), f.mem[addr:int(addr)+n]...), nil
}

func (f *fakeMon) Next(ctx context.Context) (Hit, error) {
	if f.block {
		<-ctx.Done()
		return Hit{}, ctx.Err()
	}
	if f.failErr != nil && f.next == f.failAt {
		return Hit{}, f.failErr
	}
	if f.next >= len(f.events) {
		return Hit{Kind: HitFrame, Line: 0, Cycle: 3}, nil
	}
	e := f.events[f.next]
	f.next++
	f.mem[e.pc] = e.op
	if e.set != nil {
		e.set(f)
	}
	p1 := e.port1
	if p1 == 0 {
		p1 = 0x37
	}
	return Hit{Kind: HitWrite, Line: e.line, Cycle: e.cycle, PC: e.pc, Addr: e.addr, HasAccess: !e.noAccess, A: e.a, X: e.x, Y: e.y, Port1: p1}, nil
}

func store(addr uint16, v byte) func(*fakeMon) {
	return func(m *fakeMon) { m.mem[addr] = v }
}

var pal = Timing{Lines: 312, CyclesPerLine: 63}

// rasterBars is the synthetic program: the frame starts with the screen on,
// an IRQ is set for line 100; at line 100 the border goes red, at 150 back to
// light blue; at 200 the screen is switched to a 25 line mode with a new Y
// scroll, a sprite is enabled and moved.
func rasterBars() *fakeMon {
	m := &fakeMon{}
	m.mem[0xD011] = 0x1B | 0x80 // bit 7 is the beam: not a setting
	m.mem[0xD016] = 0xC8
	m.mem[0xD018] = 0x14
	m.mem[0xD020] = 0x0E
	m.mem[0xD021] = 0x06
	m.events = []fakeEvent{
		{line: 3, cycle: 20, pc: 0x0810, addr: 0xD012, op: 0x8D, a: 100, set: store(0xD012, 100)},
		{line: 100, cycle: 24, pc: 0x0820, addr: 0xD020, op: 0x8D, a: 2, set: store(0xD020, 2)},
		{line: 150, cycle: 30, pc: 0x0830, addr: 0xD020, op: 0x8E, x: 0x0E, set: store(0xD020, 0x0E)},
		{line: 200, cycle: 10, pc: 0x0840, addr: 0xD011, op: 0x8D, a: 0x1C, set: store(0xD011, 0x1C)},
		{line: 200, cycle: 18, pc: 0x0845, addr: 0xD015, op: 0x8D, a: 0x01, set: store(0xD015, 1)},
		{line: 201, cycle: 12, pc: 0x0850, addr: 0xD001, op: 0x8C, y: 120, set: store(0xD001, 120)},
	}
	return m
}

func TestRasterBarsGolden(t *testing.T) {
	m := rasterBars()
	c, err := Run(context.Background(), m, Options{Timing: pal})
	if err != nil {
		t.Fatal(err)
	}
	if !m.begun || !m.ended {
		t.Fatalf("Begin/End: %v %v", m.begun, m.ended)
	}
	if c.Truncated {
		t.Fatal("truncated")
	}
	if len(c.Writes) != 6 || len(c.Rows) != 312 {
		t.Fatalf("writes %d rows %d", len(c.Writes), len(c.Rows))
	}
	if c.Initial[RegCtrl1] != 0x1B {
		t.Errorf("initial D011 %02X: bit 7 must be dropped", c.Initial[RegCtrl1])
	}
	border := func(l int) byte { return c.Rows[l].Regs[RegBorder] }
	for _, tc := range []struct {
		line int
		want byte
	}{{0, 0x0E}, {99, 0x0E}, {100, 2}, {149, 2}, {150, 0x0E}, {311, 0x0E}} {
		if got := border(tc.line); got != tc.want {
			t.Errorf("border at %d = %02X, want %02X", tc.line, got, tc.want)
		}
	}
	w := c.Rows[100].Writes
	if len(w) != 1 || w[0].Reg != RegBorder || w[0].Value != 2 || w[0].PC != 0x0820 || w[0].Cycle != 24 {
		t.Errorf("line 100 writes: %+v", w)
	}
	if w := c.Rows[150].Writes; len(w) != 1 || w[0].Value != 0x0E || w[0].PC != 0x0830 {
		t.Errorf("STX at 150: %+v", w)
	}
	// IRQ at line 100 only (D012 written once; bit 8 of D011 clear).
	if got := c.IRQLines(); len(got) != 1 || got[0] != 100 {
		t.Errorf("IRQ lines %v", got)
	}
	// Bad lines: screen on, yscroll 3: lines 51, 59, ... until line 200,
	// where yscroll becomes 4 (0x1C&7 = 4): from then 204, 212, ...
	if !c.Rows[0x33].Bad || c.Rows[0x34].Bad || !c.Rows[0x3B].Bad {
		t.Error("bad lines near the top")
	}
	if !c.Rows[195].Bad || c.Rows[203].Bad || !c.Rows[204].Bad {
		t.Errorf("bad lines after the Y scroll change: 195=%v 203=%v 204=%v", c.Rows[195].Bad, c.Rows[203].Bad, c.Rows[204].Bad)
	}
	if c.Rows[0xF8].Bad || c.Rows[0x2F].Bad {
		t.Error("bad line outside $30-$F7")
	}
	// Sprite 0 appears on line 200, moves to Y=120 on 201.
	if sp := c.Rows[199].Sprites(199); len(sp) != 0 {
		t.Errorf("sprites at 199: %+v", sp)
	}
	sp := c.Rows[201].Sprites(201)
	if len(sp) != 1 || sp[0].N != 0 || sp[0].Y != 120 || sp[0].OnLine {
		t.Errorf("sprite at 201: %+v", sp)
	}
	if sp := c.Rows[201].Sprites(130); len(sp) != 1 || !sp[0].OnLine {
		t.Errorf("sprite covers 130: %+v", sp)
	}
}

func TestTextGolden(t *testing.T) {
	m := rasterBars()
	c, err := Run(context.Background(), m, Options{Timing: pal})
	if err != nil {
		t.Fatal(err)
	}
	c.Rows[100].Writes[0].Label = "bar_top"
	c.Rows[100].Writes[0].File, c.Rows[100].Writes[0].SrcLine, c.Rows[100].Writes[0].HasSrc = "main.asm", 42, true
	got := c.Text(true)
	want := `VIC-II frame: 312 lines, 63 cycles per line, 6 register writes
line D11 D16 D18 D20 D21 D15 D17 info
3    1B  C8  14  0E  06  00  00  [c20 $D012=$64 pc=$0810]
100  1B  C8  14  02  06  00  00  irq [c24 $D020=$02 pc=$0820 bar_top main.asm:42]
150  1B  C8  14  0E  06  00  00  [c30 $D020=$0E pc=$0830]
200  1C  C8  14  0E  06  01  00  [c10 $D011=$1C pc=$0840] [c18 $D015=$01 pc=$0845]
201  1C  C8  14  0E  06  01  00  [c12 $D001=$78 pc=$0850]
`
	if got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
	all := c.Text(false)
	if n := strings.Count(all, "\n"); n != 312+2 {
		t.Errorf("full text has %d lines", n)
	}
}

func TestMaxEvents(t *testing.T) {
	m := &fakeMon{}
	for i := 0; i < 500; i++ {
		m.events = append(m.events, fakeEvent{line: 50 + i/5, cycle: 10 + i%5, pc: 0x0900, addr: 0xD020, op: 0x8D, a: byte(i), set: store(0xD020, byte(i))})
	}
	c, err := Run(context.Background(), m, Options{Timing: pal, MaxEvents: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Truncated || len(c.Writes) != 100 {
		t.Fatalf("truncated=%v writes=%d", c.Truncated, len(c.Writes))
	}
	if m.next != 100 {
		t.Errorf("the capture asked for %d stops, want 100", m.next)
	}
	// The hard limit applies to a larger request.
	c, err = Run(context.Background(), m, Options{Timing: pal, MaxEvents: 1 << 30})
	if err != nil || len(c.Writes) != 500 {
		t.Fatalf("hard max: %v %v", err, c)
	}
}

func TestFrameWrap(t *testing.T) {
	m := &fakeMon{}
	m.events = []fakeEvent{
		{line: 100, cycle: 10, pc: 0x0900, addr: 0xD020, op: 0x8D, a: 1},
		{line: 20, cycle: 10, pc: 0x0900, addr: 0xD020, op: 0x8D, a: 2}, // next frame
	}
	c, err := Run(context.Background(), m, Options{Timing: pal})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Writes) != 1 || c.Truncated {
		t.Fatalf("writes %d truncated %v", len(c.Writes), c.Truncated)
	}
}

func TestTimeoutKeepsWhatThereIs(t *testing.T) {
	m := rasterBars()
	m.failAt, m.failErr = 2, context.DeadlineExceeded
	// A blocking Next after two events: wrap the fake.
	b := &blockAfter{fakeMon: m, n: 2}
	c, err := Run(context.Background(), b, Options{Timing: pal, Timeout: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Truncated || len(c.Writes) != 2 {
		t.Fatalf("truncated=%v writes=%d", c.Truncated, len(c.Writes))
	}
	if !m.ended {
		t.Error("End not called")
	}
}

type blockAfter struct {
	*fakeMon
	n, i int
}

func (b *blockAfter) Next(ctx context.Context) (Hit, error) {
	if b.i >= b.n {
		<-ctx.Done()
		return Hit{}, ctx.Err()
	}
	b.i++
	m := b.fakeMon
	m.failErr = nil
	return m.Next(ctx)
}

func TestCallerCancelIsAnError(t *testing.T) {
	m := rasterBars()
	m.block = true
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	if _, err := Run(ctx, m, Options{Timing: pal}); err == nil {
		t.Fatal("no error")
	}
	if !m.ended {
		t.Error("End not called")
	}
}

func TestMonitorErrors(t *testing.T) {
	m := rasterBars()
	m.failAt, m.failErr = 1, errors.New("boom")
	if _, err := Run(context.Background(), m, Options{Timing: pal}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err %v", err)
	}
	m = rasterBars()
	m.noRead = true
	if _, err := Run(context.Background(), m, Options{Timing: pal}); err == nil {
		t.Fatal("read error not reported")
	}
	if _, err := Run(context.Background(), rasterBars(), Options{Timing: Timing{}}); err == nil {
		t.Fatal("bad geometry accepted")
	}
}

func TestIOHiddenAndMirrors(t *testing.T) {
	m := &fakeMon{}
	m.mem[0xD020] = 0x0E
	m.events = []fakeEvent{
		{line: 60, cycle: 10, pc: 0x0900, addr: 0xD020, op: 0x8D, a: 5, port1: 0x34}, // RAM under I/O
		{line: 61, cycle: 10, pc: 0x0900, addr: 0xD060, op: 0x8D, a: 7},              // mirror of $D020
		{line: 62, cycle: 10, pc: 0x0900, addr: 0xD02F, op: 0x8D, a: 7},              // unused
		{line: 63, cycle: 10, pc: 0x0900, addr: 0xD100, op: 0x8D, a: 9},              // mirror of $D000
	}
	c, err := Run(context.Background(), m, Options{Timing: pal})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Writes) != 2 || c.Writes[0].Reg != RegBorder || c.Writes[0].Value != 7 || c.Writes[1].Reg != 0 {
		t.Fatalf("writes %+v", c.Writes)
	}
}

func TestReadModifyWriteAndNoAccess(t *testing.T) {
	m := &fakeMon{}
	m.mem[0xD020] = 0x01
	m.mem[0xD021] = 0x00
	m.events = []fakeEvent{
		// INC $D020: the value is read back.
		{line: 70, cycle: 10, pc: 0x0900, addr: 0xD020, op: 0xEE, set: store(0xD020, 0x02)},
		// A store whose address was not found: the registers are compared.
		{line: 71, cycle: 10, pc: 0x0910, noAccess: true, op: 0x91, set: store(0xD021, 0x05)},
		// INC $D012 keeps the compare value.
		{line: 72, cycle: 10, pc: 0x0920, addr: 0xD012, op: 0xEE},
	}
	c, err := Run(context.Background(), m, Options{Timing: pal})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Writes) != 3 {
		t.Fatalf("writes %+v", c.Writes)
	}
	if c.Writes[0].Value != 2 || c.Writes[1].Reg != RegBg0 || c.Writes[1].Value != 5 {
		t.Errorf("writes %+v", c.Writes)
	}
}

func TestStoreValue(t *testing.T) {
	for _, tc := range []struct {
		op   byte
		want byte
		ok   bool
	}{{0x8D, 1, true}, {0x9D, 1, true}, {0x8E, 2, true}, {0x8C, 3, true}, {0x8F, 2 & 1, true}, {0xEE, 0, false}, {0xA9, 0, false}} {
		v, ok := StoreValue(tc.op, 1, 2, 3)
		if v != tc.want || ok != tc.ok {
			t.Errorf("op %02X: %d %v", tc.op, v, ok)
		}
	}
}

func TestIRQHighBit(t *testing.T) {
	c := &Capture{Timing: pal}
	c.Writes = []Write{
		{Line: 5, Cycle: 10, Reg: RegCtrl1, Value: 0x9B},
		{Line: 6, Cycle: 10, Reg: RegRaster, Value: 0x10}, // line 272
	}
	Build(c)
	if got := c.IRQLines(); len(got) != 2 || got[0] != 0x100 || got[1] != 0x110 {
		t.Errorf("IRQ lines %v", got)
	}
}
