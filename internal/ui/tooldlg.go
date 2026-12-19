package ui

import (
	"image"
	"image/color"
	"io"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/view"
	"pagezero/internal/gfx/source"
	"pagezero/internal/ide"
	"pagezero/internal/tools"
	"pagezero/internal/ui/gfxed"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The tool dialogs: a small form (text fields and choices), a preview of the
// result and the buttons that put it into the code or on the clipboard. The
// table generator, the gradient designer, the text converter and the
// calculator are all one toolDlg with their own fields and their own compute
// function; the maths is in package tools.

type tdField struct {
	key  string         // message ID of the label
	ed   *widget.Editor // a text field, or nil for a choice
	opts []string       // translated choices
	idx  int
	tag  hit // keyboard tag of a choice
	row  hit // click area
}

type toolDlg struct {
	kind   string
	title  string
	fields []*tdField
	focus  int
	req    bool    // set the focus on the field next frame
	shown  int     // preview lines the last frame drew
	ring   dlgRing // Tab walks the fields, then the buttons
	dirty  bool

	compute func(d *toolDlg)
	// insert replaces the insertion at the caret, when set (it reports
	// whether the dialog may close); ed is the graphics editor of a sprite
	// tool.
	insert func(txt string) bool
	ed     *gfxed.Editor
	// the result
	out    []string  // preview lines
	text   string    // what Insert and Copy use
	copies [3]string // the calculator: hex, decimal and binary, for the Copy buttons
	note   string    // translated message, an error when err is set
	err    bool
	fonts  []gfxed.Font
	swatch []int // colours to show as bars
	// The scroller preview: screen codes of the text, the font it is drawn
	// with (2048 bytes) and the position of the scroll in pixels.
	codes  []byte
	font   []byte
	scroll int
	speed  int

	scrim, box, bIns, bCopy, bCopyDec, bCopyBin, bClose hit
}

func (f *tdField) value() string {
	if f.ed != nil {
		return strings.TrimSpace(f.ed.Text())
	}
	return ""
}

func (s *state) textField(key, initial string) *tdField {
	f := &tdField{key: key, ed: new(widget.Editor)}
	f.ed.SingleLine, f.ed.Submit = true, true
	f.ed.SetText(initial)
	return f
}

func (s *state) choiceField(key string, idx int, opts ...string) *tdField {
	return &tdField{key: key, opts: opts, idx: idx}
}

// num reads a field as a number; a bad one gives def and false.
func (f *tdField) num(def float64) (float64, bool) {
	v, err := tools.EvalString(f.value(), nil)
	if err != nil {
		return def, false
	}
	return v, true
}

func (f *tdField) intval(def int) (int, bool) {
	v, ok := f.num(float64(def))
	if !ok || v != float64(int(v)) {
		return def, false
	}
	return int(v), true
}

func (s *state) registerToolCommands() {
	s.disp.On(ide.CmdToolTable, func() { s.openTool("table") })
	s.disp.On(ide.CmdToolGradient, func() { s.openTool("gradient") })
	s.disp.On(ide.CmdToolText, func() { s.openTool("text") })
	s.disp.On(ide.CmdToolScroller, func() { s.openTool("scroller") })
	s.disp.On(ide.CmdToolCalc, func() { s.openTool("calc") })
	s.disp.On(ide.CmdGfxExportPointers, func() { s.openTool("sprptr") })
	s.disp.On(ide.CmdToolAnimTable, func() { s.openTool("anim") })
	s.disp.On(ide.CmdToolMux, func() { s.openTool("mux") })
	s.disp.On(ide.CmdToolHex, func() { s.askHexOpen(false) })
	s.disp.On(ide.CmdToolDisasm, func() { s.askHexOpen(true) })
	s.disp.On(ide.CmdToolLint, s.runLint)
	s.disp.On(ide.CmdToolLintClear, s.clearLint)
}

// dialectFields is the list of syntaxes: the one of the file being edited
// first, then each of them.
func (s *state) syntaxField() *tdField {
	opts := []string{s.tr.T("tool_syntax_file")}
	for _, d := range tools.Dialects() {
		opts = append(opts, tools.DialectName(d))
	}
	return s.choiceField(s.tr.T("tool_syntax"), 0, opts...)
}

// currentDialect is the syntax of the document in the focused editor.
func (s *state) currentDialect() source.Dialect {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return source.ACME
	}
	buf := t.od.doc.Buf
	head := string(buf.Slice(0, min(buf.Len(), 32<<10), nil))
	d := source.DialectFor(t.od.doc.Path, head)
	if !d.IsAsm() && d != source.C && d != source.BASIC {
		return source.ACME
	}
	if d == "" {
		return source.ACME
	}
	return d
}

