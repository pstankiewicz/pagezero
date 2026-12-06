package debuginfo

import "testing"

const dasmList = `------- FILE main.asm LEVEL 1 PASS 2
      1  0000 ????				      processor	6502
      2  1000					      org	$1000
      3  1000
      4  1000		       a9 00	   start      lda	#0
      5  1002		       8d 20 d0 	      sta	$d020
      6  1005		       01 02 03 04	      .byte	1,2,3,4
         1009		       05 06
------- FILE lib.asm LEVEL 2 PASS 2
      1  100b		       60	   util       rts
------- FILE main.asm LEVEL 1 PASS 2
      9  100c		       4c 00 10 	      jmp	start
`

func TestParseDASMListing(t *testing.T) {
	b := NewBuilder(Resolver{Root: t.TempDir()})
	b.ParseDASMListing([]byte(dasmList))
	in := b.Info()
	for _, c := range []struct {
		addr uint16
		file string
		line int
	}{{0x1000, "main.asm", 4}, {0x1001, "main.asm", 4}, {0x1002, "main.asm", 5}, {0x1005, "main.asm", 6},
		{0x100a, "main.asm", 6}, {0x100b, "lib.asm", 1}, {0x100d, "main.asm", 9}} {
		loc, ok := in.LineAt(c.addr)
		if !ok || loc.File != c.file || loc.Line != c.line {
			t.Errorf("$%04X: %+v %v, want %s:%d", c.addr, loc, ok, c.file, c.line)
		}
	}
	if _, ok := in.LineAt(0x1010); ok {
		t.Error("an address after the code has a line")
	}
	if r := in.AddrsOf("main.asm", 6); len(r) != 1 || r[0].Start != 0x1005 || r[0].End != 0x100b {
		t.Errorf("AddrsOf: %+v", r)
	}
}

func TestParseDASMSymbols(t *testing.T) {
	b := NewBuilder(Resolver{Root: t.TempDir()})
	b.ParseDASMSymbols([]byte("--- Symbol List\nstart                    1000\nborder                   d020 (R )\nbig 12345\n"))
	in := b.Info()
	if s, ok := in.Lookup("start"); !ok || s.Addr != 0x1000 {
		t.Errorf("start: %+v %v", s, ok)
	}
	if s, ok := in.Lookup("border"); !ok || s.Addr != 0xD020 {
		t.Errorf("border: %+v %v", s, ok)
	}
	if _, ok := in.Lookup("big"); ok {
		t.Error("a value over $FFFF was kept")
	}
}
