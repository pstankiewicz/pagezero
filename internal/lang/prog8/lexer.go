// Package prog8 supports Prog8 sources (.p8), the structured language that
// prog8c compiles to 6502 assembly.
package prog8

import (
	"pagezero/internal/lang/asm"
	"pagezero/internal/syntax"
)

// States between lines.
const (
	stateCode syntax.State = 0
	stateAsm  syntax.State = 1 // inside %asm {{ … }}
)

var keywords = map[string]bool{
	"sub": true, "asmsub": true, "romsub": true, "extsub": true, "inline": true, "clobbers": true,
	"return": true, "if": true, "else": true, "for": true, "in": true, "to": true, "downto": true,
	"step": true, "while": true, "repeat": true, "do": true, "until": true, "when": true,
	"break": true, "continue": true, "goto": true, "defer": true, "const": true, "void": true,
	"and": true, "or": true, "xor": true, "not": true, "true": true, "false": true, "as": true,
	"struct": true, "alias": true, "on": true, "call": true,
	"ubyte": true, "byte": true, "uword": true, "word": true, "long": true, "float": true,
	"str": true, "bool": true,
	"if_cs": true, "if_cc": true, "if_eq": true, "if_z": true, "if_ne": true, "if_nz": true,
	"if_pl": true, "if_pos": true, "if_mi": true, "if_neg": true, "if_vs": true, "if_vc": true,
	"if_lt": true, "if_gt": true, "if_le": true, "if_ge": true,
}

// Lexer colours Prog8: keywords and types, %directives, @tags, numbers in
// decimal, $hex, %binary and 0x/0b forms with "_" separators and floats,
// strings and characters, ";" comments, and inline assembly between
// "%asm {{" and "}}" (coloured as 6502 assembly).
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	i := 0
	state := in
	for i < len(line) {
		if state == stateAsm {
			end := indexClose(line, i)
			stop := end
			if end < 0 {
				stop = len(line)
			}
			dst = lexAsm(line, i, stop, dst)
			i = stop
			if end < 0 {
				return dst, stateAsm
			}
			dst = append(dst, syntax.Token{Start: i, End: i + 2, Kind: syntax.Operator})
			i += 2
			state = stateCode
			continue
		}
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == ';':
			return append(dst, syntax.Token{Start: i, End: len(line), Kind: syntax.Comment}), state
		case c == '"' || c == '\'':
			dst, i = lexQuoted(line, i, dst)
		case c == '$' && i+1 < len(line) && syntax.IsHex(line[i+1]):
			dst, i = lexRun(line, i, i+1, isHexDigit, syntax.Number, dst)
		case c == '%' && i+1 < len(line) && syntax.IsIdentStart(line[i+1]):
			s := i
			i++
			for i < len(line) && syntax.IsIdent(line[i]) {
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Directive})
			if string(line[s:i]) == "%asm" {
				if j := skipBlanks(line, i); j+1 < len(line) && line[j] == '{' && line[j+1] == '{' {
					dst = append(dst, syntax.Token{Start: j, End: j + 2, Kind: syntax.Operator})
					i = j + 2
					state = stateAsm
				}
			}
		case c == '%' && i+1 < len(line) && (line[i+1] == '0' || line[i+1] == '1'):
			dst, i = lexRun(line, i, i+1, isBinDigit, syntax.Number, dst)
		case c == '0' && i+2 < len(line) && (line[i+1] == 'x' || line[i+1] == 'X') && syntax.IsHex(line[i+2]):
			dst, i = lexRun(line, i, i+2, isHexDigit, syntax.Number, dst)
		case c == '0' && i+2 < len(line) && (line[i+1] == 'b' || line[i+1] == 'B') && (line[i+2] == '0' || line[i+2] == '1'):
			dst, i = lexRun(line, i, i+2, isBinDigit, syntax.Number, dst)
		case syntax.IsDigit(c):
			dst, i = lexDecimal(line, i, dst)
		case c == '@' && i+1 < len(line) && syntax.IsIdentStart(line[i+1]):
			dst, i = lexRun(line, i, i+1, syntax.IsIdent, syntax.Directive, dst)
		case syntax.IsIdentStart(c):
			s := i
			for i < len(line) && syntax.IsIdent(line[i]) {
				i++
			}
			kind := syntax.Plain
			if keywords[string(line[s:i])] {
				kind = syntax.Keyword
			} else if i < len(line) && line[i] == ':' && !(i+1 < len(line) && line[i+1] == ':') && skipBlanks(line, 0) == s {
				kind = syntax.Label
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: kind})
		default:
			dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
			i++
		}
	}
	return dst, state
}

func skipBlanks(line []byte, i int) int {
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

func indexClose(line []byte, from int) int {
	for i := from; i+1 < len(line); i++ {
		if line[i] == '}' && line[i+1] == '}' {
			return i
		}
	}
	return -1
}

// lexAsm colours line[from:to] as assembly.
func lexAsm(line []byte, from, to int, dst []syntax.Token) []syntax.Token {
	if from >= to {
		return dst
	}
	toks, _ := asm.Lexer{}.Lex(line[from:to], 0, nil)
	for _, t := range toks {
		t.Start += from
		t.End += from
		dst = append(dst, t)
	}
	return dst
}

// lexDecimal colours 12, 1_000, 3.14 and 1.5e-3.
func lexDecimal(line []byte, i int, dst []syntax.Token) ([]syntax.Token, int) {
	s := i
	for i < len(line) && (syntax.IsDigit(line[i]) || line[i] == '_') {
		i++
	}
	if i+1 < len(line) && line[i] == '.' && syntax.IsDigit(line[i+1]) {
		i++
		for i < len(line) && (syntax.IsDigit(line[i]) || line[i] == '_') {
			i++
		}
	}
	if i < len(line) && (line[i] == 'e' || line[i] == 'E') {
		j := i + 1
		if j < len(line) && (line[j] == '+' || line[j] == '-') {
			j++
		}
		if j < len(line) && syntax.IsDigit(line[j]) {
			for j < len(line) && syntax.IsDigit(line[j]) {
				j++
			}
			i = j
		}
	}
	return append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Number}), i
}

// lexQuoted colours a string or character literal; a backslash escapes the
// next byte. An unterminated literal is an error.
func lexQuoted(line []byte, i int, dst []syntax.Token) ([]syntax.Token, int) {
	q := line[i]
	s := i
	i++
	for i < len(line) && line[i] != q {
		if line[i] == '\\' && i+1 < len(line) {
			i++
		}
		i++
	}
	if i >= len(line) {
		return append(dst, syntax.Token{Start: s, End: len(line), Kind: syntax.Error}), len(line)
	}
	return append(dst, syntax.Token{Start: s, End: i + 1, Kind: syntax.String}), i + 1
}

func lexRun(line []byte, s, j int, ok func(byte) bool, kind syntax.Kind, dst []syntax.Token) ([]syntax.Token, int) {
	for j < len(line) && ok(line[j]) {
		j++
	}
	return append(dst, syntax.Token{Start: s, End: j, Kind: kind}), j
}

func isHexDigit(c byte) bool { return syntax.IsHex(c) || c == '_' }
func isBinDigit(c byte) bool { return c == '0' || c == '1' || c == '_' }
