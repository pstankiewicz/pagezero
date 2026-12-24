package ui

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"pagezero/internal/addrref"
	"pagezero/internal/cheaders"
	"pagezero/internal/editor/view"
	"pagezero/internal/encyclopedia"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
	"pagezero/internal/langedit"
	"pagezero/internal/m6502"
	"pagezero/internal/memdoc"
)

// The documentation of every memory cell, on F1, on hover and in the context
// menu of the editor. addrref finds the address a place in the text refers
// to, memdoc has the documentation of the address; this file asks the
// window for the symbols of the project and turns the answers into text and
// menu items.

// memLang is the language ID addrref knows for a document, or "".
func memLang(od *openDoc) string {
	if od == nil {
		return ""
	}
	switch {
	case ide.IsCFile(od.doc.Path):
		return addrref.LangC
	}
	switch od.doc.Lang.ID {
	case "asm":
		return addrref.LangAsm
	case "basic":
		return addrref.LangBasic
	case "sbasic":
		return addrref.LangSBasic
	case "prog8":
		return addrref.LangProg8
	}
	return ""
}

// memSet is the documentation of the project's machine.
func (s *state) memSet() *memdoc.Set {
	if d := s.ctl.Debug(); d != nil && d.TargetUnit() != 0 {
		// The debugger shows a drive: addresses are the 1541's.
		if set, ok := memdoc.For(memdoc.Drive1541ID); ok {
			return set
		}
	}
	set, ok := memdoc.For(s.machineProfile().ID)
	if !ok {
		return memdoc.Default()
	}
	return set
}

// memScan returns the scan of a document, made again when the text changed.
func (s *state) memScan(od *openDoc) (*addrref.Doc, *basic.Dialect) {
	lang := memLang(od)
	if lang == "" {
		return nil, nil
	}
	var dia *basic.Dialect
	if lang == addrref.LangBasic {
		head := od.doc.Buf.Slice(0, min(od.doc.Buf.Len(), 2000), nil)
		dia = basic.ResolveDialect(head, basic.DialectForMachine(od.doc.Path, s.machineProfile()))
	}
	if od.memDoc != nil && od.memDoc.Version() == od.doc.Buf.Version() && od.memLang == lang {
		return od.memDoc, dia
	}
	prof := s.machineProfile()
	od.memDoc, od.memLang = addrref.ScanFor(lang, dia, &prof, od.doc.Buf), lang
	return od.memDoc, dia
}

// memEnv is what the resolver may ask the window: the symbols of the last
// assembly and build, of the running program, and of the C headers; and the
// names of the machine's documentation.
func (s *state) memEnv() addrref.Env {
	set := s.memSet()
	env := addrref.Env{
		CodeName: func(name string, fold bool) []int {
			hits := set.ByNameExact(name)
			if fold {
				hits = set.ByName(name)
			}
			out := make([]int, 0, len(hits))
			for _, h := range hits {
				out = append(out, int(h.Addr()))
			}
			return out
		},
		Symbol: func(name string) (addrref.SymInfo, bool) {
			if sym, ok := s.gut.Latest().Symbol(name); ok {
				return addrref.SymInfo{Value: sym.Value, Label: sym.Label}, true
			}
			if res := s.ctl.Status().Result; res != nil && res.Debug != nil {
				if sym, ok := res.Debug.Lookup(name); ok {
					return addrref.SymInfo{Value: int64(sym.Addr), Label: true}, true
				}
			}
			if info := s.debugInfo(); info != nil {
				if sym, ok := info.Lookup(name); ok {
					return addrref.SymInfo{Value: int64(sym.Addr), Label: true}, true
				}
			}
			if x := s.cs.idx; x != nil {
				if e, ok := x.Lookup(name); ok && e.Kind == cheaders.KindMacro && e.HasValue {
					return addrref.SymInfo{Value: e.Value}, true
				}
			}
			return addrref.SymInfo{}, false
		},
	}
	if x := s.cs.idx; x != nil {
		env.Field = func(base, path string) (int64, bool) {
			a, _, _, ok := x.FieldAt(base, path)
			return a, ok
		}
		env.Base = func(name string) (int64, bool) {
			if b, ok := x.Bases[name]; ok {
				return b.Addr, true
			}
			return 0, false
		}
	}
	return env
}

// memRefs finds the addresses referred to at a byte offset of a document.
func (s *state) memRefs(od *openDoc, off int) []addrref.Ref {
	doc, dia := s.memScan(od)
	if doc == nil {
		return nil
	}
	if dia.IsMachine() && dia.Machine().ID != s.machineProfile().ID {
		// BASIC 3.5 and 7.0 address the memory of a Plus/4 or a C128; in a
		// project for another machine the documentation at hand is not
		// theirs.
		return nil
	}
	return doc.Resolve(od.doc.Buf, off, s.memEnv(), dia)
}

