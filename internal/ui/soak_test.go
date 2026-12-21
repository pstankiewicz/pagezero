package ui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/ide"
	"pagezero/internal/leakcheck"
	"pagezero/internal/settings"
)

// Soak tests: the same work is done again and again in one window, and the
// live heap, the goroutines and the open files must come back to what the
// first cycle left (no growth from cycle to cycle). Each test is bounded to
// well under 30 seconds.

// soakCycles is how often each soak test repeats its cycle.
func soakCycles(t *testing.T, n int) int {
	t.Helper()
	if testing.Short() {
		t.Skip("soak test")
	}
	// Fewer Ps keep the runtime's per-P pools of dead goroutines small: they
	// are never freed and would show as a slow, bounded heap growth.
	prev := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(prev) })
	if v, err := strconv.Atoi(os.Getenv("PAGEZERO_SOAK_CYCLES")); err == nil && v >= 3 {
		return v // a longer run by hand
	}
	if raceEnabled {
		// The race detector makes a cycle several times slower, but with
		// only 3 to 5 cycles the trend is a line through two or three
		// points and a single GC or cache step moves it past the limit.
		// Ten cycles give seven or eight points; the limits stay as they
		// are.
		return max(n/2, 10)
	}
	return n
}

// soakLimits are the tolerances of the UI soak tests: a few hundred KB of
// caches that settle (glyph and shaping caches of Gio, the recent-files
// list) are allowed, a growth per cycle is not.
func soakLimits(what string) leakcheck.Limits {
	return leakcheck.Limits{
		HeapGrowth:  512 << 10,
		HeapSlope:   8 << 10,
		Goroutines:  0,
		FDs:         0,
		SkipCycles:  2,
		Description: what,
	}
}

// soakProject writes a 50-file project: assembly, BASIC, C, headers, notes,
// Koala bitmaps, charsets, a sprite set, a disk image and binary files for
// the hex view.
func soakProject(t *testing.T) (root string, files []string) {
	t.Helper()
	root = t.TempDir()
	put := func(rel string, data []byte) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if rel != "pagezero.toml" {
			files = append(files, p)
		}
	}
	put("pagezero.toml", []byte("name = \"soak\"\nmachine = \"c64\"\n\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nsources = [\"src/main.asm\"]\n"))
	asm := func(i, lines int) []byte {
		var b bytes.Buffer
		if i == 0 {
			b.WriteString("\t* = $0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n")
		}
		for j := range lines {
			fmt.Fprintf(&b, "lbl%d_%d\tlda #$%02x\n\tsta $d020\n\tldx table%d_%d,y\n\tbne lbl%d_%d\n", i, j, j%256, i, j%4, i, j)
		}
		for j := range 4 {
			fmt.Fprintf(&b, "table%d_%d\t!byte 1,2,3,4\n", i, j)
		}
		if i == 0 {
			b.WriteString("\trts\n")
		}
		return b.Bytes()
	}
	bas := func(lines int) []byte {
		var b bytes.Buffer
		for j := range lines {
			ln := 10 * (j + 1)
			switch j % 4 {
			case 0:
				fmt.Fprintf(&b, "%d PRINT \"SCORE\";S:S=S+%d\n", ln, j)
			case 1:
				fmt.Fprintf(&b, "%d POKE 53280,%d:IF S>%d THEN GOTO %d\n", ln, j%16, j, ln+10)
			case 2:
				fmt.Fprintf(&b, "%d FOR I=0 TO 9:A$=MID$(B$,I,1):NEXT\n", ln)
			default:
				fmt.Fprintf(&b, "%d GOSUB %d\n", ln, ln+10)
			}
		}
		return b.Bytes()
	}
	c := func(funcs int) []byte {
		var b bytes.Buffer
		b.WriteString("#include <stdint.h>\n\n")
		for j := range funcs {
			fmt.Fprintf(&b, "static uint8_t t%d[4] = {1, 2, 3, 4};\nvoid f%d(uint8_t x)\n{\n    uint8_t i;\n    for (i = 0; i < 4; ++i) {\n        if (t%d[i] > x) {\n            x = i;\n        }\n    }\n}\n\n", j, j, j)
		}
		return b.Bytes()
	}
	for i := range 18 {
		name := fmt.Sprintf("src/mod%02d.asm", i)
		if i == 0 {
			name = "src/main.asm"
		}
		put(name, asm(i, 20+i*4))
	}
	for i := range 8 {
		put(fmt.Sprintf("src/prog%02d.bas", i), bas(40+i*10))
	}
	for i := range 6 {
		put(fmt.Sprintf("src/c%02d.c", i), c(8+i*2))
	}
	for i := range 4 {
		put(fmt.Sprintf("inc/h%02d.h", i), c(3))
	}
	put("README.md", []byte(strings.Repeat("The raster interrupt sets the border colour.\n", 60)))
	put("docs/notes.txt", []byte(strings.Repeat("Note: keep the tables page-aligned.\n", 80)))
	fill := func(n int, seed byte) []byte {
		out := make([]byte, n)
		x := uint32(seed) + 1
		for i := range out {
			x = x*1664525 + 1013904223
			out[i] = byte(x >> 24)
		}
		return out
	}
	put("gfx/title.koa", append([]byte{0x00, 0x60}, fill(gfxfile.KoalaLen-2, 1)...))
	put("gfx/level.koa", append([]byte{0x00, 0x60}, fill(gfxfile.KoalaLen-2, 2)...))
	put("gfx/font.64c", append([]byte{0x00, 0x20}, fill(gfx.CharsetBytes, 3)...))
	put("gfx/small.64c", append([]byte{0x00, 0x20}, fill(gfx.CharsetBytes, 4)...))
	spd, err := gfxfile.WriteSPD(gfx.NewSpriteSet(16))
	if err != nil {
		t.Fatal(err)
	}
	put("gfx/sprites.spd", spd)
	im, err := disk.Create(disk.D64, disk.Options{Name: "soak", ID: "sk"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		name, _ := disk.FileName(fmt.Sprintf("file%d", i))
		if _, err := im.AddFile(name, disk.PRG, fill(300*(i+1), byte(i))); err != nil {
			t.Fatal(err)
		}
	}
	put("disk/game.d64", im.Bytes())
	put("bin/data.bin", fill(4096, 7))
	put("bin/tables.bin", fill(1024, 8))
	for i := 0; len(files) < 50; i++ {
		put(fmt.Sprintf("inc/data%02d.inc", i), asm(100+i, 4))
	}
	return root, files
}

