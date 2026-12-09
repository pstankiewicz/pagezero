// Package format holds the source formatters of the editor: column alignment
// for 6502 assembly and the structured BASIC formatter. Both work on text
// only, never change what a program means, and give the same result when run
// on their own output. They are hand-written scanners, linear in the text.
package format

import (
	"strings"
	"unicode/utf8"

	"pagezero/internal/lang/asm"
	"pagezero/internal/m6502"
)

// AsmOptions are the columns of the assembler formatter, 0-based. A field
// that does not fit before its column is separated by one space.
type AsmOptions struct {
	Mnemonic int // where instructions and directives start
	Operand  int // where operands start
	Comment  int // where trailing comments start
	// Dialect is "acme", "64tass", "kickass", "ca65" or "dasm"; anything
	// else is read as the common ground of all of them.
	Dialect string
}

// DefaultAsm is the alignment used when nothing is configured.
var DefaultAsm = AsmOptions{Mnemonic: 8, Operand: 16, Comment: 32}

func (o AsmOptions) norm() AsmOptions {
	if o.Mnemonic <= 0 {
		o.Mnemonic = DefaultAsm.Mnemonic
	}
	if o.Operand <= 0 {
		o.Operand = o.Mnemonic + DefaultAsm.Operand - DefaultAsm.Mnemonic
	}
	o.Operand = max(o.Operand, o.Mnemonic+1)
	if o.Comment <= 0 {
		o.Comment = o.Operand + DefaultAsm.Comment - DefaultAsm.Operand
	}
	o.Comment = max(o.Comment, o.Operand+1)
	return o
}

// maxAsmLine is the longest line the formatter touches.
const maxAsmLine = 1000

// Asm aligns the label, mnemonic, operand and comment fields of every line it
// understands. Lines it does not understand (comment-only lines, anything
// inside a block comment, assignments, "*=" lines, macro calls with unusual
// punctuation, unterminated strings, a mnemonic or directive in column 0)
// are left exactly as they are. The text of the operand and the comment is
// never changed, and a label stays in column 0 while every other field
// stays indented, so no assembler reads the line differently.
func Asm(src []byte, o AsmOptions) []byte {
	o = o.norm()
	text := string(src)
	var out strings.Builder
	out.Grow(len(text) + len(text)/8)
	block := false
	for len(text) > 0 {
		nl := strings.IndexByte(text, '\n')
		line, rest := text, ""
		eol := ""
		if nl >= 0 {
			line, rest, eol = text[:nl], text[nl+1:], "\n"
		}
		text = rest
		cr := ""
		if strings.HasSuffix(line, "\r") {
			line, cr = line[:len(line)-1], "\r"
		}
		var res string
		res, block = asmLine(line, block, o)
		out.WriteString(res)
		out.WriteString(cr)
		out.WriteString(eol)
	}
	return []byte(out.String())
}

func isSp(c byte) bool { return c == ' ' || c == '\t' }

