// Package ui holds the Gio user interface of PageZero.
//
// The window redraws only in response to events: there is no render loop,
// so an idle IDE uses no CPU.
package ui

import (
	"image"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/addrref"
	"pagezero/internal/asmshare"
	"pagezero/internal/debuginfo"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/editor/vim"
	"pagezero/internal/gitdiff"
	"pagezero/internal/gutter"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/langedit"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/snapshot"
	"pagezero/internal/ui/fontglyph"
)

// Options configures Run.
type Options struct {
	Tr    *i18n.Localizer
	Path  string    // file or project folder to open; empty for none
	Bench *Bench    // nil outside budget measurements
	Deps  *ide.Deps // nil for the real settings, build tools and VICE (tests set it)
	// Config is the user's config folder (keymap, session, recent files);
	// nil keeps all of it off, as the tests do.
	Config  *ide.UserConfig
	Version string // shown in Help > About
	// LangPinned is set when -lang was given: the settings file then does not
	// change the language while the app runs.
	LangPinned bool
	// SmokeReport is the path of a JSON file that follows the window's state
	// (see smokereport.go); empty for none. Only the smoke harness sets it.
	SmokeReport string
}

// openDoc is a document and its editor view. Documents stay open (with their
// undo history) when a problem sends the user to another file.
type openDoc struct {
	doc *document.Document
	ed  *view.Editor
	// unEdit removes the breakpoint listener from the buffer.
	unEdit func()

	// The project-relative path of the document, cached for the project and
	// the path it was computed for (see state.relPath).
	rel, relPath string
	relProj      *project.Project

	// The breakpoints of the file, for views that are not the focused one.
	marks   map[int]ide.Breakpoint
	markSeq uint64
	markRel string

	// Git change markers (see gitmarks.go).
	git      *gitdiff.Handle
	gitPath  string // the path git was made for
	gitVer   uint64 // the buffer version last given to git
	gitStale bool   // look at HEAD again when shown
	cmpSrc   *openDoc
	cmpBase  *gitdiff.Base // the text of HEAD a comparison view shows
	gitDiff  *gitDiffInfo  // set on a tab that shows the diff of a file (gitpanel.go)
	title    string        // tab title instead of the file name
	prg      *prgView      // set for the inspector of a .prg file (see prginspect.go)
	onFree   func()
	// The language features of the document (see langprov.go).
	lp     langedit.Provider
	lpLang string // the language the provider is for
	lpPath string // the path it was made for
	// The names the document defines, for the memory cell documentation
	// (see memdoc.go); read again when the text changes.
	memDoc  *addrref.Doc
	memLang string
	// The inlay hints of the visible lines, valid for one state of the text
	// and of the symbols (see inlay.go).
	inlayKey   inlayKey
	inlayCache map[int]string
	// prevOpt is the optimisation level this tab's 6502 panel was given by
	// the user; empty follows the target (see preview_opt.go).
	prevOpt string
}

// shellTextSp is the size of the text of the window shell: menus, tabs,
// explorer, status bar. Text is drawn from glyph outlines that the GPU code
// keeps per size, so the shell uses one size (the code uses its own).
const shellTextSp = unit.Sp(12)

// Default window size in dp. On a Retina screen every Metal drawable of the
// window is an IOSurface of width*height*4*4 bytes (9.1 MB at 900x630 dp,
// 11.8 MB at 1024x720 dp), and the window system can hold two at once; see
// docs/notes/macos-drawables-ram.md.
const (
	windowWidthDp  = 900
	windowHeightDp = 630
)