// soak is a window for a soak test: its own settings folder, a fake VICE,
// and the number of goroutines it has when nothing runs in the background.
type soak struct {
	*harness
	cfg   *ide.UserConfig
	idleG int
	skip  int // warm-up cycles left out of the trend; 0: the default
}

// soakWindow opens a window with its own settings (the trusted folders are
// read from its config folder) and a fake VICE.
func soakWindow(t *testing.T) *soak {
	t.Helper()
	deps, _ := fakeDeps(t, true)
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	base := deps.LoadSettings
	deps.LoadSettings = func() (settings.Settings, error) {
		set, err := base()
		if own, _, err2 := settings.Load(cfg.SettingsPath()); err2 == nil {
			set.Trust = own.Trust
		}
		return set, err
	}
	h := newHarnessOpts(t, Options{Deps: deps, Config: cfg})
	h.s.git.SetDebounce(time.Millisecond)
	w := &soak{harness: h, cfg: cfg}
	w.settle()
	w.idleG = runtime.NumGoroutine()
	return w
}

// sample lets the background work of the window end and samples the
// process.
func (w *soak) sample() leakcheck.Sample {
	w.t.Helper()
	w.settle()
	// Work that ends on its own (a language server stopping after its
	// project closed, a git process) must be over before the heap is read.
	// On a loaded machine they end late: wait until the count is back at the
	// idle level or has not changed for a while (quiescence), so that a
	// goroutine still on its way out is not counted as growth. A goroutine
	// that never ends stays in the count and the trend finds it.
	deadline := time.Now().Add(20 * time.Second)
	last, stable := -1, 0
	for time.Now().Before(deadline) {
		n := runtime.NumGoroutine()
		if n <= w.idleG && stable >= 3 {
			break
		}
		if n == last {
			stable++
		} else {
			last, stable = n, 0
		}
		if stable >= 60 { // 300 ms without a change
			break
		}
		w.frame()
		time.Sleep(5 * time.Millisecond)
	}
	w.settle()
	return leakcheck.Take()
}

