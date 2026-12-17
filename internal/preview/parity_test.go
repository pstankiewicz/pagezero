package preview

// Tests ported from the C64 Studio plugin's test_cgen.py (MIT, see
// THIRD_PARTY_NOTICES.md). The plugin reads cc65's assembly text; PageZero
// disassembles the linked program and maps it with the debug file, so these
// tests build the same small program (two functions, a loop, a line of a
// header, a runtime routine) as a debug file plus bytes and check what the
// rows, the sums and the function totals say.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debuginfo"
	"pagezero/internal/toolchain"
)

// parityDbg is the ld65 debug file of the program below: add on line 5,
// main on lines 10, 11 and 14 with a line of a header (c64.h:99) inside.
const parityDbg = `version	major=2,minor=0
info	csym=0,file=2,lib=0,line=6,mod=1,scope=3,seg=1,span=8,sym=5,type=2
file	id=0,name="a.c",size=120,mtime=0x00000000,mod=0
file	id=1,name="c64.h",size=120,mtime=0x00000000,mod=0
mod	id=0,name="a.o",file=0
seg	id=0,name="CODE",start=0x000800,size=0x000021,addrsize=absolute,type=ro,oname="prev.prg",ooffs=2
span	id=0,seg=0,start=0,size=10
span	id=1,seg=0,start=10,size=8
span	id=2,seg=0,start=18,size=7
span	id=3,seg=0,start=25,size=1
span	id=4,seg=0,start=26,size=3
span	id=5,seg=0,start=29,size=4
span	id=6,seg=0,start=0,size=10
span	id=7,seg=0,start=10,size=23
line	id=0,file=0,line=5,type=1,span=0
line	id=1,file=0,line=10,type=1,span=1
line	id=2,file=0,line=11,type=1,span=2
line	id=3,file=1,line=99,type=1,span=3
line	id=4,file=0,line=10,type=1,span=4
line	id=5,file=0,line=14,type=1,span=5
scope	id=0,name="",mod=0,size=33
scope	id=1,name="_add",mod=0,type=scope,size=10,parent=0,sym=0,span=6
scope	id=2,name="_main",mod=0,type=scope,size=23,parent=0,sym=1,span=7
sym	id=0,name="_add",addrsize=absolute,size=10,scope=0,def=0,ref=,val=0x800,seg=0,type=lab
sym	id=1,name="_main",addrsize=absolute,size=23,scope=0,def=0,ref=,val=0x80A,seg=0,type=lab
sym	id=2,name="L001E",addrsize=absolute,size=1,scope=2,def=0,ref=,val=0x80C,seg=0,type=lab
sym	id=3,name="pushax",addrsize=absolute,size=0,scope=0,def=0,ref=,val=0x900,seg=0,type=lab
sym	id=4,name="incsp4",addrsize=absolute,size=0,scope=0,def=0,ref=,val=0xA00,seg=0,type=lab
`

// parityCode is the machine code at $0800:
//
//	add:   jsr pushax / ldy #2 / adc (zp),y / jmp incsp4        line 5
//	main:  lda #0 / L001E: sta (zp),y / cmp #10 / bcs $081D     line 10
//	       lda (zp),y / sta $D020 / lda zp                      line 11
//	       nop                                                  c64.h:99
//	       jmp L001E                                            line 10
//	       lda $4000 / rts                                      line 14
var parityCode = []byte{
	0x20, 0x00, 0x09, 0xA0, 0x02, 0x71, 0x02, 0x4C, 0x00, 0x0A,
	0xA9, 0x00, 0x91, 0x02, 0xC9, 0x0A, 0xB0, 0x0B,
	0xB1, 0x02, 0x8D, 0x20, 0xD0, 0xA5, 0x04,
	0xEA,
	0x4C, 0x0C, 0x08,
	0xAD, 0x00, 0x40, 0x60,
}

func parityListing(t *testing.T) *Listing {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/w", Dir: "/w"})
	b.ParseLd65DbgFile([]byte(parityDbg))
	l := &Listing{}
	if err := fillListing(context.Background(), l, b.Info(), 0x0800, parityCode, "a.c", "a.c"); err != nil {
		t.Fatal(err)
	}
	return l
}

func rowIndex(t *testing.T, l *Listing, text string) int {
	t.Helper()
	for i, r := range l.Rows {
		if r.Text == text {
			return i
		}
	}
	t.Fatalf("no row %q in %v", text, instrTexts(l))
	return -1
}

