package snippet

import (
	"fmt"
	"slices"
	"strings"
)

// Body syntax, a subset of VS Code's:
//
//	$1  ${1}         a tab stop; the same number is a mirror and is edited together.
//	                 A bare $n is a tab stop only when ONE digit follows the
//	                 dollar sign and no hex digit comes after it: $1, $0, "$1,x"
//	                 are stops; $0400, $20, $1A, $D020 are text (hex addresses).
//	                 ${12} works for any number, so stops of 10 and more need braces.
//	${1:default}     a tab stop with default text
//	${1|a,b,c|}      a tab stop with choices; the first one is inserted
//	$0               where the caret ends up (the end of the body by default)
//	$$               a dollar sign
//	\$ \\ \}         escapes (inside ${1|...|} also \, and \|)
//
// A "$" that is followed by anything else is an ordinary dollar sign, so
// C64 hex such as "$d020", "$0400" and "$20" needs no escape.

// Body limits.
const (
	MaxBody      = 16 << 10 // bytes of a body
	MaxStopNum   = 999
	MaxPlaceRefs = 256 // tab stop references in one body
)

// Range is a part of Template.Text: bytes [Start, End).
type Range struct{ Start, End int }

// Stop is one tab stop: every place the number occurs.
type Stop struct {
	N       int
	Ranges  []Range  // ascending; more than one means mirrors
	Choices []string // the choices, empty for none
}

// Template is a parsed body. Text has no markup (and LF line ends); Stops are
// in tab order (1, 2, ... then the final stop 0, which is always there).
type Template struct {
	Text  string
	Stops []Stop
	// Body is the source the template was parsed from (a keyboard macro
	// keeps it to insert the snippet again).
	Body string
}

// ErrBody is the type of errors of ParseBody; Col is the 1-based byte column
// of the mistake in the line of the body that has it.
type ErrBody struct {
	Line, Col int
	// Code names the mistake for the UI (too_long, number, many,
	// expect_number, missing_brace, missing_choice_end, nested, choice_end,
	// after_number); Msg is the English text.
	Code string
	Msg  string
}

func (e *ErrBody) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, e.Msg) }

// part is a piece of a body while it is parsed: text, or a reference to a
// tab stop with its default.
type part struct {
	text    string
	n       int // tab stop number; -1 for text
	def     string
	choices []string
}

// ParseBody reads a body. It is one linear scan.
func ParseBody(body string) (*Template, error) {
	if len(body) > MaxBody {
		return nil, &ErrBody{Line: 1, Col: 1, Code: "too_long", Msg: "the body is too long"}
	}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	p := bodyParser{src: body}
	if err := p.run(); err != nil {
		return nil, err
	}
	t := p.build()
	t.Body = body
	return t, nil
}

type bodyParser struct {
	src   string
	pos   int
	parts []part
	buf   []byte // pending text
	refs  int
}

