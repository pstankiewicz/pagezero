package ui

import (
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/editor/view"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/preview"
	"pagezero/internal/problems"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/syntax"
	"pagezero/internal/toolchain"
	"pagezero/internal/ui/kit"
)

// The 6502 panel is the bottom panel that shows the machine code of the file
// being edited. While it is hidden nothing runs: no service, no timer, no
// goroutine (see preview.Service).

// previewRows is how many listing rows the panel shows at once.
const previewRows = 10

// previewMaxFile bounds a file read from disk for a preview.
const previewMaxFile = 4 << 20

// previewMaxIter is the largest number of iterations the field takes.
const previewMaxIter = 1 << 20

type previewPanel struct {
	visible bool
	svc     *preview.Service
	out     preview.Outcome
	have    bool
	entry   string // the entry of the outcome shown, as the providers name it

	top        int
	rowH, cw   int
	headerH    int
	metric     unit.Metric
	tag        struct{}
	iter       widget.Editor
	iterInited bool

	// What the last sync saw.
	seenDoc   *openDoc
	seenVer   uint64
	caretLine int // 0-based; -1 before the first sync
	// A click on a row selects it (and, with Shift, up to it).
	selA, selB int // -1: none
	selLine    int // the caret line the click moved to
	// Work for the end of the frame, set while the panel is laid out.
	clickRow  int
	clickAddr bool
	clickMod  key.Modifiers
	pendClick bool
	// The row under the pointer (-1: none) and where the pointer is; bandDoc
	// is the document whose editor shows the line of that row (see
	// preview_hover.go).
	hoverRow int
	hoverPos f32.Point
	winY     int // the window y of the panel's top, set by the shell
	bandDoc  *openDoc

	// noBadlines is the raster mode: false counts the lines of the display
	// window (one in 8 is a badline), true those outside it.
	noBadlines bool
	// waiting: the file has an external provider in a folder that is not
	// trusted, and nobody pressed Refresh yet. stale: the text changed since
	// the listing shown was built.
	waiting, stale bool
	// The compiler comparison of a C file (see preview.Differ). While cmp is
	// set the panel shows its table instead of the listing.
	cmp     bool
	differ  *preview.Differ
	cmpOut  preview.DiffOutcome
	cmpHave bool
	// The header buttons of the last frame and the one that was clicked.
	btns    []previewBtn
	pendBtn int // a previewBtn id, 0: none
}

// previewBtn is a clickable text of the header; x0 and x1 are pixels.
type previewBtn struct{ id, x0, x1 int }

// The ids of the header buttons.
const (
	btnRefresh = iota + 1
	btnCompare
	btnBadlines
	btnOpt
)

// previewTools gives the external providers the programs of the user's
// settings. Its functions run on the build goroutine: they read the settings
// file and touch no UI state.
func (s *state) previewTools() preview.ToolSource {
	load := s.lsp.load
	settingsNow := func() (settings.Settings, bool) {
		if load == nil {
			return settings.Settings{}, false
		}
		set, err := load()
		return set, err == nil
	}
	return preview.ToolSource{
		Programs: func() toolchain.Programs {
			if set, ok := settingsNow(); ok {
				return pzbuild.ResolvePrograms(set)
			}
			return toolchain.Programs{}
		},
		Prog8: func() (toolchain.Prog8Tools, *toolchain.Diagnostic) {
			set, ok := settingsNow()
			if !ok {
				// No settings to read: the same words as an unset prog8c.
				return toolchain.Prog8Tools{}, &toolchain.Diagnostic{Tool: "prog8c", Message: "no settings", Key: pzbuild.KeyProg8NoCompile}
			}
			// The project's own prog8c jar is not used here: the target is
			// empty, so the programs come from the settings only.
			tools, problem := pzbuild.ResolveProg8(set, nil, &project.Target{})
			return tools, problem
		},
		MoSpeed: func() (toolchain.MoSpeedTools, *toolchain.Diagnostic) {
			set, ok := settingsNow()
			if !ok {
				return toolchain.MoSpeedTools{}, &toolchain.Diagnostic{Tool: "mospeed", Message: "no settings", Key: pzbuild.KeyMoSpeedNoJar}
			}
			return pzbuild.ResolveMoSpeed(set)
		},
	}
}

