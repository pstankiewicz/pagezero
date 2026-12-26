package emu

import (
	"context"
	"sort"

	"pagezero/internal/basiccost"
	"pagezero/internal/c64emu"
	"pagezero/internal/preload"
	"pagezero/internal/profiler"
	"pagezero/internal/vicii"
)

// The BASIC line profile of the session's machine (c64emu.LineProfile):
// started and read between frames on the session's goroutine, so the
// counting never races with the UI.

// StartBasicProfile starts a new BASIC line profile on the machine. It
// reports false when the session is closed.
func (s *Session) StartBasicProfile() bool {
	return s.Do(func(m *c64emu.Machine) { m.StartLineProfile() })
}

// BasicProfile hands the result of the running BASIC line profile to done,
// on the session's goroutine (nil when none runs); stop ends the profile.
// It reports false when the session is closed (done is never called then).
func (s *Session) BasicProfile(stop bool, done func(*basiccost.Profile)) bool {
	return s.Do(func(m *c64emu.Machine) {
		p := m.LineProfile()
		if stop {
			m.StopLineProfile()
		}
		done(ProfileOf(p))
	})
}

// ProfileOf turns the counts of a machine's BASIC line profile into a
// profile; nil for nil.
func ProfileOf(p *c64emu.LineProfile) *basiccost.Profile {
	if p == nil {
		return nil
	}
	var starts []uint64
	if p.CountsStarts {
		starts = p.Starts[:]
	}
	return basiccost.FromCounts(p.Cycles[:], starts, p.Direct, p.Elapsed)
}

// RoutineProfileOf turns the instruction counts of a machine's profile into
// a profile for profiler.Analyze (by address: there are no VICE functions);
// the cycles of interrupt sequences are in Total but in no instruction. nil
// for nil.
func RoutineProfileOf(p *c64emu.LineProfile) *profiler.Profile {
	if p == nil {
		return nil
	}
	out := &profiler.Profile{ByAddress: true, Total: p.IntrCycles}
	for a := range p.PCCycles {
		if c := p.PCCycles[a]; c != 0 {
			out.Instrs = append(out.Instrs, profiler.InstrStat{Addr: uint16(a), Cycles: c, Count: p.PCCount[a], Func: uint16(a)})
			out.Total += c
		}
	}
	return out
}

// ProfileRun is a headless run of a program on a machine of its own, with a
// BASIC line profile: what the MCP tool basic_cost runs.
type ProfileRun struct {
	ROMs *c64emu.ROMSet
	PRG  []byte
	// Dir, when set, is mounted as drive 8 (the build folder), and Name is
	// the file name LOAD would have been given (PETSCII).
	Dir  string
	Name []byte
	// Frames is the most frames that are run (at least 1).
	Frames int
	// UntilReady ends the run when the program has ended: it ran program
	// lines and the interpreter is back at READY (END, STOP, its last line,
	// an error) or in direct mode.
	UntilReady bool
	// Type is typed into the keyboard buffer once the program runs
	// (plain text, see c64emu.Machine.Type; at most 64 characters).
	Type string
	NTSC bool
	// Preload is put into RAM when the program is loaded, before it starts.
	Preload []preload.Block
	// Spans asks the run to time the way from each start of BASIC line
	// SpanFrom to the next start of line SpanTo (Span in the result).
	Spans            bool
	SpanFrom, SpanTo int
	// SpanFromEntry starts the span only at a call (GOSUB) of line SpanFrom,
	// the entry of a SUB. Without the known GOSUB code in the BASIC ROM it
	// falls back to every start of the line (ProfileResult.SpanEntryKnown).
	SpanFromEntry bool
}

// maxBootFrames bounds the frames a ProfileRun waits for the READY prompt
// (a stock C64 is there after about 130; an unknown KERNAL autostarts after
// 3.5 million cycles, 180 frames).
const maxBootFrames = 400

// ProfileResult is what a ProfileRun found.
type ProfileResult struct {
	Profile *basiccost.Profile
	// Routines is the instruction profile of the same run, from the
	// autostart on.
	Routines *profiler.Profile
	// Frames counts from the moment the program is in memory.
	Frames  int
	Started bool // the program ran program lines
	Ended   bool // and went back to direct mode
	Jammed  bool // the CPU stopped on a JAM instruction
	// CountsStarts is false when the BASIC ROM is not the known one: the
	// starts of the lines are not counted then.
	CountsStarts bool
	// Span is the timing of ProfileRun.SpanFrom to SpanTo (nil without
	// one, or with an unknown BASIC ROM).
	Span *basiccost.Span
	// SpanEntryKnown says the span started at the calls of its first line, as
	// SpanFromEntry asked (the ROM has the known GOSUB).
	SpanEntryKnown bool
	NTSC           bool // the run was on an NTSC machine
	// Vars are the variable lookups of the run (PTRGET): nil when the BASIC
	// ROM is not the known one. VarsCut counts searches beyond the cap.
	Vars    []c64emu.VarStat
	VarsCut uint64
}

