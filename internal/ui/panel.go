package ui

import (
	"image"
	"image/color"
	"io"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/syntax"
	"pagezero/internal/toolchain"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// panelRows is how many problems the panel shows at once.
const panelRows = 8

// panelText holds the translated words of the panel for one frame. It is
// built only while the panel is visible.
type panelText struct {
	Title, Counts, Empty, More string
	CountsShort                string // the counts in a form for a narrow panel
	TestsOnly                  string // the toggle that lists only the test results
	EmptyTests                 string // the list is empty with the tests-only filter on
	Panel                      string // the accessible role word, "panel"
	Error, Warning, Info       string
	// Message returns the text of a problem: translated when PageZero
	// reported it itself (Key set), else the tool's own text.
	Message func(problems.Problem) string
	// Tool returns the tag of a problem (the tool, or the assistant's group).
	Tool func(problems.Problem) string
	// Display returns the problem as shown: its column in characters, not bytes.
	Display func(problems.Problem) problems.Problem
}

func (tx panelText) display(d problems.Problem) problems.Problem {
	if tx.Display == nil {
		return d
	}
	return tx.Display(d)
}

// problemMessage translates the problems PageZero reports about missing
// tools. Each ID is written out so the locale check can see it is used.
func (s *state) problemMessage(d problems.Problem) string {
	if txt, ok := s.snippetMessage(d); ok {
		return txt
	}
	if txt, ok := s.macroMessage(d); ok {
		return txt
	}
	if txt, ok := s.varsMessage(d); ok {
		return txt
	}
	if txt, ok := s.asmTestMessage(d); ok {
		return txt
	}
	if txt, ok := s.gameTestMessage(d); ok {
		return txt
	}
	if txt, ok := s.diagMessage(d.Key, d.ArgList()); ok {
		if d.Where != "" {
			return s.tr.TF("diag_in_file", map[string]any{"File": d.Where, "Text": txt})
		}
		return txt
	}
	if txt, ok := s.keyedMessage(d.Key, d.Arg); ok {
		return txt
	}
	return d.Message
}

// keyedMessage translates a problem key PageZero reports itself; ok is false
// for a key it does not know.
func (s *state) keyedMessage(key, arg string) (string, bool) {
	args := map[string]any{"Value": arg}
	switch key {
	case "prog8_no_java":
		return s.tr.T("prog8_no_java"), true
	case "prog8_bad_java":
		return s.tr.TF("prog8_bad_java", args), true
	case "prog8_no_prog8c":
		return s.tr.T("prog8_no_prog8c"), true
	case "trse_no_program":
		return s.tr.T("trse_no_program"), true
	case "prog8_no_64tass":
		return s.tr.T("prog8_no_64tass"), true
	case "prog8_bad_jar":
		return s.tr.TF("prog8_bad_jar", args), true
	case "mospeed_no_jar":
		return s.tr.T("mospeed_no_jar"), true
	case "mospeed_bad_jar":
		return s.tr.TF("mospeed_bad_jar", args), true
	case "mospeed_no_java":
		return s.tr.T("mospeed_no_java"), true
	case "mospeed_bad_java":
		return s.tr.TF("mospeed_bad_java", args), true
	}
	if txt, ok := s.crtMessage(key, arg); ok {
		return txt, true
	}
	if txt, ok := s.portMessage(key, arg); ok {
		return txt, true
	}
	return s.prjMessage(key, arg)
}

// problemsPanel is the bottom panel that lists the problems. It draws and
// handles input only while visible; when hidden it does nothing at all.
type problemsPanel struct {
	visible bool
	// auto says a failed build opened the panel and nobody touched it since:
	// a clean build closes it again.
	auto     bool
	focusReq bool // take the keyboard focus at the next frame
	closeReq bool // Escape was pressed
	fixReq   bool // the quick fix key was pressed in the panel (B32-B1)
	copyReq  bool // Ctrl/Cmd+C was pressed in the panel (B33-R1)
	menuReq  bool // a right click asks for the context menu at menuAt
	menuAt   image.Point
	org      image.Point // window position of the panel, set by the shell
	clicks   rowClicks   // tells a double click on a row
	// activated is the row the user double clicked or pressed Enter on, or -1.
	activated int

	top int // first visible row
	// counts is the count text the header drew last (a test reads it).
	counts string
	// filterX is where the "Tests only" toggle starts in the header.
	filterX int
	// hoverToggle says the pointer is on the toggle since hoverSince; the
	// tooltip with the command name and its key shows after tipDelay.
	hoverToggle bool
	// closeX is where the close button starts in the header; hoverClose
	// says the pointer is on it.
	closeX int
	// closeHit is the close button, a kit button drawn by panelCloseBtn.
	closeHit hit
	// hoverRow is the row under the pointer plus one, or 0.
	hoverRow   int
	hoverSince time.Time
	rowH       int
	headerH    int
}

func (p *problemsPanel) init() { p.activated = -1 }

// reset is called when the list was replaced.
func (p *problemsPanel) reset() {
	p.top = 0
	p.activated = -1
	p.clicks.reset()
}

// reveal scrolls so that row i is visible.
func (p *problemsPanel) reveal(i int) {
	if i < 0 {
		return
	}
	if i < p.top {
		p.top = i
	}
	if i >= p.top+panelRows {
		p.top = i - panelRows + 1
	}
}

// toggleTip draws the tooltip of the Tests only toggle: the command name and
// its key, when the pointer has rested on it. It is called inside the panel's
// own coordinates, right after layout.
func (s *state) toggleTip(gtx layout.Context, size image.Point) {
	p := &s.panel
	if !p.hoverToggle {
		return
	}
	if wait := tipDelay - gtx.Now.Sub(p.hoverSince); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		return
	}
	s.tooltip(gtx, image.Rect(p.filterX, 0, p.closeX, p.headerH), s.cmdTitle(ide.CmdProblemsTestsOnly), testsOnlyKeys(s.shortcut(ide.CmdProblemsTestsOnly)), true)
}

