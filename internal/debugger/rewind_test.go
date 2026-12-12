package debugger

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// simCPU is a tiny deterministic machine for the rewind algorithms: a
// loop that calls a subroutine and reads an input port. The input is not in
// a snapshot (it comes from outside), so changing it makes a replay diverge.
//
//	$10 INX        2 cycles
//	$11 JSR $20    6
//	$12 LDA input  4
//	$13 JMP $10    3
//	$20 INY        2
//	$21 RTS        6
type simCPU struct {
	S       simState
	input   uint8
	hist    []rwHist
	histCap int
	bps     map[uint16]bool
	on      bool
	// short makes the first advance after an undump run one instruction
	// fewer, as VICE now and then does.
	short, restored bool
	stops           int // advances a checkpoint stopped
}

type simState struct {
	PC          uint16
	A, X, Y, SP uint8
	Clk         uint64
	Stack       []uint16
}

func newSim(histCap int) *simCPU {
	return &simCPU{S: simState{PC: 0x10, SP: 0xF0, Clk: 1000}, histCap: histCap, bps: map[uint16]bool{}}
}

var simOps = map[uint16]struct {
	op     byte
	cycles uint64
}{0x10: {0xE8, 2}, 0x11: {0x20, 6}, 0x12: {0xAD, 4}, 0x13: {0x4C, 3}, 0x20: {0xC8, 2}, 0x21: {0x60, 6}}

func (m *simCPU) step() {
	s := &m.S
	o := simOps[s.PC]
	m.hist = append(m.hist, rwHist{PC: s.PC, A: s.A, X: s.X, Y: s.Y, SP: s.SP, P: 0x20, Clock: s.Clk, Op: o.op})
	if len(m.hist) > m.histCap {
		m.hist = m.hist[len(m.hist)-m.histCap:]
	}
	switch s.PC {
	case 0x10:
		s.X++
		s.PC = 0x11
	case 0x11:
		s.Stack = append(s.Stack, 0x12)
		s.SP -= 2
		s.PC = 0x20
	case 0x12:
		s.A = m.input
		s.PC = 0x13
	case 0x13:
		s.PC = 0x10
	case 0x20:
		s.Y++
		s.PC = 0x21
	case 0x21:
		s.PC = s.Stack[len(s.Stack)-1]
		s.Stack = s.Stack[:len(s.Stack)-1]
		s.SP += 2
	}
	s.Clk += o.cycles
}

func (m *simCPU) dump(_ context.Context, path string) error {
	b, _ := json.Marshal(m.S)
	return os.WriteFile(path, b, 0o600)
}

func (m *simCPU) undump(_ context.Context, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var s simState
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	m.S = s
	m.restored = true
	return nil
}

func (m *simCPU) advance(_ context.Context, n int) (bool, error) {
	if m.short && m.restored {
		n--
	}
	m.restored = false
	for i := 0; i < n; i++ {
		if i > 0 && m.on && m.bps[m.S.PC] {
			m.stops++
			return true, nil
		}
		m.step()
	}
	return false, nil
}

func (m *simCPU) history(_ context.Context, n int) ([]rwHist, error) {
	if n > len(m.hist) {
		n = len(m.hist)
	}
	return append([]rwHist(nil), m.hist[len(m.hist)-n:]...), nil
}

func (m *simCPU) registers(context.Context) (Registers, error) {
	s := m.S
	return Registers{PC: s.PC, A: s.A, X: s.X, Y: s.Y, SP: s.SP, P: 0x20}, nil
}

func (m *simCPU) search(_ context.Context, on bool) error { m.on = on; return nil }

type simEnv struct {
	t  *testing.T
	m  *simCPU
	rw *rwState
	p  *player
}

func newSimEnv(t *testing.T, histCap int) *simEnv {
	m := newSim(histCap)
	rw := newRWState(RewindOptions{Enabled: true, Dir: t.TempDir()})
	t.Cleanup(func() { rw.tl.close() })
	return &simEnv{t: t, m: m, rw: rw, p: &player{m: m, rw: rw, histCap: histCap}}
}

