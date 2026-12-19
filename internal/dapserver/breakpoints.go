package dapserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/vice/binmon"
)

// maxBreakpoints bounds the breakpoints one request may set.
const maxBreakpoints = 1000

// sourcePath turns the absolute path of a client into a path relative to the
// project folder. A path outside the folder is refused, and so is anything
// the project's path rules do not allow.
func sourcePath(root, abs string) (string, error) {
	if abs == "" || len(abs) > 4096 {
		return "", errors.New("the source has no usable path")
	}
	p := projectOf(root)
	rel, ok := p.Rel(abs)
	if !ok {
		return "", fmt.Errorf("the file %s is outside the project folder, so it cannot have breakpoints", quoteShort(abs))
	}
	if err := checkRel(rel); err != nil {
		return "", fmt.Errorf("the file %s is not a valid project path: %v", quoteShort(abs), err)
	}
	return rel, nil
}

// absPath is the absolute path of a project-relative file, for the client.
func absPath(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

type srcBP struct {
	Line         int    `json:"line"`
	Condition    string `json:"condition"`
	HitCondition string `json:"hitCondition"`
	LogMessage   string `json:"logMessage"`
}

// parseHit reads a hit condition as an ignore count: "5", "== 5" and ">= 5"
// stop at the fifth hit and after; "> 5" skips five.
func parseHit(text string) (int, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0, nil
	}
	skip := 1
	switch {
	case strings.HasPrefix(t, ">="):
		t = t[2:]
	case strings.HasPrefix(t, "=="):
		t = t[2:]
	case strings.HasPrefix(t, ">"):
		t, skip = t[1:], 0
	case strings.HasPrefix(t, "="):
		t = t[1:]
	}
	n, err := strconv.Atoi(strings.TrimSpace(t))
	if err != nil || n < 0 || n > 1<<20 {
		return 0, fmt.Errorf("the hit condition %s is not a count (use 5, == 5, >= 5 or > 5)", quoteShort(text))
	}
	if n >= skip {
		return n - skip, nil
	}
	return 0, nil
}

// settingsOf validates what the client wants for one breakpoint: the ignore
// count, the condition and the log template, or the reason it cannot be had.
func settingsOf(b srcBP) (ignore int, cond, log string, err error) {
	if ignore, err = parseHit(b.HitCondition); err != nil {
		return
	}
	if cond, err = binmon.ValidateCondition(b.Condition); err != nil {
		return 0, "", "", fmt.Errorf("the condition cannot be used: %v", err)
	}
	if len(b.LogMessage) > 200 {
		return 0, "", "", errors.New("the log message is longer than 200 characters")
	}
	if err := debugger.ValidateLogTemplate(b.LogMessage); err != nil {
		return 0, "", "", fmt.Errorf("the log message cannot be used: %v", err)
	}
	return ignore, cond, b.LogMessage, nil
}

