package preview

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/m6502"
	"pagezero/internal/machine"
	"pagezero/internal/zpasm"
)

type files map[string]string

func (f files) ReadFile(n string) ([]byte, error) {
	if s, ok := f[n]; ok {
		return []byte(s), nil
	}
	return nil, errors.New("not found")
}

func build(t *testing.T, p Provider, entry, src string) *Listing {
	t.Helper()
	l, err := p.Build(context.Background(), Request{Entry: entry, Files: files{entry: src}})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestSumString(t *testing.T) {
	rows := []Row{
		{Kind: KindInstr, Size: 2, Cycles: 2},                           // LDA #
		{Kind: KindInstr, Size: 3, Cycles: 4, Extra: m6502.ExtraPage},   // LDA abs,X
		{Kind: KindInstr, Size: 2, Cycles: 2, Extra: m6502.ExtraBranch}, // BNE
		{Kind: KindData, Size: 4},
	}
	l := &Listing{Rows: rows}
	for _, c := range []struct {
		name string
		idx  []int
		want string
	}{
		{"fixed", []int{0}, "Σ 2 cycles · 2 B"},
		{"page", []int{0, 1}, "Σ 6–7 cycles · 5 B"},
		{"branch", []int{0, 1, 2}, "Σ 8–11 cycles · 7 B"},
		{"data only", []int{3}, "Σ 4 B"},
		{"out of range and repeat", []int{-1, 0, 0, 99}, "Σ 2 cycles · 2 B"},
		{"empty", nil, "Σ 0 B"},
	} {
		if got := SumRows(l, c.idx).String(); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := SumSpan(l, 2, 0).String(); got != "Σ 8–11 cycles · 7 B" {
		t.Errorf("span: %q", got)
	}
}

func TestRasterBudget(t *testing.T) {
	s := Sum{MinCycles: 100, MaxCycles: 120, Instrs: 10}
	pal := machine.C64.PAL
	b := RasterBudget(s, 63, pal, BadlinesOff)
	if b.MinCycles != 6300 || math.Abs(b.MinLines-100) > 1e-9 || math.Abs(b.MaxLines-120) > 1e-9 {
		t.Errorf("PAL off: %+v", b)
	}
	b = RasterBudget(s, 65, machine.C64.NTSC, BadlinesOff)
	if math.Abs(b.MinLines-100) > 1e-9 {
		t.Errorf("NTSC off: %+v", b)
	}
	// Inside the display window a line gives 63 - 43/8 = 57.625 cycles.
	b = RasterBudget(s, 1, pal, BadlinesDisplay)
	if want := 100 / 57.625; math.Abs(b.MinLines-want) > 1e-9 {
		t.Errorf("PAL display: %v, want %v", b.MinLines, want)
	}
	if b.MaxFrameShare <= 0 || b.Timing != "PAL" {
		t.Errorf("share/timing: %+v", b)
	}
	// Absurd input saturates instead of overflowing.
	b = RasterBudget(Sum{MinCycles: math.MaxInt32, MaxCycles: math.MaxInt32}, math.MaxInt, pal, BadlinesDisplay)
	if b.Iterations != maxIterations || math.IsInf(b.MaxLines, 0) || math.IsNaN(b.MaxLines) {
		t.Errorf("huge: %+v", b)
	}
	if b := RasterBudget(s, -5, pal, BadlinesOff); b.Iterations != 1 {
		t.Errorf("iterations: %d", b.Iterations)
	}
	// A profile without timing must not divide by zero.
	if b := RasterBudget(s, 1, machine.Timing{}, BadlinesDisplay); math.IsInf(b.MaxLines, 0) {
		t.Errorf("zero timing: %+v", b)
	}
}

const asmSrc = `* = $C000
!macro twice {
  inc $fb
  inc $fb
}
start:
  lda #$00
  ldx #3
loop:
  +twice
  dex
  bne loop
  rts
`

func TestAsmListing(t *testing.T) {
	l := build(t, Asm{}, "main.asm", asmSrc)
	if l.Errors != 0 {
		t.Fatalf("diags: %v", l.Diags)
	}
	// 2 + 2 (macro, expanded) + 2 + 2 ... : lda ldx inc inc dex bne rts
	if len(l.Rows) != 7 {
		t.Fatalf("rows: %d", len(l.Rows))
	}
	r0 := l.Rows[0]
	if r0.Addr != 0xC000 || r0.Text != "LDA #$00" || r0.Cycles != 2 || r0.Line != 7 || r0.Kind != KindInstr {
		t.Errorf("row0: %+v", r0)
	}
	if got := l.Rows[5]; got.Text != "BNE loop" || got.Extra != m6502.ExtraBranch {
		t.Errorf("bne: %+v", got)
	}
	if !strings.HasPrefix(l.Rows[2].Note, "macro twice") {
		t.Errorf("note: %q", l.Rows[2].Note)
	}
	// Two-way map: the macro body line 3 produced the two expanded rows? Each
	// expansion gives one row per line.
	sp := l.RowsOfLine("main.asm", 3)
	if len(sp) != 1 || sp[0] != (Span{2, 3}) {
		t.Errorf("RowsOfLine(3) = %v", sp)
	}
	if i, ok := l.FirstRowOfLine("main.asm", 13); !ok || l.Rows[i].Text != "RTS" {
		t.Errorf("FirstRowOfLine: %d %v", i, ok)
	}
	if sl, ok := l.LineOfRow(1); !ok || sl.Line != 8 {
		t.Errorf("LineOfRow: %v %v", sl, ok)
	}
	if _, ok := l.LineOfRow(100); ok {
		t.Error("row out of range has a line")
	}
	s := SumLines(l, "main.asm", 11, 12)
	if s.String() != "Σ 4–6 cycles · 3 B" {
		t.Errorf("sum of lines: %s", s)
	}
}

func TestAsmLoopExpansionGivesSeveralSpans(t *testing.T) {
	src := "* = $0800\n!for i, 0, 2 {\n  nop\n  lda #i\n}\n"
	l := build(t, Asm{}, "a.asm", src)
	if len(l.Rows) != 6 {
		t.Fatalf("rows %d diags %v", len(l.Rows), l.Diags)
	}
	// "nop" (line 3) appears once per iteration; the rows alternate.
	if sp := l.RowsOfLine("a.asm", 3); len(sp) != 3 {
		t.Errorf("spans: %v", sp)
	}
	if !strings.HasPrefix(l.Rows[2].Note, "for") {
		t.Errorf("note %q", l.Rows[2].Note)
	}
}

func TestAsmErrorsKeepRows(t *testing.T) {
	l := build(t, Asm{}, "e.asm", "* = $0800\n lda #1\n bogus\n")
	if l.Errors == 0 || len(l.Diags) == 0 {
		t.Errorf("no diagnostic: %+v", l)
	}
}

func TestBasicListing(t *testing.T) {
	l := build(t, Basic{}, "p.bas", "10 print \"HI\"\r\n20 goto 10\r\n")
	if len(l.Rows) != 4 { // load, 2 lines, end
		t.Fatalf("rows: %d %v", len(l.Rows), l.Diags)
	}
	h := l.Rows[0]
	if h.Kind != KindHeader || h.Text != "load $0801" || h.Size != 2 {
		t.Errorf("header: %+v", h)
	}
	r := l.Rows[1]
	if r.Addr != 0x0801 || r.Kind != KindBasic || r.Line != 1 || !strings.Contains(r.Text, "print") {
		t.Errorf("row1: %+v", r)
	}
	if r.Bytes[4] != 0x99 { // link(2) number(2) PRINT token
		t.Errorf("token: % x", r.Bytes)
	}
	if want := "→ " + hex4(0x0801+r.Size); r.Note != want {
		t.Errorf("link %q want %q", r.Note, want)
	}
	if l.Rows[2].Addr != 0x0801+r.Size {
		t.Errorf("row2 addr %x", l.Rows[2].Addr)
	}
	if l.SummaryBytes != 2+r.Size+l.Rows[2].Size+2 || l.Start != 0x0801 {
		t.Errorf("summary %d start %x", l.SummaryBytes, l.Start)
	}
	if i, ok := l.FirstRowOfLine("p.bas", 2); !ok || i != 2 {
		t.Errorf("line 2 -> row %d", i)
	}
	if s := SumLines(l, "p.bas", 1, 2); s.Instrs != 0 || strings.Contains(s.String(), "cycles") {
		t.Errorf("basic sum: %s", s)
	}
}

func TestSBasicListing(t *testing.T) {
	src := "print \"a\"\nx = 1\nprint x\n"
	l := build(t, SBasic{}, "g.sbas", src)
	if l.Errors != 0 {
		t.Fatalf("diags %v", l.Diags)
	}
	n := 0
	for _, r := range l.Rows {
		if r.Kind == KindBasic {
			n++
			if r.File != "g.sbas" || r.Line == 0 {
				t.Errorf("no source: %+v", r)
			}
		}
	}
	if n == 0 {
		t.Fatal("no basic rows")
	}
	for line := 1; line <= 3; line++ {
		if _, ok := l.FirstRowOfLine("g.sbas", line); !ok {
			t.Errorf("source line %d has no row", line)
		}
	}
}

func TestSBasicErrorGivesNoRows(t *testing.T) {
	l := build(t, SBasic{}, "g.sbas", "goto nowhere\n")
	if l.Errors == 0 || len(l.Rows) != 0 {
		t.Errorf("errors %d rows %d %v", l.Errors, len(l.Rows), l.Diags)
	}
}

func TestTooLarge(t *testing.T) {
	big := strings.Repeat("a", MaxSource+1)
	for _, p := range Builtin() {
		_, err := p.Build(context.Background(), Request{Entry: "x", Files: files{"x": big}})
		if !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: %v", p.ID(), err)
		}
	}
}

// The assembler provider passes the request's defines (the default profile's,
// as the gutter and the build use).
func TestAsmDefines(t *testing.T) {
	req := Request{Entry: "d.asm", Files: files{"d.asm": "* = $c000\n lda #BORDER\n"}, Defines: map[string]int64{"BORDER": 5}}
	l, err := Asm{}.Build(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors != 0 || len(l.Rows) != 1 || l.Rows[0].Text != "LDA #$05" {
		t.Fatalf("errors %d, rows %+v", l.Errors, l.Rows)
	}
}

func TestAsmLiveCap(t *testing.T) {
	big := strings.Repeat("nop\n", MaxAsmSource/4+1)
	_, err := Asm{}.Build(context.Background(), Request{Entry: "x.asm", Files: files{"x.asm": big}})
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("big asm: %v", err)
	}
	if _, err := (Asm{}).Build(context.Background(), Request{Entry: "x.asm", Files: files{"x.asm": "nop\n"}}); err != nil {
		t.Errorf("small asm: %v", err)
	}
}

func TestHandles(t *testing.T) {
	for _, c := range []struct {
		id, path string
		want     bool
	}{
		{"asm", "a.ASM", true}, {"asm", "a.bas", false}, {"basic", "x.bas", true},
		{"sbasic", "x.sbas", true}, {"sbasic", "x.bas", false},
	} {
		var p Provider
		for _, q := range Builtin() {
			if q.ID() == c.id {
				p = q
			}
		}
		if p.Handles(c.path) != c.want {
			t.Errorf("%s handles %s: want %v", c.id, c.path, c.want)
		}
	}
}

// Pathological inputs must stay fast and bounded.
func TestPathological(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("* = $0800\n")
	for i := 0; i < 52000; i++ { // under MaxAsmSource, over MaxRows
		sb.WriteString(" nop\n")
	}
	sb.WriteString("!fill 60000, 0\n")
	start := time.Now()
	l := build(t, Asm{}, "big.asm", sb.String())
	if len(l.Rows) > MaxRows || !l.Truncated {
		t.Errorf("rows %d truncated %v", len(l.Rows), l.Truncated)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
	l.Index()
	_ = SumLines(l, "big.asm", 1, 1<<30)

	// A huge row of data keeps only the first bytes.
	l = build(t, Asm{}, "d.asm", "* = $0800\n!fill 5000, 7\n")
	if len(l.Rows) != 1 || l.Rows[0].Size != 5000 || len(l.Rows[0].Bytes) > MaxRowBytes {
		t.Errorf("fill: %+v", l.Rows)
	}
	if !strings.Contains(l.Rows[0].Text, "5000 B") {
		t.Errorf("text %q", l.Rows[0].Text)
	}

	// Many lines of BASIC, binary junk and very long lines.
	var bb strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&bb, "%d PRINT %q\n", i, strings.Repeat("A", 40))
	}
	_ = build(t, Basic{}, "b.bas", bb.String())
	_ = build(t, Basic{}, "j.bas", strings.Repeat("\x00\xff{{{\"", 50000))
	_ = build(t, SBasic{}, "j.sbas", strings.Repeat("if if if \"", 20000))
	_ = build(t, Asm{}, "j.asm", strings.Repeat("\x00\xff(((,,,\"'", 20000))
}

