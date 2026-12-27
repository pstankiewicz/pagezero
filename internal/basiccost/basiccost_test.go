package basiccost

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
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

const subsSrc = "for i = 1 to 3\n  call inner()\n  call outer()\nnext\nend\nsub inner()\n  x = x + 1\nend sub\nsub outer()\n  y = y + 1\n  call inner()\nend sub\n"

func TestSubStatsAndResolve(t *testing.T) {
	res, diags := sbasic.Compile([]byte(subsSrc), sbasic.Options{Path: "main.sbas"})
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	st := FromSBAS(&res, 0, func(f string) (string, bool) { return f, true })
	if len(st.Subs) != 2 || st.Subs[0].Name != "inner" || st.Subs[0].Line != 6 || st.Subs[0].End != 8 || st.Subs[1].Line != 9 {
		t.Fatalf("subs %+v", st.Subs)
	}
	if i := st.SubOf("MAIN.sbas", 7); i != 0 {
		t.Errorf("line 7 in %d", i)
	}
	if i := st.SubOf("main.sbas", 2); i != -1 {
		t.Errorf("line 2 in %d", i)
	}
	// A profile with 10 cycles a start on each line, the starts as the
	// program makes them.
	inner, _, _ := st.ResolveLine("main.sbas:7")
	outer, _, _ := st.ResolveLine("main.sbas:10")
	cycles, counts := make([]uint64, 0xFF00), make([]uint64, 0xFF00)
	for _, l := range st.Lines {
		cycles[l.Number], counts[l.Number] = 10, 1
	}
	cycles[inner], counts[inner] = 600, 6
	cycles[outer], counts[outer] = 300, 3
	p := FromCounts(cycles, counts, 0, 0)
	ss := st.SubStats(p)
	if len(ss) != 2 || ss[0].Name != "inner" || ss[0].Entries != 6 || ss[0].Cycles < 600 || ss[1].Name != "outer" || ss[1].Entries != 3 {
		t.Fatalf("sub stats %+v", ss)
	}
	var sum float64
	for _, s := range ss {
		sum += s.Percent
	}
	if sum <= 0 || sum > 100 {
		t.Errorf("percent %v", sum)
	}

	// Resolving: a BASIC line, a source line, one with no code, a bad one.
	n0 := st.Lines[0].Number
	if n, shared, ok := st.ResolveLine(itoa(n0)); !ok || n != n0 || shared {
		t.Errorf("number: %d %v %v", n, shared, ok)
	}
	if n, _, ok := st.ResolveLine("main.sbas:6"); !ok || n != inner {
		t.Errorf("sub header: %d %v, want %d", n, ok, inner)
	}
	for _, bad := range []string{"", "x", "main.sbas:0", "other.sbas:1", "99999", "main.sbas:x"} {
		if _, _, ok := st.ResolveLine(bad); ok {
			t.Errorf("%q resolved", bad)
		}
	}
}

func TestSpanFromCounts(t *testing.T) {
	s := SpanFromCounts(10, 20, 4, 100, 400, 1000, 1, 3, 7, false)
	if s.AvgCycles != 250 || s.AvgJiffies != 1.75 || s.MinCycles != 100 || s.MaxJiffies != 3 {
		t.Fatalf("%+v", s)
	}
	if z := SpanFromCounts(1, 2, 0, 5, 5, 5, 5, 5, 5, true); z.MinCycles != 0 || z.AvgJiffies != 0 || !z.Open {
		t.Fatalf("%+v", z)
	}
}

func TestLocateFilesAndSubs(t *testing.T) {
	res, diags := sbasic.Compile([]byte(subsSrc), sbasic.Options{Path: "main.sbas"})
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	st := FromSBAS(&res, 0, func(f string) (string, bool) { return "src/game/" + f, true })
	want, _, _ := st.ResolveLine("src/game/main.sbas:7")
	// from the project root, from the source folder, by file name, by a tail
	for _, spec := range []string{"src/game/main.sbas:7", "main.sbas:7", "game/main.sbas:7", `SRC\game\Main.sbas:7`} {
		p, err := st.Locate(spec, "src/game")
		if err != nil || p.Number != want || p.File != "src/game/main.sbas" || p.Line != 7 {
			t.Errorf("%q: %+v %v", spec, p, err)
		}
	}
	if p, err := st.Locate("main.sbas:7", ""); err != nil || p.Number != want {
		t.Errorf("unique name: %+v %v", p, err)
	}
	// a second file of the same name: the bare name is ambiguous
	st.keys["src/other/main.sbas"] = "src/other/main.sbas"
	st.cells["src/other/main.sbas"] = st.cells["src/game/main.sbas"]
	_, err := st.Locate("main.sbas:7", "")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "src/game/main.sbas") || !strings.Contains(err.Error(), "src/other/main.sbas") {
		t.Errorf("ambiguous: %v", err)
	}
	if p, err := st.Locate("main.sbas:7", "src/other"); err != nil || p.File != "src/other/main.sbas" {
		t.Errorf("source folder first: %+v %v", p, err)
	}
	if _, err := st.Locate("nothing.sbas:7", ""); err == nil || !strings.Contains(err.Error(), "project root") || !strings.Contains(err.Error(), "src/game/main.sbas") {
		t.Errorf("no match: %v", err)
	}
	delete(st.keys, "src/other/main.sbas")
	delete(st.cells, "src/other/main.sbas")

	// SUBs: name, case, file:name, entry and exit
	in, err := st.FindSub("INNER", "")
	if err != nil || in.Line != 6 || in.End != 8 {
		t.Fatalf("inner: %+v %v", in, err)
	}
	if _, err := st.FindSub("game/main.sbas:inner", ""); err != nil {
		t.Errorf("file:name: %v", err)
	}
	if _, err := st.FindSub("nope", ""); err == nil || !strings.Contains(err.Error(), "inner, outer") {
		t.Errorf("unknown sub: %v", err)
	}
	entry, err1 := st.SubEntry(in)
	exit, err2 := st.SubExit(in)
	if err1 != nil || err2 != nil || entry.Line != 7 || entry.Number != want || exit.Line != 8 || exit.Number < entry.Number {
		t.Errorf("entry %+v %v exit %+v %v", entry, err1, exit, err2)
	}
}