func (s *state) togglePreview() {
	p := &s.prev
	p.visible = !p.visible
	if !p.visible {
		if p.svc != nil {
			p.svc.SetVisible(false)
		}
		s.previewStopCompare()
		p.have, p.waiting, p.stale = false, false, false
		p.hoverRow = -1
		s.previewBand()
		s.focus = true
		return
	}
	if p.svc == nil {
		providers := append(preview.BuiltinShared(s.asmShare), preview.External(s.previewTools())...)
		p.svc = preview.NewService(preview.Config{Providers: providers, Wake: s.wake})
		p.iter.SingleLine = true
		p.iter.Filter = "0123456789"
		p.iter.SetText("1")
		p.selA, p.selB, p.caretLine, p.hoverRow = -1, -1, -1, -1
	}
	s.reloadTrust() // the file may have changed since the panel was last shown
	p.svc.SetVisible(true)
	p.seenDoc = nil // build now
}

// previewSaved follows a save while the panel is shown: the listing of the
// file on screen is built again after the debounce time, as a saved file may
// be one the shown one includes. In a folder that is not trusted a compiler
// does not run (see preview.Service.AutoBuilds).
func (s *state) previewSaved() {
	p := &s.prev
	od := s.cur
	if !p.visible || p.svc == nil || od == nil {
		return
	}
	entry := s.previewEntry(od)
	if entry == "" || p.cmp || !p.svc.AutoBuildsOptions(entry, s.previewOptions(od, entry)) {
		return
	}
	p.svc.Changed(s.previewRequest(od, entry))
}

// previewEntry names the file of a document for the providers: its project
// path, or its file name when it is outside the project.
func (s *state) previewEntry(od *openDoc) string {
	if rel := s.relPath(od); rel != "" {
		return rel
	}
	if od.doc.Path != "" {
		return filepath.Base(od.doc.Path)
	}
	return ""
}

// overlaySource reads open buffers first and the project on disk next.
type overlaySource struct {
	mem  map[string]string
	disk func(name string) (string, error)
}

func (o overlaySource) ReadFile(name string) ([]byte, error) {
	if s, ok := o.mem[name]; ok {
		return []byte(s), nil
	}
	if o.disk == nil {
		return nil, os.ErrNotExist
	}
	s, err := o.disk(name)
	return []byte(s), err
}

// ReadString implements zpasm.StringSource: an open buffer is returned as it
// is, without a copy.
func (o overlaySource) ReadString(name string) (string, error) {
	if s, ok := o.mem[name]; ok {
		return s, nil
	}
	if o.disk == nil {
		return "", os.ErrNotExist
	}
	return o.disk(name)
}

func (s *state) previewRequest(od *openDoc, entry string) preview.Request {
	mem := map[string]string{entry: string(od.doc.Buf.Bytes())}
	for _, d := range s.docs {
		if d != od && d.doc.Buf.Modified() {
			if e := s.previewEntry(d); e != "" {
				mem[e] = string(d.doc.Buf.Bytes())
			}
		}
	}
	var disk func(string) (string, error)
	if p := s.ws.Project; p != nil {
		disk = func(name string) (string, error) {
			abs, err := p.Resolve(name) // refuses a path that leaves the project
			if err != nil {
				return "", err
			}
			f, err := fsutil.OpenRegular(abs)
			if err != nil {
				return "", err
			}
			defer f.Close()
			data, err := io.ReadAll(io.LimitReader(f, previewMaxFile+1))
			if err != nil {
				return "", err
			}
			if len(data) > previewMaxFile {
				return "", errors.New("file too large")
			}
			return string(data), nil
		}
	}
	// The defines of the default profile, as the gutter and the build use.
	var defines map[string]int64
	if p := s.ws.Project; p != nil {
		if prof, ok := p.Profiles[p.DefaultProfile]; ok {
			defines = prof.Defines
		}
	}
	head := od.doc.Buf.Slice(0, min(od.doc.Buf.Len(), 32*1024), nil)
	dialect := pzbuild.ZPAsmDialect(toolchain.ZPAsm, string(head), strings.ToLower(filepath.Ext(entry)))
	return preview.Request{
		Entry:   entry,
		Files:   overlaySource{mem: mem, disk: disk},
		Machine: s.machineProfile(),
		Dialect: dialect,
		Defines: defines,
		Options: s.previewOptions(od, entry),
	}
}

