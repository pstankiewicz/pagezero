// The cases that mirror the "variables in memory" tests in
// tests/c64_asm/test_basic.py of the C64 Studio plugin are ported from them.
// The plugin is used under the MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors. See THIRD_PARTY_NOTICES.md at the repository
// root.

package basicvars

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

// mflpt encodes f for the test data.
func mflpt(t testing.TB, f float64) []byte {
	t.Helper()
	b, err := EncodeMFLPT(f)
	if err != nil {
		t.Fatal(err)
	}
	return b[:]
}

func TestMFLPT(t *testing.T) {
	for _, f := range []float64{0, 1, -5, 3.5, 0.1, 1e10, -1.25e-5, 65535, 1.7e38, 3e-39} {
		got := MFLPT(mflpt(t, f))
		if f == 0 || math.Abs(got-f) <= math.Abs(f)*1e-9 {
			continue
		}
		t.Errorf("%v: round trip gave %v", f, got)
	}
}

func TestMFLPTKnownBytes(t *testing.T) {
	if got := MFLPT([]byte{0x81, 0, 0, 0, 0}); got != 1 { // the ROM's 1.0
		t.Errorf("1.0: %v", got)
	}
	if got := MFLPT([]byte{0x82, 0x49, 0x0F, 0xDA, 0xA2}); math.Abs(got-3.14159265) > 1e-8 {
		t.Errorf("pi: %v", got)
	}
	if got := MFLPT([]byte{0x81, 0x80, 0, 0, 0}); got != -1 {
		t.Errorf("-1: %v", got)
	}
	if got := MFLPT([]byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF}); got != 0 {
		t.Errorf("zero exponent: %v", got)
	}
	if got := MFLPT([]byte{0x81, 0}); got != 0 {
		t.Errorf("short input: %v", got)
	}
}

// The conversion is exact: every 5-byte pattern decodes to the value its bits
// say, and encoding that value gives the same bytes again.
func TestMFLPTExactRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		b := make([]byte, 5)
		rng.Read(b)
		if b[0] == 0 {
			continue
		}
		f := MFLPT(b)
		enc, err := EncodeMFLPT(f)
		if err != nil || enc != [5]byte(b) {
			t.Fatalf("%x -> %v -> %x (%v)", b, f, enc, err)
		}
	}
}

func TestEncodeLimits(t *testing.T) {
	if _, err := EncodeMFLPT(1e39); err != ErrRange {
		t.Error("1e39 should be out of range")
	}
	if _, err := EncodeMFLPT(math.NaN()); err != ErrRange {
		t.Error("NaN")
	}
	if b, err := EncodeMFLPT(1e-60); err != nil || b != [5]byte{} {
		t.Error("tiny values become zero", b, err)
	}
	// 0.99999999999 rounds up to 1.0: exponent carries.
	if b, _ := EncodeMFLPT(0.9999999999999); b != [5]byte{0x81, 0, 0, 0, 0} {
		t.Errorf("%x", b)
	}
}

func TestFormatFloat(t *testing.T) {
	for _, tc := range []struct {
		v    float64
		want string
	}{
		{0.5, ".5"}, {-0.25, "-.25"}, {1e10, "1E+10"}, {3.5, "3.5"}, {0, "0"}, {1, "1"},
		{-5, "-5"}, {65535, "65535"}, {123456789, "123456789"}, {1e9, "1E+09"},
		{0.0001234, ".0001234"}, {1.5e-5, "1.5E-05"}, {1.0 / 3, ".333333333"}, {math.NaN(), "NaN"},
	} {
		if got := FormatFloat(tc.v); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.v, got, tc.want)
		}
	}
}

type image struct {
	mem []byte
	at  int
}

func newImage() *image { return &image{mem: make([]byte, 0x10000)} }

func (m *image) put(at int, data ...byte) {
	copy(m.mem[at:], data)
}

func (m *image) pointers(vartab, arytab, strend int) {
	m.mem[VARTAB], m.mem[VARTAB+1] = byte(vartab), byte(vartab>>8)
	m.mem[ARYTAB], m.mem[ARYTAB+1] = byte(arytab), byte(arytab>>8)
	m.mem[STREND], m.mem[STREND+1] = byte(strend), byte(strend>>8)
}

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func be16(n int) []byte { return []byte{byte(n >> 8), byte(n)} }
func le16(n int) []byte { return []byte{byte(n), byte(n >> 8)} }