// test_rows_know_their_c_lines
func TestParityRowsKnowTheirCLines(t *testing.T) {
	l := parityListing(t)
	var heads []string
	for _, r := range l.Rows {
		if r.Kind == KindHeader {
			heads = append(heads, r.Text)
		}
	}
	if strings.Join(heads, " ") != "_add: _main: L001E: .L081D:" {
		t.Errorf("headers: %v", heads)
	}
	if r := l.Rows[rowIndex(t, l, "JSR pushax")]; r.Line != 5 || r.File != "a.c" {
		t.Errorf("jsr: %+v", r)
	}
	// A line of a header is not the file's: the row has no C line.
	if r := l.Rows[rowIndex(t, l, "NOP")]; r.Line != 0 || r.File != "" {
		t.Errorf("nop: %+v", r)
	}
	// A label row carries the line of the code after it.
	if r := l.Rows[rowIndex(t, l, "L001E:")]; r.Kind != KindHeader || r.Line != 10 {
		t.Errorf("label: %+v", r)
	}
	// The loop's line 10 comes back after line 11: two spans.
	if got := len(l.RowsOfLine("a.c", 10)); got != 2 {
		t.Errorf("line 10 spans: %d", got)
	}
	if got := len(l.RowsOfLine("a.c", 99)); got != 0 {
		t.Errorf("header line has rows: %d", got)
	}
}

// test_cycles_bytes_and_sums
func TestParityCyclesBytesAndSums(t *testing.T) {
	l := parityListing(t)
	check := func(text string, cycles, size, maxCycles int) {
		t.Helper()
		i := rowIndex(t, l, text)
		r, s := l.Rows[i], SumSpan(l, i, i)
		if r.Cycles != cycles || r.Size != size || s.MinCycles != cycles || s.MaxCycles != maxCycles {
			t.Errorf("%s: %d cycles %d bytes, sum %d-%d", text, r.Cycles, r.Size, s.MinCycles, s.MaxCycles)
		}
	}
	check("JSR pushax", 6, 3, 6)
	check("ADC ($02),Y", 5, 2, 6) // a page crossing
	check("BCS .L081D", 2, 2, 4)  // taken, to another page
	check("LDA $04", 3, 2, 3)     // zero page
	check("STA $d020", 4, 3, 4)

	// Line 11: lda (zp),y 5-6, sta $D020 4, lda zp 3.
	s := SumLines(l, "a.c", 11, 11)
	if s.MinCycles != 12 || s.MaxCycles != 13 || s.Bytes != 7 || s.Instrs != 3 {
		t.Errorf("line 11: %+v", s)
	}
	if got := s.String(); got != "Σ 12–13 cycles · 7 B" {
		t.Errorf("line 11 text: %q", got)
	}
	// Line 10 in two pieces: lda 2, sta (zp),y 6, cmp 2, bcs 2-4, jmp 3.
	s = SumLines(l, "a.c", 10, 10)
	if s.MinCycles != 15 || s.MaxCycles != 17 || s.Bytes != 11 || s.Instrs != 5 {
		t.Errorf("line 10: %+v", s)
	}
	// Functions: add is 6+2+5+3; main counts the header's nop.
	if len(l.Funcs) != 2 {
		t.Fatalf("funcs: %+v", l.Funcs)
	}
	add, main := l.Funcs[0], l.Funcs[1]
	if add.MinCycles != 16 || add.MaxCycles != 17 || add.Bytes != 10 {
		t.Errorf("add: %+v", add)
	}
	if main.MinCycles != 39 || main.MaxCycles != 42 || main.Bytes != 23 || main.Addr != 0x080A {
		t.Errorf("main: %+v", main)
	}
}

// test_runtime_routines: a call into the runtime library shows the routine's
// name and says which routine it is; a call into the program (a C function
// or a label of the file) is not a runtime routine.
func TestParityRuntimeRoutineNames(t *testing.T) {
	l := parityListing(t)
	for text, want := range map[string]string{
		"JSR pushax": "pushax",
		"JMP incsp4": "incsp4",
		"JMP L001E":  "",
		"LDA #$00":   "",
	} {
		if got := l.Rows[rowIndex(t, l, text)].Runtime; got != want {
			t.Errorf("%s: runtime %q, want %q", text, got, want)
		}
	}
	for _, text := range []string{"JSR pushax", "JMP incsp4"} {
		help, ok := RuntimeHelp(l.Rows[rowIndex(t, l, text)].Runtime)
		if !ok || help == "" {
			t.Errorf("%s: no help", text)
		}
	}
}

