package watch

import (
	"errors"
	"strings"
	"testing"
)

type fakeEnv struct {
	mem   [0x10000]byte
	syms  map[string]Sym
	regs  map[string]uint16
	names map[uint16]string
	fail  bool
	reads int
}

func newEnv() *fakeEnv {
	return &fakeEnv{
		syms:  map[string]Sym{"counter": {0x0900, 1}, "total": {0x0901, 2}, "main": {0xC000, 0}, "big": {0x0910, 4}},
		regs:  map[string]uint16{"A": 0x41, "X": 3, "Y": 2, "SP": 0xF6, "PC": 0xC003, "P": 0xB1},
		names: map[uint16]string{0xC003: "main+3"},
	}
}

func (e *fakeEnv) Symbol(n string) (Sym, bool) { s, ok := e.syms[n]; return s, ok }
func (e *fakeEnv) Reg(n string) (uint16, bool) { v, ok := e.regs[n]; return v, ok }
func (e *fakeEnv) NameOf(a uint16) string      { return e.names[a] }
func (e *fakeEnv) Read(a uint16, n int) ([]byte, error) {
	e.reads++
	if e.fail {
		return nil, errors.New("boom")
	}
	return e.mem[a : int(a)+n], nil
}

func eval(t *testing.T, e *fakeEnv, text string) string {
	t.Helper()
	x, err := Parse(text)
	if err != nil {
		t.Fatalf("%q: parse: %v", text, err)
	}
	r, err := x.Eval(e)
	if err != nil {
		t.Fatalf("%q: eval: %v", text, err)
	}
	return r.Text
}

func evalErr(t *testing.T, e *fakeEnv, text string) *Error {
	t.Helper()
	x, err := Parse(text)
	if err == nil {
		_, err = x.Eval(e)
	}
	var we *Error
	if !errors.As(err, &we) {
		t.Fatalf("%q: error %v is not a *Error", text, err)
	}
	return we
}

