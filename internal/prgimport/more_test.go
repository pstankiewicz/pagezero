package prgimport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
	"pagezero/internal/memdoc"
	"pagezero/internal/zpasm"
)

// stub is the BASIC line "10 SYS <code>" for a program that loads at load,
// as ACME source; the code follows at the address it names.
func stub(load int) (src string, code int) {
	code = load + 12 // link, number, SYS, four digits, 0, end marker
	b := []byte{byte(load + 10), byte((load + 10) >> 8), 10, 0, 0x9e}
	b = append(b, []byte(fmt.Sprint(code))...)
	b = append(b, 0, 0, 0)
	var sb strings.Builder
	fmt.Fprintf(&sb, "* = $%04x\n !byte", load)
	for i, x := range b {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, " $%02x", x)
	}
	sb.WriteByte('\n')
	return sb.String(), code
}

func asmCPU(t testing.TB, src string, cpu m6502.Variant) []byte {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: memSource{"main.asm": src}, CPU: cpu})
	if !r.OK() {
		t.Fatalf("assembling the test program: %v\n%s", r.Diagnostics, src)
	}
	return r.PRG()
}

func roundTrip(t *testing.T, prg []byte, o Options) *Report {
	t.Helper()
	var last *Report
	for _, asm := range tools(t) {
		o.Assembler = asm
		rep, dir := importInto(t, prg, o)
		if !rep.Verdict.Same {
			main, _ := os.ReadFile(filepath.Join(dir, "src", "main.asm"))
			t.Fatalf("%s: verdict %+v warnings %+v\n%s", asm, rep.Verdict, rep.Project.Warnings, main)
		}
		last = rep
	}
	return last
}

func TestRoundTripX16(t *testing.T) {
	s, code := stub(0x0801)
	src := s + fmt.Sprintf(` * = $%04x
start   lda #$00
        sta $9f20
        stz $9f21
        inc
        dec
        asl
        phx
        plx
        trb $20
        lda ($20)
        ldx #3
loop    dex
        bne loop
        bra done
        nop
done    jmp ($1234,x)
`, code)
	prg := asmCPU(t, src, m6502.CMOS65C02)
	rep := roundTrip(t, prg, Options{Name: "x16demo"})
	if rep.Project.Machine != machine.X16ID {
		t.Fatalf("machine %q", rep.Project.Machine)
	}
	main := string(fileOf(t, rep.Project, MainAsm))
	if !strings.Contains(main, "65c02") || !strings.Contains(main, "stz ") {
		t.Fatalf("source:\n%s", main)
	}
}

