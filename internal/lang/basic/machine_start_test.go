package basic

import (
	"strings"
	"testing"
)

func TestDetectDialectFromLoadAddress(t *testing.T) {
	for _, c := range []struct {
		prg  []byte
		want *Dialect
	}{
		{[]byte{0x01, 0x10}, BASIC35},
		{[]byte{0x01, 0x1c}, BASIC7},
		{[]byte{0x01, 0x40}, BASIC7}, // after GRAPHIC: $4001
		{[]byte{0x01, 0x08}, nil},
		{[]byte{0x01}, nil},
	} {
		if got := DetectDialect(c.prg); got != c.want {
			t.Errorf("% x: %v", c.prg, got)
		}
	}
}

func TestBASIC7AtGraphicStart(t *testing.T) {
	prg, lines, _ := Tokenize([]byte("10 dopen#1,\"a\"\n20 end\n"), Options{Dialect: BASIC7, LoadAddress: 0x4001})
	if prg[0] != 0x01 || prg[1] != 0x40 || lines[0].Address != 0x4001 {
		t.Fatalf("% x %+v", prg[:2], lines[0])
	}
	if next := uint16(prg[2]) | uint16(prg[3])<<8; next != 0x4001+uint16(lines[0].Size) {
		t.Errorf("link %04x", next)
	}
	text, d, err := DetokenizeAuto(prg, nil)
	if err != nil || d != BASIC7 || !strings.HasPrefix(string(text), "   10 dopen#1,\"a\"\n   20 end") {
		t.Errorf("%q %v %v", text, d, err)
	}
	// An address that says nothing keeps the caller's dialect.
	prg[0], prg[1] = 0x01, 0x08
	if _, d, _ := DetokenizeAuto(prg, BASIC7); d != BASIC7 {
		t.Errorf("default dialect lost: %v", d)
	}
}
