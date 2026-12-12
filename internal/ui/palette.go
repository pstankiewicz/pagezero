package ui

import (
	"image"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/ide"
)

// The command palette (Ctrl+Shift+P) lists every command with its shortcut
// and filters it as you type; quick open (Ctrl+P) does the same for the
// files of the project. Matching is a subsequence match (see ide.Fuzzy),
// linear in the text, so a long query costs nothing.

const (
	palRows   = 12
	palRowDp  = 26
	palTextSp = unit.Sp(13)
	palMax    = 60 // results kept
)

type palItem struct {
	cmd      ide.Command
	title    string // the command's title, or the file's path
	shortcut string
	enabled  bool
	line     int // a reference: the 0-based line and column it goes to
	col      int
	file     string // a project-relative file the reference or symbol is in; "" for the shown file
	abs      string // a file outside the project to open (a user script)
}

type palette struct {
	open   bool
	files  bool // quick open
	ed     widget.Editor
	items  []palItem
	sel    int
	top    int
	focus  bool
	scrim  hit
	box    hit
	hits   [palRows]*hit
	idx    *ide.FileIndex
	titles []string      // translated titles of the commands in cmds
	cmds   []ide.Command // AllCommands and the commands of scripts
	query  string
	line   int // the 1-based line typed after the file name ("main.asm:40"), 0 for none

	// The list of references (find references): the rows, and the title shown
	// in the input while it is empty.
	refMode  bool
	syms     bool // go to symbol (Ctrl+T)
	refs     []palItem
	refTitle string
}

// openRefs shows a list of places to go to, filtered by what is typed.
func (s *state) openRefs(title string, items []palItem) {
	p := &s.pal
	s.closeMenus()
	p.open, p.files, p.focus = true, false, true
	p.syms = false
	p.refMode, p.refs, p.refTitle = true, items, title
	p.ed.SetText("")
	p.query, p.sel, p.top = "", 0, 0
	s.refilter()
}

// splitLine splits "name:40" into the name and the line; without a valid
// trailing ":number" the whole text is the name.
func splitLine(q string) (string, int) {
	i := strings.LastIndexByte(q, ':')
	if i < 0 || i == len(q)-1 || len(q)-i > 9 {
		return q, 0
	}
	n, err := strconv.Atoi(q[i+1:])
	if err != nil || n < 1 {
		return q, 0
	}
	return q[:i], n
}

func (p *palette) init() {
	p.ed.SingleLine, p.ed.Submit = true, true
	for i := range p.hits {
		p.hits[i] = new(hit)
	}
}

// openPalette opens the command palette, or quick open when files is set.
func (s *state) openPalette(files bool) {
	p := &s.pal
	if p.open && p.files == files {
		s.closePalette()
		return
	}
	s.closeMenus()
	p.open, p.files, p.focus = true, files, true
	p.refMode, p.syms = false, false
	p.ed.SetText("")
	p.query, p.sel, p.top = "", 0, 0
	if files {
		s.ensureIndex()
	} else {
		p.titles, p.cmds = p.titles[:0], p.cmds[:0]
		for _, c := range ide.AllCommands {
			p.titles = append(p.titles, s.cmdTitle(c))
			p.cmds = append(p.cmds, c)
		}
		for _, c := range s.scr.order {
			p.titles = append(p.titles, s.cmdTitle(c))
			p.cmds = append(p.cmds, c)
		}
	}
	s.refilter()
}

func (s *state) closePalette() {
	s.pal.open = false
	s.refocus()
}

// ensureIndex starts building the file list of the project, once.
func (s *state) ensureIndex() {
	root := s.exp.rootPath()
	if root == "" {
		return
	}
	if s.pal.idx == nil || s.pal.idx.Root != root && !s.pal.idx.Started() {
		s.pal.idx = &ide.FileIndex{}
	}
	if !s.pal.idx.Started() {
		s.pal.idx.Start(root, s.exp.dimDirs, s.wake)
	}
}

func (e *projectTree) rootPath() string {
	if e.root == nil {
		return ""
	}
	return e.root.path
}