// settle runs frames until the window has no background work left.
func (w *soak) settle() {
	w.t.Helper()
	w.waitFor("the background work", func() bool {
		s := w.s
		s.as.mu.Lock()
		done := len(s.as.done)
		s.as.mu.Unlock()
		gitBusy := false
		if s.gp.w != nil {
			j, _ := s.gp.w.Busy()
			gitBusy = j != nil
		}
		return s.as.running == 0 && done == 0 && w.idle() && !gitBusy
	})
	for range 3 {
		w.frame()
	}
}

// answerUnsaved answers a question about unsaved work with "Don't save".
func (w *soak) answerUnsaved() {
	w.t.Helper()
	if w.s.modal == nil {
		return
	}
	for i, b := range w.s.modal.btns {
		if b.label == w.s.tr.T("btn_dont_save") {
			w.s.answerModal(i)
			return
		}
	}
	w.t.Fatalf("no \"Don't save\" in the question %q", w.s.modal.title)
}

// run repeats cycle and checks the samples taken after each.
func (w *soak) run(cycles int, what string, cycle func(i int)) {
	w.t.Helper()
	start := time.Now()
	lim := soakLimits(what)
	if w.skip > 0 {
		lim.SkipCycles = w.skip
	}
	// A leak that shows on a loaded machine gets a second look with more
	// cycles (leakcheck.Soak); a real leak is still there.
	series := leakcheck.Soak(w.t, lim, cycles, max(cycles/2, 6), func(i int) leakcheck.Sample {
		cycle(i)
		smp := w.sample()
		if os.Getenv("PAGEZERO_SOAK_DUMP") != "" && (i == 0 || i == cycles-1) {
			w.t.Logf("cycle %d goroutines:\n%s", i, leakcheck.Dump(leakcheck.Goroutines()))
		}
		return smp
	})
	w.t.Logf("%d cycles in %v", len(series), time.Since(start).Round(time.Millisecond))
}