// A jump back makes BASIC V2 search from the first line of the program; a
// jump forward and a FOR ... NEXT do not count.
func TestBackJumpsBAS(t *testing.T) {
	var sb strings.Builder
	for n := 10; n <= 3000; n += 10 {
		switch n {
		case 2500:
			sb.WriteString("2500 k=k+1:ifk<9then2000\r\n")
		case 2900:
			sb.WriteString("2900 goto 2990\r\n")
		case 2990:
			sb.WriteString("2990 print\"goto 10\":rem goto 10\r\n")
		case 3000:
			sb.WriteString("3000 onkgoto10,20,3000:data 5:gosub 40\r\n")
		default:
			sb.WriteString(itoa(n) + " x=x+1\r\n")
		}
	}
	st := FromBAS([]byte(sb.String()), "a.bas", nil, 0)
	at := func(n int) Line {
		i, ok := st.LineIndex(n)
		if !ok {
			t.Fatalf("no line %d", n)
		}
		return st.Lines[i]
	}
	b := at(2500).Back
	// Line 2000 is the 200th line: the search looks at 200 lines.
	if b == nil || b.To != 2000 || b.Lines != 200 || b.Cycles != 200*basic.ScanLineCycles {
		t.Errorf("line 2500: %+v", b)
	}
	if at(2900).Back != nil || at(2990).Back != nil {
		t.Errorf("forward goto or text counted: %+v %+v", at(2900).Back, at(2990).Back)
	}
	// ON ... GOTO 10,20,3000 and GOSUB 40: the worst is 3000 itself (a jump
	// to the same line searches from the start), 300 lines.
	if b := at(3000).Back; b == nil || b.To != 3000 || b.Lines != 300 {
		t.Errorf("line 3000: %+v", b)
	}
	if c := st.Cell("a.bas", 249); c.Back == nil || c.Back.Lines != 200 {
		t.Errorf("cell %+v", c)
	}
	if at(10).Back != nil {
		t.Errorf("line 10 has a jump back: %+v", at(10).Back)
	}
}

func TestBackJumpsSBAS(t *testing.T) {
	src := "#pack off\n" + strings.Repeat("poke 53280, 1\n", 250) + "do\nk = k + 1\nloop until k > 9\nend\n"
	res, _ := sbasic.Compile([]byte(src), sbasic.Options{Path: "main.sbas"})
	st := FromSBAS(&res, 0, func(f string) (string, bool) { return f, true })
	found := 0
	for _, l := range st.Lines {
		if l.Back != nil {
			found++
			if l.Back.Lines != 251 || l.Back.Cycles != 251*basic.ScanLineCycles {
				t.Errorf("line %d: %+v", l.Number, l.Back)
			}
		}
	}
	if found != 1 {
		t.Errorf("%d lines with a jump back", found)
	}
}

func TestBackJumpToSameLine(t *testing.T) {
	st := FromBAS([]byte("10 goto 10\r\n"), "a.bas", nil, 0)
	if b := st.Lines[0].Back; b == nil || b.Lines != 1 {
		t.Errorf("%+v", b)
	}
}

// A define with no const in the source folds like a const: the release
// program has no debug line.
func TestComputeImplicitDefine(t *testing.T) {
	data := []byte("if debug then print \"dbg\"\nprint \"hi\"\n")
	dbg, _ := Compute(Source{Structured: true, Path: "m.sbas", Data: data, Defines: map[string]int64{"debug": 1}})
	rel, _ := Compute(Source{Structured: true, Path: "m.sbas", Data: data, Defines: map[string]int64{"debug": 0}})
	if dbg == nil || rel == nil || len(rel.Lines) == 0 || rel.Lines[0].Bytes >= dbg.Lines[0].Bytes {
		t.Fatalf("debug %+v release %+v", dbg, rel)
	}
}
