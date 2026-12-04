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
	"pagezero/internal/machine"
	"pagezero/internal/preview"
	"pagezero/internal/problems"
	"pagezero/internal/syntax"
	"pagezero/internal/toolchain"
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
}

func (s *state) togglePreview() {
	p := &s.prev
	p.visible = !p.visible
	if !p.visible {
		if p.svc != nil {
			p.svc.SetVisible(false)
		}
		p.have = false
		s.focus = true
		return
	}
	if p.svc == nil {
		p.svc = preview.NewService(preview.Config{Providers: preview.Builtin(), Wake: s.wake})
		p.iter.SingleLine = true
		p.iter.Filter = "0123456789"
		p.iter.SetText("1")
		p.selA, p.selB, p.caretLine = -1, -1, -1
	}
	p.svc.SetVisible(true)
	p.seenDoc = nil // build now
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
			f, err := os.Open(abs)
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
	head := od.doc.Buf.Slice(0, min(od.doc.Buf.Len(), 32*1024), nil)
	dialect := pzbuild.ZPAsmDialect(toolchain.ZPAsm, string(head), strings.ToLower(filepath.Ext(entry)))
	return preview.Request{
		Entry:   entry,
		Files:   overlaySource{mem: mem, disk: disk},
		Machine: machine.Default(),
		Dialect: dialect,
	}
}

// previewSync runs once per frame while the panel is visible: it takes a
// finished build and asks for a new one when the text or the file changed.
func (s *state) previewSync() {
	p := &s.prev
	if !p.visible || p.svc == nil {
		return
	}
	if o, ok := p.svc.Take(); ok {
		p.out, p.have = o, true
		p.entry = o.Entry
		p.caretLine = -1 // reveal the caret line in the new listing
		p.top = min(p.top, max(p.rows()-previewRows, 0))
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
		p.seenDoc, p.seenVer = od, ver
		req := s.previewRequest(od, entry)
		if changedFile {
			p.have = false
			p.selA, p.selB = -1, -1
			p.svc.Refresh(req)
		} else {
			p.svc.Changed(req)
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
	if l := p.listing(); l != nil {
		return len(l.Rows)
	}
	return 0
}

// afterPreview carries out a click made while the panel was laid out.
func (s *state) afterPreview() {
	p := &s.prev
	if !p.pendClick {
		return
	}
	p.pendClick = false
	l := p.listing()
	if l == nil || p.clickRow < 0 || p.clickRow >= len(l.Rows) {
		return
	}
	r := l.Rows[p.clickRow]
	if p.clickAddr {
		// A breakpoint belongs to a source line, not to an address (see
		// ide.Breakpoint): the line of the row, which the next build maps to
		// this very address.
		if r.Line > 0 && r.File != "" && s.ws.Project != nil {
			s.ctl.ToggleBreakpoint(r.File, r.Line)
		} else {
			s.status = s.tr.T("status_bp_no_file")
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
			Kinds:   pointer.Press | pointer.Scroll,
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
		case pointer.Press:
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
	st := view.DefaultStyle
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, p.headerH)}.Op())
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
	msg, mc := s.previewStatus()
	text(pad+8*p.cw, 0, size.X-2*pad-8*p.cw, msg, mc, false)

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
			for _, t := range []struct {
				name string
				t    machine.Timing
			}{{"PAL", machine.C64.PAL}, {"NTSC", machine.C64.NTSC}} {
				b := preview.RasterBudget(sum, iters, t.t, preview.BadlinesDisplay)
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
		g := gtx
		g.Constraints = layout.Exact(image.Pt(fw, p.rowH))
		func() {
			defer op.Offset(image.Pt(x+lw, y2)).Push(gtx.Ops).Pop()
			ed := material.Editor(s.th, &p.iter, "1")
			ed.TextSize = shellTextSp
			ed.Font = view.MonoFont
			ed.Color = plain
			ed.Layout(g)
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
		switch {
		case p.selA >= 0 && i >= lo && i <= hi:
			paint.FillShape(gtx.Ops, st.Selection, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		case inCaret(i):
			c := st.Selection
			c.A /= 2
			paint.FillShape(gtx.Ops, c, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		}
		if r.Line > 0 && r.File != "" {
			if _, ok := s.ctl.Breakpoints.Get(r.File, r.Line); ok {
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
			text(col(pvCyc), y, 4*p.cw, cy, st.Kinds[syntax.Number], true)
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
	return layout.Dimensions{Size: size}
}

// previewStatus is the text after the title: what is going on, or the
// result of the last build.
func (s *state) previewStatus() (string, color.NRGBA) {
	p := &s.prev
	st := view.DefaultStyle
	dim, errc := st.GutterText, st.Kinds[syntax.Error]
	switch {
	case s.cur == nil || s.previewEntry(s.cur) == "":
		return s.tr.T("preview_none"), dim
	case !p.have:
		return s.tr.T("preview_building"), dim
	case errors.Is(p.out.Err, preview.ErrTooLarge):
		return s.tr.T("preview_too_big"), dim
	case errors.Is(p.out.Err, preview.ErrNoProvider):
		return s.tr.T("preview_unsupported"), dim
	case p.out.Err != nil:
		return s.tr.TF("preview_error", map[string]any{"Err": pvLine(p.out.Err.Error())}), errc
	}
	l := p.out.Listing
	if l.Errors > 0 {
		return s.tr.TF("preview_diags", map[string]any{"N": len(l.Diags), "First": pvLine(l.Diags[0])}), errc
	}
	if len(l.Rows) == 0 {
		return s.tr.T("preview_empty"), dim
	}
	m := s.tr.TF("preview_stats", map[string]any{"File": p.entry, "Rows": len(l.Rows), "Ms": p.out.Elapsed.Milliseconds()})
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
