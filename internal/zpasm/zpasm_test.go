package zpasm

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
)

func asmFiles(t *testing.T, d Dialect, files MapSource) *Result {
	t.Helper()
	return Assemble(Options{Dialect: d, Entry: "main.asm", Files: files})
}

func one(t *testing.T, d Dialect, src string) *Result {
	t.Helper()
	return asmFiles(t, d, MapSource{"main.asm": src})
}

func mustOK(t *testing.T, r *Result) {
	t.Helper()
	if !r.OK() {
		t.Fatalf("errors:\n%s", diagText(r))
	}
}

func TestItemsCyclesAndExpansions(t *testing.T) {
	src := strings.Join([]string{
		"!macro twice .v {", // 1
		"  lda #.v",         // 2
		"  sta $d020,x",     // 3
		"}",                 // 4
		"* = $1000",         // 5
		"  +twice 1",        // 6
		"  +twice 2",        // 7
		"  bne *",           // 8
		"!for i, 0, 1 {",    // 9
		"  !byte i",         // 10
		"}",                 // 11
	}, "\n") + "\n"
	r := one(t, ACME, src)
	mustOK(t, r)
	if len(r.Items) != 7 {
		t.Fatalf("items = %d, want 7", len(r.Items))
	}
	// line 2 expanded twice, with the macro call as the expansion
	it := r.ItemsAt("main.asm", 2)
	if len(it) != 2 {
		t.Fatalf("line 2 has %d items", len(it))
	}
	if it[0].Addr != 0x1000 || it[1].Addr != 0x1005 {
		t.Fatalf("addresses %x %x", it[0].Addr, it[1].Addr)
	}
	if !bytes.Equal(it[1].Bytes, []byte{0xa9, 2}) || it[1].Cycles != 2 || it[1].CyclesText() != "2" {
		t.Fatalf("item = %+v", it[1])
	}
	if e := it[1].Exp; e == nil || e.Kind != "macro" || e.Name != "twice" || e.Line != 7 || e.File != "main.asm" {
		t.Fatalf("expansion = %+v", e)
	}
	if d := it[0].Describe(); d != "macro twice (main.asm:6)" {
		t.Fatalf("Describe = %q", d)
	}
	sta := r.ItemsAt("main.asm", 3)[0]
	if sta.Cycles != 5 || sta.Extra != m6502.ExtraNone || sta.CyclesText() != "5" || sta.Mnemonic != "STA" {
		t.Fatalf("sta = %+v", sta)
	}
	bne := r.ItemsAt("main.asm", 8)[0]
	if bne.CyclesText() != "2+" || bne.Extra != m6502.ExtraBranch || !bytes.Equal(bne.Bytes, []byte{0xd0, 0xfe}) {
		t.Fatalf("bne = %+v", bne)
	}
	loop := r.ItemsAt("main.asm", 10)
	if len(loop) != 2 || loop[1].Exp.Kind != "for" || loop[1].Exp.Iter != 1 || loop[1].Kind != ItemData {
		t.Fatalf("loop items = %+v", loop)
	}
	// page crossing indexed read
	r = one(t, ACME, "* = $1000\n lda $1000,x\n")
	if it := r.Items[0]; it.CyclesText() != "4+" || it.Extra != m6502.ExtraPage {
		t.Fatalf("lda abs,x = %+v", it)
	}
}

