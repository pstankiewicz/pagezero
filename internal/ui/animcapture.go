package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/animcap"
	"pagezero/internal/c64/screen"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// Record Animation (Debug > Frame Capture > Record Animation…): grabs the
// screen of the running program for a few seconds and writes an animated GIF
// or a PNG sequence. A question asks for the length, the rate, the format
// and the border; the recording then runs in the background, with progress
// in the status bar and a Cancel button (which throws the recording away).
// Stop Recording ends it early and keeps what was captured. All of the work
// is in package animcap; this file is the command, the question and the
// messages. Nothing runs, and nothing polls, while no recording is going.

// animSeconds are the lengths the question offers (1 to 30 seconds).
var animSeconds = []int{1, 2, 3, 5, 10, 15, 20, 30}

// animRates are the frame rates offered on a PAL and an NTSC machine.
var (
	animRatesPAL  = []int{50, 25, 10}
	animRatesNTSC = []int{60, 30, 10}
)

// animChoice is what the question picked, kept for the next time.
type animChoice struct {
	secs, rate, format, border int // indices into the lists
}

// animState is the state of a recording.
type animState struct {
	running   bool
	cancel    context.CancelFunc
	stop      chan struct{}
	stopOnce  *sync.Once
	frames    atomic.Int32
	elapsedMs atomic.Int64
	totalMs   int64
	last      animChoice
}

// endEarly ends the recording and keeps what it has.
func (a *animState) endEarly() {
	if a.running && a.stop != nil {
		a.stopOnce.Do(func() { close(a.stop) })
	}
}

// discard ends the recording and throws it away.
func (a *animState) discard() {
	if a.cancel != nil {
		a.cancel()
	}
}

// askAnimCancel is the Cancel of the status bar and the toast while a
// recording runs. A recording cannot be repeated exactly, so it asks first
// (ux-principles 4.1); the recording goes on while the question is open.
func (s *state) askAnimCancel() {
	if !s.anim.running {
		return
	}
	s.showModal(s.tr.T("cap_cancel_title"), s.tr.T("cap_cancel_msg"),
		modalBtn{label: s.tr.T("cap_cancel_keep"), def: true, cancel: true},
		modalBtn{label: s.tr.T("cap_cancel_save"), act: s.stopAnimCapture},
		modalBtn{label: s.tr.T("cap_cancel_discard"), danger: true, act: s.anim.discard})
}

func (s *state) registerAnimCapture() {
	s.anim.last = animChoice{secs: 3, rate: 1}
	s.disp.On(ide.CmdRecordCapture, s.askAnimCapture)
	s.disp.On(ide.CmdStopCapture, s.stopAnimCapture)
}

// animWhy says why a recording cannot start now: the why key of cmdState
// and the text for the user. Both are empty when it can.
func (s *state) animWhy() (key, msg string) {
	d := s.ctl.Debug()
	switch {
	case s.anim.running:
		return whyGeneric, s.tr.T("cap_why_running")
	case d == nil || !s.dbgStatus.Active:
		return whySession, s.tr.T("cap_why_session")
	case !animMachine(s.machineProfile().ID) || !d.CanGrabScreen():
		return whyGeneric, s.tr.T("cap_why_machine")
	case s.dbgStatus.State != debugger.Running:
		return whyGeneric, s.tr.T("cap_why_stopped")
	}
	return "", ""
}

// animMachine says the machine's screen is made of the 16 colours of the
// VIC-II, which the palette of the recording has. The VIC-20 and the Plus/4
// have other colours; they are not offered.
func animMachine(id string) bool { return id == "c64" || id == "c128" }

func (s *state) animRates() []int {
	if s.dbgStatus.Timing.Name == "NTSC" {
		return animRatesNTSC
	}
	return animRatesPAL
}

// askAnimCapture opens the question.
func (s *state) askAnimCapture() {
	if key, msg := s.animWhy(); key != "" {
		s.status = msg
		return
	}
	s.showAnimQuestion()
}

