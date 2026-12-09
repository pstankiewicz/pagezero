package build

import (
	"bytes"
	"context"
	"os"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// The built-in assembler takes the 65C02 instructions in an X16 project
// without a !cpu line, and the opcodes are the 65C02's.
func TestX16BuiltinAssembler65C02(t *testing.T) {
	src := "        * = $0801\n        !byte $0b,$08,$01,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n        stz $02\n        bra *\n"
	p := newProject(t, "machine = \"x16\"\n[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": src})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Tool != "zpasm" {
		t.Fatalf("result %+v", res)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(prg, []byte{0x64, 0x02, 0x80, 0xFE}) {
		t.Fatalf("prg % x", prg)
	}
	// The same source in a C64 project is an error: STZ is no 6502 word.
	c64 := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": src})
	if res, err := Build(context.Background(), c64, "main", Options{Settings: settings.Default(), Programs: &toolchain.Programs{}}); err != nil || res.OK {
		t.Fatalf("c64: %v %+v", err, res)
	}
}

// cc65 builds C for the X16 with its cx16 target, when it is installed:
// cx16.h is found and the program loads at $0801.
func TestRealCC65X16(t *testing.T) {
	s := settings.Default()
	pr := ResolvePrograms(s)
	if toolchain.CheckCompiler(toolchain.CC65, pr) != nil {
		t.Skip("cc65 is not installed")
	}
	main := "#include <cx16.h>\n#include <conio.h>\n\nint main(void)\n{\n\tVERA.control = 0;\n\tcputs(\"hello\");\n\treturn 0;\n}\n"
	p := newProject(t, "machine = \"x16\"\n[[targets]]\nlanguage = \"c\"\nsources = [\"main.c\"]\n", map[string]string{"main.c": main})
	res, err := Build(context.Background(), p, "main", Options{Settings: s, Trusted: true, Profile: "debug"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.LoadAddress != 0x0801 {
		t.Fatalf("result %+v\n%s", res.Diagnostics, res.ToolOutput)
	}
}