func TestMachineGuess(t *testing.T) {
	cases := []struct {
		load int
		body string
		want string
	}{
		{0x1c01, "lda #1\n sta $d020\n rts", machine.C128ID},
		{0x1001, "lda #1\n sta $ff19\n rts", machine.Plus4ID},
		{0x1001, "lda #1\n sta $900f\n rts", machine.VIC20ID},
		{0x1201, "lda #1\n sta $900f\n rts", machine.VIC20ID},
		{0x0801, "lda #1\n sta $d020\n rts", machine.C64.ID},
	}
	for _, c := range cases {
		s, code := stub(c.load)
		prg := asmPRG(t, s+fmt.Sprintf(" * = $%04x\n%s\n", code, c.body))
		p, err := Convert(prg, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Machine != c.want {
			t.Errorf("load $%04x: machine %q, want %q", c.load, p.Machine, c.want)
		}
	}
	// A user choice wins.
	s, code := stub(0x0801)
	prg := asmPRG(t, s+fmt.Sprintf(" * = $%04x\n rts\n", code))
	p, err := Convert(prg, Options{Machine: machine.X16ID})
	if err != nil || p.Machine != machine.X16ID || !strings.Contains(string(fileOf(t, p, "pagezero.toml")), `machine = "x16"`) {
		t.Fatalf("%v %+v", err, p)
	}
	if _, err := Convert(prg, Options{Machine: "amiga"}); !errors.Is(err, ErrMachine) {
		t.Fatalf("err %v", err)
	}
	if _, err := Convert(prg, Options{Assembler: "dasm"}); !errors.Is(err, ErrAssembler) {
		t.Fatalf("err %v", err)
	}
}

// TestNamedAddresses refers to every documented address of the C64 that has
// a usable name, in every assembler: no name may change a byte.
func TestNamedAddresses(t *testing.T) {
	set, ok := memdoc.For(machine.C64.ID)
	if !ok {
		t.Fatal("no memdoc for the C64")
	}
	var b strings.Builder
	s, code := stub(0x0801)
	b.WriteString(s)
	fmt.Fprintf(&b, " * = $%04x\n", code)
	seen := map[uint16]bool{}
	for _, e := range set.Entries() {
		if e.Name == "" || seen[e.Lo] {
			continue
		}
		seen[e.Lo] = true
		switch {
		case e.Lo < 0x100:
			fmt.Fprintf(&b, " lda $%02x\n", e.Lo)
		case e.Kind == "jmp" || e.Layer == memdoc.LayerKERNAL || e.Layer == memdoc.LayerBASIC:
			fmt.Fprintf(&b, " jsr $%04x\n", e.Lo)
		default:
			fmt.Fprintf(&b, " lda $%04x\n sta $%04x\n", e.Lo, e.Lo)
		}
	}
	b.WriteString(" rts\n")
	prg := asmPRG(t, b.String())
	rep := roundTrip(t, prg, Options{Name: "names"})
	if rep.Project.Stats.Equates < 50 {
		t.Fatalf("only %d names used", rep.Project.Stats.Equates)
	}
}

func TestOddPrograms(t *testing.T) {
	s, code := stub(0x0801)
	cases := map[string]string{
		// a branch into the middle of a three byte instruction
		"overlap": s + fmt.Sprintf(" * = $%04x\n bne mid\n lda $1234\nmid = *-2\n rts\n", code),
		// a branch and a jump out of the program, an indirect jump, data after RTS
		"outside": s + fmt.Sprintf(" * = $%04x\n jsr $c000\n jmp ($0314)\n rts\n !byte $ff,$ff,$12,$34\n", code),
		// undocumented opcodes are data
		"illegal": s + fmt.Sprintf(" * = $%04x\n lda #1\n !byte $02,$ab,$cd\n rts\n", code),
		// zero page reached through the absolute form
		"zpabs": s + fmt.Sprintf(" * = $%04x\n !byte $ad,$20,$00\n !byte $bd,$10,$00\n rts\n", code),
		// the last instruction is cut off by the end of the file
		"cutoff": s + fmt.Sprintf(" * = $%04x\n lda #1\n !byte $ad,$00\n", code),
		// the whole program is its own loop
		"selfjump": s + fmt.Sprintf(" * = $%04x\nl jmp l\n", code),
		// a SYS target that is not in the file
		"sysoutside": " * = $0801\n !byte $0c,$08,$0a,$00,$9e,$34,$39,$31,$35,$32,$00,$00,$00\n !byte $60\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			prg := asmPRG(t, src)
			rep := roundTrip(t, prg, Options{Name: name})
			ids := map[string]bool{}
			for _, w := range rep.Project.Warnings {
				ids[w.ID] = true
			}
			switch name {
			case "overlap":
				if !ids["overlap"] {
					t.Errorf("no overlap warning: %+v", rep.Project.Warnings)
				}
			case "outside":
				if !ids["unknown_jump"] {
					t.Errorf("no unknown_jump warning: %+v", rep.Project.Warnings)
				}
			case "illegal":
				if !ids["bad_opcode"] {
					t.Errorf("no bad_opcode warning: %+v", rep.Project.Warnings)
				}
			case "zpabs":
				if !ids["raw_code"] {
					t.Errorf("no raw_code warning: %+v", rep.Project.Warnings)
				}
			case "cutoff":
				if !ids["cut_off"] {
					t.Errorf("no cut_off warning: %+v", rep.Project.Warnings)
				}
			case "sysoutside":
				if !ids["entry_outside"] {
					t.Errorf("no entry_outside warning: %+v", rep.Project.Warnings)
				}
			}
		})
	}
}

