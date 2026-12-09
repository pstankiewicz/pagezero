package ide

import (
	"context"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// Run time errors of BASIC programs: every plain run of a BASIC or
// structured BASIC program is watched (debugger.WatchBasic), and what the
// interpreter stops with is published in Status.Runtime at its source line.

// maxRuntime bounds Status.Runtime.
const maxRuntime = 16

// RuntimeEvent is a stop of a BASIC program in a plain run.
type RuntimeEvent struct {
	Kind      debugger.BasicRunKind
	Err       int    // the error number for debugger.BasicRunError
	Text      string // "?BAD SUBSCRIPT ERROR", "BREAK", "END"
	BasicLine int    // the BASIC line number; -1 unknown
	// File and Line are the source line: a project-relative path and a
	// 1-based line; File is "" when the line has no source.
	File string
	Line int
	// Vars are the variables when the program stopped (bounded); nil when
	// they could not be read.
	Vars []basicvars.Var
	// Structured is set for a structured BASIC program (BasicLine is a
	// line of the compiled listing).
	Structured bool
	// Machine is set for an error of a machine code program (Kind, Err and
	// BasicLine mean nothing then); File and Line are the source line of
	// the program counter, or of the call that led there.
	Machine *debugger.MachineEvent
}

// isBasic reports whether a build is a BASIC program the watch understands.
func isBasic(res *build.Result) bool {
	return res.Language == project.LangBASIC || res.Language == project.LangSBASIC
}

// startWatch installs the watch of a BASIC run; nil when it cannot (the
// program then runs unwatched).
func (c *Controller) startWatch(ctx context.Context, sess Session, res *build.Result, set settings.Settings) BasicWatcher {
	c.mu.Lock()
	c.runGen++
	gen := c.runGen
	c.mu.Unlock()
	lines := NewBasicLines(res.Debug)
	structured := res.Language == project.LangSBASIC
	opt := debugger.BasicWatchOptions{
		Lock:    &c.mon,
		Dialect: res.Dialect != "",
		Hold:    set.Debug.BasicErrorStop,
		Notify: func(ev debugger.BasicRunEvent) {
			re := RuntimeEvent{Kind: ev.Kind, Err: ev.Err, Text: ev.Text, BasicLine: ev.Line, Structured: structured}
			if ev.Line >= 0 && ev.Line <= 0xFFFF && lines != nil {
				if file, line, ok := lines.LineAt(uint16(ev.Line)); ok {
					re.File, re.Line = file, line
				}
			}
			if ev.Vars != nil {
				re.Vars = ev.Vars.Vars
			}
			c.addRuntime(gen, re)
		},
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	w, err := c.deps.WatchBasic(wctx, sess, opt)
	if err != nil {
		return nil
	}
	return w
}

// addRuntime publishes a stop of the run of generation gen, unless a newer
// run started since.
func (c *Controller) addRuntime(gen uint64, re RuntimeEvent) {
	c.mu.Lock()
	if c.runGen != gen {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.publish(func(st *Status) {
		if len(st.Runtime) >= maxRuntime {
			return
		}
		st.Runtime = append(append([]RuntimeEvent(nil), st.Runtime...), re)
		st.RuntimeSeq++
	}, false)
}
