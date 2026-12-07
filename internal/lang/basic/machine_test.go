package basic

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

func TestMachineTokens(t *testing.T) {
	cases := []struct {
		d    *Dialect
		src  string
		body []byte
	}{
		{BASIC35, "10 color 1,2", []byte{0xe7, 0x20, '1', ',', '2'}},
		{BASIC35, "10 do", []byte{0xeb}},
		{BASIC35, "10 dopen", []byte{0xeb, 'P', 'E', 'N'}}, // no DOPEN in 3.5
		{BASIC7, "10 dopen", []byte{0xfe, 0x0d}},
		{BASIC7, "10 pot(1)", []byte{0xce, 0x02, '(', '1', ')'}},
		{BASIC7, "10 pO(1)", []byte{0xce, 0x02, '(', '1', ')'}}, // prefix tables come first in the ROM
		{BASIC7, "10 poK 1,2", []byte{0x97, 0x20, '1', ',', '2'}},
		{BASIC7, "10 sT", []byte{0xfe, 0x1f}},
		{BASIC35, "10 sT", []byte{0x90}},
		{BASIC7, "10 rem dopen", []byte{0x8f, ' ', 'D', 'O', 'P', 'E', 'N'}},
		{BASIC7, "10 ?1", []byte{0x99, '1'}},
	}
	for _, c := range cases {
		prg, _, diags := Tokenize([]byte(c.src+"\n"), Options{Dialect: c.d})
		if HasErrors(diags) || prg == nil {
			t.Fatalf("%s %q: %v", c.d.ID, c.src, diags)
		}
		body := prg[6 : len(prg)-3]
		if !bytes.Equal(body, c.body) {
			t.Errorf("%s %q: % x, want % x", c.d.ID, c.src, body, c.body)
		}
	}
}

func TestMachineLoadAddressAndLinks(t *testing.T) {
	for _, c := range []struct {
		d    *Dialect
		load uint16
	}{{BASIC35, 0x1001}, {BASIC7, 0x1c01}} {
		prg, lines, _ := Tokenize([]byte("10 print 1\n20 end\n"), Options{Dialect: c.d})
		if got := uint16(prg[0]) | uint16(prg[1])<<8; got != c.load {
			t.Errorf("%s load %04x", c.d.ID, got)
		}
		next := uint16(prg[2]) | uint16(prg[3])<<8
		if next != c.load+uint16(lines[0].Size) {
			t.Errorf("%s link %04x", c.d.ID, next)
		}
		if lines[0].Address != c.load {
			t.Errorf("%s address %04x", c.d.ID, lines[0].Address)
		}
	}
	prg, _, _ := Tokenize([]byte("#dialect c128\n10 end\n"), Options{})
	if prg[0] != 0x01 || prg[1] != 0x1c {
		t.Errorf("directive: % x", prg[:2])
	}
}

func TestMachineRoundTrip(t *testing.T) {
	for _, d := range []*Dialect{BASIC35, BASIC7} {
		var src strings.Builder
		n := 0
		for _, w := range d.Words() {
			n += 10
			src.WriteString(strconv.Itoa(n) + " " + w.Text + "\n")
		}
		prg, _, diags := Tokenize([]byte(src.String()), Options{Dialect: d})
		if HasErrors(diags) {
			t.Fatalf("%s: %v", d.ID, diags)
		}
		got, err := DetokenizeDialect(prg, d)
		if err != nil {
			t.Fatal(err)
		}
		again, _, _ := Tokenize(got, Options{Dialect: d})
		if !bytes.Equal(again, prg) {
			t.Errorf("%s: listing does not tokenize back", d.ID)
		}
		for _, w := range d.Words() {
			if !strings.Contains(string(got), " "+w.Text+"\n") {
				t.Errorf("%s: %q not listed", d.ID, w.Text)
			}
		}
	}
}

func TestMachineAbbreviationIn(t *testing.T) {
	for _, c := range []struct {
		d       *Dialect
		word, w string
	}{{BASIC7, "poke", "poK"}, {BASIC35, "poke", "pO"}, {BASIC7, "dopen", "dO"}} {
		if got := AbbreviationIn(c.d, c.word); got != c.w {
			t.Errorf("%s %s: %q, want %q", c.d.ID, c.word, got, c.w)
		}
	}
}

func TestMachineDetokenizeUnknown(t *testing.T) {
	prg := []byte{0x01, 0x1c, 0x0f, 0x1c, 0x0a, 0x00, 0xce, 0x01, 0xfe, 0x20, 0xfe, 0x99, 0xcc, 0xce, 0xff, 0x00, 0x00, 0x00}
	got, err := DetokenizeDialect(prg, BASIC7)
	if err != nil || string(got) != "   10 ($fe99)rgr($ceff)\n" {
		t.Errorf("%q %v", got, err)
	}
}
