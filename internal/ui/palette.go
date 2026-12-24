package ui

import (
	"cmp"
	"image"
	"image/color"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"runtime"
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

// The palette is one box with modes picked by the first character (see
// palMode): files (Ctrl+P), ">" commands (Ctrl+Shift+P) with their shortcuts,
// "@" symbols (Ctrl+T), ":" a line and "$" an address. It filters as you
// type. Matching is a subsequence match (see ide.Fuzzy), linear in the text,
// so a long query costs nothing.

const (
	palRows    = 12
	palMinRows = 3 // the fewest rows a low window shows
	palRowDp   = 26
	palTextSp  = unit.Sp(13)
	palMax     = 60 // results kept
)

type palItem struct {
	cmd      ide.Command
	title    string // the command's title, or the file's path
	cat      string // the dimmed category in front of a command's title
	shortcut string
	enabled  bool
	line     int // a reference: the 0-based line and column it goes to
	col      int
	file     string // a project-relative file the reference or symbol is in; "" for the shown file
	abs      string // a file outside the project to open (a user script)
	reason   string // why a disabled row cannot run
	score    int    // the fuzzy score of the row (0 without a query)
	arg      string // the address of a go-to-address row
	folder   string // a recent folder to open
	run      func() // a row that does its own thing (snippets)
}

type palette struct {
	open  bool
	mode  palMode
	ed    widget.Editor
	items []palItem
	sel   int
	top   int
	bar   scrollBar
	focus bool
	scrim hit
	box   hit
	hits  [palRows]*hit
	// tip is the tooltip of the hovered row whose text is cut; tipRow is
	// that row (an index into items), -1 for none.
	tip    btnState
	tipRow int
	boxed  image.Rectangle // the box of the last frame
	vis    int             // the rows the last frame could show at most
	idx    *ide.FileIndex
	idxGen uint64        // s.exp.treeGen when idx was made
	titles []string      // translated titles of the commands in cmds
	cats   []string      // their categories shown in front ("" for none)
	match  []string      // what the fuzzy search reads: category and title
	alt    []string      // second choice: the keywords in the window language, which rank below match
	altEn  []string      // the English keywords and title, used in another language; they count only as a word-start match (B32-P4)
	altT   []string      // the English title alone ("" in English)
	menus  []string      // the menu of each command, also when the title starts with it
	core   []bool        // the command is in the File or Edit menu
	cmds   []ide.Command // AllCommands and the commands of scripts
	query  string        // the whole text
	body   string        // the text after the prefix
	note   string        // shown instead of "no results", for the line and address modes
	line   int           // the 1-based line typed after the file name ("main.asm:40"), 0 for none
	// cmdsReady says titles and cmds match the language of the interface.
	cmdsReady bool

	// The list of references (find references, mode palRefs): the rows, and
	// the title shown in the input while it is empty.
	refs []palItem
	// refEmpty is said when the list has no rows at all (not when a filter hides them).
	refEmpty string
	// preSel is the row (plus one) that a list opened with a chosen row
	// (the breadcrumbs) keeps through the change event of its first frame.
	preSel   int
	refTitle string
}

// openRefs shows a list of places to go to, filtered by what is typed.
func (s *state) openRefs(title string, items []palItem) {
	p := &s.pal
	s.closeMenus()
	p.open, p.focus = true, true
	p.mode = palRefs
	p.refs, p.refTitle, p.refEmpty = items, title, ""
	p.ed.SetText("")
	p.query, p.body, p.sel, p.top = "", "", 0, 0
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

func (s *state) closePalette() {
	s.pal.open = false
	s.refocus()
}

// ensureIndex starts building the file list of the project. The list is
// built again when another folder is open or the explorer has seen the tree
// change since it was built (R65E-B2); Go to File, the palette modes and the
// breadcrumbs file picker share it.
func (s *state) ensureIndex() {
	root := s.exp.rootPath()
	if root == "" {
		return
	}
	if s.pal.idx == nil || s.pal.idx.Root != root && s.pal.idx.Started() || s.pal.idxGen != s.exp.treeGen {
		s.pal.idx = &ide.FileIndex{}
		s.pal.idxGen = s.exp.treeGen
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
	p.note = ""
	if p.mode != palRefs {
		p.mode, p.body = palModeOf(p.query)
	}
	switch p.mode {
	case palRefs:
		q := strings.ToLower(p.query)
		for _, r := range p.refs {
			if q == "" || strings.Contains(strings.ToLower(r.title), q) {
				p.items = append(p.items, r)
			}
		}
	case palSymbols:
		s.refilterSymbols()
	case palCommands:
		s.refilterCommands()
	case palLine:
		s.refilterLine()
	case palAddr:
		s.refilterAddr()
	default:
		s.refilterFiles()
	}
	s.paletteFileFallback()
	p.sel = min(p.sel, max(len(p.items)-1, 0))
	p.top = min(p.top, p.sel)
}

// paletteFileFallback keeps a prefix character from hijacking a file name: a
// name such as "$boot.asm" or "@x.bas" starts with a prefix, and when its mode
// finds nothing the whole text is searched among the files. The mode and its
// note stay when no file matches either.
func (s *state) paletteFileFallback() {
	p := &s.pal
	switch p.mode {
	case palFiles, palRefs:
		return
	}
	if len(p.items) > 0 || p.body == "" {
		return
	}
	mode, body, note := p.mode, p.body, p.note
	p.mode, p.body = palFiles, p.query
	s.refilterFiles()
	if len(p.items) == 0 {
		p.mode, p.body, p.note, p.line = mode, body, note, 0
	}
}

// paletteRunSide is Mod+Enter: in the file list it opens the file in a new
// group beside the focused one; elsewhere it is the same as Enter.
func (s *state) paletteRunSide(i int) {
	p := &s.pal
	if p.mode != palFiles || i < 0 || i >= len(p.items) || !p.items[i].enabled {
		s.paletteRun(i)
		return
	}
	root := ""
	if p.idx != nil {
		root = p.idx.Root
	}
	it := p.items[i]
	p.open = false
	line := p.line
	s.palRemember("f:" + it.title)
	if !s.openPath(filepath.Join(root, filepath.FromSlash(it.title))) {
		return
	}
	if s.splitFocused(true) && line > 0 {
		s.gotoLine(line)
	}
}

func (s *state) paletteRun(i int) {
	p := &s.pal
	if i < 0 || i >= len(p.items) {
		return
	}
	it := p.items[i]
	if !it.enabled {
		if it.reason != "" {
			s.status = s.tr.TF("cmd_disabled", map[string]any{"Title": it.title, "Reason": it.reason})
		}
		return
	}
	switch p.mode {
	case palRefs:
		p.open = false
		s.refocus()
		if it.run != nil {
			it.run()
		} else if it.folder != "" {
			s.openFolderPath(it.folder)
		} else if it.abs != "" {
			s.openPath(it.abs)
		} else if it.file != "" {
			s.openFileLine(it.file, it.line+1, it.col)
		} else if t := s.fgroup().cur(); t != nil && t.od != nil {
			gotoPos(t.ed, it.line, it.col)
		}
	case palSymbols:
		p.open = false
		s.refocus()
		s.openFileLine(it.file, it.line+1, it.col)
	case palLine:
		p.open = false
		s.refocus()
		s.gotoLine(it.line)
	case palAddr:
		p.open = false
		s.refocus()
		s.gotoAddress(it.arg)
	case palCommands:
		p.open = false
		s.refocus()
		s.palRemember("c:" + string(it.cmd))
		s.runCommand(it.cmd)
	default:
		root := ""
		if p.idx != nil {
			root = p.idx.Root
		}
		p.open = false
		line := p.line
		s.palRemember("f:" + it.title)
		if s.openPath(filepath.Join(root, filepath.FromSlash(it.title))) && line > 0 {
			s.gotoLine(line)
		}
	}
}

func (s *state) layoutPalette(gtx layout.Context) {
	p := &s.pal
	if !p.open {
		p.tip.hover = false // the pointer may leave while it is closed
		return
	}
	win := gtx.Constraints.Max
	// The rows that show at once: all of them, fewer in a low window, so the
	// box (input, rows, count or hint line) stays in the window and the
	// selection is never off screen (B41-P4).
	vis := min(max((win.Y-gtx.Dp(40)-gtx.Dp(8)-gtx.Dp(36)-gtx.Dp(4)-2*gtx.Dp(palRowDp))/max(gtx.Dp(palRowDp), 1), palMinRows), palRows)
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
	fs = append(fs, key.Filter{Focus: &p.ed, Name: "T", Required: key.ModShortcut})
	// Mod+Enter opens the chosen file to the side.
	fs = append(fs, key.Filter{Focus: &p.ed, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &p.ed, Name: key.NameEnter, Required: key.ModShortcut})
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
		case key.NameEscape:
			s.closePalette()
			return
		case "P":
			// The same key again closes the mode it opened, another one
			// switches to its mode.
			if ke.Modifiers&key.ModShift != 0 {
				s.openPalette(palCommands)
			} else {
				s.openPalette(palFiles)
			}
			return
		case "T":
			s.openPalette(palSymbols)
			return
		case key.NameReturn, key.NameEnter:
			s.paletteRunSide(p.sel)
			return
		case key.NameUpArrow:
			p.sel, p.preSel = max(p.sel-1, 0), 0
		case key.NameDownArrow:
			p.preSel = 0
			p.sel = min(p.sel+1, max(len(p.items)-1, 0))
		case key.NamePageUp:
			p.sel = max(p.sel-vis, 0)
		case key.NamePageDown:
			p.sel = min(p.sel+vis, max(len(p.items)-1, 0))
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
			if p.preSel > 0 && p.query == "" {
				p.sel = min(p.preSel-1, max(len(p.items)-1, 0))
			}
			p.preSel = 0
		case widget.SubmitEvent:
			s.paletteRun(p.sel)
			return
		}
	}
	if p.mode == palFiles && p.idx != nil {
		if _, done, _ := p.idx.Files(); done && p.query == p.ed.Text() && len(p.items) == 0 {
			s.refilter() // the index finished since the last keystroke
		}
	}
	if p.mode == palSymbols && s.sym.idx != nil {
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
	if p.sel >= p.top+vis {
		p.top = p.sel - vis + 1
	}

	rowH, pad := gtx.Dp(palRowDp), gtx.Dp(10)
	inputH := gtx.Dp(36)
	boxW := min(gtx.Dp(580), win.X-2*gtx.Dp(20))
	nrows := min(len(p.items), vis)
	if nrows == 0 {
		nrows = 1 // the "no results" row
	}
	cut := false // a limit cut the index: say so under the rows
	if p.mode == palFiles && p.idx != nil {
		_, _, cut = p.idx.Files()
	} else if p.mode == palSymbols && s.sym.idx != nil {
		_, cut = s.sym.idx.Done()
	}
	cut = cut && len(p.items) > 0
	boxH := inputH + nrows*rowH + gtx.Dp(4)
	if cut {
		boxH += rowH
	}
	hintRow := p.mode != palRefs // the line that lists the prefixes
	if hintRow {
		boxH += rowH
	}
	// A list with more rows than fit says so: a scroll bar, and for the
	// lists without a hint line (snippets, references) a count (B19-N3).
	more := len(p.items) > vis
	countRow := more && !hintRow
	if countRow {
		boxH += rowH
	}
	box := image.Rect((win.X-boxW)/2, gtx.Dp(40), (win.X+boxW)/2, gtx.Dp(40)+boxH)
	p.boxed, p.vis = box, vis
	wheel := func(pe pointer.Event) {
		if pe.Kind != pointer.Scroll || len(p.items) == 0 {
			return
		}
		step := int(pe.Scroll.Y) / max(rowH, 1)
		if step == 0 && pe.Scroll.Y != 0 {
			step = int(sign(pe.Scroll.Y))
		}
		p.top = min(max(p.top+step, 0), max(len(p.items)-vis, 0))
		p.sel = min(max(p.sel, p.top), p.top+vis-1)
	}
	for _, pe := range areaS(gtx, &p.box, box, pointer.Press|pointer.Scroll, pointer.CursorDefault, s.dlgSem(s.tr.T("a11y_palette"))) {
		wheel(pe)
	}
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card

	// The input.
	in := image.Rect(box.Min.X+pad, box.Min.Y+gtx.Dp(4), box.Max.X-pad, box.Min.Y+inputH-gtx.Dp(4))
	fill(gtx, in, tok().Base)
	outline(gtx, in, tok().Focus)
	func() {
		hint := s.tr.T("palette_hint_files")
		if p.mode == palRefs {
			hint = p.refTitle
		}
		p.ed.SemanticLabel = s.tr.T("a11y_palette")
		m := material.Editor(s.th, &p.ed, hint)
		m.TextSize, m.Color = palTextSp, tok().Text
		m.HintColor = tok().TextSecondary
		kit.LineEditor(gtx, s.th, m, in, gtx.Dp(8))
	}()

	// The rows.
	y := box.Min.Y + inputH
	if len(p.items) == 0 {
		msg := s.tr.T("palette_no_results")
		if p.mode == palFiles && p.idx != nil {
			if _, done, _ := p.idx.Files(); !done {
				msg = s.tr.T("palette_indexing")
			} else if p.idx.Refused() {
				msg = s.tr.T("too_large_to_index")
			}
		}
		if p.mode == palFiles && p.idx == nil && s.exp.rootPath() == "" {
			msg = s.tr.T("palette_why_project")
		}
		if p.mode == palSymbols {
			if s.sym.idx == nil {
				msg = s.tr.T("sym_no_project")
			} else if done, _ := s.sym.idx.Done(); !done {
				msg = s.tr.T("palette_indexing")
			} else if s.sym.idx.Refused() {
				msg = s.tr.T("too_large_to_index")
			}
		}
		if p.mode == palRefs && len(p.refs) == 0 && p.refEmpty != "" {
			msg = p.refEmpty
		}
		if p.note != "" {
			msg = p.note
		}
		s.drawText(gtx, image.Pt(box.Min.X+pad, y+s.vcenter(gtx, palTextSp, rowH)), msg, palTextSp, tok().TextSecondary, box.Dx()-2*pad)
		y += rowH
		s.palHint(gtx, box, y, rowH, pad, hintRow)
		return
	}
	for i := 0; i < nrows; i++ {
		idx := p.top + i
		if idx >= len(p.items) {
			break
		}
		it := p.items[idx]
		r := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rowH)
		for _, pe := range areaS(gtx, p.hits[i], r, pointer.Press|pointer.Enter|pointer.Leave|pointer.Cancel|pointer.Scroll, pointer.CursorPointer, sem{role: roleButton, label: it.title, desc: cmp.Or(it.reason, it.shortcut), selected: idx == p.sel, disabled: !it.enabled}) {
			switch pe.Kind {
			case pointer.Scroll:
				wheel(pe)
			case pointer.Enter:
				p.sel = idx
				if !p.tip.hover || p.tipRow != idx {
					p.tip.since = gtx.Now
				}
				p.tip.hover, p.tipRow = true, idx
			case pointer.Leave, pointer.Cancel:
				if p.tipRow == idx {
					p.tip.hover = false
				}
			case pointer.Press:
				s.paletteRun(idx)
				gtx.Execute(op.InvalidateCmd{})
				return
			}
		}
		if idx == p.sel {
			fill(gtx, r, tok().Selection)
		}
		// Text on the selected row keeps its contrast.
		on := func(c color.NRGBA) color.NRGBA {
			if idx == p.sel {
				return tok().OnSelection(c)
			}
			return c
		}
		c := on(tok().Text)
		if !it.enabled {
			c = on(tok().TextSecondary)
		}
		ty := y + s.vcenter(gtx, palTextSp, rowH)
		sw := 0
		cutText := false
		right := it.shortcut
		if !it.enabled && it.reason != "" {
			right = it.reason // a greyed row says why
		}
		if right != "" {
			sw = s.textW(gtx, right, tabTextSp)
			s.drawText(gtx, image.Pt(r.Max.X-pad-sw, y+s.vcenter(gtx, tabTextSp, rowH)), right, tabTextSp, on(tok().TextSecondary), 0)
		}
		if p.mode == palFiles {
			dir, name := filepath.Split(it.title)
			nw := s.drawText(gtx, image.Pt(r.Min.X+pad, ty), name, palTextSp, c, r.Dx()-2*pad)
			dw := s.drawText(gtx, image.Pt(r.Min.X+pad+nw+gtx.Dp(8), ty), dir, tabTextSp, on(tok().TextSecondary), r.Dx()-2*pad-nw-gtx.Dp(8))
			cutText = nw+gtx.Dp(8)+dw > r.Dx()-2*pad || s.textW(gtx, name, palTextSp) > r.Dx()-2*pad || s.textW(gtx, dir, tabTextSp) > r.Dx()-2*pad-nw-gtx.Dp(8)
		} else {
			tx, room := r.Min.X+pad, r.Dx()-2*pad-sw-gtx.Dp(12)
			if it.cat != "" {
				cw := s.drawText(gtx, image.Pt(tx, ty), it.cat+": ", palTextSp, on(tok().TextSecondary), room)
				tx, room = tx+cw, room-cw
			}
			s.drawText(gtx, image.Pt(tx, ty), it.title, palTextSp, c, room)
			cutText = s.textW(gtx, it.title, palTextSp) > room
		}
		if cutText && p.tip.hover && p.tipRow == idx {
			// Cut with an ellipsis: the whole text in a tooltip.
			s.hoverTip(gtx, &p.tip, r, it.title, "", false)
		}
		y += rowH
	}
	if more {
		// The scroll bar at the right edge of the rows.
		track := image.Rect(box.Max.X-gtx.Dp(6), box.Min.Y+inputH, box.Max.X-gtx.Dp(3), y)
		if f, ok := p.bar.draw(gtx, track, box.Max.X-gtx.Dp(6), len(p.items), vis, p.top, rowH); ok {
			p.top = f
			p.sel = min(max(p.sel, p.top), p.top+vis-1)
		}
	}
	if countRow {
		last := min(p.top+vis, len(p.items))
		s.drawText(gtx, image.Pt(box.Min.X+pad, y+s.vcenter(gtx, tabTextSp, rowH)), s.tr.TF("palette_count", map[string]any{"From": p.top + 1, "To": last, "Total": len(p.items)}), tabTextSp, tok().TextSecondary, box.Dx()-2*pad)
		y += rowH
	}
	if cut {
		s.drawText(gtx, image.Pt(box.Min.X+pad, y+s.vcenter(gtx, tabTextSp, rowH)), s.tr.T("palette_index_cut"), tabTextSp, tok().TextSecondary, box.Dx()-2*pad)
		y += rowH
	}
	s.palHint(gtx, box, y, rowH, pad, hintRow)
}

// palHint draws the one-line list of the prefixes under the rows.
func (s *state) palHint(gtx layout.Context, box image.Rectangle, y, rowH, pad int, on bool) {
	if !on {
		return
	}
	s.drawText(gtx, image.Pt(box.Min.X+pad, y+s.vcenter(gtx, tabTextSp, rowH)), s.palHintText(), tabTextSp, tok().TextSecondary, box.Dx()-2*pad)
}

// palHintText is the prefix list; in the file list it ends with the key that
// opens the chosen file to the side (Cmd+Enter on macOS, Ctrl+Enter elsewhere).
func (s *state) palHintText() string {
	text := s.tr.T("palette_prefix_hint")
	if s.pal.mode == palFiles {
		text += "   " + s.tr.TF("palette_side_hint", map[string]any{"Key": ide.FormatKey(key.NameReturn, key.ModShortcut, runtime.GOOS == "darwin")})
	}
	return text
}
