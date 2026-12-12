package zpasm

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// bigSource builds an assembler source of about n lines that uses what real
// programs use: labels, forward references, macros, loops, data, local and
// anonymous labels.
func bigSource(d Dialect, n int) string {
	var sb strings.Builder
	acme := d == ACME
	byteD, wordD, textD := ".byte", ".word", ".text"
	macroDef, macroEnd, call := "mix .macro v", "\t.endm", "\t#mix "
	loopStart, loopEnd := "\t.rept 4", "\t.endrept"
	if acme {
		byteD, wordD, textD = "!byte", "!word", "!text"
		macroDef, macroEnd, call = "!macro mix .v {", "}", "\t+mix "
		loopStart, loopEnd = "\t!for i, 1, 4 {", "\t}"
	}
	sb.WriteString("* = $0801\n")
	if acme {
		sb.WriteString(macroDef + "\n\tlda #.v\n\tsta $d020\n\tldx .v\n" + macroEnd + "\n")
	} else {
		sb.WriteString(macroDef + "\n\tlda #\\v\n\tsta $d020\n\tldx \\v\n" + macroEnd + "\n")
	}
	lines := 0
	for blk := 0; lines < n; blk++ {
		fmt.Fprintf(&sb, "routine%d\n", blk)
		fmt.Fprintf(&sb, "\tldx #%d\n", blk&255)
		sb.WriteString("-\tlda table,x\n\tsta $0400,x\n\tdex\n\tbne -\n")
		fmt.Fprintf(&sb, "\tjsr routine%d\n", blk+1)
		fmt.Fprintf(&sb, "\tlda zpvar%d\n\tsta (zpvar%d),y\n", blk&7, blk&7)
		sb.WriteString(call + "5\n")
		sb.WriteString(loopStart + "\n\tnop\n\tinx\n" + loopEnd + "\n")
		fmt.Fprintf(&sb, "\t%s %d, $%02x, <routine%d, >routine%d\n", byteD, blk&127, blk&255, blk, blk)
		fmt.Fprintf(&sb, "\t%s routine%d, table\n", wordD, blk)
		fmt.Fprintf(&sb, "\t%s \"block %d\"\n", textD, blk)
		sb.WriteString("\tbeq +\n\tinc $d021\n+\trts\n")
		lines += 20
	}
	fmt.Fprintf(&sb, "routine%d rts\n", lines/20)
	sb.WriteString("table\n")
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&sb, "zpvar%d = $%02x\n", i, 0x40+i)
	}
	if acme {
		sb.WriteString("\t!fill 256, 1\n")
	} else {
		sb.WriteString("\t.fill 256, 1\n")
	}
	return sb.String()
}

func benchSource(b testing.TB, d Dialect, n int) (string, int) {
	src := bigSource(d, n)
	return src, strings.Count(src, "\n")
}

func BenchmarkAssemble5000ACME(b *testing.B) {
	src, lines := benchSource(b, ACME, 5000)
	b.ReportMetric(float64(lines), "lines")
	opt := Options{Dialect: ACME, Entry: "main.asm", Files: MapSource{"main.asm": src}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if r := Assemble(opt); !r.OK() {
			b.Fatal(diagText(r))
		}
	}
}

func BenchmarkAssemble5000Tass(b *testing.B) {
	src, lines := benchSource(b, Tass64, 5000)
	b.ReportMetric(float64(lines), "lines")
	opt := Options{Dialect: Tass64, Entry: "main.asm", Files: MapSource{"main.asm": src}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if r := Assemble(opt); !r.OK() {
			b.Fatal(diagText(r))
		}
	}
}

// TestAssembleSpeed checks the budget of the editor: a source of 5000 lines
// assembles in well under 50 ms. The limit here is generous (the best of
// several runs must stay under 50 ms) so that a loaded CI machine does not
// make the test flaky; the benchmark shows the real figure.
func TestAssembleSpeed(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		src, lines := benchSource(t, d, 5000)
		if lines < 5000 {
			t.Fatalf("source has %d lines", lines)
		}
		opt := Options{Dialect: d, Entry: "main.asm", Files: MapSource{"main.asm": src}}
		best := time.Hour
		var passes int
		for i := 0; i < 5; i++ {
			start := time.Now()
			r := Assemble(opt)
			el := time.Since(start)
			if !r.OK() {
				t.Fatalf("%s: %s", d, diagText(r))
			}
			passes = r.Passes
			if el < best {
				best = el
			}
		}
		t.Logf("%s: %d lines, %d passes, best %v", d, lines, passes, best)
		if best > 50*time.Millisecond*speedFactor {
			t.Errorf("%s: %v for %d lines, want under 50ms", d, best, lines)
		}
	}
}

// TestLinear checks that doubling the source does not more than about
// double the time (no quadratic algorithm). A loaded machine can stretch one
// measurement, so each size takes the best of many runs and a failed ratio is
// measured again: a quadratic algorithm fails every attempt (about 16x for 4x
// the lines), a noisy neighbour does not.
func TestLinear(t *testing.T) {
	measure := func(d Dialect, n int) time.Duration {
		src, _ := benchSource(t, d, n)
		opt := Options{Dialect: d, Entry: "main.asm", Files: MapSource{"main.asm": src}}
		best := time.Hour
		for i := 0; i < 9; i++ {
			start := time.Now()
			if r := Assemble(opt); !r.OK() {
				t.Fatal(diagText(r))
			}
			if el := time.Since(start); el < best {
				best = el
			}
		}
		return best
	}
	for _, d := range []Dialect{ACME, Tass64} {
		const attempts = 4
		for try := 1; ; try++ {
			small, big := measure(d, 2000), measure(d, 8000)
			t.Logf("%s: 2000 lines %v, 8000 lines %v (attempt %d)", d, small, big, try)
			// 4 times the lines: linear is 4x; allow 10x for noise
			if big <= 10*small+5*time.Millisecond*speedFactor {
				break
			}
			if try == attempts {
				t.Errorf("%s: 8000 lines take %v against %v for 2000: not linear", d, big, small)
				break
			}
		}
	}
}