// test_runtime_help: every case of the plugin's table, and the edges.
func TestParityRuntimeHelp(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"pushax", "pushes the int in A / X"},
		{"incsp2", "drops bytes from the C stack: 2"},
		{"decsp4", "reserves bytes on the C stack: 4"},
		{"booleq", "0 or 1 in A / X (eq)"},
		{"tosmulax", "multiplies"},
		{"mulax10", "by 10"},
		{"aslax3", "left, bits: 3"},
		{"incsp9", ""},
		{"somethingelse", ""},
		{"", ""},
		{"incsp", ""},
		{"incsp22", ""},
	} {
		got, ok := RuntimeHelp(c.name)
		if c.want == "" {
			if ok || got != "" {
				t.Errorf("%q: got %q", c.name, got)
			}
			continue
		}
		if !ok || !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q in it", c.name, got, c.want)
		}
	}
}

func TestIsRuntimeName(t *testing.T) {
	for name, want := range map[string]bool{
		"pushax": true, "incsp2": true, "Lamp": true, "_main": false, "L001E": false,
		"L00ff": false, ".L081D": false, "": false, "a-b": false, "Lxyzw": true,
	} {
		if got := isRuntimeName(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}

// test_rows_are_capped
func TestParityRowsAreCapped(t *testing.T) {
	// Four stretches of NOPs (16 KB three times, 8 KB), kept apart so that
	// they stay four windows: more rows than the cap.
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/w", Dir: "/w"})
	for i, r := range [][2]uint32{{0x1000, 0x5000}, {0x5100, 0x9100}, {0x9200, 0xD200}, {0xD300, 0xF300}} {
		b.AddLine(debuginfo.Line{File: "/w/a.c", Line: i + 1, Start: r[0], End: r[1]})
	}
	mem := make([]byte, 0xF400-0x1000)
	for i := range mem {
		mem[i] = 0xEA
	}
	l := &Listing{}
	if err := fillListing(context.Background(), l, b.Info(), 0x1000, mem, "a.c", "a.c"); err != nil {
		t.Fatal(err)
	}
	if len(l.Rows) != MaxRows || !l.Truncated {
		t.Errorf("rows %d truncated %v", len(l.Rows), l.Truncated)
	}
}

// test_a_labelled_long_branch_has_one_label_row: cc65's long branch is a
// short branch over a JMP, and its label sits on the first instruction.
func TestParityLabelledLongBranchHasOneLabelRow(t *testing.T) {
	const dbg = `version	major=2,minor=0
info	csym=0,file=1,lib=0,line=1,mod=1,scope=2,seg=1,span=2,sym=3,type=2
file	id=0,name="a.c",size=120,mtime=0x00000000,mod=0
mod	id=0,name="a.o",file=0
seg	id=0,name="CODE",start=0x000800,size=0x000008,addrsize=absolute,type=ro,oname="prev.prg",ooffs=2
span	id=0,seg=0,start=0,size=8
span	id=1,seg=0,start=0,size=8
line	id=0,file=0,line=3,type=1,span=0
scope	id=0,name="",mod=0,size=8
scope	id=1,name="_f",mod=0,type=scope,size=8,parent=0,sym=0,span=1
sym	id=0,name="_f",addrsize=absolute,size=8,scope=0,def=0,ref=,val=0x800,seg=0,type=lab
sym	id=1,name="L0003",addrsize=absolute,size=1,scope=1,def=0,ref=,val=0x800,seg=0,type=lab
sym	id=2,name="L0004",addrsize=absolute,size=1,scope=1,def=0,ref=,val=0x807,seg=0,type=lab
`
	// jeq L0004 = bne +3 / jmp L0004; lda #1; rts
	code := []byte{0xD0, 0x03, 0x4C, 0x07, 0x08, 0xA9, 0x01, 0x60}
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/w", Dir: "/w"})
	b.ParseLd65DbgFile([]byte(dbg))
	l := &Listing{}
	if err := fillListing(context.Background(), l, b.Info(), 0x0800, code, "a.c", "a.c"); err != nil {
		t.Fatal(err)
	}
	var at800 int
	for _, r := range l.Rows {
		if r.Kind == KindHeader && r.Addr == 0x800 {
			at800++
		}
	}
	if at800 != 1 {
		t.Errorf("%d label rows at the first instruction: %v", at800, instrTexts(l))
	}
	rowIndex(t, l, "JMP L0004")
}

// ---- compiler runs with the fake cc65 ----

// test_optimisation_and_command_line: the optimisation of the request is one
// of the known words; anything else is dropped, never passed to the compiler.
func TestParityOptimisationAndCommandLine(t *testing.T) {
	c := fakeCProvider(t)
	logf := filepath.Join(t.TempDir(), "args.log")
	t.Setenv("FAKE_ARGS_LOG", logf)
	for _, opt := range []string{"none", "size", "speed", "-O3; rm -rf /", ""} {
		_ = os.Remove(logf)
		req := cReq()
		req.Options = map[string]string{"optimize": opt}
		l, err := c.BuildWith(context.Background(), req, toolchain.CC65)
		if err != nil || l.Errors != 0 {
			t.Fatalf("%q: %v %+v", opt, err, l)
		}
		data, err := os.ReadFile(logf)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		args := strings.Split(strings.TrimSpace(text), "\n")
		if strings.Contains(text, "rm -rf") || strings.Contains(text, "-O3") {
			t.Errorf("%q reached the command line: %v", opt, args)
		}
		if !hasArg(args, "-g") || !hasArg(args, "c64") {
			t.Errorf("%q: no debug flag or target: %v", opt, args)
		}
		switch opt {
		case "size":
			if !hasArg(args, "-O") || hasArg(args, "-Oi") {
				t.Errorf("size: %v", args)
			}
		case "speed":
			if !hasArg(args, "-Oi") || !hasArg(args, "-Or") || !hasArg(args, "-Os") {
				t.Errorf("speed: %v", args)
			}
		case "none":
			for _, a := range args {
				if strings.HasPrefix(a, "-O") {
					t.Errorf("none: %v", args)
				}
			}
		}
	}
}

func hasArg(args []string, a string) bool {
	for _, x := range args {
		if x == a {
			return true
		}
	}
	return false
}

// test_compile_reads_the_assembly: the compile runs in a private temporary
// folder; the project folder is not written to.
func TestParityCompileWritesNothingToTheProject(t *testing.T) {
	c := fakeCProvider(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.c"), []byte(fakeC), 0o644); err != nil {
		t.Fatal(err)
	}
	req := Request{Entry: "main.c", Files: files{"main.c": fakeC}, Options: map[string]string{"root": root, "include": "."}}
	l, err := c.BuildWith(context.Background(), req, toolchain.CC65)
	if err != nil || len(l.Rows) == 0 {
		t.Fatalf("%v %+v", err, l)
	}
	ents, _ := os.ReadDir(root)
	if len(ents) != 1 || ents[0].Name() != "main.c" {
		t.Errorf("project folder: %v", ents)
	}
}

// test_compile_errors_name_the_file: an error names the file as the project
// knows it (never the temporary copy), and a warning does not stop the rows.
func TestParityCompileErrorsNameTheFile(t *testing.T) {
	c := fakeCProvider(t)
	t.Setenv("FAKE_FAIL", "1")
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.CC65)
	if err != nil || l.Errors != 1 || len(l.Rows) != 0 {
		t.Fatalf("%v %+v", err, l)
	}
	if !strings.HasPrefix(l.Diags[0], "src/main.c:3: ") || strings.Contains(l.Diags[0], os.TempDir()) {
		t.Errorf("diag %q", l.Diags[0])
	}
	t.Setenv("FAKE_FAIL", "")
	t.Setenv("FAKE_WARN", "1")
	l, err = c.BuildWith(context.Background(), cReq(), toolchain.CC65)
	if err != nil || l.Errors != 0 || len(l.Rows) == 0 || len(l.Diags) != 1 || !strings.HasPrefix(l.Diags[0], "src/main.c:1: ") {
		t.Errorf("warning: %v %+v", err, l)
	}
}

// test_no_compile_without_cc65s_library_folder: without cc65's data folder
// cc65 is not run, and the error says how to set it.
func TestParityNoCompileWithoutCC65Home(t *testing.T) {
	p, _ := fakeTools(t)
	p.CC65Home = ""
	t.Setenv("FAKE_FAIL", "1") // would be visible if cc65 ran
	c := C{Tools: ToolSource{Programs: func() toolchain.Programs { return p }}}
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.CC65)
	var mt *MissingTool
	if l != nil || !errors.Is(err, ErrNoTool) || !errors.As(err, &mt) || !strings.Contains(mt.Hint, "CC65_HOME") {
		t.Errorf("%v %v", l, err)
	}
}
