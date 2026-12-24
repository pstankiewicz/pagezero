package ui

import (
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
)

// Progress of long operations. The window asks the places that run work in
// the background what runs now (a build or an emulator start, a Git
// network job, a tool install, the HVSC index) once per frame; nothing
// keeps a list that could go stale. The status bar shows the work: the
// build and the start in its left part, other work in a part of its own,
// with a spinner that turns only while the work runs, or the percentage
// when the size is known (downloads). Work that runs longer than
// taskToastAfter also gets a toast with its progress bar and a Cancel
// button where the work can be cancelled; the toast closes when the work
// ends.

// task is a running operation.
type task struct {
	id     string
	label  string
	frac   float64 // 0 to 1; negative when the amount of work is not known
	cancel func()  // nil: it cannot be cancelled
}

// taskToastAfter is how long work runs before it gets a toast.
var taskToastAfter = 2 * time.Second

// progUI follows the running tasks between frames.
type progUI struct {
	since     map[string]time.Time // when each running task was first seen
	dismissed map[string]bool      // the user closed its toast for this run
}

// tasks returns the running operations; nil (no allocation) when none.
func (s *state) tasks() []task {
	var out []task
	st := s.ctl.Status()
	if st.Busy && s.gt.rec == nil && !s.dbgStatus.Active {
		label := s.tr.T("sb_working")
		switch st.Kind {
		case ide.KindBuilding:
			label = s.tr.TF("sb_building", map[string]any{"Name": st.Target})
		case ide.KindLaunching:
			label = s.tr.TF("sb_starting", map[string]any{"Emulator": emulatorName(s.machineProfile())})
		}
		out = append(out, task{id: "ctl", label: label, frac: -1, cancel: func() { s.disp.Do(ide.CmdStop) }})
	}
	if name, net := s.gitBusy(); name != "" && net {
		out = append(out, task{id: "git", label: s.tr.TF("task_git", map[string]any{"Op": name}), frac: -1, cancel: s.gitCancel})
	}
	if x := &s.xt; x.busy {
		t := task{id: "tools", label: x.note, frac: -1}
		if n, total := x.log.Bytes(); total > 0 {
			t.frac = float64(n) / float64(total)
		}
		if c := x.cancel; c != nil {
			t.cancel = c
		}
		out = append(out, t)
	}
	if c := &s.pcmp; c.running {
		done, total := c.done.Load(), c.total.Load()
		t := task{id: "packcmp", label: s.tr.TF("task_packcmp", map[string]any{"Name": c.name()}), frac: -1, cancel: c.stop}
		if total > 0 {
			t.frac = float64(done) / float64(total)
		}
		out = append(out, t)
	}
	if a := &s.anim; a.running {
		frac := -1.0
		if a.totalMs > 0 {
			frac = min(float64(a.elapsedMs.Load())/float64(a.totalMs), 1)
		}
		out = append(out, task{id: "capture", label: s.tr.TF("task_capture", map[string]any{"Frames": s.animFrames(int(a.frames.Load()))}), frac: frac, cancel: s.askAnimCancel})
	}
	if h := &s.sid.hv; h.state == hvscBuilding {
		out = append(out, task{id: "hvsc", label: s.tr.TF("sid_hv_indexing", map[string]any{"N": h.progress.Load()}), frac: -1, cancel: s.hvscRelease})
	}
	return out
}

// taskFrac is the progress of the task with the id (negative: not known).
func (s *state) taskFrac(id string) float64 {
	for _, t := range s.tasks() {
		if t.id == id {
			return t.frac
		}
	}
	return -1
}

// taskText is the label of a task with its percentage when known.
func (s *state) taskText(t task) string {
	if t.frac < 0 {
		return t.label
	}
	return t.label + " " + strconv.Itoa(int(min(t.frac, 1)*100)) + " %"
}

// taskSeg is the status bar's part for work other than the build and the
// start, which the left part shows; ok is false when none runs.
func (s *state) taskSeg(ts []task) (sbSeg, bool) {
	for _, t := range ts {
		if t.id == "ctl" {
			continue
		}
		g := sbSeg{id: "task", icon: icons.LoaderCircle, iconCol: tok().Accent, spin: true, text: s.taskText(t)}
		if t.cancel != nil {
			g.tip, g.act = s.tr.T("task_cancel_tip"), t.cancel
		}
		return g, true
	}
	return sbSeg{}, false
}

// toastFrame keeps the toasts that follow state: the progress of long
// work and the hint of the next step.
func (s *state) toastFrame(gtx layout.Context) {
	s.toasts.inFrame = true
	defer func() { s.toasts.inFrame = false }()
	p := &s.prog
	ts := s.tasks()
	if len(ts) == 0 && len(p.since) == 0 {
		s.hintToast()
		return
	}
	if p.since == nil {
		p.since, p.dismissed = map[string]time.Time{}, map[string]bool{}
	}
	now := gtx.Now
	for id := range p.since {
		running := false
		for _, t := range ts {
			running = running || t.id == id
		}
		if !running {
			delete(p.since, id)
			delete(p.dismissed, id)
			s.dropToastKey("task:" + id)
		}
	}
	for _, t := range ts {
		since, ok := p.since[t.id]
		if !ok {
			p.since[t.id] = now
			since = now
		}
		key := "task:" + t.id
		cur := s.toastByKey(key)
		if cur != nil {
			cur.text = s.taskText(t)
			continue
		}
		if p.dismissed[t.id] {
			continue
		}
		if wait := since.Add(taskToastAfter).Sub(now); wait > 0 {
			gtx.Execute(op.InvalidateCmd{At: now.Add(wait)})
			continue
		}
		id := t.id
		n := notice{kind: toastInfo, key: key, text: s.taskText(t), task: id, sticky: true,
			onClose: func() { p.dismissed[id] = true }}
		if c := t.cancel; c != nil {
			n.acts = []toastAct{{label: s.tr.T("btn_cancel"), act: c}}
		}
		s.notify(n)
	}
	s.hintToast()
}

// hintToast shows the hint of the next step as a toast with "Don't show
// again"; closing it skips the hint.
func (s *state) hintToast() {
	e := s.guideInit()
	id, ok := e.Current()
	cur := s.toastByKey("hint")
	if ok && (s.startScreenOn() || s.tut.run != nil) {
		// The start screen and a running tutorial give the instructions.
		ok = false
	}
	if ok && (s.dialogOpen() || s.gp.visible) {
		// A dialog or the Git panel has the user's attention; a hint about
		// the editor would be noise there. It comes back afterwards.
		ok = false
	}
	if !ok {
		if cur != nil {
			s.dropToastKey("hint")
		}
		return
	}
	if cur != nil && cur.hint == id && cur.hintTr == s.tr {
		return
	}
	n := notice{kind: toastInfo, key: "hint", text: s.guideText(id), sticky: true, icon: icons.CircleHelp, hint: id, hintTr: s.tr,
		onClose: func() { s.guideInit().Skip(id) }}
	if label, act := s.hintAction(id); label != "" {
		n.acts = append(n.acts, toastAct{label: label, act: act, primary: true})
	}
	n.acts = append(n.acts, toastAct{label: s.tr.T("guide_never"), act: func() {
		s.guideInit().Never(id)
		s.sess.GuideDone = s.gd.eng.Done()
		s.touch()
	}})
	s.notify(n)
}
