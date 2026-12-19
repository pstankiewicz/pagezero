package ui

import (
	"context"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"
)

// frameAt draws a frame whose clock reads now.
func (h *harness) frameAt(now time.Time) {
	h.ops.Reset()
	gtx := layout.Context{Ops: &h.ops, Constraints: layout.Exact(h.size),
		Metric: h.metric(), Now: now, Source: h.router.Source()}
	h.s.layout(gtx)
	h.router.Frame(&h.ops)
}

func quietHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, "", nil)
	h.size = image.Pt(1000, 700)
	h.s.setGuide(false, false)
	h.frame()
	h.frame()
	return h
}

// An info toast closes after its lifetime; the window asks for one frame
// at the deadline and none after it. An error stays and asks for none.
func TestToastDeadlinesWithoutIdleFrames(t *testing.T) {
	h := quietHarness(t)
	t0 := time.Now()
	h.s.notify(notice{kind: toastInfo, text: "Exported title.png"})
	h.frameAt(t0)
	at, ok := h.router.WakeupTime()
	if !ok || !at.Equal(t0.Add(toastLifeInfo)) {
		t.Fatalf("wakeup %v %v, want %v", at, ok, t0.Add(toastLifeInfo))
	}
	h.frameAt(t0.Add(time.Second)) // a frame for another reason keeps the deadline
	if at2, _ := h.router.WakeupTime(); !at2.Equal(at) {
		t.Fatalf("deadline moved to %v", at2)
	}
	h.frameAt(t0.Add(toastLifeInfo))
	if len(h.s.toasts.list) != 0 {
		t.Fatal("the info toast did not close")
	}
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due after the toast closed")
	}

	h.s.notify(notice{kind: toastError, text: "Build failed"})
	h.frameAt(t0)
	h.frameAt(t0.Add(time.Hour))
	if len(h.s.toasts.list) != 1 {
		t.Fatal("the error toast closed by itself")
	}
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("an error toast asks for frames")
	}
}

// The clocks hold while the pointer is over the stack and resume with at
// least toastResume left when it leaves.
func TestToastPauseOnHover(t *testing.T) {
	var u toastUI
	u.list = []*toast{{notice: notice{text: "a"}, life: 5 * time.Second}}
	t0 := time.Now()
	if next := u.tick(t0, false); !next.Equal(t0.Add(5 * time.Second)) {
		t.Fatalf("next %v", next)
	}
	if next := u.tick(t0.Add(4800*time.Millisecond), true); !next.IsZero() {
		t.Fatalf("paused but next %v", next)
	}
	if u.tick(t0.Add(time.Hour), true); len(u.list) != 1 {
		t.Fatal("closed while paused")
	}
	t1 := t0.Add(time.Hour)
	if next := u.tick(t1, false); !next.Equal(t1.Add(toastResume)) {
		t.Fatalf("resumed with next %v, want %v", next, t1.Add(toastResume))
	}
	u.tick(t1.Add(toastResume), false)
	if len(u.list) != 0 {
		t.Fatal("did not close after resuming")
	}
}

// The pointer over a drawn toast pauses it in the window.
func TestToastHoverInWindow(t *testing.T) {
	h := quietHarness(t)
	t0 := time.Now()
	ts := h.s.notify(notice{kind: toastSuccess, text: "Pushed"})
	h.frameAt(t0)
	c := ts.rect.Min.Add(image.Pt(30, ts.rect.Dy()/2))
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(c.X), float32(c.Y))})
	h.router.WakeupTime() // takes the deadline asked for before the pointer came
	h.frameAt(t0.Add(time.Second))
	h.frameAt(t0.Add(time.Minute))
	if !h.s.toasts.hover || len(h.s.toasts.list) != 1 {
		t.Fatalf("hover %v, toasts %d", h.s.toasts.hover, len(h.s.toasts.list))
	}
	if _, ok := h.router.WakeupTime(); ok {
		at, _ := h.router.WakeupTime()
		t.Fatalf("a paused toast asks for frames at %v (t0 %v)", at, t0)
	}
}