func (td *toolDlg) dialect(s *state, f *tdField) source.Dialect {
	if f.idx == 0 {
		return s.currentDialect()
	}
	return tools.Dialects()[f.idx-1]
}

func (s *state) openTool(kind string) {
	s.closeMenus()
	s.pal.open = false
	td := &toolDlg{kind: kind, req: true, dirty: true}
	switch kind {
	case "table":
		td.title = s.tr.T("cmd_tools_table")
		td.fields = []*tdField{
			s.choiceField(s.tr.T("tbl_kind"), 0, s.tr.T("tbl_sine"), s.tr.T("tbl_cosine"), s.tr.T("tbl_expr"), s.tr.T("tbl_linear")),
			s.textField(s.tr.T("tbl_expr_f"), "x*2"),
			s.textField(s.tr.T("tbl_size"), "256"),
			s.textField(s.tr.T("tbl_amp"), "127.5"),
			s.textField(s.tr.T("tbl_off"), "127.5"),
			s.textField(s.tr.T("tbl_periods"), "1"),
			s.choiceField(s.tr.T("tbl_type"), 0, s.tr.T("tbl_ubyte"), s.tr.T("tbl_sbyte"), s.tr.T("tbl_uword"), s.tr.T("tbl_sword")),
			s.choiceField(s.tr.T("tbl_split"), 0, s.tr.T("tool_off"), s.tr.T("tool_on")),
			s.textField(s.tr.T("tool_name"), "sine"),
			s.syntaxField(),
		}
		td.compute = s.computeTable
	case "gradient":
		td.title = s.tr.T("cmd_tools_gradient")
		td.fields = []*tdField{
			s.textField(s.tr.T("grad_stops"), "blue"),
			s.textField(s.tr.T("grad_hold"), "1"),
			s.choiceField(s.tr.T("grad_mirror"), 1, s.tr.T("tool_off"), s.tr.T("tool_on")),
			s.textField(s.tr.T("grad_length"), "0"),
			s.textField(s.tr.T("tool_name"), "colours"),
			s.syntaxField(),
		}
		td.compute = s.computeGradient
	case "text":
		td.title = s.tr.T("cmd_tools_text")
		td.fields = []*tdField{
			s.textField(s.tr.T("txt_text"), "HELLO {red}WORLD"),
			s.choiceField(s.tr.T("txt_mode"), 0, s.tr.T("txt_petscii"), s.tr.T("txt_screen"), s.tr.T("txt_decode")),
			s.choiceField(s.tr.T("txt_set"), 0, s.tr.T("txt_upper"), s.tr.T("txt_lower")),
			s.choiceField(s.tr.T("txt_braces"), 1, s.tr.T("tool_off"), s.tr.T("tool_on")),
			s.textField(s.tr.T("txt_pad_start"), "0"),
			s.textField(s.tr.T("txt_pad_end"), "0"),
			s.choiceField(s.tr.T("txt_term"), 0, s.tr.T("txt_term_none"), "$00", "$FF", s.tr.T("txt_term_bit7")),
			s.textField(s.tr.T("tool_name"), "text"),
			s.syntaxField(),
		}
		td.compute = s.computeText
	case "scroller":
		td.title = s.tr.T("cmd_tools_scroller")
		fonts := s.fonts()
		names := []string{s.tr.T("scr_no_font")}
		for _, f := range fonts {
			names = append(names, f.Name)
		}
		td.fonts = fonts
		td.fields = []*tdField{
			s.textField(s.tr.T("scr_text"), "HELLO WORLD - THIS IS A SCROLLER"),
			s.choiceField(s.tr.T("txt_set"), 0, s.tr.T("txt_upper"), s.tr.T("txt_lower")),
			s.choiceField(s.tr.T("scr_font"), min(1, len(names)-1), names...),
			s.textField(s.tr.T("txt_pad_start"), "40"),
			s.textField(s.tr.T("txt_pad_end"), "40"),
			s.choiceField(s.tr.T("txt_term"), 1, s.tr.T("txt_term_none"), "$00", "$FF", s.tr.T("txt_term_bit7")),
			s.textField(s.tr.T("scr_speed"), "2"),
			s.textField(s.tr.T("tool_name"), "scrolltext"),
			s.syntaxField(),
		}
		td.compute = s.computeScroller
	case "sprptr", "anim", "mux":
		if !s.spriteToolFields(td) {
			return
		}
	case "calc":
		td.title = s.tr.T("cmd_tools_calc")
		td.fields = []*tdField{
			s.textField(s.tr.T("calc_expr"), s.calcPrefill()),
			s.choiceField(s.tr.T("calc_bits"), 1, "8", "16"),
			s.choiceField(s.tr.T("calc_clock"), 0, "PAL", "NTSC"),
			s.choiceField(s.tr.T("calc_insert_as"), 0, "hex", "dec"),
		}
		td.compute = s.computeCalc
	}
	if kind != "calc" {
		s.restoreToolFields(td)
	}
	if kind == "text" || kind == "scroller" {
		s.prefillText(td)
	}
	s.td = td
}

