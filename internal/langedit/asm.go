package langedit

// 6502 assembly: hover (an instruction with all its addressing modes, flags
// and cycles; numbers with the C64 memory map; labels), completion
// (instructions, the directives of the assembler in use, labels and the I/O
// registers) and go to label. The behaviour follows c64_asm/main.py of the
// C64 Studio plugin (MIT License, see THIRD_PARTY_NOTICES.md).

import (
	"sort"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/helpref"
	"pagezero/internal/lang/asm"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
	"pagezero/internal/toolchain"
)

// completeParseMax is the largest file whose labels completion offers: the
// file is read again after each edit.
const completeParseMax = MaxLiveChars / 4

// headChars is how much of a file decides which assembler it is for.
const headChars = 20000

type asmProv struct {
	env Env

	ver   uint64
	have  bool
	prog  *asm.Program
	rows  []string
	sver  uint64
	shave bool
	is6   bool          // a .s file that is 6502 code
	dial  string        // the dialect of the directive list
	cpuOf m6502.Variant // the processor prog was read for
}

// cpu is the processor of the project's machine: the 65C02 on the X16.
func (p *asmProv) cpu() m6502.Variant {
	v, _ := m6502.ParseCPU(p.env.machine().CPU)
	return v
}

func newAsm(env Env) *asmProv { return &asmProv{env: env} }

func (p *asmProv) assembler() string {
	if p.env.Assembler != nil {
		return strings.ToLower(p.env.Assembler())
	}
	return "auto"
}

// active reports whether the file is 6502 assembly. A ".s" file may belong
// to the GNU assembler; the others are always assembly.
func (p *asmProv) active(t Text) bool {
	if p.env.Suffix != ".s" {
		return true
	}
	if p.shave && p.sver == t.Version() {
		return p.is6
	}
	head := string(t.Slice(0, min(t.Len(), headChars), nil))
	cFolder := p.env.CFolder != nil && p.env.CFolder()
	p.sver, p.shave = t.Version(), true
	p.is6 = toolchain.SFileIs6502(head, p.assembler(), cFolder)
	return p.is6
}

// dialect picks the directive list: the assembler named in the project, else
// the one the text is written for.
func (p *asmProv) dialect(t Text) string {
	switch a := p.assembler(); {
	case strings.Contains(a, "acme"):
		return asm.DialectACME
	case strings.Contains(a, "64tass"):
		return asm.DialectTass
	case strings.Contains(a, "kick"):
		return asm.DialectKick
	case strings.Contains(a, "ca65"):
		return asm.DialectCA65
	case strings.Contains(a, "dasm"):
		return asm.DialectDASM
	}
	head := string(t.Slice(0, min(t.Len(), headChars), nil))
	switch toolchain.Detect(head, p.env.Suffix) {
	case toolchain.Tass64:
		return asm.DialectTass
	case toolchain.KickAss:
		return asm.DialectKick
	case toolchain.CA65:
		return asm.DialectCA65
	case toolchain.DASM:
		return asm.DialectDASM
	}
	return asm.DialectACME
}

// parsed reads the whole text once for each version of it.
func (p *asmProv) parsed(t Text) bool {
	if t.Len() > MaxLiveChars {
		return false
	}
	cpu := p.cpu()
	if p.have && p.ver == t.Version() && p.cpuOf == cpu {
		return true
	}
	src := t.Bytes()
	p.rows = p.rows[:0]
	for start := 0; start <= len(src); {
		end := start
		for end < len(src) && src[end] != '\n' {
			end++
		}
		row := src[start:end]
		if n := len(row); n > 0 && row[n-1] == '\r' {
			row = row[:n-1]
		}
		if len(row) > MaxLineChars {
			row = row[:MaxLineChars]
		}
		p.rows = append(p.rows, string(row))
		start = end + 1
	}
	p.prog = asm.ParseRowsCPU(cpu, p.rows)
	p.ver, p.have, p.cpuOf = t.Version(), true, cpu
	return true
}

// tokenAt finds the word under col: [$%]?[\w.@!]+ or :[+-]+.
func tokenAt(text string, col int) (start, end int, ok bool) {
	for i := 0; i < len(text); {
		s, e := i, i
		c := text[i]
		switch {
		case c == ':' && i+1 < len(text) && (text[i+1] == '+' || text[i+1] == '-'):
			e = i + 1
			for e < len(text) && (text[e] == '+' || text[e] == '-') {
				e++
			}
		default:
			j := i
			if c == '$' || c == '%' {
				j++
			}
			e = j
			for e < len(text) && (isWordChar(text[e]) || text[e] == '.' || text[e] == '@' || text[e] == '!') {
				e++
			}
			if e == j {
				i++
				continue
			}
		}
		if s <= col && col <= e {
			return s, e, true
		}
		if s > col {
			return 0, 0, false
		}
		i = e
	}
	return 0, 0, false
}