// showAnimQuestion builds the question (length, rate, format, border).
func (s *state) showAnimQuestion() {
	last, rates := s.anim.last, s.animRates()
	secs := &modalOpt{label: s.tr.T("cap_opt_length"), sel: min(last.secs, len(animSeconds)-1)}
	for _, n := range animSeconds {
		secs.choices = append(secs.choices, s.tr.TF("cap_secs", map[string]any{"N": n}))
	}
	rate := &modalOpt{label: s.tr.T("cap_opt_rate"), sel: min(last.rate, len(rates)-1)}
	for _, n := range rates {
		rate.choices = append(rate.choices, s.tr.TF("cap_fps", map[string]any{"N": n}))
	}
	format := &modalOpt{label: s.tr.T("cap_opt_format"), choices: []string{s.tr.T("cap_fmt_gif"), s.tr.T("cap_fmt_png")}, sel: min(last.format, 1)}
	border := &modalOpt{label: s.tr.T("cap_opt_border"), choices: []string{s.tr.T("cap_border_keep"), s.tr.T("cap_border_crop")}, sel: min(last.border, 1)}
	s.showModalOpts(s.tr.T("cap_title"), s.tr.T("cap_msg"), []*modalOpt{secs, rate, format, border},
		modalBtn{label: s.tr.T("cap_record"), def: true, act: func() {
			c := animChoice{secs: secs.sel, rate: rate.sel, format: format.sel, border: border.sel}
			s.anim.last = c
			s.chooseAnimTarget(animcap.Options{
				Format:   animcap.Format(c.format),
				FPS:      rates[min(c.rate, len(rates)-1)],
				Duration: time.Duration(animSeconds[min(c.secs, len(animSeconds)-1)]) * time.Second,
				Crop:     c.border == 1,
				Palette:  &screen.Pepto,
			})
		}},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// animStamp is the time part of the name of a recording.
func animStamp(t time.Time) string { return t.Format("20060102-150405") }

// chooseAnimTarget finds where the recording goes: build/captures in the
// project, else a place the user picks, and starts it.
func (s *state) chooseAnimTarget(o animcap.Options) {
	if p := s.ws.Project; p != nil && s.wsLoaded {
		dir, err := p.Resolve("build/captures")
		if err != nil {
			s.status = s.tr.T("cap_err_dir")
			return
		}
		name := "capture-" + animStamp(time.Now())
		if o.Format == animcap.GIF {
			o.Out = filepath.Join(dir, name+".gif")
		} else {
			o.Out, o.Prefix = filepath.Join(dir, name), "frame"
		}
		s.startAnimCapture(o)
		return
	}
	name := "capture-" + animStamp(time.Now())
	if o.Format == animcap.GIF {
		name += ".gif"
	}
	s.ask1(func() (string, error) {
		if s.dlg.saveFile == nil {
			return "", errors.New("no dialog")
		}
		return s.dlg.saveFile(name)
	}, func(p string) {
		s.startAnimCapture(animTargetAt(o, filepath.Clean(p)))
	})
}

// animTargetAt sets where a recording goes from the path a save dialog gave
// (which may have made an empty file there): a GIF is that file with the
// .gif ending, a PNG sequence is the folder next to it named "<name>-frames".
func animTargetAt(o animcap.Options, p string) animcap.Options {
	empty := false
	if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Size() == 0 {
		empty = true
	}
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	if o.Format == animcap.GIF {
		out := p
		if !strings.EqualFold(ext, ".gif") {
			out = p + ".gif"
			if empty {
				_ = os.Remove(p)
			}
		}
		o.Out = out
		return o
	}
	if empty {
		_ = os.Remove(p)
	}
	dir := stem + "-frames"
	for i := 2; dirOrFileExists(dir); i++ {
		dir = stem + "-frames-" + strconv.Itoa(i)
	}
	o.Out, o.Prefix = dir, filepath.Base(stem)
	return o
}

func dirOrFileExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// startAnimCapture runs the recording in the background.
func (s *state) startAnimCapture(o animcap.Options) {
	d := s.ctl.Debug()
	if key, msg := s.animWhy(); key != "" || d == nil {
		if msg != "" {
			s.status = msg
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &s.anim
	a.running, a.cancel = true, cancel
	a.stop, a.stopOnce = make(chan struct{}), new(sync.Once)
	a.frames.Store(0)
	a.elapsedMs.Store(0)
	a.totalMs = o.Duration.Milliseconds()
	stop, wake := a.stop, s.wake
	s.status = s.tr.TF("cap_started", map[string]any{"Secs": int(o.Duration / time.Second)})
	s.bg(func() func() {
		var lastWake time.Time
		res, err := animcap.Record(ctx, o, d.GrabScreen, stop, func(frames int, el time.Duration) {
			a.frames.Store(int32(frames))
			a.elapsedMs.Store(el.Milliseconds())
			if wake != nil && time.Since(lastWake) >= 200*time.Millisecond {
				lastWake = time.Now()
				wake()
			}
		})
		return func() {
			cancel()
			a.running, a.cancel, a.stop = false, nil, nil
			s.animDone(o, res, err)
		}
	})
}

// stopAnimCapture ends the recording early; it is written as far as it got.
func (s *state) stopAnimCapture() {
	if !s.anim.running {
		s.status = s.tr.T("cap_why_not_running")
		return
	}
	s.anim.endEarly()
	s.status = s.tr.T("cap_stopping")
}

// bytesText is "N bytes" with the right plural form in both languages.
func (s *state) bytesText(n int) string {
	return s.plural("bytes", n)
}

// animFrames is "N frames" with the right Polish plural form.
func (s *state) animFrames(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("cap_frames_one", d)
	case 1:
		return s.tr.TF("cap_frames_few", d)
	}
	return s.tr.TF("cap_frames_many", d)
}

// sizeText is a file size in KB or MB (the units are the same in every
// language).
func sizeText(n int64) string {
	switch {
	case n >= 10<<20:
		return strconv.FormatInt(n>>20, 10) + " MB"
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return strconv.FormatInt((n+1023)>>10, 10) + " KB"
}

// animDone reports a finished recording: the status line, and a toast with
// "Show" where files were written.
func (s *state) animDone(o animcap.Options, res animcap.Result, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		s.status = s.tr.T("cap_cancelled")
		return
	case errors.Is(err, animcap.ErrNoFrames):
		s.status = s.tr.T("cap_no_frames")
	case err != nil:
		s.status = s.tr.TF("cap_failed", map[string]any{"Err": cutText(cleanToolText(s.osErrText(err)), 200)})
	}
	if err != nil {
		s.notify(notice{kind: toastError, key: "capture", text: s.status})
		return
	}
	fps := res.FPS()
	rate := fmt.Sprintf("%.0f", fps)
	if fps < 10 {
		rate = fmt.Sprintf("%.1f", fps)
	}
	data := map[string]any{
		"Name": filepath.Base(res.Path), "Frames": s.animFrames(res.Frames), "Secs": fmt.Sprintf("%.1f", res.Elapsed.Seconds()),
		"FPS": rate, "Size": sizeText(res.Bytes), "Wanted": o.FPS,
	}
	msg := s.tr.TF("cap_done_gif", data)
	if o.Format == animcap.PNGSeq {
		msg = s.tr.TF("cap_done_png", data)
	}
	switch res.End {
	case animcap.EndSize:
		msg += " " + s.tr.TF("cap_end_size", map[string]any{"MB": animcap.MaxBytes >> 20})
	case animcap.EndPixels, animcap.EndFrames:
		msg += " " + s.tr.T("cap_end_pixels")
	case animcap.EndGrabError:
		msg += " " + s.tr.T("cap_end_grab")
	}
	if fps > 0 && fps < 0.85*float64(o.FPS) && res.End != animcap.EndGrabError {
		msg += " " + s.tr.TF("cap_note_slow", data)
	}
	s.status = msg
	path := res.Path
	s.notify(notice{kind: toastSuccess, key: "capture", text: msg,
		acts: []toastAct{{label: s.tr.T("cap_show"), primary: true, act: func() { s.revealPath(path) }}}})
}
