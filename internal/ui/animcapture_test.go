package ui

import (
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/animcap"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/vice/binmon"
)

// capDisplay is a grab whose picture changes with the number of the grab.
func capDisplay(n int) binmon.Display {
	d := binmon.Display{DebugWidth: 20, DebugHeight: 10, InnerX: 2, InnerY: 2, InnerWidth: 16, InnerHeight: 6, BitsPerPixel: 8}
	d.Pixels = make([]byte, 200)
	for i := range d.Pixels {
		d.Pixels[i] = byte(14)
	}
	d.Pixels[3*20+2+n%16] = 1
	return d
}

func TestAnimCaptureReasons(t *testing.T) {
	r := newDebugRig(t)
	for _, c := range []ide.Command{ide.CmdRecordCapture, ide.CmdStopCapture} {
		if r.s.cmdEnabled(c) {
			t.Fatalf("%s is enabled without a session", c)
		}
	}
	if got := r.s.cmdDisabledReason(ide.CmdRecordCapture); got != r.s.tr.T("cap_why_session") {
		t.Errorf("without a session: %q", got)
	}
	if got := r.s.cmdDisabledReason(ide.CmdStopCapture); got != r.s.tr.T("cap_why_not_running") {
		t.Errorf("stop without a recording: %q", got)
	}
	r.startDebugging()
	if !r.s.cmdEnabled(ide.CmdRecordCapture) {
		t.Fatalf("Record is disabled in a running session: %q", r.s.cmdDisabledReason(ide.CmdRecordCapture))
	}
	r.stopAt(1)
	if r.s.cmdEnabled(ide.CmdRecordCapture) || r.s.cmdDisabledReason(ide.CmdRecordCapture) != r.s.tr.T("cap_why_stopped") {
		t.Errorf("stopped program: %q", r.s.cmdDisabledReason(ide.CmdRecordCapture))
	}
	r.s.anim.running = true
	if r.s.cmdDisabledReason(ide.CmdRecordCapture) != r.s.tr.T("cap_why_running") || !r.s.cmdEnabled(ide.CmdStopCapture) {
		t.Errorf("recording: %q", r.s.cmdDisabledReason(ide.CmdRecordCapture))
	}
	r.s.anim.running = false
	for _, b := range ide.DefaultKeymap().Bindings() {
		if b.Command == ide.CmdRecordCapture || b.Command == ide.CmdStopCapture {
			t.Errorf("%s has a default key", b.Command)
		}
	}
}

// recordNow asks, picks the options of the question and presses Record.
func (r *debugRig) recordNow(format, border int) {
	r.t.Helper()
	r.s.anim.last = animChoice{secs: 0, rate: 0}
	r.s.runCommand(ide.CmdRecordCapture)
	m := r.s.modal
	if m == nil || len(m.opts) != 4 {
		r.t.Fatalf("question: %+v", m)
	}
	if got := m.opts[1].choices; len(got) != 3 || got[0] != r.s.tr.TF("cap_fps", map[string]any{"N": 50}) {
		r.t.Fatalf("PAL rates %v", got)
	}
	m.opts[2].sel, m.opts[3].sel = format, border
	r.s.answerModal(0)
}

