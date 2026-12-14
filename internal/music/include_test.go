package music

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/zpasm"
)

// program is the snippet pair as a source: the player at $0810, then the tune.
func program(in *Info, d Dialect, rel string) string {
	var b strings.Builder
	switch d {
	case ACME:
		b.WriteString("* = $0810\n")
	case Tass64:
		b.WriteString("* = $0810\n")
	case KickAss:
		b.WriteString("*=$0810\n")
	case CA65:
		b.WriteString(".segment \"CODE\"\n")
	}
	b.WriteString(in.Player(d, PlayerOptions{Song: 2, Line: 0}))
	b.WriteString("\n")
	b.WriteString(in.Include(d, rel))
	return b.String()
}

func tuneInfo(t *testing.T) (*Info, []byte) {
	t.Helper()
	spec := goodTune()
	b := spec.bytes()
	in, err := Analyze("music/test.sid", b)
	if err != nil {
		t.Fatal(err)
	}
	return in, b
}

// imageAt returns the n bytes at address a of a PRG.
func imageAt(prg []byte, a, n int) []byte {
	load := int(prg[0]) | int(prg[1])<<8
	off := 2 + a - load
	if off < 2 || off+n > len(prg) {
		return nil
	}
	return prg[off : off+n]
}

func checkPRG(t *testing.T, who string, prg []byte, in *Info, tune []byte) {
	t.Helper()
	if len(prg) < 4 {
		t.Fatalf("%s: no output", who)
	}
	got := imageAt(prg, int(in.Load), in.Size)
	if !bytes.Equal(got, tune[in.Skip:in.Skip+in.Size]) {
		t.Errorf("%s: the tune is not at $%04X as in the file", who, in.Load)
	}
	// The player is at $0810 and begins with SEI.
	if p := imageAt(prg, 0x0810, 1); p == nil || p[0] != 0x78 {
		t.Errorf("%s: no SEI at $0810", who)
	}
}

func TestIncludeZpasm(t *testing.T) {
	in, tune := tuneInfo(t)
	for _, d := range []struct {
		d  Dialect
		zd zpasm.Dialect
	}{{ACME, zpasm.ACME}, {Tass64, zpasm.Tass64}} {
		src := program(in, d.d, "../music/test.sid")
		res := zpasm.Assemble(zpasm.Options{
			Dialect: d.zd, Entry: "src/main.asm",
			Files: zpasm.MapSource{"src/main.asm": src, "music/test.sid": string(tune)},
		})
		if !res.OK() {
			t.Fatalf("%s: %v\n%s", d.d, res.Diagnostics, src)
		}
		checkPRG(t, "zpasm "+string(d.d), res.PRG(), in, tune)
	}
}

func realTools(t *testing.T) {
	t.Helper()
	if os.Getenv("PAGEZERO_REAL_TOOLS") != "1" {
		t.Skip("set PAGEZERO_REAL_TOOLS=1 to run the tests with the real assemblers")
	}
}

func run(t *testing.T, dir string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func writeProject(t *testing.T, tune []byte, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "music", "test.sid"), tune, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.asm"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestIncludeRealACME(t *testing.T) {
	realTools(t)
	exe, err := exec.LookPath("acme")
	if err != nil {
		t.Skip("no acme")
	}
	in, tune := tuneInfo(t)
	dir := writeProject(t, tune, program(in, ACME, "music/test.sid"))
	run(t, dir, exe, "-f", "cbm", "-o", "out.prg", "main.asm")
	prg, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
	checkPRG(t, "acme", prg, in, tune)
}

func TestIncludeReal64tass(t *testing.T) {
	realTools(t)
	exe, err := exec.LookPath("64tass")
	if err != nil {
		t.Skip("no 64tass")
	}
	in, tune := tuneInfo(t)
	dir := writeProject(t, tune, program(in, Tass64, "music/test.sid"))
	run(t, dir, exe, "-a", "-o", "out.prg", "main.asm")
	prg, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
	checkPRG(t, "64tass", prg, in, tune)
}

func TestIncludeRealKickAss(t *testing.T) {
	realTools(t)
	jar := os.Getenv("PAGEZERO_KICKASS_JAR")
	java := os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
		t.Skip("set PAGEZERO_KICKASS_JAR and have a working java (or PAGEZERO_JAVA)")
	}
	in, tune := tuneInfo(t)
	dir := writeProject(t, tune, program(in, KickAss, "music/test.sid"))
	run(t, dir, java, "-jar", jar, "main.asm", "-o", "out.prg")
	prg, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
	checkPRG(t, "kickass", prg, in, tune)
}

func TestIncludeRealCA65(t *testing.T) {
	realTools(t)
	ca, err1 := exec.LookPath("ca65")
	ld, err2 := exec.LookPath("ld65")
	if err1 != nil || err2 != nil {
		t.Skip("no ca65 and ld65")
	}
	in, tune := tuneInfo(t)
	dir := writeProject(t, tune, program(in, CA65, "music/test.sid"))
	cfg := "MEMORY { MAIN: file = %O, start = $0810, size = $F000, fill = yes; }\n" +
		"SEGMENTS { CODE: load = MAIN, type = rw; MUSIC: load = MAIN, type = rw, start = $1000; }\n"
	if err := os.WriteFile(filepath.Join(dir, "t.cfg"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, ca, "-o", "main.o", "main.asm")
	run(t, dir, ld, "-C", "t.cfg", "-o", "out.bin", "main.o")
	bin, _ := os.ReadFile(filepath.Join(dir, "out.bin"))
	prg := append([]byte{0x10, 0x08}, bin...)
	checkPRG(t, "ca65", prg, in, tune)
}

func TestPlayerText(t *testing.T) {
	in, _ := tuneInfo(t)
	s := in.Player(ACME, PlayerOptions{Song: 2, Line: 100})
	for _, want := range []string{"lda #1 ", "lda #100", "jsr music_init", "jsr music_play", "init $1000", "play $1004", "song 1 of 3"} {
		if !strings.Contains(s, want) {
			t.Errorf("player lacks %q:\n%s", want, s)
		}
	}
	// A tune with no play routine only calls init.
	np := *in
	np.Play = 0
	s = np.Player(ACME, PlayerOptions{})
	if strings.Contains(s, "jsr music_play") || !strings.Contains(s, "no play routine") {
		t.Errorf("no-play player:\n%s", s)
	}
	// A CIA tune says so.
	cia := *in
	cia.CIA = true
	if !strings.Contains(cia.Player(Tass64, PlayerOptions{}), "CIA 1") {
		t.Error("no CIA warning")
	}
	// A title with control characters stays on one line.
	odd := *in
	odd.Title = "a\r\nb\x00c"
	if strings.Count(odd.Player(ACME, PlayerOptions{}), "\n") != strings.Count(s, "\n")+0 && strings.ContainsAny(strings.SplitN(odd.Player(ACME, PlayerOptions{}), "\n", 2)[0], "\r\x00") {
		t.Error("control characters leaked into a comment")
	}
}

func TestBinaryLine(t *testing.T) {
	for d, want := range map[Dialect]string{
		ACME: "!binary \"a.bin\"\n", Tass64: ".binary \"a.bin\"\n", KickAss: ".import binary \"a.bin\"\n",
		CA65: ".incbin \"a.bin\"\n", Prog8: "%asmbinary \"a.bin\"\n", CC65: "", DASM: "\tincbin \"a.bin\"\n",
	} {
		if got := BinaryLine(d, "a.bin"); got != want {
			t.Errorf("%s: %q, want %q", d, got, want)
		}
	}
}
