package ui

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync/atomic"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/debuginfo"
	"pagezero/internal/flow"
	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/vicii"
	"pagezero/internal/zpasm"
)

// The Frame X-ray: one frame of the program drawn cycle by cycle, one cell per
// cycle (63 by 312 on PAL, 65 by 263 on NTSC), coloured by who had the bus.
// The program runs on the model of package vicii (the built-in 6502 core and
// a model of the VIC-II bus timing), not in VICE: VICE's monitor cannot tell
// what happened in a cycle. The program is the built-in assembler's result for
// the entry source (as the Flow view), or the last build's program file when
// the project uses another assembler. The run is on a goroutine and can be
// cancelled; a hidden view does nothing.

const (
	xrayDefaultFrame = 2
	maxXrayFrame     = vicii.MaxFrame
)

// xrayLayers are the marks that can be drawn over the cells.
const (
	xrayBadlines = 1 << iota
	xraySprites
	xrayBorder
	xrayIRQ
	xrayWrites
	xrayNumLayers = 5
)

type xrayRow struct {
	text   string
	head   bool
	swatch int // owner index + 1 for a colour swatch, 0 for none
}

type xrayState struct {
	visible bool
	root    string
	frame   int
	ntsc    bool
	layers  int

	rec   *vicii.Recording
	fr    *vicii.Frame
	stats vicii.Stats
	loc   *xrayLoc
	doc   string // the entry source the program is from
	tool  string // the assembler of a program from a build
	// whyNone is the message key when there is nothing to show.
	whyNone   string
	cancelled bool

	busy    bool
	runRoot string // the project root the run that is going belongs to
	cancel  context.CancelFunc
	gen     int
	prog    atomic.Int64 // permille of the run done
	dirty   bool
	lastBld any

	// The selected cell (a line and a cycle, 1-based) and the one under the
	// pointer.
	selOK         bool
	selLine, selX int
	hoverOK       bool
	hoverLine     int
	hoverX        int
	hoverAt       [2]int

	cell       float32 // dp per cycle
	panX, panY float32
	fitReq     bool
	revealReq  bool
	focusReq   bool
	closeReq   bool
	jumpReq    bool
	sideTop    int
	tag        hit
	drag       bool
	dragMoved  bool
	dragLast   [2]float32

	closeBtn   btnState
	refreshBtn btnState
	fitBtn     btnState
	zoomInBtn  btnState
	zoomOutBtn btnState
	prevBtn    btnState
	nextBtn    btnState
	timingBtn  btnState
	layerBtns  [xrayNumLayers]btnState
	jumpBtn    btnState
	geo        xrayGeo
}

func (s *state) registerXrayCommands() {
	x := &s.xray
	x.frame, x.cell, x.layers = xrayDefaultFrame, 6, xrayBadlines|xraySprites|xrayIRQ|xrayWrites
	s.disp.On(ide.CmdDebugFrameXray, s.toggleXray)
	s.disp.On(ide.CmdXrayRefresh, func() {
		if why := s.xrayReason(ide.CmdXrayRefresh); why != "" {
			s.status = why
			return
		}
		s.xrayReload()
	})
}

// xrayReason is "" when a command can run, else why not.
func (s *state) xrayReason(c ide.Command) string {
	switch {
	case !s.wsLoaded || s.ws.Project == nil || s.ws.Implicit:
		return s.tr.T("why_xray_project")
	case s.flowDoc() == "" && s.flowBuild() == nil:
		return s.tr.T("why_xray_lang")
	case c == ide.CmdXrayRefresh && !s.xray.visible:
		return s.tr.T("why_xray_hidden")
	}
	return ""
}

func (s *state) toggleXray() {
	x := &s.xray
	if !x.visible {
		if why := s.xrayReason(ide.CmdDebugFrameXray); why != "" {
			s.status = why
			return
		}
	}
	x.visible = !x.visible
	if x.visible {
		x.focusReq = true
		s.closeMenus()
		if x.rec == nil || x.dirty || x.root != s.ws.Project.Root {
			s.xrayReload()
		}
	} else {
		if x.cancel != nil {
			x.cancel()
		}
		s.focus = true
	}
}

// xrayPoll runs every frame; while the view is hidden it does nothing.
func (s *state) xrayPoll() {
	x := &s.xray
	if !x.visible || !s.wsLoaded || s.ws.Project == nil {
		return
	}
	if root := s.ws.Project.Root; x.root != root {
		// x.root is set when a run ends, so while the first run of a project
		// is going it still differs: do not cancel and restart it every
		// frame (a slow run, such as under the race detector, never ended).
		// A run of another project is cancelled and its picture cleared.
		if !x.busy || x.runRoot != root {
			x.rec, x.fr, x.selOK = nil, nil, false
			s.xrayReload()
		}
		return
	}
	if r := s.ctl.Status().Result; r != nil && any(r) != x.lastBld {
		x.lastBld = r
		s.xrayReload()
	}
}

// xraySaved notes that an assembly file was saved: the frame is run again when
// the view is open, else at the next opening.
func (s *state) xraySaved(od *openDoc) {
	if od == nil || !isAsm(od) {
		return
	}
	if s.xray.visible {
		s.xrayReload()
	} else {
		s.xray.dirty = true
	}
}