func TestCRLFSources(t *testing.T) {
	lf := "* = $c000\nstart lda #1\n  sta $d020 ; comment\n  jmp start\n!text \"hi\"\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	a := one(t, ACME, lf)
	b := one(t, ACME, crlf)
	mustOK(t, a)
	mustOK(t, b)
	if !bytes.Equal(a.PRG(), b.PRG()) {
		t.Fatal("CRLF source assembles differently")
	}
	// error positions are right with CRLF
	r := one(t, ACME, "* = $c000\r\n nop\r\n lda nothere\r\n")
	if r.OK() || r.Diagnostics[0].Line != 3 || r.Diagnostics[0].Col != 6 {
		t.Fatalf("diagnostics = %v", r.Diagnostics)
	}
	for _, src := range []string{"* = $c000\nlbl nop\n jmp lbl\n", "* = $c000\r\nlbl nop\r\n jmp lbl\r\n"} {
		r := one(t, Tass64, src)
		mustOK(t, r)
		if !bytes.Equal(r.Image(), []byte{0xea, 0x4c, 0x00, 0xc0}) {
			t.Fatalf("image = % x", r.Image())
		}
	}
}

func TestIncludePaths(t *testing.T) {
	files := MapSource{
		"main.asm":         "* = $1000\n!source \"sub\\inner.asm\"\n nop\n",
		"sub/inner.asm":    "!source \"..\\lib\\x.asm\"\n !byte 2\n",
		"lib/x.asm":        " !byte 1\n",
		"src/one.asm":      "* = $1000\n!source \"..\\lib\\x.asm\"\n",
		"deep/a/b/c.asm":   "!source \"../../up.asm\"\n",
		"deep/up.asm":      " !byte 7\n",
		"escape.asm":       "* = $1000\n!source \"..\\outside.asm\"\n",
		"escape2.asm":      "* = $1000\n!source \"sub/../../outside.asm\"\n",
		"abs.asm":          "* = $1000\n!source \"C:\\\\x.asm\"\n",
		"abs2.asm":         "* = $1000\n!source \"/etc/passwd\"\n",
		"tass/main.asm":    "* = $1000\n.include \"inc\\\\lib.asm\"\n",
		"tass/inc/lib.asm": ".byte 9\n",
	}
	r := Assemble(Options{Dialect: ACME, Entry: "main.asm", Files: files})
	mustOK(t, r)
	if !bytes.Equal(r.Image(), []byte{1, 2, 0xea}) {
		t.Fatalf("image = % x", r.Image())
	}
	// relative to the including file, the entry in a subfolder too
	r = Assemble(Options{Dialect: ACME, Entry: "src/one.asm", Files: files})
	mustOK(t, r)
	if !bytes.Equal(r.Image(), []byte{1}) {
		t.Fatalf("image = % x", r.Image())
	}
	r = Assemble(Options{Dialect: ACME, Entry: "deep/a/b/c.asm", Files: MapSource{"deep/a/b/c.asm": "* = $1000\n" + files["deep/a/b/c.asm"], "deep/up.asm": files["deep/up.asm"]}})
	mustOK(t, r)
	for _, name := range []string{"escape.asm", "escape2.asm", "abs.asm", "abs2.asm"} {
		r := Assemble(Options{Dialect: ACME, Entry: name, Files: files})
		if r.OK() {
			t.Fatalf("%s: include that leaves the project was accepted", name)
		}
		if d := r.Diagnostics[0]; d.Line != 2 || d.Col == 0 || d.File != name {
			t.Fatalf("%s: diagnostic = %+v", name, d)
		}
	}
	// 64tass dialect, backslash in the path
	r = Assemble(Options{Dialect: Tass64, Entry: "tass/main.asm", Files: files})
	mustOK(t, r)
	if !bytes.Equal(r.Image(), []byte{9}) {
		t.Fatalf("image = % x", r.Image())
	}
	// recursion is an error, not a hang
	r = one(t, ACME, "* = $1000\n!source \"main.asm\"\n")
	if r.OK() {
		t.Fatal("recursive include accepted")
	}
}

