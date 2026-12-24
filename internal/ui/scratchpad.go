package ui

import (
	"context"
	"image"
	"io"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/widget"

	"pagezero/internal/asmtest"
	"pagezero/internal/ide"
	"pagezero/internal/scratchpad"
)

// The scratchpad is a bottom panel where 6502 instructions are typed and run
// at once on the built-in core (package asmtest, the machine of the 6502 unit
// tests), without VICE. Registers and memory stay from one entry to the
// next, like a REPL, until Reset. An entry is assembled with the built-in
// assembler and runs in the background; the panel shows the registers, the
// flags, the cycles and the bytes the run changed. While the panel is hidden
// nothing is drawn and nothing runs.

const (
	// scratchMaxEntries and scratchMaxHistory bound what the panel keeps.
	scratchMaxEntries = 200
	scratchMaxHistory = 100
)

// padResult is what the panel shows below the input: the machine after the
// last run, or the errors of the entry that did not assemble.
type padResult struct {
	out   asmtest.Outcome
	ok    bool // out is valid
	diags []scratchpad.Diag
	fail  bool // the run itself failed (a bug)
}

// scratchUI is the state of the scratchpad panel.
type scratchUI struct {
	visible  bool
	inited   bool
	focusReq bool
	closeReq bool
	ed       widget.Editor

	sess    *asmtest.Session // nil until the first run and after a reset
	res     *padResult
	entries []string // the entries that ran, oldest first
	running bool
	symbols bool // the labels of the last build can be used

	// The history of what was typed, newest first, and the walk through it.
	hist    []string
	histPos int // -1: not walking
	draft   string
	histSet string

	scroll          int // pixels the output is scrolled
	contentH, viewH int // of the output, in the last frame

	btnRun, btnReset, btnCopy, btnClose, btnSym btnState
	outTag                                      hit
	// rects of the last frame (panel coordinates), for the tests.
	rects struct{ run, reset, copy, sym, input, out image.Rectangle }
	rows  []string // the text rows drawn in the last frame, for the tests
}

func (p *scratchUI) init() {
	if p.inited {
		return
	}
	p.inited = true
	p.ed.Submit = true // Enter runs, Shift+Enter adds a line
	p.ed.MaxLen = scratchpad.MaxSource
	p.histPos = -1
}

func (s *state) registerScratchpadCommands() {
	s.disp.On(ide.CmdViewScratchpad, s.toggleScratchpad)
	s.disp.On(ide.CmdScratchpadRun, s.scratchRun)
	s.disp.On(ide.CmdScratchpadReset, s.scratchReset)
	s.disp.On(ide.CmdScratchpadCopy, s.scratchCopy)
	s.disp.On(ide.CmdScratchpadSymbols, func() { s.pad.symbols = !s.pad.symbols })
}

func (s *state) toggleScratchpad() {
	p := &s.pad
	p.init()
	if p.visible && s.capst.collapsed["pad"] {
		// The command that opens a collapsed panel expands it.
		s.capst.raise("pad")
		p.focusReq = true
		s.closeMenus()
		return
	}
	p.visible = !p.visible
	if p.visible {
		p.focusReq = true
		s.closeMenus()
	} else {
		s.focus = true
	}
}

// scratchSource is what is typed, with line ends as "\n" and no blank end.
func (p *scratchUI) source() string {
	t := strings.ReplaceAll(p.ed.Text(), "\r\n", "\n")
	return strings.TrimRight(t, " \t\r\n")
}

// scratchCmdState says whether a scratchpad command can run, and the reason
// key when it cannot.
func (s *state) scratchCmdState(c ide.Command) (bool, string) {
	p := &s.pad
	p.init()
	switch c {
	case ide.CmdScratchpadRun:
		if p.running {
			return false, "running"
		}
		return p.source() != "", "empty"
	case ide.CmdScratchpadReset:
		if p.running {
			return false, "running"
		}
		return p.sess != nil || p.res != nil || len(p.entries) > 0, "nothing"
	case ide.CmdScratchpadCopy:
		return len(p.entries) > 0 || p.source() != "", "copy"
	case ide.CmdScratchpadSymbols:
		return p.symbols || s.hasProjectSymbols(), "symbols"
	}
	return true, ""
}

// scratchWhy is the translated reason a scratchpad command cannot run.
func (s *state) scratchWhy(c ide.Command) string {
	on, why := s.scratchCmdState(c)
	if on {
		return ""
	}
	switch why {
	case "running":
		return s.tr.T("why_scratch_running")
	case "empty":
		return s.tr.T("why_scratch_empty")
	case "nothing":
		return s.tr.T("why_scratch_nothing")
	case "copy":
		return s.tr.T("why_scratch_copy")
	}
	return s.tr.T("why_scratch_symbols")
}

// hasProjectSymbols says whether the last build left labels to use.
func (s *state) hasProjectSymbols() bool {
	res := s.ctl.Status().Result
	return res != nil && res.OK && res.Debug != nil && len(res.Debug.Symbols()) > 0
}

