package debuginfo

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The parsers read files that other programs wrote, so a hostile or broken
// file must not make them slow. These tests feed pathological input and
// check that the time grows with the size of the input and not faster.

// best returns the fastest of a few runs of f. A collection is forced before
// each run so garbage from the previous run is not charged to this one
// (noisy, busy machines such as a Docker VM made the large input look slow).
func best(f func()) time.Duration {
	var min time.Duration
	runs := 5
	if raceEnabled {
		runs = 2 // each run takes 30 times as long
	}
	for i := 0; i < runs; i++ {
		runtime.GC()
		start := time.Now()
		f()
		if d := time.Since(start); i == 0 || d < min {
			min = d
		}
	}
	return min
}

// slack widens the timing limits where the code runs slower for reasons that
// are not the parser's: the race detector slows it by 5 to 20 times, unevenly.
func slack() time.Duration {
	if raceEnabled {
		return 5
	}
	return 1
}

// attempts is how often a timing check may run. A check passes as soon as one
// attempt is within its limits: a machine under load makes single runs slow
// at random, but a quadratic parser is over the limit in every attempt.
const attempts = 4

// withinLimits runs check up to attempts times and returns the message of the
// last failure, or "" when an attempt passed.
func withinLimits(check func() string) string {
	msg := ""
	for i := 0; i < attempts; i++ {
		if msg = check(); msg == "" {
			return ""
		}
	}
	return msg
}

// allocated returns the bytes f allocates. Unlike a clock it does not change
// with the load of the machine, so it is the primary check: a parser that
// copies its data again for every line (the usual way to be quadratic) shows
// here exactly.
func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// linear runs parse on gen(n) and gen(8n) and fails when the larger input
// allocates much more than 8 times as much, or takes much more than 8 times
// longer (a quadratic parser allocates or takes 64 times). The time limit is
// wide, because even a linear parser slows down on larger input (caches, the
// collector, the sort of the ranges), by up to 3.5 times under the race
// detector, which makes it measure this the worst.
func linear(t *testing.T, name string, n int, gen func(n int) []byte, parse func(data []byte)) {
	t.Helper()
	small, big := gen(n), gen(8*n)
	a1 := allocated(func() { parse(small) })
	a8 := allocated(func() { parse(big) })
	t.Logf("%s: allocated %d bytes for %d bytes of input, %d for %d", name, a1, len(small), a8, len(big))
	if a8 > 12*a1+1<<20 {
		t.Errorf("%s: 8 times the input allocated %d bytes against %d: not linear", name, a8, a1)
	}
	msg := withinLimits(func() string {
		d1 := best(func() { parse(small) })
		d8 := best(func() { parse(big) })
		t.Logf("%s: %d bytes in %v, %d bytes in %v", name, len(small), d1, len(big), d8)
		if d8 > 44*d1+20*time.Millisecond*slack() {
			return fmt.Sprintf("%s: 8 times the input took %v against %v: not linear", name, d8, d1)
		}
		if d8 > 5*time.Second*slack() {
			return fmt.Sprintf("%s: %v for %d bytes", name, d8, len(big))
		}
		return ""
	})
	if msg != "" {
		t.Error(msg)
	}
}

func parser(f Format) func([]byte) {
	return func(data []byte) {
		b := NewBuilder(Resolver{Root: "/proj"})
		b.Parse(f, data)
		b.Info()
	}
}

func TestManyLinesAreLinear(t *testing.T) {
	linear(t, "ACME report", 1<<14, func(n int) []byte {
		var sb strings.Builder
		sb.WriteString("; ******** Source: a.asm\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "%6d  %04x a901             lda #1\n", i+1, i&0xFFFF)
		}
		return []byte(sb.String())
	}, parser(ACMEReport))

	linear(t, "64tass listing", 1<<14, func(n int) []byte {
		var sb strings.Builder
		sb.WriteString(":1\t;******  Processing input file: a.asm\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "%d\t.%04x\ta9 01\tlda #$01\tlda #1\n", i+1, i&0xFFFF)
		}
		return []byte(sb.String())
	}, parser(Tass64Listing))

	linear(t, "VICE labels", 1<<14, func(n int) []byte {
		var sb strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "al C:%04x .label%d\n", i&0xFFFF, i)
		}
		return []byte(sb.String())
	}, parser(VICELabels))

	linear(t, "ld65 debug file", 1<<13, func(n int) []byte {
		var sb strings.Builder
		sb.WriteString("file\tid=0,name=\"a.c\",size=1,mtime=0x0,mod=0\nseg\tid=0,name=\"CODE\",start=0x000800,size=0xF000,addrsize=absolute,type=ro\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "span\tid=%d,seg=0,start=%d,size=1\n", i, i%0xF000)
			fmt.Fprintf(&sb, "line\tid=%d,file=0,line=%d,type=1,span=%d\n", i, i+1, i)
			fmt.Fprintf(&sb, "sym\tid=%d,name=\"_s%d\",addrsize=absolute,size=1,scope=0,val=0x%x,seg=0,type=lab\n", i, i, 0x800+i%0xF000)
		}
		return []byte(sb.String())
	}, parser(Ld65DbgFile))

	linear(t, "KickAssembler dump", 1<<13, func(n int) []byte {
		var sb strings.Builder
		sb.WriteString("<C64debugger><Sources>\n0,/proj/a.asm\n</Sources><Segment name=\"Default\">\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "$%04x,$%04x,0,%d,1,%d,5\n", i&0xFFFF, i&0xFFFF, i+1, i+1)
		}
		sb.WriteString("</Segment></C64debugger>\n")
		return []byte(sb.String())
	}, parser(KickDebugDump))
}