func TestDoesNotSettle(t *testing.T) {
	// The condition depends on a label after the block it controls: the
	// block is emitted when the label is below $100, and then the label is
	// $100. No stable answer exists.
	src := "* = $ff\n.if b < $100\n.byte 1\n.endif\nb .byte 2\n"
	r := one(t, Tass64, src)
	if r.OK() || !strings.Contains(r.Diagnostics[len(r.Diagnostics)-1].Message, "did not settle") {
		t.Fatalf("diagnostics = %v", r.Diagnostics)
	}
	if r.Passes != defaultMaxPasses {
		t.Fatalf("passes = %d", r.Passes)
	}
}

func TestForwardReferencePasses(t *testing.T) {
	// a chain of forward references settles; the zero page label shrinks
	// in 64tass and stays absolute in ACME
	src := "* = $1000\n lda a\na = b\nb = c\nc = $20\n"
	r := one(t, Tass64, src)
	mustOK(t, r)
	if !bytes.Equal(r.Image(), []byte{0xa5, 0x20}) {
		t.Fatalf("64tass image = % x", r.Image())
	}
	r = one(t, ACME, src)
	mustOK(t, r)
	if !bytes.Equal(r.Image(), []byte{0xad, 0x20, 0x00}) {
		t.Fatalf("acme image = % x", r.Image())
	}
	if r.Passes < 2 || r.Passes > 5 {
		t.Fatalf("passes = %d", r.Passes)
	}
	// no forward reference: one pass
	r = one(t, ACME, "* = $1000\nx = 5\n lda x\n")
	if r.Passes != 1 {
		t.Fatalf("passes = %d", r.Passes)
	}
}

func TestErrorPositions(t *testing.T) {
	cases := []struct {
		d         Dialect
		src       string
		line, col int
		msg       string
	}{
		{ACME, "* = $1000\n lda nothere\n", 2, 6, "not defined"},
		{ACME, "* = $1000\n!nope 1\n", 2, 1, "unknown directive"},
		{ACME, "* = $1000\n sta #1\n", 2, 2, "addressing mode"},
		{ACME, "* = $1000\n !byte 300\n", 2, 8, "does not fit"},
		{ACME, "* = $1000\n bne far\n!fill 200\nfar nop\n", 2, 6, "out of range"},
		{ACME, "* = $1000\n!if 1 {\n nop\n", 2, 1, "missing end"},
		{ACME, "* = $1000\n }\n", 2, 2, "unexpected"},
		{ACME, "* = $1000\n lda \"unterminated\n", 2, 6, "unterminated string"},
		{ACME, "* = $1000\n !source \"nothere.asm\"\n", 2, 10, "cannot read"},
		{ACME, "* = $1000\n+nomacro\n", 2, 2, "not defined"},
		{ACME, " nop\n", 1, 2, "start address"},
		{Tass64, "* = $1000\n .nope\n", 2, 2, "macro nope"},
		{Tass64, "* = $1000\n .section x\n", 2, 2, "does not support"},
		{Tass64, "* = $1000\n .byte 256\n", 2, 8, "does not fit"},
		{Tass64, "* = $1000\n lda #1 +\n", 2, 9, "missing operand"},
		{Tass64, "* = $1000\n .if 1\n nop\n", 2, 2, "missing end"},
		{Tass64, "* = $1000\n .endif\n", 2, 2, "unexpected"},
	}
	for _, c := range cases {
		r := one(t, c.d, c.src)
		if r.OK() {
			t.Errorf("%q: accepted", c.src)
			continue
		}
		var found bool
		for _, d := range r.Diagnostics {
			if d.Severity == SevError && strings.Contains(d.Message, c.msg) {
				found = true
				if d.File != "main.asm" || d.Line != c.line || d.Col != c.col {
					t.Errorf("%q: %s:%d:%d %s, want line %d col %d", c.src, d.File, d.Line, d.Col, d.Message, c.line, c.col)
				}
				break
			}
		}
		if !found {
			t.Errorf("%q: no error containing %q in %v", c.src, c.msg, r.Diagnostics)
		}
	}
}

