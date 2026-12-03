package builtin

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/lang/basic"
)

func TestBASICDebugInfo(t *testing.T) {
	src := "10 print \"hi\"\n\n20 goto 10\n"
	p := newProject(t, "[[targets]]\nsources = [\"game/main.bas\"]\n", map[string]string{"game/main.bas": src})
	res := buildTarget(t, p)
	if !res.OK || res.Debug == nil {
		t.Fatalf("result: %+v", res)
	}
	_, lines, _ := basic.Tokenize([]byte(src), basic.Options{})
	if len(lines) != 2 {
		t.Fatalf("%d lines", len(lines))
	}
	for _, l := range lines {
		got, ok := res.Debug.LineAt(l.Address)
		if !ok || got.File != "game/main.bas" || got.Line != l.SourceLine+1 || got.Basic != l.Number {
			t.Errorf("BASIC %d: %+v %v", l.Number, got, ok)
		}
	}
	if got := res.Debug.AddrsOf("game/main.bas", 3); len(got) != 1 || got[0].Start != uint32(lines[1].Address) {
		t.Errorf("source line 3: %v (the blank line 2 must not shift it)", got)
	}
	if got := res.Debug.AddrsOfBasic(20); len(got) != 1 {
		t.Errorf("BASIC 20: %v", got)
	}
}

func TestSBASICDebugInfoAndFailure(t *testing.T) {
	src := "start:\n  print \"a\"\n  goto start\n"
	p := newProject(t, "[[targets]]\nsources = [\"main.sbas\"]\n", map[string]string{"main.sbas": src})
	res := buildTarget(t, p)
	if !res.OK || res.Debug == nil {
		t.Fatalf("result: %+v", res)
	}
	if res.Debug.NumLines() == 0 || len(res.Debug.Warnings) != 0 {
		t.Fatalf("debug info: %d lines, warnings %v", res.Debug.NumLines(), res.Debug.Warnings)
	}
	// 0x0801 is the first BASIC line: print "a", from source line 2
	if got, ok := res.Debug.LineAt(0x0801); !ok || got.File != "main.sbas" || got.Line != 2 || got.Basic == 0 {
		t.Errorf("0801: %+v %v", got, ok)
	}
	if got := res.Debug.AddrsOf("main.sbas", 3); len(got) != 1 {
		t.Errorf("source line 3: %v", got)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "main.sbas"), []byte("goto nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res = buildTarget(t, p); res.OK || res.Debug != nil {
		t.Fatalf("a failed build has debug info: %+v", res)
	}
}
