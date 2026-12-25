// Package ui holds the Gio user interface of PageZero.
//
// The window redraws only in response to events: there is no render loop,
// so an idle IDE uses no CPU.
package ui

import (
	"image"
	"os"
	"pagezero/internal/conflict"
	"pagezero/internal/theme"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/image/font/gofont/gobold"

	"pagezero/internal/addrref"
	"pagezero/internal/asmshare"
	"pagezero/internal/debuginfo"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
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
	// CrashLog is crash.log when the last run crashed (the window says so
	// once, with an action that opens it); empty otherwise.
	CrashLog string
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
	avd      *assetView    // the visual diff of an asset this diff tab can show (assetdiff_ui.go)
	prg      *prgView      // set for the inspector of a .prg file (see prginspect.go)
	onFree   func()
	// hDisk is the text the file had when it was opened or last saved by
	// this window, with the stat (hMod, hSize) it had then: the local
	// history keeps it before the next save, so a save reads nothing. It is
	// dropped when the document is freed.
	hDisk []byte
	// Answers to the questions of a save, kept for the tab (savechecks.go):
	// the link target saved to, a read-only file saved over, the undo depth
	// of the last reload from disk, the mixed-endings notice shown.
	linkOK     string
	roOK       bool
	reloadAt   int
	mixedNoted bool
	ext        extState // what the file on disk looked like (extdisk.go)
	hMod       time.Time
	hSize      int64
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
	// The conflict blocks of the text, valid for one version (conflict.go).
	conflVer    uint64
	conflBlocks []conflict.Block
	conflSeen   bool
	inlayKey    inlayKey
	inlayCache  map[int]string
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
	// The window cannot be made smaller than this: every dialog fits at
	// exactly this size (audit 41 B).
	windowMinWidthDp  = 640
	windowMinHeightDp = 480
)