// toolMemField is the remembered value of a field of a tool dialog.
type toolMemField struct {
	text string
	idx  int
}

// rememberToolFields keeps the fields of a dialog for the next one of the
// same kind. The calculator starts from the selection instead.
func (s *state) rememberToolFields(td *toolDlg) {
	if td == nil || td.kind == "calc" {
		return
	}
	if s.toolMem == nil {
		s.toolMem = map[string][]toolMemField{}
	}
	mem := make([]toolMemField, len(td.fields))
	for i, f := range td.fields {
		mem[i].idx = f.idx
		if f.ed != nil {
			mem[i].text = f.ed.Text()
		}
	}
	s.toolMem[td.kind] = mem
}

// restoreToolFields puts the remembered values back into a new dialog.
func (s *state) restoreToolFields(td *toolDlg) {
	mem := s.toolMem[td.kind]
	if len(mem) != len(td.fields) {
		return
	}
	for i, f := range td.fields {
		if f.ed != nil {
			f.ed.SetText(mem[i].text)
		} else if mem[i].idx >= 0 && mem[i].idx < len(f.opts) {
			f.idx = mem[i].idx
		}
	}
}

func (s *state) closeTool() {
	s.rememberToolFields(s.td)
	s.td = nil
	s.refocus()
}

func (s *state) emitOpts(td *toolDlg, name, syn *tdField, word, signed bool) tools.EmitOpts {
	return tools.EmitOpts{Dialect: td.dialect(s, syn), Name: name.value(), Word: word, Signed: signed}
}

func (s *state) computeTable(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err = nil, "", "", false
	fail := func(msg string) { td.note, td.err = msg, true }
	size, ok := f[2].intval(0)
	if !ok {
		fail(s.tr.T("tbl_bad_size"))
		return
	}
	amp, ok1 := f[3].num(0)
	off, ok2 := f[4].num(0)
	per, ok3 := f[5].num(1)
	if !ok1 || !ok2 || !ok3 {
		fail(s.tr.T("tool_bad_number"))
		return
	}
	spec := tools.TableSpec{Kind: tools.TableKind(f[0].idx), Expr: f[1].value(), Size: size, Amplitude: amp, Offset: off, Periods: per,
		Word: f[6].idx >= 2, Signed: f[6].idx == 1 || f[6].idx == 3}
	tb, err := tools.Generate(spec)
	if err != nil {
		td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
		return
	}
	lo, hi := spec.Range()
	td.out = append(td.out, tb.Chart(lo, hi, 64, 8)...)
	o := s.emitOpts(td, f[8], f[9], spec.Word, spec.Signed)
	if f[7].idx == 1 && spec.Word {
		td.text = tools.EmitSplit(tb.Values, o)
	} else {
		td.text = tools.Emit(tb.Values, o)
	}
	td.out = append(td.out, "")
	td.out = append(td.out, strings.Split(strings.TrimRight(td.text, "\n"), "\n")...)
	if tb.Clipped > 0 {
		td.note = s.tr.TF("tbl_clipped", map[string]any{"N": tb.Clipped})
	}
}

