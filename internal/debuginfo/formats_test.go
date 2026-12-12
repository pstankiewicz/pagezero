package debuginfo

// The listing tests and the ld65 test cases are ported from
// tests/c64_asm/test_debug_parts.py and tests/c64_asm/test_dbgfile.py of the
// C64 Studio plugin for Untitled 3000 (MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors); see THIRD_PARTY_NOTICES.md for the license
// text. The files in testdata/real were written by the real tools (ACME 0.97,
// 64tass 1.60.3243, cl65 and ld65 2.19).

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

// dump lists the address map as "start-end file:line" lines, for golden
// comparisons.
func dump(in *Info) string {
	var sb strings.Builder
	for _, s := range in.spans {
		e := in.ents[s.ent]
		d := ""
		if e.data {
			d = " data"
		}
		fmt.Fprintf(&sb, "%04X-%04X %s:%d%s\n", s.start, s.end, in.files[e.file], e.line, d)
	}
	return sb.String()
}

func parse(t *testing.T, r Resolver, f Format, text string) *Info {
	t.Helper()
	b := NewBuilder(r)
	if err := b.Parse(f, []byte(text)); err != nil {
		t.Fatal(err)
	}
	return b.Info()
}

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "real", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const acmeReport = `
; ******** Source: multi.asm
     1                          !to "multi.prg", cbm
     2                          *= $0801
     3  0801 0c080a009e323036...!byte $0c,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
     4  080d 201608             start   jsr sub
     5  0810 ee20d0             loop    inc $d020
     6  0813 4c1008                     jmp loop

; ******** Source: inc/lib.asm
     1  0816 a901               sub     lda #1
     2  0818 60                         rts

; ******** Source: multi.asm
`

func TestACMEReportPlugin(t *testing.T) {
	in := parse(t, proj(), ACMEReport, acmeReport)
	if got := in.AddrsOf("multi.asm", 4); !reflect.DeepEqual(got, []Range{{0x080D, 0x0810}}) {
		t.Errorf("line 4: %v", got)
	}
	if got := in.AddrsOf("inc/lib.asm", 1); !reflect.DeepEqual(got, []Range{{0x0816, 0x0818}}) {
		t.Errorf("lib line 1: %v", got)
	}
	// The plugin leaves the data line out only because of how its pattern
	// reads the cut byte run; ACME does not say which lines are data, so
	// PageZero keeps it: the program's bytes are all accounted for.
	if got := in.AddrsOf("multi.asm", 3); !reflect.DeepEqual(got, []Range{{0x0801, 0x080D}}) {
		t.Errorf("line 3: %v", got)
	}
	if l, _ := in.LineAt(0x0818); l.File != "inc/lib.asm" || l.Line != 2 {
		t.Errorf("0818: %+v", l)
	}
	if l, _ := in.LineAt(0x0811); l.File != "multi.asm" || l.Line != 5 { // inside the INC
		t.Errorf("0811: %+v", l)
	}
	if _, ok := in.LineAt(0x0700); ok {
		t.Error("0700 has a line")
	}
	if _, ok := in.LineAt(0x0819); ok {
		t.Error("0819 has a line")
	}
	if len(in.Warnings) != 0 {
		t.Errorf("warnings %v", in.Warnings)
	}
}