// asmLine formats one line; block says the line starts inside /* */.
func asmLine(line string, block bool, o AsmOptions) (string, bool) {
	if len(line) > maxAsmLine {
		return line, block
	}
	if block || strings.Contains(line, "/*") {
		// Track the block comment state conservatively and keep the line.
		if i := strings.Index(line, "*/"); block && i >= 0 {
			return line, strings.Contains(line[i+2:], "/*") && !strings.Contains(line[i+2:], "*/")
		}
		if !block {
			i := strings.Index(line, "/*")
			return line, !strings.Contains(line[i:], "*/")
		}
		return line, true
	}
	if strings.TrimSpace(line) == "" {
		return line, false
	}
	var label, op, operand, comment string
	i := 0
	n := len(line)
	if !isSp(line[0]) {
		// Column 0: a label.
		j := 0
		for j < n && !isSp(line[j]) && line[j] != ';' && !(line[j] == '/' && j+1 < n && line[j+1] == '/') {
			j++
		}
		label = line[:j]
		if !asmLabel(label, o.Dialect) {
			return line, false
		}
		i = j
	}
	i = skip(line, i)
	if i >= n {
		return strings.TrimRight(line, " \t"), false
	}
	if cstart(line, i, o.Dialect) {
		comment = line[i:]
	} else {
		j := i
		for j < n && !isSp(line[j]) && !cstart(line, j, o.Dialect) {
			j++
		}
		op = line[i:j]
		if !asmOp(op, label != "") {
			return line, false
		}
		k := skip(line, j)
		end, ok := codeEnd(line, k, o.Dialect)
		if !ok {
			return line, false
		}
		operand = strings.TrimRight(line[k:end], " \t")
		comment = line[end:]
		if operand == "" && k < n && !cstart(line, k, o.Dialect) {
			return line, false
		}
		if strings.HasPrefix(operand, "=") && label != "" {
			return line, false // an assignment
		}
	}
	if label == "" && op == "" {
		return line, false // a comment-only line stays where it is
	}

	var b strings.Builder
	col := 0
	pad := func(to int) {
		if col >= to {
			if col > 0 {
				b.WriteByte(' ')
				col++
			}
			return
		}
		b.WriteString(strings.Repeat(" ", to-col))
		col = to
	}
	put := func(s string) {
		b.WriteString(s)
		col += utf8.RuneCountInString(s)
	}
	put(label)
	if op != "" {
		if label == "" {
			col = 0
			pad(o.Mnemonic)
		} else {
			pad(o.Mnemonic)
		}
		put(op)
		if operand != "" {
			pad(o.Operand)
			put(operand)
		}
	}
	if comment != "" {
		if label == "" && op == "" {
			return line, false
		}
		pad(o.Comment)
		put(comment)
	}
	return b.String(), false
}

func skip(s string, i int) int {
	for i < len(s) && isSp(s[i]) {
		i++
	}
	return i
}

// cstart says a comment starts at s[i].
func cstart(s string, i int, dialect string) bool {
	if s[i] == ';' {
		return true
	}
	return s[i] == '/' && i+1 < len(s) && s[i+1] == '/' && (dialect == "kickass" || dialect == "")
}

// codeEnd finds where the code ends and the comment begins, from i, reading
// strings and character literals. ok is false for an unterminated string.
func codeEnd(s string, i int, dialect string) (int, bool) {
	for i < len(s) {
		c := s[i]
		switch {
		case cstart(s, i, dialect):
			return i, true
		case c == '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				return 0, false
			}
			i = j + 1
		case c == '\'' && i+2 < len(s) && (s[i+2] == '\'' || s[i+1] == '\\'):
			j := i + 1
			if s[j] == '\\' {
				j++
			}
			j++
			if j < len(s) && s[j] == '\'' {
				j++
			}
			i = j
		default:
			i++
		}
	}
	return len(s), true
}

func identStart(c byte) bool {
	return c == '_' || c == '@' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func identChar(c byte) bool { return identStart(c) || c >= '0' && c <= '9' }

// asmLabel says the column 0 word is a label that may be moved off: a name
// (with an optional colon), "+" / "-" runs, or ":" alone. Mnemonics and
// directives in column 0 make the line one we leave alone.
func asmLabel(w, dialect string) bool {
	if w == ":" {
		return true
	}
	if strings.Trim(w, "+-") == "" {
		return true
	}
	name := strings.TrimSuffix(w, ":")
	if name == "" || !(identStart(name[0]) || name[0] == '.') {
		return false
	}
	for i := 1; i < len(name); i++ {
		if !identChar(name[i]) && name[i] != '.' {
			return false
		}
	}
	if name[0] == '.' && len(name) > 1 && asm.IsDirective(name) && !strings.HasSuffix(w, ":") {
		return false
	}
	if dialect != "dasm" && !strings.HasSuffix(w, ":") && (m6502.IsMnemonicFold([]byte(name)) || m6502.IsCMOSMnemonicFold([]byte(name))) {
		return false
	}
	return true
}

// asmOp says the word that starts the instruction field is one we can move:
// a name with optional dots (lda.w), a directive ("!byte", ".byte", "#import")
// or a macro call ("+name", ":name").
func asmOp(w string, hasLabel bool) bool {
	if w == "" {
		return false
	}
	i := 0
	if strings.IndexByte("!.#+:", w[0]) >= 0 {
		i = 1
	}
	if i >= len(w) || !identStart(w[i]) {
		return false
	}
	for ; i < len(w); i++ {
		if !identChar(w[i]) && w[i] != '.' && w[i] != '$' {
			return false
		}
	}
	return true
}
