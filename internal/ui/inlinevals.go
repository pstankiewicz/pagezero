package ui

import (
	"fmt"
	"strings"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/langedit"
	"pagezero/internal/settings"
	"pagezero/internal/symidx"
)

// Inline values: while the program is stopped, the lines around the stop line
// show at their end the values of what they use: the registers (A, X, Y), the
// bytes at the addresses of their operands, the word of a pointer and the byte
// it points to, and the BASIC variables of a BASIC line. The lines and the
// addresses are chosen when the stop's snapshot is asked for (request), the
// values come with that one snapshot, and nothing is read while the program
// runs. A value that differs from the previous stop is drawn in the theme's
// "changed" colour.

const (
	// inlineRadius is how many lines on each side of the stop line get values.
	inlineRadius = 20
	// inlineSegMax is how many values one line shows, inlineTextMax the runes
	// of one value.
	inlineSegMax  = 5
	inlineTextMax = 28
	// inlineKeep bounds the values remembered for the comparison.
	inlineKeep = 512
)

// inlineLine is what one line of the window uses.
type inlineLine struct {
	line int // 0-based
	use  ide.InlineUse
	vars []string // BASIC variables
}

// inlineState is the inline values of the last stops.
type inlineState struct {
	plan   []inlineLine // the lines of the last request
	planOD *openDoc
	segs   map[int][]view.InlineSeg // by 0-based line, for the stop shown
	segsOD *openDoc
	// last holds the text of every value shown so far, base the same as it was
	// before the current stop: a value is "changed" when base has another text.
	last, base map[string]string
	seq        uint64 // the stop base was taken for
	have       bool
}

// setInlineValues turns the values on or off; save writes the choice to the
// settings file.
func (s *state) setInlineValues(on, save bool) {
	s.inlineVals = on
	if on {
		s.status = s.tr.T("status_inline_values_on")
	} else {
		s.status = s.tr.T("status_inline_values_off")
		s.inlineHide()
	}
	if on && s.dbg != nil && s.dbgStatus.Stopped() {
		s.refreshDebug() // the values of the stop that is shown now
	}
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(nil, func() error { return settings.SetDebugInlineValues(path, on) },
		func() { s.setInlineValues(!on, false) }, nil)
}

// inlineKind says which sort of source a document is for the values.
type inlineKind uint8

const (
	inlineNone inlineKind = iota
	inlineAsm
	inlineBasic
)

func (s *state) inlineKindOf(od *openDoc) inlineKind {
	if od == nil {
		return inlineNone
	}
	switch symidx.LangOf(od.doc.Path) {
	case symidx.LangAsm:
		return inlineAsm
	case symidx.LangBasic:
		return inlineBasic
	}
	switch od.doc.Lang.ID {
	case "asm":
		return inlineAsm
	case "basic":
		return inlineBasic
	}
	return inlineNone
}

// inlinePlan chooses the lines around the stop line and the addresses they
// use, and adds the addresses to the request of the stop's snapshot.
func (s *state) inlinePlan(r *ide.Request) {
	s.inl.plan, s.inl.planOD = nil, nil
	od := s.execDoc
	st := s.dbgStatus.Stop
	if !s.inlineVals || od == nil || st == nil || st.HasDrive || !s.dbgStatus.Stopped() {
		return
	}
	kind := s.inlineKindOf(od)
	if kind == inlineNone {
		return
	}
	buf := od.doc.Buf
	exec := od.ed.Exec - 1
	if exec < 0 || exec >= buf.Lines() {
		return
	}
	env := ide.InlayEnv{Symbol: s.symbolValue}
	lister, _ := s.langProvider(od).(langedit.VarLister)
	seen := map[ide.InlineSpan]bool{}
	for ln := max(exec-inlineRadius, 0); ln <= min(exec+inlineRadius, buf.Lines()-1); ln++ {
		il := inlineLine{line: ln}
		switch kind {
		case inlineAsm:
			row := buf.Line(ln, nil)
			if len(row) > 400 {
				continue
			}
			il.use = ide.InlineUseOf(strings.TrimRight(string(row), "\r"), env)
			for _, ref := range il.use.Refs {
				if !seen[ref.InlineSpan] && len(r.Inline) < ide.MaxInlineSpans {
					seen[ref.InlineSpan] = true
					r.Inline = append(r.Inline, ref.InlineSpan)
				}
			}
		case inlineBasic:
			if lister != nil {
				il.vars = lister.LineVars(buf, ln)
			}
			if len(il.vars) > 0 {
				r.Want |= ide.WantVars
			}
		}
		if il.use.Empty() && len(il.vars) == 0 {
			continue
		}
		s.inl.plan = append(s.inl.plan, il)
	}
	s.inl.planOD = od
}

