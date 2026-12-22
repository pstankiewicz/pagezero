package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/gfx/source"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/tools"
	"pagezero/internal/ui/gfxed"
	"pagezero/internal/ui/kit"
)

// The hex editor and the disassembly view of a binary file are one tab: the
// same bytes, shown as rows of 16 or as 6502 instructions (for a .prg). The
// logic (bytes, undo, load address, marks, export) is in package tools.

type binTab struct {
	doc    *tools.HexDoc
	cpu    m6502.Variant // the processor of the project when the file was opened
	disasm bool
	cur    int // hex: byte offset; disasm: line index
	anchor int // disasm: the other end of a selection
	nib    int // hex: 1 when the high digit of the byte is typed
	top    int // first row shown
	rows   int // rows that fit, from the last frame

	marks   *tools.Marks
	list    *tools.Listing
	listVer uint64
	marksN  int
	pat     []byte        // last search
	gfx     tools.GfxMode // the picture beside the hex rows

	tag   hit
	body  hit
	chg   hit // the Change type button
	note  string
	lastY int

	fg binFile // what the tab knows of its file on disk (binguard.go)
}

func (t *binTab) title() string {
	n := filepath.Base(t.doc.Path)
	if t.doc.Modified() {
		n = "• " + n
	}
	return n
}

// openBin opens a file in the hex or the disassembly view, or shows the tab
// it is already open in.
func (s *state) openBin(path string, disasm bool) bool {
	path = filepath.Clean(path)
	for _, g := range s.groups() {
		for i, t := range g.tabs {
			if t.bt != nil && sameFile(t.bt.doc.Path, path) {
				t.bt.setMode(disasm && t.bt.doc.IsPRG())
				s.activate(g, i)
				return true
			}
		}
	}
	doc, err := tools.OpenHex(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(path), "Err": s.osErrText(err)})
		return false
	}
	bt := &binTab{doc: doc, cpu: s.cpuVariant()}
	bt.fg.track(path)
	bt.setMode(disasm && doc.IsPRG())
	s.insertTab(s.fgroup(), &tab{bt: bt})
	s.recordRecent(path, false)
	if doc.Capped {
		s.status = s.tr.T("hex_capped")
	}
	return true
}

func (t *binTab) setMode(disasm bool) {
	if t.disasm == disasm {
		return
	}
	t.disasm = disasm
	t.cur, t.anchor, t.top, t.nib = 0, 0, 0, 0
}

func (s *state) askHexOpen(disasm bool) {
	s.ask1(s.dlg.chooseFile, func(p string) { s.openBin(p, disasm) })
}

// listing returns the disassembly, made again after an edit or a mark.
func (t *binTab) listing() *tools.Listing {
	if t.list == nil || t.listVer != t.doc.Ver || t.marksN != 0 {
		if t.marks == nil {
			t.marks = tools.NewMarks(max(t.doc.Len()-2, 0))
		}
		t.list, _ = tools.DisassembleCPU(t.cpu, t.doc.Bytes(), t.marks)
		t.listVer, t.marksN = t.doc.Ver, 0
	}
	return t.list
}

func (t *binTab) lineCount() int {
	if !t.disasm {
		return (t.doc.Len() + 15) / 16
	}
	if l := t.listing(); l != nil {
		return len(l.Lines)
	}
	return 0
}

// curRow is the row the cursor is on.
func (t *binTab) curRow() int {
	if t.disasm {
		return t.cur
	}
	return t.cur / 16
}

func (t *binTab) move(delta int) {
	t.nib = 0
	if t.disasm {
		t.cur = min(max(t.cur+delta, 0), max(t.lineCount()-1, 0))
		return
	}
	t.cur = min(max(t.cur+delta, 0), max(t.doc.Len()-1, 0))
}

func (t *binTab) reveal() {
	r := t.curRow()
	if r < t.top {
		t.top = r
	}
	if t.rows > 0 && r >= t.top+t.rows {
		t.top = r - t.rows + 1
	}
	t.top = min(max(t.top, 0), max(t.lineCount()-1, 0))
}