func TestAnimCaptureGIFInProject(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.ScreenFn = capDisplay
	r.recordNow(0, 1)
	if !r.s.anim.running {
		t.Fatalf("not recording; status %q", r.s.status)
	}
	if ts := r.s.tasks(); len(ts) == 0 || ts[len(ts)-1].id != "capture" || ts[len(ts)-1].cancel == nil {
		t.Fatalf("tasks %+v", ts)
	}
	r.waitFor("the recording", func() bool { return !r.s.anim.running })
	dir := filepath.Join(r.s.ws.Project.Root, "build", "captures")
	files, _ := filepath.Glob(filepath.Join(dir, "capture-*.gif"))
	if len(files) != 1 {
		t.Fatalf("files %v; status %q", files, r.s.status)
	}
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if g.Config.Width != 16 || g.Config.Height != 6 { // the border was cropped
		t.Errorf("size %dx%d", g.Config.Width, g.Config.Height)
	}
	if len(g.Image) < 5 {
		t.Errorf("%d frames in 1 s", len(g.Image))
	}
	n := r.s.toastByKey("capture")
	if n == nil || len(n.acts) != 1 || n.acts[0].label != r.s.tr.T("cap_show") || !strings.Contains(n.text, filepath.Base(files[0])) {
		t.Fatalf("toast %+v", n)
	}
	if !strings.Contains(r.s.status, "KB") {
		t.Errorf("the status has no size: %q", r.s.status)
	}
	if !r.s.cmdEnabled(ide.CmdRecordCapture) {
		t.Error("Record stays disabled after the recording")
	}
}

func TestAnimCapturePNGAndStop(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.ScreenFn = capDisplay
	r.recordNow(1, 0)
	r.waitFor("frames", func() bool { return r.s.anim.frames.Load() >= 3 })
	r.s.runCommand(ide.CmdStopCapture) // before the second is over
	r.waitFor("the recording", func() bool { return !r.s.anim.running })
	dirs, _ := filepath.Glob(filepath.Join(r.s.ws.Project.Root, "build", "captures", "capture-*"))
	if len(dirs) != 1 {
		t.Fatalf("folders %v; status %q", dirs, r.s.status)
	}
	pngs, _ := filepath.Glob(filepath.Join(dirs[0], "frame-*.png"))
	if len(pngs) < 3 {
		t.Errorf("%d files", len(pngs))
	}
	if filepath.Base(pngs[0]) != animcap.SequenceName("frame", 1) {
		t.Errorf("first file %s", pngs[0])
	}
}

func TestAnimCaptureCancelDiscards(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.ScreenFn = capDisplay
	r.recordNow(0, 0)
	r.waitFor("a frame", func() bool { return r.s.anim.frames.Load() >= 2 })
	r.s.anim.discard() // the Cancel of the status bar and the toast
	r.waitFor("the end", func() bool { return !r.s.anim.running })
	if r.s.status != r.s.tr.T("cap_cancelled") {
		t.Errorf("status %q", r.s.status)
	}
	files, _ := filepath.Glob(filepath.Join(r.s.ws.Project.Root, "build", "captures", "*"))
	if len(files) != 0 {
		t.Errorf("left %v", files)
	}
}

func TestAnimCaptureNoScreen(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.ScreenErr = os.ErrClosed
	r.recordNow(0, 0)
	r.waitFor("the end", func() bool { return !r.s.anim.running })
	if !strings.HasPrefix(r.s.status, strings.SplitN(r.s.tr.TF("cap_failed", map[string]any{"Err": "\x00"}), "\x00", 2)[0]) {
		t.Errorf("status %q", r.s.status)
	}
	if n := r.s.toastByKey("capture"); n == nil {
		t.Error("no error toast")
	}
}

func TestAnimTargetAt(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "clip")
	os.WriteFile(empty, nil, 0o644)
	o := animTargetAt(animcap.Options{Format: animcap.GIF}, empty)
	if o.Out != empty+".gif" {
		t.Errorf("gif target %s", o.Out)
	}
	if _, err := os.Stat(empty); err == nil {
		t.Error("the empty file of the dialog was left")
	}
	os.WriteFile(filepath.Join(dir, "a.gif"), nil, 0o644)
	if o := animTargetAt(animcap.Options{Format: animcap.GIF}, filepath.Join(dir, "a.gif")); o.Out != filepath.Join(dir, "a.gif") {
		t.Errorf("gif with its ending: %s", o.Out)
	}
	os.WriteFile(filepath.Join(dir, "b"), nil, 0o644)
	os.Mkdir(filepath.Join(dir, "b-frames"), 0o755)
	o = animTargetAt(animcap.Options{Format: animcap.PNGSeq}, filepath.Join(dir, "b"))
	if o.Out != filepath.Join(dir, "b-frames-2") || o.Prefix != "b" {
		t.Errorf("png target %s %q", o.Out, o.Prefix)
	}
}