// panelCloseBtn draws the close button at the right of the header, in the panel's
// own coordinates, right after layout. It is a kit button like the other
// panels' X, so the probe and screen readers see it.
func (s *state) panelCloseBtn(gtx layout.Context, size image.Point) {
	p := &s.panel
	r := image.Rect(p.closeX, 0, size.X, p.headerH).Inset(gtx.Dp(2))
	if s.btn(gtx, s.btnFor(&p.closeHit), r, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close"), cmd: ide.CmdToggleProblems, tipAbove: true}) {
		p.closeReq = true
	}
}

func (s *state) panelText() panelText {
	empty := s.tr.T("problems_empty")
	if k := s.shortcut(ide.CmdBuild); k != "" {
		empty = s.tr.TF("problems_empty_build", map[string]any{"Key": k})
	}
	return panelText{
		Title:       s.tr.T("problems_title"),
		Panel:       s.tr.T("a11y_panel"),
		Counts:      s.problemCounts(false),
		CountsShort: s.problemCounts(true),
		Empty:       empty,
		TestsOnly:   s.tr.T("problems_tests_only"),
		EmptyTests:  s.tr.T("problems_empty_tests"),
		More:        s.tr.TF("problems_more", map[string]any{"N": s.probs.Dropped}),
		Error:       s.tr.T("severity_error"),
		Warning:     s.tr.T("severity_warning"),
		Info:        s.tr.T("severity_info"),
		Message:     s.problemMessage,
		Tool:        s.problemTool,
		Display:     s.displayProblem,
	}
}

func (p *problemsPanel) filters() []event.Filter {
	return []event.Filter{
		key.FocusFilter{Target: p},
		pointer.Filter{
			Target:  p,
			Kinds:   pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		},
		key.Filter{Focus: p, Name: key.NameUpArrow},
		key.Filter{Focus: p, Name: key.NameDownArrow},
		key.Filter{Focus: p, Name: key.NamePageUp},
		key.Filter{Focus: p, Name: key.NamePageDown},
		key.Filter{Focus: p, Name: key.NameHome},
		key.Filter{Focus: p, Name: key.NameEnd},
		key.Filter{Focus: p, Name: key.NameReturn},
		key.Filter{Focus: p, Name: key.NameEnter},
		key.Filter{Focus: p, Name: key.NameEscape},
		key.Filter{Focus: p, Name: ".", Required: key.ModShortcut},
		key.Filter{Focus: p, Name: "C", Required: key.ModShortcut},
		key.Filter{Focus: p, Name: "T"},
	}
}

