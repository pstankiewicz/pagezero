package zpasm

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// peakHeap runs f while sampling HeapInuse in a goroutine and returns the
// highest value seen minus the heap in use before f started.
func peakHeap(f func()) uint64 {
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	stop := make(chan struct{})
	done := make(chan uint64)
	go func() {
		var peak uint64
		var ms runtime.MemStats
		for {
			select {
			case <-stop:
				done <- peak
				return
			default:
			}
			runtime.ReadMemStats(&ms)
			if ms.HeapInuse > peak {
				peak = ms.HeapInuse
			}
			runtime.Gosched()
		}
	}()
	f()
	close(stop)
	peak := <-done
	if peak < base.HeapInuse {
		return 0
	}
	return peak - base.HeapInuse
}

// bigSourceMem builds a source of about size bytes. Unlike bigSource it
// stays within the 64 KB address space: most of it is comments and constants,
// like in real code.
func bigSourceMem(d Dialect, size int) string {
	var sb strings.Builder
	acme := d == ACME
	byteD, wordD, textD, fillD := ".byte", ".word", ".text", ".fill"
	macroDef, macroEnd, call := "mix .macro v", "\t.endm", "\t#mix "
	loopStart, loopEnd := "\t.rept 4", "\t.endrept"
	pcSet := "* = $0801\n"
	if acme {
		byteD, wordD, textD, fillD = "!byte", "!word", "!text", "!fill"
		macroDef, macroEnd, call = "!macro mix .v {", "}", "\t+mix "
		loopStart, loopEnd = "\t!for i, 1, 4 {", "\t}"
	}
	sb.WriteString(pcSet)
	if acme {
		sb.WriteString(macroDef + "\n\tlda #.v\n\tsta $d020\n\tldx .v\n" + macroEnd + "\n")
	} else {
		sb.WriteString(macroDef + "\n\tlda #\\v\n\tsta $d020\n\tldx \\v\n" + macroEnd + "\n")
	}
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&sb, "zpvar%d = $%02x\n", i, 0x40+i)
	}
	// about a quarter of the source emits code: a 64 KB program cannot hold more
	full := size / 4 / 330
	for blk := 0; sb.Len() < size; blk++ {
		if blk >= full {
			// cold block: comments, constants and labels only, no output
			for i := 0; i < 6; i++ {
				fmt.Fprintf(&sb, "; documentation line %d of block %d: what this part of the program does\n", i, blk)
			}
			for i := 0; i < 4; i++ {
				fmt.Fprintf(&sb, "CONST_%d_%d = $%04x + %d ; offset\n", blk, i, 0x400+i, i*2)
			}
			fmt.Fprintf(&sb, "label_%d = routine0 + %d\n\n", blk, blk&255)
			continue
		}
		fmt.Fprintf(&sb, "; routine %d: clears the screen line and waits for the raster\n", blk)
		fmt.Fprintf(&sb, "SCREEN_OFFSET_%d = $%04x ; constant used by the routine\n\n", blk, 0x400+blk&0x3ff)
		fmt.Fprintf(&sb, "routine%d\n", blk)
		fmt.Fprintf(&sb, "\tldx #%d\n", blk&255)
		sb.WriteString("-\tlda table,x\t\t; fetch\n\tsta $0400,x\n\tdex\n\tbne -\n")
		fmt.Fprintf(&sb, "\tjsr routine%d\n", blk+1)
		fmt.Fprintf(&sb, "\tlda zpvar%d\n\tsta (zpvar%d),y\n", blk&7, blk&7)
		sb.WriteString(call + "5\n")
		sb.WriteString(loopStart + "\n\tnop\n\tinx\n" + loopEnd + "\n")
		fmt.Fprintf(&sb, "\t%s %d, $%02x, <routine%d, >routine%d\n", byteD, blk&127, blk&255, blk, blk)
		fmt.Fprintf(&sb, "\t%s routine%d, table\n", wordD, blk)
		fmt.Fprintf(&sb, "\t%s \"block %d\"\n", textD, blk)
		sb.WriteString("\tbeq +\n\tinc $d021\n+\trts\n")
	}
	fmt.Fprintf(&sb, "routine%d rts\n", full)
	sb.WriteString("table\n")
	fmt.Fprintf(&sb, "\t%s 256, 1\n", fillD)
	return sb.String()
}

func benchSized(b *testing.B, d Dialect, size int) {
	src := bigSourceMem(d, size)
	opt := Options{Dialect: d, Entry: "main.asm", Files: MapSource{"main.asm": src}}
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if r := Assemble(opt); !r.OK() {
			b.Fatal(diagText(r))
		}
	}
}

func BenchmarkAssemble300KACME(b *testing.B) { benchSized(b, ACME, 300<<10) }
func BenchmarkAssemble300KTass(b *testing.B) { benchSized(b, Tass64, 300<<10) }
func BenchmarkAssemble1MACME(b *testing.B)   { benchSized(b, ACME, 1<<20) }
func BenchmarkAssemble1MTass(b *testing.B)   { benchSized(b, Tass64, 1<<20) }

// BenchmarkAssembleDense is a code-dense source: every block emits bytes, so
// it is the worst case for the memory per source byte (the program must still
// fit into 64 KB, which limits the size).
func BenchmarkAssembleDense(b *testing.B) {
	for _, d := range []Dialect{ACME, Tass64} {
		src := bigSource(d, 12000)
		opt := Options{Dialect: d, Entry: "main.asm", Files: MapSource{"main.asm": src}}
		b.Run(d.String(), func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if r := Assemble(opt); !r.OK() {
					b.Fatal(diagText(r))
				}
			}
		})
	}
}

// TestPeakHeap checks that assembling a large source keeps the live heap
// small: the editor assembles on every edit and the app has a RAM budget.
// It was 36 MB before the tokens, statements and items were packed.
func TestPeakHeap(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		src := bigSourceMem(d, 1<<20)
		opt := Options{Dialect: d, Entry: "main.asm", Files: MapSource{"main.asm": src}}
		var r *Result
		peak := peakHeap(func() { r = Assemble(opt) })
		if !r.OK() {
			t.Fatal(diagText(r))
		}
		t.Logf("%s: source %d KB, peak heap growth %.1f MB, items %d, passes %d", d, len(src)>>10, float64(peak)/(1<<20), len(r.Items), r.Passes)
		if peak > uint64(18<<20)*uint64(speedFactor) {
			t.Errorf("%s: peak heap %d MB, want at most 18 MB", d, peak>>20)
		}
		runtime.KeepAlive(r)
	}
}
