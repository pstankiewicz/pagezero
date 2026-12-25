package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/basiccost"
	"pagezero/internal/cli"
	"pagezero/internal/disk"
	"pagezero/internal/emu"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// The basic_cost tool: the static cost of every BASIC line (bytes, LIST
// length, tokens, and the .sbas line it came from) and, on request, the
// measured cost of a run: cycles, starts and share per line, exact on the
// built-in emulator, sampled (approximate) on a running VICE.

const (
	costLinesDefault = 300
	costLinesMax     = 2000
	costTopDefault   = 20
	costTopMax       = 500
	costSecondsMax   = 600
	costFramesMax    = 36000
	costSampleMax    = 120 // seconds of VICE sampling
	costTypeMax      = 64
	// costRunWall bounds the wall time of a built-in run.
	costRunWall = 3 * time.Minute
)

var toolBasicCost = &tool{
	name: "basic_cost", title: "Cost of each BASIC line",
	description: "Build a BASIC or structured BASIC target and return the cost of each stored BASIC line: bytes in memory " +
		"(link, number, tokens and the zero), LIST length (over_screen_line past the 80 characters of the C64 screen editor), " +
		"keyword tokens, and for structured BASIC the .sbas lines in it with what each adds (the first one carries the 5-byte " +
		"header). profile \"builtin\" also runs the program headless on the built-in emulator (C64, needs the ROMs) for " +
		"seconds or frames, or until it ends at READY, and adds per line the CPU cycles spent there (ROM routines and " +
		"interrupts included), the starts and the percent of the time: exact. profile \"vice\" samples the BASIC line of " +
		"the program running under the debugger (call run first) for seconds: approximate, percent of samples only. " +
		"hot lists the top lines by time.",
	schema: obj(map[string]any{
		"target":      strProp("Target name. Default: the first target.", 100),
		"file":        strProp("Only the BASIC lines with code from this project file (structured BASIC includes).", 400),
		"max_lines":   intProp("Most BASIC lines returned (default 300).", 1, costLinesMax),
		"profile":     enumProp("Measure a run: none (default), builtin (exact) or vice (sampled, needs a running program).", "none", "builtin", "vice"),
		"seconds":     intProp("Built-in: seconds of C64 time to run (default 10). VICE: seconds to sample (default 5, at most 120).", 1, costSecondsMax),
		"frames":      intProp("Built-in: frames to run instead of seconds.", 1, costFramesMax),
		"until_ready": boolProp("Built-in: stop when the program ends (END, STOP, last line, an error). Default true."),
		"type":        strProp("Built-in: text typed into the keyboard buffer once the program runs (plain text, RETURN as a new line).", costTypeMax),
		"top":         intProp("With a profile: how many of the hottest lines (and SUBs) to list (default 20).", 1, costTopMax),
		"from":        strProp(spanFromDesc, 400),
		"to":          strProp(spanToDesc, 400),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target     string `json:"target"`
			File       string `json:"file"`
			MaxLines   int    `json:"max_lines"`
			Profile    string `json:"profile"`
			Seconds    int    `json:"seconds"`
			Frames     int    `json:"frames"`
			UntilReady *bool  `json:"until_ready"`
			Type       string `json:"type"`
			Top        int    `json:"top"`
			From       string `json:"from"`
			To         string `json:"to"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if (a.From != "" || a.To != "") && a.Profile != "builtin" {
			return errResult("from and to time a span on the built-in emulator: use profile \"builtin\".")
		}
		if a.MaxLines <= 0 {
			a.MaxLines = costLinesDefault
		}
		a.MaxLines = min(a.MaxLines, costLinesMax)
		if a.Top <= 0 {
			a.Top = costTopDefault
		}
		a.Top = min(a.Top, costTopMax)
		if len(a.Type) > costTypeMax {
			return errResult("type takes at most 64 characters.")
		}
		ws, r := s.openWith(ctx, a.Target)
		if r != nil {
			return r
		}
		p := ws.Project()
		t, ok := p.Target(ws.Target())
		if !ok {
			return errResult("Unknown target.")
		}
		doc := ws.Build(false)
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		structured := doc.Language == string(project.LangSBASIC)
		if doc.Language != string(project.LangBASIC) && !structured {
			return errResult("basic_cost measures BASIC and structured BASIC targets; this one is " + cli.OneLine(doc.Language, 40) + ".")
		}
		if t.Compiler == project.CompilerMoSpeed {
			return errResult("This target compiles BASIC to machine code with MOSpeed; basic_cost measures interpreted BASIC.")
		}
		if !doc.OK {
			res := okResult(map[string]any{"built": false, "problems": doc.Problems})
			res.isError = true
			return res
		}
		st, r := costStatic(p, t, structured)
		if r != nil {
			return r
		}
		mach, _ := p.MachineProfile()
		span, r := costSpanArgs(st, a.From, a.To)
		if r != nil {
			return r
		}

		out := map[string]any{"target": ws.Target(), "output": doc.Output, "total": st.Total, "screen_line": st.Screen}
		var prof *basiccost.Profile
		switch a.Profile {
		case "", "none":
		case "builtin":
			if !mach.IsC64() {
				return errResult("The built-in emulator runs C64 programs only; use profile \"vice\" with a running program.")
			}
			pr, r := s.costRunBuiltin(ctx, p, doc.Output, a.Seconds, a.Frames, a.UntilReady == nil || *a.UntilReady, a.Type, span)
			if r != nil {
				return r
			}
			prof = pr.Profile
			if span != nil {
				out["span"] = costSpanOut(span, pr)
			}
			info := map[string]any{"source": prof.Source, "approximate": false, "total_cycles": prof.Total, "direct_cycles": prof.Direct,
				"elapsed_cycles": prof.Elapsed, "frames": pr.Frames, "started": pr.Started, "ended": pr.Ended}
			if pr.Jammed {
				info["jammed"] = true
			}
			note := "Exact: every CPU cycle while the program ran, counted for the BASIC line in CURLIN ($39/$3A), ROM routines and interrupts included; direct mode and READY are not counted. count is how often a line was started (NEXT and RETURN going on in the middle of a line do not count)."
			if !pr.CountsStarts {
				note = "Exact cycles by CURLIN; the BASIC ROM is not the known one, so the starts of the lines are not counted and the time at READY after the program ended counts for its last line."
			}
			if !pr.Started {
				note += " The program did not reach its first line in the time given."
			}
			info["note"] = note
			out["profile"] = info
		case "vice":
			pr, n, r := s.costSampleVICE(ctx, a.Seconds)
			if r != nil {
				return r
			}
			prof = pr
			out["profile"] = map[string]any{"source": prof.Source, "approximate": true, "samples": n, "samples_in_lines": prof.Total,
				"direct_samples": prof.Direct,
				"note":           "Approximate: CURLIN ($39/$3A) read about every 20 ms from the running VICE (it answers between frames), so percent is the share of samples, with no cycles and no counts. While BASIC waits at READY after the program ended, CURLIN still names its last line: stop sampling before that, or use profile \"builtin\" for exact numbers."}
		default:
			return errResult("profile is none, builtin or vice.")
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "%d BASIC lines, %d bytes ($%04X-$%04X), %d tokens, %d over the screen line.\n",
			st.Total.Lines, st.Total.Bytes, st.Total.Start, st.Total.End-1, st.Total.Tokens, st.Total.ListOver)
		costLinesOut(out, st, prof, a.File, a.MaxLines)
		if prof != nil {
			out["hot"] = costHot(&sb, st, prof, a.Top)
			costSubsOut(&sb, out, st, prof, a.Top)
		}
		if sp, ok := out["span"].(map[string]any); ok {
			fmt.Fprintf(&sb, "span: %v\n", sp["text"])
		}
		b, _ := marshal(out)
		return textResult(sb.String()+"\n"+string(b), out)
	},
}

// costStatic is the static cost of a BASIC or structured BASIC target, read
// from its source as the build reads it.
func costStatic(p *project.Project, t *project.Target, structured bool) (*basiccost.Static, *toolResult) {
	if len(t.Sources) != 1 {
		return nil, errResult("The target needs exactly one source.")
	}
	srcAbs, err := p.Resolve(strings.ReplaceAll(t.Sources[0], `\`, "/"))
	if err != nil {
		return nil, errResult("The source is not in the project folder.")
	}
	data, err := fsutil.ReadCapped(srcAbs, maxSourceRead)
	if err != nil {
		return nil, errResult("Cannot read the source: " + cli.OneLine(err.Error(), 200))
	}
	mach, _ := p.MachineProfile()
	relOf := func(f string) (string, bool) {
		rel, ok := p.Rel(filepath.FromSlash(f))
		return filepath.ToSlash(rel), ok
	}
	mainRel, _ := relOf(srcAbs)
	st, _ := basiccost.Compute(basiccost.Source{Structured: structured, Path: srcAbs, Rel: mainRel, Data: data, Machine: mach,
		Dialect: t.Dialect, BasicStart: t.BasicStart, Root: p.Root, FS: projectFS{p}, RelOf: relOf})
	return st, nil
}

// costLine is a BASIC line of the result, with what a profile measured.
type costLine struct {
	basiccost.Line
	Measured *basiccost.Stat `json:"measured,omitempty"`
}

// costLinesOut puts the BASIC lines (at most max, only those with code from
// file when it is set) into out.
func costLinesOut(out map[string]any, st *basiccost.Static, prof *basiccost.Profile, file string, maxLines int) {
	var lines []costLine
	shown := 0
	for _, l := range st.Lines {
		if file != "" && !hasPart(l, file) {
			continue
		}
		shown++
		if len(lines) >= maxLines {
			continue
		}
		cl := costLine{Line: l}
		if ms, ok := prof.Stat(l.Number); ok {
			cl.Measured = &ms
		}
		lines = append(lines, cl)
	}
	out["lines"] = lines
	if shown > len(lines) {
		out["truncated"] = fmt.Sprintf("%d of %d lines shown; raise max_lines or use file.", len(lines), shown)
	}
}

// costHotLine is one of the hottest BASIC lines, with its source line.
type costHotLine struct {
	basiccost.Stat
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
}

// costHot lists the top hottest BASIC lines, also as text into sb.
func costHot(sb *strings.Builder, st *basiccost.Static, prof *basiccost.Profile, top int) []costHotLine {
	var hots []costHotLine
	for _, h := range prof.Top(top) {
		f, ln, _ := st.SourceOf(h.Line)
		hots = append(hots, costHotLine{Stat: h, File: f, Line: ln})
		where := ""
		if f != "" {
			where = " (" + f + ":" + strconv.Itoa(ln) + ")"
		}
		if prof.Approximate {
			fmt.Fprintf(sb, "line %d%s: ~%.2f%% (%d samples)\n", h.Line, where, h.Percent, h.Samples)
		} else {
			fmt.Fprintf(sb, "line %d%s: %.2f%%, %d cycles, %d starts\n", h.Line, where, h.Percent, h.Cycles, h.Count)
		}
	}
	return hots
}

// hasPart reports whether a BASIC line has code from a project file.
func hasPart(l basiccost.Line, file string) bool {
	file = strings.ToLower(strings.ReplaceAll(file, `\`, "/"))
	for _, p := range l.Parts {
		if strings.ToLower(p.File) == file {
			return true
		}
	}
	return false
}

// costRunBuiltin runs the built program headless on the built-in emulator.
func (s *Server) costRunBuiltin(ctx context.Context, p *project.Project, output string, seconds, frames int, untilReady bool, typed string, span *spanReq) (emu.ProfileResult, *toolResult) {
	if !strings.EqualFold(filepath.Ext(output), ".prg") {
		return emu.ProfileResult{}, errResult("The built-in run needs a PRG; this target builds " + filepath.Ext(output) + ".")
	}
	_, prgAbs, err := projectPath(p.Root, output)
	if err != nil {
		return emu.ProfileResult{}, errResult("The program is not in the project folder.")
	}
	prg, err := fsutil.ReadCapped(prgAbs, maxGamePRG)
	if err != nil {
		return emu.ProfileResult{}, errResult("Cannot read the program: " + cli.OneLine(err.Error(), 200))
	}
	set, err := s.cfg.Env.LoadSettings()
	if err != nil {
		return emu.ProfileResult{}, errResult("Cannot read the settings: " + cli.OneLine(err.Error(), 200))
	}
	roms, err := emu.LoadROMs(set)
	if err != nil {
		return emu.ProfileResult{}, errResult("The built-in emulator has no C64 ROMs: install VICE or set the ROM files in PageZero (Settings, Built-in emulator), then call again. (" + cli.OneLine(err.Error(), 200) + ")")
	}
	ntsc := set.Emulator.NTSC()
	if frames <= 0 {
		if seconds <= 0 {
			seconds = 10
		}
		rate := 50
		if ntsc {
			rate = 60
		}
		frames = min(seconds, costSecondsMax) * rate
	}
	frames = min(frames, costFramesMax)
	cbm, _ := disk.FromHostName(filepath.Base(prgAbs))
	rctx, cancel := context.WithTimeout(ctx, costRunWall)
	defer cancel()
	run := emu.ProfileRun{ROMs: roms, PRG: prg, Dir: filepath.Dir(prgAbs), Name: cbm, Frames: frames,
		UntilReady: untilReady, Type: typed, NTSC: ntsc}
	if span != nil {
		run.Spans, run.SpanFrom, run.SpanTo = true, span.from, span.to
	}
	res, err := emu.RunProfile(rctx, run)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		if ctx.Err() != nil {
			return res, errResult("Cancelled.")
		}
		return res, errResult("The built-in run failed: " + cli.OneLine(err.Error(), 200))
	}
	if res.Profile == nil {
		return res, errResult("The built-in run gave no profile.")
	}
	return res, nil
}

// costSampleVICE samples CURLIN of the program running in VICE.
func (s *Server) costSampleVICE(ctx context.Context, seconds int) (*basiccost.Profile, uint64, *toolResult) {
	d, r := s.session()
	if r != nil {
		return nil, 0, r
	}
	if d.Status().Builtin {
		return nil, 0, errResult("The debug session is on the built-in emulator; use profile \"builtin\".")
	}
	if seconds <= 0 {
		seconds = 5
	}
	seconds = min(seconds, costSampleMax)
	sm := basiccost.NewSampler()
	done := make(chan struct{})
	intr := s.intr.Load()
	go func() {
		defer close(done)
		_ = sm.Run(stopAfter(ctx, time.Duration(seconds)*time.Second, func() bool { return s.intr.Load() != intr }), basiccost.SampleEvery, d.PeekBasicLine)
	}()
	<-done
	if ctx.Err() != nil {
		return nil, 0, errResult("Cancelled.")
	}
	if sm.Samples() == 0 {
		return nil, 0, errResult("No sample was taken: the program was stopped the whole time. Resume it (resume) and call again.")
	}
	return sm.Profile(), sm.Samples(), nil
}

// stopAfter is a channel closed after d, when ctx ends or when stop says so
// (a stop or pause call).
func stopAfter(ctx context.Context, d time.Duration, stop func() bool) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		defer close(ch)
		end := time.NewTimer(d)
		defer end.Stop()
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-end.C:
				return
			case <-tick.C:
				if stop() {
					return
				}
			}
		}
	}()
	return ch
}

const (
	spanFromDesc = "Built-in: time a span from this line: a BASIC line number (\"120\") or a source line (\"main.sbas:12\"). " +
		"With to, the result has how often the run went from a start of this line to the next start of the to line, " +
		"and the min, average and max cycles and jiffies (TI) of those passes. The program is not changed."
	spanToDesc = "Built-in: the end of the span (see from); the same line as from times one pass to the next."
)

// spanReq is a span to time, resolved to BASIC lines.
type spanReq struct {
	fromSpec, toSpec     string
	from, to             int
	fromShared, toShared bool
}

// costSpanArgs reads from and to; nil when neither is given.
func costSpanArgs(st *basiccost.Static, from, to string) (*spanReq, *toolResult) {
	if from == "" && to == "" {
		return nil, nil
	}
	if from == "" || to == "" {
		return nil, errResult("A span needs both from and to.")
	}
	sp := &spanReq{fromSpec: from, toSpec: to}
	var ok bool
	if sp.from, sp.fromShared, ok = st.ResolveLine(from); !ok {
		return nil, errResult("from: no BASIC line for " + strconv.Quote(cli.OneLine(from, 80)) + "; give a BASIC line number of the program or file:line of a source line with code.")
	}
	if sp.to, sp.toShared, ok = st.ResolveLine(to); !ok {
		return nil, errResult("to: no BASIC line for " + strconv.Quote(cli.OneLine(to, 80)) + "; give a BASIC line number of the program or file:line of a source line with code.")
	}
	return sp, nil
}

// costSpanOut is the span part of a result.
func costSpanOut(sp *spanReq, pr emu.ProfileResult) map[string]any {
	out := map[string]any{"from": sp.fromSpec, "to": sp.toSpec, "from_basic_line": sp.from, "to_basic_line": sp.to}
	s := pr.Span
	if s == nil {
		out["error"] = "The BASIC ROM is not the known one: line starts, and so spans, cannot be told."
		out["text"] = out["error"]
		return out
	}
	clock := 985248.0
	if pr.NTSC {
		clock = 1022727.0
	}
	out["count"], out["min_cycles"], out["avg_cycles"], out["max_cycles"] = s.Count, s.MinCycles, s.AvgCycles, s.MaxCycles
	out["min_jiffies"], out["avg_jiffies"], out["max_jiffies"] = s.MinJiffies, s.AvgJiffies, s.MaxJiffies
	out["avg_seconds"] = round2(float64(s.AvgCycles)/clock*1000) / 1000
	if s.Open {
		out["open"] = true // the from line was passed last without reaching to
	}
	note := "Exact: from each start of BASIC line " + strconv.Itoa(sp.from) + " to the next start of line " + strconv.Itoa(sp.to) +
		", in CPU cycles (interrupts included) and in jiffies of TI ($A0-$A2), as the program would read it."
	if sp.fromShared || sp.toShared {
		note += " A source line given shares its BASIC line with code before it: the span starts or ends at the start of that BASIC line."
	}
	if s.Count == 0 {
		note += " The run never went from the one line to the other; check the lines, or run longer (seconds, frames, until_ready false)."
	}
	out["note"] = note
	if s.Count > 0 {
		out["text"] = fmt.Sprintf("%d passes from line %d to line %d: %d/%d/%d cycles (min/avg/max), %d/%.2f/%d jiffies",
			s.Count, sp.from, sp.to, s.MinCycles, s.AvgCycles, s.MaxCycles, s.MinJiffies, s.AvgJiffies, s.MaxJiffies)
	} else {
		out["text"] = fmt.Sprintf("no pass from line %d to line %d", sp.from, sp.to)
	}
	return out
}

// costSubsOut adds the time per SUB, PROC and FUNCTION of a structured
// BASIC program (none for numbered BASIC).
func costSubsOut(sb *strings.Builder, out map[string]any, st *basiccost.Static, prof *basiccost.Profile, top int) {
	subs := st.SubStats(prof)
	if len(st.Subs) == 0 {
		return
	}
	if len(subs) > top {
		out["subs_truncated"] = fmt.Sprintf("%d of %d SUBs shown; raise top.", top, len(subs))
		subs = subs[:top]
	}
	if subs == nil {
		subs = []basiccost.SubStat{}
	}
	out["subs"] = subs
	out["subs_note"] = "Per SUB, PROC and FUNCTION: the time of the BASIC lines of its own block. It is not inclusive: time in the SUBs it calls counts for those SUBs. entries are the starts of its first BASIC line (its calls, plus the turns of a loop that begins there)."
	if len(subs) > 0 {
		sb.WriteString("SUBs (own lines, calls not included):\n")
	}
	for _, s := range subs {
		if prof.Approximate {
			fmt.Fprintf(sb, "%s %s (%s:%d): ~%.2f%% (%d samples)\n", s.Kind, s.Name, s.File, s.Line, s.Percent, s.Samples)
		} else {
			fmt.Fprintf(sb, "%s %s (%s:%d): %.2f%%, %d cycles, %d entries\n", s.Kind, s.Name, s.File, s.Line, s.Percent, s.Cycles, s.Entries)
		}
	}
}