// state is the window's UI state.
type state struct {
	// stackTop is the window Y of the top of the stack of bottom panels, as
	// last drawn: the origin of the context menus of their rows.
	stackTop      int
	undoOwner     int          // what Edit > Undo works on: undoCode, undoMemory or undoEffects (see trackUndoFocus)
	undoTab       *tab         // the tab shown when undoOwner was last set; a change resets the owner to code
	focusNow      event.Tag    // who held the keyboard at the last frame (never a question box)
	focusRestore  event.Tag    // the owner a closed question gives the keyboard back to
	softRestore   event.Tag    // a closed menu or toast stack gives the keyboard back here, if nothing took it
	softCheck     bool         // verify next frame that someone holds the keyboard
	focusCheck    event.Tag    // the owner just asked for focus; verified next frame
	modalTags     [2]event.Tag // the tags of the last question boxes
	settingsReads atomic.Int64 // calls of loadSettingsFile; a test guards the UI-thread paths
	mruWalking    bool         // a Ctrl+Tab step is activating a tab: the recent order stays
	mruSw         mruSwitcher  // the Ctrl+Tab overlay of the recent tabs
	// The VICE snapshots of the project, read again when snapDirty.
	snaps     []snapshot.Entry
	snapsErr  error
	snapDirty bool
	// buildStamp replaces the controller's build stamp (tests).
	buildStamp func() string

	view  *ide.DebugViewState // the Heat map and Graphics settings, saved with the workspace
	cDirs map[string]cDirInfo // cached "has C sources" per folder (langprov.go)

	tr *i18n.Localizer
	// dockLast is the panel each group of the debug dock showed last; it
	// outlives the docks and is kept in the session.
	dockLast [numGroups]dockTab
	// varScope is the scope the Variables panel showed last (one of its
	// three tabs), for the window's session; 0 until one was chosen.
	varScope dockTab
	// dockHeightDp is the height the user gave the debug dock (0: the
	// default); dockRegsHide says they collapsed its registers column. Both
	// outlive the docks and are kept in the session.
	dockHeightDp int
	dockRegsHide bool
	// dockRegsTab is the choice per panel (true: collapsed); a panel without
	// one follows dockRegsHide. Kept in the session.
	dockRegsTab map[dockTab]bool
	// dockRegsBasic says the registers column is shown in a BASIC session
	// (hidden there by default); it is not saved.
	dockRegsBasic bool
	// plainBasicDock turns the BASIC defaults of the dock off (tests that
	// drive a BASIC program through the machine-code panels).
	plainBasicDock bool
	langPinned     bool
	langSig        fileSig // the settings file as last read for the language
	// motionMode is the Reduce motion setting (settings.MotionSystem,
	// MotionReduce or MotionFull).
	motionMode string
	// themeSystem is set while the theme follows the light or dark look of
	// the system ("[ui] theme" empty or "system").
	themeSystem bool
	// themeCommitted is the theme the window has chosen; themePreview is the
	// ID of the theme a highlighted row of the theme menu shows for now ("":
	// none), which goes back to the committed one when the highlight leaves.
	themeCommitted *theme.Theme
	themePreview   string
	th             *material.Theme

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
	// editorOnlyKeys are the keys of editorOnlyCmds (see keyowner.go).
	editorOnlyKeys []ide.Binding
	// keyOwn and keyFsBuf back focusedKeyOwner and withoutOwnedKeys, so
	// a frame allocates nothing for them.
	keyOwn   notEditorKeys
	keyFsBuf []event.Filter
	disp     ide.Dispatcher

	// The project. wsCh delivers the result of ide.Discover, which runs off
	// the UI goroutine; until then wsLoaded is false.
	ws       ide.Workspace
	wsLoaded bool
	// gfxKinds are the remembered answers to "What is this data?" (see gfxKindKey).
	gfxKinds map[string]string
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
	refs                   refsPanel // the references panel
	bm                     bookmarksPanel
	res                    resultTabs // the tabs of the shared result area
	capst                  capState   // which stacked bottom panels are collapsed
	lh                     historyState
	lhPending              chan func() // work for the UI thread from the history jobs
	bmSeq                  uint64      // the bookmark version the session has
	pad                    scratchUI   // the 6502 scratchpad
	prev                   previewPanel
	trust                  trustState
	ext                    extUI    // outside changes to open files (extdisk.go)
	mega65Warned           bool     // the Windows network warning of the MEGA65 debugger was accepted in this run
	hw                     hwUI     // real hardware: the next job's target, cached checks
	lastJob                jobKind  // the kind of the last build, run or debug asked for
	mm                     memmapUI // the memory map panel
	mus                    musicUI  // the music panel (music.go)
	setd                   settingsUI
	xt                     xtUI             // the Tools and Emulators window
	start                  startUI          // the start screen (startscreen.go)
	vb                     viceBar          // the missing-VICE bar (vicebar.go)
	dropTag                struct{ _ byte } // receives dropped files (filedrop.go)
	dropq                  dropQueue        // files dropped from the OS (nativedrop.go)
	// afterLoad runs once the project being discovered is loaded (the files
	// of a drop that also opened a folder).
	afterLoad func()
	// trustAskDir is a folder the user opened: once it is loaded the window
	// asks whether to trust it, if its project needs that.
	trustAskDir string
	// closeOK lets the next close of the window through without asking
	// (closereq.go).
	closeOK bool
	pk      packState // project package and portability check (project_pack.go)

	help helpUI  // the help panel
	gd   guideUI // the hints (shown as a toast)
	tut  tutUI   // the tutorials panel
	exw  exWin   // the examples window
	rw   rtWin   // the game routines window
	enc  encWin  // the encyclopedia window
	sid  sidUI   // the SID panel: player, HVSC browser, keyboard
	emu  emuUI   // the built-in emulator panel

	// The C language server (clangd), see lsp.go.
	lsp lspState
	cs  cState
	as  assistState // the BASIC assistant (assist.go)

	// The debugger. dbg exists only while a debug session does.
	dbg       *debugUI
	dbar      debugBarUI // the debug group of the toolbar (debugbar.go)
	tbar      toolbarUI  // the main toolbar (toolbar.go)
	sbar      statusUI   // the status bar (statusbar.go)
	toasts    toastUI    // the notifications (toast.go)
	prog      progUI     // the progress of long work (progress.go)
	dbgStatus ide.DebugStatus
	// keep is the last profile and timeline, which outlive the session;
	// sessionN counts the debug sessions of this window.
	keep      keptResults
	sessionN  int
	wasActive bool
	execDoc   *openDoc // the document showing the stop line
	// hoverVals caches the values read for the hover of one stop; hoverReq is
	// a hover waiting for its read.
	hoverVals stopValues
	// hoverLocals caches the locals read for the hover of one stop.
	hoverLocals stopLocals
	hoverReq    *hoverRequest
	oneShot     *oneShotBP // the breakpoint of Debug to Here, until it is hit
	// oneShotNote is the "no code on that line" text of Debug to Here until
	// the poll that shows it; the status of the controller must not erase it.
	oneShotNote string
	// lastDescribed is the text the controller's status last gave while a
	// debug session ran; see sameDebugText.
	lastDescribed string
	// tabMsg is the status text set by tabStatus, dropped on a tab switch.
	tabMsg string
	// probCols caches the character columns of problems in files that are
	// not open; it is cleared when the problem list is replaced.
	probCols map[problemColKey]int
	// buildSq is the last build's errors and warnings as underlines of the
	// open files; see buildsq.go.
	buildSq buildSquiggles
	// execHostDoc shows the computer's line while a drive is the target.
	execHostDoc *openDoc
	marks       map[int]ide.Breakpoint
	markFile    string
	markSeq     uint64

	// The graphics editors; a few nil fields until one is opened.
	gfx  gfxState
	disk diskState

	// The window shell.
	cfg        *ide.UserConfig
	keymap     *ide.Keymap
	sess       *ide.SavedSession
	win        winState // the IDE window size and mode, for the next start
	grid       grid
	exp        projectTree
	menu       menuState
	nm         nativeMenu // the system's menu bar (macOS)
	pal        palette
	scr        scriptState               // user scripts (scripts.go)
	snip       snipState                 // snippets (snippets.go)
	mac        macroState                // keyboard macros (macro.go)
	vars       varsState                 // zero page allocator (vars.go)
	flow       flowState                 // call graph and IRQ chain (flow.go)
	xray       xrayState                 // one frame cycle by cycle (xray.go)
	binReq     bool                      // the hex tab takes the keyboard on the next frame
	toolMem    map[string][]toolMemField // the last values of the tool dialogs, this session
	td         *toolDlg                  // the open tool dialog (tables, gradients, text, calculator)
	lint       []problems.Problem        // findings of the 6502 performance lint
	asmt       asmTestState              // the 6502 unit tests
	pcmp       packCmpState              // Compare Packers (packcmp.go)
	anim       animState                 // Record Animation (animcapture.go)
	gt         gameTestState             // the recorded-input game tests
	sym        symState
	refJob     *refJob
	renJob     *renameJob
	bulk       *bulkUndo     // the last Replace in Files or Rename, for its undo
	trashStack []*trashEntry // the last deletes to the trash that Undo Delete can bring back
	// infoOverride replaces the build's address map in tests.
	infoOverride *debuginfo.Info
	// followWarn is the warning of the last rename that the owner must act on
	// (a side file with unsaved edits was left alone); the status of the
	// rename's background steps keeps it (see followStatus).
	followWarn string
	fresh      map[string]freshEntry
	fb         findBar
	modal      *modalState
	np         newProject
	dlg        dialogs
	prgp       prgProjectState
	version    string
	wcache     map[textKey]int
	btnByHit   map[*hit]*btnState // see btnFor
	probe      *btnProbe          // tests only: sees every button drawn and every key press on one
	mainOrg    image.Point        // window position of the editor area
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
	bc      bcUI // the cost of BASIC lines (basiccost.go)
	gut     *gutter.Service
	gutVer  uint64           // what the last frame saw of the sources
	gutProj *project.Project // the project the snapshot is for
	gutDoc  string           // the file the last job was started for
	// asmShare lets the gutter and the 6502 panel share one zpasm assembly
	// when they ask for the same one (see asmshare).
	asmShare *asmshare.Shared

	// Git change markers in the gutter (see gitmarks.go).
	gitMarks bool       // the [editor] git_markers setting
	crumb    crumbState // sticky scroll and breadcrumbs (crumbs.go)
	inlay    bool       // the [editor] inlay_hints setting
	// inlineVals is the [debug] inline_values setting; inl holds the values of
	// the last stop (see inlinevals.go).
	inlineVals bool
	inl        inlineState
	git        *gitdiff.Service
	cmpWant    *openDoc // a comparison with HEAD was asked for this document
	gp         gitPanel // the Git panel (gitpanel.go)

	closeWindow func()
	// readPlacement asks the window where it is (nil in tests); exitDone
	// says exitCleanup has run (see window_state.go).
	readPlacement func()
	exitDone      bool
	// raiseWindow brings the window to the front (nil in tests); a window
	// system that refuses it leaves the window where it is.
	raiseWindow func()
	arg         string // what discover was asked for
	argExplicit bool   // the workspace was named by the user, not remembered
	lastKind    ide.Kind

	sessTimer *time.Timer
	sessDue   atomic.Bool
	drawn     bool // the first frame has been laid out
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
		probs:     problems.New(),
		ctl:       ide.NewController(deps, wake),
		cfg:       opts.Config,
		version:   opts.Version,
		grid:      newGrid(),
		sess:      ide.NewSession(),
		lhPending: make(chan func(), 16),
	}
	s.asmInfo = settings.Default().Editor.AsmInfo
	s.bc.on = settings.Default().Editor.BasicCost
	s.loadLook(settings.Default())
	s.gut = gutter.New(wake)
	s.asmShare = asmshare.New()
	s.gut.SetShared(s.asmShare)
	s.gitMarks = settings.Default().Editor.GitMarkers
	s.crumb.stickyOn, s.crumb.barOn, s.crumb.hover = settings.Default().Editor.StickyScroll, settings.Default().Editor.Breadcrumbs, -1
	s.gd.on = settings.Default().Guide.Enabled
	s.inlay = settings.Default().Editor.InlayHints
	s.inlineVals = settings.Default().Debug.InlineValues
	s.git = gitdiff.New(wake, s.gitProgram)
	themeID, motionMode := "", settings.MotionSystem
	if load := deps.LoadSettings; load != nil {
		if s.cfg != nil && opts.Deps == nil {
			// The same file the default loader reads, at the window's path.
			load = func() (settings.Settings, error) {
				set, _, err := settings.Load(s.cfg.SettingsPath())
				return set, err
			}
		}
		if set, err := load(); err != nil {
			s.settingsUnreadable(err)
		} else {
			s.minimap = set.Editor.Minimap
			s.asmInfo = set.Editor.AsmInfo
			s.bc.on = set.Editor.BasicCost
			s.gitMarks = set.Editor.GitMarkers
			s.crumb.stickyOn, s.crumb.barOn = set.Editor.StickyScroll, set.Editor.Breadcrumbs
			s.vim.on = set.Editor.Vim
			s.loadLook(set)
			s.gd.on = set.Guide.Enabled
			s.histConfigure(set.History)
			s.inlay = set.Editor.InlayHints
			s.inlineVals = set.Debug.InlineValues
			themeID = set.UI.Theme
			motionMode = set.UI.Motion()
		}
	}
	if opts.CrashLog != "" {
		s.crashReport(opts.CrashLog)
	}
	s.applyTheme(themeID, false)
	s.applyMotion(motionMode, false)
	s.lsp.load = deps.LoadSettings
	if s.cfg != nil && opts.Deps == nil {
		// Everything after the first frame reads the snapshot, never the disk.
		s.lsp.load = func() (settings.Settings, error) { return s.userSettings(), nil }
	}
	s.keymap = ide.DefaultKeymap()
	if s.cfg != nil {
		km, warn, err := ide.LoadKeymap(s.cfg.KeymapPath())
		s.keymap = km
		switch {
		case err != nil:
			s.status = s.tr.TF("keymap_error", map[string]any{"Err": s.osErrText(err)})
		case len(warn) > 0:
			s.status = s.tr.TF("keymap_warning", map[string]any{"Msg": warn[0], "N": len(warn)})
		}
		if sess, err := ide.LoadSession(s.cfg.SessionPath()); err == nil {
			s.sess = sess
		} else {
			s.sessionUnreadable(err)
		}
	}
	s.setFilters()
	s.exp.init()
	if w := s.sess.SidebarWidth; w > 0 {
		s.exp.width = w
	}
	s.exp.visible = !s.sess.SidebarHidden
	s.findLoad()
	s.tbar.visible = !s.sess.ToolbarHidden
	s.sid.heightDp = s.sess.SIDPanelHeight
	s.dockHeightDp, s.dockRegsHide = s.sess.DockHeight, s.sess.DockRegsHidden
	s.dockRegsTab = nil
	for id, hide := range s.sess.DockRegsTabs {
		for t := range numTabs {
			if panelDefs[t].id == id {
				if s.dockRegsTab == nil {
					s.dockRegsTab = map[dockTab]bool{}
				}
				s.dockRegsTab[t] = hide
			}
		}
	}
	if s.sess.HelpOpen {
		s.help.title, s.help.md = s.tr.T("help_panel_title"), s.tutKeys(s.tr.T("help_panel_intro"))
		s.help.visible = true
	}
	s.dlg.init()
	s.pal.init()
	s.initMenu()
	s.langSig = s.settingsSig()
	s.hwSubscribe()
	s.panel.init()
	s.restoreEncyclopedia()
	s.registerCommands()
	s.registerGfxCommands()
	s.registerToolCommands()
	s.registerAsmTestCommands()
	s.registerMemmapCommands()
	s.registerScratchpadCommands()
	s.registerMusicCommands()
	s.registerProjectCommands()
	s.registerSIDCommands()
	s.registerGitCommands()
	s.registerShellCommands()
	s.registerFindCommands()
	s.registerScriptCommands()
	s.registerThemeCommands()
	s.registerMachineCommands()
	s.open(opts.Path, opts.Bench)
	arg := opts.Path
	s.argExplicit = arg != ""
	if arg == "" && s.cfg != nil && s.sess.Last != "" {
		// No argument: continue where the last run ended.
		if st, err := os.Stat(s.sess.Last); err == nil && st.IsDir() {
			arg = s.sess.Last
		}
	}
	s.win.bench = opts.Bench != nil
	s.discover(arg)
	if s.isGfxArg(opts.Path) {
		s.openGfxFile(opts.Path)
	}
	return s
}

