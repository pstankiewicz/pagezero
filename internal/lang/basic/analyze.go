package basic

import "pagezero/internal/syntax"

// Reading BASIC for the editor: the pieces of a line (keywords, control
// codes, numbers, variables), the line numbers it jumps to, and a whole
// program's numbered lines with the jumps to each.

// PieceKind is the class of a Piece.
type PieceKind uint8

// Piece kinds.
const (
	PieceKeyword  PieceKind = iota // a word keyword (not an operator); Value is its token
	PieceControl                   // {clr}; Value is the first byte it stands for
	PieceNumber                    // a number
	PieceLineNo                    // the number the line starts with
	PieceVariable                  // a variable name
	PieceOp                        // an operator or separator
)

// Piece is a stretch of a line, in byte columns.
type Piece struct {
	Start, End int
	Kind       PieceKind
	Value      int
}

// Target is a line number written after GOTO, GOSUB, THEN, RUN or LIST.
type Target struct {
	Start, End int // columns in the source line
	Number     int
}

// Line is one source line read for the editor.
type Line struct {
	Number    int // the line number, when HasNumber
	HasNumber bool
	Pieces    []Piece
	Targets   []Target
}

// MaxLineChars is the longest line the editor features read.
const MaxLineChars = 4000

// Crunch reads one line of BASIC text (without its line break). It reads at
// most MaxLineChars bytes; the rest of a longer line is ignored.
func Crunch(text []byte) Line { return CrunchDialect(text, nil) }

// CrunchDialect is Crunch for a dialect (nil is BASIC V2). The value of a
// dialect keyword is its token as $64 in the high byte: $6401 is HIRES.
func CrunchDialect(text []byte, d *Dialect) Line {
	if len(text) > MaxLineChars {
		text = text[:MaxLineChars]
	}
	var l Line
	num, ok, rest := parseLineNumber(text)
	l.Number, l.HasNumber = num, ok
	toks, _ := Lexer{Dialect: d}.Lex(text, 0, nil)
	for _, t := range toks {
		p := Piece{Start: t.Start, End: t.End}
		switch t.Kind {
		case syntax.Keyword:
			k, ok := matchKeywordIn(d, text[t.Start:t.End])
			if !ok {
				continue
			}
			p.Kind, p.Value = PieceKeyword, int(k.tok)
		case syntax.ControlCode:
			if t.End-t.Start < 3 {
				continue
			}
			out, why := ParseControlCode(text[t.Start+1 : t.End-1])
			if why != "" || len(out) == 0 {
				continue
			}
			p.Kind, p.Value = PieceControl, int(out[0])
		case syntax.Number:
			p.Kind = PieceNumber
		case syntax.LineNumber:
			p.Kind = PieceLineNo
		case syntax.Plain:
			p.Kind = PieceVariable
		case syntax.Operator:
			p.Kind = PieceOp
		default:
			continue
		}
		l.Pieces = append(l.Pieces, p)
	}
	if ok {
		var ld lineDiags
		var raw []target
		tokenizeBody(d, nil, rest, len(text)-len(rest), &ld, collectTargets(text, &raw))
		for _, t := range raw {
			l.Targets = append(l.Targets, Target{Start: t.start, End: t.end, Number: t.number})
		}
	}
	return l
}

// PieceAt returns the piece that covers column col (a zero width piece
// covers its own column).
func (l *Line) PieceAt(col int) (Piece, bool) {
	for _, p := range l.Pieces {
		if p.Start <= col && col < max(p.End, p.Start+1) {
			return p, true
		}
	}
	return Piece{}, false
}

// TargetAt returns the jump target that covers column col (its end counts).
func (l *Line) TargetAt(col int, inclusiveEnd bool) (Target, bool) {
	for _, t := range l.Targets {
		if t.Start <= col && (col < t.End || inclusiveEnd && col == t.End) {
			return t, true
		}
	}
	return Target{}, false
}

// KeywordBefore returns the token of the keyword the number at column col
// belongs to: POKE, SYS, WAIT (the first argument) or PEEK( (its argument);
// ok is false when there is none.
func (l *Line) KeywordBefore(text []byte, col int) (token int, ok bool) {
	for i := len(l.Pieces) - 1; i >= 0; i-- {
		p := l.Pieces[i]
		if p.End > col {
			continue
		}
		if p.Kind == PieceOp && p.End-p.Start == 1 && text[p.Start] == '(' {
			continue
		}
		if p.Kind == PieceKeyword {
			return p.Value, true
		}
		return 0, false
	}
	return 0, false
}

// Use is a jump to a line number.
type Use struct {
	Line   int // 0-based source line
	Target Target
}

// ProgramLine is a numbered source line of a Program.
type ProgramLine struct {
	Index  int // 0-based source line
	Number int
	Text   string // the line, trimmed
}

// Program is a BASIC source read for the editor: its numbered lines and the
// jumps to each line number.
type Program struct {
	Lines    []ProgramLine
	Numbered map[int]int   // line number -> 0-based source line (the first one)
	Uses     map[int][]Use // line number -> the jumps to it
	// Lines holds only numbered lines; Count is how many source lines there are.
	Count int
}

// Analyse reads a whole source. The caller bounds its size.
func Analyse(src []byte) *Program { return AnalyseDialect(src, nil) }

// AnalyseDialect is Analyse for a program in a dialect (nil is BASIC V2); a
// #dialect directive in src overrides def.
func AnalyseDialect(src []byte, def *Dialect) *Program {
	d := ResolveDialect(src, def)
	p := &Program{Numbered: map[int]int{}, Uses: map[int][]Use{}}
	idx := 0
	for pos := 0; pos <= len(src); idx++ {
		end := pos
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		text := src[pos:end]
		if len(text) > 0 && !isBlank(text) {
			l := CrunchDialect(text, d)
			if l.HasNumber {
				if _, dup := p.Numbered[l.Number]; !dup {
					p.Numbered[l.Number] = idx
				}
				t := text
				for len(t) > 0 && isCSpace(t[0]) {
					t = t[1:]
				}
				if len(t) > 120 {
					t = t[:120]
				}
				p.Lines = append(p.Lines, ProgramLine{Index: idx, Number: l.Number, Text: string(t)})
				for _, tg := range l.Targets {
					p.Uses[tg.Number] = append(p.Uses[tg.Number], Use{Line: idx, Target: tg})
				}
			}
		}
		if end < len(src) && src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n' {
			end++
		}
		pos = end + 1
	}
	p.Count = idx
	return p
}