// VarsOf copies the variable lookups of a machine's BASIC profile, in the
// order of the table (then by name); nil when the ROM is unknown or p is nil.
func VarsOf(p *c64emu.LineProfile) []c64emu.VarStat {
	if p == nil || !p.CountsVars {
		return nil
	}
	out := make([]c64emu.VarStat, 0, len(p.Vars))
	for _, v := range p.Vars {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Pos != b.Pos {
			return a.Pos < b.Pos
		}
		return uint16(a.Name0)<<8|uint16(a.Name1) < uint16(b.Name0)<<8|uint16(b.Name1)
	})
	return out
}

// RunProfile runs r on a new machine as fast as it goes, without picture or
// sound, until its frames are run, the program ended (UntilReady) or ctx
// ends. A cancelled run returns the profile so far and ctx's error.
func RunProfile(ctx context.Context, r ProfileRun) (ProfileResult, error) {
	cfg := c64emu.Config{ROMs: r.ROMs}
	if r.NTSC {
		cfg.Standard = vicii.NTSC
	}
	m, err := c64emu.New(cfg)
	if err != nil {
		return ProfileResult{}, err
	}
	if r.Dir != "" {
		if err := m.Drive().MountFolder(r.Dir); err != nil {
			return ProfileResult{}, err
		}
	}
	if err := m.AutostartNamed(r.Name, r.PRG, c64emu.StartAuto, 0); err != nil {
		return ProfileResult{}, err
	}
	m.AutostartPreload(r.Preload)
	p := m.StartLineProfile()
	res := ProfileResult{CountsStarts: p.CountsStarts, NTSC: r.NTSC}
	if r.Spans && p.CountsStarts {
		p.Span = &c64emu.LineSpan{From: r.SpanFrom, To: r.SpanTo, FromEntry: r.SpanFromEntry && p.CountsCalls}
		res.SpanEntryKnown = p.Span.FromEntry
	}
	// The boot to READY (about 130 frames) does not count against Frames.
	for boot := 0; m.AutostartPending() && boot < maxBootFrames; boot++ {
		if boot%25 == 0 {
			if err := ctx.Err(); err != nil {
				res.Profile, res.Routines = ProfileOf(p), RoutineProfileOf(p)
				return res, err
			}
		}
		if m.RunFrame() == c64emu.StopJam {
			res.Jammed = true
			res.Profile, res.Routines = ProfileOf(m.StopLineProfile()), RoutineProfileOf(p)
			res.Vars, res.VarsCut = VarsOf(p), p.VarsCut
			return res, nil
		}
	}
	typed := r.Type == ""
	var cerr error
	for res.Frames < max(r.Frames, 1) {
		if res.Frames%25 == 0 {
			if cerr = ctx.Err(); cerr != nil {
				break
			}
		}
		stop := m.RunFrame()
		res.Frames++
		if stop == c64emu.StopJam {
			res.Jammed = true
			break
		}
		if !res.Started && p.Elapsed > p.Direct {
			res.Started = true
		}
		if res.Started && !typed {
			typed = true
			m.Type(r.Type)
		}
		if res.Started && (p.CountsStarts && !p.Running || m.PeekRAM(0x3A) == 0xFF) {
			res.Ended = true
			if r.UntilReady {
				break
			}
		}
	}
	lp := m.StopLineProfile()
	res.Profile, res.Routines = ProfileOf(lp), RoutineProfileOf(lp)
	res.Span = SpanOf(lp.Span)
	res.Vars, res.VarsCut = VarsOf(lp), lp.VarsCut
	return res, cerr
}

// SpanOf turns the counts of a line span into a basiccost.Span; nil for nil.
func SpanOf(sp *c64emu.LineSpan) *basiccost.Span {
	if sp == nil {
		return nil
	}
	return basiccost.SpanFromCounts(sp.From, sp.To, sp.Count, sp.MinCycles, sp.MaxCycles, sp.SumCycles,
		sp.MinJiffies, sp.MaxJiffies, sp.SumJiffies, sp.Open)
}
