package basic

import (
	"reflect"
	"strings"
	"testing"
)

func estimate(t *testing.T, src string) MemoryEstimate {
	t.Helper()
	prg, _, diags := Tokenize([]byte(src), Options{LoadAddress: 0x0801})
	if prg == nil || HasErrors(diags) {
		t.Fatalf("does not tokenize: %v", diags)
	}
	return EstimateMemory([]byte(src), nil, len(prg), 0x0801, 0xA000)
}

func TestEstimateMemoryProgramOnly(t *testing.T) {
	// 10 PRINT "HI": link(2) number(2) PRINT, space, "HI" (5) zero(1), then the
	// two zero bytes of the end: 13 bytes after the load address.
	e := estimate(t, "10 print \"hi\"\n")
	if e.Program != 13 || e.Variables != 0 || e.Arrays != 0 {
		t.Fatalf("got %+v", e)
	}
	if e.Limit != MemoryDefaultLimit || e.Free != MemoryDefaultLimit-13 || !e.TopKnown || e.TopMoved {
		t.Fatalf("limit: %+v", e)
	}
}

func TestEstimateMemorySimpleVariables(t *testing.T) {
	// A, a$ and B% are three names; A and a again add none; TI, TI$, ST are no
	// entries; the same first two letters are one variable.
	e := estimate(t, "10 a=1:a$=\"x\":b%=2\n20 a=a+1:t=ti:t$=ti$:s=st\n30 count=1:co=2\n")
	// a, a$, b%, t, t$, s, count/co (one: CO)
	if e.Vars != 7 || e.Variables != 7*7 {
		t.Fatalf("variables: %+v", e)
	}
}

func TestEstimateMemoryDimForms(t *testing.T) {
	cases := []struct {
		name, src string
		arrays    int
		unknown   []string
	}{
		{"float", "10 dim a(10)\n", 5 + 2 + 11*5, nil},
		{"int", "10 dim a%(10)\n", 5 + 2 + 11*2, nil},
		{"string", "10 dim a$(10)\n", 5 + 2 + 11*3, nil},
		{"two dims", "10 dim a(3,4)\n", 5 + 4 + 4*5*5, nil},
		{"list", "10 dim a(1),b$(2),c%(3)\n", (5 + 2 + 2*5) + (5 + 2 + 3*3) + (5 + 2 + 4*2), nil},
		{"after colon", "10 x=1:dim a(1):y=2\n", 5 + 2 + 2*5, nil},
		{"same twice", "10 dim a(1)\n20 dim a(100)\n", 5 + 2 + 2*5, nil},
		{"variable size", "10 n=5:dim a(n)\n", 5 + 2, []string{"a"}},
		{"expression size", "10 dim a(2*3),b$(4)\n", (5 + 2) + (5 + 2 + 5*3), []string{"a"}},
		{"one unknown dim", "10 dim a(3,n)\n", 5 + 4, []string{"a"}},
		{"nested parens", "10 dim a(peek(5)),b(2)\n", (5 + 2) + (5 + 2 + 3*5), []string{"a"}},
		{"implicit", "10 a(3)=1\n", 5 + 2 + 11*5, nil},
		{"implicit two dims", "10 a%(1,2)=1\n", 5 + 4 + 121*2, nil},
		{"implicit then dim", "10 a(3)=1\n20 dim a(20)\n", 5 + 2 + 21*5, nil},
		{"fn is no array", "10 def fna(x)=x*2:y=fna(3)\n", 0, nil},
		{"after rem", "10 rem dim a(5)\n20 print \"dim a(6)\"\n", 0, nil},
		{"in data", "10 data dim a(5)\n", 0, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := estimate(t, c.src)
			if e.Arrays != c.arrays {
				t.Errorf("arrays = %d, want %d (%+v)", e.Arrays, c.arrays, e)
			}
			if !reflect.DeepEqual(e.Unknown, c.unknown) {
				t.Errorf("unknown = %v, want %v", e.Unknown, c.unknown)
			}
		})
	}
}

func TestEstimateMemoryFree(t *testing.T) {
	e := estimate(t, "10 dim a(99)\n20 x=1\n")
	want := MemoryDefaultLimit - e.Program - 7 - (5 + 2 + 100*5)
	if e.Variables != 7 || e.Free != want {
		t.Fatalf("free = %d, want %d (%+v)", e.Free, want, e)
	}
}

