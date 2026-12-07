package debuginfo

import "testing"

// Lines as DASM 2.20 wrote them (tabs kept).
const dasmListing = "------- FILE main.asm LEVEL 1 PASS 2\n" +
	"      1  1014\t\t\t\t\t      processor\t6502\n" +
	"      2  1000\t\t\t\t\t      org\t$1000\n" +
	"      3  1000\t\t       bd 10 20    loop       lda\t$2010,x\n" +
	"      4  1003\t\t       8d 20 d0 \t      sta\t$d020\n" +
	"      5  1006\t\t       ca\t\t      dex\n" +
	"      6  1007\t\t       01 02 03 04*lbl\t      .byte.b\t1,2,3,4,5,6\n" +
	"      7  100d\t\t       00 00 00 00*\t      ds\t5\n" +
	"      8  1012\t\t\t\t   be\n" +
	"      9  1012\t\t       60\t\t      rts\n" +
	"------- FILE inc.asm LEVEL 2 PASS 2\n" +
	"      0  1013\t\t\t\t\t      include\t\"inc.asm\"\n" +
	"      1  1013\t\t       ea\t   extra      nop\n" +
	"------- FILE main.asm\r\n"

func TestDasmListing(t *testing.T) {
	in := parse(t, proj(), DasmListing, dasmListing)
	want := "1000-1003 main.asm:3\n" +
		"1003-1006 main.asm:4\n" +
		"1006-1007 main.asm:5\n" +
		"1007-100D main.asm:6 data\n" +
		"100D-1012 main.asm:7 data\n" +
		"1012-1013 main.asm:9\n" +
		"1013-1014 inc.asm:1\n"
	if got := dump(in); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestDasmListingCRLFAndJunk(t *testing.T) {
	in := parse(t, proj(), DasmListing, "no header 1 1000 ea\r\n------- FILE a.asm LEVEL 1 PASS 2\r\n"+
		"x\r\n      1  zzzz\r\n      2  1000\t\t       ea\t\t      nop\r\n")
	if got := dump(in); got != "1000-1001 a.asm:2\n" {
		t.Errorf("got\n%s", got)
	}
}

func TestDasmSymbols(t *testing.T) {
	b := NewBuilder(proj())
	err := b.Parse(DasmSymbols, []byte("--- Symbol List (sorted by symbol)\nextra                    1013                  \n"+
		"loop                     1000              (R )\nbad zzzz\nbig 12345\n--- End of Symbol List.\n"))
	if err != nil {
		t.Fatal(err)
	}
	syms := b.Info().Symbols()
	if len(syms) != 2 || syms[0].Name != "loop" || syms[0].Addr != 0x1000 || syms[1].Name != "extra" || syms[1].Addr != 0x1013 {
		t.Errorf("symbols %+v", syms)
	}
}
