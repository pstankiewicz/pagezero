package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx/source"
)

func TestExpr(t *testing.T) {
	cases := map[string]float64{
		"1+2*3":       7,
		"$ff & %1010": 10,
		"0x10 << 2":   64,
		"-2**2":       -4,
		"2**3**2":     512,
		"17 % 5":      2,
		"<$1234":      0x34,
		">$1234":      0x12,
		"hi($abcd)":   0xab,
		"max(3,7)":    7,
		"round(1.5)":  2,
		"'A'":         65,
		"~0 & $ff":    255,
		"1e3":         1000,
	}
	for src, want := range cases {
		got, err := EvalString(src, nil)
		if err != nil || got != want {
			t.Errorf("%q = %v, %v; want %v", src, got, err, want)
		}
	}
	for _, bad := range []string{"", "1+", "(1", "foo", "sin(", "1/0", "1 2", strings.Repeat("(", 200) + "1" + strings.Repeat(")", 200), strings.Repeat("1+", 2000) + "1"} {
		if _, err := EvalString(bad, nil); err == nil {
			t.Errorf("%.20q: no error", bad)
		}
	}
}

func TestTableSine(t *testing.T) {
	tb, err := Generate(TableSpec{Kind: TableSine, Size: 256, Amplitude: 127.5, Offset: 127.5})
	if err != nil {
		t.Fatal(err)
	}
	if tb.Values[0] != 128 || tb.Values[64] != 255 || tb.Values[192] != 0 || tb.Clipped != 0 {
		t.Fatalf("v0=%d v64=%d v192=%d clipped=%d", tb.Values[0], tb.Values[64], tb.Values[192], tb.Clipped)
	}
	tb, _ = Generate(TableSpec{Kind: TableCosine, Size: 8, Amplitude: 100, Signed: true})
	if tb.Values[0] != 100 || tb.Values[4] != -100 {
		t.Fatalf("cos %v", tb.Values)
	}
	tb, _ = Generate(TableSpec{Kind: TableSine, Size: 4, Amplitude: 300, Offset: 0})
	if tb.Clipped == 0 || tb.Values[1] != 255 {
		t.Fatalf("clip %v %d", tb.Values, tb.Clipped)
	}
}

func TestTableExprAndLinear(t *testing.T) {
	tb, err := Generate(TableSpec{Kind: TableExpr, Expr: "x*x/4", Size: 8})
	if err != nil || tb.Values[4] != 4 || tb.Values[7] != 12 {
		t.Fatalf("%v %v", tb, err)
	}
	rows, _ := Generate(TableSpec{Kind: TableLinear, Size: 25, Amplitude: 40, Offset: 0x400, Word: true})
	if rows.Values[24] != 0x400+960 {
		t.Fatalf("rows %v", rows.Values)
	}
	if _, err := Generate(TableSpec{Kind: TableExpr, Expr: "x/0", Size: 4}); err == nil {
		t.Fatal("x/0")
	}
	if _, err := Generate(TableSpec{Size: 0}); err != ErrTableSize {
		t.Fatal("size")
	}
	if _, err := Generate(TableSpec{Size: MaxValues + 1}); err != ErrTableSize {
		t.Fatal("size")
	}
}

func TestEmit(t *testing.T) {
	v := []int{1, 255, -1, 16}
	want := map[source.Dialect]string{
		source.ACME:    "sin\n        !byte $01, $FF, $FF, $10\n",
		source.Tass64:  "sin\n        .byte $01, $FF, $FF, $10\n",
		source.KickAss: "sin:\n        .byte $01, $FF, $FF, $10\n",
		source.C:       "const signed char sin[4] = {\n    0x01, 0xFF, -1, 0x10\n};\n",
		source.BASIC:   "1000 DATA 1,255,255,16\n",
	}
	for d, w := range want {
		if got := Emit(v, EmitOpts{Dialect: d, Name: "sin", Signed: d == source.C}); got != w {
			t.Errorf("%s: %q want %q", d, got, w)
		}
	}
	if got := Emit([]int{0x1234}, EmitOpts{Dialect: source.CA65, Name: "w", Word: true}); got != "w:\n        .word $1234\n" {
		t.Errorf("%q", got)
	}
	s := EmitSplit([]int{0x0400, 0x0428}, EmitOpts{Dialect: source.ACME, Name: "row"})
	if !strings.Contains(s, "row_lo\n        !byte $00, $28") || !strings.Contains(s, "row_hi\n        !byte $04, $04") {
		t.Errorf("%q", s)
	}
	if Name("1 bad-name!") != "bad_name" || Name("") != "table" {
		t.Error("Name")
	}
}

