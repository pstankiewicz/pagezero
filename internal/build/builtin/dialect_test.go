package builtin

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/project"

)

func readPRG(t *testing.T, root string) []byte {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(root, "build", "main.prg"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Hand checked bytes: HIRES is $64 $01, ON ERROR $64 $43 (petcat -wsimon).
func TestSimonsBuildBytes(t *testing.T) {
	src := "10 hires 0,1\r\n20 on error goto 10\r\n"
	p := newProject(t, "[[targets]]\nsources = [\"game.sbs\"]\n", map[string]string{"game.sbs": src})
	res := buildTarget(t, p)
	if !res.OK || res.Dialect != "simons" || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v", res)
	}
	want := []byte{
		0x01, 0x08, // load address $0801
		0x0c, 0x08, 0x0a, 0x00, 0x64, 0x01, ' ', '0', ',', '1', 0x00, // 10 HIRES 0,1
		0x18, 0x08, 0x14, 0x00, 0x64, 0x43, ' ', 0x89, ' ', '1', '0', 0x00, // 20 ON ERROR GOTO 10
		0x00, 0x00,
	}
	if got := readPRG(t, p.Root); !bytes.Equal(got, want) {
		t.Fatalf("got % x\nwant % x", got, want)
	}
	if res.Debug == nil {
		t.Fatal("no debug info")
	}
	// The line links have the format of BASIC V2, so the debugger finds the
	// lines as for any BASIC program: the address of a line is its link.
	for _, c := range []struct {
		addr uint16
		line int
		num  int
	}{{0x0801, 1, 10}, {0x080c, 2, 20}} {
		loc, ok := res.Debug.LineAt(c.addr)
		if !ok || loc.File != "game.sbs" || loc.Line != c.line || loc.Basic != c.num {
			t.Errorf("$%04x: %+v %v", c.addr, loc, ok)
		}
	}
	if got := res.Debug.AddrsOfBasic(20); len(got) != 1 || got[0].Start != 0x080c {
		t.Errorf("BASIC 20: %v", got)
	}
}

func TestDialectChoice(t *testing.T) {
	cases := []struct {
		name, toml, file, src, dialect string
		okBuild                        bool
	}{
		{"extension tsb", "sources = [\"a.tsb\"]\n", "a.tsb", "10 cls\n", "tsb", true},
		{"directive", "sources = [\"a.bas\"]\n", "a.bas", "#dialect simons\n10 hires 0,1\n", "simons", true},
		{"directive wins", "sources = [\"a.sbs\"]\n", "a.sbs", "#dialect tsb\n10 cls\n", "tsb", true},
		{"target dialect", "dialect = \"tsbneo\"\nsources = [\"a.bas\"]\n", "a.bas", "10 monitor\n", "tsbneo", true},
		{"v2", "sources = [\"a.bas\"]\n", "a.bas", "10 print\n", "", true},
		{"unknown directive", "sources = [\"a.bas\"]\n", "a.bas", "#dialect pascal\n10 print\n", "", false},
	}
	for _, c := range cases {
		p := newProject(t, "[[targets]]\n"+c.toml, map[string]string{c.file: c.src})
		res := buildTarget(t, p)
		if res.OK != c.okBuild || res.Dialect != c.dialect {
			t.Errorf("%s: ok=%v dialect=%q %v", c.name, res.OK, res.Dialect, res.Diagnostics)
		}
	}
}

func TestV2ProgramWithDialectWordWarns(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.bas\"]\n", map[string]string{"a.bas": "10 hires 0,1\n"})
	res := buildTarget(t, p)
	if !res.OK {
		t.Fatal(res.Diagnostics)
	}
	found := false
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "HIRES") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning: %v", res.Diagnostics)
	}
}

func TestBadTargetDialect(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte("[[targets]]\ndialect = \"pascal\"\nsources = [\"a.bas\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.bas"), []byte("10 print\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := project.Load(root); err == nil || !strings.Contains(err.Error(), "dialect") {
		t.Errorf("err %v", err)
	}
}
