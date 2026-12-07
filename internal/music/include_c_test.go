package music

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlayerRealCC65(t *testing.T) {
	realTools(t)
	cl, err := exec.LookPath("cl65")
	if err != nil {
		t.Skip("no cl65")
	}
	in, _ := tuneInfo(t)
	src := in.Player(CC65, PlayerOptions{Song: 2}) + "\nint main(void) { music_start(); for (;;) { } return 0; }\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, cl, "-t", "c64", "-o", "m.prg", "m.c")
}

func TestPlayerRealProg8(t *testing.T) {
	realTools(t)
	jar := os.Getenv("PAGEZERO_PROG8C_JAR")
	java := os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
		t.Skip("set PAGEZERO_PROG8C_JAR and have a working java (or PAGEZERO_JAVA)")
	}
	in, tune := tuneInfo(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.sid"), tune, 0o644); err != nil {
		t.Fatal(err)
	}
	player := strings.TrimSuffix(in.Player(Prog8, PlayerOptions{Song: 2}), "}\n")
	src := "%import syslib\n%zeropage basicsafe\n\n" + in.Include(Prog8, "a.sid") + "\n" +
		player + "\n    sub start() {\n        music_start()\n        repeat {\n        }\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "t.p8"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, java, "-jar", jar, "-target", "c64", "t.p8")
	prg, err := os.ReadFile(filepath.Join(dir, "t.prg"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(prg, tune[in.Skip:in.Skip+in.Size]) {
		t.Error("the tune is not in the program")
	}
}