// gotoValue moves the cursor to an address (a .prg) or an offset.
func (t *binTab) gotoValue(v int) bool {
	off, err := t.doc.OffsetOf(v)
	if err != nil {
		return false
	}
	if !t.disasm {
		t.cur, t.nib = off, 0
		t.reveal()
		return true
	}
	l := t.listing()
	if l == nil {
		return false
	}
	o := off - 2
	i := sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].Off+l.Lines[i].Size > o })
	if i >= len(l.Lines) {
		return false
	}
	t.cur, t.anchor = i, i
	t.reveal()
	return true
}

// binHexAnswered reports that the tab shows a graphics file the user once
// answered "hex" for.
func (s *state) binHexAnswered(t *binTab) bool {
	return s.gfxKinds[s.gfxKindKey(t.doc.Path)] == gfxHexChoice && gfxed.IsGraphicsFile(t.doc.Path)
}

// binChangeType forgets the "hex" answer and asks what the file is again.
func (s *state) binChangeType(t *binTab) {
	delete(s.gfxKinds, s.gfxKindKey(t.doc.Path))
	s.touch()
	s.openGfxFileAsk(t.doc.Path, true)
}

func (s *state) binAskGoto(t *binTab) {
	s.ask(s.tr.T("hex_goto"), "", nil, func(text string) {
		v, err := tools.EvalString(text, nil)
		if err != nil || !t.gotoValue(int(v)) {
			s.status = s.tr.TF("hex_goto_bad", map[string]any{"Text": text})
		}
	})
}

func (s *state) binAskFind(t *binTab) {
	s.ask(s.tr.T("hex_find"), "", nil, func(text string) {
		b, err := tools.ParseBytes(text)
		if err != nil || len(b) == 0 {
			s.status = s.tr.TF("hex_find_bad", map[string]any{"Text": text})
			return
		}
		t.pat = b
		s.binFindNext(t)
	})
}

func (s *state) binFindNext(t *binTab) {
	if len(t.pat) == 0 || t.disasm {
		return
	}
	i := t.doc.Find(t.pat, t.cur+1)
	if i < 0 {
		i = t.doc.Find(t.pat, 0)
	}
	if i < 0 {
		s.status = s.tr.T("hex_not_found")
		return
	}
	t.cur, t.nib = i, 0
	t.reveal()
}

func (s *state) saveBin(t *binTab) bool {
	if t.doc.ReadOnly() {
		s.status = s.tr.T("hex_capped")
		return false
	}
	b := s.hexSubject(t)
	if s.binSaveAsks(b) {
		return false
	}
	if err := s.binWrite(b, func() error { return t.doc.Save(gfxed.WriteFileAtomic) }); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(t.doc.Path), "Err": s.osErrText(err)})
		return false
	}
	s.status = s.tr.T("status_saved")
	return true
}

// binExport asks for the assembler and the file, and writes the source.
func (s *state) binExport(t *binTab) {
	l := t.listing()
	if l == nil {
		return
	}
	var btns []askButton
	for _, d := range []source.Dialect{source.ACME, source.Tass64, source.KickAss, source.CA65, source.DASM} {
		btns = append(btns, askButton{label: tools.DialectName(d), act: func() {
			name := strings.TrimSuffix(filepath.Base(t.doc.Path), filepath.Ext(t.doc.Path)) + ".asm"
			s.ask1(func() (string, error) { return s.dlg.saveFile(name) }, func(p string) {
				src := l.ExportSource(tools.ExportOpts{Dialect: d, Name: filepath.Base(t.doc.Path)})
				cp := filepath.Clean(p)
				if err := s.guardedWriteFile(cp, []byte(src), 0o644); err != nil {
					if isWriteRefused(err) {
						return
					}
					s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(p), "Err": s.osErrText(err)})
					return
				}
				s.status = s.tr.TF("disasm_exported", map[string]any{"Name": filepath.Base(p)})
				s.notifyWritten(filepath.Clean(p), true)
				s.expReloadFor(p)
			})
		}})
	}
	s.ask(s.tr.T("disasm_export_ask"), "", btns, nil)
}

