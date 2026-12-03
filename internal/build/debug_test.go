package build

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"pagezero/internal/settings"
)

// debugLine returns the "file:line" the address map gives for addr.
func debugLine(t *testing.T, res *Result, addr uint16) string {
	t.Helper()
	if res.Debug == nil {
		t.Fatal("no debug info")
	}
	l, ok := res.Debug.LineAt(addr)
	if !ok {
		return "-"
	}
	return l.File + ":" + strconv.Itoa(l.Line)
}

func TestBuildDebugInfoACME(t *testing.T) {
	needTool(t, "acme")
	p := newProject(t, "[[targets]]\nsources = [\"src/main.asm\"]\n", map[string]string{
		"src/main.asm": "* = $0801\nstart  lda #1\n  jsr sub\n  rts\n!source \"lib.asm\"\n",
		"src/lib.asm":  "sub  sta $d020\n  rts\n",
	})
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default()})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v\n%s", err, res, res.ToolOutput)
	}
	if len(res.Debug.Warnings) != 0 {
		t.Errorf("warnings: %v", res.Debug.Warnings)
	}
	if s, ok := res.Debug.Lookup("sub"); !ok || s.Addr != 0x0807 {
		t.Fatalf("sub: %+v %v", s, ok)
	}
	if got := debugLine(t, res, 0x0801); got != "src/main.asm:2" {
		t.Errorf("0801: %s", got)
	}
	if got := debugLine(t, res, 0x0807); got != "src/lib.asm:1" { // an include: the path is project-relative
		t.Errorf("0808: %s", got)
	}
	if got := res.Debug.AddrsOf("src/main.asm", 3); len(got) != 1 || got[0].Start != 0x0803 {
		t.Errorf("AddrsOf: %v", got)
	}
}

func TestBuildDebugInfoTass64AndFailure(t *testing.T) {
	needTool(t, "64tass")
	p := newProject(t, "[[targets]]\nsources = [\"main.tas\"]\n", map[string]string{
		"main.tas": "  .cpu \"6502\"\n" + goodSrc,
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v\n%s", err, res, res.ToolOutput)
	}
	if got := debugLine(t, res, 0x0801); got != "main.tas:3" { // the "* = $0801" line has no code
		t.Errorf("0801: %s", got)
	}
	if got := debugLine(t, res, 0x0803); got != "main.tas:4" { // sta $d020
		t.Errorf("0803: %s", got)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "main.tas"), []byte("  lda #\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Build(context.Background(), p, "main", Options{})
	if err != nil || res.OK || res.Debug != nil {
		t.Fatalf("a failed build has debug info: %v %+v", err, res)
	}
}

func TestBuildDebugInfoCA65(t *testing.T) {
	needTool(t, "ca65")
	needTool(t, "ld65")
	p := newProject(t, "[[targets]]\nassembler = \"ca65\"\nsources = [\"main.s\", \"util.s\"]\n", map[string]string{
		"main.s": ".import util\n.segment \"CODE\"\n  jsr util\n  rts\n",
		"util.s": ".export util\n.segment \"CODE\"\nutil: lda #1\n  rts\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v\n%s", err, res, res.ToolOutput)
	}
	s, ok := res.Debug.Lookup("util")
	if !ok {
		t.Fatalf("no util label; warnings %v", res.Debug.Warnings)
	}
	if got := debugLine(t, res, s.Addr); got != "util.s:3" {
		t.Errorf("util: %s", got)
	}
	// library modules named in the debug file are not in the project: no lines
	for _, f := range res.Debug.Files() {
		if f != "main.s" && f != "util.s" {
			t.Errorf("file %q in the debug info", f)
		}
	}
	res, err = Build(context.Background(), p, "main", Options{Profile: "release"})
	if err != nil || !res.OK || res.Debug == nil || len(res.Debug.Warnings) != 0 {
		t.Fatalf("release: %v %+v", err, res)
	}
	if _, ok := res.Debug.Lookup("util"); !ok { // labels come with every profile
		t.Error("no labels in a release build")
	}
}
