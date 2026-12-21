package ui

import (
	"image"
	"io"
	"path/filepath"
	"time"

	"gioui.org/widget"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/flow"
	"pagezero/internal/fsutil"
	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/profiler"
	"pagezero/internal/project"
)

// The Flow view: the call graph of the program's routines and the chain of
// its raster interrupt handlers (package flow), as a bottom panel. The graph
// is built on a goroutine from the built-in assembler's result, or from the
// last build's debug information for an external assembler; it is built when
// the view opens and again after a build or a save of an assembly file while
// the view is open. A hidden view does nothing.

const (
	flowStep       = 400 // routines more per "N more"
	flowDoubleTime = 400 * time.Millisecond
	maxPRGBytes    = 0x10002
)

type flowRow struct {
	text string
	head bool // a heading
	node int  // the routine a click selects, -1 for none
}

type flowState struct {
	visible bool
	root    string
	g       *flow.Graph
	lay     *flow.Layout
	limit   int
	doc     string // the entry source the graph is of
	tool    string // the assembler of a graph from a build
	whyNone string // the message key when there is no graph
	busy    bool
	again   bool
	dirty   bool
	lastBld any
	lastTL  *profiler.Timeline

	sel        int // the selected routine, -1 for none
	zoom       float32
	panX, panY float32
	fitReq     bool
	fitAll     bool        // the fit was asked for: it may go below the readable zoom
	hintBtn    btnState    // the hint that runs Fit
	focusHint  bool        // give the hint the key focus in the next frame (the keyboard test)
	outside    int         // routines outside the canvas in the last frame (the hint in the header)
	touched    bool        // the user zoomed or panned since the graph came
	fitSize    image.Point // the canvas size of the last fit
	focusReq   bool
	closeReq   bool
	jump       int // the routine to open in the editor, -1 for none
	ntsc       bool
	filter     widget.Editor
	filterQ    string
	matches    []int
	matchAt    int
	measured   int
	measStale  bool
	sideTop    int
	tag        hit
	drag       bool
	dragMoved  bool
	dragLast   [2]float32
	clickNode  int
	clickAt    time.Time
	closeBtn   btnState
	refreshBtn btnState
	fitBtn     btnState
	zoomInBtn  btnState
	zoomOutBtn btnState
	timingBtn  btnState
	rowBtns    []btnState
	moreBtn    btnState
	geo        flowGeo
}

func (s *state) registerFlowCommands() {
	f := &s.flow
	f.sel, f.jump, f.clickNode, f.zoom = -1, -1, -1, 1
	f.filter.SingleLine = true
	s.disp.On(ide.CmdViewFlow, s.toggleFlow)
	s.disp.On(ide.CmdFlowRefresh, func() {
		if why := s.flowReason(ide.CmdFlowRefresh); why != "" {
			s.status = why
			return
		}
		s.flowReload()
	})
}

// flowDoc is the project-relative entry source the graph is made from: the
// shown assembly file, else the source of the first assembly target.
func (s *state) flowDoc() string {
	p := s.ws.Project
	if p == nil {
		return ""
	}
	if t := s.fgroup().cur(); t != nil && isAsm(t.od) {
		if rel := s.relPath(t.od); rel != "" {
			return rel
		}
	}
	for i := range p.Targets {
		t := &p.Targets[i]
		if len(t.Sources) == 0 {
			continue
		}
		lang := t.Language
		if lang == project.LangAuto {
			lang = pzbuild.LanguageOf(t.Sources[0])
		}
		if lang != project.LangASM {
			continue
		}
		if abs, err := p.Resolve(t.Sources[0]); err == nil {
			if rel, ok := p.Rel(abs); ok {
				return rel
			}
		}
	}
	return ""
}

// flowBuild is the last build when the graph can come from it.
func (s *state) flowBuild() *pzbuild.Result {
	r := s.ctl.Status().Result
	if r != nil && r.OK && r.Debug != nil && r.Output != "" && r.Language == project.LangASM {
		return r
	}
	return nil
}

