package sbasic

import (
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/syntax"
)

// States between lines.
const (
	stateCode syntax.State = 0
	stateAsm  syntax.State = 1 // inside asm … end asm
)

// Lexer colours structured BASIC. It shares its scanner with the
// compiler, so the colours show what the compiler sees. Lines inside an
// asm block are coloured as 6502 assembly.
type Lexer struct{}

// Lex implements syntax.Lexer.
func (Lexer) Lex(line []byte, in syntax.State, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	s := string(line)
	if in == stateAsm {
		if isEndAsm(s) {
			return lexWords(s, dst, 2), stateCode
		}
		dst, _ = asm.Lexer{}.Lex(line, 0, dst)
		return dst, stateAsm
	}
	trim := strings.TrimLeft(s, " \t")
	if wordAt(trim, 0, "asm") && asmHeadOK(trim[3:]) {
		return lexWords(s, dst, 1), stateAsm
	}
	toks, _ := scanLine(nil, s, 0, 0, false)
	for i, t := range toks {
		k := syntax.Plain
		end := t.end
		switch t.kind {
		case kKw:
			k = syntax.Keyword
			if !isLetter(t.text[0]) {
				k = syntax.Operator
			}
		case kWord:
			k = syntax.Keyword
		case kNum:
			k = syntax.Number
		case kOp, kColon:
			k = syntax.Operator
		case kRaw:
			k = syntax.Data
			if i > 0 && isKw(toks[i-1], "rem") {
				k = syntax.Comment
			}
			if strings.TrimSpace(t.text) == "" {
				continue
			}
			end = t.col + len(t.text)
		case kComment:
			k = syntax.Comment
		case kErr:
			k = syntax.Error
		case kName:
			if i == 0 && len(toks) > 1 && toks[1].kind == kColon {
				k = syntax.Label
			}
		case kStr:
			dst = lexStr(s, t.col, t.end, dst)
			continue
		}
		if k != syntax.Plain {
			dst = append(dst, syntax.Token{Start: t.col, End: end, Kind: k})
		}
	}
	return dst, stateCode
}

// lexWords colours the words ASM / END ASM (n words) at the start of a
// line, then an origin number and a comment.
func lexWords(s string, dst []syntax.Token, n int) []syntax.Token {
	i := 0
	for w := 0; w < n; w++ {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		j := i
		for j < len(s) && isIdent(s[j]) {
			j++
		}
		if j > i {
			dst = append(dst, syntax.Token{Start: i, End: j, Kind: syntax.Keyword})
		}
		i = j
	}
	for k := i; k < len(s); k++ {
		switch {
		case s[k] == ';' || s[k] == '\'':
			return append(dst, syntax.Token{Start: k, End: len(s), Kind: syntax.Comment})
		case s[k] == '$' || s[k] == '%' || isDigit(s[k]):
			j := k + 1
			for j < len(s) && isHexDigit(s[j]) {
				j++
			}
			dst = append(dst, syntax.Token{Start: k, End: j, Kind: syntax.Number})
			k = j - 1
		}
	}
	return dst
}

// lexStr colours a string with its {control codes}.
func lexStr(s string, a, b int, dst []syntax.Token) []syntax.Token {
	start := a
	for i := a + 1; i < b; i++ {
		if s[i] != '{' {
			continue
		}
		for j := i + 1; j < b && j <= i+maxBrace+1; j++ {
			if s[j] == '}' {
				if i > start {
					dst = append(dst, syntax.Token{Start: start, End: i, Kind: syntax.String})
				}
				dst = append(dst, syntax.Token{Start: i, End: j + 1, Kind: syntax.ControlCode})
				start, i = j+1, j
				break
			}
		}
	}
	if b > start {
		dst = append(dst, syntax.Token{Start: start, End: b, Kind: syntax.String})
	}
	return dst
}