// binStatus is the right side of the status bar.
func (s *state) binStatus(t *binTab) []string {
	out := []string{s.tr.T("hex_mode_hex")}
	if t.disasm {
		out[0] = s.tr.TF("hex_mode_disasm", map[string]any{"Export": ide.FormatKey("E", key.ModShortcut, runtime.GOOS == "darwin")})
	}
	if l, ok := t.doc.LoadAddr(); ok {
		out = append(out, s.tr.TF("hex_load", map[string]any{"Addr": fmt.Sprintf("$%04X", l)}))
	}
	if t.doc.Modified() {
		out = append(out, s.tr.T("status_modified"))
	}
	if t.doc.Capped {
		out = append(out, s.tr.T("hex_readonly"))
	}
	if !t.disasm && t.gfx != tools.GfxOff {
		out = append(out, s.gfxModeName(t.gfx))
	}
	return out
}

var hexKeyNames = func() []key.Name {
	var n []key.Name
	for c := '0'; c <= '9'; c++ {
		n = append(n, key.Name(string(c)))
	}
	for c := 'A'; c <= 'F'; c++ {
		n = append(n, key.Name(string(c)))
	}
	return n
}()

func (s *state) layoutBinTab(gtx layout.Context, t *binTab, focused bool) layout.Dimensions {
	size := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	sp := unit.Sp(13)
	rowH := s.textH(gtx, sp)
	cw := s.monoCharW(gtx, sp)
	// The hex view has a second header row: the byte column numbers.
	hx := 0
	if !t.disasm {
		hx = rowH
	}
	t.rows = max((size.Y-rowH-hx)/rowH-0, 1)

	if focused && s.binReq {
		if gtx.Focused(&t.tag) {
			s.binReq = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &t.tag})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if focused {
		s.binKeys(gtx, t)
	}
	t.reveal()

	// Pointer: click moves the cursor, the wheel scrolls.
	bodyR := image.Rect(0, rowH+hx, size.X, size.Y)
	for _, pe := range areaS(gtx, &t.body, bodyR, pointer.Press|pointer.Scroll, pointer.CursorText, sem{role: roleEdit, label: t.title()}) {
		switch pe.Kind {
		case pointer.Scroll:
			t.top = min(max(t.top+int(pe.Scroll.Y/float32(rowH)*3+sign(pe.Scroll.Y)), 0), max(t.lineCount()-1, 0))
		case pointer.Press:
			row := t.top + int(pe.Position.Y)/rowH
			if t.disasm {
				t.cur = min(max(row, 0), max(t.lineCount()-1, 0))
				t.anchor = t.cur
			} else {
				col := (int(pe.Position.X)/cw - 8)
				k := 0
				switch {
				case col >= 27:
					k = (col - 1) / 3
				case col > 0:
					k = col / 3
				}
				t.cur = min(max(row*16+min(max(k, 0), 15), 0), max(t.doc.Len()-1, 0))
			}
			t.nib = 0
			gtx.Execute(key.FocusCmd{Tag: &t.tag})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	cl := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &t.tag)
	cl.Pop()

	// Header.
	fill(gtx, image.Rect(0, 0, size.X, rowH), tok().Chrome)
	hdr := s.tr.TF("hex_header", map[string]any{"Name": filepath.Base(t.doc.Path), "Size": t.doc.Total})
	hdrW := size.X
	if s.binHexAnswered(t) {
		// The file was answered "hex" once and opens as bytes from now on:
		// the way back is here.
		b := btnSpec{label: s.tr.T("hex_change_type"), size: kit.Small, textSp: findBtnSp, tip: s.tr.T("hex_change_type_tip")}
		w := s.btnW(gtx, b)
		r := image.Rect(size.X-w-gtx.Dp(6), 0, size.X-gtx.Dp(6), rowH)
		if s.btn(gtx, s.btnFor(&t.chg), r, b) {
			s.binChangeType(t)
		}
		hdrW = r.Min.X
	}
	s.drawText(gtx, image.Pt(gtx.Dp(8), 0), hdr+"   "+strings.Join(s.binStatus(t), "  |  "), sp, tok().TextSecondary, hdrW)

	if hx > 0 {
		s.monoText(gtx, image.Pt(gtx.Dp(8), rowH), hexColumnHeader(s.tr.T("hex_col_text")), sp, tok().TextSecondary, size.X)
		fill(gtx, image.Rect(0, rowH+hx-1, size.X, rowH+hx), tok().Border)
	}
	lines := t.lineCount()
	for r := 0; r < t.rows && t.top+r < lines; r++ {
		y := rowH + hx + r*rowH
		idx := t.top + r
		if t.disasm {
			s.drawDisasmRow(gtx, t, idx, y, rowH, cw, sp, size.X)
		} else {
			s.drawHexRow(gtx, t, idx, y, rowH, cw, sp, size.X)
		}
	}
	if !t.disasm && t.gfx != tools.GfxOff {
		s.drawGfxPane(gtx, t, image.Rect(gtx.Dp(8)+78*cw+gtx.Dp(12), rowH+hx, size.X, size.Y))
	}
	return layout.Dimensions{Size: size}
}

// hexColumnHeader is the line over the hex rows: the byte numbers 00 to 0F
// above their columns (laid out like tools.HexDoc.Row) and the name of the
// text column.
func hexColumnHeader(text string) string {
	var b strings.Builder
	b.WriteString("        ")
	for i := 0; i < 16; i++ {
		b.WriteString(fmt.Sprintf("%02X ", i))
		if i == 7 {
			b.WriteByte(' ')
		}
	}
	b.WriteByte(' ')
	b.WriteString(text)
	return b.String()
}

func sign(f float32) float32 {
	switch {
	case f > 0:
		return 1
	case f < 0:
		return -1
	}
	return 0
}

func (s *state) drawHexRow(gtx layout.Context, t *binTab, row, y, rowH, cw int, sp unit.Sp, w int) {
	off := row * 16
	x0 := gtx.Dp(8)
	if t.cur >= off && t.cur < off+16 {
		k := t.cur - off
		col := 8 + k*3
		if k >= 8 {
			col++
		}
		fill(gtx, image.Rect(x0+col*cw, y, x0+(col+2)*cw, y+rowH), tok().Selection)
		if s.td == nil {
			outline(gtx, image.Rect(x0+col*cw, y, x0+(col+2)*cw, y+rowH), tok().Focus)
		}
	}
	s.monoText(gtx, image.Pt(x0, y), t.doc.Row(off), sp, tok().Text, w)
}

func (s *state) drawDisasmRow(gtx layout.Context, t *binTab, idx, y, rowH, cw int, sp unit.Sp, w int) {
	l := t.listing()
	if l == nil || idx >= len(l.Lines) {
		return
	}
	ln := l.Lines[idx]
	x0 := gtx.Dp(8)
	lo, hi := min(t.cur, t.anchor), max(t.cur, t.anchor)
	if idx >= lo && idx <= hi {
		fill(gtx, image.Rect(0, y, w, y+rowH), tok().Selection)
	}
	var bs strings.Builder
	for _, b := range l.Bytes(ln)[:min(ln.Size, 3)] {
		fmt.Fprintf(&bs, "%02X ", b)
	}
	if ln.Size > 3 {
		bs.WriteString("..")
	}
	label := ""
	if n, ok := l.Labels[ln.Addr]; ok {
		label = n + ":"
	}
	c := tok().Text
	if ln.Kind != tools.LineCode {
		c = tok().TextSecondary
	}
	if idx >= lo && idx <= hi {
		c = tok().OnSelection(c)
	}
	txt := fmt.Sprintf("$%04X  %-9s %-6s %s", ln.Addr, bs.String(), label, l.Text(ln))
	s.monoText(gtx, image.Pt(x0, y), txt, sp, c, w)
}

// binKeyFilters are the keys the tab reads.
func binKeyFilters(t *binTab) []event.Filter {
	var fs []event.Filter
	nav := []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd}
	for _, n := range nav {
		opt := key.ModShift | key.ModShortcut
		if n == key.NamePageUp || n == key.NamePageDown {
			// Ctrl+PageUp and Ctrl+PageDown switch tabs on Windows and Linux,
			// as in the code editor: the hex view does not read them.
			opt = key.ModShift
		}
		fs = append(fs, key.Filter{Focus: &t.tag, Name: n, Optional: opt})
	}
	fs = append(fs, key.FocusFilter{Target: &t.tag}, key.Filter{Focus: &t.tag, Name: key.NameTab})
	for _, n := range []key.Name{"S", "Z", "Y", "G"} {
		fs = append(fs, key.Filter{Focus: &t.tag, Name: n, Required: key.ModShortcut})
	}
	fs = append(fs, key.Filter{Focus: &t.tag, Name: key.NameF3})
	fs = append(fs, key.Filter{Focus: &t.tag, Name: key.NameF2})
	for _, n := range hexKeyNames {
		fs = append(fs, key.Filter{Focus: &t.tag, Name: n, Optional: key.ModShortcut})
	}
	return fs
}

