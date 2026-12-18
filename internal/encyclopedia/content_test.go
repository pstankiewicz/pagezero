package encyclopedia_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pagezero/internal/asmtest"
	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/encyclopedia"
	"pagezero/internal/gutter"
	"pagezero/internal/helpref"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/zpasm"
)

// minEntries is how many entries the first content batch has at least.
const minEntries = 26

func catalogue(t *testing.T) *encyclopedia.Catalogue {
	t.Helper()
	c := encyclopedia.Load()
	if errs := c.Errs(); len(errs) > 0 {
		t.Fatalf("entries that do not parse: %v", errs)
	}
	return c
}

// The embedded catalogue is valid: titles and sections in both languages,
// tags, cross links, related entries, code blocks and screenshots that name
// existing steps.
func TestCatalogueIsValid(t *testing.T) {
	c := catalogue(t)
	if n := len(c.All()); n < minEntries {
		t.Fatalf("%d entries, want at least %d", n, minEntries)
	}
	for _, err := range c.Validate() {
		t.Error(err)
	}
}

// extractStep writes a step as a project and loads it.
func extractStep(t *testing.T, e *encyclopedia.Entry, step string) *project.Project {
	t.Helper()
	dir := filepath.Join(t.TempDir(), e.ID+"-"+step)
	if err := e.Extract(step, dir); err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Every step builds with the built-in assembler, as Run builds it.
func TestEveryStepBuilds(t *testing.T) {
	c := catalogue(t)
	for _, e := range c.All() {
		for _, s := range e.Steps {
			t.Run(e.ID+"/"+s.ID, func(t *testing.T) {
				p := extractStep(t, e, s.ID)
				res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
					Settings: settings.Default(), Compilers: builtin.Compilers(),
				})
				if err != nil {
					t.Fatal(err)
				}
				if !res.OK {
					t.Fatalf("build failed: %+v", res.Diagnostics)
				}
				if st, err := os.Stat(res.Output); err != nil || st.Size() < 16 {
					t.Fatalf("output %q: %v", res.Output, err)
				}
			})
		}
	}
}

// The code blocks are written in ACME syntax: when ACME is installed every
// step assembles with it to the same bytes as with the built-in assembler.
func TestStepsMatchACME(t *testing.T) {
	acme, err := exec.LookPath("acme")
	if err != nil {
		t.Skip("acme is not on PATH")
	}
	c := catalogue(t)
	for _, e := range c.All() {
		for _, s := range e.Steps {
			t.Run(e.ID+"/"+s.ID, func(t *testing.T) {
				p := extractStep(t, e, s.ID)
				r := assemble(t, p)
				out := filepath.Join(t.TempDir(), "out.prg")
				// From the main file's folder: ACME 0.97 resolves !source
				// against the working directory, the built-in assembler
				// against the including file's folder.
				main := filepath.FromSlash(encyclopedia.MainFile)
				cmd := exec.Command(acme, "-f", "cbm", "-o", out, filepath.Base(main))
				cmd.Dir = filepath.Join(p.Root, filepath.Dir(main))
				if b, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("acme: %v\n%s", err, b)
				}
				got, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, r.PRG()) {
					t.Fatalf("ACME wrote %d bytes, the built-in assembler %d; they differ", len(got), len(r.PRG()))
				}
			})
		}
	}
}

// The fast loader's drive code is drive code for the debugger: the step's
// project marks src/drive.asm, and its labels have the drive's addresses
// with their lines in drive.asm. (internal/ide's real-VICE tests stop on
// such a line in the drive.)
func TestFastLoaderDriveCode(t *testing.T) {
	p := extractStep(t, catalogue(t).Get("fast-loader"), "02")
	if !p.IsDriveCode("src/drive.asm") || p.IsDriveCode("src/main.asm") {
		t.Fatalf("drive code %v", p.Debug.DriveCode)
	}
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
		Settings: settings.Default(), Compilers: builtin.Compilers(),
	})
	if err != nil || !res.OK {
		t.Fatalf("build: %v", err)
	}
	for _, l := range []string{"dstart", "read", "send"} {
		sym, ok := res.Debug.Lookup(l)
		if !ok || sym.Addr < 0x0500 || sym.Addr > 0x05ff {
			t.Fatalf("label %s at $%04X", l, sym.Addr)
		}
		if loc, ok := res.Debug.LineAt(uint16(sym.Addr)); !ok || loc.File != "src/drive.asm" {
			t.Fatalf("the line at %s: %+v", l, loc)
		}
	}
	d0, _ := res.Debug.Lookup("drvcode")
	d1, _ := res.Debug.Lookup("drvend")
	if n := d1.Addr - d0.Addr; n > 256 {
		t.Fatalf("the drive code is %d bytes, more than its page at $0500", n)
	}
}

