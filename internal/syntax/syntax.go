// Package syntax holds what every language lexer shares: token kinds,
// the Lexer interface and an incremental highlighter.
//
// Lexers are hand-written and work line by line. The state at the end of a
// line (for example "inside a block comment") feeds the next line, so an
// edit only re-lexes lines until the state matches the cached one again.
// Lexers never use regular expressions.
package syntax

// Kind is the class of a token, used for colouring.
type Kind uint8

const (
	Plain       Kind = iota
	Keyword          // BASIC keyword
	Opcode           // 6502 mnemonic
	Directive        // assembler directive or pseudo-op
	Label            // label definition
	Number           // numeric literal
	String           // string or character literal
	ControlCode      // PETSCII control code inside a string, e.g. {clr}
	Comment          // comment, REM
	Operator         // operators and separators
	LineNumber       // BASIC line number
	Data             // BASIC DATA items
	Error            // malformed input, e.g. an unterminated string

	NumKinds
)

// Token is a coloured run in one line. Start and End are byte offsets in
// the line.
type Token struct {
	Start, End int
	Kind       Kind
}

// State is a lexer's state between lines. 0 is the state at the start of a
// file.
type State uint32

// Lexer splits one line into tokens. It appends to dst and returns the
// state at the end of the line. Bytes not covered by a token are Plain.
type Lexer interface {
	Lex(line []byte, in State, dst []Token) ([]Token, State)
}

// Text is what the highlighter needs from a buffer.
type Text interface {
	Lines() int
	Line(line int, dst []byte) []byte
}

// IsIdentStart reports whether c can start an ASCII identifier.
func IsIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

// IsIdent reports whether c can continue an ASCII identifier.
func IsIdent(c byte) bool { return IsIdentStart(c) || IsDigit(c) }

// IsDigit reports whether c is an ASCII decimal digit.
func IsDigit(c byte) bool { return c >= '0' && c <= '9' }

// IsHex reports whether c is an ASCII hexadecimal digit.
func IsHex(c byte) bool {
	return IsDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// Lower returns the ASCII lower case of c.
func Lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// HasPrefixFold reports whether s starts with the lower-case ASCII word w,
// ignoring ASCII case.
func HasPrefixFold(s []byte, w string) bool {
	if len(s) < len(w) {
		return false
	}
	for i := 0; i < len(w); i++ {
		if Lower(s[i]) != w[i] {
			return false
		}
	}
	return true
}