func TestEval(t *testing.T) {
	e := newEnv()
	e.mem[0x0900] = 7
	e.mem[0x0901], e.mem[0x0902] = 0x34, 0x12
	e.mem[0x0910], e.mem[0x0911], e.mem[0x0912], e.mem[0x0913] = 1, 2, 3, 4
	e.mem[0xFB], e.mem[0xFC] = 0x00, 0x04 // pointer to $0400
	e.mem[0x0400], e.mem[0x0401] = 0x85, 0xFE
	e.mem[0x0402] = 0x80
	cases := map[string]string{
		"counter":            "$07 (7)",
		"total":              "$1234 (4660)",
		"big":                "$04030201 (67305985)",
		"&counter":           "$0900",
		"main":               "$C000",
		"main+3":             "$C003 main+3",
		"&total, hex":        "$0901",
		"$d020":              "$D020 (53280)",
		"0xff":               "$FF (255)",
		"%1010":              "$0A (10)",
		"10 % 4":             "$02 (2)",
		"7":                  "$07 (7)",
		"300":                "$012C (300)",
		"-1":                 "$FF (-1)",
		"1+2*3":              "$07 (7)",
		"(1+2)*3":            "$09 (9)",
		"1<<4 | 3":           "$13 (19)",
		"$ff & ~$0f":         "$F0 (240)",
		"b($0400)":           "$85 (133)",
		"sb($0400)":          "$85 (-123)",
		"w($0400)":           "$FE85 (65157)",
		"sw($0400)":          "$FE85 (-379)",
		"*$0400":             "$85 (133)",
		"p($fb)":             "$85 (133)",
		"pw($fb)":            "$FE85 (65157)",
		"b(w($fb)+Y)":        "$80 (128)",
		"lo($1234)":          "$34 (52)",
		"hi($1234)":          "$12 (18)",
		"A":                  "$41 (65)",
		"PC":                 "$C003 (49155)",
		"A + X":              "$44 (68)",
		"SP, dec":            "246",
		"A, sdec":            "65",
		"b($0400), sdec":     "-123",
		"b($0400), bin":      "%10000101",
		"w($0400), bin":      "%1111111010000101",
		"$41, petscii":       "$41 'A'",
		"1, screen":          "$01 'A'",
		"P, flags":           "Nv-BdizC",
		"$45, bcd":           "$45",
		"$1f, bcd":           "$1?",
		"PC, addr":           "$C003 main+3",
		"$0400, bytes 3":     "85 FE 80",
		"$0400, words2":      "$FE85 $0080",
		"$0400, hex":         "$0400",
		"$0400, byte":        "$00 (0)",
		"$12345, long":       "$00012345 (74565)",
		"$0400, pet2":        "\"..\"",
		"$0400+(-$400), dec": "0",
	}
	for in, want := range cases {
		if got := eval(t, e, in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestScr(t *testing.T) {
	e := newEnv()
	copy(e.mem[0x0400:], []byte{8, 5, 12, 12, 15, 0x20, 0x31})
	if got := eval(t, e, "$0400, scr7"); got != `"HELLO 1"` {
		t.Errorf("scr: %q", got)
	}
}

func TestFloat(t *testing.T) {
	e := newEnv()
	copy(e.mem[0x0500:], []byte{0x81, 0x00, 0x00, 0x00, 0x00}) // 1.0
	if got := eval(t, e, "$0500, float"); got != "1" {
		t.Errorf("float: %q", got)
	}
}

func TestErrors(t *testing.T) {
	e := newEnv()
	for in, code := range map[string]string{
		"nosuch":                        ErrUnknown,
		"1/0":                           ErrDivZero,
		"1%0":                           ErrDivZero,
		"b($10000)":                     ErrAddr,
		"b(-1)":                         ErrAddr,
		"1 <<":                          ErrSyntax,
		"(1":                            ErrSyntax,
		"1 2":                           ErrSyntax,
		"$":                             ErrSyntax,
		"12ab":                          ErrSyntax,
		"@":                             ErrSyntax,
		"foo(1)":                        ErrUnknown,
		"1, nosuchfmt":                  ErrFormat,
		"1, hex 4":                      ErrFormat,
		"1, bytes 0":                    ErrFormat,
		"1, bytes 257":                  ErrFormat,
		"1 << 99":                       ErrSyntax,
		"":                              ErrEmpty,
		"   ":                           ErrEmpty,
		strings.Repeat("1+", 200) + "1": ErrTooLong,
		strings.Repeat("(", 100) + "1" + strings.Repeat(")", 100): ErrTooLong,
		strings.Repeat("a", 300):                                  ErrTooLong,
	} {
		if got := evalErr(t, e, in); got.Code != code {
			t.Errorf("%q: code %q (%v), want %q", in, got.Code, got, code)
		}
	}
	e.fail = true
	if got := evalErr(t, e, "b($400)"); got.Code != ErrRead {
		t.Errorf("read failure: %v", got)
	}
	e.fail = false
	delete(e.regs, "A")
	if got := evalErr(t, e, "A"); got.Code != ErrNoValue {
		t.Errorf("register without value: %v", got)
	}
}

func TestReadCap(t *testing.T) {
	e := newEnv()
	expr := "b(0)"
	for i := 0; i < MaxReads+1; i++ {
		expr = "b(" + expr + ")"
	}
	// Deeply nested but within the depth cap: the read cap is what stops it.
	got := evalErr(t, e, "b(1)+"+strings.Repeat("b(1)+", MaxReads)+"0")
	if got.Code != ErrReads {
		t.Errorf("read cap: %v", got)
	}
	if e.reads != MaxReads {
		t.Errorf("reads = %d, want %d", e.reads, MaxReads)
	}
	_ = expr
}

func TestMemoryNearTheEnd(t *testing.T) {
	e := newEnv()
	e.mem[0xFFFF] = 0x42
	if got := eval(t, e, "$ffff, bytes 8"); got != "42" {
		t.Errorf("bytes at the end: %q", got)
	}
	if got := evalErr(t, e, "w($ffff)"); got.Code != ErrAddr {
		t.Errorf("word across the end: %v", got)
	}
}

func TestRegisterBeatsSymbol(t *testing.T) {
	e := newEnv()
	e.syms["a"] = Sym{0x2000, 1}
	if got := eval(t, e, "a"); got != "$41 (65)" {
		t.Errorf("a = %q", got)
	}
	if got := eval(t, e, "&a"); got != "$41 (65)" {
		// & of a register is the register
		t.Errorf("&a = %q", got)
	}
}

func FuzzParseEval(f *testing.F) {
	for _, s := range []string{"counter", "b($0400)+1, hex", "w(p($fb)+Y), bytes 4", "((((1))))", "%1 % 2", "1,,2", "$", "0b", "0b2"} {
		f.Add(s)
	}
	e := newEnv()
	f.Fuzz(func(t *testing.T, s string) {
		x, err := Parse(s)
		if err != nil {
			return
		}
		_, _ = x.Eval(e)
	})
}