// assemble assembles the main source of a step project the way the gutter
// does.
func assemble(t *testing.T, p *project.Project) *zpasm.Result {
	t.Helper()
	r := gutter.Assemble(gutter.Job{Project: p, Doc: encyclopedia.MainFile})
	if r == nil {
		t.Fatal("nothing assembled")
	}
	if !r.OK() {
		t.Fatalf("assembly failed: %+v", r.Diagnostics)
	}
	return r
}

// gutterSnapshot runs the gutter's own service on a step and returns its
// columns.
func gutterSnapshot(t *testing.T, p *project.Project) *gutter.Snapshot {
	t.Helper()
	svc := gutter.New(nil)
	defer svc.Close()
	svc.Start(gutter.Job{Project: p, Doc: encyclopedia.MainFile})
	deadline := time.Now().Add(20 * time.Second)
	for svc.Latest() == nil {
		if time.Now().After(deadline) {
			t.Fatal("the gutter published nothing")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return svc.Latest()
}

// Every @test of every step passes, and the numbers of every evolution
// table are what the code does: the cycles of the row's test, run on the
// 6502 core of the unit tests; the per-pass cycles of the "loop" region as
// the gutter adds them up; the bytes of the "routine" region.
func TestEvolutionMatchesTheCode(t *testing.T) {
	c := catalogue(t)
	for _, e := range c.All() {
		for _, s := range e.Steps {
			t.Run(e.ID+"/"+s.ID, func(t *testing.T) {
				src, _ := s.File(encyclopedia.MainFile)
				tests, perrs := asmtest.Parse(encyclopedia.MainFile, string(src))
				if len(perrs) > 0 {
					t.Fatalf("@test directives: %+v", perrs)
				}
				var rows []encyclopedia.EvoRow
				for _, r := range e.Evolution {
					// A row with only bps= is checked by the entry's
					// real-VICE test.
					if r.Step == s.ID && r.Test != "" {
						rows = append(rows, r)
					}
				}
				if len(tests) == 0 && len(rows) == 0 {
					return
				}
				p := extractStep(t, e, s.ID)
				r := assemble(t, p)
				results := asmtest.Run(context.Background(), asmtest.FromZPAsm(r), nil, tests)
				byName := map[string]asmtest.Result{}
				for _, res := range results {
					byName[res.Test.Name] = res
					if res.Status != asmtest.Pass {
						t.Errorf("@test %q: status %d %s %v, cycles %d, mismatches %+v", res.Test.Name, res.Status, res.Code, res.Args, res.Cycles, res.Mismatches)
					}
				}
				var snap *gutter.Snapshot
				for _, row := range rows {
					res, ok := byName[row.Test]
					if !ok {
						t.Errorf("evolution row: step %s has no @test %q", s.ID, row.Test)
						continue
					}
					if int(res.Cycles) != row.Cycles {
						t.Errorf("evolution row %q: cycles=%d, the code takes %d", row.Test, row.Cycles, res.Cycles)
						fixData(t, e.ID, s.ID, row.Test, "cycles", int(res.Cycles))
					}
					if row.Loop > 0 {
						if snap == nil {
							snap = gutterSnapshot(t, p)
						}
						first, last, _ := e.Region(s.ID, "loop")
						sum := 0
						for l := first; l <= last; l++ {
							sum += snap.Cell(encyclopedia.MainFile, l-1).Cycles
						}
						if sum != row.Loop {
							t.Errorf("evolution row %q: loop=%d, the gutter adds up %d", row.Test, row.Loop, sum)
							fixData(t, e.ID, s.ID, row.Test, "loop", sum)
						}
					}
					if row.Size > 0 {
						first, last, _ := e.Region(s.ID, "routine")
						n := 0
						for l := first; l <= last; l++ {
							for _, it := range r.ItemsAt(encyclopedia.MainFile, l) {
								n += len(it.Bytes)
							}
						}
						if n != row.Size {
							t.Errorf("evolution row %q: size=%d, the routine is %d bytes", row.Test, row.Size, n)
							fixData(t, e.ID, s.ID, row.Test, "size", n)
						}
					}
				}
			})
		}
	}
}

// The embedded data stays small: the binary has a size budget.
func TestEmbeddedSize(t *testing.T) {
	total, shots, text := 0, 0, 0
	err := filepath.WalkDir("data", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case strings.HasSuffix(p, ".z"):
			total += int(st.Size())
		case strings.HasSuffix(p, ".png"):
			total += int(st.Size())
			shots += int(st.Size())
		case strings.HasSuffix(p, ".txt") && !strings.Contains(p, "shots"):
			text += int(st.Size())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("encyclopedia: %d bytes of text, %d bytes embedded (%d of them screenshots)", text, total, shots)
	if total > 1<<20 {
		t.Errorf("the embedded encyclopedia takes %d bytes", total)
	}
}

// fixData, with PAGEZERO_ENC_FIX=1, writes a measured number into the source
// text of an entry (the evolution row and the cycles=N of the step's @test);
// run go run ./tools/zdata afterwards: the tests read the compressed copy.
// It is the way to update the tables after a change of the code; prose that
// quotes a number is checked by hand.
func fixData(t *testing.T, id, step, test, key string, v int) {
	if os.Getenv("PAGEZERO_ENC_FIX") != "1" {
		return
	}
	p := filepath.Join("data", id+".txt")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(fixText(string(b), step, test, key, v)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixText sets key=v in the evolution row of step and test and, for cycles,
// the cycles=N of that test in that step's source only: two steps may have
// tests of the same name.
func fixText(text, step, test, key string, v int) string {
	lines := strings.Split(text, "\n")
	cur := ""
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "=== steps/"); ok && len(rest) >= 2 {
			cur = rest[:2]
		}
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == "evo:" && f[1] == step && f[2] == "test="+test {
			found := false
			for j, kv := range f {
				if strings.HasPrefix(kv, key+"=") {
					f[j], found = key+"="+strconv.Itoa(v), true
				}
			}
			if !found {
				f = append(f, key+"="+strconv.Itoa(v))
			}
			lines[i] = strings.Join(f, " ")
		}
		if key == "cycles" && cur == step && strings.Contains(l, "@test \""+test+"\"") {
			if j := strings.Index(l, "cycles="); j >= 0 {
				k := j + len("cycles=")
				for k < len(l) && l[k] >= '0' && l[k] <= '9' {
					k++
				}
				lines[i] = l[:j] + "cycles=" + strconv.Itoa(v) + l[k:]
			}
		}
	}
	return strings.Join(lines, "\n")
}

// Two steps with a test of the same name: each fix touches only its own
// step's row and @test line.
func TestFixTextKeysByStepAndTest(t *testing.T) {
	in := `== evolution
evo: 01 test=note cycles=10
en: One
evo: 02 test=note cycles=10
en: Two

=== steps/01/src/main.asm
; @test "note" call play expect a=1 cycles=10
; @test "other" call play expect a=1 cycles=10

=== steps/02/src/main.asm
; @test "note" call play expect a=1 cycles=10
`
	out := fixText(in, "02", "note", "cycles", 385)
	out = fixText(out, "01", "note", "cycles", 77)
	out = fixText(out, "01", "note", "size", 40)
	want := `== evolution
evo: 01 test=note cycles=77 size=40
en: One
evo: 02 test=note cycles=385
en: Two

=== steps/01/src/main.asm
; @test "note" call play expect a=1 cycles=77
; @test "other" call play expect a=1 cycles=10

=== steps/02/src/main.asm
; @test "note" call play expect a=1 cycles=385
`
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
}

// Every source file of a step that is pasted whole sets its own start
// address, so Insert works in an empty file. The one exception is the fast
// loader's drive code, which main.asm includes and places itself.
func TestStepSourcesHaveStartAddress(t *testing.T) {
	for _, e := range catalogue(t).All() {
		for _, s := range e.Steps {
			for _, f := range s.Files {
				if !strings.HasSuffix(f.Path, ".asm") || f.Path == "src/drive.asm" {
					continue
				}
				if !helpref.HasOrigin(e.CodeOf(s.ID, f.Path)) {
					t.Errorf("%s/%s %s: no start address", e.ID, s.ID, f.Path)
				}
			}
		}
	}
}
