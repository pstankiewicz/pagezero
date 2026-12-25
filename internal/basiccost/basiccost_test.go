package basiccost

import (
	"testing"

	"pagezero/internal/lang/sbasic"
)

func TestFromBAS(t *testing.T) {
	src := "10 fori=1to10:printi:next\r\n\r\n20 print\"{clr}\"\r\n30 goto 10\r\n"
	st := FromBAS([]byte(src), "src/main.bas", nil, 0)
	want := []Line{
		{Number: 10, Addr: 0x0801, Bytes: 17, ListLen: 25, Tokens: 5},
		{Number: 20, Addr: 0x0812, Bytes: 9, ListLen: 11, Tokens: 1},
		{Number: 30, Addr: 0x081b, Bytes: 9, ListLen: 10, Tokens: 1},
	}
	if len(st.Lines) != len(want) {
		t.Fatalf("lines %+v", st.Lines)
	}
	for i, w := range want {
		g := st.Lines[i]
		if g.Number != w.Number || g.Addr != w.Addr || g.Bytes != w.Bytes || g.ListLen != w.ListLen || g.Tokens != w.Tokens {
			t.Errorf("line %d: %+v, want %+v", i, g, w)
		}
	}
	if st.Total.Bytes != 17+9+9+2 || st.Total.Start != 0x0801 || st.Total.End != 0x0801+37 || st.Total.Lines != 3 || st.Total.Tokens != 7 {
		t.Errorf("total %+v", st.Total)
	}
	c := st.Cell(`SRC\main.bas`, 2) // 0-based source line 2 is line 20; the key folds case and slashes
	if !c.OK || c.Basic != 20 || c.Addr != 0x0812 || c.Bytes != 9 || c.ListLen != 11 || !c.First || c.Shared != 0 || c.Lines != 1 {
		t.Errorf("cell %+v", c)
	}
	if st.Cell("src/main.bas", 1).OK {
		t.Error("the empty line has a cell")
	}
	if f, l, ok := st.SourceOf(30); !ok || f != "src/main.bas" || l != 4 {
		t.Errorf("SourceOf(30) = %q %d %v", f, l, ok)
	}
}

func TestFromBASOverScreenLine(t *testing.T) {
	long := "10 print\"" + "0123456789012345678901234567890123456789012345678901234567890123456789012\""
	st := FromBAS([]byte(long), "a.bas", nil, 0)
	if len(st.Lines) != 1 || st.Lines[0].ListLen != 3+5+75 || !st.Lines[0].Over || st.Total.ListOver != 1 || !st.Cell("a.bas", 0).Over {
		t.Errorf("%+v %+v", st.Lines, st.Total)
	}
}

// A structured BASIC program packs several source lines into one BASIC
// line: each source line gets what it adds, the first one the line header,
// and the cells of the file add up to the program.
func TestFromSBASShared(t *testing.T) {
	src := "score = 1\nlives = 3\nprint score\ndo\n  print \"a very long text that goes on\"; score; lives\nloop\n"
	res, diags := sbasic.Compile([]byte(src), sbasic.Options{Path: "main.sbas"})
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	st := FromSBAS(&res, 0, func(f string) (string, bool) { return "src/" + f, true })
	if len(st.Lines) != 2 || st.Lines[0].Bytes != 19 || st.Lines[0].ListLen != 21 || st.Lines[1].Bytes != 48 {
		t.Fatalf("lines %+v", st.Lines)
	}
	type cell struct {
		line, basic, bytes, list, tokens, shared int
		first                                    bool
	}
	want := []cell{
		{0, 10, 9, 7, 1, 2, true},  // sc=1 and the header
		{1, 10, 5, 5, 1, 2, false}, // :li=3
		{2, 10, 5, 9, 1, 2, false}, // :print sc
		{4, 20, 43, 45, 1, 1, true},
		{5, 20, 5, 8, 1, 1, false}, // :goto 20, from LOOP
	}
	sum := 0
	for _, w := range want {
		c := st.Cell("src/main.sbas", w.line)
		if !c.OK || c.Basic != w.basic || c.Bytes != w.bytes || c.ListLen != w.list || c.Tokens != w.tokens || c.Shared != w.shared || c.First != w.first {
			t.Errorf("line %d: %+v, want %+v", w.line+1, c, w)
		}
		sum += c.Bytes
	}
	if sum+2 != st.Total.Bytes {
		t.Errorf("cells add up to %d, the program is %d bytes", sum+2, st.Total.Bytes)
	}
	if st.Cell("src/main.sbas", 3).OK {
		t.Error("DO has no code of its own")
	}
	if c := st.Cell("src/main.sbas", 0); c.LineBytes != 19 || c.LineListLen != 21 || c.Addr != 0x0801 {
		t.Errorf("whole line %+v", c)
	}
}

