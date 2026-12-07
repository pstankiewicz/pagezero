package ide

import (
	"testing"

	"pagezero/internal/addrref"
	"pagezero/internal/debuginfo"
)

func TestParseGotoAddr(t *testing.T) {
	env := addrref.Env{Symbol: func(n string) (addrref.SymInfo, bool) {
		if n == "main" {
			return addrref.SymInfo{Value: 0x0810, Label: true}, true
		}
		return addrref.SymInfo{}, false
	}}
	cases := map[string]uint16{
		"$c000":             0xC000,
		"$C000":             0xC000,
		"0xc000":            0xC000,
		"49152":             49152,
		"%1100000000000000": 0xC000,
		"&HC000":            0xC000,
		"$c000+3":           0xC003,
		"main":              0x0810,
		"main+2":            0x0812,
		"$10":               0x10,
		"  $d020  ":         0xD020,
	}
	for in, want := range cases {
		got, err := ParseGotoAddr(in, env)
		if err != nil || got != want {
			t.Errorf("ParseGotoAddr(%q) = %#x, %v; want %#x", in, got, err, want)
		}
	}
	for _, in := range []string{"", "nothing", "$10000", "70000", "a\nb", "$"} {
		if got, err := ParseGotoAddr(in, env); err == nil {
			t.Errorf("ParseGotoAddr(%q) = %#x, want an error", in, got)
		}
	}
}

type lines []string

func (l lines) Lines() int { return len(l) }
func (l lines) Line(i int, dst []byte) []byte {
	return append(dst, l[i]...)
}

func TestFindBasicLine(t *testing.T) {
	src := lines{"10 print \"hi\"\r", "  20 goto 10", "rem not a line", "30000 end", "1234567 x"}
	for num, want := range map[int]int{10: 0, 20: 1, 30000: 3} {
		if got, ok := FindBasicLine(src, num); !ok || got != want {
			t.Errorf("FindBasicLine(%d) = %d, %v; want %d", num, got, ok, want)
		}
	}
	for _, num := range []int{0, 15, 1234567} {
		if _, ok := FindBasicLine(src, num); ok {
			t.Errorf("FindBasicLine(%d) found a line", num)
		}
	}
}

func TestFindAddrLine(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: t.TempDir()})
	b.AddLine(debuginfo.Line{File: "src/main.asm", Line: 12, Start: 0xC000, End: 0xC003})
	in := b.Info()
	got, ok := FindAddrLine(in, 0xC001)
	if !ok || got.File != "src/main.asm" || got.Line != 12 {
		t.Fatalf("got %+v, %v", got, ok)
	}
	if _, ok := FindAddrLine(in, 0xD000); ok {
		t.Error("an address outside the build found a line")
	}
	if _, ok := FindAddrLine(nil, 0xC000); ok {
		t.Error("nil info found a line")
	}
}

func TestParseWatchReadsEveryNotation(t *testing.T) {
	for text, want := range map[string]uint16{
		"%1100000000000000": 0xC000,
		"&HC000":            0xC000,
		"w 49152":           0xC000,
		"rw 0xc000":         0xC000,
		"x $c000":           0xC000,
	} {
		w, err := ParseWatch(nil, text)
		if err != nil || w.Addr != want || w.Len != 1 {
			t.Errorf("%q: %+v, %v", text, w, err)
		}
	}
	w, err := ParseWatch(nil, "w $c000..%1100000000000111")
	if err != nil || w.Addr != 0xC000 || w.Len != 8 {
		t.Errorf("range: %+v, %v", w, err)
	}
	w, err = ParseWatch(nil, "&HC000+16")
	if err != nil || w.Addr != 0xC000 || w.Len != 16 {
		t.Errorf("length: %+v, %v", w, err)
	}
}
