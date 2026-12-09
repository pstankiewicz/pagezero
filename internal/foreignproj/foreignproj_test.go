package foreignproj

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/project"
)

// chunk builders for hand-made C64 Studio files.
type wbuf struct{ bytes.Buffer }

func (w *wbuf) u32(v uint32) { _ = binary.Write(&w.Buffer, binary.LittleEndian, v) }
func (w *wbuf) u16(v uint16) { _ = binary.Write(&w.Buffer, binary.LittleEndian, v) }
func (w *wbuf) str(s string) { w.u32(uint32(len(s))); w.WriteString(s) }
func mkChunk(t uint16, data []byte) []byte {
	var w wbuf
	w.u16(t)
	w.u32(uint32(len(data)))
	w.Write(data)
	return w.Bytes()
}

type elem struct {
	typ        uint32
	name, file string
	target     string
	targetType uint32
	asm        uint32
}

func mkElement(e elem) []byte {
	var w wbuf
	w.u32(1)
	w.u32(e.typ)
	w.str(e.name)
	w.str(e.file)
	w.Write(mkChunk(chElementData, nil))
	w.str(e.target)
	w.u32(e.targetType)
	w.u32(0) // dependencies
	w.str("2049")
	w.str("")
	w.str("")
	w.u32(0) // per config settings
	w.u32(0) // flags
	w.u32(e.asm)
	w.u32(0) // hierarchy
	w.u32(0) // include symbols
	w.u32(0) // folding
	w.u32(0) // external deps
	w.u32(0) // basic version
	w.u32(0) // project deps
	w.str("")
	return mkChunk(chElement, w.Bytes())
}

func mkProject(name, home, main string, machine uint32, elems []elem, cfgs map[string]string, order []string) []byte {
	var w wbuf
	w.u32(2)
	w.str(name)
	w.str(home)
	w.u16(6510)
	w.u16(0)
	w.str("")
	w.str("")
	w.str(main)
	w.str("Release")
	w.str("")
	w.u32(0)
	w.u32(machine)
	out := mkChunk(chProject, w.Bytes())
	for _, e := range elems {
		out = append(out, mkElement(e)...)
	}
	for _, n := range order {
		var c wbuf
		c.str(n)
		c.str(cfgs[n])
		c.u32(0)
		c.str("")
		out = append(out, mkChunk(chConfig, c.Bytes())...)
	}
	return out
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestC64StudioProject(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write(t, filepath.Join(src, "src", "main.asm"), "*=$0801\r\nlda #1\r\n")
	write(t, filepath.Join(src, "src", "lib.asm"), "rts\n")
	write(t, filepath.Join(src, "game.bas"), "10 PRINT \"{CLR}HELLO\"\r\n")
	write(t, filepath.Join(src, "gfx.charsetproject"), "x")
	proj := mkProject("Demo", `C:\dev\demo\demo.c64`, `src\main.asm`, 1, []elem{
		{typ: etASM, name: "main", file: `src\main.asm`, target: "demo.prg", targetType: 2, asm: asmACME},
		{typ: etASM, name: "lib", file: `C:\dev\demo\src\lib.asm`},
		{typ: etBASIC, name: "game", file: "game.bas"},
		{typ: etCharset, name: "gfx", file: "gfx.charsetproject"},
		{typ: etASM, name: "evil", file: `..\..\etc\passwd`},
		{typ: etASM, name: "abs", file: `D:\other\x.asm`},
		{typ: etFolder, name: "src"},
	}, map[string]string{"Debug": "DEBUG\r\nLEVEL = $10\r\nNAME=\"x\"", "Release": ""}, []string{"Debug", "Release"})
	file := filepath.Join(src, "demo.c64")
	if err := os.WriteFile(file, proj, 0o644); err != nil {
		t.Fatal(err)
	}
	dir, res, err := Import(file, dst)
	if err != nil {
		t.Fatal(err)
	}
	if res.Machine != "c64" || len(res.Targets) != 1 || res.Targets[0].Assembler != "acme" || res.Targets[0].Sources[0] != "src/main.asm" {
		t.Fatalf("result: %+v", res)
	}
	if res.Targets[0].Output != "build/demo.prg" {
		t.Fatalf("output %q", res.Targets[0].Output)
	}
	if res.DefaultProfile != "release" {
		t.Fatalf("default profile %q", res.DefaultProfile)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatalf("pagezero.toml does not load: %v\n%s", err, res.Toml())
	}
	if p.Profiles["debug"].Defines["LEVEL"] != 16 || p.Profiles["debug"].Defines["DEBUG"] != 1 {
		t.Fatalf("defines: %+v", p.Profiles)
	}
	for _, f := range []string{"src/main.asm", "src/lib.asm", "game.bas", "gfx.charsetproject", "IMPORT.md"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "game.bas"))
	if !strings.Contains(string(b), "{clr}hello") {
		t.Fatalf("basic: %q", b)
	}
	if len(res.Warnings) < 3 { // evil, abs, non-number define
		t.Fatalf("warnings: %v", res.Warnings)
	}
	if _, err := os.Stat(filepath.Join(src, "demo.c64")); err != nil {
		t.Fatal("original gone")
	}
	for _, w := range res.Files {
		if strings.Contains(w.Dst, "..") || strings.Contains(w.Dst, ":") {
			t.Fatalf("unsafe dst %q", w.Dst)
		}
	}
}