func TestLabelsAndFiles(t *testing.T) {
	src := "* = $0810\nstart nop\n!zone z\n.local nop\nglobal2 = $d020\n"
	r := one(t, ACME, src)
	mustOK(t, r)
	vl := string(r.ViceLabels())
	if !strings.Contains(vl, "al C:0810 .start\n") || !strings.Contains(vl, "al C:d020 .global2\n") || strings.Contains(vl, "local") {
		t.Fatalf("vice labels:\n%s", vl)
	}
	var addr, con int
	for _, l := range r.Labels {
		if l.Name == "start" && l.Addr && l.Value == 0x810 {
			addr++
		}
		if l.Name == "global2" && !l.Addr {
			con++
		}
	}
	if addr != 1 || con != 1 {
		t.Fatalf("labels = %+v", r.Labels)
	}
	prg := r.PRG()
	if !bytes.Equal(prg, []byte{0x10, 0x08, 0xea, 0xea}) {
		t.Fatalf("prg = % x", prg)
	}
	if !bytes.Equal(r.Bin(), []byte{0xea, 0xea}) {
		t.Fatalf("bin = % x", r.Bin())
	}
}

func TestDefines(t *testing.T) {
	r := Assemble(Options{Dialect: ACME, Entry: "main.asm", Files: MapSource{"main.asm": "* = $1000\n!byte DEBUG\n"}, Defines: map[string]int64{"DEBUG": 7}})
	mustOK(t, r)
	if r.Image()[0] != 7 {
		t.Fatalf("image = % x", r.Image())
	}
}

// TestDebugFileRoundTrip writes the debug file and reads it back with the
// debuginfo loader: addresses map to the original lines, and lines inside
// macros and loops say which expansion they came from.
func TestDebugFileRoundTrip(t *testing.T) {
	src := strings.Join([]string{
		"!macro inc2 .a {", // 1
		"  inc .a",         // 2
		"  inc .a",         // 3
		"}",                // 4
		"* = $1000",        // 5
		"start +inc2 $fb",  // 6
		"  !for i, 0, 2 {", // 7
		"    !byte i",      // 8
		"  }",              // 9
		"  rts",            // 10
	}, "\n") + "\n"
	r := one(t, ACME, src)
	mustOK(t, r)
	data := r.DebugFile()
	if !strings.HasPrefix(string(data), DebugFileHeader+"\n") {
		t.Fatalf("debug file:\n%s", data)
	}
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj", Dir: "/proj"})
	b.Parse(debuginfo.ZPAsmDebug, data)
	b.Parse(debuginfo.VICELabels, r.ViceLabels())
	info := b.Info()
	if len(info.Warnings) != 0 {
		t.Fatalf("warnings: %v", info.Warnings)
	}
	loc, ok := info.LineAt(0x1002)
	if !ok || loc.File != "main.asm" || loc.Line != 3 || loc.Col != 3 || !strings.Contains(loc.Via, "macro inc2 (main.asm:6)") {
		t.Fatalf("LineAt(1002) = %+v %v", loc, ok)
	}
	loc, _ = info.LineAt(0x1004)
	if loc.Line != 8 || !loc.Data || !strings.Contains(loc.Via, "for i #1 (main.asm:7)") {
		t.Fatalf("LineAt(1004) = %+v", loc)
	}
	loc, _ = info.LineAt(0x1006)
	if loc.Line != 8 || !strings.Contains(loc.Via, "for i #3") {
		t.Fatalf("LineAt(1006) = %+v", loc)
	}
	loc, _ = info.LineAt(0x1007)
	if loc.Line != 10 || loc.Via != "" {
		t.Fatalf("LineAt(1007) = %+v", loc)
	}
	// the source line 3 produced code at one address, line 8 at three
	if got := info.AddrsOf("main.asm", 8); len(got) != 3 {
		t.Fatalf("AddrsOf(8) = %v", got)
	}
	if s, ok := info.Lookup("start"); !ok || s.Addr != 0x1000 {
		t.Fatalf("start = %+v %v", s, ok)
	}
}

