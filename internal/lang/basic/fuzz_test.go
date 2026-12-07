package basic

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func seedFuzz(f *testing.F) {
	for _, pattern := range []string{"*.bas", "*.prg"} {
		files, _ := filepath.Glob(filepath.Join("testdata", pattern))
		for _, name := range files {
			if b, err := os.ReadFile(name); err == nil {
				f.Add(b)
			}
		}
	}
	for _, s := range []string{"", "10 print \"{clr}\"\r\n20 goto 10", "print\n", "10 pO1,2:goT10", "10 \"{3 clr", "-5 end", "\x00\r\r\n"} {
		f.Add([]byte(s))
	}
}

// FuzzTokenize checks that no text breaks Tokenize and that the program it
// returns is well formed: link pointers lead from line to line, line
// numbers and addresses agree with LineInfo, and it lists back.
func FuzzTokenize(f *testing.F) {
	seedFuzz(f)
	f.Fuzz(func(t *testing.T, src []byte) {
		prg, lines, _ := Tokenize(src, Options{})
		_, _, _ = RenumberReport(src, 10, 10)
		if prg == nil {
			return
		}
		if len(prg) < 4 || prg[0] != 0x01 || prg[1] != 0x08 || !bytes.HasSuffix(prg, []byte{0, 0}) {
			t.Fatalf("malformed prg % x", prg)
		}
		addr := int(V2.LoadAddress())
		for i, l := range lines {
			if int(l.Address) != addr {
				t.Fatalf("line %d at $%04x, want $%04x", i, l.Address, addr)
			}
			off := addr - int(V2.LoadAddress()) + 2
			link := int(prg[off]) | int(prg[off+1])<<8
			num := int(prg[off+2]) | int(prg[off+3])<<8
			if num != l.Number || link != addr+l.Size {
				t.Fatalf("line %d: link $%04x number %d, info %+v", i, link, num, l)
			}
			if prg[off+l.Size-1] != 0 {
				t.Fatalf("line %d has no terminator", i)
			}
			addr += l.Size
		}
		if addr-int(V2.LoadAddress())+4 != len(prg) {
			t.Fatalf("program is %d bytes, lines end at $%04x", len(prg), addr)
		}
		if _, err := Detokenize(prg); err != nil {
			t.Fatalf("own output does not list: %v", err)
		}
	})
}

// FuzzDetokenize feeds arbitrary bytes: it must neither panic nor run away.
func FuzzDetokenize(f *testing.F) {
	seedFuzz(f)
	f.Fuzz(func(t *testing.T, prg []byte) {
		out, _ := Detokenize(prg)
		// A byte becomes at most "{CBM-POUND}" (11 bytes), plus a number
		// per line; a line takes 5 bytes at least.
		if len(out) > 12*len(prg)+8*maxListedLines {
			t.Fatalf("output of %d bytes for %d bytes of input", len(out), len(prg))
		}
	})
}

// trimAfterNumbers drops the blanks between each line number and its text:
// the tokenizer skips them, so they are not part of the program.
func trimAfterNumbers(text []byte) []byte {
	var out []byte
	for _, l := range bytes.Split(text, []byte("\n")) {
		l = bytes.TrimLeft(l, " ")
		n := 0
		for n < len(l) && l[n] >= '0' && l[n] <= '9' {
			n++
		}
		out = append(out, l[:n]...)
		out = append(out, ' ')
		out = append(out, bytes.TrimLeft(l[n:], " ")...)
		out = append(out, '\n')
	}
	return out
}

// FuzzRoundTrip lists what Tokenize makes and tokenizes the listing again:
// the second program must list the same as the first.
func FuzzRoundTrip(f *testing.F) {
	seedFuzz(f)
	f.Fuzz(func(t *testing.T, src []byte) {
		for _, c := range src {
			if c != '\n' && c != '\r' && (c < 0x20 || c > 0x7e) {
				return // raw control and high bytes list as {names} that only work in quotes
			}
		}
		prg, _, _ := Tokenize(src, Options{})
		if prg == nil {
			return
		}
		text, err := Detokenize(prg)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range bytes.Split(text, []byte("\n")) {
			if f := bytes.Fields(l); len(f) == 1 {
				return // a line that lists as just its number is dropped
			}
		}
		prg2, _, diags := Tokenize(text, Options{})
		if prg2 == nil {
			// Listings of bytes with no text form ({$xx} outside quotes,
			// tokens that print nothing) need not read back.
			return
		}
		text2, err := Detokenize(prg2)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(trimAfterNumbers(text), trimAfterNumbers(text2)) {
			t.Fatalf("source %q\nlisting  %q\nrelisted %q\ndiags %v", src, text, text2, diags)
		}
	})
}
