package varalloc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/toolchain"
	"pagezero/internal/zpasm"
)

func load(t *testing.T, src string) (*Layout, []toolchain.Diagnostic) {
	t.Helper()
	sp, ds := Parse([]byte(src))
	if HasErrors(ds) {
		return nil, ds
	}
	l, more := Allocate(sp, "c64", true)
	return l, append(ds, more...)
}

func byName(l *Layout, name string) Var {
	for _, v := range l.Vars {
		if v.Name == name {
			return v
		}
	}
	return Var{Addr: -1}
}

func find(ds []toolchain.Diagnostic, key string) *toolchain.Diagnostic {
	for i := range ds {
		if ds[i].Key == key {
			return &ds[i]
		}
	}
	return nil
}

const sample = `keep_kernal = true
ram_start = 0xC000
ram_end = 0xC0FF

[[vars]]
name = "va"
type = "byte"
kind = "zp"

[[vars]]
name = "p"
type = "ptr"
kind = "zp"

[[vars]]
name = "tab"
type = "array 16"
kind = "zp"

[[vars]]
name = "buf"
size = 40
kind = "ram"

[[vars]]
name = "w"
type = "word"
kind = "ram"
address = 0xC080
`

func TestAllocateSizesAndOrder(t *testing.T) {
	l, ds := load(t, sample)
	if len(ds) != 0 {
		t.Fatalf("%v", ds)
	}
	want := map[string]int{"va": 2, "p": 3, "tab": 5, "buf": 0xC000, "w": 0xC080}
	for n, a := range want {
		if v := byName(l, n); v.Addr != a || !v.Placed {
			t.Errorf("%s at $%X, want $%X", n, v.Addr, a)
		}
	}
	// Stable: the same file gives the same layout.
	l2, _ := load(t, sample)
	for i := range l.Vars {
		if l.Vars[i].Addr != l2.Vars[i].Addr {
			t.Fatal("not deterministic")
		}
	}
}

func TestPtrNeverStraddles(t *testing.T) {
	// BASIC and KERNAL are both free to use so only $FF is left for the
	// last byte; the two-byte variable must not take $FF/$00.
	src := "keep_kernal=false\nzp_start=0xFE\n[[vars]]\nname='va'\nkind='zp'\n[[vars]]\nname='vb'\nkind='zp'\ntype='ptr'\n"
	l, ds := load(t, src)
	if v := byName(l, "vb"); v.Placed {
		t.Fatalf("b placed at $%X: %v", v.Addr, ds)
	}
	if d := find(ds, KeyZPFull); d == nil || d.Line != 6 {
		t.Fatalf("no zero page full at line 6: %+v", ds)
	}
	// A fixed word at $FF is refused.
	_, ds = load(t, "[[vars]]\nname='w'\nkind='zp'\ntype='word'\naddress=0xFF\n")
	if d := find(ds, KeyZPRange); d == nil || d.Severity != toolchain.Error {
		t.Fatalf("%v", ds)
	}
}

func TestKeepFlags(t *testing.T) {
	big := func(flags string) *Layout {
		l, _ := load(t, flags+"[[vars]]\nname='v'\nkind='zp'\ntype='array 100'\n")
		return l
	}
	// Default: BASIC cells are free ($03..), KERNAL cells kept.
	if v := byName(big(""), "v"); v.Addr != 2 {
		t.Errorf("default: $%X", v.Addr)
	}
	// Keeping BASIC leaves $02 and $FB-$FE: no run of 100.
	if v := byName(big("keep_basic=true\n"), "v"); v.Placed {
		t.Errorf("keep_basic: placed at $%X", v.Addr)
	}
	// Nothing kept: still never $00/$01.
	if v := byName(big("keep_kernal=false\nkeep_basic=false\n"), "v"); v.Addr != 2 {
		t.Errorf("none kept: $%X", v.Addr)
	}
	l := big("keep_kernal=true\nkeep_basic=true\n")
	for a := 0; a < 256; a++ {
		want := a <= 1 || a >= 3 && a <= 0x8F || a >= 0x90 && a <= 0xFA || a == 0xFF
		if l.ZP[a].Reserved != want {
			t.Errorf("$%02X reserved %v, want %v", a, l.ZP[a].Reserved, want)
		}
	}
}