// flowReason is "" when a command can run, else why not.
func (s *state) flowReason(c ide.Command) string {
	switch {
	case !s.wsLoaded || s.ws.Project == nil || s.ws.Implicit:
		return s.tr.T("why_flow_project")
	case s.flowDoc() == "" && s.flowBuild() == nil:
		return s.tr.T("why_flow_lang")
	case c == ide.CmdFlowRefresh && !s.flow.visible:
		return s.tr.T("why_flow_hidden")
	case c == ide.CmdFlowRefresh && s.flow.busy:
		return s.tr.T("why_flow_busy")
	}
	return ""
}

func (s *state) toggleFlow() {
	f := &s.flow
	if !f.visible {
		if why := s.flowReason(ide.CmdViewFlow); why != "" {
			s.status = why
			return
		}
	}
	f.visible = !f.visible
	if f.visible {
		f.focusReq = true
		s.closeMenus()
		if f.g == nil || f.dirty || f.root != s.ws.Project.Root {
			s.flowReload()
		}
	} else {
		s.focus = true
	}
}

// flowPoll runs every frame; while the view is hidden it does nothing.
func (s *state) flowPoll() {
	f := &s.flow
	if !f.visible {
		return
	}
	if !s.wsLoaded || s.ws.Project == nil {
		return
	}
	if f.root != s.ws.Project.Root {
		f.g, f.lay, f.sel = nil, nil, -1
		s.flowReload()
		return
	}
	if r := s.ctl.Status().Result; r != nil && any(r) != f.lastBld {
		f.lastBld = r
		s.flowReload()
	}
	if tl := s.keep.tl; tl != f.lastTL || (tl != nil && s.keep.tlStale != f.measStale) {
		f.lastTL = tl
		s.flowMeasure()
	}
}

// flowSaved notes that an assembly file was saved: the graph is built again
// when the view is open, else at the next opening.
func (s *state) flowSaved(od *openDoc) {
	if od == nil || !isAsm(od) {
		return
	}
	if s.flow.visible {
		s.flowReload()
	} else {
		s.flow.dirty = true
	}
}

// flowReload builds the graph on a goroutine.
func (s *state) flowReload() {
	f := &s.flow
	if s.ws.Project == nil {
		return
	}
	if f.busy {
		f.again = true
		return
	}
	f.busy = true
	p := s.ws.Project
	doc := s.flowDoc()
	var job gutter.Job
	if doc != "" {
		buf, big := s.gutBuffers()
		job = gutter.Job{Project: p, Doc: doc, Buffers: buf, TooBig: big}
	}
	res := s.flowBuild()
	cpu := s.cpuVariant()
	limit := max(f.limit, flow.DefaultLimit)
	s.bg(func() func() {
		g, tool, why := flowCompute(job, res, cpu)
		var lay *flow.Layout
		if g != nil {
			lay = g.Layout(limit)
		}
		return func() {
			f.busy = false
			if s.ws.Project != p {
				return
			}
			f.root, f.dirty = p.Root, false
			f.g, f.lay, f.limit, f.doc, f.tool, f.whyNone = g, lay, limit, doc, tool, why
			if f.sel >= 0 && (g == nil || f.sel >= len(g.Nodes) || !lay.Shown(f.sel)) {
				f.sel = -1
			}
			f.matches, f.matchAt = nil, 0
			f.fitReq, f.touched, f.fitAll = true, false, false
			f.sideTop = 0
			s.flowMeasure()
			s.flowFilterChanged(false)
			if f.again {
				f.again = false
				s.flowReload()
			}
		}
	})
}

// flowCompute assembles and analyses; it runs off the UI goroutine. why is a
// message key when there is no graph.
func flowCompute(job gutter.Job, res *pzbuild.Result, cpu m6502.Variant) (g *flow.Graph, tool, why string) {
	if job.Project != nil {
		if r := gutter.Assemble(job); r != nil && r.OK() && len(r.Items) > 0 {
			return flow.Build(flow.FromZpasm(r, cpu)), "", ""
		}
	}
	if res != nil {
		if prg, err := readCappedFile(res.Output, maxPRGBytes); err == nil {
			in := flow.FromBuild(res.Debug, prg, cpu)
			if len(in.Insns) > 0 {
				return flow.Build(in), res.Tool, ""
			}
		}
	}
	return nil, "", "flow_err_asm"
}