// refilter recomputes the results for the typed text.
func (s *state) refilter() {
	p := &s.pal
	p.query = p.ed.Text()
	p.items = p.items[:0]
	if p.syms {
		s.refilterSymbols()
	} else if p.refMode {
		q := strings.ToLower(p.query)
		for _, r := range p.refs {
			if q == "" || strings.Contains(strings.ToLower(r.title), q) {
				p.items = append(p.items, r)
			}
		}
	} else if p.files {
		if p.idx == nil {
			return
		}
		files, _, _ := p.idx.Files()
		var name string
		name, p.line = splitLine(p.query)
		for _, r := range ide.RankFuzzy(name, files, palMax) {
			p.items = append(p.items, palItem{title: files[r.Index], enabled: true})
		}
	} else {
		for _, r := range ide.RankFuzzy(p.query, p.titles, palMax) {
			c := p.cmds[r.Index]
			p.items = append(p.items, palItem{cmd: c, title: p.titles[r.Index], shortcut: s.shortcut(c), enabled: s.cmdEnabled(c)})
		}
	}
	p.sel = min(p.sel, max(len(p.items)-1, 0))
	p.top = min(p.top, p.sel)
}

func (s *state) paletteRun(i int) {
	p := &s.pal
	if i < 0 || i >= len(p.items) {
		return
	}
	it := p.items[i]
	if !it.enabled {
		return
	}
	if p.refMode {
		p.open = false
		s.refocus()
		if it.abs != "" {
			s.openPath(it.abs)
		} else if it.file != "" {
			s.openFileLine(it.file, it.line+1, it.col)
		} else if t := s.fgroup().cur(); t != nil && t.od != nil {
			gotoPos(t.ed, it.line, it.col)
		}
		return
	}
	if p.syms {
		p.open = false
		s.refocus()
		s.openFileLine(it.file, it.line+1, it.col)
		return
	}
	files := p.files
	root := ""
	if p.idx != nil {
		root = p.idx.Root
	}
	p.open = false
	if files {
		line := p.line
		if s.openPath(filepath.Join(root, filepath.FromSlash(it.title))) && line > 0 {
			s.gotoLine(line)
		}
		return
	}
	s.refocus()
	s.runCommand(it.cmd)
}

