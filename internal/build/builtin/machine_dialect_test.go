package builtin

import (
	"bytes"
	"strings"
	"testing"
)

// A BASIC 7.0 program is written with the C128's load address and links,
// and the build says that a C64 does not run it.
func TestBASIC7BuildBytes(t *testing.T) {
	src := "#dialect basic7\n10 dopen#1,\"A\"\n20 end\n"
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": src})
	res := buildTarget(t, p)
	if !res.OK || res.Dialect != "basic7" {
		t.Fatalf("result: %+v %v", res, res.Diagnostics)
	}
	want := []byte{
		0x01, 0x1c, // load address $1C01
		0x0e, 0x1c, 0x0a, 0x00, 0xfe, 0x0d, '#', '1', ',', '"', 0xc1, '"', 0x00, // 10 DOPEN#1,"A" (a capital is a shifted letter)
		0x14, 0x1c, 0x14, 0x00, 0x80, 0x00, // 20 END
		0x00, 0x00,
	}
	if got := readPRG(t, p.Root); !bytes.Equal(got, want) {
		t.Fatalf("got % x\nwant % x", got, want)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == "bld_machine_dialect" {
			found = true
		}
	}
	if !found {
		t.Errorf("no notice that a C64 does not run it: %v", res.Diagnostics)
	}
}

func TestBASIC35BuildTargetKey(t *testing.T) {
	p := newProject(t, "[[targets]]\ndialect = \"3.5\"\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "10 color 0,1\n"})
	res := buildTarget(t, p)
	if !res.OK || res.Dialect != "basic35" {
		t.Fatalf("result: %+v %v", res, res.Diagnostics)
	}
	if got := readPRG(t, p.Root); got[0] != 0x01 || got[1] != 0x10 || got[6] != 0xe7 {
		t.Errorf("% x", got)
	}
}

// In a Plus/4 or C128 project a .bas file is in the machine's own BASIC
// without a #dialect line, loads where that BASIC starts and needs no note.
func TestMachineProjectBASIC(t *testing.T) {
	for _, c := range []struct {
		machine, dialect, src string
		load                  uint16
		token                 byte // the first token of line 10
	}{
		{"plus4", "basic35", "10 color 0,1\n", 0x1001, 0xe7},
		{"c128", "basic7", "10 color 0,1\n", 0x1C01, 0xe7},
	} {
		p := newProject(t, "machine = \""+c.machine+"\"\n[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": c.src})
		res := buildTarget(t, p)
		if !res.OK || res.Dialect != c.dialect {
			t.Fatalf("%s: %+v %v", c.machine, res, res.Diagnostics)
		}
		for _, d := range res.Diagnostics {
			if d.Key == "bld_machine_dialect" {
				t.Errorf("%s: note for its own BASIC: %v", c.machine, d)
			}
		}
		got := readPRG(t, p.Root)
		if int(got[0])|int(got[1])<<8 != int(c.load) || got[6] != c.token {
			t.Errorf("%s: % x", c.machine, got)
		}
	}
	// BASIC 7.0 in a Plus/4 project keeps the C128's load address and says so.
	p := newProject(t, "machine = \"plus4\"\n[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "#dialect basic7\n10 dopen#1,\"A\"\n"})
	res := buildTarget(t, p)
	note := false
	for _, d := range res.Diagnostics {
		note = note || d.Key == "bld_machine_dialect" && strings.Contains(d.Message, "C128") && strings.Contains(d.Message, "Plus/4")
	}
	if got := readPRG(t, p.Root); !res.OK || !note || got[1] != 0x1c {
		t.Errorf("basic7 in a plus4 project: %v % x", res.Diagnostics, got)
	}
	// BASIC V2 chosen by the target loads at the Plus/4's BASIC start.
	p = newProject(t, "machine = \"plus4\"\n[[targets]]\ndialect = \"v2\"\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "10 print 1\n"})
	if res := buildTarget(t, p); !res.OK || res.Dialect != "" {
		t.Fatalf("v2: %+v", res)
	}
	if got := readPRG(t, p.Root); got[0] != 0x01 || got[1] != 0x10 || got[6] != 0x99 {
		t.Errorf("v2 in plus4: % x", got)
	}
}