// binKeys handles the keyboard of the tab.
func (s *state) binKeys(gtx layout.Context, t *binTab) {
	fs := binKeyFilters(t)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		short := ke.Modifiers.Contain(key.ModShortcut)
		shift := ke.Modifiers.Contain(key.ModShift)
		page := max(t.rows-1, 1)
		step := 1
		if !t.disasm {
			step = 16
		}
		switch ke.Name {
		case key.NameUpArrow:
			t.move(-step)
		case key.NameDownArrow:
			t.move(step)
		case key.NameLeftArrow:
			if !t.disasm {
				t.move(-1)
			}
		case key.NameRightArrow:
			if !t.disasm {
				t.move(1)
			}
		case key.NamePageUp:
			t.move(-page * step)
		case key.NamePageDown:
			t.move(page * step)
		case key.NameHome:
			if short {
				t.cur = 0
			} else if !t.disasm {
				t.cur -= t.cur % 16
			}
			t.nib = 0
		case key.NameEnd:
			if short {
				t.cur = max(t.lineCount()-1, 0)
				if !t.disasm {
					t.cur = max(t.doc.Len()-1, 0)
				}
			} else if !t.disasm {
				t.cur = min(t.cur-t.cur%16+15, max(t.doc.Len()-1, 0))
			}
			t.nib = 0
		case key.NameTab:
			if t.doc.IsPRG() {
				t.setMode(!t.disasm)
			} else {
				s.status = s.tr.T("hex_no_disasm")
			}
		case key.NameF3:
			s.binFindNext(t)
		case key.NameF2:
			if !t.disasm {
				t.gfx = tools.NextGfx(t.gfx)
			}
		case "S":
			if short {
				s.saveBin(t)
			}
		case "Z":
			if short {
				if off, ok := t.doc.Undo(); ok {
					t.cur = min(off, t.doc.Len()-1)
					t.disasm = t.disasm && t.doc.IsPRG()
				}
			}
		case "Y":
			if short {
				if off, ok := t.doc.Redo(); ok {
					t.cur = min(off, t.doc.Len()-1)
				}
			}
		case "G":
			if short {
				s.binAskGoto(t)
			}
		default:
			s.binChar(t, ke, short)
		}
		if t.disasm && !shift && ke.Name != "D" && ke.Name != "C" {
			t.anchor = t.cur
		}
		t.reveal()
	}
}