// ---- service ----

type fakeProvider struct {
	external bool
	calls    atomic.Int32
	block    chan struct{} // when set, Build waits for it or for ctx
	started  chan struct{}
}

func (f *fakeProvider) ID() string            { return "fake" }
func (f *fakeProvider) External() bool        { return f.external }
func (f *fakeProvider) Handles(p string) bool { return strings.HasSuffix(p, ".fake") }
func (f *fakeProvider) Build(ctx context.Context, r Request) (*Listing, error) {
	f.calls.Add(1)
	if f.started != nil {
		select {
		case f.started <- struct{}{}:
		default:
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &Listing{Rows: []Row{{Text: r.Entry}}}, nil
}

func waitOutcome(t *testing.T, s *Service) Outcome {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if o, ok := s.Take(); ok {
			return o
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("no outcome")
	return Outcome{}
}

func TestServiceHiddenDoesNothing(t *testing.T) {
	f := &fakeProvider{}
	s := NewService(Config{Providers: []Provider{f}, Debounce: time.Millisecond})
	s.Changed(Request{Entry: "a.fake"})
	s.Refresh(Request{Entry: "a.fake"})
	time.Sleep(30 * time.Millisecond)
	if f.calls.Load() != 0 {
		t.Error("built while hidden")
	}
	if _, ok := s.Take(); ok {
		t.Error("outcome while hidden")
	}
}

func TestServiceDebounceCoalesces(t *testing.T) {
	f := &fakeProvider{}
	var woke atomic.Int32
	s := NewService(Config{Providers: []Provider{f}, Debounce: 40 * time.Millisecond, Wake: func() { woke.Add(1) }})
	s.SetVisible(true)
	for i := 0; i < 10; i++ {
		s.Changed(Request{Entry: fmt.Sprintf("%d.fake", i)})
		time.Sleep(5 * time.Millisecond)
	}
	o := waitOutcome(t, s)
	if o.Entry != "9.fake" || o.Err != nil || o.Provider != "fake" || o.Listing == nil {
		t.Errorf("outcome %+v", o)
	}
	time.Sleep(80 * time.Millisecond)
	if n := f.calls.Load(); n != 1 {
		t.Errorf("builds: %d", n)
	}
	if woke.Load() != 1 {
		t.Errorf("wakes: %d", woke.Load())
	}
}

func TestServiceTrust(t *testing.T) {
	f := &fakeProvider{external: true}
	s := NewService(Config{Providers: []Provider{f}, Debounce: time.Millisecond})
	s.SetVisible(true)
	s.Changed(Request{Entry: "a.fake"})
	time.Sleep(30 * time.Millisecond)
	if f.calls.Load() != 0 {
		t.Fatal("external provider ran on an edit in an untrusted folder")
	}
	s.Refresh(Request{Entry: "a.fake"}) // on demand
	waitOutcome(t, s)
	s.SetTrusted(true)
	s.Changed(Request{Entry: "b.fake"})
	if o := waitOutcome(t, s); o.Entry != "b.fake" {
		t.Errorf("outcome %+v", o)
	}
}

func TestServiceLosingTrustStopsWaitingBuilds(t *testing.T) {
	f := &fakeProvider{external: true}
	s := NewService(Config{Providers: []Provider{f}, Debounce: 60 * time.Millisecond})
	s.SetVisible(true)
	s.SetTrusted(true)
	s.Changed(Request{Entry: "a.fake"}) // waits for the debounce
	s.SetTrusted(false)
	time.Sleep(150 * time.Millisecond)
	if f.calls.Load() != 0 {
		t.Fatal("a build started after the trust was taken back")
	}
	if s.AutoBuilds("a.fake") {
		t.Error("auto builds without trust")
	}
}

func TestServiceTrustBuildsNothingWhileHidden(t *testing.T) {
	f := &fakeProvider{external: true}
	s := NewService(Config{Providers: []Provider{f}, Debounce: time.Millisecond})
	s.SetTrusted(true)
	s.Changed(Request{Entry: "a.fake"})
	s.Refresh(Request{Entry: "a.fake"})
	time.Sleep(30 * time.Millisecond)
	if f.calls.Load() != 0 {
		t.Fatal("a hidden service built")
	}
}

func TestServiceNoProvider(t *testing.T) {
	s := NewService(Config{Providers: Builtin(), Debounce: time.Millisecond})
	s.SetVisible(true)
	s.Refresh(Request{Entry: "notes.txt"})
	if o := waitOutcome(t, s); !errors.Is(o.Err, ErrNoProvider) {
		t.Errorf("err %v", o.Err)
	}
}

func TestServiceCancelsRunningBuild(t *testing.T) {
	f := &fakeProvider{block: make(chan struct{}), started: make(chan struct{}, 4)}
	s := NewService(Config{Providers: []Provider{f}, Debounce: time.Millisecond})
	s.SetVisible(true)
	s.Refresh(Request{Entry: "slow.fake"})
	<-f.started
	// While it runs, UI-side calls return at once.
	t0 := time.Now()
	s.Refresh(Request{Entry: "second.fake"})
	s.Refresh(Request{Entry: "third.fake"})
	if time.Since(t0) > 100*time.Millisecond {
		t.Error("Refresh blocked")
	}
	// The first build was cancelled; the last request runs next.
	<-f.started
	close(f.block)
	o := waitOutcome(t, s)
	if o.Entry != "third.fake" {
		t.Errorf("outcome %+v", o)
	}
}

func TestServiceHideCancelsAndDropsOutcome(t *testing.T) {
	f := &fakeProvider{block: make(chan struct{}), started: make(chan struct{}, 1)}
	s := NewService(Config{Providers: []Provider{f}, Debounce: time.Millisecond})
	s.SetVisible(true)
	s.Refresh(Request{Entry: "slow.fake"})
	<-f.started
	s.SetVisible(false)
	time.Sleep(30 * time.Millisecond)
	if _, ok := s.Take(); ok {
		t.Error("outcome after hide")
	}
	s.mu.Lock()
	busy := s.running
	s.mu.Unlock()
	if busy {
		t.Error("build still running after hide")
	}
}

type panicProvider struct{ fakeProvider }

func (*panicProvider) Build(context.Context, Request) (*Listing, error) { panic("boom") }

func TestServiceSurvivesPanic(t *testing.T) {
	s := NewService(Config{Providers: []Provider{&panicProvider{}}, Debounce: time.Millisecond})
	s.SetVisible(true)
	s.Refresh(Request{Entry: "a.fake"})
	if o := waitOutcome(t, s); o.Err == nil {
		t.Error("panic not reported")
	}
}

func TestServiceWithRealAsm(t *testing.T) {
	s := NewService(Config{Providers: Builtin(), Debounce: time.Millisecond})
	s.SetVisible(true)
	s.Changed(Request{Entry: "m.asm", Files: files{"m.asm": "* = $0800\n nop\n"}, Dialect: zpasm.ACME})
	o := waitOutcome(t, s)
	if o.Err != nil || o.Provider != "asm" || len(o.Listing.Rows) != 1 {
		t.Errorf("outcome %+v", o)
	}
}

// A define with no const in the source works as a const in the preview too.
func TestSBasicImplicitDefine(t *testing.T) {
	src := "if debug then print \"dbg\"\nprint \"hi\"\n"
	rows := func(d map[string]int64) string {
		l, err := SBasic{}.Build(context.Background(), Request{Entry: "m.sbas", Files: files{"m.sbas": src}, Defines: d})
		if err != nil || l.Errors != 0 {
			t.Fatalf("%v %v", err, l)
		}
		var sb strings.Builder
		for _, r := range l.Rows {
			sb.WriteString(r.Text + "\n")
		}
		return sb.String()
	}
	if got := rows(map[string]int64{"debug": 1}); !strings.Contains(got, "dbg") {
		t.Errorf("debug:\n%s", got)
	}
	if got := rows(map[string]int64{"debug": 0}); strings.Contains(got, "dbg") {
		t.Errorf("release kept the debug block:\n%s", got)
	}
}