func (s *Server) setBreakpoints(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		Breakpoints []srcBP `json:"breakpoints"`
		Lines       []int   `json:"lines"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad setBreakpoints arguments")
	}
	ses := s.session()
	if ses == nil {
		return result{}, errors.New("launch first: breakpoints are set after the launch request")
	}
	if len(a.Breakpoints) == 0 {
		for _, l := range a.Lines { // the older form
			a.Breakpoints = append(a.Breakpoints, srcBP{Line: l})
		}
	}
	if len(a.Breakpoints) > maxBreakpoints {
		return result{}, errors.New("too many breakpoints in one request")
	}
	file, err := sourcePath(ses.root, a.Source.Path)
	if err != nil {
		return result{}, err
	}
	ctl := s.controller()
	bps := &ctl.Breakpoints
	want := map[int]bool{}
	for _, b := range a.Breakpoints {
		l := b.Line - s.lineBase + 1
		if l < 1 || l > 1<<24 {
			return result{}, errors.New("a breakpoint has no valid line")
		}
		want[l] = true
	}
	for _, b := range bps.List() {
		if !b.ByAddr && b.File == file && !want[b.Line] {
			bps.Remove(file, b.Line)
		}
	}
	out := make([]any, 0, len(a.Breakpoints))
	for _, b := range a.Breakpoints {
		line := b.Line - s.lineBase + 1
		ignore, cond, logm, serr := settingsOf(b)
		if _, ok := bps.Get(file, line); !ok {
			bps.Toggle(file, line)
		}
		if serr != nil {
			// The breakpoint stays, unverified with the reason, and is not set
			// (disabled), whatever the setting that cannot be used.
			ignore, cond, logm = 0, "", ""
			if _, cerr := binmon.ValidateCondition(b.Condition); cerr != nil {
				// A refused condition or log template also stays on the
				// breakpoint, as in the IDE window: the debugger refuses it
				// and the breakpoint keeps the message.
				cond = strings.TrimSpace(b.Condition)
			}
			if debugger.ValidateLogTemplate(b.LogMessage) != nil {
				logm = b.LogMessage
			}
		}
		bps.Update(file, line, func(x *ide.Breakpoint) {
			x.Ignore, x.Condition, x.Log, x.Disabled = ignore, cond, logm, serr != nil
		})
		cur, _ := bps.Get(file, line)
		ses.setNote(cur.ID, serr)
		out = append(out, s.breakpointBody(ses, cur, serr))
	}
	ctl.BreakpointsChanged()
	return result{body: map[string]any{"breakpoints": out}}, nil
}

// breakpointBody describes a breakpoint for the client.
func (s *Server) breakpointBody(ses *session, b ide.Breakpoint, problem error) map[string]any {
	m := map[string]any{"id": b.ID}
	if problem == nil {
		problem = ses.note(b.ID) // what the client asked for and could not have
	}
	verified := ses.built.Load() && b.Resolved && b.Err == ""
	msg := ""
	switch {
	case problem != nil:
		verified, msg = false, problem.Error()
	case b.Err != "":
		msg = b.Err
	case !ses.built.Load():
		msg = "The breakpoint becomes active when the program is built and started."
	case !b.Resolved:
		msg = "There is no code on this line."
	}
	if b.ByAddr {
		verified = problem == nil && b.Err == ""
		m["instructionReference"] = fmt.Sprintf("0x%04X", b.Line)
	} else {
		m["line"] = b.Line + s.lineBase - 1
		m["source"] = map[string]any{"path": absPath(ses.root, b.File), "name": filepath.Base(b.File)}
	}
	m["verified"] = verified
	if msg != "" && !verified {
		m["message"] = msg
	}
	return m
}

// reportBreakpoints sends the breakpoints with their state after the build:
// the client had them unverified until then. It notes in seen the refusal each
// event carried, so a refusal that comes after this is reported by
// reportRefusals; seeding seen later, from a second look at the store, would
// swallow a refusal that arrived in between.
func (s *Server) reportBreakpoints(ctl *ide.Controller, ses *session, seen map[int]string) {
	for _, b := range ctl.Breakpoints.List() {
		seen[b.ID] = b.Err
		s.out.event("breakpoint", map[string]any{"reason": "changed", "breakpoint": s.breakpointBody(ses, b, nil)})
	}
}

// reportRefusals sends a breakpoint event for each breakpoint whose refusal
// by the debugger changed since it was last told: a setting that VICE refused
// after the request was answered leaves the breakpoint unverified, and a
// corrected one verified again.
func (s *Server) reportRefusals(ctl *ide.Controller, ses *session, seen map[int]string) {
	for _, b := range ctl.Breakpoints.List() {
		if old, ok := seen[b.ID]; ok && old == b.Err {
			continue
		}
		seen[b.ID] = b.Err
		s.out.event("breakpoint", map[string]any{"reason": "changed", "breakpoint": s.breakpointBody(ses, b, nil)})
	}
}

func (s *Server) setInstructionBreakpoints(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		Breakpoints []struct {
			InstructionReference string `json:"instructionReference"`
			Offset               int    `json:"offset"`
			Condition            string `json:"condition"`
			HitCondition         string `json:"hitCondition"`
		} `json:"breakpoints"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad setInstructionBreakpoints arguments")
	}
	ses := s.session()
	if ses == nil {
		return result{}, errors.New("launch first: breakpoints are set after the launch request")
	}
	if len(a.Breakpoints) > maxBreakpoints {
		return result{}, errors.New("too many breakpoints in one request")
	}
	ctl := s.controller()
	bps := &ctl.Breakpoints
	d := ctl.Debug()
	type one struct {
		addr uint16
		err  error
	}
	var list []one
	want := map[uint16]bool{}
	for _, b := range a.Breakpoints {
		addr, err := s.parseRef(d, b.InstructionReference, b.Offset)
		list = append(list, one{addr, err})
		if err == nil {
			want[addr] = true
		}
	}
	for _, b := range bps.List() {
		if ad, ok := b.Address(); ok && !want[ad] {
			bps.ToggleAddr(ad)
		}
	}
	out := make([]any, 0, len(list))
	for i, o := range list {
		if o.err != nil {
			out = append(out, map[string]any{"verified": false, "message": o.err.Error()})
			continue
		}
		b := a.Breakpoints[i]
		ignore, cond, logm, serr := settingsOf(srcBP{Condition: b.Condition, HitCondition: b.HitCondition})
		if _, ok := bps.GetAddr(o.addr); !ok {
			bps.ToggleAddr(o.addr)
		}
		if serr != nil {
			ignore, cond = 0, ""
			if _, cerr := binmon.ValidateCondition(b.Condition); cerr != nil {
				cond = strings.TrimSpace(b.Condition)
			}
		}
		if cur, ok := bps.GetAddr(o.addr); ok {
			bps.UpdateID(cur.ID, func(x *ide.Breakpoint) {
				x.Ignore, x.Condition, x.Log, x.Disabled = ignore, cond, logm, serr != nil
			})
		}
		cur, _ := bps.GetAddr(o.addr)
		ses.setNote(cur.ID, serr)
		out = append(out, s.breakpointBody(ses, cur, serr))
	}
	ctl.BreakpointsChanged()
	return result{body: map[string]any{"breakpoints": out}}, nil
}
