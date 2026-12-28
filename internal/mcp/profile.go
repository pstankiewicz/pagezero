package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"pagezero/internal/basiccost"
	"pagezero/internal/cli"
	"pagezero/internal/emu"
	"pagezero/internal/ide"
	"pagezero/internal/profiler"
	"pagezero/internal/project"
)

// The profile tool: where a program spends its CPU time, as a flat list of
// routines (the project's own by name and line, the ROM's by the name of the
// documented ROM routine, PTRGET $B08B), and for a BASIC program the time
// per BASIC line mapped to the .bas or .sbas line. One profiler: the
// built-in emulator's counts (exact), or VICE's own profiler and the CURLIN
// sampler of basic_cost for a program running under the debugger.

const (
	profTopDefault = 30
	profTopMax     = 500
	profWaitMax    = 600 // seconds of a VICE measure
	profStateWait  = 10 * time.Second
)

// viceProfile is a VICE profile started by action "start".
type viceProfile struct {
	sampler *basiccost.Sampler // nil: no BASIC lines
	stop    chan struct{}
	done    chan struct{}
	at      time.Time
}

var profMu sync.Mutex // guards Server.vprof

var toolProfile = &tool{
	name: "profile", title: "Profile the program",
	description: "Measure where the program spends its CPU time: a flat list of routines with cycles, percent and calls (the " +
		"project's routines with file and line, ROM code named after its routine, e.g. PTRGET $B08B, CHRGET $0073), and for a " +
		"BASIC or structured BASIC target the time per BASIC line with its .bas/.sbas line. emulator \"builtin\" (default) " +
		"builds and runs the target headless on the built-in emulator (C64, needs the ROMs) for seconds or frames or until " +
		"it ends at READY: exact. emulator \"vice\" measures the program running under the debugger (call run first): " +
		"action \"measure\" (default) counts for seconds, \"start\" resets the counts and returns, \"stop\" returns what was " +
		"counted since; VICE's profiler counts every cycle, the BASIC lines are sampled (approximate). top bounds both lists. " +
		"A BASIC target on the built-in emulator also gets variables (the cycles BASIC's variable lookup PTRGET spends per variable, " +
		"with lookups and table position, hottest first) and suggested_order (the variables by lookups, the estimated saving in cycles " +
		"and the statements that create them in that order): BASIC searches the variable table from its start, so the variables " +
		"used most should be created first. VICE does not count lookups.",
	schema: obj(map[string]any{
		"target":      strProp("Target name. Default: the first target; the first BASIC target when a span is given or basic_lines is true.", 100),
		"emulator":    enumProp("builtin (default) or vice.", "builtin", "vice"),
		"action":      enumProp("VICE: measure (default), start or stop.", "measure", "start", "stop"),
		"seconds":     intProp("Built-in: seconds of C64 time (default 10). VICE measure: seconds to count (default 5).", 1, profWaitMax),
		"frames":      intProp("Built-in: frames to run instead of seconds.", 1, costFramesMax),
		"until_ready": boolProp("Built-in: stop when the program ends (END, STOP, last line, an error). Default true."),
		"type":        strProp("Built-in: text typed into the keyboard buffer once the program runs.", costTypeMax),
		"top":         intProp("How many routines and BASIC lines to list, hottest first (default 30).", 1, profTopMax),
		"basic_lines": boolProp("Add the BASIC lines and the SUBs of structured BASIC (default: true for a BASIC or structured BASIC target)."),
		"from":        strProp(spanFromDesc, 400),
		"to":          strProp(spanToDesc, 400),
		"from_sub":    strProp(spanFromSubDesc, 200),
		"to_sub":      strProp(spanToSubDesc, 200),
		"sub":         strProp(spanSubDesc, 200),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target     string `json:"target"`
			Emulator   string `json:"emulator"`
			Action     string `json:"action"`
			Seconds    int    `json:"seconds"`
			Frames     int    `json:"frames"`
			UntilReady *bool  `json:"until_ready"`
			Type       string `json:"type"`
			Top        int    `json:"top"`
			BasicLines *bool  `json:"basic_lines"`
			From       string `json:"from"`
			To         string `json:"to"`
			FromSub    string `json:"from_sub"`
			ToSub      string `json:"to_sub"`
			Sub        string `json:"sub"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Top <= 0 {
			a.Top = profTopDefault
		}
		a.Top = min(a.Top, profTopMax)
		if len(a.Type) > costTypeMax {
			return errResult("type takes at most 64 characters.")
		}
		switch a.Emulator {
		case "", "builtin":
			if a.Action != "" && a.Action != "measure" {
				return errResult("start and stop are for emulator \"vice\"; the built-in emulator measures one run.")
			}
			return s.profileBuiltin(ctx, a.Target, a.Seconds, a.Frames, a.UntilReady == nil || *a.UntilReady, a.Type, a.Top, a.BasicLines, spanArgs{From: a.From, To: a.To, FromSub: a.FromSub, ToSub: a.ToSub, Sub: a.Sub})
		case "vice":
			if (spanArgs{From: a.From, To: a.To, FromSub: a.FromSub, ToSub: a.ToSub, Sub: a.Sub}).any() {
				return errResult("A span (from, to, from_sub, to_sub, sub) is timed on the built-in emulator: use emulator \"builtin\".")
			}
			return s.profileVICE(ctx, a.Target, a.Action, a.Seconds, a.Top, a.BasicLines)
		}
		return errResult("emulator is builtin or vice.")
	},
}

// isBasicLang reports whether a target language is interpreted BASIC.
func isBasicLang(lang string) bool {
	return lang == string(project.LangBASIC) || lang == string(project.LangSBASIC)
}

// routineRow is one routine of the result.
type routineRow struct {
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Cycles  uint64  `json:"cycles"`
	Percent float64 `json:"percent"`
	Calls   uint64  `json:"calls,omitempty"`
	Project bool    `json:"project"`
	File    string  `json:"file,omitempty"`
	Line    int     `json:"line,omitempty"`
	Player  bool    `json:"player,omitempty"`
}

// routinesOut lists the top routines of an analysis, also as text.
func routinesOut(sb *strings.Builder, a *profiler.Analysis, top int, rename bool) []routineRow {
	names := profiler.C64ROMNames()
	var rows []routineRow
	for _, h := range a.Hot {
		if len(rows) >= top {
			break
		}
		name := h.Name
		if rename && !h.Project && strings.HasPrefix(name, "$") {
			// A VICE function outside the project: its ROM routine's name.
			if n, start, ok := names.ROMRoutine(h.Addr); ok && start == h.Addr {
				name = n
			}
		}
		row := routineRow{Name: name, Address: fmt.Sprintf("$%04X", h.Addr), Cycles: h.Cycles, Percent: round2(h.Percent), Calls: h.Calls,
			Project: h.Project, Player: h.Player}
		if h.HasLine {
			row.File, row.Line = h.File, h.Line
		}
		rows = append(rows, row)
		where := ""
		if row.File != "" {
			where = fmt.Sprintf(" (%s:%d)", row.File, row.Line)
		}
		fmt.Fprintf(sb, "%-16s %s %6.2f%% %12d cycles%s\n", cli.OneLine(name, 40), row.Address, row.Percent, row.Cycles, where)
	}
	return rows
}

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }

// profileBuiltin builds the target and measures one run on the built-in
// emulator.
func (s *Server) profileBuiltin(ctx context.Context, target string, seconds, frames int, untilReady bool, typed string, top int, basicLines *bool, sa spanArgs) *toolResult {
	ws, r := s.openBasicIf(ctx, target, sa.any(), basicLines != nil && *basicLines)
	if r != nil {
		return r
	}
	p := ws.Project()
	t, ok := p.Target(ws.Target())
	if !ok {
		return errResult("Unknown target.")
	}
	mach, _ := p.MachineProfile()
	if !mach.IsC64() {
		return errResult("The built-in emulator runs C64 programs only; use emulator \"vice\" with a running program.")
	}
	doc := ws.Build(false)
	if doc.OK && doc.Debug == nil && doc.UpToDate {
		doc = ws.Build(true) // the debug information comes with a build
	}
	if ctx.Err() != nil {
		return errResult("Cancelled.")
	}
	if !doc.OK {
		res := okResult(map[string]any{"built": false, "problems": doc.Problems})
		res.isError = true
		return res
	}
	basic := isBasicLang(doc.Language) && t.Compiler != project.CompilerMoSpeed
	var st *basiccost.Static
	if basic && (basicLines == nil || *basicLines || sa.any()) {
		if st, r = costStatic(p, t, doc.Language == string(project.LangSBASIC), p.Profiles[doc.Profile].Defines); r != nil {
			return r
		}
	}
	var span *spanReq
	if sa.any() {
		if st == nil {
			return errResult("A span times BASIC lines; this target is not interpreted BASIC.")
		}
		if span, r = costSpanArgs(p, t, st, sa); r != nil {
			return r
		}
	}
	pr, r := s.costRunBuiltin(ctx, p, ws.Target(), doc.Output, seconds, frames, untilReady, typed, span)
	if r != nil {
		return r
	}
	info := profiler.NewInfoSource(doc.Debug, nil).WithROM(profiler.C64ROMNames())
	an := profiler.Analyze(pr.Routines, info)
	an = an.MapFiles(func(f string) (string, bool) {
		rel, ok := p.Rel(filepath.FromSlash(f))
		return filepath.ToSlash(rel), ok
	})
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d cycles in %d frames (exact, built-in emulator)%s.\n", an.Total, pr.Frames, endedText(pr.Ended))
	out := map[string]any{"target": ws.Target(), "emulator": "builtin", "approximate": false, "total_cycles": an.Total,
		"outside_project_cycles": an.Outside, "frames": pr.Frames, "ended": pr.Ended,
		"note": "Exact: every CPU cycle from the start of the program (the boot is not counted). Code outside the project is named after the ROM routine that holds it; an address without one is grouped by its 256-byte page. Banking is not told apart."}
	out["routines"] = routinesOut(&sb, an, top, false)
	if len(an.Hot) > top {
		out["routines_truncated"] = fmt.Sprintf("%d of %d routines shown; raise top.", top, len(an.Hot))
	}
	if st != nil && (basicLines == nil || *basicLines) {
		sb.WriteString("BASIC lines:\n")
		out["basic_lines"] = costHot(&sb, st, pr.Profile, top)
		out["basic_total_cycles"] = pr.Profile.Total
		costSubsOut(&sb, out, st, pr.Profile, top)
		varsOut(&sb, out, pr, st, top)
	}
	if span != nil {
		sp := costSpanOut(span, pr)
		out["span"] = sp
		fmt.Fprintf(&sb, "span: %v\n", sp["text"])
	}
	b, _ := marshal(out)
	return textResult(sb.String()+"\n"+string(b), out)
}

// varsOut adds the variable lookups: "variables" (the most expensive first)
// and "suggested_order".
func varsOut(sb *strings.Builder, out map[string]any, pr emu.ProfileResult, st *basiccost.Static, top int) {
	if pr.Profile == nil {
		return
	}
	rows, order := varsReport(pr.Vars, pr.VarsCut, pr.Profile.Total, top, st)
	if rows == nil {
		out["variables_note"] = "No variable lookups were counted: the BASIC ROM is not the known C64 one, or the program used no variables."
		return
	}
	out["variables"] = rows
	out["suggested_order"] = order
	sb.WriteString("Variable lookups (PTRGET, hottest first):\n")
	for _, r := range rows {
		name := r.Name
		if r.Source != "" {
			name += " (" + r.Source + ")"
		}
		if r.Note != "" {
			fmt.Fprintf(sb, "%-24s %6.2f%% %10d cycles %8d lookups, not in the table (read only)\n", cli.OneLine(name, 40), r.Percent, r.Cycles, r.Lookups)
			continue
		}
		fmt.Fprintf(sb, "%-24s %6.2f%% %10d cycles %8d lookups, table position %d, suggested %d\n", cli.OneLine(name, 40), r.Percent, r.Cycles, r.Lookups, r.Position, r.Suggested)
	}
	fmt.Fprintf(sb, "Creating them in the suggested order saves about %v cycles (estimate).\n", order["saved_cycles"])
}

func endedText(ended bool) string {
	if ended {
		return ", the program ended"
	}
	return ""
}

// profileVICE measures the program running in VICE under the debugger.
func (s *Server) profileVICE(ctx context.Context, target, action string, seconds, top int, basicLines *bool) *toolResult {
	d, r := s.session()
	if r != nil {
		return r
	}
	if d.Status().Builtin {
		return errResult("The debug session is on the built-in emulator; use emulator \"builtin\".")
	}
	// The BASIC lines are sampled for a BASIC target (or when asked).
	var st *basiccost.Static
	if ran := s.ranTargetNow(); target == "" && ran != "" {
		// the profile measures the program run started
		if ws, r := s.openWith(ctx, ""); r == nil {
			if _, ok := ws.Project().Target(ran); ok {
				target = ran
			}
		}
	}
	if ws, r := s.openBasicIf(ctx, target, false, basicLines != nil && *basicLines); r == nil {
		p := ws.Project()
		if t, ok := p.Target(ws.Target()); ok && len(t.Sources) == 1 {
			lang := string(t.Language)
			if lang == "" || lang == string(project.LangAuto) {
				switch strings.ToLower(filepath.Ext(t.Sources[0])) {
				case ".bas", ".sbs", ".tsb":
					lang = string(project.LangBASIC)
				case ".sbas":
					lang = string(project.LangSBASIC)
				}
			}
			want := isBasicLang(lang) && t.Compiler != project.CompilerMoSpeed
			if basicLines != nil {
				want = *basicLines && isBasicLang(lang)
			}
			if want {
				st, _ = costStatic(p, t, lang == string(project.LangSBASIC), p.Profiles[p.DefaultProfile].Defines)
			}
		}
	}
	switch action {
	case "start":
		if r := s.viceProfStart(ctx, d, st != nil); r != nil {
			return r
		}
		return textResult("Counting. Call profile with action \"stop\" for the result.", map[string]any{"counting": true, "basic_lines": st != nil})
	case "stop":
		return s.viceProfStop(ctx, d, st, top)
	case "", "measure":
		if seconds <= 0 {
			seconds = 5
		}
		if r := s.viceProfStart(ctx, d, st != nil); r != nil {
			return r
		}
		intr := s.intr.Load()
		<-stopAfter(ctx, time.Duration(min(seconds, profWaitMax))*time.Second, func() bool { return s.intr.Load() != intr })
		if ctx.Err() != nil {
			s.viceProfDrop()
			return errResult("Cancelled.")
		}
		return s.viceProfStop(ctx, d, st, top)
	}
	return errResult("action is measure, start or stop.")
}

// waitProfile waits until the profiler is not busy (a start or a read under
// way) and reports its state.
func waitProfile(ctx context.Context, d *ide.Debug) (ide.ProfileState, bool) {
	end := time.Now().Add(profStateWait)
	for {
		ps := d.Status().Profile
		if !ps.Busy {
			return ps, true
		}
		if time.Now().After(end) || ctx.Err() != nil || !d.Status().Active {
			return ps, false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *Server) viceProfStart(ctx context.Context, d *ide.Debug, sample bool) *toolResult {
	s.viceProfDrop()
	if _, ok := waitProfile(ctx, d); !ok {
		return errResult("The profiler is busy; call again.")
	}
	d.ProfileStart()
	time.Sleep(10 * time.Millisecond) // let the start take the busy flag
	ps, ok := waitProfile(ctx, d)
	if !ok {
		return errResult("The profiler did not start in time; call again.")
	}
	if ps.Err != "" || ps.Mode == ide.ProfileIdle {
		return errResult("VICE's profiler did not start: " + cli.OneLine(ps.Err, 200))
	}
	vp := &viceProfile{at: time.Now()}
	if sample {
		vp.sampler = basiccost.NewSampler()
		vp.stop, vp.done = make(chan struct{}), make(chan struct{})
		go func() {
			defer close(vp.done)
			_ = vp.sampler.Run(vp.stop, basiccost.SampleEvery, d.PeekBasicLine)
		}()
	}
	profMu.Lock()
	s.vprof = vp
	profMu.Unlock()
	return nil
}

// viceProfDrop ends the BASIC line sampler of a started profile.
func (s *Server) viceProfDrop() *viceProfile {
	profMu.Lock()
	vp := s.vprof
	s.vprof = nil
	profMu.Unlock()
	if vp != nil && vp.stop != nil {
		close(vp.stop)
		<-vp.done
	}
	return vp
}

func (s *Server) viceProfStop(ctx context.Context, d *ide.Debug, st *basiccost.Static, top int) *toolResult {
	vp := s.viceProfDrop()
	if vp == nil {
		return errResult("No profile was started: call profile with action \"start\" (or \"measure\") first.")
	}
	gen := d.Status().Profile.Gen
	d.ProfileStop()
	time.Sleep(10 * time.Millisecond)
	ps, ok := waitProfile(ctx, d)
	if !ok {
		return errResult("The profiler did not answer in time; call profile with action \"stop\" again later.")
	}
	if ps.Err != "" {
		return errResult("VICE's profiler failed: " + cli.OneLine(ps.Err, 200))
	}
	an := ps.Analysis
	if an == nil || ps.Gen == gen {
		return errResult("VICE's profiler gave no result.")
	}
	var sb strings.Builder
	kind := "exact, VICE's profiler"
	if an.Sampled {
		kind = "sampled from the CPU history: this VICE has no profiler"
	}
	fmt.Fprintf(&sb, "%d cycles in %.1f seconds (%s).\n", an.Total, time.Since(vp.at).Seconds(), kind)
	out := map[string]any{"emulator": "vice", "approximate": an.Sampled, "total_cycles": an.Total, "outside_project_cycles": an.Outside,
		"seconds": round2(time.Since(vp.at).Seconds()),
		"note":    "Routines: VICE's profiler counts every CPU cycle (cycles the VIC steals are not in them); code outside the project is grouped by the function VICE saw it in, named after its ROM routine where it has one."}
	out["routines"] = routinesOut(&sb, an, top, true)
	if len(an.Hot) > top {
		out["routines_truncated"] = fmt.Sprintf("%d of %d routines shown; raise top.", top, len(an.Hot))
	}
	if st != nil && vp.sampler != nil {
		bp := vp.sampler.Profile()
		sb.WriteString("BASIC lines (sampled, approximate):\n")
		out["basic_lines"] = costHot(&sb, st, bp, top)
		out["basic_samples"] = vp.sampler.Samples()
		out["variables_note"] = "VICE does not count variable lookups: use emulator \"builtin\" for variables (cycles per variable) and suggested_order."
		out["basic_note"] = "Approximate: CURLIN ($39/$3A) sampled about every 20 ms; percent of samples. At READY after the program ended CURLIN still names its last line."
		costSubsOut(&sb, out, st, bp, top)
	}
	b, _ := marshal(out)
	return textResult(sb.String()+"\n"+string(b), out)
}
