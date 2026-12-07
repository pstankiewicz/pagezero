package build

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/settings"
)

// TestRealExomizer packs a program with the real exomizer. It runs only when
// PAGEZERO_EXOMIZER names the exomizer program (an absolute path); it is not
// part of the default run.
func TestRealExomizer(t *testing.T) {
	exe := os.Getenv("PAGEZERO_EXOMIZER")
	if exe == "" {
		t.Skip("PAGEZERO_EXOMIZER is not set")
	}
	src := "* = $0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,0,0,0\nstart\n  lda #$01\n  sta $d020\n  rts\n" + compressibleData()
	for _, extra := range []string{"pack_start = 2061\n", ""} {
		p := newProject(t, "[[targets]]\nname = \"main\"\nassembler = \"zpasm-acme\"\nsources = [\"main.asm\"]\npack = \"exomizer\"\n"+extra,
			map[string]string{"main.asm": src})
		s := settings.Default()
		s.Tools.Exomizer = exe
		res, err := Build(context.Background(), p, "main", Options{Settings: s})
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK {
			t.Fatalf("build failed: %+v\n%s", res.Diagnostics, res.ToolOutput)
		}
		if res.PackTool != "exomizer" || res.PackedFrom == 0 || res.PackedTo == 0 || res.PackedTo >= res.PackedFrom {
			t.Fatalf("packing did not shrink the program: %d -> %d", res.PackedFrom, res.PackedTo)
		}
		data, err := os.ReadFile(res.Output)
		if err != nil {
			t.Fatal(err)
		}
		if res.LoadAddress != 0x0801 {
			t.Fatalf("the sfx program loads at $%04x, want $0801", res.LoadAddress)
		}
		if _, ok := basic.SysAddress(data); !ok {
			t.Fatalf("the sfx program has no SYS line: % x", data[:16])
		}
		t.Logf("packed %d -> %d bytes (%s)", res.PackedFrom, res.PackedTo, extra)
	}
}

// compressibleData returns assembler lines with 900 bytes of varied but
// compressible data (a fixed pseudo-random pick from a few values). Exomizer
// fails on perfectly repetitive input, so a test program must not be.
func compressibleData() string {
	vals := []int{0, 0, 0, 1, 2, 3, 0x20, 0x41, 0x42, 0xa9}
	var b strings.Builder
	x := uint32(12345)
	for line := 0; line < 60; line++ {
		b.WriteString("        !byte ")
		for i := 0; i < 15; i++ {
			x = x*1664525 + 1013904223
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "%d", vals[int(x>>24)%len(vals)])
		}
		b.WriteByte('\n')
	}
	return b.String()
}