func (s *state) memLabels() memdoc.Labels {
	return memdoc.Labels{Tr: func(id string, data map[string]any) string { return s.tr.TF(id, data) }}
}

func (s *state) memLangTag() string { return s.tr.Language().String() }

// memCellOf is the documentation of the address of a known reference.
func (s *state) memCellOf(r addrref.Ref) memdoc.Cell { return s.memSet().Cell(uint16(r.Addr)) }

// memWhat is the short name of a reference for a menu or a title:
// "$D020 EXTCOL" and, for one byte of an address, "(low byte)".
func (s *state) memWhat(r addrref.Ref) string {
	c := s.memCellOf(r)
	what := c.Title()
	switch r.Part {
	case addrref.PartLo:
		what += " (" + s.tr.T("mem_part_lo") + ")"
	case addrref.PartHi:
		what += " (" + s.tr.T("mem_part_hi") + ")"
	}
	return what
}

// memNote is the lines about how the address was found, before the
// documentation of the cell.
func (s *state) memNote(r addrref.Ref, text string) string {
	var out []string
	switch {
	case r.Via == addrref.ViaCodeName && r.Name != "":
		out = append(out, s.tr.TF("mem_via_name", map[string]any{"Name": r.Name}))
	case strings.HasPrefix(r.Note, "line:") && r.Name != "":
		out = append(out, s.tr.TF("mem_via_var", map[string]any{"Name": r.Name, "Line": r.Note[5:]}))
	case r.Via == addrref.ViaField && r.Name != "":
		out = append(out, s.tr.TF("mem_via_field", map[string]any{"Name": r.Name}))
	case r.Via == addrref.ViaSymbol && r.Name != "" && r.Label:
		out = append(out, s.tr.TF("mem_via_label", map[string]any{"Name": r.Name}))
	case r.Via == addrref.ViaSymbol && r.Name != "":
		out = append(out, s.tr.TF("mem_via_symbol", map[string]any{"Name": r.Name}))
	}
	if r.Via == addrref.ViaExpr && text != "" {
		out = append(out, s.tr.TF("mem_via_expr", map[string]any{"Text": text, "Addr": memdoc.Hex4(uint16(r.Addr))}))
	}
	if r.Caution {
		out = append(out, s.tr.TF("mem_caution", map[string]any{"Name": r.Name}))
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n\n"
}

// memWhy explains why a reference has no known address.
func (s *state) memWhy(r addrref.Ref) string {
	name := r.Name
	if name == "" {
		name = r.Detail
	}
	d := map[string]any{"Name": name, "Detail": r.Detail}
	switch r.Why {
	case addrref.WhyUndefined:
		return s.tr.TF("mem_why_undefined", d)
	case addrref.WhyLabel:
		return s.tr.TF("mem_why_label", d)
	case addrref.WhyDynamic:
		return s.tr.TF("mem_why_dynamic", d)
	case addrref.WhyVariable:
		switch r.Detail {
		case "never":
			return s.tr.TF("mem_why_var_never", d)
		case "changed":
			return s.tr.TF("mem_why_var_changed", d)
		case "several":
			return s.tr.TF("mem_why_var_several", d)
		case "later":
			return s.tr.TF("mem_why_var_later", d)
		case "expression":
			return s.tr.TF("mem_why_var_expr", d)
		case "conditional":
			return s.tr.TF("mem_why_var_conditional", d)
		case "runorder":
			return s.tr.TF("mem_why_var_runorder", d)
		case "direct":
			return s.tr.TF("mem_why_var_direct", d)
		case "load":
			return s.tr.TF("mem_why_var_load", d)
		case "poke":
			return s.tr.TF("mem_why_var_poke", d)
		case "sbasic":
			return s.tr.TF("mem_why_var_sbasic", d)
		case "cycle":
			return s.tr.TF("mem_why_cycle", d)
		}
		return s.tr.TF("mem_why_variable", d)
	case addrref.WhyAmbiguous:
		var list []string
		for _, a := range r.Candidates {
			list = append(list, s.memCellOf(addrref.Ref{Addr: a}).Title())
		}
		d["List"] = strings.Join(list, ", ")
		return s.tr.TF("mem_why_ambiguous", d)
	case addrref.WhyRange:
		return s.tr.TF("mem_why_range", d)
	case addrref.WhyMulti:
		return s.tr.TF("mem_why_multi", d)
	case addrref.WhyCycle:
		return s.tr.TF("mem_why_cycle", d)
	}
	return s.tr.T("mem_why_syntax")
}

// memMarkdown is the documentation shown for a reference: full for the help
// panel, compact for the hover.
func (s *state) memMarkdown(od *openDoc, r addrref.Ref, compact bool) string {
	text := ""
	if buf := od.doc.Buf; r.End > r.Start && r.End-r.Start <= 80 && r.End <= buf.Len() {
		text = string(buf.Slice(r.Start, r.End, nil))
	}
	if !r.Known {
		return "**" + s.tr.T("mem_unknown_title") + "**\n\n" + s.memWhy(r)
	}
	md := s.memSet().Markdown(s.memCellOf(r), memdoc.Options{Lang: s.memLangTag(), L: s.memLabels(), Compact: compact})
	if r.Part != addrref.PartNone {
		md = s.memNote(r, text) + s.tr.TF("mem_part_note", map[string]any{"Part": s.memPartName(r.Part)}) + "\n\n" + md
		return md
	}
	if compact {
		return md
	}
	return s.memNote(r, text) + md
}

func (s *state) memPartName(p addrref.Part) string {
	if p == addrref.PartHi {
		return s.tr.T("mem_part_hi")
	}
	return s.tr.T("mem_part_lo")
}

// memHover shows the compact documentation of a strong reference to an
// address under the pointer. It reports whether it did; a reference to a
// label of the program is left to the language's own hover.
func (s *state) memHover(od *openDoc, ed *view.Editor, off int) bool {
	for _, r := range s.memRefs(od, off) {
		// A label, and a member of a register block of the C headers, have
		// hovers of their own with more to say about them.
		if !r.Known || !r.Strong || r.Label || r.Via == addrref.ViaField {
			continue
		}
		md := s.memMarkdown(od, r, true)
		if names := s.labelsAt(r.Addr); len(names) > 0 {
			md += "\n\n" + s.tr.TF("lang_hover_asm_labels", map[string]any{"Names": strings.Join(names, ", ")})
		}
		lines := langedit.Hover{Markdown: md}.Lines()
		out := make([]view.HoverLine, len(lines))
		for i, l := range lines {
			out[i] = view.HoverLine{Text: l.Text, Bold: l.Bold}
		}
		ed.ShowHover(view.HoverInfo{Start: r.Start, End: r.End, Lines: out})
		return true
	}
	return false
}

// showMemRef opens the full documentation of a reference in the help panel.
func (s *state) showMemRef(od *openDoc, r addrref.Ref) {
	title := s.tr.T("mem_unknown_title")
	if r.Known {
		title = s.tr.TF("mem_menu_cell", map[string]any{"What": s.memWhat(r)})
	}
	md := s.memMarkdown(od, r, false)
	if r.Known {
		md = stripMemHeader(md, r.Addr)
	}
	s.showHelp(title, md)
	if r.Known {
		s.help.cell = r.Addr + 1
		s.encRelated(encyclopedia.RelatedToAddress(r.Addr), fmt.Sprintf("$%04x", r.Addr))
	}
}

// stripMemHeader drops the bold "$D020 · 53280 · EXTCOL" lead of a cell page,
// which the panel title already says, and keeps the decimal address and the
// chip: "53280 · VIC-II".
func stripMemHeader(md string, addr int) string {
	i := strings.Index(md, "**$")
	if i < 0 || (i > 0 && md[i-1] != '\n') {
		return md
	}
	j := strings.Index(md[i+3:], "**")
	if j < 0 {
		return md
	}
	rest := md[i+3+j+2:]
	return md[:i] + strconv.Itoa(addr) + rest
}

// helpSymbol is F1: the memory cell at the caret in the help panel; failing
// that, the help of the language for the word there.
func (s *state) helpSymbol() {
	h := &s.help
	if h.visible && h.follow {
		// F1 again closes the panel that follows the caret.
		h.visible, h.follow = false, false
		s.focus = true
		return
	}
	if !s.helpAtCaret(false) {
		return
	}
	h.follow = true
	s.helpMark()
}

// helpMark remembers where the caret was when the panel last showed its help.
func (s *state) helpMark() {
	h := &s.help
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		h.fOd, h.fOff, h.fVer = t.od, t.ed.CaretOffset(), t.od.doc.Buf.Version()
	}
}