// record makes the machine's position a recorded stop, like rwRecord.
func (e *simEnv) record(kind RewindKind) {
	e.t.Helper()
	ctx := context.Background()
	k, ok, err := e.p.lastK(ctx)
	if err != nil || !ok {
		e.t.Fatalf("no K: %v", err)
	}
	e.rw.mu.Lock()
	e.rw.curK, e.rw.cur = k, true
	if e.rw.tl.at(k) != nil {
		e.rw.mu.Unlock()
		return
	}
	id, path, err := e.rw.tl.newPath()
	e.rw.mu.Unlock()
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.m.dump(ctx, path); err != nil {
		e.t.Fatal(err)
	}
	regs, _ := e.m.registers(ctx)
	e.rw.mu.Lock()
	e.rw.tl.add(&RewindEntry{ID: id, K: k, Kind: kind, PC: regs.PC, Registers: regs, Size: 100, path: path}, k)
	e.rw.mu.Unlock()
}

func (e *simEnv) regs() Registers {
	r, _ := e.m.registers(context.Background())
	return r
}

// trace runs a fresh machine and returns the registers before each of n
// instructions.
func trace(n int) []Registers {
	m := newSim(8)
	out := make([]Registers, n+1)
	for i := 0; i <= n; i++ {
		out[i], _ = m.registers(context.Background())
		if i < n {
			m.step()
		}
	}
	return out
}

func TestRewindStepBackReplays(t *testing.T) {
	for _, histCap := range []int{4096, 16} { // 16: the history is too short, the scan counts
		e := newSimEnv(t, histCap)
		ctx := context.Background()
		e.m.step() // something in the history
		e.record(RewindStop)
		const n = 300
		e.m.advance(ctx, n)
		e.record(RewindStop)
		want := trace(n + 1)
		for i := 0; i < 40; i++ {
			if err := e.p.stepBack(ctx); err != nil {
				t.Fatalf("cap %d, step %d: %v", histCap, i, err)
			}
			if got, w := e.regs(), want[n-i]; !sameRegs(got, w) {
				t.Fatalf("cap %d, back %d: %+v, want %+v", histCap, i+1, got, w)
			}
		}
	}
}

// VICE's first Advance after an undump sometimes runs one instruction
// fewer than asked: the replay makes up the difference and lands exactly.
func TestRewindStepBackShortAdvance(t *testing.T) {
	for _, histCap := range []int{4096, 16} {
		e := newSimEnv(t, histCap)
		e.m.short = true
		ctx := context.Background()
		e.m.step()
		e.record(RewindStop)
		const n = 300
		e.m.advance(ctx, n)
		e.record(RewindStop)
		want := trace(n + 1)
		for i := 0; i < 40; i++ {
			if err := e.p.stepBack(ctx); err != nil {
				t.Fatalf("cap %d, step %d: %v", histCap, i, err)
			}
			if got, w := e.regs(), want[n-i]; !sameRegs(got, w) {
				t.Fatalf("cap %d, back %d: %+v, want %+v", histCap, i+1, got, w)
			}
		}
	}
}

// The same with a stop recorded at every step: each Step Back replays a
// single instruction from the point before, where the short Advance(1)
// runs nothing at all.
func TestRewindStepBackShortSingle(t *testing.T) {
	e := newSimEnv(t, 4096)
	e.m.short = true
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	const n = 12
	for i := 0; i < n; i++ {
		e.m.advance(ctx, 1)
		e.record(RewindStop)
	}
	want := trace(n + 1)
	for i := 0; i < n; i++ {
		if err := e.p.stepBack(ctx); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if got, w := e.regs(), want[n-i]; !sameRegs(got, w) {
			t.Fatalf("back %d: %+v, want %+v", i+1, got, w)
		}
	}
}