func TestSimpleVariablesAndArrays(t *testing.T) {
	m := newImage()
	vartab := 0x1000
	m.put(vartab, cat([]byte{'A', 0}, mflpt(t, 1.5))...)
	m.put(vartab+7, cat([]byte{'B' | 0x80, 0x80}, be16(-5&0xFFFF), []byte{0, 0, 0})...) // B%
	m.put(vartab+14, 'C'|0, 0x80, 2, 0x00, 0x11, 0, 0)                                  // C$ -> "HI" at $1100
	m.put(vartab+21, 'F'|0x80, 0x00, 0x34, 0x12, 0, 0, 0)                               // FN F
	arytab := vartab + 28
	// D(3): floats, one dimension of 4
	elems := cat(mflpt(t, 0), mflpt(t, 3.5), mflpt(t, 0), mflpt(t, 0))
	header := cat([]byte{'D', 0}, le16(7+len(elems)), []byte{1}, be16(4))
	m.put(arytab, cat(header, elems)...)
	second := arytab + len(header) + len(elems)
	// E%(1,2): integers, the last dimension stored first
	var ints []byte
	for n := 0; n < 6; n++ {
		ints = append(ints, be16(n)...)
	}
	header2 := cat([]byte{'E' | 0x80, 0x80}, le16(9+len(ints)), []byte{2}, be16(3), be16(2))
	m.put(second, cat(header2, ints)...)
	strend := second + len(header2) + len(ints)
	m.put(0x1100, 'H', 'I')
	m.pointers(vartab, arytab, strend)

	res, err := Read(m.mem, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.VARTAB != uint16(vartab) || res.ARYTAB != uint16(arytab) || res.STREND != uint16(strend) {
		t.Fatalf("%+v", res)
	}
	want := []struct{ label, text string }{
		{"A", "1.5"}, {"B%", "-5"}, {"C$", `"HI"`}, {"FN F", "(function at $1234)"},
		{"D(3)", "0, 3.5, 0, 0"}, {"E%(1,2)", "0, 1, 2, 3, 4, 5"},
	}
	if len(res.Vars) != len(want) {
		t.Fatalf("%d variables: %+v", len(res.Vars), res.Vars)
	}
	for i, w := range want {
		v := &res.Vars[i]
		if v.Label() != w.label || v.Text(false) != w.text || v.Note != "" {
			t.Errorf("%d: %q %q %q", i, v.Label(), v.Text(false), v.Note)
		}
	}
	if res.Vars[2].Text(true) != `"hi"` {
		t.Error("lower case set")
	}
	if e := res.Vars[5]; e.Dims[0] != 2 || e.Dims[1] != 3 || e.Count != 6 || e.Kind != Int || !e.IsArray() {
		t.Errorf("%+v", e)
	}
	if res.Vars[0].Addr != uint16(vartab) || res.Vars[0].Size != 7 || res.Vars[4].Size != 7+len(elems) {
		t.Error("addresses and sizes")
	}
}

func TestThreeKindsOfArrayElements(t *testing.T) {
	m := newImage()
	m.put(0x2000, 'S', 'T', 'R') // string data at $2000
	strs := cat([]byte{3}, le16(0x2000), []byte{0}, le16(0), []byte{9}, le16(0xFFFF))
	hdr := cat([]byte{'S', 0x80}, le16(5+2+len(strs)), []byte{1}, be16(3))
	m.put(0x0900, cat(hdr, strs)...)
	m.pointers(0x0900, 0x0900, 0x0900+len(hdr)+len(strs))
	res, err := Read(m.mem, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := res.Vars[0]
	if v.Kind != String || v.Name != "S$" || v.Label() != "S$(2)" {
		t.Fatalf("%+v", v)
	}
	if got := v.Text(false); got != `"STR", "", (9 characters at $FFFF)` {
		t.Fatal(got)
	}
}

func TestBoundsAndGarbage(t *testing.T) {
	mem := make([]byte, 64)
	if _, err := ReadArea(mem, 10, 5, 3, nil); err != ErrPointers {
		t.Error("pointers out of order")
	}
	if _, err := ReadArea(mem, 0, 0, 0x10000, nil); err != ErrPointers {
		t.Error("pointer outside the 16 bit space")
	}
	if _, err := ReadArea(mem, -1, 0, 0, nil); err != ErrPointers {
		t.Error("negative pointer")
	}
	res, err := ReadArea(mem, 0, 0, 30, nil) // an array header of zeros
	if err != nil || len(res.Vars) != 0 || res.Note == "" {
		t.Errorf("%+v %v", res, err)
	}
	if _, err := Read(nil, nil); err != ErrPointers {
		t.Error("no memory")
	}
	// Pointers inside a short snapshot but past its end.
	res, err = ReadArea(mem, 0, 700, 800, nil)
	if err != nil || len(res.Vars) > 9 {
		t.Errorf("%v %d", err, len(res.Vars))
	}
	if line, ok := CurrentLine(0x0A, 0x00); !ok || line != 10 {
		t.Error("current line")
	}
	if _, ok := CurrentLine(0x00, 0xFF); ok {
		t.Error("direct mode")
	}
}

func TestCyclicArrayHeaderDoesNotLoop(t *testing.T) {
	m := newImage()
	// An array whose "next" offset is the minimum: the scan must still advance.
	for i := 0; i < 100; i++ {
		m.put(0x0900+i*9, 'A', 0, 9, 0, 1, 0, 0, 0, 0)
	}
	m.pointers(0x0900, 0x0900, 0x0900+900)
	res, err := Read(m.mem, &Options{MaxVars: 50})
	if err != nil || len(res.Vars) != 50 || !res.Truncated {
		t.Fatalf("%v %d %v", err, len(res.Vars), res.Truncated)
	}
	// With total = 0 the header is rejected instead of looping forever.
	m.put(0x0900, 'A', 0, 0, 0, 1, 0, 0)
	res, err = Read(m.mem, nil)
	if err != nil || len(res.Vars) != 0 || res.Note == "" {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestHostileStrings(t *testing.T) {
	m := newImage()
	// Strings pointing past memory, at the very end, and at themselves.
	m.put(0x0900, 'A'|0, 0x80, 255, 0xFF, 0xFF, 0, 0)
	m.put(0x0907, 'B', 0x80, 255, 0x00, 0xFF, 0, 0)
	m.put(0x090E, 'C', 0x80, 20, 0x0E, 0x09, 0, 0) // its own descriptor
	m.pointers(0x0900, 0x0915, 0x0915)
	res, err := Read(m.mem, nil)
	if err != nil || len(res.Vars) != 3 {
		t.Fatal(err, res)
	}
	if res.Vars[0].Note == "" || res.Vars[0].Value.Data != nil {
		t.Errorf("string past memory: %+v", res.Vars[0])
	}
	if got := res.Vars[0].Text(false); got != "(255 characters at $FFFF)" {
		t.Error(got)
	}
	if res.Vars[1].Value.Data == nil || len(res.Vars[1].Value.Data) != 255 {
		t.Error("string reaching the top of memory")
	}
	short, _ := Read(m.mem, &Options{MaxString: 10})
	if got := short.Vars[1].Value.Data; len(got) != 10 {
		t.Errorf("MaxString: %d", len(got))
	}
	if got := short.Vars[1].Text(false); got[len(got)-3:] != "…" {
		t.Errorf("%q", got)
	}
}

func TestOptionsBoundArrays(t *testing.T) {
	m := newImage()
	n := 1000
	var ints []byte
	for i := 0; i < n; i++ {
		ints = append(ints, be16(i)...)
	}
	hdr := cat([]byte{'X' | 0x80, 0x80}, le16(7+len(ints)), []byte{1}, be16(n))
	m.put(0x0900, cat(hdr, ints)...)
	m.pointers(0x0900, 0x0900, 0x0900+len(hdr)+len(ints))
	res, _ := Read(m.mem, &Options{MaxElements: 5})
	v := res.Vars[0]
	if len(v.Elems) != 5 || v.Count != n || v.Text(false) != "0, 1, 2, 3, 4 …" {
		t.Errorf("%d %d %q", len(v.Elems), v.Count, v.Text(false))
	}
	res, _ = Read(m.mem, nil)
	if len(res.Vars[0].Elems) != DefaultMaxElements {
		t.Error("default element limit")
	}
}

func TestInconsistentArraySizes(t *testing.T) {
	m := newImage()
	// Says 10 elements of 5 bytes but only has room for two.
	hdr := cat([]byte{'Q', 0}, le16(7+10), []byte{1}, be16(10))
	m.put(0x0900, cat(hdr, make([]byte, 10))...)
	m.pointers(0x0900, 0x0900, 0x0900+len(hdr)+10)
	res, _ := Read(m.mem, nil)
	v := res.Vars[0]
	if v.Note == "" || len(v.Elems) != 2 {
		t.Errorf("%q %d", v.Note, len(v.Elems))
	}
	// An array that runs past STREND.
	m.pointers(0x0900, 0x0900, 0x0900+len(hdr)+4)
	res, _ = Read(m.mem, nil)
	if res.Vars[0].Note == "" || res.Note == "" {
		t.Errorf("%+v", res)
	}
	// An array of functions does not exist.
	m.put(0x0900, 'Q'|0x80, 0, 9, 0, 1, 0, 1, 0, 0)
	m.pointers(0x0900, 0x0900, 0x0909)
	res, _ = Read(m.mem, nil)
	if res.Vars[0].Note != "invalid array type" || len(res.Vars[0].Elems) != 0 {
		t.Errorf("%+v", res.Vars[0])
	}
	// Dimension sizes whose product explodes.
	m.put(0x0900, 'Z', 0, 13, 0, 3, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0, 0)
	m.pointers(0x0900, 0x0900, 0x090D)
	res, _ = Read(m.mem, nil)
	if res.Vars[0].Note == "" || len(res.Vars[0].Elems) != 0 {
		t.Errorf("%+v", res.Vars[0])
	}
}

func TestNameDecoding(t *testing.T) {
	for _, tc := range []struct {
		b1, b2 byte
		kind   Kind
		name   string
	}{
		{'A', 0, Float, "A"}, {'A', 'B', Float, "AB"}, {'A', '1', Float, "A1"},
		{'A' | 0x80, 0x80, Int, "A%"}, {'A', 0x80, String, "A$"}, {'A' | 0x80, 0, Func, "A"},
		{'A', 'Z' | 0x80, String, "AZ$"}, {0x01, 0x02, Float, "??"},
	} {
		k, n := decodeName(tc.b1, tc.b2)
		if k != tc.kind || n != tc.name {
			t.Errorf("%02x %02x: %v %q, want %v %q", tc.b1, tc.b2, k, n, tc.kind, tc.name)
		}
	}
	if Float.String() != "float" || Int.Suffix() != "%" || String.Suffix() != "$" || Func.String() != "function" {
		t.Error("kind strings")
	}
}

func TestReadIsQuickOnGarbage(t *testing.T) {
	m := newImage()
	rng := rand.New(rand.NewSource(7))
	rng.Read(m.mem)
	m.pointers(0x0400, 0x8000, 0xFFFF)
	start := time.Now()
	for i := 0; i < 50; i++ {
		if _, err := Read(m.mem, nil); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("50 reads took %v", d)
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("A\x00\x81\x00\x00\x00\x00"), uint16(0), uint16(7), uint16(7))
	f.Add([]byte{'D', 0, 17, 0, 1, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, uint16(0), uint16(0), uint16(17))
	f.Fuzz(func(t *testing.T, data []byte, vartab, arytab, strend uint16) {
		// Spread the fuzz input over a whole 64 KiB memory.
		mem := make([]byte, 0x10000)
		for i := range mem {
			if len(data) > 0 {
				mem[i] = data[i%len(data)] ^ byte(i>>9)
			}
		}
		copy(mem[int(vartab):], data) // the data itself where the pointers look
		mem[VARTAB], mem[VARTAB+1] = byte(vartab), byte(vartab>>8)
		mem[ARYTAB], mem[ARYTAB+1] = byte(arytab), byte(arytab>>8)
		mem[STREND], mem[STREND+1] = byte(strend), byte(strend>>8)
		for _, m := range [][]byte{mem, mem[:len(data)%0x10000], mem[:0x100]} {
			if res, err := Read(m, &Options{MaxVars: 64, MaxElements: 8}); err == nil {
				for i := range res.Vars {
					v := &res.Vars[i]
					_ = v.Label()
					_ = v.Text(i%2 == 0)
				}
			}
			_, _ = ReadArea(m, int(vartab), int(arytab), int(strend), nil)
		}
	})
}
