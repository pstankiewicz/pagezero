package ide

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
)

func renBasicProject(t *testing.T) (string, *SymbolIndex) {
	return symProject(t, map[string]string{
		"a.bas": "10 FORI=1TO10:SC=SC+I:NEXTI\r\n20 REM SC and I\r\n30 PRINT \"SC\";SCARE;SC$;SC(1)\r\n40 DATA SC,I\r\n",
		"b.bas": "10 SC=5:X=SC\n",
		"c.asm": "sc = 1\n",
	})
}

func basicSrcs(x *SymbolIndex) []RefSource {
	var out []RefSource
	for _, f := range x.FilesOfLang("basic") {
		out = append(out, RefSource{Rel: f})
	}
	return out
}

func offsetOf(t *testing.T, root, rel, sub string, n int) int {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(root, rel))
	i := 0
	for ; n > 0; n-- {
		j := strings.Index(string(b[i:]), sub)
		if j < 0 {
			t.Fatal("no", sub)
		}
		i += j + len(sub)
	}
	return i - len(sub)
}

func TestPlanBasicRenameAcrossFiles(t *testing.T) {
	root, x := renBasicProject(t)
	off := offsetOf(t, root, "a.bas", "SC", 1)
	p, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.C64, off, "TT")
	if err != nil {
		t.Fatal(err)
	}
	// a.bas: SC SC (assign, read) and SCARE; b.bas: SC, SC. Not SC$ or SC(.
	if len(p.Refs) != 5 || len(p.Files) != 2 {
		t.Fatalf("refs %+v files %v", p.Refs, p.Files)
	}
	if len(p.Aliases) != 1 || p.Aliases[0] != "SCARE" {
		t.Errorf("aliases %v", p.Aliases)
	}
	for _, f := range p.Files {
		if _, err := p.RewriteFile(root, f); err != nil {
			t.Fatal(f, err)
		}
	}
	a, _ := os.ReadFile(filepath.Join(root, "a.bas"))
	want := "10 FORI=1TO10:TT=TT+I:NEXTI\r\n20 REM SC and I\r\n30 PRINT \"SC\";TT;SC$;SC(1)\r\n40 DATA SC,I\r\n"
	if string(a) != want {
		t.Errorf("a.bas:\n%q\nwant\n%q", a, want)
	}
	b, _ := os.ReadFile(filepath.Join(root, "b.bas"))
	if string(b) != "10 TT=5:X=TT\n" {
		t.Errorf("b.bas %q", b)
	}
	c, _ := os.ReadFile(filepath.Join(root, "c.asm"))
	if string(c) != "sc = 1\n" {
		t.Error("asm file changed")
	}
}

func TestPlanBasicRenameRefusals(t *testing.T) {
	root, x := renBasicProject(t)
	at := func(sub string, n int) int { return offsetOf(t, root, "a.bas", sub, n) }
	srcs := basicSrcs(x)
	cases := []struct {
		name string
		off  int
		new  string
		want error
	}{
		{"keyword inside", at("SC", 1), "TOTAL", ErrRenameKeyword},
		{"keyword start", at("SC", 1), "GOTOX", ErrRenameKeyword},
		{"bad char", at("SC", 1), "A_B", ErrRenameBadName},
		{"digit first", at("SC", 1), "1A", ErrRenameBadName},
		{"collision", at("SC", 1), "I", ErrRenameExists},
		{"reserved by 2 chars", at("SC", 1), "TIME", ErrRenameReserved},
		{"reserved ti", at("SC", 1), "TI", ErrRenameReserved},
		{"same", at("SC", 1), "sc", ErrRenameSame},
		{"not a name", at("REM", 1), "Q", ErrRenameUnknown},
		{"line number", 3, "Q", ErrRenameUnknown},
	}
	for _, c := range cases {
		_, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, c.off, c.new)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	// A dollar variable may take a name another type already has.
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, at("SC$", 1), "I"); err != nil {
		t.Errorf("suffix: %v", err)
	}
}

func TestPlanBasicRenameReservedOld(t *testing.T) {
	root, x := symProject(t, map[string]string{"t.bas": "10 TI$=\"000000\":X=TI\n"})
	_, err := PlanBasicRename(x, []RefSource{{Rel: "t.bas"}}, "t.bas", machine.C64, offsetOf(t, root, "t.bas", "TI", 1), "Q")
	if !errors.Is(err, ErrRenameReserved) {
		t.Fatal(err)
	}
}

func TestBasicRewriteHolds(t *testing.T) {
	src := []byte("10 FORI=1TO5:NEXTI\n")
	occ := basic.ScanVars(src, nil)
	spans := []basicSpan{{occ[0].Start, occ[0].End, "I"}, {occ[1].Start, occ[1].End, "I"}}
	if !basicRewriteHolds(src, occ, spans, "J", "I", "J", nil) {
		t.Error("a plain rename was refused")
	}
	// IF is a keyword: the name would vanish from the program.
	if basicRewriteHolds(src, occ, spans, "IF", "I", "IF", nil) {
		t.Error("a keyword name was accepted")
	}
}