// fillInline turns the snapshot of a stop into the values drawn after the
// lines of the plan.
func (s *state) fillInline(snap *ide.Snapshot) {
	if !s.inlineVals || s.inl.planOD == nil || s.inl.planOD != s.execDoc || snap.DriveUnit != 0 {
		s.inlineHide()
		return
	}
	in := &s.inl
	if snap.Stop != nil && (!in.have || snap.Stop.Seq != in.seq) {
		in.base, in.seq, in.have = in.last, snap.Stop.Seq, true
		in.last = nil
	}
	if in.last == nil || len(in.last) > inlineKeep {
		in.last = map[string]string{}
	}
	byKey := map[ide.InlineSpan]ide.InlineVal{}
	for _, v := range snap.Inline {
		byKey[v.InlineSpan] = v
	}
	vars := map[string]string{}
	if snap.Vars != nil {
		for i := range snap.Vars.Vars {
			v := &snap.Vars.Vars[i]
			if !v.IsArray() {
				vars[v.Name] = v.Text(false)
			}
		}
	}
	segs := map[int][]view.InlineSeg{}
	add := func(line int, key, text string) {
		if len(segs[line]) >= inlineSegMax {
			return
		}
		if r := []rune(text); len(r) > inlineTextMax {
			text = string(r[:inlineTextMax-1]) + "…"
		}
		old, had := in.base[key]
		in.last[key] = text
		segs[line] = append(segs[line], view.InlineSeg{Text: text, Changed: had && old != text})
	}
	r := snap.Regs
	for _, il := range in.plan {
		// The stop line shows all the registers in its note: they are not
		// repeated as values.
		stopLine := snap.Stop != nil && s.execDoc != nil && il.line == s.execDoc.ed.Exec-1 && s.execDoc.ed.ExecNote != ""
		for _, reg := range []struct {
			bit  ide.RegSet
			name string
			v    byte
		}{{ide.RegA, "A", r.A}, {ide.RegX, "X", r.X}, {ide.RegY, "Y", r.Y}} {
			if il.use.Regs&reg.bit != 0 && !stopLine {
				add(il.line, "r"+reg.name, fmt.Sprintf("%s=$%02X", reg.name, reg.v))
			}
		}
		for _, ref := range il.use.Refs {
			add(il.line, fmt.Sprintf("m%d:%04X", ref.Kind, ref.Addr), inlineRefText(ref, byKey[ref.InlineSpan]))
		}
		for _, name := range il.vars {
			if text, ok := vars[name]; ok {
				add(il.line, "v"+name, name+"="+text)
			}
		}
	}
	in.segs, in.segsOD = segs, in.planOD
	s.inlineAttach(in.segsOD)
}

// inlineRefText is the text of one address a line uses:
//
//	border=$0E        a byte
//	tab,X=$55         the byte at the address plus an index register
//	(ptr)=$2000→$77   a pointer and the byte it points to (with Y added)
//	(vec)=$EA31       the word of JMP (vec)
//
// A value that could not be read is "?".
func inlineRefText(ref ide.InlineRef, v ide.InlineVal) string {
	name := ref.Name
	if name == "" {
		name = fmt.Sprintf("$%04X", ref.Addr)
		if ref.ZP && ref.Addr < 0x100 {
			name = fmt.Sprintf("$%02X", ref.Addr)
		}
	}
	b := "?"
	if v.HasVal {
		b = fmt.Sprintf("$%02X", v.Val)
	}
	switch ref.Kind {
	case ide.InlineIndexX:
		return name + ",X=" + b
	case ide.InlineIndexY:
		return name + ",Y=" + b
	case ide.InlinePtrX, ide.InlinePtrY, ide.InlinePtrZ:
		if !v.HasPtr {
			return "(" + name + ")=?"
		}
		return fmt.Sprintf("(%s)=$%04X→%s", name, v.Ptr, b)
	case ide.InlineWord:
		if !v.HasPtr {
			return "(" + name + ")=?"
		}
		return fmt.Sprintf("(%s)=$%04X", name, v.Ptr)
	}
	return name + "=" + b
}

// inlineAttach gives the views of a document the function that draws the
// values of the stop.
func (s *state) inlineAttach(od *openDoc) {
	if od == nil {
		return
	}
	f := func(line int) []view.InlineSeg {
		if s.inl.segsOD != od {
			return nil
		}
		return s.inl.segs[line]
	}
	od.ed.InlineVals = f
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od {
				t.ed.InlineVals = f
			}
		}
	}
}

// inlineHide removes the values from the views (the program runs again, the
// setting is off, the stop line is gone); what was shown stays remembered for
// the comparison with the next stop.
func (s *state) inlineHide() {
	od := s.inl.segsOD
	s.inl.segs, s.inl.segsOD = nil, nil
	if od == nil {
		return
	}
	od.ed.InlineVals = nil
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od {
				t.ed.InlineVals = nil
			}
		}
	}
}

// inlineEnd forgets everything when the debug session ends.
func (s *state) inlineEnd() {
	s.inlineHide()
	s.inl = inlineState{}
}