// helpFollowFrame keeps the open help panel on the word at the caret: when
// the caret or the text moved, it looks the new word up. A word with no
// help leaves the page as it is. It does nothing while the panel is hidden
// and costs two comparisons per frame otherwise.
func (s *state) helpFollowFrame() {
	h := &s.help
	if !h.visible || !h.follow {
		return
	}
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	if t.od == h.fOd && t.ed.CaretOffset() == h.fOff && t.od.doc.Buf.Version() == h.fVer {
		return
	}
	s.helpMark()
	if s.helpAtCaret(true) {
		h.follow = true // showHelp cleared it
	}
}

// helpAtCaret shows the help for what the caret is on in the help panel. It
// reports whether there was something to show; when not, it says so in the
// status bar unless quiet.
func (s *state) helpAtCaret(quiet bool) bool {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return false
	}
	od, ed := t.od, t.ed
	off := ed.CaretOffset()
	refs := s.memRefs(od, off)
	for _, r := range refs {
		if r.Known {
			s.showMemRef(od, r)
			return true
		}
	}
	if d, ok := s.helpRefAt(od, off); ok {
		s.showDoc(d)
		if od.doc.Lang.ID == "asm" {
			if m := strings.ToLower(d.Title); m6502.IsMnemonic(m) {
				s.encRelated(encyclopedia.RelatedToMnemonic(m), m)
			}
		}
		return true
	}
	if p := s.langProvider(od); p != nil {
		if h, ok := p.Hover(od.doc.Buf, off); ok && h.Markdown != "" {
			s.showHelp(string(od.doc.Buf.Slice(h.Start, h.End, nil)), h.Markdown)
			return true
		}
	}
	if len(refs) > 0 {
		s.showMemRef(od, refs[0])
		return true
	}
	if !quiet {
		s.status = s.tr.T("help_none")
		// A toast says it where the user looks, and offers the help panel.
		s.notify(notice{kind: toastInfo, key: "help_none", text: s.status, acts: []toastAct{{label: s.tr.T("help_panel_title"), act: func() {
			if !s.help.visible {
				s.toggleHelp()
			}
		}}}})
	}
	return false
}