func TestUnsupportedAreErrors(t *testing.T) {
	for _, src := range []string{
		"* = $1000\n!cpu 65816\n",
		"* = $1000\n!convtab raw\n",
		"* = $1000\n!macro m ~x {\n}\n",
		"* = $1000\n!do {\n} while 1\n",
	} {
		if r := one(t, ACME, src); r.OK() {
			t.Errorf("%q accepted", src)
		}
	}
	for _, src := range []string{
		".cpu \"65816\"\n* = $1000\n",
		"* = $1000\n.cdef \"a\",\"z\",1\n",
		"* = $1000\n.section code\n",
		"* = $1000\n.segment code\n",
		"* = $1000\n.virtual $2000\n.endv\n",
		"* = $1000\n.enc \"petscii\"\n",
	} {
		if r := one(t, Tass64, src); r.OK() {
			t.Errorf("%q accepted", src)
		}
	}
}

func TestInitmemAndGaps(t *testing.T) {
	r := one(t, ACME, "!initmem $aa\n* = $1000\n !byte 1\n* = $1004\n !byte 2\n")
	mustOK(t, r)
	if !bytes.Equal(r.Image(), []byte{1, 0xaa, 0xaa, 0xaa, 2}) {
		t.Fatalf("image = % x", r.Image())
	}
	r = one(t, ACME, "* = $1000\n !byte 1\n* = $1004\n !byte 2\n")
	if !bytes.Equal(r.Image(), []byte{1, 0, 0, 0, 2}) {
		t.Fatalf("image = % x", r.Image())
	}
}

func TestOverlapIsAnError(t *testing.T) {
	r := one(t, ACME, "* = $1000\n !byte 1,2,3\n* = $1001\n !byte 9\n")
	if r.OK() || !strings.Contains(diagText(r), "overlap") {
		t.Fatalf("diagnostics: %s", diagText(r))
	}
}

func TestStatementLimit(t *testing.T) {
	r := Assemble(Options{Dialect: ACME, Entry: "main.asm", Files: MapSource{"main.asm": "* = $1000\n!set x = 0\n!do while 1 {\n!set x = x + 1\n}\n"}, MaxStatements: 1000})
	if r.OK() || !strings.Contains(diagText(r), "too many statements") {
		t.Fatalf("diagnostics: %s", diagText(r))
	}
}

// A program with no start address gets one error, at the first line that
// needs it; the labels it defines are not reported as undefined.
func TestNoStartAddressOneError(t *testing.T) {
	src := "        inc lo\n        bne skip\n        inc hi\nskip rts\nlo !byte 0\nhi !byte 0\n"
	for _, d := range []Dialect{ACME, Tass64} {
		text := src
		if d == Tass64 {
			text = strings.ReplaceAll(src, "!byte", ".byte")
		}
		r := one(t, d, text)
		var errs []Diagnostic
		for _, dg := range r.Diagnostics {
			if dg.Severity == SevError {
				errs = append(errs, dg)
			}
		}
		if len(errs) != 1 {
			t.Fatalf("dialect %v: %d errors: %v", d, len(errs), errs)
		}
		e := errs[0]
		if e.Line != 1 || !strings.Contains(e.Message, "No start address") || !strings.Contains(e.Message, "*= $0801") {
			t.Errorf("dialect %v: %v", d, e)
		}
	}
	// a real error stays
	r := one(t, ACME, " nop\n lda nothere\n")
	n := 0
	for _, dg := range r.Diagnostics {
		if strings.Contains(dg.Message, "not defined: nothere") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the undefined symbol is reported %d times: %v", n, r.Diagnostics)
	}
	// with the address the same program builds
	if r := one(t, ACME, "*= $c000\n"+src); !r.OK() {
		t.Errorf("with an address: %v", r.Diagnostics)
	}
}