// state is the window's UI state.
type state struct {
	// The VICE snapshots of the project, read again when snapDirty.
	snaps     []snapshot.Entry
	snapsErr  error
	snapDirty bool

	view  *ide.DebugViewState // the Heat map and Graphics settings, saved with the workspace
	cDirs map[string]cDirInfo // cached "has C sources" per folder (langprov.go)

	tr         *i18n.Localizer
	langPinned bool
	langSig    fileSig // the settings file as last read for the language
	th         *material.Theme

	// docs are the open documents; cur is the one being edited (the shown
	// tab of the focused group, or the last one while a graphics editor is
	// shown) and doc and ed its document and the view the focused group has.
	docs []*openDoc
	cur  *openDoc
	doc  *document.Document // cur.doc
	ed   *view.Editor       // the focused group's view of cur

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

	ctl *ide.Controller
	seq uint64 // last controller status seen
	// applyAsk: the outcome of Apply Changes (the command) offers what to do
	// about a refusal; applyPending: a saved file waits to be applied.
	applyAsk, applyPending bool
	applyOpt               ide.ReloadOptions // of the last Apply Changes, for "apply anyway"
	diagSeq                uint64
	probs                  *problems.List
	panel                  problemsPanel
	prev                   previewPanel
	trust                  trustState
	lastJob                jobKind  // the kind of the last build, run or debug asked for
	mm                     memmapUI // the memory map panel
	mus                    musicUI  // the music panel (music.go)
	setd                   settingsUI
	xt                     xtUI             // the Tools and Emulators window
	dropTag                struct{ _ byte } // receives dropped files (filedrop.go)
	dropq                  dropQueue        // files dropped from the OS (nativedrop.go)
	// afterLoad runs once the project being discovered is loaded (the files
	// of a drop that also opened a folder).
	afterLoad func()
	// closeOK lets the next close of the window through without asking
	// (closereq.go).
	closeOK bool
	pk      packState // project package and portability check (project_pack.go)

	help helpUI  // the help panel
	gd   guideUI // the hint strip
	tut  tutUI   // the tutorials panel
	exw  exWin   // the examples window
	enc  encWin  // the encyclopedia window
	sid  sidUI   // the SID panel: player, HVSC browser, keyboard

	// The C language server (clangd), see lsp.go.
	lsp lspState
	cs  cState
	as  assistState // the BASIC assistant (assist.go)

	// The debugger. dbg exists only while a debug session does.
	dbg       *debugUI
	dbar      debugBarUI // the debug group of the toolbar (debugbar.go)
	tbar      toolbarUI  // the main toolbar (toolbar.go)
	sbar      statusUI   // the status bar (statusbar.go)
	dbgStatus ide.DebugStatus
	// keep is the last profile and timeline, which outlive the session;
	// sessionN counts the debug sessions of this window.
	keep      keptResults
	sessionN  int
	wasActive bool
	execDoc   *openDoc // the document showing the stop line
	// execHostDoc shows the computer's line while a drive is the target.
	execHostDoc *openDoc
	marks       map[int]ide.Breakpoint
	markFile    string
	markSeq     uint64

	// The graphics editors; a few nil fields until one is opened.
	gfx  gfxState
	disk diskState

	// The window shell.
	cfg    *ide.UserConfig
	keymap *ide.Keymap
	sess   *ide.SavedSession
	grid   grid
	exp    projectTree
	menu   menuState
	nm     nativeMenu // the system's menu bar (macOS)
	pal    palette
	scr    scriptState        // user scripts (scripts.go)
	binReq bool               // the hex tab takes the keyboard on the next frame
	td     *toolDlg           // the open tool dialog (tables, gradients, text, calculator)
	lint   []problems.Problem // findings of the 6502 performance lint
	asmt   asmTestState       // the 6502 unit tests
	gt     gameTestState      // the recorded-input game tests
	sym    symState
	refJob *refJob
	// infoOverride replaces the build's address map in tests.
	infoOverride *debuginfo.Info
	fresh        map[string]freshEntry
	fb           findBar
	modal        *modalState
	np           newProject
	dlg          dialogs
	prgp         prgProjectState
	version      string
	wcache       map[textKey]int
	btnByHit     map[*hit]*btnState // see btnFor
	mainOrg      image.Point        // window position of the editor area
	// edQueue holds editor commands asked for outside a frame (the editor
	// needs a layout context); the next frame runs them.
	edQueue []func()
	gtx     layout.Context

	// minimap is the [editor] minimap setting: every view shows the minimap.
	minimap bool

	// look holds the font, PETSCII and format settings (see petscii.go).
	look editorLook
	vim  vimUI // the Vim mode

	// The assembler info columns of the gutter (see asminfo.go).
	asmInfo bool // the [editor] asm_info setting
	gut     *gutter.Service
	gutVer  uint64           // what the last frame saw of the sources
	gutProj *project.Project // the project the snapshot is for
	gutDoc  string           // the file the last job was started for
	// asmShare lets the gutter and the 6502 panel share one zpasm assembly
	// when they ask for the same one (see asmshare).
	asmShare *asmshare.Shared

	// Git change markers in the gutter (see gitmarks.go).
	gitMarks bool // the [editor] git_markers setting
	inlay    bool // the [editor] inlay_hints setting
	git      *gitdiff.Service
	cmpWant  *openDoc // a comparison with HEAD was asked for this document
	gp       gitPanel // the Git panel (gitpanel.go)

	closeWindow func()
	arg         string // what discover was asked for
	argExplicit bool   // the workspace was named by the user, not remembered
	lastKind    ide.Kind

	sessTimer *time.Timer
	sessDue   atomic.Bool
	sessDirty bool
	restore   *ide.WorkspaceState // what to open once the workspace is known
}

