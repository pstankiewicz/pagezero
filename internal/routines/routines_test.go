package routines

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/asmtest"
	"pagezero/internal/zpasm"
)

// minRoutines is how many routines the library has at least.
const minRoutines = 10

func all(t *testing.T) []Routine {
	t.Helper()
	if e := Errs(); len(e) > 0 {
		t.Fatalf("routines that do not load: %v", e)
	}
	rs := All()
	if len(rs) < minRoutines {
		t.Fatalf("%d routines, want at least %d", len(rs), minRoutines)
	}
	return rs
}

func zpDialect(d Dialect) zpasm.Dialect {
	if d == Tass64 {
		return zpasm.Tass64
	}
	return zpasm.ACME
}

// assemble builds the test file of r with the built-in assembler in the
// syntax of d (ACME or 64tass), the way a project holding lib/<id>.asm and
// lib/<id>_test.asm would.
func assemble(t *testing.T, r Routine, d Dialect, zp int) *zpasm.Result {
	t.Helper()
	files := zpasm.MapSource{
		FileName(r):     Source(r, d, zp),
		TestFileName(r): TestSource(r, d, zp),
	}
	res := zpasm.Assemble(zpasm.Options{Dialect: zpDialect(d), Entry: TestFileName(r), Files: files})
	if !res.OK() {
		t.Fatalf("%s %s zp=%s: %+v\n%s", r.ID, d, ZPText(zp), res.Diagnostics, files[TestFileName(r)])
	}
	return res
}

func runTests(t *testing.T, r Routine, d Dialect, zp int) (map[string]asmtest.Result, *zpasm.Result) {
	t.Helper()
	res := assemble(t, r, d, zp)
	tests, perrs := asmtest.Parse(TestFileName(r), TestSource(r, d, zp))
	if len(perrs) > 0 {
		t.Fatalf("@test lines: %+v", perrs)
	}
	if len(tests) == 0 {
		t.Fatalf("%s has no test", r.ID)
	}
	out := map[string]asmtest.Result{}
	for _, rr := range asmtest.Run(context.Background(), asmtest.FromZPAsm(res), nil, tests) {
		out[rr.Test.Name] = rr
		if rr.Status != asmtest.Pass {
			t.Errorf("%s %s zp=%s: test %q: status %d %s %v cycles %d mismatches %+v",
				r.ID, d, ZPText(zp), rr.Test.Name, rr.Status, rr.Code, rr.Args, rr.Cycles, rr.Mismatches)
			for _, m := range rr.Mismatches {
				if m.What == "cycles" {
					fixCycles(t, r.ID, rr.Test.Name, int(rr.Cycles))
				}
			}
		}
	}
	return out, res
}

func TestEmbeddedDataIsValid(t *testing.T) {
	seen := map[string]bool{}
	order := map[int]bool{}
	for _, r := range all(t) {
		if seen[r.ID] || order[r.Order] {
			t.Errorf("%s: id or order used twice", r.ID)
		}
		seen[r.ID], order[r.Order] = true, true
		if len(r.Tags) == 0 {
			t.Errorf("%s has no tags", r.ID)
		}
		for _, f := range r.Funcs {
			if f.InEN == "" || f.InPL == "" || f.OutEN == "" || f.OutPL == "" || f.Clobbers == "" || len(f.Cycles) == 0 && !f.Template {
				t.Errorf("%s %s: incomplete entry %+v", r.ID, f.Label, f)
			}
		}
		if strings.Contains(r.Code, "\t") || strings.Contains(r.Code, "\r") {
			t.Errorf("%s: tabs or CR in the code", r.ID)
		}
	}
}

// Every routine assembles in the built-in assembler's ACME and 64tass modes,
// both give the same bytes, and every unit test passes at the default zero
// page and at other places.
func TestEveryRoutineAssemblesAndPasses(t *testing.T) {
	for _, r := range all(t) {
		t.Run(r.ID, func(t *testing.T) {
			bases := []int{r.ZPDefault}
			if r.ZPSize > 0 {
				bases = append(bases, 0x02, 0x40, 0x100-r.ZPSize)
			}
			for _, zp := range bases {
				_, a := runTests(t, r, ACME, zp)
				_, b := runTests(t, r, Tass64, zp)
				if !bytes.Equal(a.PRG(), b.PRG()) {
					t.Errorf("zp=%s: ACME and 64tass modes give different bytes", ZPText(zp))
				}
			}
		})
	}
}

// The cycle numbers of the help are what the unit tests measure, and every
// entry point of the help exists in the code.
func TestHelpCyclesMatchTheCore(t *testing.T) {
	for _, r := range all(t) {
		t.Run(r.ID, func(t *testing.T) {
			got, res := runTests(t, r, Tass64, r.ZPDefault)
			labels := map[string]bool{}
			for _, l := range res.Labels {
				labels[l.Name] = true
			}
			for _, f := range r.Funcs {
				if !labels[f.Label] {
					t.Errorf("%s: no label in the code", f.Label)
				}
				for _, c := range f.Cycles {
					rr, ok := got[c.Test]
					switch {
					case !ok:
						t.Errorf("%s: help names the test %q, which does not exist", f.Label, c.Test)
					case int(rr.Cycles) != c.N:
						t.Errorf("%s: help says %d cycles for %q, the core counts %d", f.Label, c.N, c.Test, rr.Cycles)
						fixCycles(t, r.ID, c.Test, int(rr.Cycles))
					}
					if c.LabelEN == "" || c.LabelPL == "" {
						t.Errorf("%s: a cycles row without text", f.Label)
					}
				}
			}
		})
	}
}