func (s *state) computeGradient(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err, td.swatch = nil, "", "", false, nil
	hold, ok1 := f[1].intval(1)
	length, ok2 := f[3].intval(0)
	if !ok1 || !ok2 {
		td.note, td.err = s.tr.T("tool_bad_number"), true
		return
	}
	vals, err := tools.Gradient(tools.GradientSpec{Stops: f[0].value(), Hold: hold, Mirror: f[2].idx == 1, Length: length})
	if err != nil {
		td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
		return
	}
	td.swatch = vals
	td.text = tools.Emit(vals, s.emitOpts(td, f[4], f[5], false, false))
	td.out = strings.Split(strings.TrimRight(td.text, "\n"), "\n")
	td.note = s.tr.TF("grad_count", map[string]any{"N": len(vals)})
}

func (s *state) computeText(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err = nil, "", "", false
	lower := f[2].idx == 1
	if f[1].idx == 2 { // bytes to text
		b, err := tools.ParseBytes(f[0].value())
		if err != nil {
			td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
			return
		}
		td.text = tools.Decode(b, false, lower)
		td.out = []string{td.text}
		return
	}
	ps, ok1 := f[4].intval(0)
	pe, ok2 := f[5].intval(0)
	if !ok1 || !ok2 {
		td.note, td.err = s.tr.T("tool_bad_number"), true
		return
	}
	spec := tools.TextSpec{Text: f[0].ed.Text(), Screen: f[1].idx == 1, Lower: lower, Braces: f[3].idx == 1,
		PadStart: ps, PadEnd: pe, Terminator: -1}
	switch f[6].idx {
	case 1:
		spec.Terminator = 0
	case 2:
		spec.Terminator = 0xFF
	case 3:
		spec.Bit7 = true
	}
	b, err := tools.Convert(spec)
	if err != nil {
		td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
		return
	}
	vals := make([]int, len(b))
	for i, c := range b {
		vals[i] = int(c)
	}
	td.text = tools.Emit(vals, s.emitOpts(td, f[7], f[8], false, false))
	td.out = strings.Split(strings.TrimRight(td.text, "\n"), "\n")
	td.note = s.tr.TF("txt_count", map[string]any{"N": len(b)})
}

func (s *state) computeCalc(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err = nil, "", "", false
	td.copies = [3]string{}
	bits := 8
	if f[1].idx == 1 {
		bits = 16
	}
	r, err := tools.Calc(f[0].value(), tools.CalcOpts{Bits: bits, NTSC: f[2].idx == 1})
	if err != nil {
		td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
		return
	}
	td.text = r.Hex()
	if f[3].idx == 1 {
		td.text = r.Dec() // what Insert writes: the base the user chose
	}
	td.copies = [3]string{r.Hex(), r.Dec(), r.Bin()}
	line := func(txt string) { td.out = append(td.out, txt) }
	td.out = append(td.out, "  hex   "+r.Hex(), "  dec   "+r.Dec(), "  "+s.tr.T("calc_signed")+"   "+r.SignedDec(), "  bin   "+r.Bin())
	if r.ASCII != 0 {
		td.out = append(td.out, "  char  '"+string(r.ASCII)+"'")
	}
	line(s.tr.TF("calc_vic", map[string]any{"Bank": r.Bank, "Base": strconv.Itoa(r.Bank * 0x4000), "Bits": r.BankBits, "Off": strconv.Itoa(r.Offset)}))
	if r.PointerOK {
		line(s.tr.TF("calc_sprite", map[string]any{"Ptr": r.SpritePointer}))
	}
	if bits == 8 {
		line(s.tr.TF("calc_d018", map[string]any{"Screen": strconv.Itoa(r.Screen), "Charset": strconv.Itoa(r.Charset)}))
	}
	if r.Wrapped {
		td.note = s.tr.TF("calc_wrapped", map[string]any{"Exact": r.Exact, "Bits": bits})
	} else if r.Fraction {
		td.note = s.tr.T("calc_fraction")
	}
}

