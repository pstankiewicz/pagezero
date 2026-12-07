package ide

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"pagezero/internal/settings"
)

var exomizerTestSrc = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   lda #$a5
        sta $c000
        lda #$5a
        sta $c001
loop    jmp loop
data
` + exomizerData()

// TestRealExomizerRunsInVICE packs a program with the real exomizer, runs the
// packed file in a real VICE and checks that it reaches the original code:
// the code stores two marker bytes in $C000 and $C001, which nothing in the
// packed file does by itself. It runs only when asked:
//
//	PAGEZERO_EXOMIZER=/abs/path/to/exomizer PAGEZERO_VICE_TESTS=1 \
//	  go test ./internal/ide/ -run RealExomizerRunsInVICE -v
//
// VICE starts with -sounddev dummy and its monitor listens on 127.0.0.1, as
// in every test that starts VICE.
func TestRealExomizerRunsInVICE(t *testing.T) {
	exe := os.Getenv("PAGEZERO_EXOMIZER")
	if exe == "" {
		t.Skip("set PAGEZERO_EXOMIZER to the exomizer program (and PAGEZERO_VICE_TESTS=1)")
	}
	for name, pack := range map[string]string{"start address": "pack_start = 2061\n", "sys line": ""} {
		t.Run(name, func(t *testing.T) {
			toml := "[[targets]]\nname = \"main\"\nassembler = \"zpasm-acme\"\nsources = [\"main.asm\"]\npack = \"exomizer\"\n" + pack
			r := newRealDebug(t, map[string]string{"main.asm": exomizerTestSrc}, toml, func(s *settings.Settings) { s.Tools.Exomizer = exe })
			if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true}); err != nil {
				t.Fatal(err)
			}
			st := waitRunning(t, r)
			res := st.Result
			if res == nil || !res.OK || res.PackTool != "exomizer" {
				t.Fatalf("build: %+v", res)
			}
			if res.PackedFrom == 0 || res.PackedTo >= res.PackedFrom {
				t.Fatalf("the program did not shrink: %d -> %d", res.PackedFrom, res.PackedTo)
			}
			if fi, err := os.Stat(res.Output); err != nil || int(fi.Size()) != res.PackedTo || res.Size != res.PackedTo {
				t.Fatalf("size shown (%d) does not match the file (%v, %v)", res.PackedTo, fi, err)
			}
			if res.LoadAddress != 0x0801 {
				t.Fatalf("the sfx program loads at $%04X, want $0801", res.LoadAddress)
			}
			// Reading the memory while VICE boots and injects the PRG keeps the
			// autostart from finishing, so give it time first.
			time.Sleep(8 * time.Second)
			// The decruncher has run and jumped to the original code.
			waitByte(t, r.ctl, 0xC000, 0xA5)
			waitByte(t, r.ctl, 0xC001, 0x5A)
			// The original data was restored behind the code.
			if b := readMem(t, 0x080d, 4); b[0] != 0xa9 || b[1] != 0xa5 {
				t.Fatalf("unpacked data: % x", b)
			}
			t.Logf("packed %d -> %d bytes", res.PackedFrom, res.PackedTo)
		})
	}
}

// waitRunning waits until VICE runs the program.
func waitRunning(t *testing.T, r *realDebug) Status {
	t.Helper()
	for i := 0; i < 6000; i++ {
		st := r.ctl.Status()
		switch {
		case st.Kind == KindError || st.Kind == KindCrashed || st.Kind == KindBuildFailed || st.Kind == KindNoVice:
			t.Fatalf("status %v: %v %+v", st.Kind, st.Err, st.Diagnostics)
		case st.Kind == KindRunning && !st.Busy && st.Result != nil:
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the program to run")
	return Status{}
}

// The program of the real test assembles without any external tool, so a
// mistake in it shows up in a normal run.
func TestExomizerTestProgramAssembles(t *testing.T) {
	r := newRig(t, map[string]string{"main.asm": exomizerTestSrc},
		"[[targets]]\nname = \"main\"\nassembler = \"zpasm-acme\"\nsources = [\"main.asm\"]\n")
	r.start(false)
	st := r.wait("build", idle)
	if st.Kind != KindBuilt || !st.Result.OK || st.Result.LoadAddress != 0x0801 || st.Result.Size < 700 {
		t.Fatalf("%+v %+v", st, st.Diagnostics)
	}
}

// exomizerData returns assembler lines with 900 bytes of varied but
// compressible data (a fixed pseudo-random pick from a few values). Exomizer
// fails on perfectly repetitive input, so a test program must not be.
func exomizerData() string {
	vals := []int{0, 0, 0, 1, 2, 3, 0x20, 0x41, 0x42, 0xa9}
	var b strings.Builder
	x := uint32(12345)
	for line := 0; line < 60; line++ {
		b.WriteString("        !byte ")
		for i := 0; i < 15; i++ {
			x = x*1664525 + 1013904223
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "%d", vals[int(x>>24)%len(vals)])
		}
		b.WriteByte('\n')
	}
	return b.String()
}
