package encyclopedia

import (
	"strings"
)

// The text of a section is a small markup, read line by line:
//
//	### Title           a subheading (a step of the walkthrough)
//	- item              a bullet (continued on the next lines until a blank one)
//	@code 02            the main source of step 02 as a code block
//	@code 02 src/x.asm  another file of step 02 as a code block
//	@shot 02            the screenshot of step 02
//	(anything else)     a paragraph; lines until a blank one are joined
//
// Inside paragraphs and bullets, [[id]] links to another entry (shown with
// its title) and `code` marks code (the backticks are dropped).

// Kind is the kind of a Block.
type Kind uint8

const (
	KindSection   Kind = iota // a section heading; Text is the section name ("idea", "evolution", ...)
	KindHeading               // a subheading; Text is the heading
	KindPara                  // a paragraph; Spans
	KindBullet                // a bullet item; Spans
	KindCode                  // a code block of a step; Step and Text (the code)
	KindShot                  // a screenshot of a step; Step
	KindEvolution             // the evolution table; the rows are Entry.Evolution
)

// Span is a piece of a paragraph: plain text, code or a link.
type Span struct {
	Text string
	Link string // the ID of the linked entry, "" for plain text
	Code bool
}

// Block is a piece of an entry ready to be laid out.
type Block struct {
	Kind  Kind
	Text  string
	Spans []Span
	Step  string
	File  string // code blocks: the step's file shown, MainFile by default
}

// Blocks lays an entry out as blocks in lang: the summary, every section in
// its order, the evolution table (when the entry has one), the references
// and the related entries. title gives the title of a linked entry.
func (e *Entry) Blocks(lang string, title func(id string) string) []Block {
	var out []Block
	out = append(out, Block{Kind: KindPara, Spans: Spans(e.Summary.In(lang), title)})
	for _, sec := range Sections {
		if sec == "pitfalls" && len(e.Evolution) > 0 {
			out = append(out, Block{Kind: KindSection, Text: "evolution"}, Block{Kind: KindEvolution})
		}
		out = append(out, Block{Kind: KindSection, Text: sec})
		out = append(out, parseMarkup(e, e.Text[sec].In(lang), title)...)
	}
	if len(e.Refs) > 0 {
		out = append(out, Block{Kind: KindSection, Text: "refs"})
		for _, r := range e.Refs {
			out = append(out, Block{Kind: KindBullet, Spans: Spans(r, title)})
		}
	}
	if len(e.Related) > 0 {
		out = append(out, Block{Kind: KindSection, Text: "related"})
		for _, id := range e.Related {
			out = append(out, Block{Kind: KindBullet, Spans: []Span{{Text: title(id), Link: id}}})
		}
	}
	return out
}

// parseMarkup turns the text of a section into blocks.
func parseMarkup(e *Entry, text string, title func(string) string) []Block {
	var out []Block
	var para []string
	bullet := false
	flush := func() {
		if len(para) > 0 {
			k := KindPara
			if bullet {
				k = KindBullet
			}
			out = append(out, Block{Kind: k, Spans: Spans(strings.Join(para, " "), title)})
		}
		para, bullet = nil, false
	}
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case t == "":
			flush()
		case strings.HasPrefix(t, "### "):
			flush()
			out = append(out, Block{Kind: KindHeading, Text: strings.TrimSpace(t[4:])})
		case strings.HasPrefix(t, "- "):
			flush()
			bullet = true
			para = append(para, strings.TrimSpace(t[2:]))
		case strings.HasPrefix(t, "@code "), strings.HasPrefix(t, "@shot "):
			flush()
			id := strings.TrimSpace(t[6:])
			if strings.HasPrefix(t, "@code") {
				id, file := codeRef(id)
				out = append(out, Block{Kind: KindCode, Step: id, File: file, Text: e.CodeOf(id, file)})
			} else {
				out = append(out, Block{Kind: KindShot, Step: id})
			}
		default:
			para = append(para, t)
		}
	}
	flush()
	return out
}