func TestC64StudioSolution(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "a", "main.asm"), "nop\n")
	write(t, filepath.Join(src, "b", "main.asm"), "nop\n")
	a := mkProject("A", "", "main.asm", 1, []elem{{typ: etASM, file: "main.asm", asm: asmKick}}, nil, nil)
	b := mkProject("B", "", "main.asm", 3, []elem{{typ: etASM, file: "main.asm", asm: asmACME}}, nil, nil)
	_ = os.WriteFile(filepath.Join(src, "a", "a.c64"), a, 0o644)
	_ = os.WriteFile(filepath.Join(src, "b", "b.c64"), b, 0o644)
	var sol bytes.Buffer
	var info wbuf
	info.str("S")
	info.str("")
	info.str("A")
	var inner []byte
	inner = append(inner, mkChunk(0x0401, info.Bytes())...)
	for _, p := range []string{`a\a.c64`, `b/b.c64`, `..\x.c64`} {
		var w wbuf
		w.str(p)
		inner = append(inner, mkChunk(chSolutionProject, w.Bytes())...)
	}
	sol.Write(mkChunk(chSolution, inner))
	file := filepath.Join(src, "all.s64")
	_ = os.WriteFile(file, sol.Bytes(), 0o644)
	dir, res, err := Import(file, filepath.Join(t.TempDir(), "o"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Targets) != 2 || res.Targets[0].Assembler != "kickass" || res.Targets[1].Sources[0] != "B/main.asm" {
		t.Fatalf("%+v", res.Targets)
	}
	if _, err := project.Load(dir); err != nil {
		t.Fatalf("%v\n%s", err, res.Toml())
	}
	if !strings.Contains(strings.Join(res.Warnings, "|"), "refused") {
		t.Fatalf("no refusal warning: %v", res.Warnings)
	}
}

const cbmSample = "\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"utf-8\" standalone=\"yes\"?>\r\n<!-- Project Target : C64 -->\r\n<Project>\r\n<Target>2</Target>\r\n<Executable>game.prg</Executable>\r\n<StartAddress>2049</StartAddress>\r\n" +
	"<BuildList><FileName>b.asm</FileName><FileName>sub\\a.asm</FileName></BuildList>\r\n<SourceFiles>\r\n" +
	"<SourceFile><Name>sub\\a.asm</Name><FileType>2</FileType><IncludeInBuild>True</IncludeInBuild></SourceFile>\r\n" +
	"<SourceFile><Name>b.asm</Name><FileType>2</FileType><IncludeInBuild>True</IncludeInBuild></SourceFile>\r\n" +
	"<SourceFile><Name>c.cst</Name><FileType>6</FileType><IncludeInBuild>True</IncludeInBuild></SourceFile>\r\n" +
	"<SourceFile><Name>..\\up.asm</Name><FileType>2</FileType><IncludeInBuild>True</IncludeInBuild></SourceFile>\r\n" +
	"</SourceFiles></Project>\r\n"

