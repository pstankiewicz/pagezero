package ide

import (
	"context"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/animcap"
)

// captureSource cycles the border colour, so every frame differs.
const captureSource = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   nop
loop    inc $d020
        jmp loop
`

// TestRealRecordAnimation records two seconds of a running program at 50 fps
// through the real monitor and checks the GIF. It logs the real interval.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealRecordAnimation -v
func TestRealRecordAnimation(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	r := newRealDebug(t, map[string]string{"main.asm": captureSource},
		"[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n")
	r.ctl.ToggleBreakpoint("main.asm", 4)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.waitStop("the breakpoint", 0)
	d := r.ctl.Debug()
	if !d.CanGrabScreen() {
		t.Fatal("the session cannot grab the screen")
	}
	r.ctl.ToggleBreakpoint("main.asm", 4)
	d.Continue()
	waitCond(t, "the program to run", func() bool { return !d.Status().Stopped() })
	time.Sleep(500 * time.Millisecond)

	out := filepath.Join(t.TempDir(), "run.gif")
	res, err := animcap.Record(context.Background(), animcap.Options{Format: animcap.GIF, Out: out, FPS: 50, Duration: 2 * time.Second},
		d.GrabScreen, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d frames in %v: interval %v, %.1f fps, %d bytes, %dx%d", res.Frames, res.Elapsed, res.Interval, res.FPS(), res.Bytes, res.Width, res.Height)
	if res.End != animcap.EndDone || res.Frames < 10 || res.Frames > 110 {
		t.Fatalf("result %+v", res)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) < 5 || g.Config.Width < 300 {
		t.Errorf("%d frames in the file, %dx%d", len(g.Image), g.Config.Width, g.Config.Height)
	}
	// The program was still running after the recording.
	if d.Status().Stopped() {
		t.Error("the program stopped during the recording")
	}
}