func readCappedFile(path string, n int64) ([]byte, error) {
	fh, err := fsutil.OpenRegular(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return io.ReadAll(io.LimitReader(fh, n))
}

// flowMeasure puts the measured lines of the last raster timeline on the
// routines, unless the timeline is of an older build.
func (s *state) flowMeasure() {
	f := &s.flow
	f.measured, f.measStale = 0, false
	if f.g == nil {
		return
	}
	tl := s.keep.tl
	if tl == nil {
		f.g.Overlay(nil)
		return
	}
	if s.keep.tlStale {
		f.measStale = true
		f.g.Overlay(nil)
		return
	}
	var ms []flow.Measure
	for _, st := range tl.Stats(profiler.Merged) {
		if st.Project {
			ms = append(ms, flow.Measure{Name: st.Name, Addr: int(st.Addr), First: st.First, Last: st.Last, Cycles: st.Cycles})
		}
	}
	f.measured = f.g.Overlay(ms)
}

// flowFilterChanged reads the filter field; the first match is selected and
// shown when sel is set.
func (s *state) flowFilterChanged(sel bool) {
	f := &s.flow
	q := f.filter.Text()
	if q == f.filterQ && sel {
		return
	}
	f.filterQ = q
	f.matches, f.matchAt = nil, 0
	if f.g == nil {
		return
	}
	f.matches = f.g.Find(q)
	if sel && len(f.matches) > 0 {
		s.flowSelect(f.matches[0], true)
	}
}

// flowSelect selects a routine, makes it shown and says what it is.
func (s *state) flowSelect(id int, reveal bool) {
	f := &s.flow
	if f.g == nil || id < 0 || id >= len(f.g.Nodes) {
		return
	}
	if !f.lay.Shown(id) {
		f.limit = f.g.LimitFor(id, f.limit, flowStep)
		f.lay = f.g.Layout(f.limit)
	}
	f.sel = id
	f.sideTop = 0
	if reveal {
		f.geo.reveal = true
	}
	n := &f.g.Nodes[id]
	s.status = s.tr.TF("flow_selected", map[string]any{"Name": n.Name, "In": len(f.g.In[id]), "Out": len(f.g.Out[id])})
}

// flowMove handles an arrow key: Right goes to a routine the selection leads
// to, Left to one that leads to it (pressed again, to the next one), Down and
// Up to the next and the previous routine in reading order.
func (s *state) flowMove(dx, dy int) {
	f := &s.flow
	if f.g == nil || f.lay == nil || len(f.lay.Nodes) == 0 {
		return
	}
	if f.sel < 0 || !f.lay.Shown(f.sel) {
		s.flowSelect(f.lay.Nodes[0], true)
		return
	}
	if dy != 0 {
		i := 0
		for k, id := range f.lay.Nodes {
			if id == f.sel {
				i = k
			}
		}
		i = min(max(i+dy, 0), len(f.lay.Nodes)-1)
		s.flowSelect(f.lay.Nodes[i], true)
		return
	}
	var edges []int
	if dx > 0 {
		edges = f.g.Out[f.sel]
	} else {
		edges = f.g.In[f.sel]
	}
	if len(edges) == 0 {
		return
	}
	// The neighbour that is nearest in rows (the one the eye follows), shown
	// ones first; the side list reaches the others.
	best, bestD := -1, 1<<30
	for _, ei := range edges {
		e := &f.g.Edges[ei]
		o := e.To
		if dx < 0 {
			o = e.From
		}
		if o == f.sel {
			continue
		}
		d := 1 << 20
		if f.lay.Shown(o) {
			d = abs(f.lay.Row[o] - f.lay.Row[f.sel])
		}
		if d < bestD || d == bestD && o < best {
			best, bestD = o, d
		}
	}
	if best >= 0 {
		s.flowSelect(best, true)
	}
}

// flowOpen opens the source of a routine.
func (s *state) flowOpen(id int) {
	f := &s.flow
	if f.g == nil || id < 0 || id >= len(f.g.Nodes) {
		return
	}
	n := &f.g.Nodes[id]
	if n.File == "" || n.Line <= 0 {
		s.status = s.tr.TF("flow_nofile", map[string]any{"Name": n.Name})
		return
	}
	s.openFileLine(n.File, n.Line, 0)
}