// scratchSymbols reads the project's labels from the last build.
func (s *state) scratchSymbols() map[string]int64 {
	res := s.ctl.Status().Result
	if res == nil || !res.OK || res.Debug == nil {
		return nil
	}
	syms := res.Debug.Symbols()
	names := make([]string, len(syms))
	addrs := make([]uint16, len(syms))
	for i, sy := range syms {
		names[i], addrs[i] = sy.Name, sy.Addr
	}
	return scratchpad.Symbols(names, addrs)
}

// scratchRun assembles what is typed and runs it in the background.
func (s *state) scratchRun() {
	p := &s.pad
	p.init()
	if on, _ := s.scratchCmdState(ide.CmdScratchpadRun); !on {
		s.status = s.scratchWhy(ide.CmdScratchpadRun)
		return
	}
	if !p.visible {
		p.visible = true
	}
	src := p.source()
	p.remember(src)
	p.running = true
	var syms map[string]int64
	if p.symbols {
		syms = s.scratchSymbols()
	}
	var roms func() ([]byte, []byte, []byte, error)
	if s.machineProfile().IsC64() {
		roms = s.ctl.C64ROMs
	}
	sess := p.sess
	s.status = s.tr.T("scratch_running")
	s.bg(func() (done func()) {
		defer func() {
			if r := recover(); r != nil {
				_ = r
				done = func() {
					p.running = false
					p.res = &padResult{fail: true}
				}
			}
		}()
		entry, diags := scratchpad.Assemble(src, syms)
		if len(diags) > 0 {
			return func() {
				p.running = false
				p.res = &padResult{diags: diags}
				p.scroll = 0
				s.status = s.tr.T("scratch_status_errors")
			}
		}
		if sess == nil {
			var rs *asmtest.ROMs
			if roms != nil {
				if b, k, c, err := roms(); err == nil {
					rs = &asmtest.ROMs{Basic: b, Kernal: k, Chargen: c}
				}
			}
			sess = asmtest.NewSession(rs)
		}
		out := sess.Run(context.Background(), entry, scratchpad.CycleLimit, scratchpad.MaxChanges)
		return func() {
			p.running = false
			p.sess = sess
			p.res = &padResult{out: out, ok: true}
			p.scroll = 0
			p.entries = append(p.entries, src)
			if len(p.entries) > scratchMaxEntries {
				p.entries = append(p.entries[:0], p.entries[len(p.entries)-scratchMaxEntries:]...)
			}
			p.ed.SetText("")
			p.histPos = -1
			p.focusReq = true
			s.status = s.tr.TF("scratch_status_ran", map[string]any{"Cycles": s.scratchCycles(out.Cycles)})
		}
	})
}

// remember puts an entry first in the history (once when repeated).
func (p *scratchUI) remember(src string) {
	p.histPos = -1
	if len(p.hist) > 0 && p.hist[0] == src {
		return
	}
	p.hist = append([]string{src}, p.hist...)
	if len(p.hist) > scratchMaxHistory {
		p.hist = p.hist[:scratchMaxHistory]
	}
}

// walk moves through the history: dir 1 goes to an older entry, -1 to a
// newer one and, past the newest, back to what was being typed.
func (p *scratchUI) walk(dir int) {
	switch {
	case dir > 0:
		if len(p.hist) == 0 || p.histPos+1 >= len(p.hist) {
			return
		}
		if p.histPos < 0 {
			p.draft = p.ed.Text()
		}
		p.histPos++
	case p.histPos >= 0:
		p.histPos--
	default:
		return
	}
	t := p.draft
	if p.histPos >= 0 {
		t = p.hist[p.histPos]
	}
	p.histSet = t
	p.ed.SetText(t)
	n := len([]rune(t))
	p.ed.SetCaret(n, n)
}

// scratchReset puts the machine back in its starting state.
func (s *state) scratchReset() {
	p := &s.pad
	p.init()
	if on, _ := s.scratchCmdState(ide.CmdScratchpadReset); !on {
		s.status = s.scratchWhy(ide.CmdScratchpadReset)
		return
	}
	p.sess, p.res, p.entries, p.scroll = nil, nil, nil, 0
	s.status = s.tr.T("scratch_status_reset")
}

// scratchCopy puts the entries (and what is typed but not run) on the
// clipboard as source.
func (s *state) scratchCopy() {
	p := &s.pad
	p.init()
	if on, _ := s.scratchCmdState(ide.CmdScratchpadCopy); !on {
		s.status = s.scratchWhy(ide.CmdScratchpadCopy)
		return
	}
	lines := append([]string(nil), p.entries...)
	if t := p.source(); t != "" {
		lines = append(lines, t)
	}
	text := strings.Join(lines, "\n") + "\n"
	if s.gtx.Ops != nil {
		s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
	}
	s.status = s.tr.T("scratch_status_copied")
}

// scratchCycles is "N cycles" with the right Polish plural form.
func (s *state) scratchCycles(n uint64) string {
	d := map[string]any{"N": strconv.FormatUint(n, 10)}
	switch plCount(int(min(n, 1<<30))) {
	case 0:
		return s.tr.TF("scratch_cycles_one", d)
	case 1:
		return s.tr.TF("scratch_cycles_few", d)
	}
	return s.tr.TF("scratch_cycles_many", d)
}
