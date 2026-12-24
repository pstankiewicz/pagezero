package debugger

// Cases for the logpoint formatter, the instruction decoder, the text
// monitor parsers and a few helpers. Some are ported from the C64 Studio
// plugin's tests (MIT; see THIRD_PARTY_NOTICES.md): stopwatch parsing and
// JAM detection.

import (
	"testing"
)

func TestFormatLog(t *testing.T) {
	regs := Registers{A: 0x41, X: 12, Y: 0, SP: 0xF8, PC: 0x0812, P: 0x21}
	mem := func(a uint16, n int) ([]byte, error) {
		if a == 0xD020 {
			return []byte{0x0E}, nil
		}
		return []byte{0x34, 0x12}[:n], nil
	}
	for _, tc := range []struct{ in, want string }{
		{"plain", "plain"},
		{"{A}", "$41"},
		{"x={X:d}", "x=12"},
		{"{PC} {SP}", "$0812 $f8"},
		{"{$d020}", "$0e"},
		{"{$0400.w}", "$1234"},
		{"{P:c}", "nv-bdizC"},
	} {
		got, err := FormatLog(tc.in, regs, mem)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"{", "{nope}", "{A:q}", "{$zz}", "{$}"} {
		if _, err := FormatLog(bad, regs, mem); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDecoderLengths(t *testing.T) {
	want := map[byte]int{
		0x00: 1, 0x08: 1, 0x0A: 1, 0x18: 1, 0x20: 3, 0x40: 1, 0x4C: 3, 0x60: 1, 0x6C: 3,
		0xA9: 2, 0xA5: 2, 0xB5: 2, 0xAD: 3, 0xBD: 3, 0xB9: 3, 0xA1: 2, 0xB1: 2,
		0x10: 2, 0x90: 2, 0xD0: 2, 0xF0: 2, 0xEA: 1, 0xE8: 1, 0xCA: 1, 0x8E: 3, 0x91: 2,
		0xFE: 3, 0xE6: 2, 0xC0: 2, 0xE0: 2, 0xA2: 2, 0xA0: 2, 0x9D: 3, 0x99: 3, 0x96: 2,
	}
	for op, n := range want {
		if got := (DefaultDecoder{}).Len(op); got != n {
			t.Errorf("opcode %#02x: length %d, want %d", op, got, n)
		}
	}
	for op := 0; op < 256; op++ {
		if n := (DefaultDecoder{}).Len(byte(op)); n < 1 || n > 3 {
			t.Errorf("opcode %#02x: length %d", op, n)
		}
	}
}

func TestClassifyAccess(t *testing.T) {
	for _, tc := range []struct {
		op  byte
		acc accessClass
	}{
		{0xA5, accLoad}, {0x8D, accStore}, {0xEE, accRMW}, {0xFE, accRMW}, {0x91, accStore},
		{0xB1, accLoad}, {0xEA, accNone}, {0x4C, accNone}, {0x20, accNone}, {0x60, accNone},
	} {
		if _, acc := classify(tc.op); acc != tc.acc {
			t.Errorf("opcode %#02x: access %v, want %v", tc.op, acc, tc.acc)
		}
	}
}

func TestIsJAMAndBasicText(t *testing.T) {
	for _, op := range []byte{0x02, 0x12, 0x22, 0x32, 0x42, 0x52, 0x62, 0x72, 0x92, 0xB2, 0xD2, 0xF2} {
		if !isJAM(op) {
			t.Errorf("%#02x not a JAM", op)
		}
	}
	for _, op := range []byte{0x00, 0xEA, 0x60, 0xA9, 0x82} {
		if isJAM(op) {
			t.Errorf("%#02x is a JAM", op)
		}
	}
	if got := basicErrorText(0); got != "?ERROR 0" {
		t.Error(got)
	}
	if got := basicErrorText(300); got != "?ERROR 300" {
		t.Error(got)
	}
}

func TestParseStopwatch(t *testing.T) {
	for _, tc := range []struct {
		in string
		v  uint64
		ok bool
	}{
		{"Stopwatch: 123456 cycles\n(C:$e5cf) ", 123456, true},
		{"junk\nStopwatch:   7\nStopwatch: 9\n", 9, true},
		{"Stopwatch: x", 0, false},
		{"nothing", 0, false},
		{"Stopwatch: 99999999999999999999", 0, false},
	} {
		v, ok := parseStopwatch([]byte(tc.in))
		if v != tc.v || ok != tc.ok {
			t.Errorf("%q: %d %v", tc.in, v, ok)
		}
	}
	if !textAnswered([]byte("x\n(C:$e5cf) ")) || textAnswered([]byte("Stopwatch: 1")) || textAnswered(nil) {
		t.Error("textAnswered")
	}
	// The prompt of a drive as the default device (measured with VICE 3.10).
	for _, in := range []string{"Stopwatch:    3211981\n(8:$0503) ", "x\n(9:$0500) ", "x\n(10:$0500)", "x\n(11:$ffff) "} {
		if !textAnswered([]byte(in)) {
			t.Errorf("drive prompt %q not taken", in)
		}
	}
	// A dump line whose ASCII column ends in a prompt look-alike is not the
	// prompt (audit 65B, R65B-R1).
	for _, in := range []string{">8:0300  00 01 02 03 04 05 06 07  08 09 0a 0b 0c 0d 0e 0f   (C:$1234)\n", "x\n>C:0300  41 42  (C:$1234)", ">C:0300  (8:$1234)\r\n"} {
		if textAnswered([]byte(in)) {
			t.Errorf("dump line %q taken as a prompt", in)
		}
	}
	if textAnswered([]byte("x\n(7:$0500) ")) {
		t.Error("prompt of device 7 taken")
	}
}
