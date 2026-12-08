//go:build linux

// Command check is the Linux smoke test of PageZero. It runs inside the
// container of tools/smoke (the host driver starts it): it starts a virtual
// X server and a window manager, starts the real PageZero window with an
// isolated home folder on a synthetic project, drives it like a user (fake
// keyboard, window manager close, XDND file drops) and reads what the window
// reports through -smoke-report.
//
//	check -pagezero /out/pagezero -xdnd /out/xdnd -out /out
//
// Every check prints one "PASS" or "FAIL" line with its evidence; the exit
// status is 1 if any check failed. Window screenshots (just the PageZero
// window, synthetic data) go to -out.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"pagezero/internal/templates"
)

// report is the JSON of -smoke-report (ui.SmokeReport).
type report struct {
	Title    string
	Root     string
	Project  string
	Tabs     []string
	Unsaved  []string
	Music    []string
	Modal    string
	Buttons  []string
	Selected int
	Status   string
	Closing  bool
}

var (
	pagezero = flag.String("pagezero", "/out/pagezero", "the PageZero binary (linux)")
	xdndTool = flag.String("xdnd", "/out/xdnd", "the XDND drop source (tools/smoke/xdnd)")
	outDir   = flag.String("out", "/out", "where screenshots and logs go")
	mode     = flag.String("mode", "x11", "x11 or wayland")
	withVICE = flag.Bool("vice", true, "also run the program in VICE (x64sc must be installed)")
)

var failed int

func check(name string, ok bool, evidence string) {
	tag := "PASS"
	if !ok {
		tag = "FAIL"
		failed++
	}
	fmt.Printf("%s  %s  [%s]\n", tag, name, evidence)
}

func main() {
	flag.Parse()
	if err := run(); err != nil {
		fmt.Println("FAIL  harness:", err)
		failed++
	}
	if failed > 0 {
		fmt.Printf("%d check(s) failed\n", failed)
		os.Exit(1)
	}
}

// env is the harness state.
type env struct {
	work, home, proj, repPath, display string
	cmd                                *exec.Cmd
	exited                             chan struct{}
	exitCode                           int
	cleanups                           []func()
	win                                string // X11 window ID, decimal
}

func (e *env) environ(extra ...string) []string {
	base := []string{
		"HOME=" + e.home, "PATH=" + os.Getenv("PATH"), "TERM=xterm", "LANG=C.UTF-8",
		"XDG_RUNTIME_DIR=" + e.work + "/xdg", "GOFLAGS=", "LIBGL_ALWAYS_SOFTWARE=1",
	}
	return append(base, extra...)
}

func (e *env) bg(name string, extraEnv []string, args ...string) (*exec.Cmd, error) {
	c := exec.Command(name, args...)
	c.Env = e.environ(extraEnv...)
	log, _ := os.Create(filepath.Join(*outDir, filepath.Base(name)+".log"))
	c.Stdout, c.Stderr = log, log
	if err := c.Start(); err != nil {
		return nil, err
	}
	e.cleanups = append(e.cleanups, func() { _ = c.Process.Kill(); _ = c.Wait() })
	return c, nil
}

func (e *env) report() (report, bool) {
	var r report
	data, err := os.ReadFile(e.repPath)
	if err != nil || json.Unmarshal(data, &r) != nil {
		return r, false
	}
	return r, true
}

