package mcassist

import (
	"reflect"
	"testing"
)

func TestScanAsm(t *testing.T) {
	src := "!source \"lib/util.asm\"\n!cpu 6510\nstart: jsr util\n VIC = $d000\n !to \"x\"\n"
	sc := ScanAsm([]byte(src), ACME)
	if !reflect.DeepEqual(sc.Names, []string{"VIC", "start"}) {
		t.Errorf("names %v", sc.Names)
	}
	if !reflect.DeepEqual(sc.Includes, []string{"lib/util.asm"}) {
		t.Errorf("includes %v", sc.Includes)
	}
	if !sc.Illegal {
		t.Error("!cpu 6510 not seen")
	}
	if sc := ScanAsm([]byte("start: rts\n"), ACME); sc.Illegal || len(sc.Includes) != 0 {
		t.Errorf("plain file: %+v", sc)
	}
	for _, c := range []struct {
		d    Dialect
		src  string
		want []string
	}{
		{CA65, ".include \"a.inc\"\n.import foo\n", []string{"a.inc"}},
		{Tass64, ".include \"a.asm\"\n.binclude \"b.asm\"\n.binary \"c.bin\"\n", []string{"a.asm"}},
		{KickAss, "#import \"a.asm\"\n.import source \"b.asm\"\n.import binary \"c.bin\"\n", []string{"a.asm", "b.asm"}},
		{DASM, " include \"a.asm\"\n incbin \"b.bin\"\n", []string{"a.asm"}},
	} {
		got := ScanAsm([]byte(c.src), c.d).Includes
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: includes %v, want %v", c.d, got, c.want)
		}
	}
}

func TestAsmTargetWideChecks(t *testing.T) {
	ext := map[string]bool{"util": true}
	cases := []struct {
		name string
		src  string
		opt  AsmOptions
		code string
		want int
	}{
		{"include without the target's names is opaque", "!source \"u.asm\"\n jsr util\n", AsmOptions{Dialect: ACME, Complete: true}, CodeUndefLabel, 0},
		{"name from another file", "!source \"u.asm\"\n jsr util\n", AsmOptions{Dialect: ACME, Complete: true, External: ext}, CodeUndefLabel, 0},
		{"undefined everywhere", "!source \"u.asm\"\n jsr nowhere\n", AsmOptions{Dialect: ACME, Complete: true, External: ext}, CodeUndefLabel, 1},
		{"illegal, cpu set in another file", " lax $10\n", AsmOptions{Dialect: ACME, Complete: true, IllegalOK: true}, CodeIllegal, 0},
		{"code under the KERNAL", "* = $e000\n nop\n", AsmOptions{Dialect: ACME, Complete: true}, CodeSegment, 1},
		{"cartridge image under the KERNAL", "* = $e000\n nop\n", AsmOptions{Dialect: ACME, Complete: true, ROM: true}, CodeSegment, 0},
		{"illegal, cpu set nowhere", " lax $10\n", AsmOptions{Dialect: ACME, Complete: true}, CodeIllegal, 1},
	}
	for _, c := range cases {
		got := 0
		for _, f := range Asm([]byte(c.src), c.opt) {
			if f.Code == c.code {
				got++
			}
		}
		if got != c.want {
			t.Errorf("%s: %d findings of %s, want %d", c.name, got, c.code, c.want)
		}
	}
}