func TestGradient(t *testing.T) {
	g, err := Gradient(GradientSpec{Stops: "blue", Mirror: true, Hold: 2})
	if err != nil || len(g) != 18 || g[0] != 0 || g[2] != 6 || g[8] != 1 || g[10] != 3 {
		t.Fatalf("%v %v", g, err)
	}
	g, _ = Gradient(GradientSpec{Stops: "black-white"})
	if len(g) != 16 || g[0] != 0 || g[15] != 1 {
		t.Fatal(g)
	}
	g, _ = Gradient(GradientSpec{Stops: "$0, 6", Length: 5, Fill: 1})
	if len(g) != 5 || g[4] != 1 {
		t.Fatal(g)
	}
	for _, bad := range []string{"", "16", "nocolour"} {
		if _, err := Gradient(GradientSpec{Stops: bad}); err == nil {
			t.Errorf("%q", bad)
		}
	}
}

func TestConvert(t *testing.T) {
	b, err := Convert(TextSpec{Text: "Hi 1", Terminator: -1})
	if err != nil || string(b) != "HI 1" {
		t.Fatalf("%q %v", b, err)
	}
	b, _ = Convert(TextSpec{Text: "Ab", Lower: true, Terminator: -1})
	if b[0] != 0xC1 || b[1] != 0x42 {
		t.Fatalf("%x", b)
	}
	b, _ = Convert(TextSpec{Text: "Ab", Screen: true, Lower: true, Terminator: -1})
	if b[0] != 0x41 || b[1] != 0x02 {
		t.Fatalf("%x", b)
	}
	b, err = Convert(TextSpec{Text: "{clr}{red}x{$0d}{{", Braces: true, Terminator: 0, PadStart: 2})
	if err != nil || string(b) != "  \x93\x1cX\x0d{\x00" && string(b) != "  \x93\x1cX\x0d\x7b\x00" {
		t.Fatalf("%x %v", b, err)
	}
	b, _ = Convert(TextSpec{Text: "ab", Bit7: true, Terminator: -1})
	if b[1] != 0xC2 {
		t.Fatalf("%x", b)
	}
	for _, s := range []TextSpec{{Text: "é"}, {Text: "{nope}", Braces: true}, {Text: "{clr", Braces: true}, {Text: "a", PadStart: 999}} {
		if _, err := Convert(s); err == nil {
			t.Errorf("%q", s.Text)
		}
	}
	// round trip through Decode
	for _, lower := range []bool{false, true} {
		for _, screen := range []bool{false, true} {
			in := []byte{0x41, 0x20, 0x31, 0x5B, 0x0D, 0x93, 0xC1}
			if screen {
				in = []byte{1, 0x20, 0x31, 0x1B, 0x41}
			}
			txt := Decode(in, screen, lower)
			out, err := Convert(TextSpec{Text: txt, Braces: true, Screen: screen, Lower: lower, Terminator: -1})
			if err != nil || string(out) != string(in) {
				t.Errorf("lower=%v screen=%v %q -> %x (%v) want %x", lower, screen, txt, out, err, in)
			}
		}
	}
	if bs, err := ParseBytes("$41, 66 0x43"); err != nil || string(bs) != "ABC" {
		t.Fatal(bs, err)
	}
}