// At most toastMaxShown toasts show, newest first; the others wait with
// their clocks stopped. A toast with the same key replaces the old one.
func TestToastMaxVisibleAndKeys(t *testing.T) {
	h := quietHarness(t)
	for i := 0; i < 5; i++ {
		h.s.notify(notice{kind: toastInfo, text: "n" + itoa(i)})
	}
	sh := h.s.toasts.shown()
	if len(sh) != toastMaxShown || sh[0].text != "n4" || sh[2].text != "n2" {
		t.Fatalf("shown %v", textsOf(sh))
	}
	t0 := time.Now()
	h.frameAt(t0)
	if !h.s.toasts.list[0].due.IsZero() {
		t.Fatal("a waiting toast's clock runs")
	}
	if sh[0].rect.Min.Y >= sh[1].rect.Min.Y {
		t.Fatalf("newest at %v, older at %v: the newest is not on top", sh[0].rect, sh[1].rect)
	}
	h.s.notify(notice{kind: toastError, key: "build", text: "first"})
	h.s.notify(notice{kind: toastError, key: "build", text: "second"})
	n := 0
	for _, ts := range h.s.toasts.list {
		if ts.key == "build" {
			n++
		}
	}
	if n != 1 || h.s.toastByKey("build").text != "second" {
		t.Fatalf("%d toasts with the key", n)
	}
	for i := 0; i < 20; i++ {
		h.s.notify(notice{text: "x"})
	}
	if len(h.s.toasts.list) > toastMaxKept {
		t.Fatalf("%d toasts kept", len(h.s.toasts.list))
	}
}

func textsOf(ts []*toast) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.text)
	}
	return out
}

// A click on an action closes the toast and runs the action; the close
// button runs onClose.
func TestToastActionsRun(t *testing.T) {
	h := quietHarness(t)
	ran, closed := 0, 0
	ts := h.s.notify(notice{kind: toastError, text: "Build failed", acts: []toastAct{{label: "Show Problems", act: func() { ran++ }, primary: true}},
		onClose: func() { closed++ }})
	h.frame()
	b := h.s.toasts.buttons()
	if len(b) != 2 || b[0].act != 0 || b[1].act != -1 {
		t.Fatalf("buttons %v", b)
	}
	// Click the action: it is on the toast's last row, left.
	p := image.Pt(ts.rect.Min.X+12+16+8+5, ts.rect.Max.Y-12-5)
	h.click(p.X, p.Y)
	if ran != 1 || len(h.s.toasts.list) != 0 || closed != 0 {
		t.Fatalf("ran %d, toasts %d, closed %d", ran, len(h.s.toasts.list), closed)
	}
	ts = h.s.notify(notice{kind: toastError, text: "again", onClose: func() { closed++ }})
	h.frame()
	h.click(ts.rect.Max.X-12, ts.rect.Min.Y+12)
	if closed != 1 || len(h.s.toasts.list) != 0 {
		t.Fatalf("close: closed %d, toasts %d", closed, len(h.s.toasts.list))
	}
}

// The keyboard reaches the toasts: Focus Notifications, Tab, Enter and
// Escape; Dismiss Notifications closes them all.
func TestToastKeyboard(t *testing.T) {
	h := quietHarness(t)
	ran := 0
	h.s.notify(notice{kind: toastError, text: "older"})
	h.s.notify(notice{kind: toastError, text: "newer", acts: []toastAct{{label: "Retry", act: func() { ran++ }}}})
	h.frame()
	h.s.disp.Do(ide.CmdNotifyFocus)
	h.frame()
	h.frame()
	if !h.s.toasts.focused {
		t.Fatal("the stack did not get the keyboard")
	}
	h.press(key.NameReturn, 0) // Retry of the newest
	if ran != 1 || len(h.s.toasts.list) != 1 {
		t.Fatalf("ran %d, toasts %d", ran, len(h.s.toasts.list))
	}
	h.press(key.NameEscape, 0)
	if len(h.s.toasts.list) != 0 || h.s.toasts.focused {
		t.Fatalf("toasts %d, focused %v", len(h.s.toasts.list), h.s.toasts.focused)
	}
	h.s.notify(notice{text: "a"})
	h.s.notify(notice{text: "b"})
	h.s.disp.Do(ide.CmdNotifyDismiss)
	if len(h.s.toasts.list) != 0 {
		t.Fatal("Dismiss Notifications left toasts")
	}
	h.s.disp.Do(ide.CmdNotifyFocus)
	if h.s.status != h.s.tr.T("toast_none") {
		t.Fatalf("status %q", h.s.status)
	}
}