func TestNotBasicAndTinyFiles(t *testing.T) {
	// Machine code at $c000: the entry is the load address.
	prg := asmPRG(t, "* = $c000\n jsr sub\n rts\nsub inx\n rts\n")
	rep := roundTrip(t, prg, Options{Name: "lib"})
	if !rep.Project.HasEntry || rep.Project.Entry != 0xc000 {
		t.Fatalf("entry %+v", rep.Project)
	}
	if _, err := Convert(nil, Options{}); !errors.Is(err, ErrTooShort) {
		t.Errorf("empty: %v", err)
	}
	if _, err := Convert([]byte{1}, Options{}); !errors.Is(err, ErrTooShort) {
		t.Errorf("one byte: %v", err)
	}
	if _, err := Convert([]byte{0, 8}, Options{}); !errors.Is(err, ErrNoData) {
		t.Errorf("no data: %v", err)
	}
	if _, err := Convert(make([]byte, MaxSizeForTest+1), Options{}); !errors.Is(err, ErrTooBig) {
		t.Errorf("big: %v", err)
	}
	// Anything at all must come out as a project and rebuild.
	junk := make([]byte, 600)
	for i := range junk {
		junk[i] = byte(i*7 + i/3)
	}
	junk[0], junk[1] = 0x00, 0xc0
	roundTrip(t, junk, Options{Name: "junk"})
	// A program that runs past $FFFF is cut and says so.
	wrapped := append([]byte{0xf0, 0xff}, make([]byte, 100)...)
	p, err := Convert(wrapped, Options{})
	if err != nil || len(p.Warnings) == 0 || p.Warnings[0].ID != "wrapped" || p.Size != 2+16 {
		t.Fatalf("%v %+v", err, p)
	}
}

// MaxSizeForTest is one more than a PRG file can be.
const MaxSizeForTest = 2 + 0x10000

func TestSimonsBasic(t *testing.T) {
	src := "10 hires 1,0\n20 print \"x\"\n"
	prg, _, _ := basic.Tokenize([]byte(src), basic.Options{Dialect: basic.Simons})
	if prg == nil {
		t.Fatal("no program")
	}
	rep := roundTrip(t, prg, Options{Name: "simons"})
	if rep.Project.Kind != KindBasic || rep.Project.Dialect != "simons" {
		t.Fatalf("%+v", rep.Project)
	}
	toml := string(fileOf(t, rep.Project, "pagezero.toml"))
	if !strings.Contains(toml, `dialect = "simons"`) {
		t.Fatalf("toml:\n%s", toml)
	}
}

func TestBasicOtherMachines(t *testing.T) {
	src := "10 print \"hi\"\n"
	for _, c := range []struct {
		load uint16
		want string
	}{{0x1c01, machine.C128ID}, {0x1201, machine.VIC20ID}} {
		prg, _, _ := basic.Tokenize([]byte(src), basic.Options{LoadAddress: c.load})
		p, err := Convert(prg, Options{})
		if err != nil || p.Machine != c.want || p.Kind != KindBasic {
			t.Fatalf("$%04x: %v %+v", c.load, err, p)
		}
	}
}

