package profiler

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Runner sends one command to the text monitor of a stopped emulator and
// returns its answer up to the next prompt.
type Runner interface {
	Run(ctx context.Context, cmd string) ([]byte, error)
}

// ErrUnsupported is returned when the emulator has no "prof" command (VICE
// before 3.8).
var ErrUnsupported = errors.New("profiler: this VICE has no profiler")

// Limits of a collection.
const (
	MaxFunctions = 128 // functions whose instructions are read
	flatRows     = 1000
	coverage     = 0.9999 // stop reading functions once this share of the cycles is covered
	// MaxCoverageFunctions is the limit of [CollectAll], which reads every
	// function that ran (code coverage needs the rarely run ones too).
	MaxCoverageFunctions = 2048
)

// InstrStat is the time spent in one instruction.
type InstrStat struct {
	Addr   uint16
	Cycles uint64 // all executions together
	Count  uint64 // executions
	// Func is the entry address of the VICE function (or, for a sampled
	// profile, 0) the instruction ran in; it names code outside the project.
	Func uint16
}

// Profile is what a measurement found, before it is tied to the source.
type Profile struct {
	// Total is every CPU cycle counted (the root of the call graph); Stolen
	// is what the VIC took from the CPU in the functions read, which is not
	// in Total.
	Total, Stolen uint64
	// Funcs are the functions "prof flat" listed, hottest first.
	Funcs []FlatEntry
	// Instrs are the instructions, in address order, where the same address
	// from several functions is added up.
	Instrs []InstrStat
	// Truncated is set when functions were left out (MaxFunctions).
	Truncated bool
	// Sampled marks a profile put together from windows of the CPU history
	// (a VICE without "prof"): the cycles are exact inside each window, but
	// the windows cover only part of the run.
	Sampled bool
	// Windows is how many history windows a sampled profile has.
	Windows int
	// ByAddress marks a profile with no VICE functions (the built-in
	// emulator's): code outside the project is grouped by the ROM routine
	// that holds it, else by its page.
	ByAddress bool
}

// Covered is the number of cycles the instructions account for.
func (p *Profile) Covered() uint64 {
	var n uint64
	for _, i := range p.Instrs {
		n += i.Cycles
	}
	return n
}

// Collect reads the profile from the text monitor of a stopped emulator after
// "prof on" ran for a while. It does not stop or restart the profiler.
func Collect(ctx context.Context, r Runner) (*Profile, error) {
	return collect(ctx, r, MaxFunctions, coverage)
}

// CollectAll is [Collect] without the cut-off at the hottest routines: it
// reads every function that ran, up to [MaxCoverageFunctions], so that the
// instructions of the result are all that executed (Truncated says when the
// limit was hit). It is for code coverage and costs one monitor command per
// function.
func CollectAll(ctx context.Context, r Runner) (*Profile, error) {
	return collect(ctx, r, MaxCoverageFunctions, 2)
}

func collect(ctx context.Context, r Runner, maxFuncs int, cover float64) (*Profile, error) {
	flatCmd := fmt.Sprintf("prof flat %d", flatRows)
	text, err := r.Run(ctx, flatCmd)
	if err != nil {
		return nil, err
	}
	flat, err := ParseFlat(text)
	if err != nil {
		if strings.Contains(string(text), "ERROR") || strings.Contains(strings.ToLower(string(text)), "unknown") {
			return nil, fmt.Errorf("%w: %s", ErrUnsupported, firstLine(text))
		}
		return nil, fmt.Errorf("answer to %q: %w", flatCmd, err)
	}
	p := &Profile{}
	var self uint64
	var funcs []FlatEntry
	for _, e := range flat {
		if e.Root {
			p.Total = e.Total
			continue
		}
		self += e.Self
		if e.Self > 0 {
			funcs = append(funcs, e)
		}
	}
	if p.Total == 0 {
		p.Total = self
	}
	sort.SliceStable(funcs, func(i, j int) bool { return funcs[i].Self > funcs[j].Self })
	p.Funcs = funcs

	by := map[uint16]*InstrStat{}
	var read uint64
	for i, f := range funcs {
		if i >= maxFuncs {
			p.Truncated = true
			break
		}
		if p.Total > 0 && float64(read) >= cover*float64(p.Total) {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cmd := fmt.Sprintf("prof disass %04x", f.Addr)
		text, err := r.Run(ctx, cmd)
		if err != nil {
			return nil, err
		}
		d, err := ParseDisass(text)
		if err != nil && onlyPrompt(text) {
			continue // not a function after all: the monitor answered with its prompt only
		}
		if err != nil {
			return nil, fmt.Errorf("answer to %q: %w", cmd, err)
		}
		p.Stolen += d.Stolen
		for _, row := range d.Rows {
			s := by[row.Addr]
			if s == nil {
				s = &InstrStat{Addr: row.Addr, Func: f.Addr}
				by[row.Addr] = s
			}
			s.Cycles += row.Cycles
			s.Count += row.Count
			read += row.Cycles
		}
	}
	for _, s := range by {
		p.Instrs = append(p.Instrs, *s)
	}
	sort.Slice(p.Instrs, func(i, j int) bool { return p.Instrs[i].Addr < p.Instrs[j].Addr })
	return p, nil
}

func firstLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return clip(s, 120)
}

func onlyPrompt(b []byte) bool {
	s := strings.TrimSpace(string(b))
	return s == "" || strings.HasPrefix(s, "(C:$") && strings.HasSuffix(s, ")") && !strings.Contains(s, "\n")
}