func TestPlanBasicRenameX16(t *testing.T) {
	root, x := symProject(t, map[string]string{
		"a.bas": "10 A=$FF:SC=SC+1:B=%1010+SCARE\n20 VPOKE 1,2,SC\n",
		"b.bas": "#dialect v2\n10 SC=1\n",
	})
	off := offsetOf(t, root, "a.bas", "SC", 1)
	p, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.X16, off, "TT")
	if err != nil {
		t.Fatal(err)
	}
	// SC SC SCARE SC in a.bas; b.bas is V2 and stays.
	if len(p.Refs) != 4 || len(p.Files) != 1 || p.Files[0] != "a.bas" {
		t.Fatalf("refs %+v files %v", p.Refs, p.Files)
	}
	if _, err := p.RewriteFile(root, "a.bas"); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(filepath.Join(root, "a.bas"))
	if want := "10 A=$FF:TT=TT+1:B=%1010+TT\n20 VPOKE 1,2,TT\n"; string(out) != want {
		t.Errorf("got %q", out)
	}
	// The hex literal is no variable.
	_, err = PlanBasicRename(x, basicSrcs(x), "a.bas", machine.X16, offsetOf(t, root, "a.bas", "FF", 1), "ZZ")
	if !errors.Is(err, ErrRenameUnknown) {
		t.Errorf("hex: %v", err)
	}
	for _, n := range []string{"TI", "ST", "TIME"} {
		if _, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.X16, off, n); !errors.Is(err, ErrRenameReserved) {
			t.Errorf("%s: %v", n, err)
		}
	}
	// DS is no X16 system variable.
	if _, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.X16, off, "DS"); err != nil {
		t.Errorf("DS: %v", err)
	}
	// MOD is an X16 function: MODE is MOD and E.
	if _, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.X16, off, "MODE"); !errors.Is(err, ErrRenameKeyword) {
		t.Errorf("MODE: %v", err)
	}
	// PSGVOL is an X16 word but no word of V2.
	if _, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.C64, off, "PSGVOL"); err != nil {
		t.Errorf("V2 PSGVOL: %v", err)
	}
	if _, err := PlanBasicRename(x, basicSrcs(x), "a.bas", machine.X16, off, "PSGVOL"); !errors.Is(err, ErrRenameKeyword) {
		t.Errorf("X16 PSGVOL: %v", err)
	}
}

func TestPlanBasicRenameBASIC65(t *testing.T) {
	root, x := symProject(t, map[string]string{
		"a.bas": "#dialect basic65\n10 AB=$FF:AB=AB+1:B$=\"x\"\n20 DOPEN#1,\"F\":AB(1)=2\n",
	})
	srcs := basicSrcs(x)
	off := offsetOf(t, root, "a.bas", "AB", 1)
	p, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, off, "CD")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Refs) != 3 { // AB(1) is another variable
		t.Fatalf("refs %+v", p.Refs)
	}
	for _, n := range []string{"EL", "ER", "TI", "DS"} {
		if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, off, n); !errors.Is(err, ErrRenameReserved) {
			t.Errorf("%s: %v", n, err)
		}
	}
	// PEN is a word of BASIC 65 (BEGIN too), so the new name holds one.
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, off, "XPEN"); !errors.Is(err, ErrRenameKeyword) {
		t.Errorf("XPEN: %v", err)
	}
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", "FF", 1), "ZZ"); !errors.Is(err, ErrRenameUnknown) {
		t.Errorf("hex: %v", err)
	}
}

func TestPlanBasicRenameBASIC65SigChars(t *testing.T) {
	root, x := symProject(t, map[string]string{
		"a.bas": "#dialect basic65\n10 SCARE=1:SC=2:XY=3\n",
	})
	srcs := basicSrcs(x)
	// SCARE and SC may be one variable or two: refuse either way.
	for _, name := range []string{"SC", "SCARE"} {
		_, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", name, 1), "QQ")
		if !errors.Is(err, ErrRenameSigChars) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A new name that shares two letters with another name is unclear too.
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", "XY", 1), "SCAB"); !errors.Is(err, ErrRenameSigChars) {
		t.Errorf("new: %v", err)
	}
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", "XY", 1), "WW"); err != nil {
		t.Error(err)
	}
}

func TestPlanBasicRenameDoubt(t *testing.T) {
	root, x := symProject(t, map[string]string{
		"a.bas": "#dialect basic65\n10 A=&H1F:HX=1:H1=2\n20 B=@Q\n",
		"b.bas": "#dialect x16\n10 A=$FFG:G=1\n",
	})
	srcs := basicSrcs(x)
	_, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", "H1F", 1), "ZZ")
	if !errors.Is(err, ErrRenameUnsure) {
		t.Errorf("literal: %v", err)
	}
	// HX shares H and X with nothing, but H1F (identity H1) is the doubt.
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", "H1=2", 1), "ZZ"); !errors.Is(err, ErrRenameUnsure) {
		t.Errorf("same identity: %v", err)
	}
	if _, err := PlanBasicRename(x, srcs, "a.bas", machine.C64, offsetOf(t, root, "a.bas", "A=", 1), "ZZ"); err != nil {
		t.Errorf("unrelated: %v", err)
	}
	if _, err := PlanBasicRename(x, srcs, "b.bas", machine.C64, offsetOf(t, root, "b.bas", "G=1", 1), "ZZ"); !errors.Is(err, ErrRenameUnsure) {
		t.Errorf("glued: %v", err)
	}
}

func TestPlanBasicRenameStaleFile(t *testing.T) {
	root, x := renBasicProject(t)
	p, err := PlanBasicRename(x, basicSrcs(x), "b.bas", machine.C64, offsetOf(t, root, "b.bas", "SC", 1), "TT")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.bas"), []byte("5 \n10 SC=5:X=SC\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RewriteFile(root, "b.bas"); err == nil {
		t.Fatal("a changed file was rewritten")
	}
}