// binChar handles a letter or a digit: a hex digit in the hex view, the
// code and data marks in the disassembly view.
func (s *state) binChar(t *binTab, ke key.Event, short bool) {
	if short {
		switch ke.Name {
		case "F":
			s.binAskFind(t)
		case "E":
			if t.disasm {
				s.binExport(t)
			}
		}
		return
	}
	name := string(ke.Name)
	if t.disasm {
		kind := tools.MarkAuto
		switch name {
		case "D":
			kind = tools.MarkData
		case "C":
			kind = tools.MarkCode
		default:
			return
		}
		l := t.listing()
		if l == nil || t.cur >= len(l.Lines) {
			return
		}
		lo, hi := min(t.cur, t.anchor), max(t.cur, t.anchor)
		first, last := l.Lines[lo], l.Lines[min(hi, len(l.Lines)-1)]
		t.marks.Set(l.Load, first.Addr, last.Addr+last.Size, kind)
		t.marksN++
		return
	}
	if t.doc.ReadOnly() || len(name) != 1 {
		return
	}
	v := strings.IndexByte("0123456789ABCDEF", name[0])
	if v < 0 {
		return
	}
	if err := t.doc.SetNibble(t.cur, t.nib == 0, byte(v)); err != nil {
		s.status = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	if t.nib == 0 {
		t.nib = 1
	} else {
		t.nib = 0
		t.move(1)
	}
}

// monoCharW is the width of one character of the monospace font.
func (s *state) monoCharW(gtx layout.Context, sp unit.Sp) int {
	const probe = "0000000000"
	lb := material.Label(s.th, sp, probe)
	lb.Font, lb.MaxLines = view.MonoFont, 1
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := lb.Layout(g)
	m.Stop()
	return max(d.Size.X/len(probe), 1)
}