// The status bar leaves out a message a visible toast says.
func TestStatusBarLeavesOutToastText(t *testing.T) {
	h := quietHarness(t)
	h.s.status = "Exported title.png"
	if h.s.toastSays(h.s.status) {
		t.Fatal("no toast yet")
	}
	h.s.notifyWritten("/tmp/title.png", false)
	if !h.s.toastSays(h.s.status) {
		t.Fatal("the toast does not cover the message")
	}
	ts := h.s.toasts.list[0]
	if ts.kind != toastSuccess || len(ts.acts) != 1 || ts.acts[0].label != h.s.tr.T("toast_open_folder") {
		t.Fatalf("toast %+v", ts.notice)
	}
	h.s.notifyWritten("/tmp/test.gametest.toml", true)
	if a := h.s.toasts.list[1].acts; len(a) != 2 || a[0].label != h.s.tr.T("toast_open_file") || !a[0].primary {
		t.Fatalf("acts %+v", a)
	}
}

// The hint of the next step is a toast with "Don't show again"; closing it
// skips the hint.
func TestHintIsAToast(t *testing.T) {
	root := writeProject(t, map[string]string{"hello.bas": "10 print 1\n"})
	h := newHarness(t, filepath.Join(root, "hello.bas"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	h.frame()
	h.frame()
	id, ok := h.s.guideInit().Current()
	if !ok {
		t.Skip("no hint in an empty window")
	}
	ts := h.s.toastByKey("hint")
	if ts == nil || ts.hint != id || ts.life != 0 {
		t.Fatalf("hint toast %+v", ts)
	}
	// The button of the step (Build here) comes first, then "Don't show again".
	if l, _ := h.s.hintAction(id); l == "" {
		if len(ts.acts) != 1 || ts.acts[0].label != h.s.tr.T("guide_never") {
			t.Fatalf("acts %+v", ts.acts)
		}
	} else if len(ts.acts) != 2 || ts.acts[0].label != l || ts.acts[1].label != h.s.tr.T("guide_never") {
		t.Fatalf("acts %+v", ts.acts)
	}
	h.s.closeToast(ts, true)
	h.frame()
	if next, ok := h.s.guideInit().Current(); ok && next == id {
		t.Fatal("the closed hint shows again")
	}
	h.s.setGuide(false, false)
	h.frame()
	if h.s.toastByKey("hint") != nil {
		t.Fatal("the hint toast stays with hints off")
	}
}

// A build with errors opens the Problems panel and gives no toast that only
// repeats it; with the panel closed (no errors to list) the error toast with
// Show Problems stays; a good build closes it.
func TestBuildFailedToast(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	s.setGuide(false, false)
	r.setFail(true)
	s.disp.Do(ide.CmdBuild)
	r.waitFor("failed", func() bool { return s.ctl.Status().Kind == ide.KindBuildFailed && !s.ctl.Status().Busy })
	r.settle(2)
	if !s.panel.visible || s.toastByKey("build") != nil {
		t.Fatalf("panel %v, toast %+v", s.panel.visible, s.toastByKey("build"))
	}
	s.toggleProblems()
	s.buildToast(s.ctl.Status())
	ts := s.toastByKey("build")
	if ts == nil || ts.kind != toastError || len(ts.acts) != 1 || ts.acts[0].label != s.tr.T("toast_show_problems") {
		t.Fatalf("toast %+v", ts)
	}
	ts.acts[0].act()
	if !s.panel.visible {
		t.Fatal("Show Problems did not open the panel")
	}
	r.setFail(false)
	s.disp.Do(ide.CmdBuild)
	r.waitFor("built", func() bool { return s.ctl.Status().Kind == ide.KindBuilt && !s.ctl.Status().Busy })
	r.settle(2)
	if s.toastByKey("build") != nil {
		t.Fatal("the error toast stays after a good build")
	}
}

// Work that runs longer than taskToastAfter gets a progress toast with
// Cancel; the status bar shows the work; both go when it ends.
func TestProgressToastAndCancel(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	s.setGuide(false, false)
	old := taskToastAfter
	taskToastAfter = 50 * time.Millisecond
	defer func() { taskToastAfter = old }()
	r.setHold(make(chan struct{}))
	defer func() {
		if h := r.holdCh(); h != nil {
			close(h)
		}
	}()
	s.disp.Do(ide.CmdBuild)
	r.waitFor("building", func() bool { return s.ctl.Status().Kind == ide.KindBuilding })
	if ts := s.tasks(); len(ts) != 1 || ts[0].id != "ctl" || ts[0].frac >= 0 || ts[0].cancel == nil {
		t.Fatalf("tasks %+v", ts)
	}
	r.waitFor("progress toast", func() bool { return s.toastByKey("task:ctl") != nil })
	ts := s.toastByKey("task:ctl")
	if len(ts.acts) != 1 || ts.acts[0].label != s.tr.T("btn_cancel") || ts.life != 0 {
		t.Fatalf("toast %+v", ts.notice)
	}
	s.pressToast(toastBtnRef{ts, 0})
	r.waitFor("cancelled", func() bool { return !s.ctl.Status().Busy })
	r.settle(2)
	if s.toastByKey("task:ctl") != nil || len(s.prog.since) != 0 {
		t.Fatal("the progress toast stays after the work ended")
	}
}

// A download reports its fraction; the status bar part shows the percent.
func TestDeterminateProgress(t *testing.T) {
	h := quietHarness(t)
	x := h.s.xtInit()
	x.busy, x.note = true, "Installing dasm"
	_, cancel := context.WithCancel(context.Background())
	x.cancel = cancel
	x.log.ReportBytes(512, 2048)
	ts := h.s.tasks()
	if len(ts) != 1 || ts[0].id != "tools" || ts[0].frac != 0.25 || ts[0].cancel == nil {
		t.Fatalf("tasks %+v", ts)
	}
	g, ok := h.s.taskSeg(ts)
	if !ok || !g.spin || !strings.HasSuffix(g.text, "25 %") || g.act == nil {
		t.Fatalf("segment %+v", g)
	}
	x.busy = false
	if len(h.s.tasks()) != 0 {
		t.Fatal("tasks after the work")
	}
}

// A toast made while a frame builds (the hint, a progress toast) is shown by
// that frame: it must not ask for another one, which cost start-up memory.
func TestToastFrameDoesNotWake(t *testing.T) {
	h := quietHarness(t)
	wakes := 0
	h.s.wake = func() { wakes++ }
	h.s.setGuide(true, false)
	h.frame()
	if h.s.toastByKey("hint") == nil {
		t.Skip("no hint to show")
	}
	if wakes != 0 {
		t.Fatalf("the frame that made the hint asked for %d new frames", wakes)
	}
	h.s.notify(notice{kind: toastInfo, text: "from outside a frame"})
	if wakes != 1 {
		t.Fatalf("a toast from outside a frame asked for %d frames, want 1", wakes)
	}
}

// The UI font collection has Go Bold, so titles and headings are bold.
func TestTextFacesHaveBold(t *testing.T) {
	bold := 0
	for _, f := range textFaces() {
		// Go Bold reports itself as SemiBold; a Bold request resolves to it.
		if f.Font.Weight > font.Normal && f.Font.Typeface == "Go" {
			bold++
		}
	}
	if bold != 1 {
		t.Fatalf("%d Go Bold faces in the collection, want 1", bold)
	}
}

// Confirmations: a danger button has the Error look and is never the
// default; Enter takes the safe choice, Escape cancels.
func TestConfirmDialogKeysAndStyles(t *testing.T) {
	btns := []modalBtn{{label: "Delete", danger: true, def: true}, {label: "Cancel", cancel: true}}
	if d := modalDefault(btns); d != 1 {
		t.Fatalf("default %d, want the cancel button", d)
	}
	// A danger button marked enter is the default and keeps the Error look.
	forced := []modalBtn{{label: "Replace", danger: true, def: true, enter: true}, {label: "Cancel", cancel: true}}
	if d := modalDefault(forced); d != 0 {
		t.Fatalf("enter-marked danger default %d, want 0", d)
	}
	if v := modalVariant(forced, 0, 0); v != kit.Danger {
		t.Fatalf("enter-marked danger variant %v", v)
	}
	if v := modalVariant(btns, 0, 1); v != kit.Danger {
		t.Fatalf("danger variant %v", v)
	}
	if v := modalVariant(btns, 1, 1); v != kit.Primary {
		t.Fatalf("default variant %v", v)
	}
	if v := modalVariant([]modalBtn{{label: "Save", def: true}, {label: "Later"}}, 1, 0); v != kit.Secondary {
		t.Fatalf("other variant %v", v)
	}

	h := quietHarness(t)
	deleted, saved := 0, 0
	h.s.showModal("Delete", "Delete main.asm for good?",
		modalBtn{label: "Delete", danger: true, act: func() { deleted++ }},
		modalBtn{label: "Cancel", def: true, cancel: true})
	h.frame()
	h.press(key.NameReturn, 0)
	if deleted != 0 || h.s.modal != nil {
		t.Fatalf("Enter: deleted %d, modal %v", deleted, h.s.modal != nil)
	}
	h.s.showModal("Unsaved", "Save the changes?",
		modalBtn{label: "Save", def: true, act: func() { saved++ }},
		modalBtn{label: "Don't Save", danger: true, act: func() { deleted++ }},
		modalBtn{label: "Cancel", cancel: true})
	h.frame()
	h.press(key.NameEscape, 0)
	if saved != 0 || deleted != 0 || h.s.modal != nil {
		t.Fatalf("Escape: saved %d deleted %d", saved, deleted)
	}
	h.s.showModal("Unsaved", "Save the changes?",
		modalBtn{label: "Save", def: true, act: func() { saved++ }},
		modalBtn{label: "Don't Save", danger: true, act: func() { deleted++ }},
		modalBtn{label: "Cancel", cancel: true})
	h.frame()
	h.press(key.NameTab, 0)
	h.press(key.NameReturn, 0) // Tab moved to Don't Save: Enter presses the focused button
	if deleted != 1 || saved != 0 {
		t.Fatalf("Tab, Enter: saved %d deleted %d", saved, deleted)
	}
}

// The danger fill keeps its label readable in every theme.
func TestDangerButtonContrast(t *testing.T) {
	defer theme.Use(nil)
	for _, th := range theme.All() {
		theme.Use(th)
		for _, l := range []kit.Look{{Variant: kit.Danger}, {Variant: kit.Danger, Hover: true}, {Variant: kit.Danger, Pressed: true}} {
			bg, fg, _ := kit.Colors(l)
			if c := theme.Contrast(bg, fg); c < 4.5 {
				t.Errorf("%s %+v: contrast %.2f", th.ID, l, c)
			}
		}
	}
}

// The first time the Vim mode is turned on a toast says which keys moved; the
// second time it is quiet.
func TestVimFirstUseNotice(t *testing.T) {
	h := findHarness(t, nil)
	h.s.setVim(true, false) // from the settings file: no notice
	if h.s.toastByKey("vim-notice") != nil {
		t.Fatal("notice for a loaded setting")
	}
	h.s.setVim(false, false)
	h.s.setVim(true, true)
	n := h.s.toastByKey("vim-notice")
	if n == nil || len(n.acts) != 1 || !h.s.sess.VimNoticeShown {
		t.Fatalf("toast %v shown %v", n, h.s.sess.VimNoticeShown)
	}
	h.s.dropToastKey("vim-notice")
	h.s.setVim(false, true)
	h.s.setVim(true, true)
	if h.s.toastByKey("vim-notice") != nil {
		t.Fatal("the notice came twice")
	}
}

// The panel a failed build opened closes after the next clean build; a panel
// the user opened or touched stays.
func TestProblemsPanelClosesAfterCleanBuildOnlyWhenOpenedByIt(t *testing.T) {
	r := newUXBarRig(t, "en")
	s := r.s
	s.setGuide(false, false)
	build := func(fail bool, want ide.Kind) {
		r.setFail(fail)
		s.disp.Do(ide.CmdBuild)
		r.waitFor("build", func() bool { return s.ctl.Status().Kind == want && !s.ctl.Status().Busy })
		r.settle(2)
	}
	build(true, ide.KindBuildFailed)
	if !s.panel.visible || !s.panel.auto {
		t.Fatalf("panel %v auto %v after a failed build", s.panel.visible, s.panel.auto)
	}
	build(false, ide.KindBuilt)
	if s.panel.visible {
		t.Fatal("the panel the failed build opened stays after a clean build")
	}
	// The user takes the panel over: it stays.
	build(true, ide.KindBuildFailed)
	s.openProblems()
	build(false, ide.KindBuilt)
	if !s.panel.visible {
		t.Fatal("a panel the user used was closed")
	}
	// A panel the user opened before the failure stays too.
	s.panel.visible = true
	build(true, ide.KindBuildFailed)
	if s.panel.auto {
		t.Fatal("an open panel was marked automatic")
	}
	build(false, ide.KindBuilt)
	if !s.panel.visible {
		t.Fatal("a manually opened panel was closed")
	}
}

// The keyboard never starts on a destructive action (B21-P3): Focus
// Notifications picks the primary one, and a toast with only a danger action
// starts on its close button.
func TestToastFocusAvoidsDanger(t *testing.T) {
	h := quietHarness(t)
	ran := ""
	h.s.notify(notice{kind: toastWarning, sticky: true, text: "changed outside", acts: []toastAct{
		{label: "Reload (lose my edits)", danger: true, act: func() { ran = "reload" }},
		{label: "Keep mine", primary: true, act: func() { ran = "keep" }},
	}})
	h.frame()
	h.s.disp.Do(ide.CmdNotifyFocus)
	h.frame()
	h.frame()
	h.press(key.NameReturn, 0)
	if ran != "keep" {
		t.Fatalf("Enter ran %q, want keep", ran)
	}

	ran = ""
	h.s.notify(notice{kind: toastWarning, sticky: true, text: "only danger", acts: []toastAct{
		{label: "Discard", danger: true, act: func() { ran = "discard" }},
	}})
	h.frame()
	h.s.disp.Do(ide.CmdNotifyFocus)
	h.frame()
	h.frame()
	h.press(key.NameReturn, 0)
	if ran != "" {
		t.Fatalf("Enter ran %q on a danger-only toast", ran)
	}
}

// Focus Notifications with a dialog open says why it does nothing (B21-N3).
func TestFocusNotificationsWithDialog(t *testing.T) {
	h := quietHarness(t)
	h.s.notify(notice{kind: toastError, text: "Build failed"})
	h.frame()
	h.s.openExamples()
	h.frame()
	h.s.status = ""
	h.s.disp.Do(ide.CmdNotifyFocus)
	if h.s.status != h.s.tr.T("status_close_dialog_first") || h.s.toasts.focusReq {
		t.Fatalf("status %q focusReq %v", h.s.status, h.s.toasts.focusReq)
	}
}

// A long toast text wraps whole and the toast grows; the next step at the
// end of the sentence is never cut (B21-N2).
func TestToastTextNeverCut(t *testing.T) {
	h := quietHarness(t)
	h.size = image.Pt(600, 760)
	text := "Ultimate failed: nothing accepted the connection at this address. Check that the device is switched on and that the address and port in Settings, under Real hardware, are right."
	h.s.notify(notice{kind: toastError, text: text})
	h.frame()
	h.frame()
	got := strings.Join(h.s.toasts.list[0].lines, " ")
	if !strings.HasSuffix(got, "are right.") || strings.Contains(got, "…") {
		t.Fatalf("text cut: %q", got)
	}
}

// With a dialog open the stack does not cover its box, at 600 px too
// (B21-P2).
func TestToastsClearOfDialogs(t *testing.T) {
	for _, size := range []image.Point{{600, 700}, {600, 760}, {1000, 700}} {
		for _, name := range []string{"examples", "settings", "modal"} {
			h := quietHarness(t)
			h.size = size
			h.s.notify(notice{kind: toastError, text: "Ultimate failed: nothing accepted the connection at this address. Check the device.",
				acts: []toastAct{{label: "Test connection", primary: true}}})
			switch name {
			case "examples":
				h.s.openExamples()
			case "settings":
				h.s.runCommand(ide.CmdSettingsOpen)
			case "modal":
				h.s.showModal("Title", "A question?", modalBtn{label: "Yes", def: true}, modalBtn{label: "No", cancel: true})
			}
			for range 4 {
				h.frame()
			}
			u := &h.s.toasts
			if u.dlgUsed.Empty() {
				t.Fatalf("%s %v: no dialog box seen", name, size)
			}
			if u.rect.Overlaps(u.dlgUsed) {
				t.Errorf("%s %v: stack %v covers the dialog %v", name, size, u.rect, u.dlgUsed)
			}
		}
	}
}
