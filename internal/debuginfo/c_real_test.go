package debuginfo

// testdata/oscar64_real and testdata/llvm_real hold what oscar64 1.32.273 and
// the llvm-mos SDK 23.4.0 (clang 24.0.0git) wrote for the same small program
// (src/main.c, src/util.c and inc/util.h; see c_real_test.go in internal/build
// for the sources), built at two optimisation levels, with the folders
// rewritten to /work/proj (the project) and /opt/oscar64 or /opt/llvm-mos (the
// compiler). The .prg is the program the debug file belongs to.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func realCFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// jsrTo reports whether the code of the ranges has a JSR to addr.
func jsrTo(prg []byte, rs []Range, addr uint16) bool {
	for _, r := range rs {
		for a := int(r.Start); a+2 < int(r.End); a++ {
			off := a - 0x0801 + 2
			if off >= 2 && off+2 < len(prg) && prg[off] == 0x20 && uint16(prg[off+1])|uint16(prg[off+2])<<8 == addr {
				return true
			}
		}
	}
	return false
}

// oscarReal loads a real .dbj; windows rewrites the folders as oscar64 prints
// them on Windows (raw backslashes, which make the file invalid JSON).
func oscarReal(t *testing.T, name string, windows bool, crlf bool) *Info {
	t.Helper()
	data := realCFile(t, "oscar64_real", name+".dbj")
	root := "/work/proj"
	if windows {
		s := string(data)
		s = strings.ReplaceAll(s, "/work/proj/", `C:\work\proj\`)
		s = strings.ReplaceAll(s, "/opt/oscar64/", `C:\oscar64\`)
		for _, d := range []string{"src", "inc"} {
			s = strings.ReplaceAll(s, `proj\`+d+"/", `proj\`+d+`\`)
		}
		data = []byte(s)
		root = `C:\work\proj`
	}
	if crlf {
		data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	}
	b := NewBuilder(Resolver{Root: root, Dir: root, FoldCase: windows})
	if err := b.Parse(Oscar64Debug, data); err != nil {
		t.Fatal(err)
	}
	return b.Info()
}

func TestOscar64RealO0(t *testing.T) {
	prg := realCFile(t, "oscar64_real", "O0.prg")
	for _, v := range []struct{ windows, crlf bool }{{false, false}, {false, true}, {true, false}, {true, true}} {
		in := oscarReal(t, "O0", v.windows, v.crlf)
		if len(in.Warnings) != 0 {
			t.Fatalf("%+v: warnings %v", v, in.Warnings)
		}
		if len(in.Functions) != 2 || noBody(in.Functions[0]) != (Function{"main", 0x880, 0x8AB, 0}) || noBody(in.Functions[1]) != (Function{"add", 0x8AB, 0x8BF, 0}) {
			t.Errorf("%+v: functions %+v", v, in.Functions)
		}
		add, ok := in.Lookup("add")
		if !ok || add.Addr != 0x8AB {
			t.Fatalf("%+v: add %+v", v, add)
		}
		call := in.AddrsOf("src/main.c", 8)
		if len(call) != 1 || !jsrTo(prg, call, add.Addr) {
			t.Errorf("%+v: main.c:8 %v has no JSR add", v, call)
		}
		if len(in.AddrsOf("src/util.c", 5)) == 0 || len(in.AddrsOf("src/util.c", 6)) == 0 || len(in.AddrsOf("src/main.c", 11)) == 0 {
			t.Errorf("%+v: lines missing\n%s", v, dump(in))
		}
		// the library file (crt.c) is outside the project
		for _, f := range in.Files() {
			if f != "src/main.c" && f != "src/util.c" {
				t.Errorf("%+v: file %q", v, f)
			}
		}
		// spentry (crt.h) is a variable of the runtime: left out
		if len(in.Variables) != 1 || in.Variables[0] != (Variable{Name: "counter", Addr: 0x8C0, Size: 2}) {
			t.Errorf("%+v: variables %+v", v, in.Variables)
		}
		l := in.LocalsOf("main")
		if len(l) != 1 || l[0].Name != "local" || l[0].Class != "static" || !l[0].HasAddr || l[0].Addr != 0x9FFC || l[0].Size != 2 {
			t.Errorf("%+v: locals of main %+v", v, l)
		}
		l = in.LocalsOf("add")
		if len(l) != 3 || l[0].Class != "param" || l[0].Addr != 13 || l[1].Addr != 15 || l[2].Name != "sum" || l[2].Addr != 0x9FFE {
			t.Errorf("%+v: locals of add %+v", v, l)
		}
		if s, ok := in.Lookup("main"); !ok || s.Addr != 0x880 || s.Segment != "NATIVE_CODE" {
			t.Errorf("%+v: main %+v", v, s)
		}
	}
}

// At -O1 add is inlined into main: the file lists it with the range 0 to 14,
// though it was never placed, and the call of it in main.c:8 is only in the
// "origins" list.
func TestOscar64RealO1Inlined(t *testing.T) {
	in := oscarReal(t, "O1", false, false)
	if len(in.Warnings) != 0 {
		t.Fatal(in.Warnings)
	}
	if len(in.Functions) != 1 || in.Functions[0].Name != "main" {
		t.Errorf("functions %+v", in.Functions)
	}
	if _, ok := in.LineAt(0x0005); ok {
		t.Error("the unplaced function owns addresses below the program")
	}
	for _, r := range in.LineRanges() {
		if r.Start < 0x801 {
			t.Errorf("line range %+v below the program", r)
		}
	}
	// main.c:8 (the inlined call) has code, though "lines" gives it to util.c:5.
	if got := in.AddrsOf("src/main.c", 8); len(got) == 0 {
		t.Errorf("main.c:8 has no code\n%s", dump(in))
	}
	if loc, ok := in.LineAt(0x0880); !ok || loc.File != "src/util.c" || loc.Line != 5 {
		t.Errorf("LineAt(main) = %+v %v", loc, ok)
	}
	if got := in.AddrsOf("src/main.c", 11); len(got) != 1 || got[0].Start != 0x886 {
		t.Errorf("main.c:11 %v", got)
	}
}

func llvmReal(t *testing.T, name string) *Info {
	t.Helper()
	b := NewBuilder(Resolver{Root: "/work/proj", Dir: "/work/proj"})
	if err := b.Parse(ELFDwarf, realCFile(t, "llvm_real", name+".elf")); err != nil {
		t.Fatal(err)
	}
	return b.Info()
}

func TestLLVMRealO0(t *testing.T) {
	in := llvmReal(t, "O0")
	prg := realCFile(t, "llvm_real", "O0.prg")
	if len(in.Warnings) != 0 {
		t.Fatal(in.Warnings)
	}
	names := map[string]Function{}
	for _, f := range in.Functions {
		names[f.Name] = f
	}
	if _, ok := names["main"]; !ok || len(names) != 2 {
		t.Fatalf("functions %+v", in.Functions)
	}
	add, ok := in.Lookup("add")
	if !ok {
		t.Fatalf("no symbol add")
	}
	if call := in.AddrsOf("src/main.c", 8); len(call) == 0 || !jsrTo(prg, call, add.Addr) {
		t.Errorf("main.c:8 %v has no JSR add\n%s", call, dump(in))
	}
	if len(in.AddrsOf("src/util.c", 5)) == 0 || len(in.AddrsOf("src/main.c", 9)) == 0 {
		t.Errorf("lines missing\n%s", dump(in))
	}
	for _, f := range in.Files() { // the SDK's headers are outside the project
		if f != "src/main.c" && f != "src/util.c" {
			t.Errorf("file %q", f)
		}
	}
	// the global comes through DW_OP_addrx
	c, ok := in.Lookup("counter")
	if !ok || len(in.Variables) != 1 || in.Variables[0] != (Variable{Name: "counter", Addr: c.Addr, Size: 2}) {
		t.Errorf("variables %+v, symbol %+v", in.Variables, c)
	}
	l := in.LocalsOf("main")
	if len(l) != 1 || l[0].Name != "local" || l[0].Class != "local" || !l[0].HasOffset || l[0].Offset != 0 || l[0].Size != 2 {
		t.Errorf("locals of main %+v", l)
	}
	l = in.LocalsOf("add")
	if len(l) != 3 || l[0].Class != "param" || !l[0].HasOffset || l[2].Name != "sum" {
		t.Errorf("locals of add %+v", l)
	}
	// the frame base is RS0, the software stack pointer in __rc0/__rc1 ($02/$03)
	for _, x := range append(in.LocalsOf("main"), l...) {
		if !x.HasFrameReg || x.FrameReg != 2 {
			t.Errorf("%s: frame register %+v", x.Name, x)
		}
	}
	if s, ok := in.Lookup("__rc0"); ok && s.Addr != 2 {
		t.Errorf("__rc0 at %#x", s.Addr)
	}
}

func TestLLVMRealO2(t *testing.T) {
	in := llvmReal(t, "O2")
	if len(in.Warnings) != 0 {
		t.Fatal(in.Warnings)
	}
	if len(in.Functions) != 1 || in.Functions[0].Name != "main" {
		t.Errorf("functions %+v", in.Functions)
	}
	if len(in.AddrsOf("src/main.c", 11)) == 0 {
		t.Errorf("main.c:11 has no code\n%s", dump(in))
	}
	// counter is never used at -O2: the compiler left it out
	if len(in.Variables) != 0 {
		t.Errorf("variables %+v", in.Variables)
	}
}

// noBody drops the oscar64 body start, which these tests do not look at.
func noBody(f Function) Function {
	f.Body = 0
	return f
}
