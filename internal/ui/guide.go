package ui

import (
	"image"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/debugger"
	"pagezero/internal/guide"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lang/mcassist"
	"pagezero/internal/problems"
	"pagezero/internal/settings"
	"pagezero/internal/tools"
)

// The hint strip: one quiet row under the editor with the next step of the
// usual way (project, code, build, run, debug) or a hint after an event.
// Each hint has "Don't show again" and a close button; the setting
// [guide] enabled (Help > Show Hints) turns the whole thing off. Nothing
// here has a timer or takes the keyboard: the strip changes when poll sees
// an event, and the window repaints for that anyway.

type guideUI struct {
	eng       *guide.Engine
	on        bool // the [guide] enabled setting
	inited    bool
	lastKind  ide.Kind
	rtSeq     uint64
	lintFirst *problems.Problem // the findings of the performance lint seen by guidePoll
	never     hit
	closeBox  hit
	rowH      int

	// The shown hint's text and its lines, made again only when the hint,
	// the language or the width changes, so a frame does not shape the text.
	hintID    string
	hintTr    *i18n.Localizer
	hintText  string
	hintKey   wrapKey
	hintLines []string
}

// wrapKey is what the lines of a hint depend on besides its text.
type wrapKey struct {
	w, max int
	sp     unit.Sp
	ppsp   float32
}

// guideInit makes the engine on the first frame.
func (s *state) guideInit() *guide.Engine {
	g := &s.gd
	if !g.inited {
		g.inited = true
		g.eng = guide.New()
		g.eng.Enabled = g.on
		if s.sess != nil {
			g.eng.Restore(s.sess.GuideDone)
		}
	}
	return g.eng
}

// guidePoll feeds the engine with what the window knows. It runs every frame
// and costs a look at a few fields.
func (s *state) guidePoll(st ide.Status) {
	e := s.guideInit()
	g := &s.gd
	hasProject := s.wsLoaded && s.ws.Project != nil && s.ws.Err == nil && !s.ws.Implicit
	e.SetProject(hasProject)
	e.HasCode(hasProject && s.doc != nil && s.doc.Path != "" && s.doc.Buf.Len() > 20)
	if st.Kind != g.lastKind {
		g.lastKind = st.Kind
		switch st.Kind {
		case ide.KindBuilt:
			e.Stage(guide.StageBuilt)
			e.Clear(guide.BuildError)
		case ide.KindBuildFailed:
			e.Raise(guide.BuildError)
		case ide.KindRunning:
			e.Stage(guide.StageRan)
		}
	}
	if st.RuntimeSeq != g.rtSeq {
		g.rtSeq = st.RuntimeSeq
		for _, re := range st.Runtime {
			if re.Kind == debugger.BasicRunError || re.Machine != nil {
				e.Raise(guide.RuntimeError)
			}
		}
	}
	if s.dbgStatus.Active {
		e.Stage(guide.StageDebug)
	}
	for _, d := range s.as.docs {
		for i := range d.finds {
			if d.finds[i].Code == mcassist.CodeIRQAckVIC {
				e.Raise(guide.IRQNoAck)
			}
		}
	}
	// The performance lint (Tools > Check 6502 Performance) runs on request;
	// look at its findings only when they have changed.
	var first *problems.Problem // a new run makes a new slice
	if len(s.lint) > 0 {
		first = &s.lint[0]
	}
	if first != g.lintFirst {
		g.lintFirst = first
		if slowLint(s.lint) {
			e.Raise(guide.SlowLoop)
		}
	}
}

// slowLintCodes are the findings of the performance lint that say where
// cycles are lost: a branch or an indexed access over a page boundary, a
// slow addressing mode and a read-modify-write with an index. The others
// (tail call, inlining, unused label) are about size or tidiness.
var slowLintCodes = map[string]bool{
	tools.LintBranchPage: true,
	tools.LintIndexPage:  true,
	tools.LintSlowMode:   true,
	tools.LintRMWIndexed: true,
}

// slowLint reports a finding of the performance lint that costs cycles.
func slowLint(ps []problems.Problem) bool {
	for i := range ps {
		if slowLintCodes[ps[i].Key] {
			return true
		}
	}
	return false
}

// guideText is the text of a hint with the keys of the commands in it.
func (s *state) guideText(id string) string {
	key := func(c ide.Command) string {
		if sc := s.shortcut(c); sc != "" {
			return sc
		}
		return s.cmdTitle(c)
	}
	return s.tr.TF("guide_"+id, map[string]any{
		"NewProject": s.cmdTitle(ide.CmdFileNewProject),
		"Build":      key(ide.CmdBuild), "Run": key(ide.CmdRun), "Debug": key(ide.CmdDebug),
		"Problems": key(ide.CmdNextProblem), "Help": key(ide.CmdHelpSymbol),
		"Quick": key(ide.CmdQuickFix), "Tutorials": s.cmdTitle(ide.CmdHelpTutorials),
	})
}