// update handles the input of one frame.
func (p *problemsPanel) update(gtx layout.Context, l *problems.List) {
	for {
		ev, ok := gtx.Event(p.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				l.Move(-1)
			case key.NameDownArrow:
				l.Move(1)
			case key.NamePageUp:
				l.Move(-panelRows)
			case key.NamePageDown:
				l.Move(panelRows)
			case key.NameHome:
				l.Select(0)
			case key.NameEnd:
				l.Select(l.Len() - 1)
			case key.NameReturn, key.NameEnter:
				if i := l.Selected(); i >= 0 {
					p.activated = i
				}
			case key.NameEscape:
				p.closeReq = true
			case ".":
				p.fixReq = true
			case "C":
				p.copyReq = true
			case "T":
				toggleTestsOnly(l)
				p.reset()
			}
			p.reveal(l.Selected())
		case pointer.Event:
			switch ev.Kind {
			case pointer.Move, pointer.Enter:
				inHead := ev.Position.Y < float32(p.headerH)
				on := inHead && ev.Position.X >= float32(p.filterX) && ev.Position.X < float32(p.closeX)
				if on && !p.hoverToggle {
					p.hoverSince = gtx.Now
				}
				p.hoverToggle = on
				p.hoverRow = 0
				if p.rowH > 0 && ev.Position.Y >= float32(p.headerH) {
					if row := (ev.Position.Round().Y-p.headerH)/p.rowH + p.top; row >= 0 && row < l.Len() {
						p.hoverRow = row + 1
					}
				}
			case pointer.Leave, pointer.Cancel:
				p.hoverToggle = false
				p.hoverRow = 0
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: p})
				if p.rowH == 0 || ev.Buttons != pointer.ButtonPrimary && ev.Buttons != pointer.ButtonSecondary {
					continue
				}
				if ev.Position.Y < float32(p.headerH) {
					if ev.Buttons == pointer.ButtonPrimary && ev.Position.X >= float32(p.filterX) && ev.Position.X < float32(p.closeX) {
						toggleTestsOnly(l)
						p.reset()
					}
					continue
				}
				row := (ev.Position.Round().Y-p.headerH)/p.rowH + p.top
				if row < 0 || row >= l.Len() {
					continue
				}
				// A click selects the row; a double click acts on it, as
				// Enter does. A right click selects it and asks for a menu.
				l.Select(row)
				if ev.Buttons == pointer.ButtonSecondary {
					p.menuReq, p.menuAt = true, ev.Position.Round()
					p.clicks.reset()
				} else if p.clicks.click(row, gtx.Now) {
					p.activated = row
				}
			case pointer.Scroll:
				switch {
				case ev.Scroll.Y > 0:
					p.top += 3
				case ev.Scroll.Y < 0:
					p.top -= 3
				}
			}
		}
	}
}