// insertAtCaret puts text into the shown code document at the caret, on
// lines of its own, as one undo step.
func (s *state) insertAtCaret(txt string) bool {
	var od *openDoc
	var ed *view.Editor
	fallback := false
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		od, ed = t.od, t.ed
	} else if s.cur != nil && s.ed != nil {
		// A graphics tab is shown: the code goes to the file last edited.
		od, ed, fallback = s.cur, s.ed, true
	} else {
		s.status = s.tr.T("tool_no_editor")
		return false
	}
	buf := od.doc.Buf
	at := ed.CaretOffset()
	if at > 0 && buf.ByteAt(at-1) != '\n' {
		txt = "\n" + txt
	}
	if !strings.HasSuffix(txt, "\n") {
		txt += "\n"
	}
	if _, err := buf.Edit(at, at, []byte(txt), buffer.Other); err != nil {
		s.status = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)})
		return false
	}
	if hl := od.ed.HL; hl != nil {
		hl.Reset()
	}
	ed.SetCaret(at + len(txt))
	if fallback {
		s.show(od) // so the user sees where the text went
	}
	return true
}

func (s *state) toolInsert() {
	td := s.td
	if td == nil || td.text == "" {
		return
	}
	insert := s.insertAtCaret
	if td.insert != nil {
		insert = td.insert
	}
	if insert(td.text) {
		s.status = s.tr.T("tool_inserted")
		s.closeTool()
	}
}

func (s *state) toolCopy() { s.toolCopyText(func(td *toolDlg) string { return td.text }) }

// toolCopyText puts what pick gives on the clipboard and says so.
func (s *state) toolCopyText(pick func(*toolDlg) string) {
	td := s.td
	if td == nil {
		return
	}
	txt := pick(td)
	if txt == "" {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(txt))})
	s.status = s.tr.TF("tool_copied_text", map[string]any{"Text": txt})
}

// toolEnter is the Enter key of a tool dialog. The calculator only copies its
// result: a calculation must not change the source file by accident.
func (s *state) toolEnter() {
	if s.td != nil && s.td.kind == "calc" {
		s.toolCopy()
		return
	}
	s.toolInsert()
}

// maxTextPrefill is the longest selection the text tools take as their text.
const maxTextPrefill = 256

// prefillText starts the text tools with the selected text of the shown
// code (a string in quotes loses its quotes), which wins over what the last
// dialog had. Text with lower case letters picks the lower / upper case
// character set, the one such text is written in.
func (s *state) prefillText(td *toolDlg) {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	lo, hi := t.ed.Selection()
	if hi <= lo || hi-lo > maxTextPrefill {
		return
	}
	sel := strings.TrimSpace(string(t.od.doc.Buf.Slice(lo, hi, nil)))
	if len(sel) >= 2 && sel[0] == '"' && sel[len(sel)-1] == '"' {
		sel = sel[1 : len(sel)-1]
	}
	if sel == "" || strings.ContainsAny(sel, "\n\r") {
		return
	}
	td.fields[0].ed.SetText(sel)
	if sel != strings.ToUpper(sel) {
		for _, f := range td.fields {
			if f.ed == nil && len(f.opts) == 2 && f.key == s.tr.T("txt_set") {
				f.idx = 1
			}
		}
	}
}

// calcPrefill is the number the calculator starts with: the selection of the
// shown code, else the number touching the caret, else an example.
func (s *state) calcPrefill() string {
	const example = "$d018 + 1"
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return example
	}
	buf := t.od.doc.Buf
	lo, hi := t.ed.Selection()
	if hi > lo {
		if hi-lo > 64 {
			return example
		}
		sel := strings.TrimSpace(string(buf.Slice(lo, hi, nil)))
		if sel == "" || strings.ContainsAny(sel, "\n\r") {
			return example
		}
		return sel
	}
	at := t.ed.CaretOffset()
	from := max(at-32, 0)
	win := buf.Slice(from, at+32, nil)
	i := at - from
	isNum := func(c byte) bool {
		return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '$' || c == '%' || c == 'x' || c == 'X' || c == '_'
	}
	a, b := i, i
	for a > 0 && isNum(win[a-1]) {
		a--
	}
	for b < len(win) && isNum(win[b]) {
		b++
	}
	tok := string(win[a:b])
	// The token must start like a number, so a word like "bad" is not taken.
	if tok == "" || tok == "$" || tok == "%" || !(tok[0] == '$' || tok[0] == '%' || tok[0] >= '0' && tok[0] <= '9') {
		return example
	}
	return tok
}

