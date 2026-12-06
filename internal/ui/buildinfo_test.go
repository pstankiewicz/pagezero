package ui

import (
	"strings"
	"testing"

	"pagezero/internal/debuginfo"
)

// builtInfo is an address map as a build of another assembler or a compiler
// would leave it: lines of main.asm (KickAssembler, ca65, DASM style) and of
// game.c.
func builtInfo(t *testing.T, root string) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: root})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 2, Start: 0xC000, End: 0xC002})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 3, Start: 0xC002, End: 0xC005})
	b.AddLine(debuginfo.Line{File: "game.c", Line: 2, Start: 0xC100, End: 0xC110, Prio: 2})
	b.AddLine(debuginfo.Line{File: "game.c", Line: 2, Start: 0xC120, End: 0xC124, Prio: 2})
	return b.Info()
}

func TestGutterColumnsFromTheBuildForOtherAssemblersAndC(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm": "start\n\tlda #1\n\tsta $d020\n",
		"game.c":   "int main(void)\n{ return 0; }\n",
	}, "main.asm")
	// A project that names another assembler is not assembled live: the
	// cycles come from the text and the address from the build.
	h.s.infoOverride = builtInfo(t, h.s.ws.Project.Root)
	h.frame()
	if h.s.ed.Info == nil {
		t.Fatal("no info columns")
	}
	// zpasm has no snapshot yet or has one; either way the line must have an address.
	c := h.s.ed.Info(1)
	if !c.OK {
		t.Fatalf("lda line: %+v", c)
	}

	h.s.openPath(h.s.ws.Project.Root + "/game.c")
	h.frame()
	cur := h.s.fgroup().cur()
	if cur.ed.Info == nil {
		t.Fatal("a C file has no info columns")
	}
	if c := cur.ed.Info(1); !c.OK || c.Addr != 0xC100 || c.Bytes != 0x10+4 || c.Cycles != 0 {
		t.Errorf("C line 2: %+v", c)
	}
	if c := cur.ed.Info(0); c.OK {
		t.Errorf("a line without code has %+v", c)
	}
	// An edited buffer shows nothing: the lines may have moved.
	h.s.ed.SetCaret(0)
	h.typeText("// x\n")
	h.frame()
	if c := h.s.fgroup().cur().ed.Info(1); c.OK {
		t.Errorf("an edited file still shows %+v", c)
	}
}

func TestGoToAddressUsesTheBuildMap(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm": "start\n\tlda #1\n\tsta $d020\n",
		"game.c":   "int main(void)\n{ return 0; }\n",
	}, "main.asm")
	h.s.infoOverride = builtInfo(t, h.s.ws.Project.Root)
	h.s.gotoAddress("$c122")
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "game.c") {
		t.Fatalf("shown file %v (status %q)", cur, h.s.status)
	}
	if line, _ := cur.ed.Caret(); line != 1 {
		t.Errorf("caret on line %d, want 1", line)
	}
}

func TestInlayHintLabelAddressFromTheBuild(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm": "start\tlda #1\n\tsta $d020\n",
	}, "main.asm")
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: h.s.ws.Project.Root})
	b.AddSymbol(debuginfo.Symbol{Name: "start", Addr: 0xC000})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 1, Start: 0xC000, End: 0xC002})
	h.s.infoOverride = b.Info()
	h.frame()
	if got := h.s.ed.Inlay(0); got != "$C000" {
		t.Errorf("hint %q", got)
	}
}