func TestSystemOwnerMatchesMemdoc(t *testing.T) {
	// The cells the table calls free are the ones memdoc calls free.
	for a := 0; a < 256; a++ {
		_, text := CellInfo("c64", a, "en")
		if text == "" {
			t.Errorf("$%02X has no memdoc text", a)
		}
		free := strings.HasPrefix(text, "Free for programs") || a == 2
		if (SystemOwner(a) == OwnerFree) != free {
			t.Errorf("$%02X: owner %v but memdoc says %q", a, SystemOwner(a), text)
		}
	}
	if SystemOwner(0xFF) != OwnerBasic || SystemOwner(0xA0) != OwnerKernal || SystemOwner(0x73) != OwnerBasic {
		t.Error("owner table")
	}
}

func TestFixedAddressChecks(t *testing.T) {
	_, ds := load(t, `[[vars]]
name = "va"
kind = "zp"
address = 0x10
size = 2

[[vars]]
name = "b"
kind = "zp"
address = 0x11
`)
	d := find(ds, KeyOverlap)
	if d == nil || d.Line != 7 || d.Severity != toolchain.Error {
		t.Fatalf("overlap: %+v", ds)
	}
	// 0x10 is BASIC's and is free by default; 0xA0 is the KERNAL's jiffy clock.
	_, ds = load(t, "[[vars]]\nname='c'\nkind='zp'\naddress=0xA0\n")
	d = find(ds, KeyClash)
	if d == nil || d.Severity != toolchain.Warning || d.Line != 1 || !strings.Contains(d.Message, "KERNAL") || !strings.Contains(d.Message, "TIME") {
		t.Fatalf("clash: %+v", ds)
	}
	if args := d.ArgList(); len(args) != 4 || args[1] != "$A0" || args[2] != "KERNAL" {
		t.Fatalf("args %v", args)
	}
	// Not kept: no clash.
	_, ds = load(t, "keep_kernal=false\n[[vars]]\nname='c'\nkind='zp'\naddress=0xA0\n")
	if len(ds) != 0 {
		t.Fatalf("%v", ds)
	}
	_, ds = load(t, "[[vars]]\nname='c'\nkind='zp'\naddress=1\n")
	if d := find(ds, KeyCPUPort); d == nil || d.Severity != toolchain.Error {
		t.Fatalf("%v", ds)
	}
	_, ds = load(t, "[[vars]]\nname='c'\nkind='ram'\naddress=0x80\n")
	if find(ds, KeyRAMInZP) == nil {
		t.Fatalf("%v", ds)
	}
	_, ds = load(t, "ram_start=0xC000\nram_end=0xC0FF\n[[vars]]\nname='c'\nkind='ram'\naddress=0xD000\n")
	if d := find(ds, KeyRAMOutside); d == nil || d.Severity != toolchain.Warning {
		t.Fatalf("%v", ds)
	}
	_, ds = load(t, "[[vars]]\nname='c'\nkind='ram'\naddress=0xFFFF\nsize=2\n")
	if find(ds, KeyAddrEnd) == nil {
		t.Fatalf("%v", ds)
	}
}

func TestRAMRange(t *testing.T) {
	_, ds := load(t, "[[vars]]\nname='c'\nkind='ram'\n")
	if d := find(ds, KeyRAMNoRange); d == nil || d.Line != 1 {
		t.Fatalf("%v", ds)
	}
	_, ds = load(t, "ram_start=0xC000\nram_end=0xC00F\n[[vars]]\nname='c'\nkind='ram'\nsize=17\n")
	if find(ds, KeyRAMFull) == nil {
		t.Fatalf("%v", ds)
	}
}