// newState builds the UI state without a window. wake is called from other
// goroutines when something changed and a frame is due.
func newState(opts Options, wake func()) *state {
	th := material.NewTheme()
	// Embedded fonts only: scanning system fonts costs startup time.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(textFaces()))
	th.TextSize = 13

	deps := ide.DefaultDeps()
	if opts.Deps != nil {
		deps = *opts.Deps
	}
	s := &state{
		tr: opts.Tr, langPinned: opts.LangPinned, th: th, focus: true, wake: wake,
		probs:   problems.New(),
		ctl:     ide.NewController(deps, wake),
		cfg:     opts.Config,
		version: opts.Version,
		grid:    newGrid(),
		sess:    ide.NewSession(),
	}
	s.asmInfo = settings.Default().Editor.AsmInfo
	s.loadLook(settings.Default())
	s.gut = gutter.New(wake)
	s.asmShare = asmshare.New()
	s.gut.SetShared(s.asmShare)
	s.gitMarks = settings.Default().Editor.GitMarkers
	s.gd.on = settings.Default().Guide.Enabled
	s.inlay = settings.Default().Editor.InlayHints
	s.git = gitdiff.New(wake, s.gitProgram)
	themeID := ""
	if deps.LoadSettings != nil {
		if set, err := deps.LoadSettings(); err == nil {
			s.minimap = set.Editor.Minimap
			s.asmInfo = set.Editor.AsmInfo
			s.gitMarks = set.Editor.GitMarkers
			s.vim.on = set.Editor.Vim
			s.loadLook(set)
			s.gd.on = set.Guide.Enabled
			s.inlay = set.Editor.InlayHints
			themeID = set.UI.Theme
		}
	}
	s.applyTheme(themeID, false)
	s.lsp.load = deps.LoadSettings
	s.keymap = ide.DefaultKeymap()
	if s.cfg != nil {
		km, warn, err := ide.LoadKeymap(s.cfg.KeymapPath())
		s.keymap = km
		switch {
		case err != nil:
			s.status = s.tr.TF("keymap_error", map[string]any{"Err": err})
		case len(warn) > 0:
			s.status = s.tr.TF("keymap_warning", map[string]any{"Msg": warn[0], "N": len(warn)})
		}
		if sess, err := ide.LoadSession(s.cfg.SessionPath()); err == nil {
			s.sess = sess
		}
	}
	s.filters = s.keymap.Filters()
	s.exp.init()
	if w := s.sess.SidebarWidth; w > 0 {
		s.exp.width = w
	}
	s.exp.visible = !s.sess.SidebarHidden
	s.tbar.visible = !s.sess.ToolbarHidden
	s.sid.heightDp = s.sess.SIDPanelHeight
	s.dlg.init()
	s.pal.init()
	s.initMenu()
	s.langSig = s.settingsSig()
	s.panel.init()
	s.registerCommands()
	s.registerGfxCommands()
	s.registerToolCommands()
	s.registerAsmTestCommands()
	s.registerMemmapCommands()
	s.registerMusicCommands()
	s.registerProjectCommands()
	s.registerSIDCommands()
	s.registerGitCommands()
	s.registerShellCommands()
	s.registerFindCommands()
	s.registerScriptCommands()
	s.registerThemeCommands()
	s.open(opts.Path, opts.Bench)
	arg := opts.Path
	s.argExplicit = arg != ""
	if arg == "" && s.cfg != nil && s.sess.Last != "" {
		// No argument: continue where the last run ended.
		if st, err := os.Stat(s.sess.Last); err == nil && st.IsDir() {
			arg = s.sess.Last
		}
	}
	s.discover(arg)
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
	AtExit(s.lspShutdown)
	AtExit(s.sidShutdown)
	AtExit(s.gitPanelShutdown)
	AtExit(s.scriptsShutdown)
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

	s.dlg.attach(w)
	s.closeWindow = func() { w.Perform(system.ActionClose) }
	var ops op.Ops
	var smoke *smokeWriter
	if opts.SmokeReport != "" {
		smoke = &smokeWriter{path: opts.SmokeReport}
	}
	for {
		ev := w.Event()
		s.dlg.listen(ev)
		limitDrawables(ev)
		s.nativeDropEvent(ev)
		s.nativeMenuEvent(ev)
		switch e := ev.(type) {
		case app.DestroyEvent:
			s.saveSession()
			if smoke != nil {
				r := s.smokeReport()
				r.Closing = true
				smoke.write(r)
			}
			return e.Err
		case *app.ClosingEvent:
			if s.closeRequested() {
				e.Abort()
			}
		case app.ConfigEvent:
			if t, ok := ts.Focus(e.Config.Focused); ok {
				w.Option(app.Title(t))
			}
			s.menu.altDown = false
			if e.Config.Focused {
				s.onFocus()
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if opts.Bench != nil {
				opts.Bench.beforeFrame(s.ed)
			}
			s.layout(gtx)
			if opts.Bench != nil {
				opts.Bench.openProject(s)
				opts.Bench.afterLayout()
			}
			if t, ok := ts.Want(s.windowTitle()); ok {
				w.Option(app.Title(t))
			}
			e.Frame(gtx.Ops)
			if smoke != nil {
				smoke.write(s.smokeReport())
			}
			// After the frame is handed over: the native menus do not delay it.
			s.nativeMenuSync()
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
	od := s.add(doc)
	s.grid.rows[0][0].tabs = []*tab{{od: od, ed: od.ed}}
	s.show(od)
	if path == "" && s.status == "" {
		s.status = s.tr.T("status_no_file")
	}
}

// add registers a document and returns it with its editor.
func (s *state) add(d *document.Document) *openDoc {
	od := &openDoc{doc: d}
	od.ed = s.newEditor(od)
	od.ed.Marks = func(line int) view.Mark { return s.markFor(od, line) }
	od.onFree = func() { s.closeGit(od) }
	od.unEdit = d.Buf.AddOnEdit(func(e buffer.Edit) { s.shiftBreakpoints(od, e) })
	s.docs = append(s.docs, od)
	return od
}

// newEditor makes a view of a document's buffer with the language and the
// settings of the window.
func (s *state) newEditor(od *openDoc) *view.Editor {
	e := view.New(od.doc.Buf, od.doc.HL, s.th.Shaper)
	e.Heat = func(line int) float32 { return s.heatAt(od, line) }
	e.Coverage = func(line int) view.CoverMark { return s.coverAt(od, line) }
	e.SetLanguage(od.doc.Lang.ID)
	e.SetMinimap(s.minimap)
	e.SetWrap(s.wrapDefault(od.doc.Lang.ID))
	s.styleEditor(e, od)
	s.applyVim(e)
	e.Squiggles = func(line int, dst []view.Squiggle) []view.Squiggle { return s.lspSquiggles(od, line, dst) }
	return e
}

// setMinimap shows or hides the minimap in every view; save writes the
// choice to the settings file.
func (s *state) setMinimap(on, save bool) {
	s.minimap = on
	for _, od := range s.docs {
		od.ed.SetMinimap(on)
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.ed != nil {
				t.ed.SetMinimap(on)
			}
		}
	}
	if !save || s.cfg == nil {
		return // without a config folder nothing is written (tests)
	}
	if err := settings.SetEditorMinimap(s.cfg.SettingsPath(), on); err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
	}
}

// setLanguage tells every view of a document its language (after Save As).
func (s *state) setLanguage(od *openDoc) {
	od.ed.SetLanguage(od.doc.Lang.ID)
	s.styleEditor(od.ed, od)
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od {
				t.ed.SetLanguage(od.doc.Lang.ID)
			}
		}
	}
}

