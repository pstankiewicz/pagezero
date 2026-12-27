// Package basiccost measures what BASIC code costs, line by line.
//
// The static cost needs no run: the bytes a stored BASIC line takes in
// memory (link pointer, line number, tokenized text and the terminating
// zero), the characters LIST shows for it (the screen editor takes 80 on the
// C64, which matters when the program is typed in) and its keyword tokens.
// It is given for every line of a numbered BASIC file (.bas and the dialect
// files) and, through the compiler's line map, for every line of a
// structured BASIC file (.sbas), where one source line may be part of a
// BASIC line or go into several.
//
// The measured cost comes from a run: the CPU cycles spent on each BASIC
// line, how often the line was started and its share of the time (see
// Profile). Everything here is linear in the size of the program.
package basiccost

import (
	"sort"
	"strings"

	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

// Part is what one source line adds to a BASIC line.
type Part struct {
	File    string `json:"file"`
	Line    int    `json:"line"` // 1-based
	Bytes   int    `json:"bytes"`
	ListLen int    `json:"list_length"`
	Tokens  int    `json:"tokens"`
}

// Line is the static cost of one stored BASIC line.
type Line struct {
	Number  int    `json:"basic_line"`
	Addr    int    `json:"address"`
	Bytes   int    `json:"bytes"`       // link, number, text and the zero
	ListLen int    `json:"list_length"` // what LIST shows: the number, a space, the text
	Tokens  int    `json:"tokens"`
	Over    bool   `json:"over_screen_line,omitempty"`
	Parts   []Part `json:"source,omitempty"` // structured BASIC: the source lines in it
	// Back is the worst jump back (GOTO, GOSUB or THEN to a line at or
	// below this one) in the line, nil when it has none. BASIC V2 finds its
	// target by searching from the first line of the program, every time.
	Back *BackJump `json:"back_jump,omitempty"`
}

// BackJump is the search a jump back costs in BASIC V2: it looks at every
// line from the start of the program to the target (see
// basic.ScanLineCycles for the cycles of one step).
type BackJump struct {
	To     int `json:"to_line"`       // the BASIC line number jumped to
	Lines  int `json:"lines_scanned"` // lines looked at, the target included
	Cycles int `json:"cycles"`        // about, per jump
}

// Total is the cost of the whole program.
type Total struct {
	Lines int `json:"lines"`
	// Bytes is the program in memory: every line and the two zero bytes
	// that end it (the PRG file adds its two-byte load address).
	Bytes    int `json:"bytes"`
	Start    int `json:"start"` // load address
	End      int `json:"end"`   // first address after the program
	Tokens   int `json:"tokens"`
	ListOver int `json:"lines_over_screen_line"`
}

// Cell is what the editor shows for one source line. The line header (five
// bytes: link, number, zero) and the "number and space" of LIST belong to
// the source line that starts the BASIC line, so the cells of a file add up
// to the program.
type Cell struct {
	OK bool
	// Basic is the BASIC line number of the first BASIC line the source
	// line goes into, Addr its address, Lines how many BASIC lines it goes
	// into (1 for a .bas file).
	Basic, Addr, Lines int
	// What this source line adds.
	Bytes, ListLen, Tokens int
	// First says the source line starts its first BASIC line; a source
	// line that is not first continues a BASIC line another source line
	// started.
	First bool
	// Shared is the number of other source lines in its BASIC lines.
	Shared int
	// Back is the jump back of the first BASIC line, when it has one.
	Back *BackJump
	// The whole first BASIC line.
	LineBytes, LineListLen, LineTokens int
	// Over says a BASIC line it goes into is longer than the screen line.
	Over bool

	from, to int32 // the BASIC lines, indexes into Static.Lines
}

// Static is the static cost of a program.
type Static struct {
	Lines  []Line
	Total  Total
	Screen int // the screen line limit of the machine (80 on the C64)
	// Subs are the SUB, PROC and FUNCTION blocks of a structured BASIC
	// program, in source order (none for numbered BASIC).
	Subs []Sub

	// SourceName maps a BASIC variable name back to the long name of the
	// source ("sc$" -> "score$"); nil for numbered BASIC.
	SourceName func(short string) (string, bool)

	cells map[string][]Cell // by file key, index = 0-based source line
	keys  map[string]string // file key -> the file as given
	byNum map[int]int       // BASIC line number -> index in Lines
}

// Sub is a SUB, PROC or FUNCTION block: its name and the source lines it
// spans (1-based, both ends included).
type Sub struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // "sub", "proc" or "function"
	File string `json:"file"`
	Line int    `json:"line"`
	End  int    `json:"end_line"`
}

