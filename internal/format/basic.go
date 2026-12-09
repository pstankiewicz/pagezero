package format

import (
	"strings"

	"pagezero/internal/lang/sbasic"
)

// BasicOptions configure the BASIC formatters.
type BasicOptions struct {
	// Indent is the number of spaces of one block level in structured BASIC;
	// 0 means 2.
	Indent int
	// KeywordCase is "lower" (the default), "upper" or "keep", for the
	// keywords of structured BASIC. Numbered BASIC V2 text keeps its case: in
	// petcat text a capital is a shifted character, not a keyword.
	KeywordCase string
}

const maxBasicLine = 4000

// SBasic formats structured BASIC (.sbas): blocks (if/elseif/else/end if,
// do/while/loop/wend/end while, repeat/until, for/next, sub/end sub,
// proc/end proc, function/end function, select case/case/end select) are
// indented, runs of blanks between tokens become one space and keywords get
// the configured case. Text
// of strings, comments, REM, DATA and asm blocks, the order of the lines and
// the line breaks are never changed.
func SBasic(src []byte, o BasicOptions) []byte {
	ind := o.Indent
	if ind <= 0 {
		ind = 2
	}
	var out strings.Builder
	depth := 0
	inAsm, cont := false, false
	for _, raw := range splitKeep(string(src)) {
		line, eol := raw.text, raw.eol
		cr := ""
		if strings.HasSuffix(line, "\r") {
			line, cr = line[:len(line)-1], "\r"
		}
		emit := func(s string) { out.WriteString(s + cr + eol) }
		trimmed := strings.TrimLeft(line, " \t")
		switch {
		case len(line) > maxBasicLine:
			emit(line)
			cont = false
			continue
		case inAsm:
			if isEndAsm(trimmed) {
				inAsm = false
				emit(strings.Repeat(" ", depth*ind) + strings.TrimRight(trimmed, " \t"))
			} else {
				emit(line)
			}
			continue
		case cont:
			cont = strings.HasSuffix(strings.TrimRight(trimmed, " \t"), `\`)
			emit(strings.Repeat(" ", (depth+1)*ind) + strings.TrimRight(trimmed, " \t"))
			continue
		case strings.TrimSpace(line) == "":
			emit("")
			continue
		}
		toks := sbasic.ScanLine(trimmed)
		body := rebuild(trimmed, toks, o.KeywordCase)
		cont = strings.HasSuffix(body, `\`)
		head := 0
		label := false
		if len(toks) >= 2 && toks[0].Kind == sbasic.TokName && toks[1].Kind == sbasic.TokColon {
			label, head = true, 2
		}
		rest := toks[head:]
		kind := classify(rest)
		switch kind {
		case blockClose, blockMid:
			depth = max(depth-1, 0)
		case blockEndSelect:
			depth = max(depth-2, 0)
		}
		pad := depth * ind
		if label {
			pad = 0
		}
		emit(strings.Repeat(" ", pad) + body)
		switch kind {
		case blockOpen, blockMid:
			depth++
		case blockSelect: // the cases one level in, their bodies two
			depth += 2
		}
		if kind == blockAsm {
			inAsm = true
		}
	}
	return []byte(out.String())
}

type blockKind int

const (
	blockNone blockKind = iota
	blockOpen
	blockMid
	blockClose
	blockAsm
	blockSelect    // SELECT CASE: opens two levels
	blockEndSelect // END SELECT: closes them
)

func isKw(t sbasic.Token, w string) bool { return t.Kind == sbasic.TokKeyword && t.Text == w }
func isWd(t sbasic.Token, w string) bool { return t.Kind == sbasic.TokWord && t.Text == w }

// classify says what a statement does to the block depth.
func classify(t []sbasic.Token) blockKind {
	if len(t) == 0 {
		return blockNone
	}
	h := t[0]
	switch {
	case isWd(h, "sub"), isWd(h, "do"), isWd(h, "while"), isWd(h, "proc"), isWd(h, "function"), isWd(h, "repeat"):
		return blockOpen
	case isWd(h, "select"):
		return blockSelect
	case isWd(h, "case"):
		return blockMid
	case isKw(h, "end") && len(t) == 2 && isWd(t[1], "select"):
		return blockEndSelect
	case isWd(h, "until"):
		return blockClose
	case isKw(h, "end") && len(t) == 2 && (isWd(t[1], "proc") || isWd(t[1], "function") || isWd(t[1], "while")):
		return blockClose
	case isWd(h, "asm"):
		return blockAsm
	case isKw(h, "if") && len(t) > 2 && isKw(t[len(t)-1], "then"):
		return blockOpen
	case isKw(h, "for"):
		for _, x := range t {
			if isKw(x, "next") {
				return blockNone
			}
		}
		return blockOpen
	case isWd(h, "else"), isWd(h, "elseif"):
		return blockMid
	case isWd(h, "endif"), isWd(h, "loop"), isWd(h, "wend"), isKw(h, "next"):
		return blockClose
	case isKw(h, "end") && len(t) == 2 && (isKw(t[1], "if") || isKw(t[1], "for") || isWd(t[1], "sub")):
		return blockClose
	}
	return blockNone
}

func isEndAsm(s string) bool {
	f := strings.Fields(strings.ToLower(s))
	return len(f) == 2 && f[0] == "end" && f[1] == "asm"
}

// rebuild writes the line from its tokens: one space where there was blank
// space, keyword case applied, the rest of the line after REM, DATA or a
// comment as it was.
func rebuild(line string, toks []sbasic.Token, kcase string) string {
	var b strings.Builder
	prev := 0
	for i, t := range toks {
		if t.Col < prev || t.End > len(line) || t.Col > t.End {
			return strings.TrimRight(line, " \t") // defensive: keep the line
		}
		if t.Col > prev && i > 0 && strings.TrimSpace(line[prev:t.Col]) == "" {
			b.WriteByte(' ')
		} else if t.Col > prev {
			b.WriteString(line[prev:t.Col])
		}
		src := line[t.Col:t.End]
		if (t.Kind == sbasic.TokKeyword || t.Kind == sbasic.TokWord) && strings.EqualFold(src, t.Text) {
			switch kcase {
			case "upper":
				src = strings.ToUpper(src)
			case "keep":
			default:
				src = strings.ToLower(src)
			}
		}
		b.WriteString(src)
		prev = t.End
		if t.Kind == sbasic.TokComment || t.Kind == sbasic.TokRaw {
			return b.String() + line[prev:]
		}
		if isKw(t, "rem") || isKw(t, "data") {
			return b.String() + line[prev:]
		}
	}
	if prev < len(line) && strings.TrimSpace(line[prev:]) != "" {
		b.WriteString(line[prev:])
	}
	return strings.TrimRight(b.String(), " \t")
}

type rawLine struct{ text, eol string }

func splitKeep(s string) []rawLine {
	var out []rawLine
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, rawLine{s, ""})
			break
		}
		out = append(out, rawLine{s[:i], "\n"})
		s = s[i+1:]
	}
	return out
}

// Basic formats numbered BASIC V2 text (petcat text, .bas): the line number
// is followed by exactly one space and trailing blanks go. Everything else
// stays, because spaces, case and quotes of petcat text all end up in the
// program, and line numbers and their order are never touched. Lines that do
// not start with a number (comments, directives) and lines with an open
// string are left as they are.
func Basic(src []byte) []byte {
	var out strings.Builder
	for _, raw := range splitKeep(string(src)) {
		line, eol := raw.text, raw.eol
		cr := ""
		if strings.HasSuffix(line, "\r") {
			line, cr = line[:len(line)-1], "\r"
		}
		out.WriteString(basicLine(line) + cr + eol)
	}
	return []byte(out.String())
}

func basicLine(line string) string {
	if len(line) > maxBasicLine {
		return line
	}
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	j := i
	for j < len(line) && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	if j == i {
		return line
	}
	num := line[i:j]
	k := j
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	rest := line[k:]
	if strings.Count(rest, `"`)%2 == 0 {
		rest = strings.TrimRight(rest, " \t")
	}
	if rest == "" {
		return num
	}
	return num + " " + rest
}