func TestRewindStepBackToStart(t *testing.T) {
	e := newSimEnv(t, 4096)
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	e.m.advance(ctx, 3)
	e.record(RewindStop)
	for i := 0; i < 3; i++ {
		if err := e.p.stepBack(ctx); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if err := e.p.stepBack(ctx); !errors.Is(err, ErrRewindNoEarlier) {
		t.Fatalf("before the first point: %v", err)
	}
}

func TestRewindStepBackOver(t *testing.T) {
	e := newSimEnv(t, 4096)
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	// Run to the instruction after the RTS ($12).
	for e.m.S.PC != 0x12 || e.m.S.X < 3 {
		e.m.step()
	}
	e.record(RewindStop)
	r := e.regs()
	if err := e.p.stepBackOver(ctx, r.SP, r.PC); err != nil {
		t.Fatal(err)
	}
	if got := e.regs(); got.PC != 0x11 || got.SP != r.SP || got.Y != r.Y-1 {
		t.Fatalf("at %+v, want the JSR at $11", got)
	}
	// Not after a return: one instruction.
	if err := e.p.stepBackOver(ctx, e.regs().SP, e.regs().PC); err != nil {
		t.Fatal(err)
	}
	if got := e.regs(); got.PC != 0x10 {
		t.Fatalf("at %+v, want $10", got)
	}
}

func TestRewindRunBack(t *testing.T) {
	e := newSimEnv(t, 4096)
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	e.m.advance(ctx, 100)
	e.record(RewindPeriodic)
	e.m.advance(ctx, 57)
	e.record(RewindStop)
	// The last time the CPU was about to run $20 (INY), from a trace.
	m := newSim(8)
	m.step()
	var last Registers
	for i := 0; i < 157; i++ {
		if m.S.PC == 0x20 {
			last, _ = m.registers(ctx)
		}
		m.step()
	}
	e.m.bps[0x20] = true
	if err := e.p.runBack(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.regs(); !sameRegs(got, last) {
		t.Fatalf("at %+v, want %+v", got, last)
	}
	// Nothing to find.
	e.m.bps = map[uint16]bool{0x99: true}
	if err := e.p.runBack(ctx); !errors.Is(err, ErrRewindNotFound) {
		t.Fatalf("no hit: %v", err)
	}
}

// lastBefore runs a fresh machine n instructions (after the first step)
// and returns the registers the last time it was about to run pc (and
// sp, when set).
func lastBefore(n int, pc uint16, sp int) (Registers, bool) {
	m := newSim(8)
	m.step()
	var last Registers
	found := false
	for i := 0; i < n; i++ {
		if m.S.PC == pc && (sp < 0 || int(m.S.SP) == sp) {
			last, _ = m.registers(context.Background())
			found = true
		}
		m.step()
	}
	return last, found
}

// The scanning Run Back: the hits are read from the history of a replay
// that never stops at a checkpoint, with every history size it uses, with
// the short first Advance after an undump, over several intervals.
func TestRewindRunBackScan(t *testing.T) {
	for _, histCap := range []int{minScanHistory, 100, 4096} {
		for _, short := range []bool{false, true} {
			e := newSimEnv(t, histCap)
			e.m.short = short
			ctx := context.Background()
			e.m.step()
			e.record(RewindStop)
			e.m.advance(ctx, 400)
			e.record(RewindPeriodic)
			e.m.advance(ctx, 300)
			e.record(RewindPeriodic)
			e.m.advance(ctx, 57)
			e.record(RewindStop)
			want, _ := lastBefore(757, 0x20, -1)
			e.p.match = func(h rwHist) bool { return h.PC == 0x20 }
			if err := e.p.runBack(ctx); err != nil {
				t.Fatalf("cap %d short %v: %v", histCap, short, err)
			}
			if got := e.regs(); !sameRegs(got, want) {
				t.Fatalf("cap %d short %v: at %+v, want %+v", histCap, short, got, want)
			}
			// Again from there: the hit before (Y one less).
			if err := e.p.runBack(ctx); err != nil {
				t.Fatalf("cap %d short %v, second: %v", histCap, short, err)
			}
			if got := e.regs(); got.PC != 0x20 || got.Y != want.Y-1 {
				t.Fatalf("cap %d short %v, second: at %+v, want Y %d", histCap, short, got, want.Y-1)
			}
			if e.m.stops != 0 {
				t.Fatalf("cap %d short %v: %d checkpoint stops", histCap, short, e.m.stops)
			}
			// Nothing to find.
			e.p.match = func(h rwHist) bool { return h.PC == 0x99 }
			if err := e.p.runBack(ctx); !errors.Is(err, ErrRewindNotFound) {
				t.Fatalf("cap %d short %v, no hit: %v", histCap, short, err)
			}
		}
	}
}

// The hit only the newest interval has, right at its start, and a hit
// before the first recorded point is not found.
func TestRewindRunBackScanEdges(t *testing.T) {
	e := newSimEnv(t, 4096)
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	e.m.advance(ctx, 30)
	e.record(RewindStop)
	at, _ := e.m.registers(ctx)
	e.m.advance(ctx, 1)
	e.record(RewindStop)
	// The CPU was about to run the instruction at the second point.
	e.p.match = func(h rwHist) bool { return h.PC == at.PC && h.X == at.X && h.Y == at.Y }
	if err := e.p.runBack(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.regs(); !sameRegs(got, at) {
		t.Fatalf("at %+v, want %+v", got, at)
	}
	// The first instruction ran before anything was recorded.
	e.p.match = func(h rwHist) bool { return h.Clock == 1000 }
	if err := e.p.runBack(ctx); !errors.Is(err, ErrRewindNotFound) {
		t.Fatalf("before the first point: %v", err)
	}
}

// A history shorter than minScanHistory: the search stops at checkpoints.
func TestRewindRunBackScanFallback(t *testing.T) {
	e := newSimEnv(t, 16)
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	e.m.advance(ctx, 157)
	e.record(RewindStop)
	want, _ := lastBefore(157, 0x20, -1)
	e.p.match = func(h rwHist) bool { return h.PC == 0x20 }
	e.m.bps[0x20] = true
	if err := e.p.runBack(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.regs(); !sameRegs(got, want) {
		t.Fatalf("at %+v, want %+v", got, want)
	}
	if e.m.stops == 0 {
		t.Fatal("the fallback did not stop at a checkpoint")
	}
}

func TestRewindDivergence(t *testing.T) {
	e := newSimEnv(t, 16)
	ctx := context.Background()
	e.m.step()
	e.record(RewindStop)
	e.m.input = 7 // input after the recorded point
	e.m.advance(ctx, 40)
	e.record(RewindStop)
	e.m.input = 0 // a replay sees other input
	var err error
	for i := 0; i < 40 && err == nil; i++ {
		err = e.p.stepBack(ctx)
	}
	if !errors.Is(err, ErrRewindDiverged) {
		t.Fatalf("want a divergence, got %v", err)
	}
}

func TestTrustedSuffix(t *testing.T) {
	h := func(c uint64) rwHist { return rwHist{Clock: c, PC: uint16(c)} }
	items := []rwHist{h(10), h(20), h(30), h(5), h(9)}
	if tr, at := trustedSuffix(items, marker{}, false); len(tr) != 2 || tr[0].Clock != 5 || at {
		t.Fatalf("backward step: %v %v", tr, at)
	}
	items = []rwHist{h(10), h(20), h(30), h(40)}
	if tr, at := trustedSuffix(items, marker{valid: true, clock: 20, pc: 20}, false); len(tr) != 2 || !at {
		t.Fatalf("marker: %v %v", tr, at)
	}
	items = []rwHist{h(10), {Blank: true}, h(30)}
	if tr, _ := trustedSuffix(items, marker{}, false); len(tr) != 1 {
		t.Fatalf("blank: %v", tr)
	}
	if tr, _ := trustedSuffix([]rwHist{h(1), h(2)}, marker{}, false); len(tr) != 2 {
		t.Fatalf("all: %v", tr)
	}
	// Restored to 10 with the marker at 30: the replay passes 30 again. Only
	// the 30 the clock steps back after is the marker.
	back := marker{valid: true, clock: 30, pc: 30, back: true}
	items = []rwHist{h(10), h(20), h(30), h(20), h(30), h(40)}
	if tr, at := trustedSuffix(items, back, true); len(tr) != 3 || tr[0].Clock != 20 || !at {
		t.Fatalf("replayed marker: %v %v", tr, at)
	}
	items = []rwHist{h(10), h(20), h(30), h(20), h(30)}
	if tr, at := trustedSuffix(items, back, true); len(tr) != 2 || !at {
		t.Fatalf("replay ends on the marker: %v %v", tr, at)
	}
	items = []rwHist{h(10), h(20), h(30)}
	if tr, at := trustedSuffix(items, back, false); len(tr) != 0 || !at {
		t.Fatalf("nothing ran: %v %v", tr, at)
	}
}

func TestTimelineCapAndEviction(t *testing.T) {
	dir := t.TempDir()
	tl := newTimeline(dir, 1) // clamped to the minimum
	if tl.cap != MinRewindBytes {
		t.Fatalf("cap %d", tl.cap)
	}
	const size = 1 << 20
	add := func(k uint64, kind RewindKind, keep uint64) {
		id, path, err := tl.newPath()
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(path, []byte{1}, 0o600)
		tl.add(&RewindEntry{ID: id, K: k, Kind: kind, Size: size, path: path}, keep)
	}
	for k := uint64(1); k <= 6; k++ {
		add(k*10, RewindStop, k*10)
	}
	for k := uint64(7); k <= 20; k++ {
		add(k*10, RewindPeriodic, 10) // keep the oldest: the current position
	}
	if tl.bytes > tl.cap || len(tl.entries) != int(tl.cap/size) {
		t.Fatalf("%d bytes, %d entries", tl.bytes, len(tl.entries))
	}
	if tl.entries[0].K != 10 {
		t.Fatalf("the current position was evicted: %d", tl.entries[0].K)
	}
	var periodic int64
	for _, e := range tl.entries {
		if e.Kind == RewindPeriodic {
			periodic += e.Size
		}
	}
	if periodic > tl.cap/2+size {
		t.Fatalf("periodic points use %d of %d", periodic, tl.cap)
	}
	files, _ := filepath.Glob(filepath.Join(tl.dir, "*.vsf"))
	if len(files) != len(tl.entries) {
		t.Fatalf("%d files for %d entries", len(files), len(tl.entries))
	}
	// Same K replaces; truncation drops the future.
	add(50, RewindEdit, 50)
	if e := tl.at(50); e == nil || e.Kind != RewindEdit {
		t.Fatalf("replace: %+v", e)
	}
	tl.truncateAfter(50)
	if last := tl.entries[len(tl.entries)-1]; last.K != 50 {
		t.Fatalf("truncate: last %d", last.K)
	}
	d := tl.dir
	tl.close()
	if _, err := os.Stat(d); !os.IsNotExist(err) {
		t.Fatalf("folder left: %v", err)
	}
}

// TestRewindSoak records many points and rewinds often: the timeline, its
// files and the heap stay bounded.
func TestRewindSoak(t *testing.T) {
	cycles := 3000
	if testing.Short() {
		cycles = 600
	}
	e := newSimEnv(t, 256)
	e.rw.tl.cap = MinRewindBytes
	ctx := context.Background()
	e.m.step()
	var heap0 uint64
	for i := 0; i < cycles; i++ {
		e.m.advance(ctx, 37)
		e.rw.mu.Lock()
		e.rw.tl.truncateAfter(e.rw.curK)
		e.rw.mu.Unlock()
		e.record(RewindStop)
		e.rw.tl.entries[len(e.rw.tl.entries)-1].Size = 100 << 10
		e.rw.tl.bytes += 100<<10 - 100
		e.rw.tl.evict(e.rw.curK)
		if i%10 == 9 {
			if err := e.p.stepBack(ctx); err != nil {
				t.Fatalf("cycle %d: %v", i, err)
			}
		}
		if i == cycles/4 {
			runtime.GC()
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			heap0 = ms.HeapAlloc
		}
		if e.rw.tl.bytes > e.rw.tl.cap || len(e.rw.tl.entries) > MaxRewindEntries {
			t.Fatalf("cycle %d: %d bytes, %d entries", i, e.rw.tl.bytes, len(e.rw.tl.entries))
		}
	}
	files, _ := filepath.Glob(filepath.Join(e.rw.tl.dir, "*.vsf"))
	if len(files) != len(e.rw.tl.entries) {
		t.Fatalf("%d files for %d entries", len(files), len(e.rw.tl.entries))
	}
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	if ms.HeapAlloc > heap0+4<<20 {
		t.Fatalf("heap grew from %d to %d", heap0, ms.HeapAlloc)
	}
}