// The tests of every routine also say the cycles themselves for the rows of
// the help, so the user sees the same number with Run 6502 Tests.
func TestTestLinesCarryTheCycles(t *testing.T) {
	for _, r := range all(t) {
		tests, _ := asmtest.Parse("x.asm", TestSource(r, ACME, r.ZPDefault))
		byName := map[string]asmtest.Test{}
		for _, tt := range tests {
			byName[tt.Name] = tt
		}
		for _, f := range r.Funcs {
			for _, c := range f.Cycles {
				tt := byName[c.Test]
				ok := false
				for _, it := range tt.Expect {
					ok = ok || it.Kind == asmtest.KindCycles && it.Cmp == asmtest.CmpEq && int(it.Cycles) == c.N
				}
				if !ok {
					t.Errorf("%s: the @test %q lacks cycles=%d", r.ID, c.Test, c.N)
				}
			}
		}
	}
}

func TestZeroPageRelocation(t *testing.T) {
	for _, r := range all(t) {
		if r.ZPSize == 0 {
			if strings.Contains(r.Code, ZPPlaceholder) {
				t.Errorf("%s: a placeholder without zero page", r.ID)
			}
			continue
		}
		a, b := Source(r, ACME, 0x20), Source(r, ACME, 0x80)
		if a == b || !strings.Contains(a, "$20") || !strings.Contains(b, "$80") || strings.Contains(a, ZPPlaceholder) {
			t.Errorf("%s: the base does not move the code", r.ID)
		}
		if !strings.Contains(a, ZPRange(0x20, r.ZPSize)) {
			t.Errorf("%s: the header does not name the range", r.ID)
		}
		if ValidZP(r, 1) == nil || ValidZP(r, 0x100-r.ZPSize+1) == nil || ValidZP(r, 0x100-r.ZPSize) != nil || ValidZP(r, 2) != nil {
			t.Errorf("%s: ValidZP", r.ID)
		}
	}
}

func TestConvert(t *testing.T) {
	src := "N = $fb ; the zero page\nlbl\n        lda #1 ; one\nx2 .byte 1,2\n        .fill 3,0\n* = $c000\n"
	acme := Convert(ACME, src)
	for _, w := range []string{"N = $fb ; the zero page", "x2 !byte 1,2", "        !fill 3,0", "* = $c000"} {
		if !strings.Contains(acme, w) {
			t.Errorf("ACME lacks %q:\n%s", w, acme)
		}
	}
	kick := Convert(KickAss, src)
	for _, w := range []string{".label N = $fb // the zero page", "lbl:\n", "        lda #1 // one", "x2: .byte 1,2", "        .fill 3,0"} {
		if !strings.Contains(kick, w) {
			t.Errorf("Kick lacks %q:\n%s", w, kick)
		}
	}
	if Convert(Tass64, src) != src {
		t.Error("64tass text changed")
	}
	if strings.Contains(kick, ";") {
		t.Errorf("a semicolon is left in the Kick text:\n%s", kick)
	}
}

func TestKickTextShape(t *testing.T) {
	for _, r := range all(t) {
		src := Source(r, KickAss, r.ZPDefault) + TestSource(r, KickAss, r.ZPDefault)
		if strings.Contains(src, ";") || strings.Contains(src, "!byte") || strings.Contains(src, "!source") {
			t.Errorf("%s: ACME syntax in the Kick text", r.ID)
		}
		if !strings.Contains(src, "// @test") || !strings.Contains(src, `#import "`+r.ID+`.asm"`) {
			t.Errorf("%s: the Kick test file lacks its directives or import", r.ID)
		}
		acme := Source(r, ACME, r.ZPDefault) + TestSource(r, ACME, r.ZPDefault)
		if strings.Contains(acme, ".byte") || strings.Contains(acme, ".fill") || strings.Contains(acme, ".word") {
			t.Errorf("%s: 64tass directives in the ACME text", r.ID)
		}
	}
}