func (s *state) layoutPalette(gtx layout.Context) {
	p := &s.pal
	if !p.open {
		return
	}
	win := gtx.Constraints.Max
	// A click outside closes it.
	for _, pe := range area(gtx, &p.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault) {
		if pe.Kind == pointer.Press {
			s.closePalette()
			return
		}
	}

	if p.focus {
		p.focus = false
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
	}
	// My keys first: the editor would take Up and Down for itself.
	var fs []event.Filter
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameEscape, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &p.ed, Name: n})
	}
	// The palette key closes it.
	fs = append(fs, key.Filter{Focus: &p.ed, Name: "P", Required: key.ModShortcut, Optional: key.ModShift})
	if p.syms {
		fs = append(fs, key.Filter{Focus: &p.ed, Name: "T", Required: key.ModShortcut})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape, "P", "T":
			s.closePalette()
			return
		case key.NameUpArrow:
			p.sel = max(p.sel-1, 0)
		case key.NameDownArrow:
			p.sel = min(p.sel+1, max(len(p.items)-1, 0))
		case key.NamePageUp:
			p.sel = max(p.sel-palRows, 0)
		case key.NamePageDown:
			p.sel = min(p.sel+palRows, max(len(p.items)-1, 0))
		}
	}
	for {
		ev, ok := p.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			s.refilter()
			p.sel, p.top = 0, 0
		case widget.SubmitEvent:
			s.paletteRun(p.sel)
			return
		}
	}
	if p.files && p.idx != nil {
		if _, done, _ := p.idx.Files(); done && p.query == p.ed.Text() && len(p.items) == 0 {
			s.refilter() // the index finished since the last keystroke
		}
	}
	if p.syms {
		// The index is still being built or has changed (a save): look again,
		// at most once a frame, only while the list is empty or growing.
		if done, _ := s.sym.idx.Done(); done != s.sym.shownDone || s.sym.idx.Generation() != s.sym.shownGen {
			s.refilter()
		}
	}
	// Keep the selection in view.
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+palRows {
		p.top = p.sel - palRows + 1
	}

	rowH, pad := gtx.Dp(palRowDp), gtx.Dp(10)
	inputH := gtx.Dp(36)
	boxW := min(gtx.Dp(580), win.X-2*gtx.Dp(20))
	nrows := min(len(p.items), palRows)
	if nrows == 0 {
		nrows = 1 // the "no results" row
	}
	cut := false // a limit cut the index: say so under the rows
	if p.files && p.idx != nil {
		_, _, cut = p.idx.Files()
	} else if p.syms && s.sym.idx != nil {
		_, cut = s.sym.idx.Done()
	}
	cut = cut && len(p.items) > 0
	boxH := inputH + nrows*rowH + gtx.Dp(4)
	if cut {
		boxH += rowH
	}
	box := image.Rect((win.X-boxW)/2, gtx.Dp(40), (win.X+boxW)/2, gtx.Dp(40)+boxH)
	_ = areaS(gtx, &p.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("a11y_palette")))
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card

	// The input.
	in := image.Rect(box.Min.X+pad, box.Min.Y+gtx.Dp(4), box.Max.X-pad, box.Min.Y+inputH-gtx.Dp(4))
	fill(gtx, in, tok().Base)
	outline(gtx, in, tok().Focus)
	func() {
		defer op.Offset(in.Min.Add(image.Pt(gtx.Dp(8), gtx.Dp(3)))).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Exact(in.Size().Sub(image.Pt(gtx.Dp(16), gtx.Dp(6))))
		hint := s.tr.T("palette_hint_commands")
		if p.files {
			hint = s.tr.T("palette_hint_files")
		}
		if p.refMode {
			hint = p.refTitle
		}
		if p.syms {
			hint = s.tr.T("palette_hint_symbols")
		}
		p.ed.SemanticLabel = s.tr.T("a11y_palette")
		m := material.Editor(s.th, &p.ed, hint)
		m.TextSize, m.Color = palTextSp, tok().Text
		m.HintColor = tok().TextSecondary
		m.Layout(g)
	}()

	// The rows.
	y := box.Min.Y + inputH
	if len(p.items) == 0 {
		msg := s.tr.T("palette_no_results")
		if p.files && p.idx != nil {
			if _, done, _ := p.idx.Files(); !done {
				msg = s.tr.T("palette_indexing")
			} else if p.idx.Refused() {
				msg = s.tr.T("too_large_to_index")
			}
		}
		if p.syms {
			if done, _ := s.sym.idx.Done(); !done {
				msg = s.tr.T("palette_indexing")
			} else if s.sym.idx.Refused() {
				msg = s.tr.T("too_large_to_index")
			}
		}
		s.drawText(gtx, image.Pt(box.Min.X+pad, y+s.vcenter(gtx, palTextSp, rowH)), msg, palTextSp, tok().TextSecondary, 0)
		return
	}
	for i := 0; i < nrows; i++ {
		idx := p.top + i
		if idx >= len(p.items) {
			break
		}
		it := p.items[idx]
		r := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rowH)
		for _, pe := range areaS(gtx, p.hits[i], r, pointer.Press|pointer.Enter, pointer.CursorPointer, sem{role: roleButton, label: it.title, desc: it.shortcut, selected: idx == p.sel, disabled: !it.enabled}) {
			switch pe.Kind {
			case pointer.Enter:
				p.sel = idx
			case pointer.Press:
				s.paletteRun(idx)
				gtx.Execute(op.InvalidateCmd{})
				return
			}
		}
		if idx == p.sel {
			fill(gtx, r, tok().Selection)
		}
		c := tok().Text
		if !it.enabled {
			c = tok().TextSecondary
		}
		ty := y + s.vcenter(gtx, palTextSp, rowH)
		sw := 0
		if it.shortcut != "" {
			sw = s.textW(gtx, it.shortcut, tabTextSp)
			s.drawText(gtx, image.Pt(r.Max.X-pad-sw, y+s.vcenter(gtx, tabTextSp, rowH)), it.shortcut, tabTextSp, tok().TextSecondary, 0)
		}
		if p.files {
			dir, name := filepath.Split(it.title)
			nw := s.drawText(gtx, image.Pt(r.Min.X+pad, ty), name, palTextSp, c, r.Dx()-2*pad)
			s.drawText(gtx, image.Pt(r.Min.X+pad+nw+gtx.Dp(8), ty), dir, tabTextSp, tok().TextSecondary, r.Dx()-2*pad-nw-gtx.Dp(8))
		} else {
			s.drawText(gtx, image.Pt(r.Min.X+pad, ty), it.title, palTextSp, c, r.Dx()-2*pad-sw-gtx.Dp(12))
		}
		y += rowH
	}
	if cut {
		s.drawText(gtx, image.Pt(box.Min.X+pad, y+s.vcenter(gtx, tabTextSp, rowH)), s.tr.T("palette_index_cut"), tabTextSp, tok().TextSecondary, box.Dx()-2*pad)
	}
}