func TestSizeTextAndFrames(t *testing.T) {
	for n, want := range map[int64]string{1: "1 KB", 2048: "2 KB", 1 << 20: "1.0 MB", 5 << 19: "2.5 MB", 40 << 20: "40 MB"} {
		if got := sizeText(n); got != want {
			t.Errorf("%d: %q want %q", n, got, want)
		}
	}
	r := newDebugRig(t)
	if got := r.s.animFrames(1); got != "1 frame" {
		t.Errorf("one: %q", got)
	}
	if got := r.s.animFrames(25); got != "25 frames" {
		t.Errorf("many: %q", got)
	}
}

func TestAnimCaptureBothLocales(t *testing.T) {
	r := newDebugRig(t)
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	en := r.s.tr
	for name, tr := range map[string]*i18n.Localizer{"en": en, "pl": pl} {
		r.s.tr = tr
		if r.s.cmdDisabledReason(ide.CmdRecordCapture) != tr.T("cap_why_session") {
			t.Errorf("%s: reason %q", name, r.s.cmdDisabledReason(ide.CmdRecordCapture))
		}
		if r.s.cmdTitle(ide.CmdRecordCapture) != tr.T("cmd_record_capture") {
			t.Errorf("%s: title", name)
		}
	}
	r.s.tr = pl
	for n, want := range map[int]string{1: "1 klatka", 3: "3 klatki", 5: "5 klatek", 12: "12 klatek", 22: "22 klatki"} {
		if got := r.s.animFrames(n); got != want {
			t.Errorf("pl %d: %q want %q", n, got, want)
		}
	}
}

// The Cancel of the running task asks before it throws the recording away
// (A13-P3, ux-principles 4.1).
func TestAnimCaptureCancelAsksFirst(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.ScreenFn = capDisplay
	r.recordNow(0, 0)
	r.waitFor("a frame", func() bool { return r.s.anim.frames.Load() >= 2 })
	var cancel func()
	for _, tk := range r.s.tasks() {
		if tk.id == "capture" {
			cancel = tk.cancel
		}
	}
	if cancel == nil {
		t.Fatal("no capture task")
	}
	cancel()
	m := r.s.modal
	if m == nil || len(m.btns) != 3 {
		t.Fatalf("modal %+v", m)
	}
	if !r.s.anim.running {
		t.Fatal("the recording stopped before the answer")
	}
	// Keep recording is the safe default; Escape and Enter keep it.
	if def := m.btns[modalDefault(m.btns)]; def.label != r.s.tr.T("cap_cancel_keep") || !def.cancel || def.act != nil {
		t.Fatalf("default button %+v", def)
	}
	r.s.modal = nil
	// Stop and save keeps the recording.
	cancel()
	r.s.modal.btns[1].act()
	r.waitFor("the end", func() bool { return !r.s.anim.running })
	files, _ := filepath.Glob(filepath.Join(r.s.ws.Project.Root, "build", "captures", "*"))
	if len(files) == 0 {
		t.Errorf("Stop and save kept nothing; status %q", r.s.status)
	}
}

func TestAnimCaptureCancelThrowAway(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.fake.ScreenFn = capDisplay
	r.recordNow(0, 0)
	r.waitFor("a frame", func() bool { return r.s.anim.frames.Load() >= 2 })
	r.s.askAnimCancel()
	if b := r.s.modal.btns[2]; !b.danger || b.label != r.s.tr.T("cap_cancel_discard") {
		t.Fatalf("button %+v", b)
	}
	r.s.modal.btns[2].act()
	r.waitFor("the end", func() bool { return !r.s.anim.running })
	if r.s.status != r.s.tr.T("cap_cancelled") {
		t.Errorf("status %q", r.s.status)
	}
}