// Run processes window events until the window is closed.
func Run(w *app.Window, opts Options) error {
	s := newState(opts, w.Invalidate)
	go sweepExampleTemps(os.TempDir(), 24*time.Hour, time.Now())
	// Stop VICE and any build when the process exits, however it exits.
	AtExit(s.shutdown)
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
	// The size, the mode and the position of the last close come back
	// (R65E-R1); the position only on a screen that is still there.
	ww, wh, wmode := s.windowRestore()
	wopts := []app.Option{app.Title(title), app.Size(unit.Dp(ww), unit.Dp(wh)),
		app.MinSize(unit.Dp(windowMinWidthDp), unit.Dp(windowMinHeightDp)), wmode.Option()}
	if p, ok := s.windowPosition(app.WorkAreas); ok {
		wopts = append(wopts, app.Position(p.X, p.Y))
	}
	w.Option(wopts...)

	s.dlg.attach(w)
	s.closeWindow = func() { w.Perform(system.ActionClose) }
	s.readPlacement = func() { s.windowRead(w) }
	s.raiseWindow = func() { w.Perform(system.ActionRaise) }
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
			s.exitCleanup()
			if smoke != nil {
				r := s.smokeReport()
				r.Closing = true
				smoke.write(r)
			}
			return e.Err
		case *app.ClosingEvent:
			s.windowRead(w)
			if s.closeRequested() {
				e.Abort()
			}
		case app.ConfigEvent:
			s.windowSeen(e.Config, s.win.pxPerDp)
			s.windowRead(w)
			if t, ok := ts.Focus(e.Config.Focused); ok {
				w.Option(app.Title(t))
			}
			s.menu.altDown = false
			if e.Config.Focused {
				s.onFocus()
			} else {
				s.emuReleaseAll() // no C64 key stays down while the window is away
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if gtx.Metric.PxPerDp > 0 && gtx.Metric.PxPerDp != s.win.pxPerDp {
				s.win.pxPerDp = gtx.Metric.PxPerDp
				s.windowSeen(app.Config{Size: e.Size, Mode: s.win.mode}, s.win.pxPerDp)
			}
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
			if opts.Bench != nil {
				opts.Bench.beforeHandoff()
			}
			e.Frame(gtx.Ops)
			if opts.Bench != nil {
				opts.Bench.afterHandoff()
			}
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
			s.status = s.tr.TF("error_open", map[string]any{"Name": path, "Err": s.osErrText(err)})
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
}

// add registers a document and returns it with its editor.
func (s *state) add(d *document.Document) *openDoc {
	od := &openDoc{doc: d}
	od.ed = s.newEditor(od)
	od.ed.Marks = func(line int) view.Mark { return s.markFor(od, line) }
	od.ed.Bookmark = func(line int) bool { return s.bookmarkAt(od, line) }
	od.onFree = func() { s.closeGit(od); od.hDisk = nil }
	s.histTrack(od)
	s.extTrack(od)
	d.Buf.SetOnTrim(func() { s.status = s.tr.T("status_undo_trimmed") })
	od.unEdit = d.Buf.AddOnEdit(func(e buffer.Edit) { s.shiftMarkers(od, e) })
	s.docs = append(s.docs, od)
	return od
}

// newEditor makes a view of a document's buffer with the language and the
// settings of the window.
func (s *state) newEditor(od *openDoc) *view.Editor {
	e := view.New(od.doc.Buf, od.doc.HL, s.th.Shaper)
	e.Heat = func(line int) float32 { return s.heatAt(od, line) }
	e.Coverage = func(line int) view.CoverMark { return s.coverAt(od, line) }
	e.MacroRec = s.macroRecord
	e.SetLanguage(od.doc.Lang.ID)
	e.SetMinimap(s.minimap)
	e.SetSticky(s.crumb.stickyOn)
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
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.Minimap = on }, func() error { return settings.SetEditorMinimap(path, on) },
		func() { s.setMinimap(!on, false) }, nil)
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
	s.drawn = true
	scrollBarLabel = s.tr.T("a11y_scrollbar")
	defer func() { s.gtx = layout.Context{} }()
	s.focusFrame(gtx)
	s.poll()
	s.scriptsPoll()
	s.snipPoll()
	s.macroPoll()
	s.varsPoll()
	s.flowPoll()
	s.xrayPoll()
	s.lspPoll()
	s.assistPoll()
	s.csPoll()
	s.expPoll()
	s.pollDialogs()
	s.pollPRGProject()
	s.sidFrame(gtx)
	s.emuFrame()
	s.handleKeys(gtx)
	s.dropFrame()
	s.nativeDropFrame()
	s.nativeMenuFrame()
	for len(s.edQueue) > 0 {
		f := s.edQueue[0]
		s.edQueue = s.edQueue[1:]
		f()
	}
	s.macroTick()
	startOn := s.startScreenOn()
	if startOn && !s.start.shown {
		s.start.focusReq = true
	}
	s.start.shown = false
	s.viceBarFrame()
	if s.focus && s.curGfx() == nil && s.disk.cur == nil && s.gfx.imp == nil && s.gfx.ask == nil {
		if startOn {
			s.start.focusReq = true // the start screen has no editor to focus
		} else {
			s.ed.Focus(gtx)
		}
		s.focus = false
		s.panel.focusReq = false
	}
	s.idleDockFrame(gtx)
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
	s.refsPanelFrame()
	s.bcPanelFrame()
	s.bookmarksFrame()
	s.histPendingFrame()
	s.historyFrame()
	s.helpFollowFrame()
	s.renameFrame()
	s.themePreviewFrame()
	s.gitFrame()
	// The menu keys go first: the bar, drawn next, shows what they did.
	s.menuKeys(gtx)
	s.layoutShell(gtx)
	s.layoutMRUSwitcher(gtx)
	s.layoutMenuOverlay(gtx)
	s.layoutPalette(gtx)
	s.layoutPetPicker(gtx)
	s.layoutNewProject(gtx)
	s.layoutExamples(gtx)
	s.layoutRoutines(gtx)
	s.layoutSettings(gtx)
	s.layoutTools(gtx)
	s.layoutRecords(gtx)
	s.layoutTool(gtx)
	s.layoutModal(gtx)
	// Toasts float over everything, the dialogs and their scrim too, so a
	// toast stays whole and its buttons work (an action closes the dialog
	// first, or says why it cannot).
	s.layoutToasts(gtx)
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

// textFaces is the font collection of the UI: the Go fonts, the editor's mono
// font, and last the symbol font, which the shaper uses only for runes the
// others lack (the macOS key glyphs in the menus).
func textFaces() []font.FontFace {
	faces := append([]font.FontFace{}, gofont.Regular()...)
	faces = append(faces, boldFaces()...)
	return append(append(faces, view.MonoFaces()...), fontglyph.Faces()...)
}

var (
	boldOnce sync.Once
	bold     []font.FontFace
)

// boldFaces is Go Bold, for dialog titles, headings and **bold** spans. Its
// data is already in the binary (gofont links it); parsing keeps a reference
// to it, so the cost is the parsed tables only.
func boldFaces() []font.FontFace {
	boldOnce.Do(func() {
		if f, err := opentype.ParseCollection(gobold.TTF); err == nil {
			bold = f
		}
	})
	return bold
}
