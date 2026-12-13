// Package guide decides which hint the editor shows in its hint strip: the
// next step of the usual way (project, code, build, run, debug) and hints
// after events (the first build error, a run time error, a raster interrupt
// that is not acknowledged, a slow loop). It is a small state machine with
// no timers and no window code: the window tells it what happened and asks
// what to show.
//
// Every hint can be hidden for now (Skip) or for good (Never); the ones
// hidden for good are kept by the caller between runs (Done, Restore).
package guide

import "sort"

// Hint IDs. The window turns each into text with the message ID "guide_<id>".
const (
	NextProject = "next_project" // no project is open
	NextCode    = "next_code"    // a project is open, nothing built yet
	NextBuild   = "next_build"   // there is code: build it
	NextRun     = "next_run"     // it built: run it
	NextDebug   = "next_debug"   // it ran: try the debugger

	BuildError   = "build_error"   // the first build with errors
	RuntimeError = "runtime_error" // BASIC or machine code stopped with an error
	IRQNoAck     = "irq_no_ack"    // a raster interrupt handler does not acknowledge
	SlowLoop     = "slow_loop"     // the performance lint flagged a slow loop
)

// MaxDone bounds the hints kept as hidden for good.
const MaxDone = 64

// Step is a stage of the usual way.
type Step uint8

// Stages, in order.
const (
	StageNone    Step = iota // no project
	StageProject             // project open
	StageBuilt               // built without errors
	StageRan                 // run
	StageDebug               // debugged
)

// Engine is the state of the guidance.
type Engine struct {
	// Enabled is the setting: false shows nothing.
	Enabled bool

	stage   Step
	pending []string        // event hints raised and not hidden, oldest first
	skipped map[string]bool // hidden for this run
	never   map[string]bool // hidden for good
	hasCode bool            // a source of the project has text
}

// New returns an engine that is on.
func New() *Engine {
	return &Engine{Enabled: true, skipped: map[string]bool{}, never: map[string]bool{}}
}

// Restore sets the hints hidden for good (from the session file).
func (e *Engine) Restore(ids []string) {
	e.never = map[string]bool{}
	for _, id := range ids {
		if len(e.never) < MaxDone && id != "" && len(id) <= 40 {
			e.never[id] = true
		}
	}
}

// Done lists the hints hidden for good, sorted.
func (e *Engine) Done() []string {
	out := make([]string, 0, len(e.never))
	for id := range e.never {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Reset shows every hint again.
func (e *Engine) Reset() {
	e.skipped, e.never = map[string]bool{}, map[string]bool{}
}

// Stage moves the way forward to s; it never goes back, except to StageNone
// or StageProject when a project is opened or closed (SetProject).
func (e *Engine) Stage(s Step) {
	if s > e.stage {
		e.stage = s
	}
}

// SetProject tells that a project was opened or closed. Opening a project
// moves a lower stage to StageProject; closing it goes back to StageNone.
func (e *Engine) SetProject(open bool) {
	switch {
	case !open:
		e.stage, e.pending = StageNone, nil
	case e.stage < StageProject:
		e.stage = StageProject
	}
}

// Raise queues a hint for an event. A hint hidden for good, or already
// queued, is not queued again.
func (e *Engine) Raise(id string) {
	if e.never[id] {
		return
	}
	delete(e.skipped, id)
	for _, p := range e.pending {
		if p == id {
			return
		}
	}
	e.pending = append(e.pending, id)
	if len(e.pending) > 8 {
		e.pending = e.pending[1:]
	}
}

// Clear removes a queued event hint, for example when the build error is
// gone.
func (e *Engine) Clear(id string) {
	out := e.pending[:0]
	for _, p := range e.pending {
		if p != id {
			out = append(out, p)
		}
	}
	e.pending = out
}

// Current is the hint to show now, or false for none: an event hint first,
// else the next step. Nothing is shown when the guidance is off.
func (e *Engine) Current() (string, bool) {
	if !e.Enabled {
		return "", false
	}
	for i := len(e.pending) - 1; i >= 0; i-- {
		if id := e.pending[i]; !e.skipped[id] && !e.never[id] {
			return id, true
		}
	}
	id := e.nextStep()
	if id == "" || e.skipped[id] || e.never[id] {
		return "", false
	}
	return id, true
}

// NextStep is the next hint of the usual way whatever is hidden or turned
// off, or "" at the end of the way. The "Next step" command asks for it.
func (e *Engine) NextStep() string { return e.nextStep() }

func (e *Engine) nextStep() string {
	switch e.stage {
	case StageNone:
		return NextProject
	case StageProject:
		if e.hasCode {
			return NextBuild
		}
		return NextCode
	case StageBuilt:
		return NextRun
	case StageRan:
		return NextDebug
	}
	return ""
}

// HasCode tells whether a source of the open project has text: the next
// step is then to build, not to write.
func (e *Engine) HasCode(has bool) { e.hasCode = has }

// Skip hides a hint until the program is started again (or Reset).
func (e *Engine) Skip(id string) { e.skipped[id] = true }

// Never hides a hint for good: it is in Done, which the caller keeps.
func (e *Engine) Never(id string) {
	if len(e.never) < MaxDone {
		e.never[id] = true
	}
}