func TestEstimateMemoryTop(t *testing.T) {
	// The top moves to $9000: 4096 bytes less than the default.
	e := estimate(t, "10 poke 56,144:poke 55,0:clr\n")
	if !e.TopMoved || e.Top != 0x9000 || e.Limit != 0x9000-0x0801 {
		t.Fatalf("moved: %+v", e)
	}
	// Only the high byte: the low byte stays 0.
	e = estimate(t, "10 poke 56,128\n")
	if e.Top != 0x8000 {
		t.Fatalf("high only: %+v", e)
	}
	// Poking the default changes nothing.
	e = estimate(t, "10 poke 56,160\n")
	if e.TopMoved || e.Limit != MemoryDefaultLimit {
		t.Fatalf("default: %+v", e)
	}
	// Not a constant: the limit assumes the default.
	e = estimate(t, "10 poke 56,peek(56)-16\n")
	if e.TopKnown || e.Limit != MemoryDefaultLimit {
		t.Fatalf("unreadable: %+v", e)
	}
	// Other addresses are no business of the estimate.
	e = estimate(t, "10 poke 53280,0:poke 5,56\n")
	if !e.TopKnown || e.TopMoved {
		t.Fatalf("other pokes: %+v", e)
	}
}

func TestEstimateMemoryBigDim(t *testing.T) {
	e := estimate(t, "10 dim a(30000,30000,30000)\n")
	if e.Free >= 0 {
		t.Fatalf("a huge array fits: %+v", e)
	}
}

func TestEstimateMemoryCRLF(t *testing.T) {
	e := estimate(t, strings.ReplaceAll("10 dim a(1)\n20 b=1\n", "\n", "\r\n"))
	if e.Arrays != 5+2+2*5 || e.Vars != 1 {
		t.Fatalf("%+v", e)
	}
}

func TestEstimateMemoryNamesInDim(t *testing.T) {
	e := estimate(t, "10 dim a(n),b(m,3)\n")
	if e.Vars != 2 || len(e.Unknown) != 2 {
		t.Fatalf("%+v", e)
	}
}

func TestMemoryCertain(t *testing.T) {
	cases := []struct {
		name, src string
		certain   bool
	}{
		{"fits", "10 dim a(10)\n", false},
		{"dim too big", "10 dim a(9000)\n", true},
		{"unreadable top", "10 poke 56,peek(56)-1\n20 dim a(9000)\n", false},
		{"redim", "10 dim a(9000)\n20 dim a(9000)\n", false},
		{"implicit only", "10 a(1,1,1,1,1,1,1)=1\n", false},
		{"clr between dims", "10 dim a(7000)\n20 clr\n30 dim b(7000)\n", false},
		{"clr on one line", "10 dim a(7000):clr:dim b(7000)\n", false},
		{"dims in branches", "10 m=2\n20 if m=1 then dim a(7000)\n30 if m=2 then dim b(7000)\n", false},
		{"dim after goto", "10 goto 30\n20 end\n30 dim a(9000)\n", false},
		{"two dims straight", "10 dim a(5000)\n20 dim b(5000)\n", true},
		{"poke 56 twice", "10 poke 56,100\n20 dim a(9000)\n999 poke 56,160\n", false},
		{"dim plus implicit over", "10 dim a(7000)\n20 b(1,1,1,1,1)=1\n30 c(1,1,1,1)=1\n", false},
	}
	for _, c := range cases {
		e := estimate(t, c.src)
		if e.Certain() != c.certain {
			t.Errorf("%s: Certain = %v, want %v (%+v)", c.name, e.Certain(), c.certain, e)
		}
	}
	// The text alone over the limit is certain, whatever else is uncertain.
	e := MemoryEstimate{Program: 40000, Limit: 38911, Free: -1089, Redim: true}
	if !e.Certain() {
		t.Error("program over the limit is not certain")
	}
}

func TestEstimateMemoryReservedPerDialect(t *testing.T) {
	prg := make([]byte, 100)
	e := EstimateMemory([]byte("10 ds=1:ds$=\"x\":ti=2\n"), V2, len(prg), 0x0801, 0xA000)
	if e.Vars != 2 {
		t.Errorf("V2 counts DS and DS$ but not TI: %+v", e)
	}
}
