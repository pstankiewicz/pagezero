package ui

import (
	"path/filepath"
	"strings"

	"pagezero/internal/helpref"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/m6502"
	"pagezero/internal/toolchain"
)

// F1 on a keyword, an opcode, a directive or a library word opens its page
// of the reference (package helpref) with a paste-ready example, which the
// "Insert example" button of the help panel puts at the caret in the dialect
// of the file.

// maxWordScan bounds the line the word at the caret is cut from.
const maxWordScan = 400

// helpRefAt finds the reference page for the word at the caret of a document.
func (s *state) helpRefAt(od *openDoc, off int) (helpref.Doc, bool) {
	buf := od.doc.Buf
	line, col := buf.LineOf(off)
	text := buf.Line(line, nil)
	if len(text) > maxWordScan*10 {
		return helpref.Doc{}, false
	}
	text = []byte(strings.TrimRight(string(text), "\r"))
	lang := s.tr.Language().String()
	switch od.doc.Lang.ID {
	case "basic":
		head := od.doc.Buf.Slice(0, min(od.doc.Buf.Len(), 2000), nil)
		d := basic.ResolveDialect(head, basic.DialectForMachine(od.doc.Path, s.machineProfile()))
		l := basic.CrunchDialect(text, d)
		pc, ok := l.PieceAt(col)
		if !ok || pc.Kind != basic.PieceKeyword {
			if sg := dialectSigil(text, col); sg != "" && !d.IsV2() {
				return helpref.BASICDialect(lang, d.ID, sg)
			}
			return helpref.Doc{}, false
		}
		if d.IsMachine() {
			w, ok := d.TokenText(uint16(pc.Value))
			if !ok {
				return helpref.Doc{}, false
			}
			if doc, ok := helpref.BASICDialect(lang, d.ID, w); ok {
				return doc, true
			}
			return helpref.BASICIn(lang, d, w)
		}
		if pc.Value>>8 == basic.PrefixToken {
			w, ok := d.WordFor(byte(pc.Value))
			if !ok {
				return helpref.Doc{}, false
			}
			return helpref.BASICDialect(lang, d.ID, w)
		}
		if pc.Value < 0x80 || pc.Value > 0xff {
			return helpref.Doc{}, false
		}
		return helpref.BASIC(lang, basic.Keywords[pc.Value-0x80].Text)
	case "sbasic":
		return sbasicHelpAt(lang, string(text), col)
	case "asm":
		if originAt(text, col) {
			return helpref.Directive(lang, s.asmDialect(od), "*=")
		}
		w := refWordAt(text, col, "._!@$%#")
		w = strings.TrimLeft(w, "$%#")
		if w == "" {
			return helpref.Doc{}, false
		}
		dial := s.asmDialect(od)
		cpu := s.cpuVariant()
		if m6502.IsMnemonic(strings.ToLower(w)) || cpu != m6502.NMOS6502 && m6502.IsCMOSMnemonicFold([]byte(w)) ||
			cpu == m6502.M45GS02 && m6502.Is45GS02MnemonicFold([]byte(w)) {
			return helpref.OpcodeCPU(cpu, lang, dial, w, s.opcodeTitle)
		}
		return helpref.Directive(lang, dial, w)
	case "c":
		return helpref.C(lang, refWordAt(text, col, "_#"))
	case "prog8":
		return helpref.Prog8Word(lang, refWordAt(text, col, "_.%"))
	case "forth":
		return helpref.ForthWord(lang, forthWordAtCol(text, col))
	case "pascal":
		return helpref.PascalWord(lang, refWordAt(text, col, "_"))
	case "comal":
		return helpref.ComalWord(lang, refWordAt(text, col, "'$"))
	case "logo":
		return helpref.LogoWord(lang, refWordAt(text, col, "?."))
	case "rascal":
		return helpref.RascalWord(lang, refWordAt(text, col, "_@"))
	}
	return helpref.Doc{}, false
}

// sbasicHelpAt finds the page for the word at col of a structured BASIC
// line: a word of structured BASIC (two-word forms such as END PROC and
// SELECT CASE included), else a BASIC V2 keyword.
func sbasicHelpAt(lang, text string, col int) (helpref.Doc, bool) {
	toks := sbasic.ScanLine(text)
	for i, tk := range toks {
		if col < tk.Col || col > tk.End {
			continue
		}
		switch tk.Kind {
		case sbasic.TokWord:
			if i > 0 && (toks[i-1].Text == "end" || toks[i-1].Text == "exit" || toks[i-1].Text == "select") {
				if doc, ok := helpref.Structured(lang, toks[i-1].Text+" "+tk.Text); ok {
					return doc, true
				}
			}
			return helpref.Structured(lang, tk.Text)
		case sbasic.TokKeyword:
			if i+1 < len(toks) && toks[i+1].Kind == sbasic.TokWord {
				if doc, ok := helpref.Structured(lang, tk.Text+" "+toks[i+1].Text); ok {
					return doc, true
				}
			}
			return helpref.BASIC(lang, tk.Text)
		}
		return helpref.Doc{}, false
	}
	return helpref.Doc{}, false
}

