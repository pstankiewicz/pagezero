package debuginfo

import "testing"

// The csym records are read from testdata/real/m.dbg, which cl65 and ld65
// 2.19 wrote for main.c: "i" is a local of main on the software stack (offs
// -1), "n" the parameter of bump.
func TestLd65Locals(t *testing.T) {
	in := parse(t, Resolver{Root: "/proj", Dir: "/proj", Skip: []string{"main.s"}}, Ld65DbgFile, readTestdata(t, "m.dbg"))
	if got := in.LocalsOf("main"); len(got) != 1 || got[0] != (Local{Name: "i", Func: "main", Class: "auto", Offset: -1, HasOffset: true}) {
		t.Errorf("locals of main: %+v", got)
	}
	if got := in.LocalsOf("bump"); len(got) != 1 || got[0].Name != "n" || got[0].Class != "auto" || got[0].HasOffset {
		t.Errorf("locals of bump: %+v", got)
	}
	if len(in.Locals) != 2 {
		t.Errorf("locals: %+v", in.Locals)
	}
}

func TestLd65LocalsEdgeCases(t *testing.T) {
	const dbg = `version	major=2,minor=0
csym	id=0,name="f",scope=1,type=0,sc=ext,sym=5
csym	id=1,name="r",scope=1,type=0,sc=reg,offs=2
csym	id=2,name="s",scope=1,type=0,sc=static,sym=6
csym	id=3,name="g",scope=0,type=0,sc=ext,sym=7
csym	id=4,name="lost",scope=99,type=0,sc=auto,offs=1
csym	id=5,name="big",scope=1,type=0,sc=auto,offs=-99999999
csym	id=6,name="noname",scope=1
csym	name="noid",scope=1
scope	id=0,name="",mod=0
scope	id=1,name="_f",mod=0,type=scope,sym=5
sym	id=5,name="_f",val=0x800,seg=0,type=lab
sym	id=6,name="L0001",val=0x9c0,seg=1,type=lab
sym	id=7,name="_g",val=0x9c1,seg=1,type=lab
seg	id=0,name="CODE",start=0x800,size=0x40
seg	id=1,name="BSS",start=0x9c0,size=0x10
`
	in := parse(t, Resolver{Root: "/proj"}, Ld65DbgFile, dbg)
	got := map[string]Local{}
	for _, l := range in.Locals {
		got[l.Name] = l
	}
	if len(got) != 4 { // r, s, big and noname; "noid" has no id and "lost" no function
		t.Fatalf("locals: %+v", in.Locals)
	}
	if r := got["r"]; r.Class != "reg" || r.Offset != 2 || !r.HasOffset || r.Func != "f" {
		t.Errorf("r: %+v", r)
	}
	if s := got["s"]; s.Class != "static" || !s.HasAddr || s.Addr != 0x9c0 {
		t.Errorf("s: %+v", s)
	}
	if b := got["big"]; b.Offset < -1<<20 {
		t.Errorf("big: %+v", b)
	}
	if _, ok := got["f"]; ok {
		t.Error("the function itself is a local")
	}
	if _, ok := got["g"]; ok {
		t.Error("a global is a local")
	}
}
