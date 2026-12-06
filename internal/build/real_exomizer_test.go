package build

import (
	"context"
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
	src := "!to \"x\",cbm\n* = $0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,0,0,0\nstart\n" +
		strings.Repeat("  lda #$01\n  sta $d020\n  lda #$02\n  sta $d021\n", 80) + "  rts\n"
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
