// Package clang supports C sources (.c, .h) for the three 6502 compilers
// PageZero drives: cc65, oscar64 and llvm-mos. Only syntax colouring lives
// here; completion, diagnostics and navigation come from clangd and the
// compilers.
package clang

import "pagezero/internal/syntax"

// States between lines. The bits combine: a block comment can start inside a
// preprocessor line that goes on with a backslash.
const (
	stateCode    syntax.State = 0
	stateComment syntax.State = 1 // inside /* … */
	stateCont    syntax.State = 2 // the preprocessor line goes on (a trailing backslash)
	stateLineCmt syntax.State = 4 // a // comment goes on (a trailing backslash)
)

// keywords are the words of C (up to C23) and the extensions of the 6502
// compilers: cc65 (__fastcall__, __asm__), oscar64 (__native, __interrupt,
// __zeropage, ...) and llvm-mos (__attribute__ based, __zp ...).
var keywords = map[string]bool{
	// C
	"auto": true, "break": true, "case": true, "char": true, "const": true, "continue": true,
	"default": true, "do": true, "double": true, "else": true, "enum": true, "extern": true,
	"float": true, "for": true, "goto": true, "if": true, "inline": true, "int": true,
	"long": true, "register": true, "restrict": true, "return": true, "short": true,
	"signed": true, "sizeof": true, "static": true, "struct": true, "switch": true,
	"typedef": true, "union": true, "unsigned": true, "void": true, "volatile": true,
	"while": true, "_Bool": true, "_Complex": true, "_Imaginary": true, "_Alignas": true,
	"_Alignof": true, "_Atomic": true, "_Generic": true, "_Noreturn": true, "_Static_assert": true,
	"_Thread_local": true, "alignas": true, "alignof": true, "bool": true, "constexpr": true,
	"false": true, "nullptr": true, "static_assert": true, "thread_local": true, "true": true,
	"typeof": true, "typeof_unqual": true,
	// GNU and compiler-neutral spellings
	"asm": true, "__asm": true, "__asm__": true, "__attribute__": true, "__attribute": true,
	"__inline": true, "__inline__": true, "__volatile__": true, "__const": true,
	"__restrict": true, "__restrict__": true, "__typeof__": true, "__extension__": true,
	// cc65
	"__fastcall__": true, "__cdecl__": true, "__near__": true, "__far__": true,
	"__fastcall": true, "__cdecl": true, "__near": true, "__far": true,
	"__AX__": true, "__EAX__": true, "__SP__": true,
	// oscar64
	"__native": true, "__interrupt": true, "__hwinterrupt": true, "__zeropage": true,
	"__striped": true, "__noinline": true, "__forceinline": true, "__export": true,
	"__assume": true, "__constexpr": true, "__noreturn": true, "__lambda": true,
	"__noinline__": true, "__zp": true, "__noreturn__": true,
	// llvm-mos
	"__no_isr": true, "interrupt": true, "interrupt_norecurse": true, "no_isr": true,
}

// Lexer colours C: keywords and types (with the extensions of cc65, oscar64
// and llvm-mos), preprocessor lines (#include, #define, #pragma, with
// continuation lines and <header> names), numbers (decimal, octal, 0x, 0b,
// floats, suffixes), strings and characters with their escapes, and both
// kinds of comments.
type Lexer struct{}

// Lex implements syntax.Lexer. It is linear: every byte is looked at a
// bounded number of times.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	n := len(line)
	for n > 0 && line[n-1] == '\r' {
		n--
	}
	text := line[:n]
	pp := in&stateCont != 0 // the line is part of a preprocessor directive
	i := 0
	if in&stateLineCmt != 0 {
		// the previous line was a // comment ending in a backslash
		if len(line) > 0 {
			dst = append(dst, syntax.Token{Start: 0, End: len(line), Kind: syntax.Comment})
		}
		return dst, lineCmtState(text)
	}
	if in&stateComment != 0 {
		end := indexCommentEnd(text, 0)
		if end < 0 {
			return append(dst, syntax.Token{Start: 0, End: len(line), Kind: syntax.Comment}), in
		}
		dst = append(dst, syntax.Token{Start: 0, End: end, Kind: syntax.Comment})
		i = end
	}
	first := true // nothing but blanks and comments so far
	for i < len(text) {
		c := text[i]
		switch {
		case c == ' ' || c == '\t':
			i++
			continue
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			dst = append(dst, syntax.Token{Start: i, End: len(line), Kind: syntax.Comment})
			return dst, lineCmtState(text)
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			end := indexCommentEnd(text, i+2)
			if end < 0 {
				dst = append(dst, syntax.Token{Start: i, End: len(line), Kind: syntax.Comment})
				st := stateComment
				if pp {
					st |= stateCont
				}
				return dst, st
			}
			dst = append(dst, syntax.Token{Start: i, End: end, Kind: syntax.Comment})
			i = end
			continue // a comment is a blank: it keeps first
		case c == '#' && first && !pp:
			s := i
			i++
			for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
				i++
			}
			nameStart := i
			for i < len(text) && syntax.IsIdent(text[i]) {
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Directive})
			pp = true
			name := string(text[nameStart:i])
			if name == "include" || name == "include_next" || name == "import" {
				j := i
				for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
					j++
				}
				if j < len(text) && text[j] == '<' {
					if e := indexByte(text, '>', j+1); e >= 0 {
						dst = append(dst, syntax.Token{Start: j, End: e + 1, Kind: syntax.String})
						i = e + 1
					}
				}
			}
		case c == '"' || c == '\'':
			dst, i = lexQuoted(text, i, i, dst)
		case syntax.IsDigit(c) || c == '.' && i+1 < len(text) && syntax.IsDigit(text[i+1]):
			dst, i = lexNumber(text, i, dst)
		case syntax.IsIdentStart(c):
			s := i
			for i < len(text) && syntax.IsIdent(text[i]) {
				i++
			}
			// A string or character prefix: L"x", u8"x", U'x'.
			if i < len(text) && (text[i] == '"' || text[i] == '\'') && isStringPrefix(text[s:i]) {
				dst, i = lexQuoted(text, s, i, dst)
				break
			}
			kind := syntax.Plain
			if keywords[string(text[s:i])] {
				kind = syntax.Keyword
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: kind})
		default:
			dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
			i++
		}
		first = false
	}
	return dst, contState(text, pp)
}