func TestCBMPrg(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "sub", "a.asm"), "nop")
	write(t, filepath.Join(src, "b.asm"), "nop")
	write(t, filepath.Join(src, "c.cst"), "x")
	file := filepath.Join(src, "Game.cbmprj")
	_ = os.WriteFile(file, []byte(cbmSample), 0o644)
	dir, res, err := Import(file, filepath.Join(t.TempDir(), "o"))
	if err != nil {
		t.Fatal(err)
	}
	tg := res.Targets[0]
	if tg.Sources[0] != "b.asm" || tg.Sources[1] != "sub/a.asm" || len(tg.Sources) != 2 || tg.Output != "build/game.prg" {
		t.Fatalf("%+v", tg)
	}
	if _, err := project.Load(dir); err != nil {
		t.Fatalf("%v\n%s", err, res.Toml())
	}
	rep, _ := os.ReadFile(filepath.Join(dir, "IMPORT.md"))
	if !strings.Contains(string(rep), "character set") || !strings.Contains(string(rep), "up.asm") {
		t.Fatalf("report: %s", rep)
	}
}

func TestFormatAndCaps(t *testing.T) {
	d := t.TempDir()
	bad := filepath.Join(d, "x.cbmprj")
	_ = os.WriteFile(bad, []byte("not xml"), 0o644)
	if _, err := Convert(bad); err != ErrFormat {
		t.Fatalf("%v", err)
	}
	big := filepath.Join(d, "big.c64")
	_ = os.WriteFile(big, make([]byte, MaxProjectFile+1), 0o644)
	if _, err := Convert(big); err != ErrTooBig {
		t.Fatalf("%v", err)
	}
	junk := filepath.Join(d, "j.c64")
	_ = os.WriteFile(junk, bytes.Repeat([]byte{0xff}, 5000), 0o644)
	if _, err := Convert(junk); err == nil {
		t.Fatal("junk accepted")
	}
	if _, err := Convert(filepath.Join(d, "x.txt")); err != ErrFormat {
		t.Fatal("extension")
	}
}

func TestSafeRel(t *testing.T) {
	for _, bad := range []string{"", "/etc/x", `C:\x`, "a/../../b", `..\x`, "a:b", "a\x00b"} {
		if _, err := SafeRel(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got, err := SafeRel(`.\a\\b/./c.asm`); err != nil || got != "a/b/c.asm" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestResolveDestNonEmpty(t *testing.T) {
	d := t.TempDir()
	write(t, filepath.Join(d, "f"), "x")
	got, err := ResolveDest(d, "My Proj")
	if err != nil || filepath.Base(got) != "My_Proj" || filepath.Dir(got) != d {
		t.Fatalf("%q %v", got, err)
	}
}

func TestBASICRoundTrip(t *testing.T) {
	src := "10 PRINT \"{CLR}{RVS ON}HELLO{3 DOWN}{RED}{SHIFT-A}{LIGHT BLUE}{5 SPACE}{NOPE}{65}\"\r\n# a comment\r\n20 GOTO 10\n"
	out, warns := ConvertBASIC([]byte(src))
	s := string(out)
	for _, want := range []string{"{clr}{rvon}hello{3 down}{red}{$c1}{lblu}", "{$41}", ";", "{NOPE}"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %q", want, s)
		}
	}
	if len(warns) != 1 {
		t.Fatalf("warns %v", warns)
	}
	// without the unknown macro the program tokenizes to the C64 Studio bytes
	clean := strings.Replace(s, "{NOPE}", "", 1)
	prg, _, diags := basic.Tokenize([]byte(clean), basic.Options{})
	if prg == nil {
		t.Fatalf("no program: %v\n%s", diags, clean)
	}
	want := []byte{0x93, 0x12, 'H', 'E', 'L', 'L', 'O', 0x11, 0x11, 0x11, 0x1c, 0xc1, 0x9a, ' ', ' ', ' ', ' ', ' ', 0x41}
	if !bytes.Contains(prg, want) {
		t.Fatalf("bytes % x do not hold % x", prg, want)
	}
	if !bytes.Contains(prg, []byte{0x99}) {
		t.Fatal("PRINT not tokenized")
	}
}