func TestWriteIsSafe(t *testing.T) {
	prg := asmPRG(t, codeSource)
	p, err := Convert(prg, Options{Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	// A folder with something in it is left alone.
	busy := filepath.Join(base, "busy")
	os.MkdirAll(busy, 0o755)
	os.WriteFile(filepath.Join(busy, "mine.txt"), []byte("x"), 0o644)
	if err := Write(p, busy); !errors.Is(err, ErrDirBusy) {
		t.Fatalf("err %v", err)
	}
	if ents, _ := os.ReadDir(busy); len(ents) != 1 {
		t.Fatalf("the folder changed: %v", ents)
	}
	// A file where the folder should go.
	file := filepath.Join(base, "file")
	os.WriteFile(file, []byte("x"), 0o644)
	if err := Write(p, file); !errors.Is(err, ErrDirBusy) {
		t.Fatalf("err %v", err)
	}
	// A symbolic link to a folder is not followed.
	if runtime.GOOS != "windows" {
		target := filepath.Join(base, "target")
		os.MkdirAll(target, 0o755)
		link := filepath.Join(base, "link")
		if err := os.Symlink(target, link); err == nil {
			if err := Write(p, link); !errors.Is(err, ErrDirBusy) {
				t.Fatalf("err %v", err)
			}
			if ents, _ := os.ReadDir(target); len(ents) != 0 {
				t.Fatalf("wrote through the link: %v", ents)
			}
		}
	}
	// A missing parent is an error, nothing is made.
	if err := Write(p, filepath.Join(base, "no", "such", "dir")); err == nil {
		t.Fatal("no error for a missing parent")
	}
	// A path that leaves the project stops the write and removes what was made.
	bad := *p
	bad.Files = append(append([]File{}, p.Files...), File{Path: "../evil.txt", Data: []byte("x")})
	dir := filepath.Join(base, "new")
	if err := Write(&bad, dir); err == nil {
		t.Fatal("a path outside the project was written")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the folder was left behind")
	}
	if _, err := os.Stat(filepath.Join(base, "evil.txt")); err == nil {
		t.Fatal("a file was written outside the folder")
	}
	for _, f := range []string{`..\evil.txt`, "/abs.txt", "C:/abs.txt", "src/../../x"} {
		bad.Files = []File{{Path: f, Data: []byte("x")}}
		if err := Write(&bad, filepath.Join(base, "n2")); err == nil {
			t.Errorf("%q was written", f)
		}
		os.RemoveAll(filepath.Join(base, "n2"))
	}
	// An empty folder is used as it is.
	empty := filepath.Join(base, "empty")
	os.MkdirAll(empty, 0o755)
	if err := Write(p, empty); err != nil {
		t.Fatal(err)
	}
}

func TestTargetDirAndNames(t *testing.T) {
	base := t.TempDir()
	if got := TargetDir(base, "game"); got != base {
		t.Errorf("empty folder: %q", got)
	}
	os.WriteFile(filepath.Join(base, "x"), []byte("x"), 0o644)
	if got := TargetDir(base, "game"); got != filepath.Join(base, "game") {
		t.Errorf("busy folder: %q", got)
	}
	os.MkdirAll(filepath.Join(base, "game"), 0o755)
	os.WriteFile(filepath.Join(base, "game", "x"), []byte("x"), 0o644)
	if got := TargetDir(base, "game"); got != filepath.Join(base, "game-2") {
		t.Errorf("taken subfolder: %q", got)
	}
	for in, want := range map[string]string{
		"game.prg":               "game",
		`C:\Users\me\Game 2.PRG`: "Game 2",
		"/home/me/a:b*c.prg":     "a_b_c",
		"con.prg":                "program",
		"..prg":                  "program",
		"":                       "program",
		"Zażółć.prg":             "Zażółć",
	} {
		if got := ProjectName(in); got != want {
			t.Errorf("ProjectName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Sources written with Windows line ends assemble to the same bytes.
func TestCRLFSource(t *testing.T) {
	prg := asmPRG(t, codeSource)
	p, err := Convert(prg, Options{Name: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{MainAsm, EquatesAsm} {
		if strings.Contains(string(fileOf(t, p, f)), "\r") {
			t.Errorf("%s has CR already", f)
		}
	}
	files := memSource{}
	for _, f := range p.Files {
		if strings.HasSuffix(f.Path, ".asm") {
			files[strings.TrimPrefix(f.Path, "src/")] = strings.ReplaceAll(string(f.Data), "\n", "\r\n")
		}
	}
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "main.asm", Files: files})
	if !r.OK() || string(r.PRG()) != string(prg) {
		t.Fatalf("CRLF source does not assemble to the original: %v", r.Diagnostics)
	}
}

// A file name with a line break must not start a new line of the source or
// of the README.
func TestSourceNameWithLineBreak(t *testing.T) {
	prg := asmPRG(t, codeSource)
	p, err := Convert(prg, Options{Name: "demo", Source: "a\r\nbogus_directive !!\n`x`\u2028y.prg"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Files {
		if f.Path != MainAsm && f.Path != "README.md" {
			continue
		}
		text := string(f.Data)
		if strings.Contains(text, "\nbogus_directive") || strings.Contains(text, "\r") || strings.Contains(text, "\u2028") {
			t.Errorf("%s has an injected line:\n%s", f.Path, text)
		}
		if !strings.Contains(text, "a__bogus_directive !!_") {
			t.Errorf("%s lacks the cleaned name:\n%s", f.Path, text)
		}
	}
	long, err := Convert(prg, Options{Name: "demo", Source: strings.Repeat("x", 500) + ".prg"})
	if err != nil {
		t.Fatal(err)
	}
	if main := string(fileOf(t, long, MainAsm)); len(main) > 0 && strings.Contains(main, strings.Repeat("x", 200)) {
		t.Error("long name not cut")
	}
}