// layout draws the panel.
func (p *problemsPanel) layout(gtx layout.Context, th *material.Theme, tx panelText, l *problems.List) layout.Dimensions {
	p.rowH = gtx.Dp(20)
	p.headerH = p.rowH + gtx.Dp(2)
	size := image.Pt(gtx.Constraints.Max.X, p.headerH+panelRows*p.rowH)
	toggleW := gtx.Dp(130)
	closeW := p.headerH
	p.closeX = size.X - closeW
	p.filterX = p.closeX - toggleW
	p.update(gtx, l)
	p.top = min(max(p.top, 0), max(l.Len()-panelRows, 0))

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := tok().Editor
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, p.headerH)}.Op())
	panelSem(tx.Title, tx.Panel).add(gtx.Ops)
	event.Op(gtx.Ops, p)

	label := func(x, y, w, h int, txt string, c color.NRGBA) {
		if textSpy != nil {
			textSpy(txt)
		}
		lb := material.Label(th, unit.Sp(12), txt)
		lb.Color, lb.MaxLines, lb.Truncator = c, 1, "…"
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(max(w, 1), h)}
		// The text is centred in its band, like the check box and the X.
		m := op.Record(gtx.Ops)
		d := lb.Layout(cgtx)
		call := m.Stop()
		defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y+(h-d.Size.Y)/2)))).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
	}
	pad := gtx.Dp(8)
	// The counts start right after the title, so a narrow panel keeps room
	// for the test badge; when the long form does not fit, the short one is
	// used, and what still does not fit ends with an ellipsis.
	titleW := textWidth(gtx, th, unit.Sp(12), tx.Title)
	countsX := pad + titleW + 2*pad
	label(pad, 0, titleW+pad, p.headerH, tx.Title, st.Kinds[syntax.Plain])
	counts, short := tx.Counts, tx.CountsShort
	if l.Dropped > 0 {
		counts += "   " + tx.More
		short += "   " + tx.More
	}
	countsW := max(p.filterX-countsX-pad, 1)
	if textWidth(gtx, th, unit.Sp(12), counts) > countsW && short != "" {
		counts = short
	}
	p.counts = counts
	label(countsX, 0, countsW, p.headerH, counts, st.GutterText)
	// A real check box for the Tests only filter, then the close button.
	box := gtx.Dp(14)
	by := (p.headerH - box) / 2
	kit.PaintCheck(gtx.Ops, gtx, image.Rect(p.filterX, by, p.filterX+box, by+box), kit.CheckLook{Checked: l.Filtered(), Hover: p.hoverToggle})
	label(p.filterX+box+gtx.Dp(6), 0, toggleW-box-gtx.Dp(6)-pad, p.headerH, tx.TestsOnly, st.GutterText)

	if l.Len() == 0 {
		empty := tx.Empty
		if l.Filtered() {
			empty = tx.EmptyTests
		}
		label(pad, p.headerH, size.X-2*pad, p.rowH, empty, st.GutterText)
		return layout.Dimensions{Size: size}
	}
	// The severity column fits the widest translated label (icon, gap, text,
	// gap), never less than 90dp: "ostrzeżenie" must not touch the message.
	sevW := gtx.Dp(90)
	for _, s := range []string{tx.Error, tx.Warning, tx.Info} {
		sevW = max(sevW, gtx.Dp(13)+gtx.Dp(4)+textWidth(gtx, th, unit.Sp(12), s)+2*pad)
	}
	for i := 0; i < panelRows && p.top+i < l.Len(); i++ {
		idx := p.top + i
		d := l.At(idx)
		y := p.headerH + i*p.rowH
		if idx == l.Selected() {
			paint.FillShape(gtx.Ops, st.Selection, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		} else if idx+1 == p.hoverRow {
			paint.FillShape(gtx.Ops, tok().Hover, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		}
		sev, c, icon := tx.Info, st.Kinds[syntax.Keyword], icons.Info
		switch d.Severity {
		case toolchain.Error:
			sev, c, icon = tx.Error, st.Kinds[syntax.Error], icons.CircleX
		case toolchain.Warning:
			sev, c, icon = tx.Warning, st.Kinds[syntax.Label], icons.TriangleAlert
		}
		if idx == l.Selected() {
			c = tok().OnSelection(c)
		}
		is := gtx.Dp(13)
		icons.Draw(gtx.Ops, icon, image.Rect(pad, y+(p.rowH-is)/2, pad+is, y+(p.rowH-is)/2+is), c)
		label(pad+is+gtx.Dp(4), y, sevW-pad-is-gtx.Dp(4), p.rowH, sev, c)
		mc := st.Kinds[syntax.Plain]
		if idx == l.Selected() {
			mc = tok().OnSelection(mc)
		}
		label(sevW, y, size.X-sevW-pad, p.rowH, rowText(tx.display(d), tx.Message, tx.Tool), mc)
	}
	return layout.Dimensions{Size: size}
}

// rowText is "file:line:col  message  [tool]".
func rowText(d problems.Problem, message, toolOf func(problems.Problem) string) string {
	msg := d.Message
	if message != nil {
		msg = message(d)
	}
	loc := d.File
	if d.Line > 0 {
		loc += ":" + strconv.Itoa(d.Line)
		if d.Col > 0 {
			loc += ":" + strconv.Itoa(d.Col)
		}
	}
	if loc != "" {
		loc += "  "
	}
	tool := d.Tool
	if toolOf != nil {
		tool = toolOf(d)
	}
	if tool != "" {
		tool = "  [" + tool + "]"
	}
	return loc + msg + tool
}

// isTestProblem says a problem is the result of a 6502 test or a game test.
func isTestProblem(d problems.Problem) bool { return d.Tool == "6502 test" || d.Tool == "game test" }

// testsOnlyKeys is the key text of the Tests only tooltip: the command's
// shortcut, when it has one, and T, the key inside the panel.
func testsOnlyKeys(shortcut string) string {
	if shortcut == "" {
		return "T"
	}
	return shortcut + ", T"
}

// toggleTestsOnly switches the list between all problems and test results.
func toggleTestsOnly(l *problems.List) {
	if l.Filtered() {
		l.SetFilter(nil)
	} else {
		l.SetFilter(isTestProblem)
	}
}

// toggleTestsOnly is the command "Problems: Tests Only": it opens the panel
// and flips the filter.
func (s *state) toggleTestsOnly() {
	s.panel.visible, s.panel.auto = true, false
	toggleTestsOnly(s.probs)
	s.panel.reset()
}

// problemCounts is the count line of the Problems header; with test results
// in the list it also tells how many passed and failed, so the "Tests only"
// filter is not needed to see the outcome.
func (s *state) problemCounts(short bool) string {
	c := map[string]any{"Errors": s.probs.Errors, "Warnings": s.probs.Warnings}
	out := s.tr.TF("problems_counts", c)
	if short {
		out = s.tr.TF("problems_counts_short", c)
	}
	pass, fail := 0, 0
	s.probs.Each(func(p problems.Problem) {
		if !isTestProblem(p) {
			return
		}
		if p.Severity == toolchain.Info {
			pass++
		} else {
			fail++
		}
	})
	// Info rows that are not passed tests count too, so the header adds up
	// to the rows of the list.
	if info := s.probs.Infos - pass; info > 0 {
		if short {
			out += "  " + s.tr.TF("problems_info_short", map[string]any{"Infos": info})
		} else {
			out += "   " + s.tr.TF("problems_info", map[string]any{"Infos": info})
		}
	}
	if pass+fail > 0 {
		n := map[string]any{"Pass": pass, "Fail": fail, "Total": pass + fail}
		if short {
			out += "   " + s.tr.TF("problems_tests_badge_short", n)
		} else {
			out += "   " + s.tr.TF("problems_tests_badge", n)
		}
	}
	return out
}

// textWidth is the width in pixels of one line of text at the size sp.
func textWidth(gtx layout.Context, th *material.Theme, sp unit.Sp, txt string) int {
	lb := material.Label(th, sp, txt)
	lb.MaxLines = 1
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := lb.Layout(g)
	m.Stop()
	return d.Size.X
}

// panelCopy puts the selected problem on the clipboard: its message, or with
// all the whole list, one row per line (B33-R1).
func (s *state) panelCopy(all bool) {
	if s.gtx.Ops == nil {
		return
	}
	var text string
	n := 0
	if all {
		var b strings.Builder
		for i := 0; i < s.probs.Len(); i++ {
			b.WriteString(rowText(s.displayProblem(s.probs.At(i)), s.problemMessage, s.problemTool))
			b.WriteByte('\n')
			n++
		}
		text = b.String()
	} else if p, ok := s.probs.Current(); ok {
		text, n = s.problemMessage(p), 1
	}
	if n == 0 {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
	if all {
		s.status = s.tr.T("problems_all_copied")
	} else {
		s.status = s.tr.T("problems_msg_copied")
	}
}

// panelFixAvailable tells whether Quick Fix has something to offer for p: a
// portability fix, or a finding of the BASIC or MC checks on a line.
func (s *state) panelFixAvailable(p problems.Problem) bool {
	if it, ok := s.issueOf(p); ok && it.Fix != nil {
		return true
	}
	return p.Line > 0 && (strings.HasPrefix(p.Key, "bas_") || isMCKey(p.Key))
}

// panelMenu is the context menu of a row of the Problems panel (B33-R1): the
// row is already selected.
func (s *state) panelMenu(at image.Point) {
	p, ok := s.probs.Current()
	if !ok {
		return
	}
	items := []menuItem{{label: s.tr.T("problems_goto"), act: func() { s.jump(p) }}}
	if s.panelFixAvailable(p) {
		items = append(items, menuItem{label: s.tr.T("problems_quick_fix"), act: func() { s.panelQuickFix() }})
	}
	items = append(items, menuItem{sep: true},
		menuItem{label: s.tr.T("problems_copy_message"), act: func() { s.panelCopy(false) }},
		menuItem{label: s.tr.T("problems_copy_all"), act: func() { s.panelCopy(true) }})
	s.openContext(items, at)
}