func TestExclusiveGroupsShare(t *testing.T) {
	src := `exclusive = ["menu", "game"]
[[vars]]
name = "m1"
kind = "zp"
type = "array 100"
group = "menu"
[[vars]]
name = "g1"
kind = "zp"
type = "array 100"
group = "game"
[[vars]]
name = "other"
kind = "zp"
type = "array 8"
`
	l, ds := load(t, src)
	if len(ds) != 0 {
		t.Fatalf("%v", ds)
	}
	if byName(l, "m1").Addr != byName(l, "g1").Addr {
		t.Errorf("exclusive groups do not share: $%X $%X", byName(l, "m1").Addr, byName(l, "g1").Addr)
	}
	if o := byName(l, "other").Addr; o < byName(l, "m1").Addr+100 {
		t.Errorf("a group-less variable shares: $%X", o)
	}
	if n := len(l.ZP[byName(l, "m1").Addr].Users); n != 2 {
		t.Errorf("users %d", n)
	}
	// Without exclusive the two overlap check fails when fixed.
	_, ds = load(t, strings.Replace(src, `exclusive = ["menu", "game"]`, "", 1)+"[[vars]]\nname='f1'\nkind='zp'\naddress=0x40\ngroup='menu'\n[[vars]]\nname='f2'\nkind='zp'\naddress=0x40\ngroup='game'\n")
	if find(ds, KeyOverlap) == nil {
		t.Fatalf("%v", ds)
	}
	_, ds = load(t, "exclusive = ['nobody']\n")
	if d := find(ds, KeyGroupUnused); d == nil || d.Line != 1 {
		t.Fatalf("%v", ds)
	}
}

func TestZeroPageFull(t *testing.T) {
	l, ds := load(t, "[[vars]]\nname='va'\nkind='zp'\ntype='array 100'\n[[vars]]\nname='vb'\nkind='zp'\ntype='array 60'\n")
	if d := find(ds, KeyZPFull); d == nil || d.Line != 5 || d.Severity != toolchain.Error {
		t.Fatalf("%v", ds)
	}
	if byName(l, "vb").Placed {
		t.Error("b placed")
	}
}

func TestParseChecks(t *testing.T) {
	cases := []struct {
		src  string
		key  string
		line int
	}{
		{"colour = 3\n", KeyUnknownKey, 1},
		{"[extra]\nx=1\n", KeyUnknownKey, 1},
		{"[[vars]]\nname='va'\nkind='zp'\nprogram='x'\n", KeyForbidden, 4},
		{"[[vars]]\nname='va'\nkind='zp'\ncolor=3\n", KeyUnknownKey, 4},
		{"[[vars]]\nname='a b'\nkind='zp'\n", KeyBadName, 2},
		{"[[vars]]\nname='lda'\nkind='zp'\n", KeyBadName, 2},
		{"[[vars]]\nname='va'\nkind='zp'\n[[vars]]\nname='va'\nkind='zp'\n", KeyDupName, 5},
		{"[[vars]]\nname='va'\nkind='rom'\n", KeyBadKind, 3},
		{"[[vars]]\nname='va'\n", KeyMissing, 1},
		{"[[vars]]\nkind='zp'\n", KeyMissing, 1},
		{"[[vars]]\nname='va'\nkind='zp'\ntype='float'\n", KeyBadType, 4},
		{"[[vars]]\nname='va'\nkind='zp'\ntype='word'\nsize=3\n", KeySizeClash, 5},
		{"[[vars]]\nname='va'\nkind='zp'\ntype='array'\n", KeyMissing, 1},
		{"[[vars]]\nname='va'\nkind='zp'\nsize=-4\n", KeyBadValue, 4},
		{"[[vars]]\nname='va'\nkind='zp'\naddress='zzz'\n", KeyBadValue, 4},
		{"keep_basic = 'yes'\n", KeyBadValue, 1},
		{"\n\nram_start = 0xC000\n", KeyMissing, 3},
		{"zp_start = 400\n", KeyBadValue, 1},
		{"dialects = ['cobol']\n", KeyBadValue, 1},
		{"[[vars]\nname=\n", KeyToml, 2},
	}
	for _, c := range cases {
		_, ds := load(t, c.src)
		d := find(ds, c.key)
		if d == nil {
			t.Errorf("%q: no %s in %v", c.src, c.key, ds)
			continue
		}
		if d.Line != c.line || d.File != FileName || d.Severity != toolchain.Error || d.Tool != Tool {
			t.Errorf("%q: %+v, want line %d", c.src, *d, c.line)
		}
	}
	// $-numbers in strings, limits.
	l, ds := load(t, "ram_start='$C000'\nram_end='0xC0FF'\n[[vars]]\nname='xx'\nkind='ram'\naddress='$C010'\n")
	if len(ds) != 0 || byName(l, "xx").Addr != 0xC010 {
		t.Fatalf("%v", ds)
	}
	if _, ds := Parse(bytes.Repeat([]byte("#"), MaxFile+1)); find(ds, KeyTooBig) == nil {
		t.Error("too big")
	}
	var many strings.Builder
	for i := 0; i < MaxVars+1; i++ {
		many.WriteString("[[vars]]\nname='va'\nkind='zp'\n")
	}
	if _, ds := Parse([]byte(many.String())); find(ds, KeyTooMany) == nil {
		t.Error("too many")
	}
}