// until polls f for up to d.
func until(d time.Duration, f func() bool) bool {
	end := time.Now().Add(d)
	for {
		if f() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (e *env) waitReport(d time.Duration, pred func(report) bool) (report, bool) {
	var last report
	ok := until(d, func() bool {
		r, ok := e.report()
		last = r
		return ok && pred(r)
	})
	return last, ok
}

func (e *env) alive() bool {
	select {
	case <-e.exited:
		return false
	default:
		return true
	}
}

func (e *env) xdo(args ...string) (string, error) {
	c := exec.Command("xdotool", args...)
	c.Env = e.environ("DISPLAY=" + e.display)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (e *env) key(keys ...string) {
	_, _ = e.xdo(append([]string{"key", "--clearmodifiers"}, keys...)...)
	time.Sleep(300 * time.Millisecond)
}

// focus gives the keyboard back to the PageZero window (VICE's window takes
// it when it opens) and clicks into the editor.
func (e *env) focus() {
	_, _ = e.xdo("windowactivate", "--sync", e.win)
	_, _ = e.xdo("windowfocus", e.win)
	_, _ = e.xdo("mousemove", "700", "400", "click", "1")
	time.Sleep(300 * time.Millisecond)
}

func (e *env) shot(name string) {
	if e.win == "" {
		return
	}
	// Only the window of the app, never the whole screen.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "import", "-window", e.win, filepath.Join(*outDir, name+".png"))
	c.Env = e.environ("DISPLAY=" + e.display)
	_ = c.Run()
}

func (e *env) wmClose() error {
	c := exec.Command("wmctrl", "-i", "-c", fmt.Sprintf("0x%x", mustUint(e.win)))
	c.Env = e.environ("DISPLAY=" + e.display)
	return c.Run()
}

func mustUint(s string) uint64 {
	var n uint64
	fmt.Sscan(s, &n)
	return n
}

func run() error {
	e := &env{display: ":97", exited: make(chan struct{})}
	defer func() {
		for i := len(e.cleanups) - 1; i >= 0; i-- {
			e.cleanups[i]()
		}
	}()
	var err error
	if e.work, err = os.MkdirTemp("", "pzsmoke"); err != nil {
		return err
	}
	e.home = filepath.Join(e.work, "home")
	for _, d := range []string{e.home, e.work + "/xdg", *outDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	e.repPath = filepath.Join(e.work, "report.json")

	// Synthetic data: a project from a template, a second project, a loose
	// source and a tune.
	if e.proj, err = templates.Create("asm-irq", "smoke", e.work); err != nil {
		return err
	}
	other, err := templates.Create("basic-game", "other", e.work)
	if err != nil {
		return err
	}
	loose := filepath.Join(e.work, "loose.asm")
	if err := os.WriteFile(loose, []byte("; loose\n* = $0810\n  rts\n"), 0o644); err != nil {
		return err
	}
	sid := filepath.Join(e.work, "tune.sid")
	if err := os.WriteFile(sid, tinySID(), 0o644); err != nil {
		return err
	}
	// VICE: the distribution's x64sc with the dummy sound device.
	wrapper := filepath.Join(e.work, "x64sc-dummy")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec /usr/bin/x64sc -sounddev dummy \"$@\"\n"), 0o755); err != nil {
		return err
	}
	cfg := filepath.Join(e.home, ".config", "pagezero")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(cfg, "settings.toml"), []byte("[vice]\nc64 = \""+wrapper+"\"\n"), 0o600); err != nil {
		return err
	}

	var envExtra []string
	switch *mode {
	case "x11":
		if err := e.startX11(); err != nil {
			return err
		}
		envExtra = []string{"DISPLAY=" + e.display}
	case "wayland":
		var err error
		if envExtra, err = e.startWayland(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown -mode %q", *mode)
	}

	e.cmd = exec.Command(*pagezero, "-smoke-report", e.repPath, e.proj)
	e.cmd.Env = e.environ(envExtra...)
	plog, _ := os.Create(filepath.Join(*outDir, "pagezero-"+*mode+".log"))
	e.cmd.Stdout, e.cmd.Stderr = plog, plog
	t0 := time.Now()
	if err := e.cmd.Start(); err != nil {
		return err
	}
	go func() {
		err := e.cmd.Wait()
		var ee *exec.ExitError
		switch {
		case err == nil:
		case errors.As(err, &ee):
			e.exitCode = ee.ExitCode()
		default:
			e.exitCode = -1
		}
		close(e.exited)
	}()
	e.cleanups = append(e.cleanups, func() {
		if e.alive() {
			_ = e.cmd.Process.Kill()
			<-e.exited
		}
	})

	// ---- start ----
	r, ok := e.waitReport(20*time.Second, func(r report) bool { return r.Project == "smoke" && len(r.Tabs) > 0 })
	check("start: window shown with the project open", ok,
		fmt.Sprintf("first report after %v, title=%q project=%q tabs=%v", time.Since(t0).Round(time.Millisecond), r.Title, r.Project, r.Tabs))
	if !ok {
		return nil
	}
	if *mode == "x11" {
		if id, err := e.xdo("search", "--onlyvisible", "--name", "PageZero"); err == nil && id != "" {
			e.win = strings.Fields(id)[0]
		}
		check("start: xdotool finds the X11 window of the process", e.win != "", "window id "+e.win)
		time.Sleep(500 * time.Millisecond)
		_, _ = e.xdo("windowfocus", e.win)
		_, _ = e.xdo("mousemove", "700", "400", "click", "1")
	}
	e.shot("01-start-" + *mode)

	if *mode == "wayland" {
		return e.waylandChecks()
	}
	return e.x11Checks(loose, other, sid)
}

func (e *env) startX11() error {
	if _, err := e.bg("Xvfb", nil, e.display, "-screen", "0", "1600x1000x24", "-nolisten", "tcp"); err != nil {
		return err
	}
	if !until(10*time.Second, func() bool { _, err := os.Stat("/tmp/.X11-unix/X97"); return err == nil }) {
		return errors.New("Xvfb did not start")
	}
	if _, err := e.bg("openbox", []string{"DISPLAY=" + e.display}); err != nil {
		return err
	}
	time.Sleep(time.Second)
	return nil
}

func (e *env) x11Checks(loose, other, sid string) error {
	// ---- open a file ----
	main := filepath.Join(e.proj, "src", "main.asm")
	if !slices.Contains(e.mustReport().Tabs, main) {
		e.key("ctrl+p")
		_, _ = e.xdo("type", "--delay", "40", "main.asm")
		time.Sleep(500 * time.Millisecond)
		e.key("Return")
	}
	r, ok := e.waitReport(5*time.Second, func(r report) bool { return slices.Contains(r.Tabs, main) })
	check("open: src/main.asm is a tab", ok, fmt.Sprintf("tabs=%v modal=%q", r.Tabs, r.Modal))

	// ---- build a template with the built-in assembler ----
	e.key("ctrl+shift+b")
	prg := filepath.Join(e.proj, "build", "main.prg")
	ok = until(20*time.Second, func() bool { st, err := os.Stat(prg); return err == nil && st.Size() > 2 })
	r, _ = e.report()
	st, _ := os.Stat(prg)
	size := int64(-1)
	if st != nil {
		size = st.Size()
	}
	check("build: Ctrl+Shift+B assembles the asm-irq template (zpasm)", ok, fmt.Sprintf("%s is %d bytes, status=%q", prg, size, r.Status))
	e.shot("02-built")

	// ---- run in VICE ----
	if *withVICE {
		e.key("ctrl+F5")
		ok = until(40*time.Second, func() bool { return exec.Command("pgrep", "-x", "x64sc").Run() == nil })
		r, _ = e.report()
		check("run: Ctrl+F5 starts x64sc (-sounddev dummy)", ok, fmt.Sprintf("status=%q", r.Status))
		time.Sleep(4 * time.Second)
		e.shot("03-vice-running")
		e.focus()
		e.key("shift+F5")
		stopped := until(15*time.Second, func() bool { return exec.Command("pgrep", "-x", "x64sc").Run() != nil })
		check("run: Shift+F5 stops x64sc", stopped, "")
		e.focus()
	}

	// ---- drops: nothing unsaved yet, so a folder drop opens at once ----
	e.drop("drop a .asm opens a tab", func(r report) bool { return slices.Contains(r.Tabs, loose) }, loose)
	e.shot("04-after-asm-drop")

	e.drop("drop a .sid adds a music entry to the project", func(r report) bool {
		return slices.ContainsFunc(r.Music, func(m string) bool { return strings.HasSuffix(m, "tune.sid") })
	}, sid)
	data, _ := os.ReadFile(filepath.Join(e.proj, "pagezero.toml"))
	check("drop .sid: pagezero.toml has a [[music]] entry", strings.Contains(string(data), "[[music]]") && strings.Contains(string(data), "tune.sid"), firstLines(string(data), "music", 3))

	e.drop("drop a folder opens it as the project", func(r report) bool { return r.Root == other }, other)
	e.shot("05-after-folder-drop")

	// ---- close with unsaved changes ----
	e.focus()
	_, _ = e.xdo("type", "--delay", "60", "xyz")
	r, ok = e.waitReport(5*time.Second, func(r report) bool { return len(r.Unsaved) > 0 })
	check("edit: typing marks the file unsaved", ok, fmt.Sprintf("unsaved=%v", r.Unsaved))

	if err := e.wmClose(); err != nil {
		check("close: window manager sends WM_DELETE_WINDOW", false, err.Error())
	}
	r, ok = e.waitReport(5*time.Second, func(r report) bool { return r.Modal != "" })
	check("close: unsaved changes show the question and the app stays", ok && e.alive(), fmt.Sprintf("modal=%q buttons=%v alive=%v", r.Modal, r.Buttons, e.alive()))
	e.shot("06-close-question")

	e.key("Escape")
	r, ok = e.waitReport(5*time.Second, func(r report) bool { return r.Modal == "" })
	time.Sleep(time.Second)
	check("close: Escape keeps the window", ok && e.alive(), fmt.Sprintf("modal=%q alive=%v unsaved=%v", r.Modal, e.alive(), r.Unsaved))

	_ = e.wmClose()
	_, ok = e.waitReport(5*time.Second, func(r report) bool { return r.Modal != "" })
	// Buttons: Save All, Don't Save, Cancel. Right selects Don't Save.
	e.key("Right")
	r, _ = e.report()
	dont := r.Selected < len(r.Buttons) && strings.Contains(strings.ToLower(r.Buttons[r.Selected]), "don")
	check("close: second close asks again, Right selects Don't Save", ok && dont, fmt.Sprintf("buttons=%v selected=%d", r.Buttons, r.Selected))
	e.key("Return")
	select {
	case <-e.exited:
	case <-time.After(10 * time.Second):
	}
	check("close: Don't Save exits with code 0", !e.alive() && e.exitCode == 0, fmt.Sprintf("alive=%v exit=%d", e.alive(), e.exitCode))
	sess, err := os.ReadFile(filepath.Join(e.home, ".config", "pagezero", "session.json"))
	check("close: session file written", err == nil && strings.Contains(string(sess), filepath.Base(other)), fmt.Sprintf("%d bytes, mentions %s: %v", len(sess), filepath.Base(other), strings.Contains(string(sess), filepath.Base(other))))
	data, _ = os.ReadFile(filepath.Join(other, "pagezero.toml"))
	_ = data
	return nil
}

func (e *env) mustReport() report { r, _ := e.report(); return r }

// drop drops paths on the window and waits for the predicate.
func (e *env) drop(name string, pred func(report) bool, paths ...string) {
	args := append([]string{"-window", e.win}, paths...)
	c := exec.Command(*xdndTool, args...)
	c.Env = e.environ("DISPLAY=" + e.display)
	out, err := c.CombinedOutput()
	r, ok := e.waitReport(10*time.Second, pred)
	check(name, ok, fmt.Sprintf("xdnd=%v %s; tabs=%v root=%q music=%v status=%q", err, strings.TrimSpace(string(out)), r.Tabs, r.Root, r.Music, r.Status))
}

func firstLines(s, contains string, n int) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, contains) || strings.Contains(l, "file =") {
			out = append(out, strings.TrimSpace(l))
		}
	}
	if len(out) > n {
		out = out[:n]
	}
	return strings.Join(out, " | ")
}

