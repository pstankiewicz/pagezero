package toolchain

// Tests on files that the real MOSpeed 1.0.7.3 wrote (Temurin 21, macOS), for
// small programs written for this purpose: see testdata/mospeed/README.md.
// MOSpeed is in the public domain (Unlicense).

import (
	"os"
	"strings"
	"testing"
)

func fx(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/mospeed/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMoSpeedRealErrors(t *testing.T) {
	cases := []struct {
		name string
		line int // source line, 0: none
		msg  string
	}{
		{"err1", 2, ""}, // a Java exception: checked by its text below
		{"err2", 2, "Syntax error: 20 foo bar"},
		{"err3", 2, "Missing line number in BASIC program: 99"},
	}
	for _, c := range cases {
		src := fx(t, c.name+".bas")
		ds := MoSpeedParse(string(fx(t, c.name+".out")), NewBasicLines("src/"+c.name+".bas", src))
		if len(ds) != 1 {
			t.Errorf("%s: %d diagnostics: %+v", c.name, len(ds), ds)
			continue
		}
		d := ds[0]
		if d.Severity != Error || d.Line != c.line || d.Tool != "mospeed" {
			t.Errorf("%s: %+v", c.name, d)
		}
		if c.line > 0 && d.File != "src/"+c.name+".bas" {
			t.Errorf("%s: file %q", c.name, d.File)
		}
		switch c.name {
		case "err1":
			// A Java exception from the compiler, reported by its text.
			if !strings.Contains(d.Message, "because \"left\" is null") {
				t.Errorf("err1: %q", d.Message)
			}
		default:
			if d.Message != c.msg {
				t.Errorf("%s: message %q, want %q", c.name, d.Message, c.msg)
			}
		}
	}
}

func TestMoSpeedRealBlocksOfANumberedProgram(t *testing.T) {
	es := ParseMoSpeedDbg(fx(t, "loop.prg.dbg"))
	if len(es) < 1000 {
		t.Fatalf("%d entries", len(es))
	}
	got := MoSpeedBlocks(es)
	want := []MoSpeedBlock{{10, 0x81f, 0x824}, {20, 0x824, 0x852}, {30, 0x852, 0x863}, {40, 0x863, 0x878}, {50, 0x878, 0x87c}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	lines := NewBasicLines("loop.bas", fx(t, "loop.bas"))
	for i, b := range got {
		if l, ok := lines.Line(b.Line); !ok || l != i+1 {
			t.Errorf("BASIC line %d: source line %d, %v", b.Line, l, ok)
		}
	}
}

func TestMoSpeedRealLabelSource(t *testing.T) {
	// MOSpeed wrote the numbered text it made of the labels; the numbering
	// rule of NewBasicLines must give the same lines.
	src := fx(t, "labels.bas")
	lines := NewBasicLines("labels.bas", src)
	asc := strings.Split(strings.TrimSpace(string(fx(t, "labels.prg.asc"))), "\n")
	if len(asc) != 4 {
		t.Fatalf("asc: %q", asc)
	}
	for i, l := range asc {
		n, _, ok := leadingNumber([]byte(strings.TrimSpace(l)))
		if !ok {
			t.Fatalf("asc line %q", l)
		}
		if got, ok := lines.Line(n); !ok || got != i+1 {
			t.Errorf("BASIC line %d: source line %d, %v; want %d", n, got, ok, i+1)
		}
	}
	got := MoSpeedBlocks(ParseMoSpeedDbg(fx(t, "labels.prg.dbg")))
	want := []MoSpeedBlock{{110, 0x81f, 0x824}, {120, 0x824, 0x82b}, {130, 0x82b, 0x832}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestMoSpeedRealConstants(t *testing.T) {
	c := ParseMoSpeedConstants(fx(t, "loop.prg.nl"))
	for name, want := range map[string]int{"CHROUT": 0xFFD2, "REALFAC": 0xBBA2, "FACSTR": 0xBDDF, "FACADD": 0xB867} {
		if c[name] != want {
			t.Errorf("%s = %#x, want %#x", name, c[name], want)
		}
	}
	if _, ok := c["TMP_ZP"]; ok {
		t.Error("a decimal constant was read")
	}
	if len(c) < 80 {
		t.Errorf("%d constants", len(c))
	}
}
