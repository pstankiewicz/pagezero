package builtin

import (
	"bytes"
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
