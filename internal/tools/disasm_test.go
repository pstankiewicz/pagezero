package tools

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"

	"pagezero/internal/gfx/source"
	"pagezero/internal/zpasm"
)

func assembleSrc(t *testing.T, d source.Dialect, src string) []byte {
	t.Helper()
	zd := zpasm.ACME
	if d == source.Tass64 {
		zd = zpasm.Tass64
	}
	r := zpasm.Assemble(zpasm.Options{Dialect: zd, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}})
	if !r.OK() {
		t.Fatalf("%s: %v\n%s", d, r.Diagnostics, src)
	}
	return r.PRG()
}

func roundTrip(t *testing.T, prg []byte, m *Marks) {
	t.Helper()
	l, err := Disassemble(prg, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []source.Dialect{source.ACME, source.Tass64} {
		src := l.ExportSource(ExportOpts{Dialect: d, Name: "x.prg"})
		if got := assembleSrc(t, d, src); !bytes.Equal(got, prg) {
			t.Fatalf("%s: round trip differs (len %d vs %d)\n%s", d, len(got), len(prg), head(src))
		}
	}
}

func head(s string) string {
	if len(s) > 1500 {
		return s[:1500]
	}
	return s
}

func TestRoundTripAllOpcodes(t *testing.T) {
	prg := []byte{0x00, 0xC0}
	for op := 0; op < 256; op++ {
		prg = append(prg, byte(op), 0x10, 0x00) // operands below $100: forced absolute
	}
	roundTrip(t, prg, nil)
	prg = []byte{0x00, 0xC0}
	for op := 0; op < 256; op++ {
		prg = append(prg, byte(op), 0x05, 0xC0) // operands inside the program
	}
	roundTrip(t, prg, nil)
}

func TestRoundTripRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for range 20 {
		n := 1 + rng.Intn(600)
		prg := make([]byte, n+2)
		rng.Read(prg)
		prg[0], prg[1] = 0x00, byte(0x10+rng.Intn(0x60))
		m := NewMarks(n)
		load := int(prg[0]) | int(prg[1])<<8
		for range 5 {
			a := load + rng.Intn(n)
			m.Set(load, a, a+rng.Intn(20), MarkKind(rng.Intn(3)))
		}
		roundTrip(t, prg, m)
	}
}

func TestBasicStubIsData(t *testing.T) {
	src := "* = $0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\nstart inc $d020\n jmp start\n"
	prg := assembleSrc(t, source.ACME, src)
	l, _ := Disassemble(prg, nil)
	if l.Lines[0].Kind != LineData || !l.Lines[0].Auto {
		t.Fatalf("first line %+v", l.Lines[0])
	}
	var jmp *Line
	for i := range l.Lines {
		if l.Lines[i].Op.Mnemonic == "JMP" {
			jmp = &l.Lines[i]
		}
	}
	if jmp == nil || jmp.Target != 0x080d || l.Labels[0x080d] == "" {
		t.Fatalf("jmp %+v labels %v", jmp, l.Labels)
	}
	if !strings.Contains(l.Text(*jmp), "L080D") {
		t.Fatal(l.Text(*jmp))
	}
	roundTrip(t, prg, nil)
	// marking the stub as code turns it into instructions
	m := NewMarks(len(prg) - 2)
	m.Set(0x801, 0x801, 0x80d, MarkCode)
	l, _ = Disassemble(prg, m)
	if l.Lines[0].Kind == LineData {
		t.Fatal("code mark ignored")
	}
}

func TestOtherDialectsText(t *testing.T) {
	prg := []byte{0x00, 0xC0, 0xAD, 0x10, 0x00, 0xEA}
	l, _ := Disassemble(prg, nil)
	for d, want := range map[source.Dialect]string{
		source.Tass64: "lda @w $0010", source.KickAss: "lda.abs $0010", source.CA65: "lda a:$0010", source.DASM: "lda.w $0010",
	} {
		if s := l.ExportSource(ExportOpts{Dialect: d}); !strings.Contains(s, want) {
			t.Errorf("%s: %s", d, s)
		}
	}
	if _, err := Disassemble([]byte{1}, nil); err == nil {
		t.Fatal("short")
	}
}
