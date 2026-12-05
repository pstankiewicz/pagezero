package debuginfo

import (
	"strings"
	"testing"
)

// The files were written by KickAssembler 5.25 for testdata/real/
// kick_main.asm and kick_lib.asm (the folder is rewritten to /proj).
func TestKickRealDump(t *testing.T) {
	r := Resolver{Root: "/proj", FoldCase: true}
	text := readTestdata(t, "kick.dbg")
	in := parse(t, r, KickDebugDump, text)
	if len(in.Warnings) != 0 {
		t.Errorf("warnings: %v", in.Warnings)
	}
	// Line 7 of kick_main.asm is "lda #$00" at $0810. The BASIC stub comes from
	// KickAss.jar's own source and has no place in the project.
	if l, ok := in.LineAt(0x0810); !ok || l.File != "main.asm" || l.Line != 7 || l.Col != 9 {
		t.Errorf("$0810: %+v %v", l, ok)
	}
	if l, ok := in.LineAt(0x0818); !ok || l.File != "main.asm" || l.Line != 11 {
		t.Errorf("$0818: %+v %v", l, ok)
	}
	if l, ok := in.LineAt(0x2002); !ok || l.File != "lib.asm" || l.Line != 3 {
		t.Errorf("$2002: %+v %v", l, ok)
	}
	if l, ok := in.LineAt(0x0801); ok {
		t.Errorf("the BASIC stub should not map to a project line: %+v", l)
	}
	if got := in.AddrsOf("main.asm", 12); len(got) != 1 || got[0].Start != 0x081B || got[0].End != 0x081E {
		t.Errorf("line 12: %v", got)
	}
	for addr, want := range map[uint16]string{0x0801: "Basic", 0x0812: "Code", 0x0901: "Data", 0x2003: "Default"} {
		if s, ok := in.SegmentAt(addr); !ok || s.Name != want {
			t.Errorf("segment at %04X: %v %v, want %s", addr, s, ok, want)
		}
	}
	// The same file with Windows paths and CRLF.
	win := strings.ReplaceAll(strings.ReplaceAll(text, "/proj/", `C:\proj\`), "\n", "\r\n")
	wr := Resolver{Root: `C:\proj`, FoldCase: true}
	if w := parse(t, wr, KickDebugDump, win); w.NumLines() != in.NumLines() {
		t.Errorf("Windows paths: %d lines, want %d", w.NumLines(), in.NumLines())
	}
	// The VICE symbols (-vicesymbols): hex without leading zeros.
	syms := parse(t, r, VICELabels, readTestdata(t, "kick.vs"))
	for name, addr := range map[string]uint16{"start": 0x810, "loop": 0x818, "clear": 0x2000, "table": 0x900} {
		if s, ok := syms.Lookup(name); !ok || s.Addr != addr {
			t.Errorf("%s: %v %v", name, s, ok)
		}
	}
}