// contState is the state after a line: a preprocessor line that ends with a
// backslash goes on.
func contState(text []byte, pp bool) syntax.State {
	if pp && len(text) > 0 && text[len(text)-1] == '\\' {
		return stateCont
	}
	return stateCode
}

// lineCmtState is the state after a line with a // comment: a backslash at
// its end continues the comment on the next line.
func lineCmtState(text []byte) syntax.State {
	if len(text) > 0 && text[len(text)-1] == '\\' {
		return stateLineCmt
	}
	return stateCode
}

func isStringPrefix(s []byte) bool {
	switch string(s) {
	case "L", "u", "U", "u8":
		return true
	}
	return false
}

func indexByte(b []byte, c byte, from int) int {
	for i := from; i < len(b); i++ {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// indexCommentEnd returns the offset after the "*/" that ends a comment, or
// -1.
func indexCommentEnd(b []byte, from int) int {
	for i := from; i+1 < len(b); i++ {
		if b[i] == '*' && b[i+1] == '/' {
			return i + 2
		}
	}
	return -1
}

// lexNumber colours a preprocessing number: 12, 0x1F, 0b101, 017, 1.5e-3,
// 0x1.8p3, with suffixes (u, l, ul, f) and C23 digit separators (1'000).
func lexNumber(text []byte, i int, dst []syntax.Token) ([]syntax.Token, int) {
	s := i
	hex := i+1 < len(text) && text[i] == '0' && (text[i+1] == 'x' || text[i+1] == 'X')
	for i < len(text) {
		c := text[i]
		switch {
		case syntax.IsIdent(c) || c == '.':
			i++
		case c == '\'' && i+1 < len(text) && syntax.IsIdent(text[i+1]) && i > s:
			i++
		case (c == '+' || c == '-') && i > s && (!hex && (text[i-1] == 'e' || text[i-1] == 'E') || hex && (text[i-1] == 'p' || text[i-1] == 'P')):
			i++
		default:
			return append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number}), i
		}
	}
	return append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number}), i
}

// lexQuoted colours a string or character literal. The escapes (\n, \x1f,
// \101, é, \\, \") are their own tokens. A literal that is not closed on
// the line is an error: C has no multi-line strings.
func lexQuoted(text []byte, s, i int, dst []syntax.Token) ([]syntax.Token, int) {
	q := text[i] // s is where the literal starts, with its prefix; i the quote
	i++
	runStart := s
	for i < len(text) && text[i] != q {
		if text[i] != '\\' {
			i++
			continue
		}
		if runStart < i {
			dst = append(dst, syntax.Token{Start: runStart, End: i, Kind: syntax.String})
		}
		e := i + 1
		if e < len(text) {
			switch c := text[e]; {
			case c == 'x':
				e++
				for e < len(text) && syntax.IsHex(text[e]) {
					e++
				}
			case c >= '0' && c <= '7':
				for k := 0; k < 3 && e < len(text) && text[e] >= '0' && text[e] <= '7'; k++ {
					e++
				}
			case c == 'u' || c == 'U':
				want := 4
				if c == 'U' {
					want = 8
				}
				e++
				for k := 0; k < want && e < len(text) && syntax.IsHex(text[e]); k++ {
					e++
				}
			default:
				e++
			}
		}
		dst = append(dst, syntax.Token{Start: i, End: e, Kind: syntax.ControlCode})
		i, runStart = e, e
	}
	if i >= len(text) {
		if runStart < len(text) {
			dst = append(dst, syntax.Token{Start: runStart, End: len(text), Kind: syntax.Error})
		}
		return markError(dst, s), len(text)
	}
	i++ // the closing quote
	return append(dst, syntax.Token{Start: runStart, End: i, Kind: syntax.String}), i
}

// markError turns the tokens of an unterminated literal that begin at s or
// later into one error token, so the whole literal shows as wrong.
func markError(dst []syntax.Token, s int) []syntax.Token {
	k := len(dst)
	for k > 0 && dst[k-1].Start >= s {
		k--
	}
	if k == len(dst) {
		return dst
	}
	end := dst[len(dst)-1].End
	dst = dst[:k]
	return append(dst, syntax.Token{Start: s, End: end, Kind: syntax.Error})
}
