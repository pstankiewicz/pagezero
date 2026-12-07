package tools

import (
	"bytes"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"pagezero/internal/gfx/source"
)

// Round trips with the real assemblers: the exported source of a program is
// assembled by the tool and must give the original bytes. They run only with
//
//	PAGEZERO_REAL_TOOLS=1 go test ./internal/tools -run Real -v
//
// and skip the assemblers that are missing. KickAssembler needs
// PAGEZERO_KICKASS_JAR (and java, or PAGEZERO_JAVA); DASM is found on PATH
// or by PAGEZERO_DASM.

func realPrograms() [][]byte {
	all := []byte{0x00, 0xC0}
	for op := 0; op < 256; op++ {
		all = append(all, byte(op), 0x10, 0x00)
	}
	inRange := []byte{0x00, 0xC0}
	for op := 0; op < 256; op++ {
		inRange = append(inRange, byte(op), 0x05, 0xC0)
	}
	out := [][]byte{all, inRange}
	rng := rand.New(rand.NewSource(11))
	for range 6 {
		p := make([]byte, 2+200+rng.Intn(300))
		rng.Read(p)
		p[0], p[1] = 0x00, byte(0x10+rng.Intn(0x40))
		out = append(out, p)
	}
	return out
}

func runIn(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func realRoundTrip(t *testing.T, d source.Dialect, assemble func(dir string) []byte) {
	t.Helper()
	if os.Getenv("PAGEZERO_REAL_TOOLS") != "1" {
		t.Skip("set PAGEZERO_REAL_TOOLS=1 to run the round trips with the real assemblers")
	}
	for i, prg := range realPrograms() {
		l, err := Disassemble(prg, nil)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		src := l.ExportSource(ExportOpts{Dialect: d, Name: "p" + strconv.Itoa(i) + ".prg"})
		if err := os.WriteFile(filepath.Join(dir, "main.asm"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := assemble(dir); !bytes.Equal(got, prg) {
			t.Fatalf("program %d: assembled %d bytes, want %d (first difference at %d)\n%s", i, len(got), len(prg), firstDiff(got, prg), head(src))
		}
	}
}

func firstDiff(a, b []byte) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

func TestRealRoundTripACME(t *testing.T) {
	exe, err := exec.LookPath("acme")
	if err != nil {
		t.Skip("no acme")
	}
	realRoundTrip(t, source.ACME, func(dir string) []byte {
		runIn(t, dir, exe, "-f", "cbm", "-o", "out.prg", "main.asm")
		b, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
		return b
	})
}

func TestRealRoundTrip64tass(t *testing.T) {
	exe, err := exec.LookPath("64tass")
	if err != nil {
		t.Skip("no 64tass")
	}
	realRoundTrip(t, source.Tass64, func(dir string) []byte {
		runIn(t, dir, exe, "-a", "-o", "out.prg", "main.asm")
		b, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
		return b
	})
}

func TestRealRoundTripKickAss(t *testing.T) {
	jar := os.Getenv("PAGEZERO_KICKASS_JAR")
	java := os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
		t.Skip("set PAGEZERO_KICKASS_JAR and have a working java (or PAGEZERO_JAVA)")
	}
	realRoundTrip(t, source.KickAss, func(dir string) []byte {
		runIn(t, dir, java, "-jar", jar, "main.asm", "-o", "out.prg")
		b, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
		return b
	})
}

func TestRealRoundTripCA65(t *testing.T) {
	ca, err1 := exec.LookPath("ca65")
	ld, err2 := exec.LookPath("ld65")
	if err1 != nil || err2 != nil {
		t.Skip("no ca65 and ld65")
	}
	realRoundTrip(t, source.CA65, func(dir string) []byte {
		// The exported source says where it starts with .org; the linker
		// configuration puts the code there too and leaves the header to us.
		src, _ := os.ReadFile(filepath.Join(dir, "main.asm"))
		load := 0
		for i := 0; i+4 < len(src); i++ {
			if bytes.HasPrefix(src[i:], []byte(".org $")) {
				v, _ := strconv.ParseInt(string(src[i+6:i+10]), 16, 32)
				load = int(v)
				break
			}
		}
		cfg := "MEMORY { MAIN: file = %O, start = $" + strconv.FormatInt(int64(load), 16) + ", size = $10000; }\n" +
			"SEGMENTS { CODE: load = MAIN, type = rw; }\n"
		if err := os.WriteFile(filepath.Join(dir, "t.cfg"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		runIn(t, dir, ca, "-o", "main.o", "main.asm")
		runIn(t, dir, ld, "-C", "t.cfg", "-o", "out.bin", "main.o")
		bin, _ := os.ReadFile(filepath.Join(dir, "out.bin"))
		return append([]byte{byte(load), byte(load >> 8)}, bin...)
	})
}

func TestRealRoundTripDASM(t *testing.T) {
	exe := os.Getenv("PAGEZERO_DASM")
	if exe == "" {
		exe, _ = exec.LookPath("dasm")
	}
	if exe == "" {
		t.Skip("no dasm (set PAGEZERO_DASM)")
	}
	realRoundTrip(t, source.DASM, func(dir string) []byte {
		runIn(t, dir, exe, "main.asm", "-f1", "-oout.prg")
		b, _ := os.ReadFile(filepath.Join(dir, "out.prg"))
		return b
	})
}
