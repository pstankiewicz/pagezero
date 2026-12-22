package xmega65

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/m6502"
)

// The replacement onboarding utility disassembles to the commented
// program: Hyppo jumps to $080D, the file's byte 0 lands at $07FF.
func TestOnboardSkipCode(t *testing.T) {
	b := OnboardSkip()
	if b[0] != 0x01 || b[1] != 0x08 {
		t.Fatalf("load address %02x%02x", b[1], b[0])
	}
	// Xemu accepts $20 to $10000 bytes; the code must fit below $8000,
	// where Hyppo is mapped.
	if len(b) < 0x20 || 0x07FF+len(b) > 0x8000 {
		t.Fatalf("size %d", len(b))
	}
	code := b[0x080D-0x07FF:]
	var got []string
	for _, in := range m6502.DisassembleCPU(m6502.M45GS02, code, 0x080D, 100, nil, nil) {
		got = append(got, strings.ToUpper(in.Text))
	}
	want := []string{
		"SEI",
		"LDA #$0E", "STA $F8", "LDA #$6E", "STA $F9", "LDA #$FD", "STA $FA", "LDA #$0F", "STA $FB",
		"LDZ #$00", "LDA [$F8],Z", "ORA #$80", "STA [$F8],Z",
		"LDA #$80", "STA $F8", "LDA #$36", "STA $F9",
		"LDA #$57", "STA [$F8],Z", "LDA #$03", "STA [$F8],Z",
		"LDA [$F8],Z", "AND #$03", "BNE $083A",
		"JMP $8100",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("disassembly\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	b[0] = 0xFF
	if OnboardSkip()[0] != 0x01 {
		t.Fatal("OnboardSkip shares its bytes")
	}
}

func TestPrepareProfile(t *testing.T) {
	if err := PrepareProfile("rel/dir"); err == nil {
		t.Fatal("a relative folder was accepted")
	}
	dir := filepath.Join(t.TempDir(), "p")
	if err := PrepareProfile(dir); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "sd")); err != nil || !fi.IsDir() {
		t.Fatalf("sd: %v", err)
	}
	f := filepath.Join(dir, "onboard.prg")
	if got, err := os.ReadFile(f); err != nil || !bytes.Equal(got, onboardSkip) {
		t.Fatalf("onboard.prg %x %v", got, err)
	}
	// A changed file is rewritten; what Xemu keeps there stays.
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "i2c.bin")
	if err := os.WriteFile(keep, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrepareProfile(dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(f); !bytes.Equal(got, onboardSkip) {
		t.Fatal("onboard.prg not rewritten")
	}
	if got, _ := os.ReadFile(keep); string(got) != "k" {
		t.Fatal("i2c.bin touched")
	}
}

func TestArgsProfile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	a, err := Args(Config{PRG: "/x/a.prg", ROM: "/r.rom", Profile: dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-besure", "-fastboot", "-rom", "/r.rom", "-prg", "/x/a.prg",
		"-virtsd", "-sdimg", filepath.Join(dir, "sd"), "-extonboard", filepath.Join(dir, "onboard.prg")}
	if !slices.Equal(a, want) {
		t.Fatalf("%q", a)
	}
	if _, err := Args(Config{PRG: "/x/a.prg", ROM: "/r.rom", Profile: "p"}); err == nil {
		t.Fatal("a relative profile was accepted")
	}
	if a, _ := Args(Config{PRG: "/x/a.prg", ROM: "/r.rom"}); slices.Contains(a, "-virtsd") {
		t.Fatalf("no profile: %q", a)
	}
}

func TestDefaultProfile(t *testing.T) {
	d, err := DefaultProfile()
	if err != nil {
		t.Skip(err)
	}
	if !filepath.IsAbs(d) || filepath.Base(d) != ProfileDirName || filepath.Base(filepath.Dir(d)) != "pagezero" {
		t.Fatal(d)
	}
}

func TestArgsPRGWithComma(t *testing.T) {
	prg := filepath.Join(t.TempDir(), "Mój projekt, wersja 2", "gra żółć, v2.prg")
	a, err := Args(Config{PRG: prg, ROM: "/r.rom"})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(a, "-prg")
	if i < 0 || i+1 >= len(a) || a[i+1] != prg {
		t.Fatalf("path not passed unchanged as one argument: %q", a)
	}
	if !filepath.IsAbs(a[i+1]) || strings.HasPrefix(a[i+1], "-") {
		t.Fatalf("not an absolute path: %q", a[i+1])
	}
}