// xrayReload runs the program on a goroutine; a run that is going is cancelled.
func (s *state) xrayReload() {
	x := &s.xray
	if s.ws.Project == nil {
		return
	}
	if x.cancel != nil {
		x.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	x.cancel = cancel
	x.gen++
	gen := x.gen
	x.busy, x.cancelled = true, false
	x.runRoot = s.ws.Project.Root
	x.prog.Store(0)
	p := s.ws.Project
	doc := s.flowDoc()
	var job gutter.Job
	if doc != "" {
		buf, big := s.gutBuffers()
		job = gutter.Job{Project: p, Doc: doc, Buffers: buf, TooBig: big}
	}
	res := s.flowBuild()
	cpu := s.cpuVariant()
	variant := vicii.PAL
	if x.ntsc {
		variant = vicii.NTSC
	}
	frame := min(max(x.frame, 0), maxXrayFrame)
	prog := &x.prog
	s.bg(func() func() {
		rec, loc, tool, why, err := xrayCompute(ctx, job, res, cpu, variant, frame, func(f float64) { prog.Store(int64(f * 1000)) })
		return func() {
			if gen != x.gen {
				return // a newer run replaced this one
			}
			x.busy, x.cancel = false, nil
			cancel()
			if s.ws.Project != p {
				return
			}
			if errors.Is(err, context.Canceled) {
				x.cancelled = true
				s.status = s.tr.T("xray_cancelled")
				return
			}
			x.root, x.dirty = p.Root, false
			x.rec, x.loc, x.doc, x.tool, x.whyNone = rec, loc, doc, tool, why
			x.fr, x.stats = nil, vicii.Stats{}
			if rec != nil {
				x.fr = rec.Frame(0)
				x.stats = x.fr.Stats()
			}
			if x.fr != nil && !x.selOK {
				x.selOK, x.selLine, x.selX = true, 0, 1
			}
			x.fitReq = true
			x.sideTop = 0
		}
	})
}

// xrayCompute assembles and runs; it runs off the UI goroutine. why is a
// message key when there is nothing to show; a cancelled run returns the
// context's error.
func xrayCompute(ctx context.Context, job gutter.Job, res *pzbuild.Result, cpu m6502.Variant, v vicii.Variant, frame int, progress func(float64)) (rec *vicii.Recording, loc *xrayLoc, tool, why string, err error) {
	var prg []byte
	start := -1
	if job.Project != nil {
		if r := gutter.Assemble(job); r != nil && r.OK() && len(r.Items) > 0 {
			prg = r.PRG()
			start = flow.FromZpasm(r, cpu).Start
			loc = newXrayLoc(r)
		}
	}
	if prg == nil && res != nil {
		if b, e := readCappedFile(res.Output, maxPRGBytes); e == nil {
			in := flow.FromBuild(res.Debug, b, cpu)
			if len(in.Insns) > 0 {
				prg, start, tool = b, in.Start, res.Tool
				loc = &xrayLoc{info: res.Debug}
			}
		}
	}
	if len(prg) < 3 {
		return nil, nil, "", "xray_err_asm", nil
	}
	if start < 0 || start > 0xFFFF {
		start = 0
	}
	rec, err = vicii.Record(ctx, vicii.Job{PRG: prg, Variant: v, Start: uint16(start), Frame: frame}, progress)
	switch {
	case errors.Is(err, context.Canceled):
		return nil, nil, "", "", err
	case err != nil:
		return nil, nil, "", "xray_err_run", nil
	}
	return rec, loc, tool, "", nil
}

// xrayLoc finds the source line of an address: from the built-in assembler's
// items or from a build's debug information.
type xrayLoc struct {
	items []xrayItem // by address
	info  *debuginfo.Info
}

type xrayItem struct {
	addr, end int
	file      string
	line      int
}

// newXrayLoc indexes the bytes of an assembly by address. // cover an address (overlapping blocks) the later one in the address order
// wins, which is the one the program really holds.
func newXrayLoc(r *zpasm.Result) *xrayLoc {
	l := &xrayLoc{}
	for i := range r.Items {
		it := &r.Items[i]
		if len(it.Bytes) == 0 || it.File == "" || it.Line <= 0 || len(l.items) >= 1<<17 {
			continue
		}
		l.items = append(l.items, xrayItem{addr: it.Addr, end: it.Addr + len(it.Bytes), file: it.File, line: it.Line})
	}
	sort.SliceStable(l.items, func(i, j int) bool { return l.items[i].addr < l.items[j].addr })
	return l
}

// at returns the source of the byte at addr.
func (l *xrayLoc) at(addr uint16) (file string, line int, ok bool) {
	if l == nil {
		return "", 0, false
	}
	if l.info != nil {
		if lc, ok := l.info.LineAt(addr); ok && lc.File != "" {
			return lc.File, lc.Line, true
		}
		return "", 0, false
	}
	a := int(addr)
	i := sort.Search(len(l.items), func(i int) bool { return l.items[i].addr > a })
	if i == 0 || a >= l.items[i-1].end {
		return "", 0, false
	}
	it := l.items[i-1]
	return it.file, it.line, true
}

func xrayPercent(n, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round(float64(n)*1000/float64(total)) / 10
}