// gitInit makes a folder a git repository with one commit, when git is
// installed; the git markers then track every opened file.
func gitInit(t *testing.T, root string) {
	t.Helper()
	prog, err := exec.LookPath("git")
	if err != nil {
		return
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "first"}} {
		cmd := exec.Command(prog, append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// projectCycle opens the project, opens every file in a tab and draws it,
// edits the documents and graphics, runs the assistants on all of them,
// closes every tab and then the project (by opening an empty folder).
func (w *soak) projectCycle(root, empty string, files []string) {
	w.t.Helper()
	s := w.s
	s.openFolderPath(root)
	w.answerUnsaved()
	w.waitFor("the project", func() bool { return s.wsLoaded && s.ws.Project != nil })
	for _, p := range files {
		var ok bool
		if strings.HasSuffix(p, ".bin") {
			ok = s.openBin(p, false)
		} else {
			ok = s.openPath(p)
		}
		if !ok {
			w.t.Fatalf("cannot open %s: %s", p, s.status)
		}
		w.frame()
	}
	if n := s.totalTabs(); n != len(files) {
		w.t.Fatalf("%d tabs for %d files", n, len(files))
	}
	// Edit: a line at the top of every document, a flip in every graphics
	// editor; then the assistants check every BASIC, assembler and C file.
	for _, od := range s.docs {
		od.ed.SetCaret(0)
		od.ed.InsertText("; edited\n")
	}
	for _, g := range s.groups() {
		for i, tb := range g.tabs {
			if tb.gv != nil {
				s.activate(g, i)
				tb.gv.FlipH()
				w.frame()
			}
		}
	}
	for _, od := range s.docs {
		s.assistFresh(od)
	}
	w.settle()
	s.closeAllTabs()
	w.answerUnsaved()
	if n := s.totalTabs(); n != 1 {
		w.t.Fatalf("%d tabs left after closing all", n)
	}
	s.openFolderPath(empty)
	w.answerUnsaved()
	w.waitFor("the empty folder", func() bool { return s.wsLoaded && s.ws.Project == nil })
	if n := s.git.Tracked(); n != 0 {
		w.t.Fatalf("%d files still tracked by git after the project was closed", n)
	}
}

func TestSoakProjectOpenEditClose(t *testing.T) {
	if soakIsolate(t) {
		return
	}
	cycles := soakCycles(t, 30)
	root, files := soakProject(t)
	gitInit(t, root)
	empty := t.TempDir()
	w := soakWindow(t)
	// A 50-file project fills the caches (shaping, images, the git markers)
	// in steps over the first cycles, at moments that depend on timing (cycle
	// 3 alone, cycle 8 inside the whole suite); the trend and the growth
	// are taken after them.
	w.skip = 10
	w.run(cycles, "project cycles", func(int) { w.projectCycle(root, empty, files) })
}

// The editor: a 1 MB file opened in split views, Vim on and off, find and
// replace, then everything closed again.
func TestSoakEditorBigFileSplitVimFind(t *testing.T) {
	if soakIsolate(t) {
		return
	}
	cycles := soakCycles(t, 12)
	dir := t.TempDir()
	big := filepath.Join(dir, "big.asm")
	var b bytes.Buffer
	for i := 0; b.Len() < 1<<20; i++ {
		fmt.Fprintf(&b, "loop%d\tlda table+%d,x\n\tsta $d020\n\tdex\n\tbne loop%d\n", i, i%256, i)
	}
	if err := os.WriteFile(big, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	w := soakWindow(t)
	s := w.s
	w.run(cycles, "editor cycles", func(int) {
		if !s.openPath(big) {
			t.Fatalf("cannot open: %s", s.status)
		}
		w.frame()
		s.splitFocused(true)
		w.frame()
		s.splitFocused(false)
		w.frame()
		s.setVim(true, false)
		w.frame()
		s.ed.SetCaret(s.doc.Buf.Len() / 2)
		w.frame()
		s.setVim(false, false)
		s.openFind(true, false)
		s.fb.find.SetText("sta $d020")
		s.fb.rep.SetText("sta $d021")
		s.findChanged()
		w.frame()
		s.findStep(true)
		s.findReplaceOne()
		w.frame()
		s.findReplaceAll()
		w.frame()
		s.closeFind()
		w.frame()
		s.closeAllTabs()
		w.answerUnsaved()
		w.frame()
		if n := s.groupCount(); n != 1 {
			t.Fatalf("%d groups after closing all", n)
		}
	})
}

// The Git panel shown, refreshed on every tab and hidden; the settings
// dialog opened and closed; the help panel and the tutorials (with a
// tutorial project started) shown and hidden.
func TestSoakPanelsGitSettingsHelpTutorial(t *testing.T) {
	if soakIsolate(t) {
		return
	}
	cycles := soakCycles(t, 12)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := gitProject(t)
	w := soakWindow(t)
	s := w.s
	if _, err := settings.AddTrustedFolder(w.cfg.SettingsPath(), root); err != nil {
		t.Fatal(err)
	}
	tuts := t.TempDir()
	w.run(cycles, "panel cycles", func(int) {
		s.openFolderPath(root)
		w.answerUnsaved()
		w.waitFor("the project", func() bool { return s.wsLoaded && s.ws.Project != nil })
		s.trustChanged()
		for tab := gitTabChanges; tab < gitTabCount; tab++ {
			n := s.gp.refreshes
			s.showGitTab(tab)
			w.waitFor("a git refresh", func() bool {
				j, _ := s.gp.w.Busy()
				return s.gp.refreshes > n && j == nil
			})
		}
		if s.gp.state != gpsOK {
			t.Fatalf("git panel state %v: %s", s.gp.state, s.gp.errText)
		}
		s.toggleGit()
		w.frame()

		s.openSettings()
		w.frame()
		s.settingsSelect(1)
		w.frame()
		s.closeSettings()
		w.frame()

		s.toggleHelp()
		w.frame()
		s.runCommand(ide.CmdHelpKeymap)
		w.frame()
		s.toggleHelp()
		w.frame()

		s.openTutorials()
		w.frame()
		if len(s.tut.list) == 0 {
			t.Fatal("no tutorials")
		}
		// The same tutorial in the same folder every time: a new text in the
		// status bar each cycle would only fill Gio's bounded text caches.
		dir := filepath.Join(tuts, "tut")
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		s.beginTutorial(s.tut.list[0].ID, dir)
		w.waitFor("the tutorial project", func() bool { return s.wsLoaded && s.tut.run != nil })
		w.frame()
		s.tut.run = nil
		s.tut.visible = false
		w.frame()
		s.closeAllTabs()
		w.answerUnsaved()
	})
}
