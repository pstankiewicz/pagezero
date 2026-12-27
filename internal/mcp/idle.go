package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// idleCheck is how often Serve looks at the idle time; tests shorten it.
var idleCheck = 5 * time.Second

// touch records that a tool call began or ended: the idle time counts from
// the last one.
func (s *Server) touch() { s.lastCall.Store(time.Now().UnixNano()) }

// watchIdle closes the emulator this server started when no tool call came
// for cfg.IdleTimeout. It ends with ctx. Only the emulator of this server's
// own controller is closed (never a VICE the user started), and a call in
// progress, or a tool that holds the one-at-a-time slot, defers it.
func (s *Server) watchIdle(ctx context.Context) {
	d := s.cfg.IdleTimeout
	if d <= 0 {
		return
	}
	s.touch()
	every := min(idleCheck, d)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if s.pending.Load() > 0 || time.Since(time.Unix(0, s.lastCall.Load())) < d {
			continue
		}
		select {
		case s.sem <- struct{}{}: // no tool is running or starting
		default:
			continue
		}
		s.closeIdle()
		<-s.sem
		s.touch() // look again after another full period, not at once
	}
}

// closeIdle ends the emulator and the profile of this server, as stop does.
func (s *Server) closeIdle() {
	s.cmu.Lock()
	ctl := s.ctl
	s.cmu.Unlock()
	if ctl == nil {
		return
	}
	st := ctl.Status()
	if !st.Running && !st.Busy {
		return
	}
	s.viceProfDrop()
	s.disarmReady()
	s.cmu.Lock()
	s.gate, s.gateOpen, s.gateHead, s.warpOn = false, false, nil, false
	s.cmu.Unlock()
	s.noteEnd(endedByIdle)
	ctl.Stop()
	fmt.Fprintf(s.cfg.Stderr, "pagezero mcp: closed the emulator after %s without a call\n", s.cfg.IdleTimeout)
}

// Limits of the vice_log tool.
const (
	maxLogLines = 200
	maxLogBytes = 32 << 10
)

var toolViceLog = &tool{
	name: "vice_log", title: "Output of the emulator", readOnly: true,
	description: "The tail of what the emulator printed on its standard output and error (up to 200 lines, 32 KiB): VICE's own " +
		"errors and warnings, such as \"Cannot initialize SID engine\". It is of the last emulator this server started, " +
		"also after it ended. Empty when VICE printed nothing.",
	schema: obj(map[string]any{
		"lines": intProp("How many of the last lines to give. Default 200 (the most).", 1, maxLogLines),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		a := struct {
			Lines int `json:"lines"`
		}{Lines: maxLogLines}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Lines < 1 || a.Lines > maxLogLines {
			return errResult("lines must be from 1 to 200.")
		}
		if r := s.trust(); r != nil {
			return r
		}
		ctl := s.controller()
		raw, ok := ctl.EmulatorOutput()
		if !ok {
			return okResult(map[string]any{"available": false, "message": "No emulator was started by this server yet. Call run first."})
		}
		text, cut := tailLog(raw, a.Lines)
		out := map[string]any{"available": true, "running": ctl.Status().Running, "log": text, "truncated": cut}
		if strings.Contains(raw, "SID engine") {
			out["hint"] = "VICE could not open its sound device. Run with sound false to start VICE without one (the SID then stops, so SID random " +
				"numbers return constants), or close other programs that hold the audio device, or set PageZero's VICE sound device to None."
		}
		return okResult(out)
	},
}

// tailLog makes the text of an emulator log safe to show: valid UTF-8, no
// control characters but the line break and the tab, at most max lines and
// maxLogBytes bytes of the end. cut says that something was dropped.
func tailLog(raw string, max int) (string, bool) {
	cut := false
	if len(raw) > maxLogBytes {
		raw, cut = raw[len(raw)-maxLogBytes:], true
		for len(raw) > 0 && !utf8.RuneStart(raw[0]) {
			raw = raw[1:]
		}
	}
	var b strings.Builder
	for _, r := range strings.ToValidUTF8(raw, "?") {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\r':
		case r < 0x20 || r == 0x7f:
			b.WriteByte('?')
		default:
			b.WriteRune(r)
		}
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if len(lines) > max {
		lines, cut = lines[len(lines)-max:], true
	}
	return strings.Join(lines, "\n"), cut
}
