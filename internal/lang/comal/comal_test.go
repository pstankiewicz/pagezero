package comal

import (
	"strings"
	"testing"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
)

func TestNumberPlain(t *testing.T) {
	n, err := Number([]byte("// hi\r\n\r\n  PRINT \"a\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(n.Text) != "0010 // hi\n0020 PRINT \"a\"\n" || n.Already {
		t.Fatalf("%q", n.Text)
	}
	if s, ok := n.SourceLine(20); !ok || s != 2 {
		t.Fatalf("map %v %v", s, ok)
	}
}

func TestNumberAlready(t *testing.T) {
	n, err := Number([]byte("100 PRINT 1\nEND\n"))
	if err != nil || !n.Already || string(n.Text) != "0100 PRINT 1\n0101 END\n" {
		t.Fatalf("%v %q", err, n.Text)
	}
	if _, err := Number([]byte("10000 PRINT 1\n")); err == nil {
		t.Fatal("range")
	}
}

func TestNumberStepShrinks(t *testing.T) {
	n, err := Number([]byte(strings.Repeat("NULL\n", 2000)))
	if err != nil || n.Step >= 10 || n.Lines[1999].No > MaxLineNumber {
		t.Fatalf("%v %d", err, n.Step)
	}
	if _, err := Number([]byte(strings.Repeat("NULL\n", 10000))); err == nil {
		t.Fatal("too long")
	}
}

func TestCheck(t *testing.T) {
	if f := Check([]byte("PROC a\n  IF x THEN\n    PRINT 1\n  ENDIF\nENDPROC a\nIF y THEN PRINT 2\n")); len(f) != 0 {
		t.Fatalf("%+v", f)
	}
	f := Check([]byte("WHILE x DO\nENDIF\nPRINT \"open\n"))
	keys := map[string]bool{}
	for _, x := range f {
		keys[x.Key] = true
	}
	for _, k := range []string{"cml_unexpected", "cml_unclosed", "cml_string"} {
		if !keys[k] {
			t.Errorf("missing %s in %+v", k, f)
		}
	}
}

func TestBuildDisk(t *testing.T) {
	img, run, probs := guest.BuildDisk(Guest, "t", []guest.Source{{Path: "src/Main.cml", Data: []byte("PRINT 1\n")}}, "")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	if run.Keys != "enter \"MAIN\"\nrun\n" || run.Image != "comal80" {
		t.Fatalf("%q", run.Keys)
	}
	d, err := disk.Read(img)
	if err != nil || len(d.Entries) != 1 || d.Entries[0].Type != disk.SEQ {
		t.Fatalf("%v %+v", err, d)
	}
	if got := string(Decode(d.Entries[0].Data)); got != "0010 print 1\n" {
		t.Fatalf("%q", got)
	}
}

// Names and keywords go to the cartridge in ASCII capitals (a lower-case
// name is garbled by ENTER); the letters of strings and comments swap case
// (PETSCII), so that they show as they were written.
func TestEncodePETSCII(t *testing.T) {
	in := "0010 count:=1e3 // Keep\n0020 print \"Hello, ok\";count\n"
	got, bad := Encode([]byte(in))
	want := "0010 COUNT:=1E3 // \xcbEEP\r0020 PRINT \"\xc8ELLO, OK\";COUNT\r"
	if bad != 0 || string(got) != want {
		t.Fatalf("%q (%d bad), want %q", got, bad, want)
	}
	if back := string(Decode(got)); back != "0010 count:=1e3 // Keep\n0020 print \"Hello, ok\";count\n" {
		t.Fatalf("decoded %q", back)
	}
}