func TestCalc(t *testing.T) {
	r, err := Calc("$ff + 1", CalcOpts{Bits: 8})
	if err != nil || r.Value != 0 || !r.Wrapped || r.Exact != 256 {
		t.Fatalf("%+v %v", r, err)
	}
	r, _ = Calc("-1", CalcOpts{Bits: 16})
	if r.Value != 0xFFFF || r.Signed != -1 || r.Hex() != "$FFFF" || r.Wrapped {
		t.Fatalf("%+v", r)
	}
	r, _ = Calc("$80", CalcOpts{Bits: 8})
	if r.Signed != -128 || r.Bin() != "%1000 0000" {
		t.Fatalf("%+v %s", r, r.Bin())
	}
	r, _ = Calc("$d018", CalcOpts{Bits: 16})
	if r.Bank != 3 || r.BankBits != 0 {
		t.Fatalf("%+v", r)
	}
	r, _ = Calc("$15", CalcOpts{Bits: 8})
	if r.Screen != 0x400 || r.Charset != 0x1000 {
		t.Fatalf("%+v", r)
	}
	r, _ = Calc("cia(50)", CalcOpts{})
	if r.Value != 19704 {
		t.Fatalf("cia %d", r.Value)
	}
	r, _ = Calc("sid(a4)", CalcOpts{})
	if r.Value != 7493 {
		t.Fatalf("sid %d", r.Value)
	}
	if _, err := Calc("c#3 + eb2", CalcOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Calc("2**200", CalcOpts{}); err == nil {
		t.Fatal("range")
	}
}

func TestHexDoc(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.prg")
	if err := os.WriteFile(p, []byte{0x01, 0x08, 0xA9, 0x00, 0x60}, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := OpenHex(p)
	if err != nil {
		t.Fatal(err)
	}
	if l, ok := d.LoadAddr(); !ok || l != 0x801 {
		t.Fatal("load")
	}
	if a, ok := d.AddrOf(3); !ok || a != 0x802 {
		t.Fatal("addr")
	}
	if off, err := d.OffsetOf(0x803); err != nil || off != 4 {
		t.Fatal(off, err)
	}
	if _, err := d.OffsetOf(0x900); err == nil {
		t.Fatal("range")
	}
	_ = d.SetNibble(3, true, 0xE)
	_ = d.SetNibble(3, false, 0x5)
	if d.At(3) != 0xE5 || !d.Modified() {
		t.Fatal("nibbles")
	}
	if _, ok := d.Undo(); !ok || d.At(3) != 0 || d.Modified() {
		t.Fatalf("undo %x", d.At(3))
	}
	d.Redo()
	if d.At(3) != 0xE5 {
		t.Fatal("redo")
	}
	if d.Find([]byte{0xE5, 0x60}, 0) != 3 {
		t.Fatal("find")
	}
	err = d.Save(func(path string, data []byte) error { return os.WriteFile(path, data, 0o644) })
	if got, _ := os.ReadFile(p); err != nil || got[3] != 0xE5 || d.Modified() {
		t.Fatal("save")
	}
	if !strings.HasPrefix(d.Row(2), "$0801  A9 E5 60") {
		t.Fatalf("%q", d.Row(2))
	}
	if err := d.Set(99, 1); err != ErrHexRange {
		t.Fatal("set range")
	}
	big := &HexDoc{data: make([]byte, 4), Capped: true}
	if err := big.Set(0, 1); err != ErrHexReadOnly {
		t.Fatal("readonly")
	}
	if _, err := OpenHex(dir); err == nil {
		t.Fatal("dir")
	}
}

func TestD018For(t *testing.T) {
	s, err := D018For(0x2000, 0x0400)
	if err != nil || s.Value != 0x18 || s.Bank != 0 || s.BankBits != 3 {
		t.Errorf("$2000/$0400 = %+v, %v", s, err)
	}
	s, err = D018For(0xC800, 0xC400)
	if err != nil || s.Value != 0x12 || s.Bank != 3 || s.BankBits != 0 {
		t.Errorf("$C800/$C400 = %+v, %v", s, err)
	}
	if _, err := D018For(0x2100, 0x400); err != ErrD018Charset {
		t.Errorf("odd charset: %v", err)
	}
	if _, err := D018For(0x2000, 0x500); err != ErrD018Screen {
		t.Errorf("odd screen: %v", err)
	}
	if _, err := D018For(0x4000, 0x0400); err != ErrD018Bank {
		t.Errorf("two banks: %v", err)
	}
}