func (s *state) layoutTool(gtx layout.Context) {
	td := s.td
	if td == nil {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &td.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room

	// The editors' events: any change recomputes the result.
	for _, f := range td.fields {
		if f.ed == nil {
			continue
		}
		for {
			ev, ok := f.ed.Update(gtx)
			if !ok {
				break
			}
			switch ev.(type) {
			case widget.ChangeEvent:
				td.dirty = true
			case widget.SubmitEvent:
				s.toolEnter()
				if s.td == nil {
					return
				}
			}
		}
	}
	defer td.ring.end(gtx)
	n := len(td.fields)
	if td.focus >= n {
		td.focus = 0
	}
	if td.req {
		td.req = false
		td.ring.cur, td.ring.moved = td.focus, true
	}
	if td.ring.cur < n {
		td.focus = td.ring.cur
	}
	cur := td.fields[td.focus]
	var tags []event.Tag
	fs := []event.Filter{}
	for _, f := range td.fields {
		var t event.Tag = &f.tag
		if f.ed != nil {
			t = f.ed
		}
		tags = append(tags, t)
		fs = append(fs,
			key.Filter{Focus: t, Name: key.NameEscape},
			key.Filter{Focus: t, Name: key.NameUpArrow},
			key.Filter{Focus: t, Name: key.NameDownArrow})
		if f.ed == nil {
			fs = append(fs, key.FocusFilter{Target: t})
			for _, k := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameSpace, key.NameReturn, key.NameEnter} {
				fs = append(fs, key.Filter{Focus: t, Name: k})
			}
		}
	}
	fs = append(fs, td.ring.filters(tags...)...)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if td.ring.handle(gtx, ke) {
			continue
		}
		onField := td.ring.cur < n
		switch ke.Name {
		case key.NameEscape:
			s.closeTool()
			return
		case key.NameUpArrow:
			if onField {
				td.ring.cur, td.ring.moved = (td.ring.cur+n-1)%n, true
			}
		case key.NameDownArrow:
			if onField {
				td.ring.cur, td.ring.moved = (td.ring.cur+1)%n, true
			}
		case key.NameLeftArrow:
			if onField && cur.ed == nil {
				cur.idx = (cur.idx + len(cur.opts) - 1) % len(cur.opts)
				td.dirty = true
			}
		case key.NameRightArrow, key.NameSpace:
			if onField && cur.ed == nil {
				cur.idx = (cur.idx + 1) % len(cur.opts)
				td.dirty = true
			}
		case key.NameReturn, key.NameEnter:
			if onField {
				s.toolEnter()
				if s.td == nil {
					return
				}
			}
		}
	}
	if td.dirty {
		td.dirty = false
		td.compute(td)
	}

	// The box.
	titleSp, bodySp, monoSp := unit.Sp(14), unit.Sp(13), unit.Sp(12)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH := gtx.Dp(26)
	boxW := min(gtx.Dp(720), win.X-2*gtx.Dp(16))
	innerW := boxW - 2*pad
	labelW := gtx.Dp(190)
	titleH, lineH, btnH := s.textH(gtx, titleSp), s.textH(gtx, monoSp), gtx.Dp(28)
	// A label that does not fit the label column wraps (at most 3 lines) and
	// its row grows, so the part that teaches the input is never cut.
	bodyH := s.textH(gtx, bodySp)
	rowHs := make([]int, len(td.fields))
	labels := make([][]string, len(td.fields))
	rowsH := 0
	for i, f := range td.fields {
		rowHs[i] = rowH
		if s.textW(gtx, f.key, bodySp) > labelW {
			labels[i] = s.wrapW(gtx, f.key, bodySp, labelW, 3)
			rowHs[i] = max(rowH, len(labels[i])*bodyH+gtx.Dp(6))
		}
		rowsH += rowHs[i] + gtx.Dp(2)
	}
	brows := 1
	type btn struct {
		label string
		tag   *hit
		act   func()
	}
	btns := []btn{
		{s.tr.T("tool_insert"), &td.bIns, s.toolInsert},
		{s.tr.T("tool_copy"), &td.bCopy, s.toolCopy},
		{s.tr.T("btn_close"), &td.bClose, s.closeTool},
	}
	if td.kind == "calc" {
		cp := func(i int) func() {
			return func() { s.toolCopyText(func(d *toolDlg) string { return d.copies[i] }) }
		}
		btns = []btn{
			{s.tr.T("tool_insert_plain"), &td.bIns, s.toolInsert},
			{s.tr.T("calc_copy_hex"), &td.bCopy, cp(0)},
			{s.tr.T("calc_copy_dec"), &td.bCopyDec, cp(1)},
			{s.tr.T("calc_copy_bin"), &td.bCopyBin, cp(2)},
			{s.tr.T("btn_close"), &td.bClose, s.closeTool},
		}
	}
	type placed struct{ r image.Rectangle }
	bp := make([]placed, len(btns))
	{
		bx, brow := 0, 0
		for i, b := range btns {
			w := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(16)
			if bx > 0 && bx+w > innerW {
				bx, brow = 0, brow+1
			}
			bp[i].r = image.Rect(bx, brow*(btnH+gap), bx+w, brow*(btnH+gap)+btnH)
			bx += w + gap
			brows = brow + 1
		}
	}
	fixed := 2*pad + titleH + gap + rowsH + gap + lineH + gap + gap + brows*btnH + (brows-1)*gap
	if len(td.swatch) > 0 {
		fixed += gtx.Dp(24) + gap
	}
	if td.kind == "scroller" {
		fixed += gtx.Dp(36) + gap
	}
	nOut := max(min((win.Y-fixed-gtx.Dp(24))/lineH, len(td.out)), 0)
	td.shown = nOut
	boxH := fixed + nOut*lineH
	y0 := max((win.Y-boxH)/4, 0)
	box := image.Rect((win.X-boxW)/2, y0, (win.X+boxW)/2, y0+boxH)
	_ = areaS(gtx, &td.box, box, pointer.Press, pointer.CursorDefault, s.dlgSem(td.title))
	kit.Card(gtx.Ops, gtx, box)
	s.toasts.dlg = s.toasts.dlg.Union(box)

	x0, y := box.Min.X+pad, box.Min.Y+pad
	// The title is the menu's command without its "…".
	title := strings.TrimSuffix(strings.TrimSuffix(td.title, "…"), "...")
	s.drawText(gtx, image.Pt(x0, y), title, titleSp, tok().Text, innerW)
	y += titleH + gap
	for i, f := range td.fields {
		rh := rowHs[i]
		r := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rh)
		for _, pe := range areaS(gtx, &f.row, r, pointer.Press, pointer.CursorPointer, sem{role: roleButton, label: s.tr.T(f.key), selected: i == td.focus}) {
			if pe.Kind == pointer.Press {
				td.focus, td.req = i, true
				if f.ed == nil {
					if pe.Buttons.Contain(pointer.ButtonSecondary) {
						f.idx = (f.idx + len(f.opts) - 1) % len(f.opts)
					} else {
						f.idx = (f.idx + 1) % len(f.opts)
					}
					td.dirty = true
				}
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		var ftag event.Tag = &f.tag
		if f.ed != nil {
			ftag = f.ed
		}
		td.ring.field(gtx, ftag)
		focused := td.ring.cur == i
		if focused {
			td.focus = i
		}
		if len(labels[i]) > 1 {
			ly := y + (rh-len(labels[i])*bodyH)/2
			for _, l := range labels[i] {
				s.drawText(gtx, image.Pt(x0, ly), l, bodySp, tok().TextSecondary, labelW)
				ly += bodyH
			}
		} else {
			s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, rh)), f.key, bodySp, tok().TextSecondary, labelW)
		}
		in := image.Rect(x0+labelW, y, box.Max.X-pad, y+rh)
		fill(gtx, in, tok().Base)
		if focused {
			outline(gtx, in, tok().Focus)
		}
		if f.ed != nil {
			func() {
				defer op.Offset(in.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops).Pop()
				g := gtx
				g.Constraints = layout.Exact(in.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(6))))
				f.ed.SemanticLabel = s.tr.T(f.key)
				m := material.Editor(s.th, f.ed, "")
				m.TextSize, m.Color = bodySp, tok().Text
				m.Layout(g)
			}()
		} else {
			cl := clip.Rect(in).Push(gtx.Ops)
			event.Op(gtx.Ops, &f.tag)
			cl.Pop()
			// A choice: its value, and chevrons at the right end (a
			// click takes the next value, a right click the one before).
			ic := min(gtx.Dp(14), rh)
			cy := y + (rh-ic)/2
			rx := in.Max.X - gtx.Dp(6) - 2*ic
			icons.Draw(gtx.Ops, icons.ChevronLeft, image.Rect(rx, cy, rx+ic, cy+ic), tok().TextSecondary)
			icons.Draw(gtx.Ops, icons.ChevronRight, image.Rect(rx+ic, cy, rx+2*ic, cy+ic), tok().TextSecondary)
			s.drawText(gtx, image.Pt(in.Min.X+gtx.Dp(6), y+s.vcenter(gtx, bodySp, rh)), f.opts[f.idx], bodySp, tok().Text, max(rx-in.Min.X-gtx.Dp(10), 0))
		}
		y += rh + gtx.Dp(2)
	}
	y += gap
	// The message.
	if td.note != "" {
		c := tok().TextSecondary
		if td.err {
			c = tok().Error
		}
		s.drawText(gtx, image.Pt(x0, y), td.note, bodySp, c, innerW)
	}
	y += lineH + gap
	if len(td.swatch) > 0 {
		pal := s.palette()
		w := max(min(innerW/len(td.swatch), gtx.Dp(14)), 1)
		for i, c := range td.swatch {
			if (i+1)*w > innerW {
				break
			}
			fill(gtx, image.Rect(x0+i*w, y, x0+(i+1)*w, y+gtx.Dp(24)), paletteColour(pal, c))
		}
		y += gtx.Dp(24) + gap
	}
	if td.kind == "scroller" {
		s.drawScroller(gtx, td, image.Rect(x0, y, x0+innerW, y+gtx.Dp(36)))
		y += gtx.Dp(36) + gap
	}
	for i := 0; i < nOut; i++ {
		s.monoText(gtx, image.Pt(x0, y), td.out[i], monoSp, tok().Text, innerW)
		y += lineH
	}
	// The buttons wrap into rows when the box is narrow (ux-principles 5.3).
	for i, b := range btns {
		r := bp[i].r.Add(image.Pt(x0, box.Max.Y-pad-brows*btnH-(brows-1)*gap))
		s.ringDialogBtn(gtx, &td.ring, b.tag, r, b.label, bodySp, b.tag == &td.bIns && td.kind != "calc" || b.tag == &td.bCopy && td.kind == "calc", b.act)
		if s.td == nil {
			return
		}
	}
}

func paletteColour(p *screen.Palette, c int) color.NRGBA { return p[c&15] }

// monoText draws one line in the monospace font.
func (s *state) monoText(gtx layout.Context, p image.Point, txt string, size unit.Sp, c color.NRGBA, maxW int) {
	if txt == "" {
		return
	}
	lb := material.Label(s.th, size, txt)
	lb.Color, lb.MaxLines, lb.Font = c, 1, view.MonoFont
	wmax := maxW
	if wmax <= 0 {
		wmax = 1 << 20
	}
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(wmax, 1<<16)}
	defer op.Offset(p).Push(gtx.Ops).Pop()
	if maxW > 0 {
		defer clip.Rect{Max: image.Pt(maxW, 1<<16)}.Push(gtx.Ops).Pop()
	}
	lb.Layout(g)
}