func TestCRLFAndMultilineValues(t *testing.T) {
	src := "exclusive = [\r\n  \"a\",\r\n  \"b\"\r\n]\r\n[[vars]]\r\nname = \"x\"\r\nkind = \"zp\"\r\nbogus = 1\r\n"
	_, ds := load(t, src)
	d := find(ds, KeyUnknownKey)
	if d == nil || d.Line != 8 {
		t.Fatalf("%v", ds)
	}
}

func TestMachineWithoutKnowledge(t *testing.T) {
	sp, _ := Parse([]byte("[[vars]]\nname='va'\nkind='zp'\ntype='array 16'\n"))
	l, ds := Allocate(sp, "vic20", false)
	if byName(l, "va").Addr != 2 || find(ds, KeyMachine) == nil || find(ds, KeyMachine).Severity != toolchain.Info {
		t.Fatalf("%+v %v", byName(l, "va"), ds)
	}
}

func TestMemdocInfo(t *testing.T) {
	n, text := CellInfo("c64", 0xA0, "en")
	if n != "TIME" || !strings.Contains(text, "KERNAL") {
		t.Fatalf("%q %q", n, text)
	}
	if _, pl := CellInfo("c64", 0xA0, "pl"); pl == text || pl == "" {
		t.Fatal("no Polish text")
	}
}

func TestMarkerProtection(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "gen", "vars.inc")
	l, _ := load(t, sample)
	data := Generate(l, "acme")
	if r, err := WriteFile(p, data); r != Written || err != nil {
		t.Fatalf("%v %v", r, err)
	}
	if r, _ := WriteFile(p, data); r != Unchanged {
		t.Fatalf("second write: %v", r)
	}
	if r, _ := WriteFile(p, append(data, "; more\n"...)); r != Written {
		t.Fatalf("changed: %v", r)
	}
	own := filepath.Join(dir, "own.inc")
	if err := os.WriteFile(own, []byte("my = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r, _ := WriteFile(own, data); r != Foreign {
		t.Fatalf("foreign: %v", r)
	}
	if b, _ := os.ReadFile(own); string(b) != "my = 1\n" {
		t.Fatal("the user's file was overwritten")
	}
}

func TestPaths(t *testing.T) {
	m := Paths("build/gen/vars", []string{"acme"})
	if m["acme"] != "build/gen/vars.inc" {
		t.Fatal(m)
	}
	m = Paths("build/gen/vars", []string{"acme", "kickass", "c"})
	if m["acme"] != "build/gen/vars.acme.inc" || m["c"] != "build/gen/vars.h" {
		t.Fatal(m)
	}
}

