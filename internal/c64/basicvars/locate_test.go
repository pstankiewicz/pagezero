package basicvars

import "testing"

func TestParseRef(t *testing.T) {
	good := map[string]string{
		"a": "A", "count": "CO", "N%": "N%", "name$": "NA$", "a1": "A1", "A(3)": "A(3)", "b% (1, 2)": "B%(1,2)",
	}
	for in, want := range good {
		r, err := ParseRef(in)
		if err != nil || r.String() != want {
			t.Errorf("%q: %v %v, want %s", in, r, err, want)
		}
	}
	for _, in := range []string{"", "1A", "A(", "A()", "A(1", "A(x)", "A(-1)", "A(1,)", "A$$", "(1)", "A(1)B", "A(1,2,3,4,5,6,7,8,9,10,11,12)"} {
		if _, err := ParseRef(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

// memory builds BASIC memory: A=1.0 (float), N% = 7, S$ = descriptor, and
// the array B(2,1) of floats, with the pointers in zero page.
func table() []byte {
	mem := make([]byte, 0x10000)
	put := func(a int, b ...byte) { copy(mem[a:], b) }
	vt := 0x2000
	put(vt, 'A', 0, 0x81, 0, 0, 0, 0)              // A = 1
	put(vt+7, 'N'|0x80, 0x80, 0x00, 0x07, 0, 0, 0) // N% = 7
	put(vt+14, 'S', 0x80, 3, 0x00, 0x30, 0, 0)     // S$ = 3 bytes at $3000
	at := vt + 21
	// B(2,1): dims 3 x 2 stored last first; 6 floats; entry size 5+4+30
	put(at, 'B', 0, 39, 0, 2, 0, 2, 0, 3)
	for e := 0; e < 6; e++ {
		put(at+9+e*5, 0x81, byte(e), 0, 0, 0)
	}
	end := at + 39
	w := func(a, v int) { mem[a], mem[a+1] = byte(v), byte(v>>8) }
	w(VARTAB, vt)
	w(ARYTAB, at)
	w(STREND, end)
	return mem
}

func TestLocate(t *testing.T) {
	mem := table()
	cases := []struct {
		ref  string
		addr uint16
		size int
	}{
		{"A", 0x2002, 5}, {"N%", 0x2009, 2}, {"S$", 0x2010, 3},
		{"B(0,0)", 0x2015 + 9, 5}, {"B(2,0)", 0x2015 + 9 + 10, 5}, {"B(0,1)", 0x2015 + 9 + 15, 5}, {"B(2,1)", 0x2015 + 9 + 25, 5},
	}
	for _, c := range cases {
		ref, err := ParseRef(c.ref)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Locate(mem, ref)
		if err != nil || p.Addr != c.addr || p.Size != c.size {
			t.Errorf("%s: %+v %v, want $%04X/%d", c.ref, p, err, c.addr, c.size)
		}
	}
	for ref, want := range map[string]error{"Z": ErrNotFound, "A%": ErrNotFound, "B(3,0)": ErrSubscript, "B(1)": ErrSubscript, "A(1)": ErrNotFound, "B%(0,0)": ErrNotFound} {
		r, _ := ParseRef(ref)
		if _, err := Locate(mem, r); err != want {
			t.Errorf("%s: %v, want %v", ref, err, want)
		}
	}
	mem[VARTAB], mem[VARTAB+1] = 0xFF, 0xFF // pointers out of order
	if _, err := Locate(mem, Ref{Name: "A", Kind: Float}); err == nil {
		t.Error("bad pointers accepted")
	}
}