func TestHugeLinesAreSkipped(t *testing.T) {
	size := 20 << 20
	if raceEnabled {
		size = 4 << 20 // still far over MaxLineLen
	}
	for _, f := range []Format{ACMEReport, Tass64Listing, VICELabels, Ld65DbgFile, KickDebugDump} {
		for _, pat := range []string{"a", " ", "=", ",", "<"} {
			data := []byte(strings.Repeat(pat, size))
			// What must hold always: nothing is made of the line, and it is
			// not copied. How long it takes is checked against a limit that
			// no linear parser misses and a quadratic one misses by minutes.
			var in *Info
			a := allocated(func() {
				b := NewBuilder(Resolver{Root: "/proj"})
				b.Parse(f, data)
			})
			if a > 16*uint64(len(data)) { // some copies of the input are fine, a copy per byte is not
				t.Errorf("%v with a %d MB line of %q allocated %d bytes", f, size>>20, pat, a)
			}
			msg := withinLimits(func() string {
				start := time.Now()
				b := NewBuilder(Resolver{Root: "/proj"})
				b.Parse(f, data)
				in = b.Info()
				if d := time.Since(start); d > 3*time.Second*slack() {
					return fmt.Sprintf("%v with a %d MB line of %q took %v", f, size>>20, pat, d)
				}
				return ""
			})
			if msg != "" {
				t.Error(msg)
			}
			if in.NumLines() != 0 || len(in.Symbols()) != 0 {
				t.Errorf("%v made data from a line of %q", f, pat)
			}
		}
	}
}

func TestLongLineJustUnderTheLimit(t *testing.T) {
	// A record at the longest length the parsers accept: a list of 10000 span
	// ids in one ld65 line.
	var sb strings.Builder
	sb.WriteString("file\tid=0,name=\"a.c\",size=1,mtime=0x0,mod=0\nseg\tid=0,name=\"CODE\",start=0x000800,size=0xF000,addrsize=absolute,type=ro\n")
	ids := make([]string, 0, 10000)
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&sb, "span\tid=%d,seg=0,start=%d,size=1\n", i, i)
		ids = append(ids, fmt.Sprint(i))
	}
	line := "line\tid=0,file=0,line=1,type=1,span=" + strings.Join(ids, "+")
	if len(line) >= MaxLineLen {
		t.Fatalf("test line is %d bytes", len(line))
	}
	sb.WriteString(line + "\n")
	b := NewBuilder(Resolver{Root: "/proj"})
	b.Parse(Ld65DbgFile, []byte(sb.String()))
	in := b.Info()
	if got := in.AddrsOf("a.c", 1); len(got) != 10000 {
		t.Errorf("%d ranges", len(got))
	}
	checkInfo(t, in)
}

func TestOverlappingRangesFlattenInLoglinearTime(t *testing.T) {
	build := func(n int, nested bool) *Info {
		b := NewBuilder(Resolver{Root: "/proj"})
		for i := 0; i < n; i++ {
			l := Line{File: "a.c", Line: i%100000 + 1, Start: 0, End: 0x10000, Prio: i % 3}
			if nested { // a staircase: every range inside the previous
				l.Start, l.End = uint32(i%0x8000), 0x10000-uint32(i%0x8000)
			}
			b.AddLine(l)
		}
		return b.Info()
	}
	for _, nested := range []bool{false, true} {
		n := 1 << 15
		msg := withinLimits(func() string {
			d1 := best(func() { build(n, nested) })
			d8 := best(func() { build(8*n, nested) })
			t.Logf("flatten nested=%v: %v, %v", nested, d1, d8)
			if d8 > 44*d1+20*time.Millisecond*slack() {
				return fmt.Sprintf("flatten nested=%v: 8 times the ranges took %v against %v", nested, d8, d1)
			}
			return ""
		})
		if msg != "" {
			t.Error(msg)
		}
	}
	checkInfo(t, build(1000, true))
}

func TestLimitsDropTheRest(t *testing.T) {
	b := NewBuilder(Resolver{Root: "/proj"})
	var sb bytes.Buffer
	for i := 0; i < 70000; i++ {
		fmt.Fprintf(&sb, "al C:%04x .l%d\n", i&0xFFFF, i)
	}
	b.Parse(VICELabels, sb.Bytes())
	if in := b.Info(); len(in.Symbols()) != 70000 {
		t.Errorf("%d symbols", len(in.Symbols()))
	}
	// distinct files over MaxFiles are dropped with one warning
	b = NewBuilder(Resolver{Root: "/proj"})
	for i := 0; i < MaxFiles+10; i++ {
		b.AddLine(Line{File: fmt.Sprintf("f%d.asm", i), Line: 1, Start: uint32(i & 0xFFFF), End: uint32(i&0xFFFF) + 1})
	}
	in := b.Info()
	if len(in.Files()) != MaxFiles || len(in.Warnings) != 1 {
		t.Errorf("%d files, warnings %v", len(in.Files()), in.Warnings)
	}
}