// free detaches a document that is no longer open from its buffer: the view
// and the breakpoint listener stop following edits.
func (od *openDoc) free() {
	od.ed.Close()
	if od.onFree != nil {
		od.onFree()
		od.onFree = nil
	}
	if od.unEdit != nil {
		od.unEdit()
		od.unEdit = nil
	}
}

// closeViews detaches every view and document from the buffers, before the
// tabs are dropped in bulk.
func (s *state) closeViews() {
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.ed != nil {
				t.ed.Close()
			}
		}
	}
	for _, od := range s.docs {
		od.free()
	}
}

func (s *state) windowTitle() string {
	if t := s.disk.cur; t != nil {
		title := t.title()
		if s.ws.Project != nil && !s.ws.Implicit {
			title += " — " + s.ws.Project.Name
		}
		return title + " — " + s.tr.T("window_title")
	}
	if t := s.curGfx(); t != nil && s.gfx.imp == nil {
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
	s.gtx = gtx
	defer func() { s.gtx = layout.Context{} }()
	s.poll()
	s.scriptsPoll()
	s.lspPoll()
	s.assistPoll()
	s.csPoll()
	s.expPoll()
	s.pollDialogs()
	s.pollPRGProject()
	s.sidFrame(gtx)
	s.handleKeys(gtx)
	s.dropFrame()
	s.nativeDropFrame()
	s.nativeMenuFrame()
	for len(s.edQueue) > 0 {
		f := s.edQueue[0]
		s.edQueue = s.edQueue[1:]
		f()
	}
	if s.focus && s.curGfx() == nil && s.disk.cur == nil && s.gfx.imp == nil && s.gfx.ask == nil {
		s.ed.Focus(gtx)
		s.focus = false
		s.panel.focusReq = false
	}
	if s.panel.focusReq {
		s.panel.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &s.panel})
	}
	version := s.ed.Buf.Version()
	s.refreshMarks()
	s.previewSync()

	s.findFrame()
	s.gutterFrame()
	s.refsFrame()
	s.gitFrame()
	// The menu keys go first: the bar, drawn next, shows what they did.
	s.menuKeys(gtx)
	s.layoutShell(gtx)
	s.layoutMenuOverlay(gtx)
	s.layoutPalette(gtx)
	s.layoutPetPicker(gtx)
	s.layoutNewProject(gtx)
	s.layoutExamples(gtx)
	s.layoutEncyclopedia(gtx)
	s.layoutSettings(gtx)
	s.layoutTools(gtx)
	s.layoutRecords(gtx)
	s.layoutTool(gtx)
	s.layoutModal(gtx)
	if s.ed.Buf.Version() != version && s.status != "" {
		s.status = ""
	}
	s.afterPanel(gtx)
	s.afterHelp(gtx)
	s.afterPreview()
	s.musicFrame()
	s.flushSession()
}