// dialectSigil finds the "$" of a hexadecimal constant ($d020), the "%" of a
// binary one (%00001111) or the "@" of a DESIGN line at col (on the sign or on
// its digits), outside strings. A "$" or "%" that ends a variable name (a$,
// a%) is not one.
func dialectSigil(text []byte, col int) string {
	col = min(max(col, 0), len(text))
	quotes := 0
	for _, c := range text[:col] {
		if c == '"' {
			quotes++
		}
	}
	if quotes%2 == 1 {
		return ""
	}
	i := col
	if i < len(text) && (text[i] == '$' || text[i] == '%' || text[i] == '@') {
		// on the sign itself
	} else {
		// on the digits behind it: walk back over what the constant is made of
		n := 0
		for i > 0 && n < 12 {
			c := text[i-1]
			if c == '$' || c == '%' || c == '@' {
				i--
				break
			}
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == ' ') {
				return ""
			}
			i--
			n++
		}
		if i >= len(text) || text[i] != '$' && text[i] != '%' && text[i] != '@' {
			return ""
		}
	}
	sg := text[i]
	if sg == '@' {
		for _, c := range text[:i] {
			if !(c >= '0' && c <= '9' || c == ' ' || c == '\t') {
				return ""
			}
		}
		return "@"
	}
	if i > 0 {
		if c := text[i-1]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return "" // a$, a%
		}
	}
	return string(sg)
}

// originAt reports whether col is on the "*" or the "=" of a "* = address" line:
// a star that starts the statement and is followed by an equal sign.
func originAt(text []byte, col int) bool {
	i := 0
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	if i >= len(text) || text[i] != '*' {
		return false
	}
	j := i + 1
	for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
		j++
	}
	return j < len(text) && text[j] == '=' && col >= i && col <= j+1
}

// refWordAt returns the run of letters, digits and the extra characters around
// col.
func refWordAt(text []byte, col int, extra string) string {
	isW := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80 || strings.IndexByte(extra, c) >= 0
	}
	col = min(max(col, 0), len(text))
	a, b := col, col
	for a > 0 && isW(text[a-1]) {
		a--
	}
	for b < len(text) && isW(text[b]) {
		b++
	}
	return string(text[a:b])
}

// opcodeTitle is the translated title of a documented mnemonic, "" for the
// others.
func (s *state) opcodeTitle(m string) string {
	id := "opcode_title_" + strings.ToLower(m)
	if t := s.tr.T(id); t != id {
		return t
	}
	return ""
}

// asmDialect names the assembler a document is written for: the target's,
// else what the text looks like, else ACME (also for the built-in one).
func (s *state) asmDialect(od *openDoc) string {
	a := strings.ToLower(s.assemblerOf(od))
	switch {
	case strings.Contains(a, "64tass"):
		return helpref.Tass
	case strings.Contains(a, "kick"):
		return helpref.Kick
	case strings.Contains(a, "ca65"):
		return helpref.CA65
	case strings.Contains(a, "dasm"):
		return helpref.DASM
	case strings.Contains(a, "acme"):
		return helpref.ACME
	}
	buf := od.doc.Buf
	head := string(buf.Slice(0, min(buf.Len(), 20000), nil))
	switch toolchain.Detect(head, strings.ToLower(filepath.Ext(od.doc.Path))) {
	case toolchain.Tass64:
		return helpref.Tass
	case toolchain.KickAss:
		return helpref.Kick
	case toolchain.CA65:
		return helpref.CA65
	case toolchain.DASM:
		return helpref.DASM
	}
	return helpref.ACME
}

// showDoc opens a reference page in the help panel with its example ready.
func (s *state) showDoc(d helpref.Doc) {
	s.showHelp(d.Title, d.Markdown)
	s.help.example = d.Example
}

// insertHelpExample pastes the example of the help panel at the caret of the
// shown editor, on lines of its own.
func (s *state) insertHelpExample() {
	t := s.fgroup().cur()
	if s.help.example == "" || t == nil || t.od == nil {
		s.status = s.tr.T("help_no_example")
		return
	}
	ed := t.ed
	text := s.help.example
	off := ed.CaretOffset()
	cut := false
	if helpref.HasOrigin(string(t.od.doc.Buf.Slice(0, off, nil))) {
		// the file sets its start address above: the example's own would
		// start a second block
		text = helpref.StripOrigin(text)
		cut = text != s.help.example
	}
	if off > 0 && t.od.doc.Buf.Slice(off-1, off, nil)[0] != '\n' {
		text = "\n" + text
	}
	ed.InsertText(text)
	s.status = s.tr.T("help_example_inserted")
	if cut {
		s.status = s.tr.T("help_example_inserted_noorigin")
	}
	s.focus = true
}