// previewOptions are the options of a request for the providers that start a
// compiler: the project folder, and what the target that owns the file says
// about the compiler, the optimisation, the header folders and the Prog8
// switches. A project file never names a program, only these choices.
func (s *state) previewOptions(od *openDoc, entry string) map[string]string {
	ext := strings.ToLower(filepath.Ext(entry))
	if ext != ".c" && ext != ".p8" && ext != ".bas" {
		return nil
	}
	opts := map[string]string{}
	var t *project.Target
	if p := s.ws.Project; p != nil && od.doc.Path != "" {
		opts["root"] = p.Root
		if _, inside := p.Rel(od.doc.Path); inside {
			if tt, ok := p.Target(ide.PickTarget(p, od.doc.Path)); ok {
				t = tt
			}
		}
	}
	if ext == ".bas" {
		// Only a target that asks for MOSpeed gets the external provider;
		// every other BASIC file keeps the built-in listing.
		if t == nil || t.Compiler != project.CompilerMoSpeed {
			return nil
		}
		opts["compiler"] = project.CompilerMoSpeed
		opts["mospeed_options"] = strings.Join(t.MoSpeedOptions, "\n")
		return opts
	}
	compiler := ""
	if t != nil {
		if t.Compiler != "" && t.Compiler != "auto" {
			compiler = t.Compiler
		}
		opts["optimize"] = t.Optimize
		opts["include"] = strings.Join(t.IncludeDirs, "\n")
		opts["prog8_args"] = strings.Join(t.Prog8Args, "\n")
	}
	if ext == ".c" && od.prevOpt != "" {
		opts["optimize"] = od.prevOpt // this tab's own choice
	}
	if compiler == "" && s.lsp.load != nil {
		if set, err := s.lsp.load(); err == nil && set.Tools.DefaultCompiler != "auto" {
			compiler = set.Tools.DefaultCompiler
		}
	}
	if compiler != "" {
		opts["compiler"] = compiler
	}
	return opts
}

// previewIsC reports whether the entry is a C file, the only kind the
// compiler comparison works for.
func previewIsC(entry string) bool { return strings.EqualFold(filepath.Ext(entry), ".c") }

// previewRefresh builds the listing now, with the external compiler if the
// file has one; with the comparison on, it runs again too.
func (s *state) previewRefresh() {
	p := &s.prev
	od := s.cur
	if od == nil || p.svc == nil {
		return
	}
	entry := s.previewEntry(od)
	if entry == "" {
		return
	}
	req := s.previewRequest(od, entry)
	p.waiting, p.stale, p.have = false, false, false
	p.svc.Refresh(req)
	if p.cmp {
		s.previewStartCompare(req)
	}
}

func (s *state) previewStartCompare(req preview.Request) {
	p := &s.prev
	if p.differ == nil {
		p.differ = preview.NewDiffer(preview.C{Tools: s.previewTools()}, s.wake)
	}
	p.cmpHave = false
	p.differ.Start(req, nil)
}

// previewToggleCompare switches between the listing and the table of the
// compilers; turning it on starts the compilers.
func (s *state) previewToggleCompare() {
	p := &s.prev
	od := s.cur
	if p.cmp {
		s.previewStopCompare()
		return
	}
	if od == nil || !previewIsC(s.previewEntry(od)) {
		s.status = s.tr.T("preview_cmp_only_c")
		return
	}
	p.cmp = true
	p.top = 0
	s.previewStartCompare(s.previewRequest(od, s.previewEntry(od)))
}

// previewStopCompare leaves the comparison and stops the compilers.
func (s *state) previewStopCompare() {
	p := &s.prev
	p.cmp, p.cmpHave = false, false
	if p.differ != nil {
		p.differ.Stop()
	}
	p.top = 0
}