func TestACMEReportEdgeCases(t *testing.T) {
	// Lines before any "Source:" are ignored; a hex-looking label in a line
	// without code is not an address; CRLF; a label-only line has no bytes.
	text := "     1  0801 a901             early\r\n" +
		"; ******** Source: a.asm\r\n" +
		"     1                          face    lda #1\r\n" +
		"     2  0801 a901             face    lda #1\r\n" +
		"     3  0803                  label\r\n" +
		"     4  0803 eaeaeaeaeaeaeaea...        !fill 100, $ea\r\n" +
		"     5  0867 60                         rts\r\n" +
		"     6  ffff eaea                       nop\r\n" +
		"; ******** Source: ../outside.asm\r\n" +
		"     1  0900 60                         rts\r\n"
	in := parse(t, proj(), ACMEReport, text)
	want := "0801-0803 a.asm:2\n0803-0867 a.asm:4\n0867-0868 a.asm:5\nFFFF-10000 a.asm:6\n"
	if got := dump(in); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

const tassListing = `
; 64tass Turbo Assembler Macro V1.60.3243 listing file
;Line	;Offset	;Hex		;Monitor	;Source

:1	;******  Processing input file: tass.asm

2	>0801	0b 08 d5 07			        .word (+), 2005
5	.080d	ee 20 d0	inc $d020	start   inc $d020
6	.0810	4c 0d 08	jmp $080d	        jmp start
`

func TestTass64ListingPlugin(t *testing.T) {
	in := parse(t, proj(), Tass64Listing, tassListing)
	if got := dump(in); got != "0801-0805 tass.asm:2 data\n080D-0810 tass.asm:5\n0810-0813 tass.asm:6\n" {
		t.Errorf("got\n%s", got)
	}
	if l, _ := in.LineAt(0x0801); !l.Data || l.Line != 2 {
		t.Errorf("data line: %+v", l)
	}
	if l, _ := in.LineAt(0x080D); l.Data {
		t.Error("code marked as data")
	}
}

func TestACMEReportReal(t *testing.T) {
	in := parse(t, proj(), ACMEReport, readTestdata(t, "m.lst"))
	want := `0801-080D multi.asm:3
080D-0810 multi.asm:4
0810-0813 multi.asm:5
0813-0816 multi.asm:6
0816-0818 inc/lib.asm:1
0818-0819 inc/lib.asm:2
0819-0825 multi.asm:8
0825-0839 multi.asm:9
0839-083C multi.asm:10
083C-083E multi.asm:11
083E-083F multi.asm:12
`
	if got := dump(in); got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestTass64ListingReal(t *testing.T) {
	in := parse(t, proj(), Tass64Listing, readTestdata(t, "t.lst"))
	want := `0801-0805 tass.asm:2 data
0805-080B tass.asm:3 data
080B-080D tass.asm:4 data
080D-0810 tass.asm:5
0810-0813 tass.asm:6
0813-0815 inc/t.asm:1
0815-0816 inc/t.asm:2
0816-0820 tass.asm:8 data
0820-0823 tass.asm:9 data
0823-0826 tass.asm:10
`
	if got := dump(in); got != want {
		t.Errorf("got\n%s", got)
	}
	// the continuation line ">081e 09 0a" extended line 8 to 10 bytes
	if got := in.AddrsOf("tass.asm", 8); !reflect.DeepEqual(got, []Range{{0x0816, 0x0820}}) {
		t.Errorf("line 8: %v", got)
	}
}

func TestVICELabels(t *testing.T) {
	text := "al C:0816 .sub\r\nal C:080d .start\nal 80d .alt\nal 000810 .loop\n" +
		"al C:12345 .toolong\nal C:zz .bad\nal C:0900\nal C:0901 .a .b\nbreak 1234\nal C:FFFF .top\n" +
		"al C:0902 .\nal C:0903 " + strings.Repeat("n", 300) + "\n"
	in := parse(t, proj(), VICELabels, text)
	var got []string
	for _, s := range in.Symbols() {
		got = append(got, fmt.Sprintf("%04X %s", s.Addr, s.Name))
	}
	want := []string{"080D start", "080D alt", "0810 loop", "0816 sub", "FFFF top"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	real := parse(t, proj(), VICELabels, readTestdata(t, "t.vs")) // 64tass: "al 80d .start"
	if s, ok := real.Lookup("here"); !ok || s.Addr != 0x0823 {
		t.Errorf("64tass labels: %v %v", s, ok)
	}
	acme := parse(t, proj(), VICELabels, readTestdata(t, "m.vs")) // ACME: "al C:0816 .sub"
	if s, ok := acme.Lookup("loop"); !ok || s.Addr != 0x0810 {
		t.Errorf("ACME labels: %v %v", s, ok)
	}
	if _, ok := acme.Lookup("local"); ok {
		t.Error("ACME does not write local labels")
	}
}

// game.c: f() on lines 3-5 at $0810-$0818, main() on lines 8-10 (line 9 in
// two pieces), sub.s line 2; build/obj/game.c.s is the build's generated
// assembly, runtime/popa.s a library module (not in the project); variables
// total (DATA, 2 bytes by its span), counter (BSS, 1) and buf (BSS, no span:
// up to the next label, a function static L0005).
const ld65Small = "version\tmajor=2,minor=0\n" +
	"info\tcsym=0,file=4,lib=0,line=9,mod=2,scope=3,seg=3,span=12,sym=7,type=0\n" +
	"file\tid=0,name=\"game.c\",size=100,mtime=0x0,mod=0\n" +
	"file\tid=1,name=\"build/obj/game.c.s\",size=100,mtime=0x0,mod=0\n" +
	"file\tid=2,name=\"runtime/popa.s\",size=10,mtime=0x0,mod=0\n" +
	"file\tid=3,name=\"sub.s\",size=10,mtime=0x0,mod=1\n" +
	"seg\tid=0,name=\"CODE\",start=0x000810,size=0x0020,addrsize=absolute,type=ro\n" +
	"seg\tid=1,name=\"DATA\",start=0x000900,size=0x0003,addrsize=absolute,type=rw\n" +
	"seg\tid=2,name=\"BSS\",start=0x000A00,size=0x0005,addrsize=absolute,type=rw\n" +
	"span\tid=0,seg=0,start=0,size=3\n" +
	"span\tid=1,seg=0,start=3,size=5\n" +
	"span\tid=2,seg=0,start=8,size=1\n" +
	"span\tid=3,seg=0,start=9,size=6\n" +
	"span\tid=4,seg=0,start=15,size=4\n" +
	"span\tid=5,seg=0,start=25,size=3\n" +
	"span\tid=6,seg=0,start=19,size=6\n" +
	"span\tid=7,seg=0,start=28,size=1\n" +
	"span\tid=8,seg=1,start=0,size=2,type=1\n" +
	"span\tid=9,seg=2,start=0,size=1\n" +
	"span\tid=11,seg=0,start=3,size=2\n" +
	"span\tid=12,seg=0,start=0,size=9\n" +
	"line\tid=0,file=0,line=3,type=1,span=0\n" +
	"line\tid=1,file=0,line=4,type=1,span=1\n" +
	"line\tid=2,file=0,line=5,type=1,span=2\n" +
	"line\tid=3,file=0,line=8,type=1,span=3\n" +
	"line\tid=4,file=0,line=9,type=1,span=4+5\n" +
	"line\tid=5,file=0,line=10,type=1,span=6\n" +
	"line\tid=6,file=3,line=2,span=7\n" +
	"line\tid=7,file=1,line=20,span=11\n" +
	"line\tid=8,file=2,line=5,span=7\n" +
	"line\tid=9,file=0,line=11\n" +
	"scope\tid=0,name=\"\",mod=0,size=28,span=12\n" +
	"scope\tid=1,name=\"_f\",mod=0,type=scope,size=9,parent=0,sym=0,span=12\n" +
	"scope\tid=2,name=\"_main\",mod=0,type=scope,size=19,parent=0,sym=1\n" +
	"sym\tid=0,name=\"_f\",addrsize=absolute,size=9,scope=0,def=1,val=0x810,seg=0,type=lab\n" +
	"sym\tid=1,name=\"_main\",addrsize=absolute,size=19,scope=0,def=2,val=0x819,seg=0,type=lab\n" +
	"sym\tid=2,name=\"_total\",addrsize=absolute,scope=0,def=3,val=0x900,seg=1,type=lab\n" +
	"sym\tid=3,name=\"_counter\",addrsize=absolute,scope=0,def=4,val=0xA00,seg=2,type=lab\n" +
	"sym\tid=4,name=\"_buf\",addrsize=absolute,scope=0,def=5,val=0xA01,seg=2,type=lab\n" +
	"sym\tid=5,name=\"L0005\",addrsize=absolute,scope=2,def=6,val=0xA03,seg=2,type=lab\n" +
	"sym\tid=6,name=\"sp\",addrsize=zeropage,scope=0,def=7,type=imp\n" +
	"csym\tid=0,name=\"f\",scope=1,type=0,sc=ext,sym=0\n" +
	"future\tid=0,something=\"new\"\n"

func ld65Resolver(skip ...string) Resolver {
	return Resolver{
		Root: "/proj", Skip: skip,
		Exists: func(rel string) bool { return rel != "runtime/popa.s" },
	}
}

func TestLd65Small(t *testing.T) {
	in := parse(t, ld65Resolver("build/obj"), Ld65DbgFile, ld65Small)
	if got := in.AddrsOf("game.c", 3); !reflect.DeepEqual(got, []Range{{0x810, 0x813}}) {
		t.Errorf("game.c:3 = %v", got)
	}
	if got := in.AddrsOf("game.c", 9); !reflect.DeepEqual(got, []Range{{0x81F, 0x823}, {0x829, 0x82C}}) {
		t.Errorf("game.c:9 = %v", got) // a breakpoint goes on the first address
	}
	if got := in.AddrsOf("game.c", 11); got != nil {
		t.Errorf("a line without a span has code: %v", got)
	}
	// the generated assembly (skipped) and the library module (not in the project) stay out
	if !reflect.DeepEqual(in.Files(), []string{"game.c", "sub.s"}) {
		t.Errorf("files %v", in.Files())
	}
	if got := in.AddrsOf("sub.s", 2); !reflect.DeepEqual(got, []Range{{0x82C, 0x82D}}) {
		t.Errorf("sub.s:2 = %v", got)
	}
	if l, ok := in.LineAt(0x82A); !ok || l.File != "game.c" || l.Line != 9 { // inside the second piece
		t.Errorf("82A: %+v", l)
	}
	if l, _ := in.LineAt(0x815); l.Line != 4 {
		t.Errorf("815: %+v", l)
	}
	if l, _ := in.LineAt(0x82C); l.File != "sub.s" {
		t.Errorf("82C: %+v", l)
	}
	if _, ok := in.LineAt(0x900); ok { // exact: no looking back into the code
		t.Error("900 has a line")
	}
	// ld65's segment types: ro is read-only, rw (and bss, zp) the program
	// writes to (Apply Changes refuses to patch those).
	for _, sg := range in.Segments() {
		if want := sg.Name != "CODE"; sg.Writable != want {
			t.Errorf("segment %s writable %v", sg.Name, sg.Writable)
		}
	}
	wantF := []Function{{"f", 0x810, 0x819, 0}, {"main", 0x819, 0x82C, 0}} // main: no span, the label's size
	if !reflect.DeepEqual(in.Functions, wantF) {
		t.Errorf("functions %v", in.Functions)
	}
	wantV := []Variable{{"total", 0x900, 2, "DATA"}, {"counter", 0xA00, 1, "BSS"}, {"buf", 0xA01, 2, "BSS"}}
	if !reflect.DeepEqual(in.Variables, wantV) {
		t.Errorf("variables %v", in.Variables)
	}
	if s, ok := in.Lookup("main"); !ok || s.Addr != 0x819 || s.Size != 19 || s.Segment != "CODE" {
		t.Errorf("main: %+v", s)
	}
	if s, ok := in.Lookup("L0005"); !ok || s.Scope != "_main" {
		t.Errorf("L0005: %+v", s)
	}
	if _, ok := in.Lookup("sp"); ok {
		t.Error("an imported symbol has no address")
	}
	if seg, ok := in.SegmentAt(0xA02); !ok || seg.Name != "BSS" {
		t.Errorf("segment: %v", seg)
	}
}

func TestLd65WithoutSkipTheGeneratedLinesCount(t *testing.T) {
	in := parse(t, ld65Resolver(), Ld65DbgFile, ld65Small)
	if got := in.AddrsOf("build/obj/game.c.s", 20); !reflect.DeepEqual(got, []Range{{0x813, 0x815}}) {
		t.Errorf("generated line: %v", got)
	}
	// a C line wins over an assembly line for the same address
	if l, _ := in.LineAt(0x813); l.File != "game.c" || l.Line != 4 {
		t.Errorf("813: %+v", l)
	}
}

func TestLd65GarbageIsSkipped(t *testing.T) {
	in := parse(t, proj(), Ld65DbgFile, "nonsense\nline\tid=x\nspan\tid=1,seg=9,start=0,size=1\n")
	if in.NumLines() != 0 || len(in.Variables) != 0 || len(in.Functions) != 0 {
		t.Error("garbage produced data")
	}
}

// "²".isdigit() is true in Python and int("²") raises there: such an id is
// skipped. ASCII digits only here.
func TestLd65IDsWithNonASCIIDigits(t *testing.T) {
	if got := appendIDs(nil, []byte("1+²+3")); !reflect.DeepEqual(got, []int32{1, 3}) {
		t.Errorf("ids %v", got)
	}
	if got := appendIDs(nil, []byte("٣")); got != nil {
		t.Errorf("ids %v", got)
	}
	if got := appendIDs(nil, []byte("+1++2+")); !reflect.DeepEqual(got, []int32{1, 2}) {
		t.Errorf("ids %v", got)
	}
}

func TestLd65QuotedValues(t *testing.T) {
	var kv []string
	fields([]byte(`id=0,name="a,b=c \"q\" d",size=5,novalue,type=lab`), func(k, v []byte) {
		kv = append(kv, string(k)+"="+unquote(v))
	})
	want := []string{"id=0", `name=a,b=c "q" d`, "size=5", "type=lab"}
	if !reflect.DeepEqual(kv, want) {
		t.Errorf("fields %q", kv)
	}
	kv = nil
	fields([]byte(`name="open`), func(k, v []byte) { kv = append(kv, string(k)+"="+string(v)) })
	if !reflect.DeepEqual(kv, []string{"name=open"}) {
		t.Errorf("unterminated quote: %q", kv)
	}
}

func TestLd65Real(t *testing.T) {
	// cl65 -t c64 -g main.c x.s, linked with --dbgfile and -Ln. The names
	// of the library modules (runtime/add.s, ...) would resolve inside the
	// project, so Exists says which files are there.
	here := map[string]bool{"main.c": true, "x.s": true, "main.s": true}
	r := Resolver{Root: "/proj", Exists: func(rel string) bool { return here[rel] }, Skip: []string{"main.s"}}
	in := parse(t, r, Ld65DbgFile, readTestdata(t, "m.dbg"))
	want := `0840-0843 main.c:5
0843-0854 main.c:6
0854-086C main.c:7
086C-0870 main.c:8
0870-088E main.c:13
088E-0895 main.c:14
0895-08A3 main.c:13
08A3-08AA main.c:16
08AA-08AE main.c:17
08AE-08B0 x.s:4
08B0-08B1 x.s:5
`
	if got := dump(in); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	wantF := []Function{{"bump", 0x840, 0x870, 0}, {"main", 0x870, 0x8AE, 0}}
	if !reflect.DeepEqual(in.Functions, wantF) {
		t.Errorf("functions %v", in.Functions)
	}
	wantV := []Variable{{"total", 0x97F, 2, "DATA"}, {"counter", 0x9C6, 1, "BSS"}}
	if !reflect.DeepEqual(in.Variables, wantV) {
		t.Errorf("variables %v", in.Variables)
	}
	if f, ok := in.FunctionAt(0x890); !ok || f.Name != "main" {
		t.Errorf("FunctionAt: %v", f)
	}
	if s, ok := in.Lookup("xfn"); !ok || s.Addr != 0x8AE {
		t.Errorf("xfn: %v %v", s, ok)
	}
	if seg, ok := in.SegmentAt(0x850); !ok || seg.Name != "CODE" {
		t.Errorf("segment %v", seg)
	}
	// ld65 -Ln: "al 00FFD2 .BSOUT"
	labels := parse(t, r, VICELabels, readTestdata(t, "m.lbl"))
	if s, ok := labels.Lookup("BSOUT"); !ok || s.Addr != 0xFFD2 {
		t.Errorf("BSOUT: %v %v", s, ok)
	}
}

const kickDump = `<?xml version="1.0" encoding="UTF-8"?>
<C64debugger version="1.0">
<Sources>
0,/proj/main.asm
1,/proj/inc\lib.asm
2,/elsewhere/other.asm
</Sources>
<Segment name="Default" values="start,end,file_index,line1,col1,line2,col2">
$0801,$080c,0,1,1,1,40
$080d,$0810,0,4,5,4,20
$0811,$0812,1,2,1,2,9
$0813,$0813,2,1,1,1,9
$0814,$0813,0,3,1,3,2
$0815,$0816,7,3,1,3,2
bad row
$0817,$0818,0,0,1,0,2
</Segment>
<Segment name="Data">
  <Block name="Tables">
$c000,$c0ff,0,10,1,10,20
  </Block>
</Segment>
</C64debugger>
`

func TestKickDebugDump(t *testing.T) {
	r := Resolver{Root: "/proj", FoldCase: true}
	in := parse(t, r, KickDebugDump, kickDump)
	want := "0801-080D main.asm:1\n080D-0811 main.asm:4\n0811-0813 inc/lib.asm:2\nC000-C100 main.asm:10\n"
	if got := dump(in); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
	if l, _ := in.LineAt(0x080D); l.Col != 5 {
		t.Errorf("column %d", l.Col)
	}
	if s, ok := in.SegmentAt(0x0818); !ok || s.Name != "Default" || s.Start != 0x0801 || s.Size != 0x18 {
		t.Errorf("segment: %v", s)
	}
	if s, ok := in.SegmentAt(0xC0FF); !ok || s.Name != "Tables" {
		t.Errorf("segment: %v", s)
	}
	bad := parse(t, r, KickDebugDump, "<a><b></a>")
	if len(bad.Warnings) == 0 {
		t.Error("malformed XML should warn")
	}
	deep := parse(t, r, KickDebugDump, strings.Repeat("<a>", 100))
	if len(deep.Warnings) == 0 {
		t.Error("deep XML should warn")
	}
}

func TestBasicLines(t *testing.T) {
	src := "10 PRINT \"HI\"\n20 GOTO 10\n\n30 END\n"
	prg, lines, diags := basic.Tokenize([]byte(src), basic.Options{})
	if basic.HasErrors(diags) || prg == nil {
		t.Fatalf("tokenize: %v", diags)
	}
	b := NewBuilder(proj())
	b.AddBasic("/proj/hello.bas", lines)
	in := b.Info()
	if len(lines) != 3 {
		t.Fatalf("%d lines", len(lines))
	}
	for i, l := range lines {
		for _, a := range []uint16{l.Address, l.Address + uint16(l.Size) - 1} {
			got, ok := in.LineAt(a)
			if !ok || got.File != "hello.bas" || got.Line != l.SourceLine+1 || got.Basic != l.Number {
				t.Errorf("line %d at %04X: %+v %v", i, a, got, ok)
			}
		}
		if got := in.AddrsOf("hello.bas", l.SourceLine+1); len(got) != 1 || got[0].Start != uint32(l.Address) {
			t.Errorf("AddrsOf %d: %v", l.SourceLine+1, got)
		}
		if got := in.AddrsOfBasic(l.Number); len(got) != 1 || got[0].Start != uint32(l.Address) {
			t.Errorf("AddrsOfBasic %d: %v", l.Number, got)
		}
	}
	if _, ok := in.LineAt(lines[2].Address + uint16(lines[2].Size)); ok { // the two zero bytes of the end
		t.Error("the end marker has a line")
	}
	if len(in.Segments()) != 1 || in.Segments()[0].Name != "BASIC" || in.Segments()[0].Start != 0x0801 {
		t.Errorf("segments %v", in.Segments())
	}
	if in.AddrsOfBasic(99) != nil {
		t.Error("an unknown BASIC line")
	}
}

func TestSBasicLines(t *testing.T) {
	src := "start:\n  print \"a\"\n  x = 1\n  goto start\n"
	res, diags := sbasic.Compile([]byte(src), sbasic.Options{Path: "/proj/game.sbas"})
	if sbasic.HasErrors(diags) {
		t.Fatalf("compile: %v", diags)
	}
	_, lines, tdiags := basic.Tokenize([]byte(res.Text), basic.Options{})
	if basic.HasErrors(tdiags) {
		t.Fatalf("tokenize: %v", tdiags)
	}
	b := NewBuilder(proj())
	b.AddSBasic(&res, lines)
	in := b.Info()
	if len(in.Files()) != 1 || in.Files()[0] != "game.sbas" {
		t.Fatalf("files %v", in.Files())
	}
	for _, l := range lines {
		pos, ok := res.SourceOf(l.Number)
		if !ok {
			t.Fatalf("no source for BASIC line %d", l.Number)
		}
		got, ok := in.LineAt(l.Address)
		if !ok || got.Line != pos.Line || got.Basic != l.Number {
			t.Errorf("BASIC %d: got %+v, source map says %v", l.Number, got, pos)
		}
		// every source line the BASIC line holds has its addresses
		line, _ := res.SourceOf(l.Number)
		if rs := in.AddrsOf("game.sbas", line.Line); len(rs) == 0 || rs[0].Start != uint32(l.Address) {
			t.Errorf("AddrsOf(%d) = %v", line.Line, rs)
		}
	}
	// a BASIC line that holds several source lines (packing): all of them map
	b2 := NewBuilder(proj())
	packed, _ := sbasic.Compile([]byte("  print 1\n  print 2\n  print 3\n"), sbasic.Options{Path: "/proj/p.sbas"})
	_, pl, _ := basic.Tokenize([]byte(packed.Text), basic.Options{})
	b2.AddSBasic(&packed, pl)
	in2 := b2.Info()
	if len(pl) != 1 {
		t.Fatalf("expected one packed BASIC line, got %d: %q", len(pl), packed.Text)
	}
	for line := 1; line <= 3; line++ {
		if rs := in2.AddrsOf("p.sbas", line); len(rs) != 1 || rs[0].Start != uint32(pl[0].Address) {
			t.Errorf("packed line %d: %v", line, rs)
		}
	}
	if l, _ := in2.LineAt(pl[0].Address); l.Line != 1 {
		t.Errorf("the first source line owns the address, got %d", l.Line)
	}
	b2.AddSBasic(nil, nil) // no result: nothing happens
}

// ACME 0.97 reports the real addresses of a !pseudopc block; the lines are
// recorded at the block's logical addresses (drive code at $0500), nested
// plain blocks and comments do not disturb it, and the code after the block
// is back at real addresses.
func TestACMEReportPseudoPC(t *testing.T) {
	text := "; ******** Source: main.asm\n" +
		"     1                                  * = $0801\n" +
		"     2  0801 ea                         nop\n" +
		"     3                          !pseudopc $0500 { ; to the drive }\n" +
		"\n" +
		"; ******** Source: drive.asm\n" +
		"     1  0802 a900               dl      lda #0\n" +
		"     2                          !if 1 {\n" +
		"     3  0804 e8                         inx\n" +
		"     4                          }\n" +
		"     5  0805 4c0005                     jmp dl\n" +
		"\n" +
		"; ******** Source: main.asm\n" +
		"     5                          }\n" +
		"     6  0808 60                         rts\n" +
		"     7                          !pseudopc base {\n" +
		"     8  0809 60                         rts\n" +
		"     9                          }\n"
	in := parse(t, proj(), ACMEReport, text)
	want := "0500-0502 drive.asm:1\n0502-0503 drive.asm:3\n0503-0506 drive.asm:5\n0801-0802 main.asm:2\n0808-0809 main.asm:6\n0809-080A main.asm:8\n"
	if got := dump(in); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

// With a .logical block 64tass adds a PC column (empty outside the block);
// the lines inside are recorded at their logical addresses (64tass 1.60).
func TestTass64ListingLogical(t *testing.T) {
	text := "; 64tass Turbo Assembler Macro V1.60.3243 listing file\n" +
		";Line\t;Offset\t;PC\t;Hex\t\t;Monitor\t;Source\n" +
		":1\t;******  Processing input file: t.asm\n" +
		"2\t.0801\t\tea\t\tnop\t\t        nop\n" +
		"4\t.0802\t0500\ta9 00\t\tlda #$00\tdl      lda #0\n" +
		"5\t.0804\t0502\te8\t\tinx\t\t        inx\n" +
		"6\t.0805\t0503\t4c 00 05\tjmp $0500\t        jmp dl\n" +
		"8\t.0808\t\t60\t\trts\t\t        rts\n"
	in := parse(t, proj(), Tass64Listing, text)
	want := "0500-0502 t.asm:4\n0502-0503 t.asm:5\n0503-0506 t.asm:6\n0801-0802 t.asm:2\n0808-0809 t.asm:8\n"
	if got := dump(in); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}