// With the real ACME and 64tass installed, the files assemble to the same
// bytes as with the built-in assembler.
func TestRealAssemblers(t *testing.T) {
	acme, errA := exec.LookPath("acme")
	tass, errT := exec.LookPath("64tass")
	if errA != nil && errT != nil {
		t.Skip("neither acme nor 64tass is on PATH")
	}
	for _, r := range all(t) {
		for _, c := range []struct {
			d    Dialect
			exe  string
			err  error
			args func(out, in string) []string
		}{
			{ACME, acme, errA, func(out, in string) []string { return []string{"-f", "cbm", "-o", out, in} }},
			{Tass64, tass, errT, func(out, in string) []string { return []string{"-C", "-a", "--cbm-prg", "-o", out, in} }},
		} {
			if c.err != nil {
				continue
			}
			t.Run(r.ID+"/"+string(c.d), func(t *testing.T) {
				dir := t.TempDir()
				write(t, filepath.Join(dir, "lib"), filepath.Base(FileName(r)), Source(r, c.d, r.ZPDefault))
				write(t, filepath.Join(dir, "lib"), filepath.Base(TestFileName(r)), TestSource(r, c.d, r.ZPDefault))
				out := filepath.Join(dir, "out.prg")
				cmd := exec.Command(c.exe, c.args(out, filepath.Base(TestFileName(r)))...)
				cmd.Dir = filepath.Join(dir, "lib")
				if b, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", c.d, err, b)
				}
				got, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				want := assemble(t, r, c.d, r.ZPDefault).PRG()
				if !bytes.Equal(got, want) {
					t.Fatalf("the real %s wrote %d bytes, the built-in assembler %d; they differ", c.d, len(got), len(want))
				}
			})
		}
	}
}

// KickAssembler needs Java and its jar: PAGEZERO_KICKASS_JAR names the jar.
// The Kick text must give the same bytes as the ACME text.
func TestRealKickAssembler(t *testing.T) {
	jar := os.Getenv("PAGEZERO_KICKASS_JAR")
	java := os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
		t.Skip("set PAGEZERO_KICKASS_JAR and have a working java (or PAGEZERO_JAVA)")
	}
	for _, r := range all(t) {
		t.Run(r.ID, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, filepath.Base(FileName(r)), Source(r, KickAss, r.ZPDefault))
			write(t, dir, filepath.Base(TestFileName(r)), TestSource(r, KickAss, r.ZPDefault))
			cmd := exec.Command(java, "-jar", jar, filepath.Base(TestFileName(r)), "-o", "out.prg")
			cmd.Dir = dir
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("kickass: %v\n%s", err, b)
			}
			got, err := os.ReadFile(filepath.Join(dir, "out.prg"))
			if err != nil {
				t.Fatal(err)
			}
			if want := assemble(t, r, ACME, r.ZPDefault).PRG(); !bytes.Equal(got, want) {
				t.Fatalf("KickAssembler wrote %d bytes, ACME %d; they differ", len(got), len(want))
			}
		})
	}
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The embedded data is small text: the binary has a size budget.
func TestEmbeddedSize(t *testing.T) {
	total := 0
	ents, _ := dataFS.ReadDir("data")
	for _, e := range ents {
		b, _ := dataFS.ReadFile("data/" + e.Name())
		total += len(b)
	}
	if total > 40<<10 {
		t.Errorf("the routines take %d bytes deflated, over 40 KB", total)
	}
}

func TestParseRejects(t *testing.T) {
	for _, bad := range []string{
		"id: x\n", // nothing else
		"id: a/b\ntitle.en: t\n",
		"bogus: 1\n",
		"id: x\n== nope\n",
		"id: x\n== routine y\ncycles: 1|2\n",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	for s, want := range map[string]int{"$fb": 251, "0xFB": 251, "%101": 5, "42": 42} {
		if n, ok := ParseNumber(s); !ok || n != want {
			t.Errorf("ParseNumber(%q) = %d %v", s, n, ok)
		}
	}
	for _, s := range []string{"", "$", "$12345", "zz", "-1", "70000"} {
		if _, ok := ParseNumber(s); ok {
			t.Errorf("ParseNumber(%q) accepted", s)
		}
	}
}

func TestDialectFor(t *testing.T) {
	for in, want := range map[string]Dialect{"": ACME, "auto": ACME, "acme": ACME, "zpasm": ACME, "64tass": Tass64, "zpasm-64tass": Tass64, "kickass": KickAss} {
		if d, ok := DialectFor(in); !ok || d != want {
			t.Errorf("DialectFor(%q) = %q %v", in, d, ok)
		}
	}
	if _, ok := DialectFor("ca65"); ok {
		t.Error("ca65 has no routines")
	}
}

// fixCycles writes a measured number into the data file when
// PAGEZERO_ROUTINES_FIX=1: the "cycles:" row and the cycles=N of the @test
// line of that test. Run go run ./tools/zdata afterwards.
func fixCycles(t *testing.T, id, test string, n int) {
	if os.Getenv("PAGEZERO_ROUTINES_FIX") != "1" {
		return
	}
	path := filepath.Join("data", id+".txt")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	for i, ln := range lines {
		switch {
		case strings.HasPrefix(ln, "cycles: ") && strings.Contains(ln, "| "+test+" |"):
			lines[i] = "cycles: " + strconv.Itoa(n) + ln[strings.Index(ln, " |"):]
		case strings.HasPrefix(ln, "; @test \""+test+"\" ") && strings.Contains(ln, " cycles="):
			j := strings.LastIndex(ln, " cycles=")
			lines[i] = ln[:j] + " cycles=" + strconv.Itoa(n)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}