// previewSync runs once per frame while the panel is visible: it takes a
// finished build and asks for a new one when the text or the file changed.
func (s *state) previewSync() {
	p := &s.prev
	if !p.visible || p.svc == nil {
		return
	}
	defer s.previewBand()
	if o, ok := p.svc.Take(); ok {
		p.out, p.have = o, true
		p.entry = o.Entry
		p.waiting, p.stale = false, false
		p.caretLine = -1 // reveal the caret line in the new listing
		p.top = min(p.top, max(p.rows()-previewRows, 0))
	}
	if p.differ != nil {
		if o, ok := p.differ.Take(); ok && p.cmp {
			p.cmpOut, p.cmpHave = o, true
			p.top = min(p.top, max(p.rows()-previewRows, 0))
		}
	}
	od := s.cur
	if od == nil {
		return
	}
	entry := s.previewEntry(od)
	if entry == "" {
		return
	}
	ver := od.doc.Buf.Version()
	if od != p.seenDoc || ver != p.seenVer {
		changedFile := od != p.seenDoc
		if changedFile {
			p.svc.SetTrusted(s.docTrusted(od))
		}
		p.seenDoc, p.seenVer = od, ver
		req := s.previewRequest(od, entry)
		auto := p.svc.AutoBuildsOptions(entry, req.Options)
		switch {
		case changedFile:
			p.have, p.stale = false, false
			p.selA, p.selB = -1, -1
			s.previewStopCompare()
			// A compiler runs on demand until the folder is trusted.
			p.waiting = !auto
			if auto {
				p.svc.Refresh(req)
			}
		case auto:
			p.svc.Changed(req)
		default:
			p.stale = p.have
		}
	}
	line, _ := s.ed.Caret()
	if line != p.caretLine {
		if p.selA >= 0 && line != p.selLine {
			p.selA, p.selB = -1, -1
		}
		p.caretLine = line
		if l := p.listing(); l != nil && p.entry == entry {
			if i, ok := l.FirstRowOfLine(entry, line+1); ok && (i < p.top || i >= p.top+previewRows) {
				p.top = max(i-previewRows/3, 0)
			}
		}
	}
}

func (p *previewPanel) listing() *preview.Listing {
	if !p.have || p.out.Err != nil {
		return nil
	}
	return p.out.Listing
}

func (p *previewPanel) rows() int {
	if p.cmp {
		if p.cmpHave {
			return len(p.cmpOut.Table.Rows) + 1 // and the total
		}
		return 0
	}
	if l := p.listing(); l != nil {
		return len(l.Rows)
	}
	return 0
}

// afterPreview carries out a click made while the panel was laid out.
func (s *state) afterPreview() {
	p := &s.prev
	switch b := p.pendBtn; b {
	case btnRefresh:
		s.previewRefresh()
	case btnCompare:
		s.previewToggleCompare()
	case btnBadlines:
		p.noBadlines = !p.noBadlines
	case btnOpt:
		s.previewOptMenu()
	}
	p.pendBtn = 0
	if !p.pendClick || p.cmp {
		p.pendClick = false
		return
	}
	p.pendClick = false
	l := p.listing()
	if l == nil || p.clickRow < 0 || p.clickRow >= len(l.Rows) {
		return
	}
	r := l.Rows[p.clickRow]
	if p.clickAddr {
		// The breakpoint sits on the address of the instruction, as the
		// design says; it stays where it is when the source is edited, and
		// the next build may move the code (the breakpoint list shows it).
		if r.Kind == preview.KindInstr && r.Addr >= 0 && r.Addr <= 0xFFFF {
			s.ctl.ToggleBreakpointAddr(uint16(r.Addr))
		} else {
			s.status = s.tr.T("status_bp_no_addr")
		}
		return
	}
	if p.clickMod.Contain(key.ModShift) && p.selA >= 0 {
		p.selB = p.clickRow
	} else {
		p.selA, p.selB = p.clickRow, p.clickRow
	}
	if r.Line > 0 {
		p.selLine = r.Line - 1
		s.previewGoto(r.File, r.Line)
	}
}

// previewGoto puts the caret on a line of a file of the listing.
func (s *state) previewGoto(file string, line int) {
	if file == s.previewEntry(s.cur) {
		buf := s.cur.doc.Buf
		s.ed.SetCaret(buf.LineStart(min(line, buf.Lines()) - 1))
		return
	}
	s.jump(problems.Problem{File: file, Line: line})
}

