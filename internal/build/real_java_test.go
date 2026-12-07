package build

// Opt-in tests with the real KickAssembler and prog8c. They need Java:
//
//	PAGEZERO_KICKASS_JAR=/path/KickAss.jar PAGEZERO_PROG8C=/path/prog8c.jar \
//	JAVA_HOME=/path/jdk go test ./internal/build -run RealJava -v
//
// Each test is skipped when its jar is not named. Verified with KickAssembler
// 5.25 and prog8c 12.3.5 (Temurin 21, 64tass 1.60.3243).

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

func javaSettings(t *testing.T, env string) settings.Settings {
	t.Helper()
	jar := os.Getenv(env)
	if jar == "" {
		t.Skipf("set %s to run this test with the real tool", env)
	}
	s := settings.Default()
	if env == "PAGEZERO_KICKASS_JAR" {
		s.Tools.KickAssJar = jar
	} else {
		s.Tools.Prog8c = jar
	}
	if h := os.Getenv("JAVA_HOME"); h != "" {
		s.Tools.Java = filepath.Join(h, "bin", "java")
	}
	return s
}

const realKickToml = "[[targets]]\nassembler = \"kickass\"\nsources = [\"src/main.asm\"]\n"

const realKickMain = `// Synthetic test program
.import source "lib.asm"
BasicUpstart2(start)

* = $0810 "Code"
start:
        lda #$00
        sta $d020
        jsr clear
loop:
        inc $d021
        jmp loop

* = $0900 "Data"
table:
        .byte 1, 2, 3
`

const realKickLib = "clear:\n        ldx #0\n!l:     sta $0400,x\n        inx\n        bne !l-\n        rts\n"

func TestRealJavaKickAssembler(t *testing.T) {
	s := javaSettings(t, "PAGEZERO_KICKASS_JAR")
	p := newProject(t, realKickToml, map[string]string{"src/main.asm": realKickMain, "src/lib.asm": realKickLib})
	res, err := Build(context.Background(), p, "main", Options{Settings: s, Trusted: true, Profile: "debug"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("build failed: %+v\n%s", res.Diagnostics, res.ToolOutput)
	}
	if res.Tool != "kickass" || res.LoadAddress != 0x0801 {
		t.Errorf("tool %q load %#04x", res.Tool, res.LoadAddress)
	}
	if res.Debug == nil || len(res.Debug.Warnings) != 0 {
		t.Fatalf("debug info: %+v", res.Debug)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	// "lda #$00; sta $d020" is at $0810, line 7 and 8 of src/main.asm.
	for line, want := range map[int][]byte{7: {0xA9, 0x00}, 8: {0x8D, 0x20, 0xD0}, 11: {0xEE, 0x21, 0xD0}} {
		got := res.Debug.AddrsOf("src/main.asm", line)
		if len(got) != 1 {
			t.Fatalf("line %d: %v (lines %v)", line, got, res.Debug.LineRanges())
		}
		off := int(got[0].Start) - 0x0801 + 2
		if off < 2 || off+len(want) > len(prg) || !bytes.Equal(prg[off:off+len(want)], want) {
			t.Errorf("line %d at %04X: the program differs", line, got[0].Start)
		}
	}
	if got := res.Debug.AddrsOf("src/lib.asm", 3); len(got) != 1 || got[0].Start != 0x2002 {
		t.Errorf("lib.asm line 3: %v", got)
	}
	if s, ok := res.Debug.Lookup("loop"); !ok || s.Addr != 0x0818 {
		t.Errorf("loop: %v %v", s, ok)
	}
	if res.Debug.NumLines() == 0 {
		t.Error("no lines")
	}
}

func TestRealJavaKickAssemblerErrors(t *testing.T) {
	s := javaSettings(t, "PAGEZERO_KICKASS_JAR")
	files := map[string]string{
		"src/main.asm":    ".import source \"inc/lib.asm\"\nstart:\n  lda #1\n  jsr nowhere\n  rts\n",
		"src/inc/lib.asm": "x:\n  lda #$zz\n",
	}
	p := newProject(t, realKickToml, files)
	res, err := Build(context.Background(), p, "main", Options{Settings: s, Trusted: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatal("the build of a bad program passed")
	}
	got := map[string]bool{}
	for _, d := range res.Diagnostics {
		got[d.String()] = true
	}
	for _, want := range []string{
		"src/inc/lib.asm:2:8: error: Syntax error [kickass]",
		"src/main.asm:4:7: error: Unknown symbol 'nowhere' [kickass]",
	} {
		if !got[want] {
			t.Errorf("missing %q in %v", want, res.Diagnostics)
		}
	}
	// A single error comes only as a block with a position relative to the
	// folder of the main source.
	files["src/main.asm"] = "start:\n  jmp far\n"
	p = newProject(t, realKickToml, files)
	res, err = Build(context.Background(), p, "main", Options{Settings: s, Trusted: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].String() != "src/main.asm:2:7: error: Unknown symbol 'far' [kickass]" {
		t.Errorf("single error: %v", res.Diagnostics)
	}
}

func TestRealJavaProg8(t *testing.T) {
	s := javaSettings(t, "PAGEZERO_PROG8C")
	src := "%zeropage basicsafe\n\nmain {\n    sub start() {\n        @($d020) = 5\n        @($d021) = 6\n        helper.work()\n    }\n}\n\n" +
		"helper {\n    sub work() {\n        ubyte i\n        for i in 0 to 9 {\n            @($0400+i) = i\n        }\n    }\n}\n"
	p := newProject(t, prog8Toml, map[string]string{"src/main.p8": src})
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Debug == nil || len(res.Debug.Warnings) != 0 || len(res.Diagnostics) != 0 {
		t.Fatalf("build: ok=%v diags=%v debug=%+v\n%s", res.OK, res.Diagnostics, res.Debug, res.ToolOutput)
	}
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if res.LoadAddress != 0x0801 {
		t.Errorf("load address %#04x", res.LoadAddress)
	}
	for line, want := range map[int][]byte{5: {0xA9, 0x05, 0x8D, 0x20, 0xD0}, 6: {0xA9, 0x06, 0x8D, 0x21, 0xD0}} {
		got := res.Debug.AddrsOf("src/main.p8", line)
		if len(got) != 1 {
			t.Fatalf("line %d: %v (lines %v)", line, got, res.Debug.LineRanges())
		}
		off := int(got[0].Start) - 0x0801 + 2
		if off < 2 || off+len(want) > len(prg) || !bytes.Equal(prg[off:off+len(want)], want) {
			t.Errorf("line %d at %04X: the program differs", line, got[0].Start)
		}
	}
	for _, f := range res.Debug.Files() {
		if f != "src/main.p8" {
			t.Errorf("unexpected file %q", f)
		}
	}
}

func TestRealJavaProg8Errors(t *testing.T) {
	s := javaSettings(t, "PAGEZERO_PROG8C")
	src := "main {\n    sub start() {\n        ubyte x = 3\n        word w = x\n        x = w\n        goto nowhere\n    }\n}\n"
	p := newProject(t, prog8Toml, map[string]string{"src/main.p8": src})
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatal("the build of a bad program passed")
	}
	var lines []string
	for _, d := range res.Diagnostics {
		lines = append(lines, d.String())
	}
	all := strings.Join(lines, "\n")
	for _, want := range []string{
		"src/main.p8:5:13: error: cannot assign word to byte, maybe use msb() or lsb() [prog8c]",
		"src/main.p8:6:14: error: undefined symbol: nowhere [prog8c]",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	_ = toolchain.Prog8
}