// tinySID is a valid PSID v2 file with a one-instruction tune.
func tinySID() []byte {
	h := make([]byte, 0x7c)
	copy(h, "PSID")
	put16 := func(off int, v int) { h[off], h[off+1] = byte(v>>8), byte(v) }
	put16(4, 2)        // version
	put16(6, 0x7c)     // data offset
	put16(8, 0)        // load address: in the data
	put16(0xa, 0x1000) // init
	put16(0xc, 0x1003) // play
	put16(0xe, 1)      // songs
	put16(0x10, 1)     // start song
	copy(h[0x16:], "Smoke tune")
	copy(h[0x36:], "synthetic")
	copy(h[0x56:], "none")
	data := []byte{0x00, 0x10, 0x60, 0xea, 0xea, 0x60} // load $1000: rts; nop nop; rts
	return append(h, data...)
}

// ---- Wayland ----

func (e *env) startWayland() ([]string, error) {
	sock := "wayland-smoke"
	if _, err := e.bg("weston", nil, "--backend=headless-backend.so", "--socket="+sock, "--width=1280", "--height=800", "--use-pixman", "--idle-time=0"); err != nil {
		return nil, err
	}
	if !until(15*time.Second, func() bool { _, err := os.Stat(e.work + "/xdg/" + sock); return err == nil }) {
		return nil, errors.New("weston did not start")
	}
	return []string{"WAYLAND_DISPLAY=" + sock, "GDK_BACKEND=wayland"}, nil
}

func (e *env) waylandChecks() error {
	// Reaching this point means the Wayland window drew its first frame (the
	// start check read the report; DISPLAY is not set, so it is not X11). The
	// headless compositor has no input device and no window close button, so
	// the close question and the drops are not checked here: SIGTERM only
	// shows that the process ends cleanly.
	time.Sleep(time.Second)
	check("wayland: window alive after the first frames under weston", e.alive(), "WAYLAND_DISPLAY=wayland-smoke, no DISPLAY")
	_ = e.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-e.exited:
	case <-time.After(10 * time.Second):
	}
	check("wayland: SIGTERM ends the process", !e.alive(), fmt.Sprintf("exit=%d (128+15 expected)", e.exitCode))
	return nil
}