// layoutHint draws the strip; it is only laid out while a hint is shown.
func (s *state) layoutHint(gtx layout.Context) layout.Dimensions {
	g := &s.gd
	id, ok := s.guideInit().Current()
	if !ok {
		return layout.Dimensions{}
	}
	h := gtx.Dp(24)
	w := gtx.Constraints.Max.X
	pad := gtx.Dp(10)
	closeW := gtx.Dp(26)
	neverLbl := s.tr.T("guide_never")
	neverW := s.textW(gtx, neverLbl, menuTextSp) + 2*pad
	// A text that does not fit on one line goes on a second (and a third)
	// line; the strip grows with it.
	lines := s.hintLines(gtx, id, w-closeW-neverW-2*pad)
	lineH := h
	h = lineH + (len(lines)-1)*gtx.Dp(18)
	size := image.Pt(w, h)
	fill(gtx, image.Rectangle{Max: size}, tok().Chrome)
	fill(gtx, image.Rect(0, 0, w, 1), tok().Border)

	cl := image.Rect(w-closeW, 0, w, h)
	nv := image.Rect(cl.Min.X-neverW, 0, cl.Min.X, h)
	for _, ev := range areaS(gtx, &g.closeBox, cl, pointer.Press, pointer.CursorPointer, btnSem(s.tr.T("btn_close"))) {
		if ev.Kind == pointer.Press && ev.Buttons == pointer.ButtonPrimary {
			s.guideInit().Skip(id)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for _, ev := range areaS(gtx, &g.never, nv, pointer.Press, pointer.CursorPointer, btnSem(neverLbl)) {
		if ev.Kind == pointer.Press && ev.Buttons == pointer.ButtonPrimary {
			s.guideInit().Never(id)
			s.sess.GuideDone = s.gd.eng.Done()
			s.touch()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	ty := s.vcenter(gtx, menuTextSp, h)
	if len(lines) > 1 {
		ty = s.vcenter(gtx, menuTextSp, lineH)
	}
	for i, l := range lines {
		s.drawText(gtx, image.Pt(pad, ty+i*gtx.Dp(18)), l, menuTextSp, tok().Text, nv.Min.X-2*pad)
	}
	s.drawText(gtx, image.Pt(nv.Min.X+pad, ty), neverLbl, menuTextSp, tok().TextSecondary, 0)
	s.drawText(gtx, image.Pt(cl.Min.X+gtx.Dp(8), ty), "x", menuTextSp, tok().TextSecondary, 0)
	return layout.Dimensions{Size: size}
}

// setGuide turns the hints on or off; save writes the choice to the
// settings file.
func (s *state) setGuide(on, save bool) {
	s.guideInit().Enabled = on
	if !save || s.cfg == nil {
		return
	}
	if err := settings.SetGuideEnabled(s.cfg.SettingsPath(), on); err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
	}
}

// resetGuide shows all the hints again, also those hidden for good.
func (s *state) resetGuide() {
	s.guideInit().Reset()
	s.sess.GuideDone = nil
	s.touch()
	s.status = s.tr.T("guide_reset")
}

// hintLines returns the lines of hint id at most w pixels wide, from the
// cache when nothing they depend on has changed (the keymap is fixed while
// the window is open).
func (s *state) hintLines(gtx layout.Context, id string, w int) []string {
	g := &s.gd
	if id != g.hintID || s.tr != g.hintTr {
		g.hintID, g.hintTr = id, s.tr
		g.hintText = s.guideText(id)
		g.hintLines = nil
	}
	k := wrapKey{w: w, max: 3, sp: menuTextSp, ppsp: gtx.Metric.PxPerSp}
	if g.hintLines == nil || k != g.hintKey {
		g.hintKey = k
		g.hintLines = s.wrapW(gtx, g.hintText, k.sp, k.w, k.max)
	}
	return g.hintLines
}

// wrapW breaks text into at most max lines of at most w pixels, at spaces; the
// last line keeps what does not fit (it is cut when drawn). It measures each
// word once and adds the widths; only a line whose sum is near the limit is
// measured as a whole, so the work and the memory are linear in the text.
func (s *state) wrapW(gtx layout.Context, text string, sp unit.Sp, w, max int) []string {
	var out []string
	spaceW := s.textW(gtx, "a b", sp) - s.textW(gtx, "ab", sp)
	// The current line is text[start:end], curW wide as far as known: the
	// sum of measured widths, each rounded up by at most a pixel and kerned
	// differently in the line, so off by up to a few pixels per part added
	// (n) since the line was last measured as a whole.
	start, end, curW, n := -1, 0, 0, 0
	for i := 0; i < len(text); {
		// The next word: text[i:j].
		for i < len(text) && isWrapSpace(text[i]) {
			i++
		}
		if i == len(text) {
			break
		}
		j := i
		for j < len(text) && !isWrapSpace(text[j]) {
			j++
		}
		wordW := s.textW(gtx, text[i:j], sp)
		if start < 0 {
			start, end, curW, n = i, j, wordW, 1
			i = j
			continue
		}
		est, slack := curW+spaceW+wordW, 2*(n+2)
		over := est > w+slack
		if !over && est >= w-slack {
			est = s.textW(gtx, oneSpaced(text[start:j]), sp)
			over, n = est > w, 0
		}
		if over && len(out) < max-1 {
			out = append(out, oneSpaced(text[start:end]))
			start, end, curW, n = i, j, wordW, 1
		} else {
			end, curW, n = j, est, n+2
		}
		i = j
	}
	if start >= 0 {
		out = append(out, oneSpaced(text[start:end]))
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

// isWrapSpace reports ASCII white space, where lines may break. A no-break
// space does not break.
func isWrapSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// oneSpaced returns words separated by white space as they are drawn: with
// one space between them. A text that is so already is returned as it is.
func oneSpaced(s string) string {
	for i := 0; i < len(s); i++ {
		if isWrapSpace(s[i]) && (s[i] != ' ' || i+1 < len(s) && isWrapSpace(s[i+1])) {
			var b strings.Builder
			b.Grow(len(s))
			for k, f := range strings.FieldsFunc(s, func(r rune) bool { return r < 0x80 && isWrapSpace(byte(r)) }) {
				if k > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(f)
			}
			return b.String()
		}
	}
	return s
}