// A source line that goes into several BASIC lines adds them all up.
func TestFromSBASSplit(t *testing.T) {
	src := "#pack off\nif a = 1 then print \"x\" : print \"y\"\n"
	res, diags := sbasic.Compile([]byte(src), sbasic.Options{Path: "m.sbas", NoPack: true})
	_ = diags
	st := FromSBAS(&res, 0, func(f string) (string, bool) { return f, true })
	total := 0
	for i := 0; i < 3; i++ {
		total += st.Cell("m.sbas", i).Bytes
	}
	if total+2 != st.Total.Bytes {
		t.Errorf("cells %d, program %d (%q)", total+2, st.Total.Bytes, res.Text)
	}
}

func TestProfileFromCounts(t *testing.T) {
	cycles := make([]uint64, 0x10000)
	counts := make([]uint64, 0x10000)
	cycles[10], counts[10] = 300, 1
	cycles[20], counts[20] = 900, 100
	cycles[0xFF10] = 5 // past the program lines: ignored
	p := FromCounts(cycles, counts, 77, 1300)
	if p.Total != 1200 || p.Direct != 77 || len(p.Stats) != 2 || p.Approximate {
		t.Fatalf("%+v", p)
	}
	if s, ok := p.Stat(20); !ok || s.Percent != 75 || s.Count != 100 {
		t.Errorf("line 20: %+v", s)
	}
	if h := p.Heat(20); h != 1 {
		t.Errorf("heat of the hottest line %v", h)
	}
	if h := p.Heat(10); h < 0.57 || h > 0.58 { // sqrt(1/3)
		t.Errorf("heat of line 10 %v", h)
	}
	if top := p.Top(1); len(top) != 1 || top[0].Line != 20 {
		t.Errorf("top %+v", top)
	}
	if s := p.Sorted(ByCount, false); s[0].Line != 10 {
		t.Errorf("by count %+v", s)
	}
	st := FromBAS([]byte("10 a=1\n20 goto 10\n"), "m.bas", nil, 0)
	if s, heat, ok := st.Measured(p, "m.bas", 1); !ok || s.Cycles != 900 || heat != 1 {
		t.Errorf("measured %+v %v %v", s, heat, ok)
	}
}

func TestSampler(t *testing.T) {
	s := NewSampler()
	for i := 0; i < 3; i++ {
		s.Add(10, 0)
	}
	s.Add(20, 0)
	s.Add(0, 0xFF)
	p := s.Profile()
	if !p.Approximate || p.Source != SourceVICE || p.Total != 4 || p.Direct != 1 || s.Samples() != 5 {
		t.Fatalf("%+v", p)
	}
	if st, _ := p.Stat(10); st.Samples != 3 || st.Percent != 75 {
		t.Errorf("%+v", st)
	}
	done := make(chan struct{})
	n := 0
	err := s.Run(done, 1, func() (byte, byte, bool, error) {
		n++
		if n == 3 {
			close(done)
		}
		return 30, 0, true, nil
	})
	if err != nil || s.Samples() < 7 {
		t.Errorf("run: %v, %d samples", err, s.Samples())
	}
}