func (p *bodyParser) fail(at int, code, msg string) error {
	line, col := 1, 1
	for i := 0; i < at && i < len(p.src); i++ {
		if p.src[i] == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return &ErrBody{Line: line, Col: col, Code: code, Msg: msg}
}

func (p *bodyParser) flush() {
	if len(p.buf) > 0 {
		p.parts = append(p.parts, part{text: string(p.buf), n: -1})
		p.buf = p.buf[:0]
	}
}

func (p *bodyParser) run() error {
	s := p.src
	for p.pos < len(s) {
		c := s[p.pos]
		switch {
		case c == '\\' && p.pos+1 < len(s) && (s[p.pos+1] == '$' || s[p.pos+1] == '\\' || s[p.pos+1] == '}'):
			p.buf = append(p.buf, s[p.pos+1])
			p.pos += 2
		case c == '$' && p.pos+1 < len(s) && s[p.pos+1] == '$':
			p.buf = append(p.buf, '$')
			p.pos += 2
		case c == '$' && p.pos+1 < len(s) && isDigit(s[p.pos+1]) && (p.pos+2 >= len(s) || !isHex(s[p.pos+2])):
			start := p.pos
			p.pos++
			n, err := p.number(start)
			if err != nil {
				return err
			}
			if err := p.ref(start, part{n: n}); err != nil {
				return err
			}
		case c == '$' && p.pos+1 < len(s) && s[p.pos+1] == '{':
			if err := p.braced(); err != nil {
				return err
			}
		default:
			p.buf = append(p.buf, c)
			p.pos++
		}
	}
	p.flush()
	return nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// number reads the digits at pos.
func (p *bodyParser) number(start int) (int, error) {
	n := 0
	for p.pos < len(p.src) && isDigit(p.src[p.pos]) {
		n = n*10 + int(p.src[p.pos]-'0')
		p.pos++
		if n > MaxStopNum {
			return 0, p.fail(start, "number", fmt.Sprintf("tab stop number over %d ", MaxStopNum))
		}
	}
	return n, nil
}

func (p *bodyParser) ref(at int, pt part) error {
	p.refs++
	if p.refs > MaxPlaceRefs {
		return p.fail(at, "many", "too many tab stops")
	}
	p.flush()
	p.parts = append(p.parts, pt)
	return nil
}

// braced reads ${n}, ${n:text} and ${n|a,b|}; pos is at the "$".
func (p *bodyParser) braced() error {
	s := p.src
	start := p.pos
	p.pos += 2
	if p.pos >= len(s) || !isDigit(s[p.pos]) {
		return p.fail(start, "expect_number", "expected a tab stop number after ${")
	}
	n, err := p.number(start)
	if err != nil {
		return err
	}
	if p.pos >= len(s) {
		return p.fail(start, "missing_brace", "missing } at the end of the body")
	}
	switch s[p.pos] {
	case '}':
		p.pos++
		return p.ref(start, part{n: n})
	case ':':
		p.pos++
		var def []byte
		for {
			if p.pos >= len(s) {
				return p.fail(start, "missing_brace", "missing } at the end of the body")
			}
			c := s[p.pos]
			switch {
			case c == '}':
				p.pos++
				return p.ref(start, part{n: n, def: string(def)})
			case c == '\\' && p.pos+1 < len(s) && (s[p.pos+1] == '$' || s[p.pos+1] == '\\' || s[p.pos+1] == '}'):
				def = append(def, s[p.pos+1])
				p.pos += 2
			case c == '$' && p.pos+1 < len(s) && s[p.pos+1] == '$':
				def = append(def, '$')
				p.pos += 2
			case c == '$' && p.pos+1 < len(s) && (isDigit(s[p.pos+1]) || s[p.pos+1] == '{'):
				return p.fail(p.pos, "nested", "a tab stop inside a default is not supported")
			default:
				def = append(def, c)
				p.pos++
			}
		}
	case '|':
		p.pos++
		var choices []string
		var cur []byte
		for {
			if p.pos >= len(s) {
				return p.fail(start, "missing_choice_end", "missing |} at the end of the body")
			}
			c := s[p.pos]
			switch {
			case c == '|' && p.pos+1 < len(s) && s[p.pos+1] == '}':
				p.pos += 2
				choices = append(choices, string(cur))
				return p.ref(start, part{n: n, def: choices[0], choices: choices})
			case c == '|':
				return p.fail(p.pos, "choice_end", "expected |} to end the choices")
			case c == ',':
				choices = append(choices, string(cur))
				cur = cur[:0]
				p.pos++
			case c == '\\' && p.pos+1 < len(s) && strings.IndexByte("$\\},|", s[p.pos+1]) >= 0:
				cur = append(cur, s[p.pos+1])
				p.pos += 2
			case c == '$' && p.pos+1 < len(s) && s[p.pos+1] == '$':
				cur = append(cur, '$')
				p.pos += 2
			default:
				cur = append(cur, c)
				p.pos++
			}
		}
	}
	return p.fail(p.pos, "after_number", "expected }, : or | after the tab stop number")
}

// build lays the text out: every place of a tab stop gets the first default
// that the body gives that number.
func (p *bodyParser) build() *Template {
	def := map[int]*part{}
	for i := range p.parts {
		pt := &p.parts[i]
		if pt.n < 0 {
			continue
		}
		if d, ok := def[pt.n]; !ok || (d.def == "" && len(d.choices) == 0 && (pt.def != "" || len(pt.choices) > 0)) {
			def[pt.n] = pt
		}
	}
	var sb strings.Builder
	at := map[int]*Stop{}
	var order []int
	for _, pt := range p.parts {
		if pt.n < 0 {
			sb.WriteString(pt.text)
			continue
		}
		d := def[pt.n]
		st := at[pt.n]
		if st == nil {
			st = &Stop{N: pt.n, Choices: d.choices}
			at[pt.n] = st
			order = append(order, pt.n)
		}
		start := sb.Len()
		sb.WriteString(d.def)
		st.Ranges = append(st.Ranges, Range{start, sb.Len()})
	}
	t := &Template{Text: sb.String()}
	// Tab order: 1, 2, ... ascending, then the final stop.
	nums := make([]int, 0, len(order))
	for _, n := range order {
		if n != 0 {
			nums = append(nums, n)
		}
	}
	slices.Sort(nums)
	for _, n := range nums {
		t.Stops = append(t.Stops, *at[n])
	}
	if z := at[0]; z != nil {
		t.Stops = append(t.Stops, *z)
	} else {
		t.Stops = append(t.Stops, Stop{N: 0, Ranges: []Range{{len(t.Text), len(t.Text)}}})
	}
	return t
}

// Preview is the body as one short line for a list: line breaks as " / ",
// the markup removed, at most max runes (a cut ends with an ellipsis).
func (t *Template) Preview(max int) string {
	s := strings.TrimRight(t.Text, "\n")
	s = strings.ReplaceAll(s, "\n", " / ")
	s = strings.ReplaceAll(s, "\t", " ")
	r := []rune(s)
	if max > 0 && len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