// sum is the sum shown in the header: the clicked rows, else the source
// selection, else the caret line.
func (s *state) previewSum(l *preview.Listing) (preview.Sum, bool) {
	p := &s.prev
	if p.selA >= 0 {
		return preview.SumSpan(l, p.selA, p.selB), true
	}
	entry := p.entry
	a, b := s.ed.Selection()
	if a != b {
		la, _ := s.ed.Buf.LineOf(a)
		lb, _ := s.ed.Buf.LineOf(b)
		if b > a && b == s.ed.Buf.LineStart(lb) && lb > la {
			lb-- // a selection that ends at the start of a line does not take it
		}
		return preview.SumLines(l, entry, la+1, lb+1), true
	}
	if p.caretLine >= 0 {
		sum := preview.SumLines(l, entry, p.caretLine+1, p.caretLine+1)
		return sum, sum.Rows > 0
	}
	return preview.Sum{}, false
}

func (p *previewPanel) iterations() int {
	n, err := strconv.Atoi(strings.TrimSpace(p.iter.Text()))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, previewMaxIter)
}

func (p *previewPanel) measure(gtx layout.Context, th *material.Theme) {
	if p.cw != 0 && p.metric == gtx.Metric {
		return
	}
	p.metric = gtx.Metric
	p.rowH = gtx.Dp(18)
	lb := material.Label(th, shellTextSp, "MMMMMMMMMM")
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := lb.Layout(g)
	m.Stop()
	p.cw = max(dims.Size.X/10, 1)
	p.headerH = 2*p.rowH + gtx.Dp(2)
}

// previewColumns are the character columns of the panel.
const (
	pvBP    = 0  // breakpoint mark
	pvAddr  = 2  // $C000
	pvBytes = 8  // up to 4 bytes
	pvCyc   = 21 // "4+"
	pvText  = 25
)

// update handles the pointer input of one frame.
func (p *previewPanel) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &p.tag,
			Kinds:   pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Move, pointer.Enter:
			p.hoverRow, p.hoverPos = p.previewRowAt(pe.Position), pe.Position
		case pointer.Leave, pointer.Cancel:
			p.hoverRow = -1
		case pointer.Press:
			if pe.Buttons == pointer.ButtonPrimary && p.rowH > 0 && pe.Position.Y < float32(p.rowH) {
				x := pe.Position.Round().X
				for _, b := range p.btns {
					if x >= b.x0 && x < b.x1 {
						p.pendBtn = b.id
					}
				}
				continue
			}
			if pe.Buttons != pointer.ButtonPrimary || p.rowH == 0 || pe.Position.Y < float32(p.headerH) {
				continue
			}
			row := (pe.Position.Round().Y-p.headerH)/p.rowH + p.top
			if row >= p.rows() {
				continue
			}
			p.clickRow, p.pendClick, p.clickMod = row, true, pe.Modifiers
			p.clickAddr = pe.Position.Round().X < pvBytes*p.cw
		case pointer.Scroll:
			switch {
			case pe.Scroll.Y > 0:
				p.top += 3
			case pe.Scroll.Y < 0:
				p.top -= 3
			}
			p.top = min(max(p.top, 0), max(p.rows()-previewRows, 0))
			p.hoverRow, p.hoverPos = p.previewRowAt(pe.Position), pe.Position
		}
	}
}