// save saves the document being edited.
func (s *state) save() { s.saveDoc(s.cur) }

func (s *state) statusBar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(24)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, s.th.Palette.Bg, clip.Rect{Max: size}.Op())

	var right []string
	var vm *vim.Machine // the Vim mode of the editor, nil when it is off
	msg := s.status
	if t := s.disk.cur; t != nil {
		right = []string{t.kindLabel()}
		switch {
		case !t.writable():
			right = append(right, s.tr.T("status_read_only"))
		case t.modified():
			right = append(right, s.tr.T("status_modified"))
		}
	} else if t := s.curGfx(); t != nil && s.gfx.imp == nil {
		// The editor's own message (why an edit was refused) wins.
		if m := s.curView().Status(); m != "" {
			msg = m
		} else if m := t.ed.Status(); m != "" {
			msg = m
		}
		right = s.gfxStatus(t)
	} else {
		line, col := s.ed.Caret()
		if vm = s.ed.Vim(); vm != nil {
			right = append(right, s.vimModeText(vm))
		}
		right = append(right, s.tr.TF("status_position", map[string]any{"Line": line + 1, "Col": col + 1}))
		right = append(right, s.doc.Buf.EOL().String())
		if name := s.doc.Lang.Name; name != "" {
			right = append(right, name)
		} else {
			right = append(right, s.tr.T("lang_plain_text"))
		}
		if s.doc.Buf.Modified() {
			right = append(right, s.tr.T("status_modified"))
		}
		if t := s.lspStatusText(); t != "" {
			right = append(right, t)
		}
		if s.docTrusted(s.cur) {
			right = append(right, s.tr.T("status_trust_badge"))
		}
	}

	gtx.Constraints = layout.Exact(size)
	if lw := s.xtMissingLink(gtx, size); lw > 0 {
		gtx.Constraints = layout.Exact(image.Pt(size.X-lw, size.Y))
	}
	semOnly(gtx, image.Rectangle{Max: size}, sem{label: s.tr.T("a11y_status"), desc: strings.TrimSpace(msg + "   " + strings.Join(right, "   "))})
	layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// The shell's one text size (see shellTextSp): every size is a set of
		// glyph outlines the GPU code keeps.
		left := material.Label(s.th, shellTextSp, strings.ReplaceAll(msg, "\n", " "))
		left.MaxLines = 1
		leftW := left.Layout
		if vm != nil {
			leftW = func(gtx layout.Context) layout.Dimensions {
				if d, ok := s.vimStatusLeft(gtx, vm); ok {
					return d
				}
				return left.Layout(gtx)
			}
		}
		return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, leftW),
			layout.Rigid(material.Label(s.th, shellTextSp, strings.Join(right, "   ")).Layout),
		)
	})
	return layout.Dimensions{Size: size}
}

// textFaces is the font collection of the UI: the Go fonts, the editor's mono
// font, and last the symbol font, which the shaper uses only for runes the
// others lack (the macOS key glyphs in the menus).
func textFaces() []font.FontFace {
	return append(append(gofont.Regular(), view.MonoFaces()...), fontglyph.Faces()...)
}