// Spans splits a paragraph into plain text, `code` and [[id]] links.
func Spans(s string, title func(string) string) []Span {
	var out []Span
	var b strings.Builder
	code := false
	noClose := false // no "]]" is left: no later "[[" can be a link (keeps it linear)
	emit := func() {
		if b.Len() > 0 {
			out = append(out, Span{Text: b.String(), Code: code})
			b.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '`':
			emit()
			code = !code
		case !code && !noClose && strings.HasPrefix(s[i:], "[["):
			end := strings.Index(s[i+2:], "]]")
			if end < 0 {
				noClose = true
				b.WriteByte(s[i])
				continue
			}
			id := s[i+2 : i+2+end]
			emit()
			t := id
			if title != nil {
				if tt := title(id); tt != "" {
					t = tt
				}
			}
			out = append(out, Span{Text: t, Link: id})
			i += end + 3
		default:
			b.WriteByte(s[i])
		}
	}
	emit()
	return out
}

// Links lists the [[id]] links of a text, in order.
func Links(s string) []string {
	var out []string
	for {
		i := strings.Index(s, "[[")
		if i < 0 {
			return out
		}
		s = s[i+2:]
		j := strings.Index(s, "]]")
		if j < 0 {
			return out
		}
		out = append(out, s[:j])
		s = s[j+2:]
	}
}

// codeRef splits the argument of @code into the step and the file, which
// is MainFile when the line names none.
func codeRef(v string) (step, file string) {
	step, file, _ = strings.Cut(strings.TrimSpace(v), " ")
	if file = strings.TrimSpace(file); file == "" {
		file = MainFile
	}
	return step, file
}

// directives lists the steps (and files) a text names in @code lines and
// the steps it names in @shot lines.
func directives(s string) (code [][2]string, shot []string) {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(t, "@code "); ok {
			step, file := codeRef(v)
			code = append(code, [2]string{step, file})
		} else if v, ok := strings.CutPrefix(t, "@shot "); ok {
			shot = append(shot, strings.TrimSpace(v))
		}
	}
	return code, shot
}

// regionMark reports whether a source line is a region marker "; [name]" or
// "; [/name]", and which.
func regionMark(line string) (name string, end, ok bool) {
	t := strings.TrimSpace(line)
	t, ok = strings.CutPrefix(t, ";")
	if !ok {
		return "", false, false
	}
	t = strings.TrimSpace(t)
	if len(t) < 3 || t[0] != '[' || t[len(t)-1] != ']' {
		return "", false, false
	}
	t = t[1 : len(t)-1]
	if strings.HasPrefix(t, "/") {
		t, end = t[1:], true
	}
	if !isID(t) {
		return "", false, false
	}
	return t, end, true
}

// Code returns the main source of a step as a code block shows it and
// "Insert at cursor" pastes it: the file without its region marker lines.
// It is "" for a step that does not exist.
func (e *Entry) Code(step string) string {
	return e.CodeOf(step, MainFile)
}

// CodeOf is Code for any file of the step.
func (e *Entry) CodeOf(step, file string) string {
	s := e.Step(step)
	if s == nil {
		return ""
	}
	src, ok := s.File(file)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(string(src), "\n") {
		if _, _, mark := regionMark(line); mark {
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}

// Region returns the 1-based lines of the main source of a step that lie
// between the markers "; [name]" and "; [/name]" (the markers excluded).
func (e *Entry) Region(step, name string) (first, last int, ok bool) {
	s := e.Step(step)
	if s == nil {
		return 0, 0, false
	}
	src, _ := s.File(MainFile)
	start := 0
	for i, line := range strings.Split(string(src), "\n") {
		n, end, mark := regionMark(line)
		if !mark || n != name {
			continue
		}
		if !end {
			start = i + 2
		} else if start > 0 {
			return start, i, true
		}
	}
	return 0, 0, false
}