// fileKey folds the slashes and the letter case of a path: projects live on
// case-insensitive file systems too.
func fileKey(f string) string { return strings.ToLower(strings.ReplaceAll(f, `\`, "/")) }

// maxCellLines bounds the source line numbers a Static keeps per file.
const maxCellLines = 1 << 20

// FromBAS is the static cost of a numbered BASIC file: src is its petcat
// text, file the name its cells are kept under, d the dialect (nil: BASIC
// V2; a #dialect line in the source wins), load the load address (0: the
// dialect's machine's start of BASIC).
func FromBAS(src []byte, file string, d *basic.Dialect, load uint16) *Static {
	d = basic.ResolveDialect(src, d)
	if load == 0 {
		load = d.LoadAddress()
	}
	prg, infos, _ := basic.Tokenize(src, basic.Options{LoadAddress: load, Dialect: d})
	st := &Static{Screen: d.ScreenLine(), cells: map[string][]Cell{}, keys: map[string]string{}}
	st.Lines = make([]Line, 0, len(infos))
	var bodies [][]byte
	for _, in := range infos {
		bodies = append(bodies, lineBody(d, prg, load, in))
		st.Lines = append(st.Lines, Line{Number: in.Number, Addr: int(in.Address), Bytes: in.Size, ListLen: in.ListLen, Tokens: in.Tokens,
			Parts: []Part{{File: file, Line: in.SourceLine + 1, Bytes: in.Size, ListLen: in.ListLen, Tokens: in.Tokens}}})
	}
	st.finish(int(load), bodies)
	return st
}

// FromSBAS is the static cost of a compiled structured BASIC program. load
// is the load address the build used (0: the dialect's start of BASIC) and
// rel names a source file of the compiler's for the cells (the
// project-relative path); a file rel refuses is left out.
func FromSBAS(res *sbasic.Result, load uint16, rel func(file string) (string, bool)) *Static {
	d := res.Dialect
	if load == 0 {
		load = d.LoadAddress()
	}
	prg, infos, _ := basic.Tokenize([]byte(res.Text), basic.Options{LoadAddress: load, Dialect: d})
	var bodies [][]byte
	st := &Static{Screen: d.ScreenLine(), cells: map[string][]Cell{}, keys: map[string]string{}, SourceName: res.SourceName}
	byNum := make(map[int]int, len(infos))
	for i, in := range infos {
		if _, dup := byNum[in.Number]; !dup {
			byNum[in.Number] = i
		}
	}
	names := map[string]string{}
	name := func(f string) (string, bool) {
		if n, ok := names[f]; ok {
			return n, n != ""
		}
		n, ok := rel(f)
		if !ok {
			n = ""
		}
		names[f] = n
		return n, ok
	}
	st.Lines = make([]Line, 0, len(res.Lines))
	for _, l := range res.Lines {
		i, ok := byNum[l.Number]
		if !ok {
			continue // a line the tokenizer dropped (no text)
		}
		in := infos[i]
		ln := Line{Number: in.Number, Addr: int(in.Address), Bytes: in.Size, ListLen: in.ListLen, Tokens: in.Tokens}
		text, lead := trimLead(l.Text)
		prev := 0
		for k, p := range l.Parts {
			// The parts tile the text: a part runs from the end of the one
			// before (the ':' between them is the later one's) to its end,
			// and the last one to the end of the line.
			end := min(max(p.End-lead, prev), len(text))
			if k == len(l.Parts)-1 {
				end = len(text)
			}
			b, c, t := basic.SpanCost(d, []byte(text), prev, end)
			prev = end
			f, ok := name(p.File)
			if !ok {
				continue
			}
			if k == 0 {
				b += basic.LineHeader
				c += len(itoa(in.Number)) + 1
			}
			// Two parts of one source line in one BASIC line are one part.
			if n := len(ln.Parts); n > 0 && ln.Parts[n-1].File == f && ln.Parts[n-1].Line == p.Line {
				q := &ln.Parts[n-1]
				q.Bytes, q.ListLen, q.Tokens = q.Bytes+b, q.ListLen+c, q.Tokens+t
				continue
			}
			ln.Parts = append(ln.Parts, Part{File: f, Line: p.Line, Bytes: b, ListLen: c, Tokens: t})
		}
		st.Lines = append(st.Lines, ln)
		bodies = append(bodies, lineBody(d, prg, load, in))
	}
	for _, sb := range res.Subs {
		f, ok := name(sb.File)
		if !ok || sb.Line <= 0 {
			continue
		}
		end := sb.End
		if end < sb.Line {
			end = sb.Line
		}
		st.Subs = append(st.Subs, Sub{Name: sb.Name, Kind: sb.Kind, File: f, Line: sb.Line, End: end})
	}
	sort.Slice(st.Subs, func(i, j int) bool {
		a, b := st.Subs[i], st.Subs[j]
		if ka, kb := fileKey(a.File), fileKey(b.File); ka != kb {
			return ka < kb
		}
		return a.Line < b.Line
	})
	st.finish(int(load), bodies)
	return st
}

// lineBody is the tokenized text of a stored line (after its link and
// number, before its zero), or nil for a dialect other than BASIC V2, whose
// two-byte tokens a byte scan would misread, or when the program is not
// there.
func lineBody(d *basic.Dialect, prg []byte, load uint16, in basic.LineInfo) []byte {
	if !d.IsV2() || in.Size < basic.LineHeader {
		return nil
	}
	off := 2 + int(in.Address) - int(load)
	if off < 2 || off+in.Size > len(prg) {
		return nil
	}
	return prg[off+4 : off+in.Size-1]
}

// backJumps finds, for every line, its worst jump back. bodies is parallel
// to Lines. BASIC V2 looks up the target of a GOTO, GOSUB or THEN below (or
// at) the running line by following the line links from the first line of
// the program, so the search costs basic.ScanLineCycles for each line up to
// and including the target. A jump forward starts at the running line and is
// not counted. The work is linear in the size of the program.
func (st *Static) backJumps(bodies [][]byte) {
	for i := range st.Lines {
		if i >= len(bodies) || bodies[i] == nil {
			continue
		}
		for _, to := range basic.JumpTargets(bodies[i]) {
			j, ok := st.byNum[to]
			if !ok || to > st.Lines[i].Number {
				continue
			}
			n := basic.BackJumpLines(j)
			if b := st.Lines[i].Back; b == nil || n > b.Lines {
				st.Lines[i].Back = &BackJump{To: to, Lines: n, Cycles: basic.ScanCycles(n)}
			}
		}
	}
}

// trimLead drops the blanks Tokenize skips after the line number.
func trimLead(s string) (string, int) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[i:], i
}

// finish adds the totals and builds the cells.
func (st *Static) finish(load int, bodies [][]byte) {
	st.Total = Total{Lines: len(st.Lines), Start: load, Bytes: 2}
	for i := range st.Lines {
		l := &st.Lines[i]
		l.Over = st.Screen > 0 && l.ListLen > st.Screen
		st.Total.Bytes += l.Bytes
		st.Total.Tokens += l.Tokens
		if l.Over {
			st.Total.ListOver++
		}
	}
	st.Total.End = load + st.Total.Bytes
	st.byNum = make(map[int]int, len(st.Lines))
	for i, l := range st.Lines {
		if _, dup := st.byNum[l.Number]; !dup {
			st.byNum[l.Number] = i
		}
	}
	st.backJumps(bodies)
	for i := range st.Lines {
		l := &st.Lines[i]
		for k, p := range l.Parts {
			if p.Line < 1 || p.Line > maxCellLines {
				continue
			}
			key := fileKey(p.File)
			cs := st.cells[key]
			if _, ok := st.keys[key]; !ok {
				st.keys[key] = p.File
			}
			if p.Line > len(cs) {
				cs = append(cs, make([]Cell, p.Line-len(cs))...)
				st.cells[key] = cs
			}
			c := &cs[p.Line-1]
			if !c.OK {
				*c = Cell{OK: true, Basic: l.Number, Addr: l.Addr, First: k == 0, Back: l.Back, LineBytes: l.Bytes, LineListLen: l.ListLen,
					LineTokens: l.Tokens, from: int32(i), to: int32(i)}
			}
			if c.to != int32(i) || c.Lines == 0 {
				c.Lines++
			}
			c.to = int32(i)
			c.Bytes += p.Bytes
			c.ListLen += p.ListLen
			c.Tokens += p.Tokens
			c.Shared = max(c.Shared, len(l.Parts)-1)
			c.Over = c.Over || l.Over
		}
	}
}

// Cell returns the cost of a 0-based source line of a file; the zero Cell
// for a line that has no code.
func (st *Static) Cell(file string, line int) Cell {
	if st == nil || line < 0 {
		return Cell{}
	}
	cs := st.cells[fileKey(file)]
	if line >= len(cs) {
		return Cell{}
	}
	return cs[line]
}

// Has reports whether the program has code from the file.
func (st *Static) Has(file string) bool {
	if st == nil {
		return false
	}
	_, ok := st.cells[fileKey(file)]
	return ok
}

// LineIndex finds a BASIC line by number: its index in Lines (the first
// one of a number that is there twice).
func (st *Static) LineIndex(number int) (int, bool) {
	if st == nil {
		return 0, false
	}
	i, ok := st.byNum[number]
	return i, ok
}

// SourceOf is the first source line of a BASIC line: its file and 1-based
// line.
func (st *Static) SourceOf(number int) (string, int, bool) {
	i, ok := st.LineIndex(number)
	if !ok || len(st.Lines[i].Parts) == 0 {
		return "", 0, false
	}
	p := st.Lines[i].Parts[0]
	return p.File, p.Line, true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
