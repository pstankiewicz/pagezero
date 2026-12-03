// Package ui holds the Gio user interface of PageZero.
//
// The window redraws only in response to events: there is no render loop,
// so an idle IDE uses no CPU.
package ui

import (
	"image"
	"image/color"
	"os"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/project"
)

// Options configures Run.
type Options struct {
	Tr    *i18n.Localizer
	Path  string    // file or project folder to open; empty for none
	Bench *Bench    // nil outside budget measurements
	Deps  *ide.Deps // nil for the real settings, build tools and VICE (tests set it)
}

// openDoc is a document and its editor view. Documents stay open (with their
// undo history) when a problem sends the user to another file.
type openDoc struct {
	doc *document.Document
	ed  *view.Editor

	// The project-relative path of the document, cached for the project and
	// the path it was computed for (see state.relPath).
	rel, relPath string
	relProj      *project.Project
}

// Default window size in dp.
const (
	windowWidthDp  = 1024
	windowHeightDp = 720
)

// state is the window's UI state.
type state struct {
	tr *i18n.Localizer
	th *material.Theme

	docs []*openDoc
	cur  *openDoc
	doc  *document.Document // cur.doc
	ed   *view.Editor       // cur.ed

	status string // last message; cleared by the next edit
	focus  bool   // focus the editor on the next frame

	wake    func() // asks for a new frame; safe from any goroutine
	filters []event.Filter
	disp    ide.Dispatcher

	// The project. wsCh delivers the result of ide.Discover, which runs off
	// the UI goroutine; until then wsLoaded is false.
	ws       ide.Workspace
	wsLoaded bool
	wsCh     chan ide.Workspace

	ctl     *ide.Controller
	seq     uint64 // last controller status seen
	diagSeq uint64
	probs   *problems.List
	panel   problemsPanel

	// The debugger. dbg exists only while a debug session does.
	dbg       *debugUI
	dbgStatus ide.DebugStatus
	execDoc   *openDoc // the document showing the stop line
	marks     map[int]ide.Breakpoint
	markFile  string
	markSeq   uint64

	// The graphics editors; a few nil fields until one is opened.
	gfx gfxState
}

// newState builds the UI state without a window. wake is called from other
// goroutines when something changed and a frame is due.
func newState(opts Options, wake func()) *state {
	th := material.NewTheme()
	// Embedded fonts only: scanning system fonts costs startup time.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(gofont.Regular(), view.MonoFaces()...)))
	th.Palette.Bg = view.DefaultStyle.Gutter
	th.Palette.Fg = color.NRGBA{R: 0x9d, G: 0xa5, B: 0xb4, A: 0xff}
	th.TextSize = 13

	deps := ide.DefaultDeps()
	if opts.Deps != nil {
		deps = *opts.Deps
	}
	s := &state{
		tr: opts.Tr, th: th, focus: true, wake: wake,
		filters: ide.Filters(),
		probs:   problems.New(),
		ctl:     ide.NewController(deps, wake),
	}
	s.panel.init()
	s.registerCommands()
	s.registerGfxCommands()
	s.open(opts.Path, opts.Bench)
	s.discover(opts.Path)
	if s.isGfxArg(opts.Path) {
		s.openGfxFile(opts.Path)
	}
	return s
}

// Run processes window events until the window is closed.
func Run(w *app.Window, opts Options) error {
	s := newState(opts, w.Invalidate)
	// Stop VICE and any build when the process exits, however it exits.
	AtExit(s.ctl.Shutdown)
	if opts.Bench != nil {
		opts.Bench.window = w
	}

	// Title and size go in one Option call, before the window exists. On
	// macOS every later Configure converts the stored pixel size back to
	// points with the scale of whichever screen is "main" at that moment,
	// so a second call made while another display has focus doubles the
	// window (2048 pt wide on a Retina screen: 85 MB of drawables).
	title := s.windowTitle()
	ts := newTitleSync(title)
	w.Option(app.Title(title), app.Size(unit.Dp(windowWidthDp), unit.Dp(windowHeightDp)))

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ConfigEvent:
			if t, ok := ts.Focus(e.Config.Focused); ok {
				w.Option(app.Title(t))
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if opts.Bench != nil {
				opts.Bench.beforeFrame(s.ed)
			}
			s.layout(gtx)
			if opts.Bench != nil {
				opts.Bench.afterLayout()
			}
			if t, ok := ts.Want(s.windowTitle()); ok {
				w.Option(app.Title(t))
			}
			e.Frame(gtx.Ops)
			if opts.Bench != nil {
				opts.Bench.frameDone()
			}
		}
	}
}

