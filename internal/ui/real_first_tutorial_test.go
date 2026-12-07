package ui

import (
	"archive/zip"
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// TestRealVICEFirstTutorial walks the whole "first project" tutorial in a
// real VICE by doing each step the way a user does (the commands of the
// menu, the sprite editor, the debugger, the export) and checks in the
// memory of the running machine that the sprite is shown (pointer, enable,
// data of the drawn picture) and that the tune plays (the raster interrupt
// vector points at the handler, the player's counter and the SID registers
// change from frame to frame). It opens emulator windows, so it runs only
// when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ui/ -run RealVICEFirstTutorial -v
//
// Sound is the dummy device, as in every test that starts VICE.
func TestRealVICEFirstTutorial(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (ide.Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		return vice.Launch(ctx, cfg, prog)
	}
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1280, 720)}
	h.s = newState(Options{Tr: tr, Deps: &deps}, func() {})
	defer h.s.ctl.Shutdown()
	h.frame()
	h.waitLoaded()
	s := h.s

	dir := filepath.Join(t.TempDir(), "first")
	s.beginTutorial("first", dir)
	r := s.tut.run
	if r == nil {
		t.Fatalf("not started: %q", s.status)
	}
	h.waitFor("the main file", func() bool {
		return s.doc != nil && strings.HasSuffix(filepath.ToSlash(s.doc.Path), "src/main.asm") && h.idle()
	})

	// wait runs frames until the tutorial left step from.
	wait := func(what string, from int, d time.Duration) {
		t.Helper()
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			h.frame()
			if r.Done() || r.Step != from {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("step %d (%s): %s: the goal was not met; status %q", from+1, r.T.Steps[from].Title, what, s.status)
	}
	stopSession := func() {
		s.runCommand(ide.CmdStop)
		h.waitFor("the session to end", func() bool { return !s.ctl.SessionRunning() && h.idle() })
	}
	peek := func(addr int) int {
		t.Helper()
		v, err := s.ctl.ReadMemory(uint16(addr))
		if err != nil {
			t.Fatalf("reading $%04X: %v", addr, err)
		}
		return int(v)
	}
	title := func() string { return r.Cur().Title }
	step := func(want string) {
		t.Helper()
		if r.Done() || !strings.Contains(r.Cur().Title, want) {
			t.Fatalf("expected the step %q, at %d", want, r.Step+1)
		}
	}

	// 1. The project builds.
	step("What is in the project")
	s.runCommand(ide.CmdBuild)
	wait("build", r.Step, 60*time.Second)

	// 2. The sprite: set-up code, then the include.
	step("Switch a sprite on")
	s.tutInsertSolution()
	wait("typing the set-up", r.Step, 10*time.Second)
	step("Include the sprite file")
	s.tutInsertSolution()
	wait("typing the include", r.Step, 10*time.Second)

	// 3. Draw: F4 on the !binary line opens the sprite editor on the file.
	step("Draw the sprite")
	text := string(s.doc.Buf.Bytes())
	s.ed.SetCaret(strings.Index(text, "!binary") + 3)
	h.frame()
	s.runCommand(ide.CmdGfxEditAtCaret)
	tab := s.curGfx()
	if tab == nil || tab.bin == nil {
		t.Fatalf("no sprite editor for the file; status %q", s.status)
	}
	ss := tab.ed.Model().(*gfx.SpriteSet)
	var want [gfx.SpriteBytes]byte
	// A ring: hires pixels, 8 to a byte, 3 bytes a row.
	for y := 3; y < 18; y++ {
		for x := 6; x < 18; x++ {
			if dx, dy := x-12, y-10; dx*dx+dy*dy > 20 && dx*dx+dy*dy < 40 {
				if err := tab.ed.Edit(func() error { return ss.Sprite(0).Set(x, y, 1) }); err != nil {
					t.Fatal(err)
				}
				want[y*3+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	wait("drawing", r.Step, 10*time.Second)
	disk, err := os.ReadFile(filepath.Join(dir, "src", "sprite.bin"))
	if err != nil || len(disk) != 64 || string(disk[:63]) != string(want[:]) {
		t.Fatalf("sprite.bin is not the drawing: %v\n% x\n% x", err, disk, want)
	}
	s.runCommand(ide.CmdGfxCloseTab)
	h.frame()

	step("Build")
	s.runCommand(ide.CmdBuild)
	wait("build", r.Step, 60*time.Second)
	step("Run in VICE")
	s.runCommand(ide.CmdRun)
	wait("run", r.Step, 90*time.Second)
	step("Is the sprite on?")
	wait("sprite enable", r.Step, 30*time.Second)

	// The sprite is shown: enabled, pointing at $2000, with the picture.
	if v := peek(0xD015); v&1 != 1 {
		t.Errorf("$D015 = %02x", v)
	}
	if v := peek(0x07F8); v != 0x80 {
		t.Errorf("sprite pointer = %02x, want 80", v)
	}
	for i, b := range want {
		if v := peek(0x2000 + i); v != int(b) {
			t.Fatalf("sprite data at $%04X = %02x, want %02x", 0x2000+i, v, b)
		}
	}

	// 4. Music.
	step("The tune")
	r.Next(s.tutFacts())
	step("Play it from a raster interrupt")
	s.tutInsertSolution()
	wait("typing the interrupt program", r.Step, 10*time.Second)
	step("Build and run")
	s.runCommand(ide.CmdRun)
	wait("run", r.Step, 90*time.Second)
	step("Is the tune running?")
	wait("the note counter", r.Step, 30*time.Second)

	info := s.ctl.DebugInfo()
	if info == nil {
		t.Fatal("no debug information")
	}
	irq, ok := info.Lookup("irq")
	if !ok {
		t.Fatal("no label irq")
	}
	if lo, hi := peek(0x0314), peek(0x0315); lo|hi<<8 != int(irq.Addr) {
		t.Errorf("the IRQ vector is $%02x%02x, the handler is at $%04X", hi, lo, irq.Addr)
	}
	if v := peek(0xD01A); v&1 != 1 {
		t.Errorf("raster interrupts are not enabled: $D01A = %02x", v)
	}

	// The interrupt fires again and again in a plain run too (a one-shot
	// interrupt would leave the counter and the sprite where they are).
	counts, xs := map[int]bool{}, map[int]bool{}
	for i := 0; i < 40; i++ {
		h.frame()
		counts[peek(0xC000)] = true
		xs[peek(0xD000)] = true
		time.Sleep(50 * time.Millisecond)
	}
	if len(counts) < 4 || len(xs) < 20 {
		t.Errorf("the interrupt does not keep firing: %d counter values, %d sprite positions", len(counts), len(xs))
	}

	// 5. The debugger.
	step("A breakpoint in the interrupt")
	text = string(s.doc.Buf.Bytes())
	i := strings.Index(text, "jsr music_play")
	if i < 0 {
		t.Fatalf("no jsr music_play:\n%s", text)
	}
	s.ed.SetCaret(i + 2)
	h.frame()
	s.runCommand(ide.CmdToggleBreakpoint)
	wait("setting the breakpoint", r.Step, 10*time.Second)
	step("Start debugging")
	stopSession()
	s.runCommand(ide.CmdBuild)
	h.waitFor("the build", func() bool { return h.idle() })
	s.runCommand(ide.CmdDebug)
	wait("debug", r.Step, 90*time.Second)
	step("The program stops")
	wait("breakpoint hit", r.Step, 60*time.Second)
	step("Look at the sprite registers")
	s.dbg.tab = tabIO
	h.frame()
	for i := 0; i < 20; i++ {
		h.frame()
		time.Sleep(25 * time.Millisecond)
	}
	if dir := os.Getenv("PZ_SHOTS"); dir != "" {
		h.shot(t, dir, "tutorial-first-debug.png")
	}
	step("Step")
	s.runCommand(ide.CmdStepOver)
	wait("step over", r.Step, 30*time.Second)

	// 6. A pixel changes while the program runs.
	step("Change a pixel while it runs")
	text = string(s.doc.Buf.Bytes())
	s.ed.SetCaret(strings.Index(text, "jsr music_play") + 2)
	h.frame()
	s.runCommand(ide.CmdToggleBreakpoint)
	h.frame()
	if n := s.ctl.Breakpoints.Len(); n != 0 {
		t.Fatalf("%d breakpoints left", n)
	}
	s.runCommand(ide.CmdContinue)
	h.waitFor("the program to run", func() bool { return !s.dbgStatus.Stopped() })
	// In a debug session the memory reads do not stop the machine: the
	// player runs here, frame after frame.
	counter, sid := map[int]bool{}, map[int]bool{}
	x0 := peek(0xD000)
	for i := 0; i < 30; i++ {
		h.frame()
		counter[peek(0xC000)] = true
		sid[peek(0xD400)|peek(0xD401)<<8|peek(0xD407)<<16|peek(0xD408)<<24] = true
		time.Sleep(60 * time.Millisecond)
	}
	t.Logf("the note counter took %d values, the SID frequency registers %d", len(counter), len(sid))
	if len(counter) < 3 {
		t.Errorf("the player's counter took %d values", len(counter))
	}
	if len(sid) < 3 {
		t.Errorf("the SID registers did not change over frames (%d values)", len(sid))
	}
	if peek(0xD000) == x0 {
		t.Error("the sprite does not move")
	}
	text = string(s.doc.Buf.Bytes())
	s.ed.SetCaret(strings.Index(text, "!binary") + 3)
	h.frame()
	s.runCommand(ide.CmdGfxEditAtCaret)
	tab = s.curGfx()
	if tab == nil || tab.bin == nil {
		t.Fatalf("no sprite editor; status %q", s.status)
	}
	if err := tab.ed.SetLiveAddr("sprite"); err != nil {
		t.Fatal(err)
	}
	tab.ed.SetLive(true)
	h.frame()
	ss = tab.ed.Model().(*gfx.SpriteSet)
	var cell [1]byte
	before := peek(0x2000)
	cell[0] = byte(before) ^ 0x80
	h.waitFor("the live edit to start", func() bool { return tab.ed.Live })
	time.Sleep(1200 * time.Millisecond) // the goal reads the first value
	if err := tab.ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, int(1-before>>7&1)) }); err != nil {
		t.Fatal(err)
	}
	wait("the live pixel", r.Step, 30*time.Second)
	if v := peek(0x2000); v != int(cell[0]) {
		t.Errorf("the pixel in VICE: $2000 = %02x, want %02x", v, cell[0])
	}
	s.runCommand(ide.CmdGfxCloseTab)
	stopSession()

	// 7. The package.
	step("One file for the whole project")
	out := filepath.Join(t.TempDir(), "first"+".pzproj")
	s.dlg.saveFile = func(string) (string, error) { return out, nil }
	s.runCommand(ide.CmdProjectExport)
	wait("the export", r.Step, 30*time.Second)
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, f := range []string{"pzproj.json", "pagezero.toml", "src/main.asm", "src/music.asm", "src/sprite.bin"} {
		if !have[f] {
			t.Errorf("the package lacks %s (has %v)", f, have)
		}
	}
	step("Well done")
	r.Next(s.tutFacts())
	if !r.Done() {
		t.Fatalf("stopped at step %d: %s", r.Step+1, title())
	}
}