// ---- the context menu of the editor ----

// menuCtx is what a provider of context menu items knows.
type menuCtx struct {
	od   *openDoc
	ed   *view.Editor
	off  int
	refs []addrref.Ref
}

// editorMenuProviders build the groups of the context menu of the editor, in
// order; a group with no items is left out and the groups are separated.
// A new command of the editor is a new provider here.
func (s *state) editorMenuProviders() []func(*menuCtx) []menuItem {
	return []func(*menuCtx) []menuItem{s.memMenuItems, s.debugMenuItems, s.navMenuItems, s.gitMenuItems, s.editMenuItems}
}

// gitMenuItems are the commands about the file's state in git: the
// comparison with HEAD, for a file that has a path.
func (s *state) gitMenuItems(c *menuCtx) []menuItem {
	if c.od.doc.Path == "" {
		return nil
	}
	return cmds(ide.CmdGitCompare)
}

const maxMemItems = 3

// memMenuItems are the "Memory cell: $D020 EXTCOL" items.
func (s *state) memMenuItems(c *menuCtx) []menuItem {
	var out []menuItem
	for _, r := range c.refs {
		if len(out) >= maxMemItems {
			break
		}
		if r.Label {
			// A label of the program is code, not a cell of the machine; whether
			// its address is known depends on a build that may or may not have
			// finished, so the menu says nothing about it either way.
			continue
		}
		r := r
		od := c.od
		label := ""
		if r.Known {
			label = s.tr.TF("mem_menu_cell", map[string]any{"What": s.memWhat(r)})
		} else {
			text := string(od.doc.Buf.Slice(r.Start, min(r.End, r.Start+24), nil))
			label = s.tr.TF("mem_menu_unknown", map[string]any{"Text": text})
		}
		dup := false
		for _, it := range out {
			dup = dup || it.label == label
		}
		if !dup {
			out = append(out, menuItem{label: label, act: func() { s.showMemRef(od, r) }})
		}
	}
	return out
}

func (s *state) navMenuItems(*menuCtx) []menuItem {
	return cmds(ide.CmdGoDefinition, ide.CmdGoReferences, ide.CmdEditRename)
}

func (s *state) editMenuItems(*menuCtx) []menuItem {
	return join(cmds(ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste), sepItem, cmds(ide.CmdEditSelectAll))
}

// editorMenu builds the items of the context menu for a place of a document.
func (s *state) editorMenu(od *openDoc, ed *view.Editor, off int) []menuItem {
	c := &menuCtx{od: od, ed: ed, off: off, refs: s.memRefs(od, off)}
	var out []menuItem
	for _, p := range s.editorMenuProviders() {
		items := p(c)
		if len(items) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, menuItem{sep: true})
		}
		out = append(out, items...)
	}
	return out
}

// openEditorMenu opens the context menu of the editor at a point of the
// editor (its own coordinates) of the shown tab of a group.
func (s *state) openEditorMenu(g *group, od *openDoc, ed *view.Editor, ev view.ContextMenuEvent) {
	at := g.orgPx.Add(image.Pt(0, g.bodyDy)).Add(ev.At)
	s.openContext(s.editorMenu(od, ed, ev.Offset), at)
}

// editorContextMenu is the command: the context menu at the caret.
func (s *state) editorContextMenu() {
	if s.gp.visible && s.focusNow == &s.gp.tag {
		s.gitKeyMenu() // the keyboard is in the Git list: the menu of its row
		return
	}
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		t.ed.RequestContextMenu()
	}
}