// open opens the file named on the command line. A folder is left to the
// project discovery, which picks the file to show.
func (s *state) open(path string, b *Bench) {
	doc := document.New()
	if st, err := os.Stat(path); path != "" && err == nil && st.IsDir() {
		path = ""
	} else if s.isGfxArg(path) {
		// A graphics file opens in a graphics editor, not as text.
		path = ""
	} else if path != "" {
		t0 := time.Now()
		d, err := document.Open(path)
		if err != nil {
			s.status = s.tr.TF("error_open", map[string]any{"Name": path, "Err": err})
		} else {
			doc = d
			if b != nil && d.HL != nil {
				// The budget is for full colouring, so colour everything.
				d.HL.LexAll(d.Buf)
			}
			if b != nil {
				b.openMS = msSince(t0)
			}
			if d.Buf.Mixed() {
				s.status = s.tr.TF("status_mixed_eol", map[string]any{"EOL": d.Buf.EOL().String()})
			}
		}
	}
	s.show(s.add(doc))
	if path == "" && s.status == "" {
		s.status = s.tr.T("status_no_file")
	}
}

// add registers a document and returns it with its editor.
func (s *state) add(d *document.Document) *openDoc {
	od := &openDoc{doc: d, ed: view.New(d.Buf, d.HL, s.th.Shaper)}
	od.ed.Marks = s.mark
	d.Buf.SetOnEdit(func(e buffer.Edit) { s.shiftBreakpoints(od, e) })
	s.docs = append(s.docs, od)
	return od
}

// show makes od the document in the editor.
func (s *state) show(od *openDoc) {
	s.cur, s.doc, s.ed = od, od.doc, od.ed
	s.focus = true
}

func (s *state) windowTitle() string {
	if t := s.gfx.cur; t != nil && s.gfx.imp == nil {
		mark := ""
		if t.title() != t.ed.Name {
			mark = "• "
		}
		title := mark + t.ed.Name
		if s.ws.Project != nil && !s.ws.Implicit {
			title += " — " + s.ws.Project.Name
		}
		return title + " — " + s.tr.T("window_title")
	}
	name := s.doc.Name()
	if name == "" {
		name = s.tr.T("untitled")
	}
	mark := ""
	if s.doc.Buf.Modified() {
		mark = "• "
	}
	title := mark + name
	if s.ws.Project != nil && !s.ws.Implicit {
		title += " — " + s.ws.Project.Name
	}
	return title + " — " + s.tr.T("window_title")
}

func (s *state) layout(gtx layout.Context) {
	s.poll()
	s.handleKeys(gtx)
	if s.focus && s.gfx.cur == nil && s.gfx.imp == nil && s.gfx.ask == nil {
		s.ed.Focus(gtx)
		s.focus = false
		s.panel.focusReq = false
	}
	if s.panel.focusReq {
		s.panel.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &s.panel})
	}
	ed := s.ed
	version := ed.Buf.Version()
	s.refreshMarks()
	children := s.mainChildren()
	if s.dbg != nil && !s.dbg.hidden {
		children = append(children, layout.Rigid(s.layoutDock))
	}
	if s.panel.visible {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.panel.layout(gtx, s.th, s.panelText(), s.probs)
		}))
	}
	children = append(children, layout.Rigid(s.statusBar))
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)

	for _, ev := range ed.Events() {
		switch ev := ev.(type) {
		case view.SaveEvent:
			s.save()
		case view.GutterClick:
			s.toggleBreakpoint(s.cur, ev.Line+1)
		}
	}
	if ed.Buf.Version() != version && s.status != "" {
		s.status = ""
	}
	s.afterPanel(gtx)
}

// handleKeys runs the commands bound to keys, whoever has the focus.
func (s *state) handleKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(s.filters...)
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok {
			if c, ok := ide.Match(ke); ok {
				s.disp.Do(c)
			}
		}
	}
}

func (s *state) save() {
	if s.doc.Path == "" {
		s.status = s.tr.T("error_no_path")
		return
	}
	if err := s.doc.Save(); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": s.doc.Name(), "Err": err})
		return
	}
	s.status = s.tr.T("status_saved")
}

func (s *state) statusBar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(24)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, s.th.Palette.Bg, clip.Rect{Max: size}.Op())

	var right []string
	msg := s.status
	if t := s.gfx.cur; t != nil && s.gfx.imp == nil {
		// The editor's own message (why an edit was refused) wins.
		if m := t.ed.Status(); m != "" {
			msg = m
		}
		right = s.gfxStatus(t)
	} else {
		line, col := s.ed.Caret()
		right = []string{s.tr.TF("status_position", map[string]any{"Line": line + 1, "Col": col + 1})}
		right = append(right, s.doc.Buf.EOL().String())
		if name := s.doc.Lang.Name; name != "" {
			right = append(right, name)
		} else {
			right = append(right, s.tr.T("lang_plain_text"))
		}
		if s.doc.Buf.Modified() {
			right = append(right, s.tr.T("status_modified"))
		}
	}

	gtx.Constraints = layout.Exact(size)
	layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		left := material.Body2(s.th, strings.ReplaceAll(msg, "\n", " "))
		left.MaxLines = 1
		return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, left.Layout),
			layout.Rigid(material.Body2(s.th, strings.Join(right, "   ")).Layout),
		)
	})
	return layout.Dimensions{Size: size}
}
