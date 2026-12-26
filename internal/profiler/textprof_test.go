package profiler

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The same answers captured under three locales (Polish with no-break
// spaces and decimal commas, C, en_US with commas): the parsers read the
// digits of the fixed columns, so every locale gives the same structure.
func TestParseFlatLocales(t *testing.T) {
	for _, loc := range []string{"pl", "C", "en"} {
		es, err := ParseFlat(fixture(t, "flat_"+loc+".txt"))
		if err != nil {
			t.Fatalf("%s: %v", loc, err)
		}
		if len(es) != 6 {
			t.Fatalf("%s: %d entries", loc, len(es))
		}
		if es[0].Name != "083f" || es[0].Addr != 0x083F || es[0].Total != es[0].Self || es[0].Self < 1000000 {
			t.Fatalf("%s: %+v", loc, es[0])
		}
		if es[1].Addr != 0xFF48 {
			t.Fatalf("%s: %+v", loc, es[1])
		}
		if es[2].Total <= es[2].Self || es[2].Self != es[2].Self {
			t.Fatalf("%s: %+v", loc, es[2])
		}
		if !es[3].Root || es[3].Self != 0 || es[3].Total < es[0].Total {
			t.Fatalf("%s: root %+v", loc, es[3])
		}
	}
}

func TestParseFlatValues(t *testing.T) {
	text := "        Total      %          Self      %\n" +
		"------------- ------ ------------- ------\n" +
		"  1 963 983  45,0%   1 963 969  45,0% fd50                                    \n" +
		"   2,805,736 100.0%             0   0.0% ROOT    \n" +
		"(C:$0842) "
	es, err := ParseFlat([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 || es[0].Total != 1963983 || es[0].Self != 1963969 || es[0].Addr != 0xFD50 || es[1].Total != 2805736 || !es[1].Root {
		t.Fatalf("%+v", es)
	}
}

func TestParseDisassLocales(t *testing.T) {
	for _, loc := range []string{"pl", "C", "en"} {
		d, err := ParseDisass(fixture(t, "disass_logic_"+loc+".txt"))
		if err != nil {
			t.Fatalf("%s: %v", loc, err)
		}
		if d.Name != "083f" || d.Entered < 100 || d.Self == 0 || len(d.Rows) != 4 {
			t.Fatalf("%s: %+v", loc, d)
		}
		var sum uint64
		for _, r := range d.Rows {
			sum += r.Cycles
		}
		if sum != d.Self {
			t.Fatalf("%s: rows add up to %d, the function has %d", loc, sum, d.Self)
		}
		if r := d.Rows[0]; r.Addr != 0x083F || !r.Entry || r.Count < 100 {
			t.Fatalf("%s: %+v", loc, r)
		}
		// DEX runs 255 times per call at 2 cycles.
		if r := d.Rows[1]; r.Addr != 0x0841 || r.Cycles != 2*r.Count {
			t.Fatalf("%s: %+v", loc, r)
		}
		irq, err := ParseDisass(fixture(t, "disass_irq_"+loc+".txt"))
		if err != nil {
			t.Fatalf("%s: %v", loc, err)
		}
		// The user's handler at $0845 is reached by JMP ($0314): it is part
		// of the KERNAL's IRQ function, with the gap rows skipped.
		found := false
		for _, r := range irq.Rows {
			if r.Addr == 0x0845 {
				found = true
			}
		}
		if !found || irq.Name != "ff48" {
			t.Fatalf("%s: %+v", loc, irq)
		}
	}
}

func TestParseRejects(t *testing.T) {
	if _, err := ParseFlat([]byte("ERROR -- Unexpected token:\n  prof flat abc\n")); !errors.Is(err, ErrBadText) {
		t.Fatalf("error text: %v", err)
	}
	if _, err := ParseDisass([]byte("ERROR -- Address too large:\n")); !errors.Is(err, ErrBadText) {
		t.Fatalf("error text: %v", err)
	}
	if _, err := ParseFlat([]byte("x\n---- ----\n 1 2 3\n")); !errors.Is(err, ErrBadText) {
		t.Fatalf("wrong columns: %v", err)
	}
	bad := "--- --- --- ---\n  12  12 abc  name\n"
	if _, err := ParseFlat([]byte(bad)); !errors.Is(err, ErrBadText) {
		t.Fatalf("letters in a number: %v", err)
	}
	huge := "------------- ------ ------------- ------\n" + strings.Repeat("9", 13) + "   1,0% " + strings.Repeat("9", 13) + "   1,0% 083f\n"
	if es, err := ParseFlat([]byte(huge)); err != nil || len(es) != 1 {
		t.Fatalf("13 digits: %v %v", es, err)
	}
	long := "------------- ------ ------------- ------\n" + strings.Repeat("9", maxHardLine+1) + "\n"
	if _, err := ParseFlat([]byte(long)); !errors.Is(err, ErrBadText) {
		t.Fatalf("long line: %v", err)
	}
	many := "------------- ------ ------------- ------\n" + strings.Repeat("\n", maxTextLines+5)
	if _, err := ParseFlat([]byte(many)); !errors.Is(err, ErrBadText) {
		t.Fatalf("many lines: %v", err)
	}
	tooManyDigits := "------------- ------ ------------- ------\n" + strings.Repeat("1", 25) + "  1%  1 1% 083f\n"
	if _, err := ParseFlat([]byte(tooManyDigits)); !errors.Is(err, ErrBadText) {
		t.Fatalf("25 digits: %v", err)
	}
}

func FuzzParse(f *testing.F) {
	for _, n := range []string{"flat_pl.txt", "flat_en.txt", "disass_logic_pl.txt", "disass_irq_C.txt"} {
		b, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add([]byte("---\n---\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = ParseFlat(b)
		d, err := ParseDisass(b)
		if err == nil && len(d.Rows) > maxTextLines {
			t.Fatal("rows above the cap")
		}
	})
}