func TestGenerateFormats(t *testing.T) {
	l, _ := load(t, sample)
	want := map[string][]string{
		"acme":    {"p = $03 ; zp, ptr, 2 bytes", "buf = $C000", "; Generated by PageZero from vars.toml"},
		"64tass":  {"va = $02", "w = $C080"},
		"kickass": {".label va = $02 // zp, byte, 1 byte", "// Generated by PageZero"},
		"ca65":    {"tab = $05"},
		"dasm":    {"va equ $02"},
		"c": {"#define va_ADDR 0x02u", "#define va (*(volatile unsigned char *)va_ADDR)",
			"#define p (*(unsigned char * volatile *)p_ADDR)", "#define tab ((volatile unsigned char *)tab_ADDR)",
			"#define w (*(volatile unsigned int *)w_ADDR)", "#ifndef PZ_VARS_H"},
	}
	for d, subs := range want {
		out := string(Generate(l, d))
		for _, s := range subs {
			if !strings.Contains(out, s) {
				t.Errorf("%s: missing %q in\n%s", d, s, out)
			}
		}
		if strings.Contains(out, "\r") || !IsGenerated([]byte(out)) {
			t.Errorf("%s: carriage return or no marker", d)
		}
	}
}

// TestGeneratedAssembles assembles the ACME and 64tass include files with the
// built-in assembler and checks the addressing modes the values give.
func TestGeneratedAssembles(t *testing.T) {
	l, _ := load(t, sample)
	for _, tc := range []struct {
		d       string
		dialect zpasm.Dialect
		main    string
	}{
		{"acme", zpasm.ACME, "* = $2000\n!source \"vars.inc\"\n lda va\n sta buf\n lda (p),y\n sta w+1\n ldx tab,y\n"},
		{"64tass", zpasm.Tass64, "* = $2000\n.include \"vars.inc\"\n lda va\n sta buf\n lda (p),y\n sta w+1\n ldx tab,y\n"},
	} {
		r := zpasm.Assemble(zpasm.Options{Dialect: tc.dialect, Entry: "main.asm",
			Files: zpasm.MapSource{"main.asm": tc.main, "vars.inc": string(Generate(l, tc.d))}})
		if !r.OK() {
			t.Fatalf("%s: %v", tc.d, r.Diagnostics)
		}
		want := []byte{0xA5, 0x02, 0x8D, 0x00, 0xC0, 0xB1, 0x03, 0x8D, 0x81, 0xC0, 0xB6, 0x05}
		// ldx tab,y is zp,y: B6; the others are zp, absolute and (zp),y.
		if !bytes.Equal(r.Image(), want) {
			t.Errorf("%s: % X, want % X", tc.d, r.Image(), want)
		}
	}
}

func TestGenerateCC65(t *testing.T) {
	l, _ := load(t, sample)
	h := string(Generate(l, "cc65"))
	for _, w := range []string{"extern unsigned char va;", `#pragma zpsym ("va");`, "extern unsigned char *p;", `#pragma zpsym ("p");`,
		"extern unsigned char tab[16];", `#pragma zpsym ("tab");`, "extern unsigned char buf[40];", "extern unsigned int w;", "#define va_ADDR 0x02u"} {
		if !strings.Contains(h, w) {
			t.Errorf("missing %q in\n%s", w, h)
		}
	}
	if strings.Contains(h, `zpsym ("buf")`) || strings.Contains(h, `zpsym ("w")`) {
		t.Error("ram variable as zero page symbol")
	}
	a := string(GenerateCC65Asm(l))
	for _, w := range []string{".exportzp _va = $02", ".exportzp _tab = $05", ".export _buf = $C000", ".export _w = $C080"} {
		if !strings.Contains(a, w) {
			t.Errorf("missing %q in\n%s", w, a)
		}
	}
	if !IsGenerated([]byte(a)) || !IsGenerated([]byte(h)) {
		t.Error("marker")
	}
	m := Paths("g/v", []string{"c", "cc65"})
	if m["c"] != "g/v.h" || m["cc65"] != "g/v.cc65.h" || CC65AsmPath("g/v", []string{"c", "cc65"}) != "g/v.cc65.s" || CC65AsmPath("g/v", []string{"cc65"}) != "g/v.s" {
		t.Fatal(m)
	}
}
