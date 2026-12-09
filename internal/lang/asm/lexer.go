// Package asm supports 6502 assembly sources for ACME, 64tass,
// KickAssembler, ca65 and DASM.
package asm

import (
	"pagezero/internal/m6502"
	"pagezero/internal/syntax"
)

// States between lines.
const (
	stateCode         syntax.State = 0
	stateBlockComment syntax.State = 1 // inside /* … */ (KickAssembler, ca65 with feature)
)

// Lexer colours 6502 assembly. It understands the common ground of the
// supported assemblers: ";" and "//" comments, "/* */" blocks, labels in
// column 0 or ending in ":", "!" (ACME), "." and "#" directives, numbers
// in $hex, %binary, 0x and decimal, strings and character literals.
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	i := 0
	state := in
	first := true // no token seen yet on this line
	for i < len(line) {
		if state == stateBlockComment {
			s := i
			for i < len(line) && !(line[i] == '*' && i+1 < len(line) && line[i+1] == '/') {
				i++
			}
			if i < len(line) {
				i += 2
				state = stateCode
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Comment})
			continue
		}
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			i++
			continue
		case c == ';' || c == '/' && i+1 < len(line) && line[i+1] == '/':
			return append(dst, syntax.Token{Start: i, End: len(line), Kind: syntax.Comment}), state
		case c == '/' && i+1 < len(line) && line[i+1] == '*':
			dst = append(dst, syntax.Token{Start: i, End: i + 2, Kind: syntax.Comment})
			i += 2
			state = stateBlockComment
			continue
		case c == '"' || c == '\'':
			dst, i = lexQuoted(line, i, dst)
		case c == '$' && i+1 < len(line) && syntax.IsHex(line[i+1]):
			dst, i = lexRun(line, i, i+1, syntax.IsHex, syntax.Number, dst)
		case c == '%' && i+1 < len(line) && (line[i+1] == '0' || line[i+1] == '1' || line[i+1] == '.' || line[i+1] == '#'):
			// %0101 and the ACME pixel form %..##..##
			dst, i = lexRun(line, i, i+1, isBinDigit, syntax.Number, dst)
		case c == '0' && i+2 < len(line) && (line[i+1] == 'x' || line[i+1] == 'X') && syntax.IsHex(line[i+2]):
			dst, i = lexRun(line, i, i+2, syntax.IsHex, syntax.Number, dst)
		case syntax.IsDigit(c):
			dst, i = lexRun(line, i, i, syntax.IsDigit, syntax.Number, dst)
		case (c == '!' || c == '.' || c == '#') && i+1 < len(line) && syntax.IsIdentStart(line[i+1]):
			// !byte (ACME), .byte (64tass, ca65, KickAssembler), #import
			// (KickAssembler). At the start of a line, ".name" can also be
			// a 64tass local label; it is coloured as a directive.
			if c == '#' && !first {
				// "#<label" etc.: immediate operand, not a directive.
				dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
				i++
				break
			}
			dst, i = lexRun(line, i, i+1, isWord, syntax.Directive, dst)
		case syntax.IsIdentStart(c) || c == '@':
			s := i
			i++
			for i < len(line) && isWord(line[i]) {
				i++
			}
			word := line[s:i]
			kind := syntax.Plain
			switch {
			case i < len(line) && line[i] == ':' && !(i+1 < len(line) && line[i+1] == ':'):
				kind = syntax.Label
				i++ // include the colon
			case s == 0:
				// Column 0: a label, unless it is a mnemonic (DASM and
				// ca65 allow instructions in column 0 when no label).
				kind = syntax.Label
				if m6502.IsMnemonicFold(word) {
					kind = syntax.Opcode
				}
			case isUpstart(word):
				kind = syntax.Directive // KickAssembler's BasicUpstart2(start)
			case m6502.IsMnemonicFold(word) || m6502.IsCMOSMnemonicFold(word): // the 65C02's too (Commander X16)
				kind = syntax.Opcode
				// KickAssembler and 64tass suffixes: lda.w, jmp.abs
				if i+1 < len(line) && line[i] == '.' && syntax.IsIdentStart(line[i+1]) {
					i++
					for i < len(line) && isWord(line[i]) {
						i++
					}
				}
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: kind})
		case (c == '+' || c == '-') && i == 0:
			// ACME anonymous labels in column 0: "+", "--"
			s := i
			for i < len(line) && line[i] == c {
				i++
			}
			dst = append(dst, syntax.Token{Start: s, End: i, Kind: syntax.Label})
		default:
			dst = append(dst, syntax.Token{Start: i, End: i + 1, Kind: syntax.Operator})
			i++
		}
		first = false
	}
	return dst, state
}

// lexQuoted colours a string or character literal. Backslash escapes the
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
		// ACME/64tass allow 'x without a closing quote only for one char.
		kind := syntax.Error
		if q == '\'' && i-s == 2 {
			kind = syntax.String
		}
		return append(dst, syntax.Token{Start: s, End: len(line), Kind: kind}), len(line)
	}
	return append(dst, syntax.Token{Start: s, End: i + 1, Kind: syntax.String}), i + 1
}

// lexRun colours line[s:j+n] where n bytes from j satisfy ok.
func lexRun(line []byte, s, j int, ok func(byte) bool, kind syntax.Kind, dst []syntax.Token) ([]syntax.Token, int) {
	for j < len(line) && ok(line[j]) {
		j++
	}
	return append(dst, syntax.Token{Start: s, End: j, Kind: kind}), j
}

func isBinDigit(c byte) bool { return c == '0' || c == '1' || c == '.' || c == '#' }

func isWord(c byte) bool { return syntax.IsIdent(c) }

// isUpstart reports whether word is KickAssembler's BasicUpstart or
// BasicUpstart2 macro, which the editor colours like a directive.
func isUpstart(word []byte) bool {
	const name = "basicupstart"
	if len(word) != len(name) && len(word) != len(name)+1 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := word[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != name[i] {
			return false
		}
	}
	return len(word) == len(name) || word[len(name)] == '2'
}