func isWordChar(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// ---- hover ----

func (p *asmProv) Hover(t Text, off int) (Hover, bool) {
	if !p.active(t) || !p.parsed(t) {
		return Hover{}, false
	}
	line, col := t.LineOf(off)
	start := t.LineStart(line)
	if line >= len(p.rows) {
		return Hover{}, false
	}
	row := p.rows[line]
	ln := &p.prog.Lines[line]
	if d := ln.Directive; d != nil && d.Text == "*=" && col >= d.Start && col <= d.End {
		// "* = $c000": the page of the origin directive.
		if doc, ok := helpref.Directive(p.env.lang(), p.dialect(t), "*="); ok {
			return Hover{Start: start + d.Start, End: start + d.End, Markdown: hoverPage(doc)}, true
		}
	}
	s, e, ok := tokenAt(row, col)
	if !ok {
		return Hover{}, false
	}
	if ln.Comment >= 0 && s >= ln.Comment {
		return Hover{}, false
	}
	token := row[s:e]
	h := Hover{Start: start + s, End: start + e}
	if in, isIns := asm.LookupCPU(p.cpu(), strings.ToUpper(token)); isIns && ln.Mnemonic != nil && ln.Mnemonic.Start == s {
		h.Markdown = p.instructionMarkdown(in, ln)
		return h, true
	}
	if d := ln.Directive; d != nil && d.Start == s {
		if doc, ok := helpref.Directive(p.env.lang(), p.dialect(t), token); ok {
			h.Markdown = hoverPage(doc)
			return h, true
		}
	}
	if v, ok := asm.Value(token, p.prog.Symbols); ok {
		md := numberMarkdown(p.env, p.env.machine(), token, v)
		if n, def := p.prog.Defined[token]; def {
			md += "\n\n" + p.env.TF("lang_hover_defined", map[string]any{"N": n + 1})
		}
		h.Markdown = md
		return h, true
	}
	if n, ok := asm.LabelLine(p.prog, token, line); ok && n < len(p.rows) {
		h.Markdown = p.env.TF("lang_hover_label", map[string]any{"Name": token, "N": n + 1}) + "\n\n`" + trimSpace(p.rows[n]) + "`"
		return h, true
	}
	return Hover{}, false
}

// hoverPage is a reference page as a hover: the text up to the example, which
// the help panel (F1) has.
func hoverPage(d helpref.Doc) string {
	md := d.Markdown
	if i := strings.LastIndex(md, "\n\n**"); i > 0 && strings.Contains(md[i:], "\n    ") {
		md = md[:i]
	}
	return md
}

func (p *asmProv) instructionMarkdown(in *asm.Instr, ln *asm.Line) string {
	flags := in.Flags.String()
	if flags == "" {
		flags = p.env.TF("lang_hover_flags_none", nil)
	} else {
		flags = strings.Join(strings.Split(flags, ""), " ")
	}
	var b strings.Builder
	b.WriteString("**" + in.Name + "** — " + p.title(in) + "\n\n")
	b.WriteString(p.env.TF("lang_hover_flags", map[string]any{"Flags": flags}) + "\n\n")
	b.WriteString("| " + p.env.TF("lang_hover_col_mode", nil) + " | " + p.env.TF("lang_hover_col_syntax", nil) + " | " +
		p.env.TF("lang_hover_col_opcode", nil) + " | " + p.env.TF("lang_hover_col_bytes", nil) + " | " + p.env.TF("lang_hover_col_cycles", nil) + " |\n|---|---|---|---|---|\n")
	for _, m := range in.Modes {
		cyc := strconv.Itoa(m.Cycles)
		if m.Page {
			cyc += p.env.TF("lang_hover_plus_page", nil)
		}
		if in.Branch && !m.Page { // BRA takes 3, one more across a page
			cyc = p.env.TF("lang_hover_branch_cycles", nil)
		}
		name := asm.ModeName(m.Mode)
		mark := ""
		if ln != nil && ln.HasMode && ln.Mode == m.Mode {
			mark = "**"
		}
		b.WriteString("| " + mark + name + mark + " | `" + strings.TrimSpace(in.Name+" "+m.Mode.Syntax()) + "` | $" + hex2(int(m.Opcode)) +
			" | " + strconv.Itoa(m.Size) + " | " + cyc + " |\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// ---- completion ----

func (p *asmProv) Complete(t Text, off int) (Completion, bool) {
	if !p.active(t) || t.Len() > MaxLiveChars {
		return Completion{}, false
	}
	// A big file is read for its labels only on the way to a hover: reading
	// it on every key would be felt.
	labels := t.Len() <= completeParseMax && p.parsed(t)
	line, col := t.LineOf(off)
	row := string(t.Line(line, nil))
	if len(row) > MaxLineChars {
		return Completion{}, false
	}
	row = strings.TrimRight(row, "\r")
	col = min(col, len(row))
	k := col
	for k > 0 && (isWordChar(row[k-1]) || row[k-1] == '.' || row[k-1] == '!' || row[k-1] == '@') {
		k--
	}
	items := make([]Item, 0, 256)
	for _, name := range asm.MnemonicsCPU(p.cpu()) {
		in, _ := asm.LookupCPU(p.cpu(), name)
		low := strings.ToLower(name)
		items = append(items, Item{Label: low, Detail: p.title(in), Insert: low})
	}
	dial := p.dialect(t)
	for _, d := range asm.Directives(dial) {
		items = append(items, Item{Label: d, Detail: dial + " " + p.env.TF("lang_detail_directive", nil), Insert: d})
	}
	var names []string
	if labels {
		for n := range p.prog.Defined {
			names = append(names, n)
		}
		sort.Strings(names)
	}
	for _, n := range names {
		detail := p.env.TF("lang_detail_line", map[string]any{"N": p.prog.Defined[n] + 1})
		if v, ok := p.prog.Symbols[n]; ok {
			detail = "= $" + strings.ToUpper(strconv.FormatInt(int64(v), 16))
		}
		items = append(items, Item{Label: n, Detail: detail, Insert: n})
	}
	own := make(map[string]bool, len(names))
	for _, n := range names {
		own[n] = true
	}
	items = appendExtra(items, p.env, own)
	items = append(items, registerItems(p.env.machine())...)
	return Completion{Anchor: off - (col - k), Items: items, Keep: "!.@"}, true
}

var (
	regMu    sync.Mutex
	regItems = map[string][]Item{} // by machine ID
)

// registerItems names the I/O registers of the machine m as CHIP_NAME and
// inserts their address: VIC_EXTCOL for $D020 on the C64.
func registerItems(m machine.Profile) []Item {
	regMu.Lock()
	defer regMu.Unlock()
	if items, ok := regItems[m.ID]; ok {
		return items
	}
	items := []Item{}
	for _, c := range m.IO {
		prefix := strings.ToUpper(c.Name)
		if i := strings.IndexAny(prefix, "- "); i > 0 {
			prefix = prefix[:i]
		}
		for _, r := range c.Regs {
			if r.Name == "" || r.Addr == 0 {
				continue
			}
			addr := "$" + strings.ToUpper(strconv.FormatInt(int64(r.Addr), 16))
			items = append(items, Item{Label: prefix + "_" + r.Name, Detail: addr + " " + r.Desc, Insert: addr})
		}
	}
	regItems[m.ID] = items
	return items
}

// ---- go to label ----

func (p *asmProv) Definition(t Text, off int) (Location, Reason) {
	if !p.active(t) {
		return Location{}, ReasonOff
	}
	if !p.parsed(t) {
		return Location{}, ReasonTooBig
	}
	line, col := t.LineOf(off)
	if line >= len(p.rows) {
		return Location{}, ReasonNoTarget
	}
	row := p.rows[line]
	s, e, ok := defAt(row, col)
	if !ok {
		return Location{}, ReasonNoTarget
	}
	if ln := &p.prog.Lines[line]; ln.Comment >= 0 && col >= ln.Comment {
		return Location{}, ReasonNoTarget
	}
	n, ok := asm.LabelLine(p.prog, row[s:e], line)
	if !ok || n >= len(p.rows) {
		return Location{}, ReasonNoTarget
	}
	column := 0
	if l := p.prog.Lines[n].Label; l != nil {
		column = l.Start
	}
	return Location{Line: n, Col: column}, ReasonNone
}

// defAt finds the name under col: [A-Za-z_.@!][\w.@]* or :[+-]+.
func defAt(text string, col int) (start, end int, ok bool) {
	for i := 0; i < len(text); {
		c := text[i]
		e := i
		switch {
		case c == ':' && i+1 < len(text) && (text[i+1] == '+' || text[i+1] == '-'):
			e = i + 1
			for e < len(text) && (text[e] == '+' || text[e] == '-') {
				e++
			}
		case c == '_' || c == '.' || c == '@' || c == '!' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			e = i + 1
			for e < len(text) && (isWordChar(text[e]) && text[e] < 0x80 || text[e] == '.' || text[e] == '@') {
				e++
			}
		default:
			i++
			continue
		}
		if i <= col && col <= e {
			return i, e, true
		}
		if i > col {
			return 0, 0, false
		}
		i = e
	}
	return 0, 0, false
}

// References lists the lines that use the name at the caret.
func (p *asmProv) References(t Text, off int) ([]Ref, string, Reason) {
	if !p.active(t) {
		return nil, "", ReasonOff
	}
	if !p.parsed(t) {
		return nil, "", ReasonTooBig
	}
	line, col := t.LineOf(off)
	if line >= len(p.rows) {
		return nil, "", ReasonNoTarget
	}
	s, e, ok := defAt(p.rows[line], col)
	if !ok {
		return nil, "", ReasonNoTarget
	}
	name := p.rows[line][s:e]
	def, ok := asm.LabelLine(p.prog, name, line)
	if !ok {
		return nil, "", ReasonNoTarget
	}
	var refs []Ref
	for i, r := range p.rows {
		if len(refs) >= 2000 {
			break
		}
		if i == def && p.prog.Lines[i].Label != nil {
			continue
		}
		if c := strings.Index(r, name); c >= 0 {
			// A whole word that resolves to the same definition.
			for c >= 0 && c < len(r) {
				end := c + len(name)
				if (c == 0 || !isNameChar(r[c-1])) && (end >= len(r) || !isNameChar(r[end])) {
					if l := &p.prog.Lines[i]; l.Comment < 0 || c < l.Comment {
						if d, ok := asm.LabelLine(p.prog, name, i); ok && d == def {
							refs = append(refs, Ref{Line: i, Col: c, Text: trimSpace(r)})
						}
					}
					break
				}
				nx := strings.Index(r[c+1:], name)
				if nx < 0 {
					break
				}
				c += 1 + nx
			}
		}
	}
	if len(refs) == 0 {
		return nil, name, ReasonNoUses
	}
	return refs, name, ReasonNone
}

func isNameChar(c byte) bool { return isWordChar(c) || c == '.' || c == '@' }

// Tip describes the cycles of an instruction line for the gutter's tooltip.
type Tip struct {
	Name, Syntax string // "LDA", "(nn),Y"
	Span         string // "5-6"
	Size         int
	Kind         asm.NoteKind
	// Text is the gutter's cycle column: "4", "5+"; Low and Plus are its parts.
	Text string
	Low  int
	Plus bool
}

// Tipper is a Provider that knows the cycles of the lines of its document.
type Tipper interface {
	// Cycles returns the cycles of a 0-based instruction line.
	Cycles(t Text, line int) (Tip, bool)
}

// Cycles implements Tipper.
func (p *asmProv) Cycles(t Text, line int) (Tip, bool) {
	if !p.active(t) || !p.parsed(t) || line < 0 || line >= len(p.prog.Lines) {
		return Tip{}, false
	}
	ln := &p.prog.Lines[line]
	c, ok := asm.LineCyclesCPU(p.cpu(), ln, p.prog.Symbols)
	if !ok {
		return Tip{}, false
	}
	span := strconv.Itoa(c.Low)
	if c.High > c.Low {
		span += "-" + strconv.Itoa(c.High)
	}
	syntax := ""
	if ln.HasMode {
		syntax = ln.Mode.Syntax()
	}
	return Tip{Name: ln.Mnemonic.Text, Syntax: syntax, Span: span, Size: c.Size, Kind: c.Kind, Text: c.Text(), Low: c.Low, Plus: c.High > c.Low}, true
}

// title is what the instruction does, in the window's language (English when
// there is no translation).
func (p *asmProv) title(in *asm.Instr) string {
	id := "opcode_title_" + strings.ToLower(in.Name)
	if h := p.env.TF(id, nil); h != id {
		return h
	}
	return in.Title
}
