package ui

import (
	"context"
	"image"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// A C64 project with drive code: src/drive.asm is assembled at the drive's
// $0500 with !pseudopc and named in [debug] drive_code.
const (
	uiDriveToml = "[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n\n[debug]\ndrive_code = [\"src/drive.asm\"]\n"
	uiDriveMain = "        * = $0801\nstart   lda #1\n        sta $d020\n        jsr wait\n        rts\nwait    nop\n        rts\ndrvcode\n!pseudopc $0500 {\n!source \"drive.asm\"\n}\n"
	uiDriveSrc  = "dloop   inx\n        inc $0300\n        jmp dloop\n"
)

var _ ide.DriveSession = (*idetest.Drive)(nil)

// driveRig is the drive project in the window with a fake session that can
// debug drive 8, in the language lang.
type driveRig struct {
	*debugRig
	drive *idetest.Drive
}

func newDriveRig(t *testing.T, lang string) *driveRig {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": uiDriveToml,
		"src/main.asm":  uiDriveMain,
		"src/drive.asm": uiDriveSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.NewDrive()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1280, 800)}
	h.s = newState(Options{Tr: tr, Path: filepath.Join(root, "src", "main.asm"), Deps: deps}, func() {})
	h.frame()
	h.frame()
	h.waitLoaded()
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return &driveRig{debugRig: &debugRig{harness: h, fake: fake.Session}, drive: fake}
}

// stopComputer stops the computer on a line of src/main.asm.
func (r *driveRig) stopComputer(line int) {
	r.t.Helper()
	gen := r.s.dbgStatus.Gen
	r.drive.StopAt(0x0801+uint16(line), debugger.ReasonBreakpoint, "src/main.asm", line)
	r.waitStopped(gen)
}

// stopDrive stops drive 8 on a line of src/drive.asm while the computer is
// on hostLine of src/main.asm.
func (r *driveRig) stopDrive(line, hostLine int) {
	r.t.Helper()
	gen := r.s.dbgStatus.Gen
	r.drive.StopInDrive(8, debugger.ReasonBreakpoint, debugger.Registers{PC: 0x0500 + uint16(line), A: 0x12, X: 3, SP: 0x45},
		"src/drive.asm", line, 0x0801+uint16(hostLine), "src/main.asm", hostLine)
	r.waitStopped(gen)
}

// waitStopped waits for the stop that follows gen, the status generation
// before it was provoked: the state of the previous stop must not satisfy it.
func (r *driveRig) waitStopped(gen uint64) {
	r.t.Helper()
	r.waitFor("stop", func() bool {
		return r.s.dbgStatus.Gen > gen && r.s.dbgStatus.Stopped() && r.s.dbg != nil && r.s.dbg.have && r.s.dbg.snap.Gen == r.s.dbgStatus.Gen
	})
	r.frame()
	r.frame()
}

// TestDebugUXScreenshots renders the debug toolbar, the VIC lines tab at
// several widths in English and Polish, and a stop in drive code. It runs
// only with PZ_SHOTS=<dir>.
func TestDebugUXScreenshots(t *testing.T) {
	dir := showcaseDir(t)
	for _, lang := range []string{"en", "pl"} {
		r := newDriveRig(t, lang)
		r.startDebugging()
		r.stopComputer(2)
		r.frame()
		r.shot(t, dir, "dbg-"+lang+"-stopped.png")

		r.stopDrive(1, 4)
		for i := 0; i < 5; i++ {
			r.frame()
			time.Sleep(5 * time.Millisecond)
		}
		r.shot(t, dir, "dbg-"+lang+"-drive.png")

		// Both positions: the drive's line in drive.asm, the computer's in
		// main.asm next to it; the tooltip of Step Into.
		r.s.splitFocused(true)
		r.s.openPath(filepath.Join(r.s.ws.Project.Root, "src", "main.asm"))
		r.s.dbar.hover = "stepInto"
		r.frame()
		r.shot(t, dir, "dbg-"+lang+"-drive-split.png")
		r.s.dbar.hover = ""

		r.stopComputer(3)
		r.fake.VIC = vicSynthetic(0x0802)
		r.s.disp.Do(ide.CmdCaptureVICFrame)
		r.waitFor("a capture", func() bool { return r.s.dbgStatus.VIC.Capture != nil && !r.s.dbgStatus.VIC.Busy })
		for _, w := range []int{1280, 900, 640} {
			r.size = image.Pt(w, 700)
			r.frame()
			r.frame()
			r.shot(t, dir, "vic-"+lang+"-"+strconv.Itoa(w)+".png")
		}
		r.size = image.Pt(1280, 800)
		r.press(key.NameF5, key.ModShift)
	}
}