// layoutPreview draws the panel.
func (s *state) layoutPreview(gtx layout.Context) layout.Dimensions {
	p := &s.prev
	p.measure(gtx, s.th)
	size := image.Pt(gtx.Constraints.Max.X, p.headerH+previewRows*p.rowH)
	p.update(gtx)
	p.top = min(max(p.top, 0), max(p.rows()-previewRows, 0))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := tok().Editor
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, p.headerH)}.Op())
	panelSem(s.tr.T("a11y_panel_preview"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &p.tag)

	text := func(x, y, w int, txt string, c color.NRGBA, mono bool) {
		if w <= 0 || txt == "" {
			return
		}
		lb := material.Label(s.th, shellTextSp, txt)
		lb.Color, lb.MaxLines = c, 1
		if mono {
			lb.Font = view.MonoFont
		}
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, p.rowH))
		defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
		defer clip.Rect{Max: image.Pt(w, p.rowH)}.Push(gtx.Ops).Pop()
		lb.Layout(g)
	}
	pad := gtx.Dp(8)
	dim, plain, errc := st.GutterText, st.Kinds[syntax.Plain], st.Kinds[syntax.Error]

	// Header, first line: the title and the state of the build.
	title := s.tr.T("preview_title")
	text(pad, 0, 8*p.cw, title, plain, false)
	// The buttons sit at the right end of the line.
	entry := ""
	if s.cur != nil {
		entry = s.previewEntry(s.cur)
	}
	var labels []previewBtn // x0 and x1 are filled in below
	var texts []string
	add := func(id int, label string) {
		labels = append(labels, previewBtn{id: id})
		texts = append(texts, label)
	}
	if pr := p.svc.ProviderForOptions(entry, s.previewOptions(s.cur, entry)); pr != nil && pr.External() {
		add(btnRefresh, s.tr.T("preview_btn_refresh"))
	}
	if previewIsC(entry) {
		add(btnCompare, s.tr.T("preview_btn_compare"))
		add(btnOpt, s.tr.TF("preview_btn_opt", map[string]any{"Opt": s.previewOptLabel(s.previewOptOf(s.cur))}))
	}
	if p.noBadlines {
		add(btnBadlines, s.tr.T("preview_badlines_off"))
	} else {
		add(btnBadlines, s.tr.T("preview_badlines_on"))
	}
	p.btns = p.btns[:0]
	bx := size.X - pad
	for i := len(labels) - 1; i >= 0; i-- {
		// A button as wide as its label and one column of padding at each
		// side (where brackets used to be).
		w := (len([]rune(texts[i])) + 2) * p.cw
		bx -= w
		labels[i].x0, labels[i].x1 = bx, bx+w
		p.btns = append(p.btns, labels[i])
		spec := btnSpec{label: texts[i], mono: true, size: kit.Small, noTip: true}
		if labels[i].id == btnCompare {
			spec.variant, spec.on = kit.Toggle, p.cmp
		}
		s.paintBtn(gtx, image.Rect(bx, gtx.Dp(1), bx+w, p.rowH-gtx.Dp(1)), spec, false, false)
		bx -= p.cw / 2
	}
	msg, mc := s.previewStatus()
	text(pad+8*p.cw, 0, bx-pad-8*p.cw, msg, mc, false)

	if p.cmp {
		s.layoutCompare(gtx, size, text)
		return layout.Dimensions{Size: size}
	}

	l := p.listing()
	if l == nil {
		return layout.Dimensions{Size: size}
	}

	// Header, second line: the sum and the raster budget, and the field of
	// iterations on the right.
	y2 := p.rowH
	if sum, ok := s.previewSum(l); ok {
		var sl string
		if sum.Instrs > 0 {
			sl = s.tr.TF("preview_sum", map[string]any{"Cycles": sum.CyclesText(), "Bytes": sum.Bytes})
		} else {
			sl = s.tr.TF("preview_sum_bytes", map[string]any{"Bytes": sum.Bytes})
		}
		text(pad, y2, 28*p.cw, sl, plain, true)
		if sum.Instrs > 0 {
			x := pad + 29*p.cw
			iters := p.iterations()
			mode := preview.BadlinesDisplay
			if p.noBadlines {
				mode = preview.BadlinesOff
			}
			m := s.machineProfile()
			for _, t := range []struct {
				name string
				t    machine.Timing
			}{{m.PAL.Name, m.PAL}, {m.NTSC.Name, m.NTSC}} {
				b := preview.RasterBudget(sum, iters, t.t, mode)
				rl := s.tr.TF("preview_raster", map[string]any{
					"Iter": iters, "Timing": t.name,
					"Min": strconv.FormatFloat(b.MinLines, 'f', 1, 64), "Max": strconv.FormatFloat(b.MaxLines, 'f', 1, 64),
				})
				text(x, y2, size.X-x-pad, rl, dim, true)
				x += (len([]rune(rl)) + 2) * p.cw
			}
		}
	} else {
		text(pad, y2, size.X/2, s.tr.T("preview_sum_none"), dim, false)
	}
	// The iteration field.
	{
		fw := 9 * p.cw
		lw := 12 * p.cw
		x := size.X - fw - lw - pad
		text(x, y2, lw, s.tr.T("preview_iter"), dim, false)
		func() {
			defer op.Offset(image.Pt(x+lw, y2)).Push(gtx.Ops).Pop()
			p.iter.SemanticLabel = s.tr.T("preview_iter")
			ed := material.Editor(s.th, &p.iter, "1")
			ed.TextSize = shellTextSp
			ed.Font = view.MonoFont
			ed.Color = plain
			kit.LineEditor(gtx, s.th, ed, image.Rect(0, 0, fw, p.rowH), 0)
		}()
	}

	// The rows.
	caretRows := l.RowsOfLine(p.entry, p.caretLine+1)
	inCaret := func(i int) bool {
		for _, sp := range caretRows {
			if i >= sp.From && i < sp.To {
				return true
			}
		}
		return false
	}
	lo, hi := min(p.selA, p.selB), max(p.selA, p.selB)
	for k := 0; k < previewRows && p.top+k < len(l.Rows); k++ {
		i := p.top + k
		r := &l.Rows[i]
		y := p.headerH + k*p.rowH
		selected := p.selA >= 0 && i >= lo && i <= hi
		dim, plain, numc := dim, plain, st.Kinds[syntax.Number]
		switch {
		case selected:
			dim, plain, numc = tok().OnSelection(dim), tok().OnSelection(plain), tok().OnSelection(numc)
			paint.FillShape(gtx.Ops, st.Selection, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		case inCaret(i):
			c := st.Selection
			c.A /= 2
			paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		}
		if r.Kind == preview.KindInstr && r.Addr >= 0 && r.Addr <= 0xFFFF {
			if _, ok := s.ctl.Breakpoints.GetAddr(uint16(r.Addr)); ok {
				d := p.rowH / 2
				paint.FillShape(gtx.Ops, errc, clip.Ellipse{Min: image.Pt(pad/2, y+(p.rowH-d)/2), Max: image.Pt(pad/2+d, y+(p.rowH+d)/2)}.Op(gtx.Ops))
			}
		}
		col := func(c int) int { return pad + c*p.cw }
		if r.Addr >= 0 {
			text(col(pvAddr), y, 6*p.cw, "$"+hex4u(r.Addr), dim, true)
		}
		text(col(pvBytes), y, (pvCyc-pvBytes)*p.cw, bytesText(r), dim, true)
		if r.Kind == preview.KindInstr {
			cy := strconv.Itoa(r.Cycles)
			if r.Extra != 0 {
				cy += "+"
			}
			text(col(pvCyc), y, 4*p.cw, cy, numc, true)
		}
		tc := plain
		if r.Kind == preview.KindData || r.Kind == preview.KindHeader {
			tc = dim
		}
		text(col(pvText), y, size.X-col(pvText)-pad, r.Text, tc, true)
		if r.Note != "" {
			nx := col(pvText) + (len([]rune(r.Text))+2)*p.cw
			text(nx, y, size.X-nx-pad, r.Note, dim, true)
		}
	}
	s.drawPreviewTip(gtx, size, l, pad)
	return layout.Dimensions{Size: size}
}

