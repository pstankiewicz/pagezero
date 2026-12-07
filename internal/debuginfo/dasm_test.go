package debuginfo

import (
	"fmt"
	"strings"
	"testing"
)

// dasmRow formats a listing line as DASM's outlistfile does (src/main.c of
// DASM 2.20): "%7ld %c", sftos(pc) = "%04lx " + 5 + 4 + 4 + 4 blanks, four
// byte slots of "%02x " and the flag column in place of the last blank.
func dasmRow(line int, pc int, unknown bool, flag byte, bytes []byte, src string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%7d  %04x ", line, pc)
	if unknown {
		b.WriteString("???? ")
	} else {
		b.WriteString("     ")
	}
	b.WriteString("            ") // str, eqm, ( R S ) (4+4+4)
	b.WriteString("  ")
	// "(" "R" "S" ")" are 4 more columns
	s := b.String()
	// The flags are 4+4+4 blanks and then 4 flag columns: 22 characters in all.
	s = s[:9+5] + strings.Repeat(" ", 22-5)
	for i := 0; i < 4; i++ {
		if i < len(bytes) {
			s += fmt.Sprintf("%02x ", bytes[i])
		} else {
			s += "   "
		}
	}
	s = s[:len(s)-1] + string(flag)
	return s + fmt.Sprintf("%-10s %s", "", src)
}

// tabit is the tab compression of DASM's listing writer, ported from main.c.
func tabit(in string) string {
	buf := []byte(in)
	out := make([]byte, 0, len(buf))
	j := 0
	for _, c := range buf {
		out = append(out, c)
		if c == '\t' {
			for j > 0 && out[len(out)-2] == ' ' {
				out = append(out[:len(out)-2], '\t')
				j--
			}
			j = 0
		}
		if j == 7 && c == ' ' && len(out) > 1 && out[len(out)-2] == ' ' {
			k := len(out) - 1
			for k >= 0 && out[k] == ' ' {
				k--
			}
			out = append(out[:k+1], '\t')
		}
		j = (j + 1) & 7
	}
	return strings.TrimRight(string(out), " \t")
}

func dasmListing(rows ...string) []byte {
	return []byte(strings.Join(rows, "\n") + "\n")
}

func TestParseDASMListing(t *testing.T) {
	data := dasmListing(
		"------- FILE main.asm LEVEL 1 PASS 2",
		dasmRow(1, 0, false, ' ', nil, "processor 6502"),
		dasmRow(2, 0x1000, false, ' ', nil, "org $1000"),
		dasmRow(4, 0x1000, false, ' ', []byte{0xa9, 0}, "start lda #0"),
		tabit(dasmRow(5, 0x1002, false, ' ', []byte{0x8d, 0x20, 0xd0}, "sta $d020")),
		dasmRow(6, 0x1005, false, '*', []byte{1, 2, 3, 4}, ".byte 1,2,3,4,5,6"),
		"------- FILE lib.asm LEVEL 2 PASS 2",
		tabit(dasmRow(1, 0x100b, false, ' ', []byte{0x60}, "util rts")),
		"------- FILE main.asm",
		dasmRow(9, 0x100c, false, ' ', []byte{0x4c, 0, 0x10}, "jmp start"),
		dasmRow(10, 0x100f, true, ' ', []byte{0x20, 0, 0}, "jsr later"),
	)
	b := NewBuilder(Resolver{Root: t.TempDir()})
	b.ParseDASMListing(data)
	in := b.Info()
	for _, c := range []struct {
		addr uint16
		file string
		line int
	}{{0x1000, "main.asm", 4}, {0x1001, "main.asm", 4}, {0x1002, "main.asm", 5}, {0x1004, "main.asm", 5},
		{0x1005, "main.asm", 6}, {0x100a, "main.asm", 6}, {0x100b, "lib.asm", 1}, {0x100c, "main.asm", 9}, {0x100e, "main.asm", 9}} {
		loc, ok := in.LineAt(c.addr)
		if !ok || loc.File != c.file || loc.Line != c.line {
			t.Errorf("$%04X: %+v %v, want %s:%d", c.addr, loc, ok, c.file, c.line)
		}
	}
	if _, ok := in.LineAt(0x0fff); ok {
		t.Error("an address before the code has a line")
	}
	// The line with a "*" ends where the next line of code starts.
	if r := in.AddrsOf("main.asm", 6); len(r) != 1 || r[0].Start != 0x1005 || r[0].End != 0x100b {
		t.Errorf("AddrsOf(6): %+v", r)
	}
	// A data directive is data, code is not.
	if l, _ := in.LineAt(0x1005); !l.Data {
		t.Error(".byte line not marked as data")
	}
	if l, _ := in.LineAt(0x1000); l.Data {
		t.Error("code line marked as data")
	}
	if r := in.AddrsOf("main.asm", 2); r != nil {
		t.Errorf("a directive without bytes has %+v", r)
	}
}

func TestParseDASMListingSkipsGarbage(t *testing.T) {
	b := NewBuilder(Resolver{Root: t.TempDir()})
	b.ParseDASMListing([]byte("------- FILE a.asm LEVEL 1 PASS 2\nnot a listing line\n     12  zzzz a9 00\n\n" + strings.Repeat("x", 5000) + "\n"))
	if b.Info().NumLines() != 0 {
		t.Error("garbage gave lines")
	}
}

func TestParseDASMSymbols(t *testing.T) {
	b := NewBuilder(Resolver{Root: t.TempDir()})
	b.ParseDASMSymbols([]byte("--- Symbol List (sorted by symbol)\nstart                    1000 \nborder                   d020 (R )\nbig 12345\nm                        0000 eqm\n--- End of Symbol List.\n"))
	in := b.Info()
	if s, ok := in.Lookup("start"); !ok || s.Addr != 0x1000 {
		t.Errorf("start: %+v %v", s, ok)
	}
	if s, ok := in.Lookup("border"); !ok || s.Addr != 0xD020 {
		t.Errorf("border: %+v %v", s, ok)
	}
	for _, n := range []string{"big", "m", "---"} {
		if _, ok := in.Lookup(n); ok {
			t.Errorf("%q was kept", n)
		}
	}
}

func TestParseDASMListingMacros(t *testing.T) {
	data := dasmListing(
		"------- FILE main.asm LEVEL 1 PASS 1",
		dasmRow(7, 0x1000, false, ' ', []byte{0xa9, 0}, "start lda #0"),
		dasmRow(0, 0x1002, false, ' ', nil, "border 5"),
		dasmRow(1, 0x1002, false, ' ', []byte{0xa9, 5}, "lda #5"),
		dasmRow(0, 0x1004, false, ' ', nil, "inner"),
		dasmRow(1, 0x1004, false, ' ', []byte{0xea}, "nop"),
		dasmRow(2, 0x1005, false, ' ', []byte{0x8d, 0x20, 0xd0}, "sta $d020"),
		dasmRow(9, 0x1008, false, ' ', []byte{0x60}, "rts"),
	)
	b := NewBuilder(Resolver{Root: t.TempDir()})
	b.ParseDASMListing(data)
	in := b.Info()
	for addr, line := range map[uint16]int{0x1000: 7, 0x1002: 8, 0x1003: 8, 0x1004: 8, 0x1005: 8, 0x1007: 8, 0x1008: 9} {
		if loc, ok := in.LineAt(addr); !ok || loc.Line != line {
			t.Errorf("$%04X: %+v %v, want line %d", addr, loc, ok, line)
		}
	}
}
