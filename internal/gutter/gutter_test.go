package gutter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/asmshare"
	"pagezero/internal/project"
	"pagezero/internal/zpasm"
)

// newProject writes files (slash names) and a pagezero.toml with one target
// into a temporary folder and loads it.
func newProject(t *testing.T, assembler string, sources []string, files map[string]string) *project.Project {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var q []string
	for _, s := range sources {
		q = append(q, fmt.Sprintf("%q", s))
	}
	toml := fmt.Sprintf("name = \"t\"\nmachine = \"c64\"\n[[targets]]\nname = \"main\"\nassembler = %q\nsources = [%s]\n", assembler, strings.Join(q, ","))
	p, err := project.Parse([]byte(toml), root)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func wait(t *testing.T, s *Service, gen uint64) *Snapshot {
	t.Helper()
	for range 400 {
		if sn := s.Latest(); sn != nil && sn.Gen >= gen {
			return sn
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no snapshot")
	return nil
}

const mainSrc = `* = $0801
start:
        lda #$00        ; 2 cycles, 2 bytes
        lda $1000,x     ; 4+ cycles, 3 bytes
        sta $d020
        bne start
        !byte 1,2,3
        frob 1
        nop
`

func TestCells(t *testing.T) {
	p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": mainSrc})
	snap, _ := run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	if snap == nil {
		t.Fatal("no snapshot")
	}
	want := map[int]Cell{
		2: {OK: true, Addr: 0x801, Bytes: 2, Cycles: 2},
		3: {OK: true, Addr: 0x803, Bytes: 3, Cycles: 4, Plus: true},
		4: {OK: true, Addr: 0x806, Bytes: 3, Cycles: 4},
		5: {OK: true, Addr: 0x809, Bytes: 2, Cycles: 2, Plus: true},
		6: {OK: true, Addr: 0x80b, Bytes: 3},
	}
	for line, w := range want {
		if got := snap.Cell("main.asm", line); got != w {
			t.Errorf("line %d: got %+v, want %+v", line+1, got, w)
		}
	}
	if snap.Cell("main.asm", 7) != (Cell{}) {
		t.Errorf("line with an error shows %+v", snap.Cell("main.asm", 7))
	}
	if snap.Errors == 0 {
		t.Error("no error counted")
	}
	if snap.Cell("main.asm", 0) != (Cell{}) || snap.Cell("main.asm", 1) != (Cell{}) || snap.Cell("main.asm", 999) != (Cell{}) || snap.Cell("other.asm", 3) != (Cell{}) {
		t.Error("lines without code show something")
	}
}

func TestUnsavedBufferWins(t *testing.T) {
	p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": "* = $c000\n lda #1\n"})
	snap, _ := run(&Job{Project: p, Doc: "main.asm", Buffers: map[string]string{"main.asm": "* = $c000\n nop\n lda #1\n"}}, 1, "")
	if c := snap.Cell("main.asm", 2); c.Addr != 0xc001 || c.Cycles != 2 {
		t.Fatalf("unsaved text not used: %+v", c)
	}
}

func TestIncludeUsesEntryAndUnsavedInclude(t *testing.T) {
	files := map[string]string{
		"main.asm":     "!source \"lib/util.asm\"\n* = $c000\n jsr util\n",
		"lib/util.asm": "* = $0900\nutil:\n rts\n",
	}
	p := newProject(t, "auto", []string{"main.asm"}, files)
	job := &Job{Project: p, Doc: "lib/util.asm", Buffers: map[string]string{"lib/util.asm": "* = $0900\nutil:\n nop\n rts\n"}}
	snap, entry := run(job, 1, "")
	if entry != "main.asm" {
		t.Fatalf("entry %q", entry)
	}
	if c := snap.Cell("lib/util.asm", 3); !c.OK || c.Addr != 0x901 || c.Cycles != 6 {
		t.Fatalf("include line: %+v", c)
	}
	if c := snap.Cell("main.asm", 2); !c.OK || c.Addr != 0xc000 || c.Cycles != 6 {
		t.Fatalf("entry line: %+v", c)
	}
	// With the remembered owner it is the first candidate.
	if cs := Candidates(p, "lib/util.asm", "main.asm"); cs[0].Entry != "main.asm" || cs[len(cs)-1].Entry != "lib/util.asm" {
		t.Fatalf("candidates %+v", cs)
	}
}

func TestDialectFromProject(t *testing.T) {
	// Nothing in the source says 64tass; the project does.
	src := "* = $c000\nlab\n lda #<lab\n .byte 1,2\n"
	p := newProject(t, "64tass", []string{"main.asm"}, map[string]string{"main.asm": src})
	snap, _ := run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	if snap.Errors != 0 || snap.Cell("main.asm", 3).Bytes != 2 {
		t.Fatalf("64tass dialect not used: errors %d, %+v", snap.Errors, snap.Cell("main.asm", 3))
	}
	p = newProject(t, "acme", []string{"main.asm"}, map[string]string{"main.asm": "* = $c000\n !byte 1,2\n"})
	snap, _ = run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	if snap.Errors != 0 || snap.Cell("main.asm", 1).Bytes != 2 {
		t.Fatalf("acme dialect not used: %d", snap.Errors)
	}
}

func TestOtherAssemblersAreNotZpasm(t *testing.T) {
	for _, a := range []string{"kickass", "ca65", "dasm"} {
		p := newProject(t, a, []string{"main.asm"}, map[string]string{"main.asm": "nop\n"})
		cs := Candidates(p, "main.asm", "")
		// The only candidate is the file itself, found as a last resort; a
		// target of that assembler is never an entry.
		if len(cs) != 1 {
			t.Errorf("%s: %+v", a, cs)
		}
	}
	if cs := Candidates(nil, "main.asm", ""); cs != nil {
		t.Errorf("no project: %+v", cs)
	}
}

func TestMacroCallShowsTotal(t *testing.T) {
	src := "* = $c000\n!macro two {\n lda #1\n lda #2\n}\n+two\n"
	p := newProject(t, "acme", []string{"main.asm"}, map[string]string{"main.asm": src})
	snap, _ := run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	if c := snap.Cell("main.asm", 5); !c.OK || c.Bytes != 4 || c.Cycles != 4 {
		t.Fatalf("macro call: %+v", c)
	}
	if c := snap.Cell("main.asm", 2); c.Bytes != 2 || c.Cycles != 2 {
		t.Fatalf("macro body: %+v", c)
	}
}

func TestServiceDebounceAndStale(t *testing.T) {
	p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": "* = $c000\n nop\n"})
	woke := make(chan struct{}, 16)
	s := New(func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	// The quiet time is long against the pauses of the test: a scheduler
	// that stalls the test for tens of milliseconds must not let it pass.
	const quiet = 400 * time.Millisecond
	s.SetDebounce(quiet)
	defer s.Close()

	// Nothing ticks without a Touch.
	time.Sleep(80 * time.Millisecond)
	if s.Due() {
		t.Fatal("due without a touch")
	}
	// A burst of touches gives one Due, after the quiet time.
	var last time.Time
	for range 5 {
		s.Touch()
		last = time.Now()
		time.Sleep(10 * time.Millisecond)
	}
	if time.Since(last) < quiet/2 && s.Due() {
		t.Fatal("due before the quiet time")
	}
	<-woke
	if time.Since(last) < quiet {
		t.Fatalf("debounce too short: %v since the last touch", time.Since(last))
	}
	if !s.Due() || s.Due() {
		t.Fatal("Due must be true once")
	}

	s.Start(Job{Project: p, Doc: "main.asm"})
	sn := wait(t, s, 0)
	if c := sn.Cell("main.asm", 1); c.Addr != 0xc000 {
		t.Fatalf("%+v", c)
	}
	// Jobs started in a burst: the last one wins, older ones never replace it.
	for i := range 20 {
		s.Touch()
		s.Start(Job{Project: p, Doc: "main.asm", Buffers: map[string]string{"main.asm": fmt.Sprintf("* = $%04x\n nop\n", 0xc000+i)}})
	}
	want := 0xc000 + 19
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sn := s.Latest(); sn.Cell("main.asm", 1).Addr == want {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if got := s.Latest().Cell("main.asm", 1).Addr; got != want {
		t.Fatalf("latest is %x, want %x", got, want)
	}
	s.Clear()
	if s.Latest() != nil {
		t.Fatal("Clear kept the snapshot")
	}
}

// bigSource makes an assembler source of about n lines.
func bigSource(n int) string {
	var b strings.Builder
	b.WriteString("* = $0801\n")
	for i := 0; i < n; i++ {
		switch i % 4 {
		case 0:
			fmt.Fprintf(&b, "l%d:\n", i)
		case 1:
			b.WriteString(" lda $1000,x\n")
		case 2:
			b.WriteString(" sta $d020 ; c\n")
		default:
			b.WriteString(" !byte 1,2,3\n")
		}
	}
	return b.String()
}

func best(f func()) time.Duration {
	d := time.Hour
	for range 3 {
		t0 := time.Now()
		f()
		d = min(d, time.Since(t0))
	}
	return d
}

// TestWorkIsLinear checks that the gutter work (assembly plus snapshot)
// grows in proportion to the size of the source.
func TestWorkIsLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	small, large := 4000, 16000
	times := make([]time.Duration, 2)
	for i, n := range []int{small, large} {
		p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": bigSource(n)})
		times[i] = best(func() {
			if snap, _ := run(&Job{Project: p, Doc: "main.asm"}, 1, ""); snap == nil || snap.Cell("main.asm", 2).Cycles != 4 {
				t.Fatal("bad snapshot")
			}
		})
	}
	ratio := float64(times[1]) / float64(times[0])
	t.Logf("%d lines %v, %d lines %v, ratio %.1f (4 is linear)", small, times[0], large, times[1], ratio)
	if limit := 12.0; ratio > limit {
		t.Fatalf("not linear: 4x the lines took %.1fx the time", ratio)
	}
}

func BenchmarkSnapshot(b *testing.B) {
	root := b.TempDir()
	os.WriteFile(filepath.Join(root, "main.asm"), []byte(bigSource(20000)), 0o644)
	p, err := project.Parse([]byte("name = \"t\"\nmachine = \"c64\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n"), root)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	}
}

func TestTooMuchSourceShowsNothing(t *testing.T) {
	p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": "* = $c000\n nop\n"})
	big := bigSource(30000) // well over MaxSourceBytes
	if len(big) <= MaxSourceBytes {
		t.Fatalf("test source is only %d bytes", len(big))
	}
	snap, _ := run(&Job{Project: p, Doc: "main.asm", Buffers: map[string]string{"main.asm": big}}, 7, "")
	if snap == nil || !snap.TooBig || snap.Gen != 7 || snap.Cell("main.asm", 2) != (Cell{}) {
		t.Fatalf("snapshot %+v", snap)
	}
}

// A shared assembly of an older text of the include is not used; one of the
// same sources is, and gives the same cells as an assembly of its own.
func TestSharedAssembly(t *testing.T) {
	files := map[string]string{
		"main.asm":     "!source \"lib/util.asm\"\n* = $c000\n jsr util\n",
		"lib/util.asm": "* = $0900\nutil:\n rts\n",
	}
	p := newProject(t, "auto", []string{"main.asm"}, files)
	job := &Job{Project: p, Doc: "lib/util.asm", Buffers: map[string]string{"lib/util.asm": "* = $0900\nutil:\n nop\n rts\n"}}
	alone, _ := run(job, 1, "")

	sh := asmshare.New()
	sh.SetKeep(true) // the 6502 panel is on too
	// Another caller assembled the saved include, the version before the
	// unsaved one.
	stale := zpasm.MapSource{"main.asm": files["main.asm"], "lib/util.asm": files["lib/util.asm"]}
	if _, _, err := sh.Assemble(context.Background(), zpasm.Options{Entry: "main.asm", Files: stale}, MaxSourceBytes); err != nil {
		t.Fatal(err)
	}
	snap, entry := runShared(sh, job, 1, "")
	if entry != "main.asm" || sh.Reused() != 0 {
		t.Fatalf("entry %q, reused %d", entry, sh.Reused())
	}
	if c := snap.Cell("lib/util.asm", 3); !c.OK || c.Addr != 0x901 {
		t.Fatalf("the stale assembly was used: %+v", c)
	}
	again, _ := runShared(sh, job, 2, "main.asm")
	if sh.Reused() != 1 {
		t.Fatalf("reused %d, want 1", sh.Reused())
	}
	for _, f := range []string{"main.asm", "lib/util.asm"} {
		for line := range 5 {
			if a, b, c := alone.Cell(f, line), snap.Cell(f, line), again.Cell(f, line); a != b || a != c {
				t.Fatalf("%s:%d: alone %+v, shared %+v and %+v", f, line, a, b, c)
			}
		}
	}
}