// previewStatus is the text after the title: what is going on, or the
// result of the last build.
func (s *state) previewStatus() (string, color.NRGBA) {
	p := &s.prev
	st := tok().Editor
	dim, errc := st.GutterText, st.Kinds[syntax.Error]
	if p.cmp {
		switch {
		case !p.cmpHave:
			return s.tr.T("preview_cmp_running"), dim
		case p.cmpOut.Err != nil:
			return s.tr.TF("preview_error", map[string]any{"Err": pvLine(p.cmpOut.Err.Error())}), errc
		}
		return s.tr.TF("preview_cmp_stats", map[string]any{"File": p.cmpOut.Entry, "Ms": p.cmpOut.Elapsed.Milliseconds()}), dim
	}
	switch {
	case s.cur == nil || s.previewEntry(s.cur) == "":
		return s.tr.T("preview_none"), dim
	case p.waiting:
		return s.tr.T("preview_press_refresh"), dim
	case !p.have:
		return s.tr.T("preview_building"), dim
	case errors.Is(p.out.Err, preview.ErrNoTool):
		var mt *preview.MissingTool
		if !errors.As(p.out.Err, &mt) {
			mt = &preview.MissingTool{}
		}
		return s.missingToolText(mt), errc
	case errors.Is(p.out.Err, toolchain.ErrTimeout):
		return s.tr.T("preview_timeout"), errc
	case errors.Is(p.out.Err, preview.ErrNoProgram):
		return s.tr.T("preview_no_program"), errc
	case errors.Is(p.out.Err, preview.ErrTooLarge):
		return s.tr.T("preview_too_big"), dim
	case errors.Is(p.out.Err, preview.ErrNoProvider):
		return s.tr.T("preview_unsupported"), dim
	case p.out.Err != nil:
		return s.tr.TF("preview_error", map[string]any{"Err": pvLine(p.out.Err.Error())}), errc
	}
	l := p.out.Listing
	if l.Errors > 0 {
		return s.tr.TF("preview_diags", map[string]any{"N": len(l.Diags), "First": pvLine(s.firstDiagText(l))}), errc
	}
	if len(l.Rows) == 0 {
		return s.tr.T("preview_empty"), dim
	}
	if p.stale {
		return s.tr.T("preview_stale"), dim
	}
	m := s.tr.TF("preview_stats", map[string]any{"File": p.entry, "Rows": len(l.Rows), "Ms": p.out.Elapsed.Milliseconds()})
	if l.Tool != "" {
		m = s.tr.TF("preview_stats_c", map[string]any{"File": p.entry, "Tool": l.Tool, "Opt": l.Optimize, "Rows": len(l.Rows), "Ms": p.out.Elapsed.Milliseconds()})
	}
	if l.Truncated {
		m += " " + s.tr.TF("preview_truncated", map[string]any{"N": preview.MaxRows})
	}
	return m, dim
}

func pvLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	return s
}

func hex4u(v int) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[v>>12&15], d[v>>8&15], d[v>>4&15], d[v&15]})
}

// bytesText shows the first four bytes of a row.
func bytesText(r *preview.Row) string {
	var b strings.Builder
	const d = "0123456789ABCDEF"
	for i, c := range r.Bytes {
		if i == 4 {
			b.WriteString("…")
			break
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte(d[c>>4])
		b.WriteByte(d[c&15])
	}
	return b.String()
}

// compilerProblemText words a missing C compiler (or one of its parts) found
// in err in the UI's language. ok is false when err holds none.
func (s *state) compilerProblemText(err error) (string, bool) {
	var kp *toolchain.Keyed
	if errors.As(err, &kp) {
		if txt, ok := s.keyedMessage(kp.Key, kp.Arg); ok {
			return txt, true
		}
	}
	var cp *toolchain.CompilerProblem
	if !errors.As(err, &cp) {
		return "", false
	}
	return s.missingToolText(&preview.MissingTool{Tool: string(cp.Kind), Part: cp.Part, Hint: cp.Msg}), true
}

// firstDiagText is the first diagnostic of a listing, translated when
// PageZero worded it itself.
func (s *state) firstDiagText(l *preview.Listing) string {
	if len(l.DiagKeys) > 0 && l.DiagKeys[0].Key != "" {
		k := l.DiagKeys[0]
		if txt, ok := s.diagMessage(k.Key, k.Args); ok {
			return k.Loc + txt
		}
	}
	return l.Diags[0]
}

// compilerErrText is the text of err, localized when it is a missing C
// compiler.
func (s *state) compilerErrText(err error) string {
	if txt, ok := s.compilerProblemText(err); ok {
		return txt
	}
	return err.Error()
}

// missingToolText says what is missing of a tool: its program, ca65 and ld65,
// the cc65 folder, the KickAssembler jar, a Prog8 problem, in the UI's
// language. Only a MissingTool the toolchain does not describe (no Part, no
// known Key) shows its English hint; the providers make none today.
func (s *state) missingToolText(mt *preview.MissingTool) string {
	tool := mt.Tool
	if mt.Part == toolchain.PartJava {
		tool = "java"
	}
	data := map[string]any{"Tool": tool, "Hint": pvLine(mt.Hint)}
	switch {
	case mt.Key != "":
		if txt, ok := s.keyedMessage(mt.Key, mt.Arg); ok {
			return txt
		}
	case mt.Part == toolchain.PartBinutils:
		return s.tr.TF("preview_no_binutils", data)
	case mt.Part == toolchain.PartHome:
		return s.tr.TF("preview_no_cc65_home", data)
	case mt.Part == toolchain.PartJar:
		return s.tr.TF("preview_no_kickass_jar", data)
	case mt.Part == toolchain.PartTool, mt.Part == toolchain.PartJava, mt.Hint == "":
		return s.tr.TF("preview_no_tool", data)
	}
	return s.tr.TF("preview_no_tool_hint", data)
}
