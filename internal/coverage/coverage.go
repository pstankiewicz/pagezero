// Package coverage ties the instructions that ran (from VICE's profiler) to
// the source lines of the build, and reports which lines ran: per line, per
// file and in total, as text and as LCOV.
//
// A line is code when the debug information gives it addresses that are not
// marked as data, that are not BASIC (the BASIC interpreter runs, not the
// program's bytes) and, when the source is known, whose text is not a data
// directive. A code line ran when any instruction inside its addresses ran.
// Everything is linear in the size of the address map (at most 64 K
// addresses).
package coverage

import (
	"fmt"
	"io"
	"math/bits"
	"sort"
	"strings"

	"pagezero/internal/debuginfo"
)

// Limits.
const (
	// MaxFiles and MaxLinesPerFile bound a report.
	MaxFiles        = 4096
	MaxLinesPerFile = 1 << 20
)

// State is what a source line is, for the gutter.
type State uint8

const (
	// NoCode: the line has no code (or is data): nothing is drawn.
	NoCode State = iota
	// Executed: some instruction of the line ran.
	Executed
	// Missed: the line has code and none of it ran.
	Missed
)

// Line is a code line.
type Line struct {
	Line int // 1-based
	// Hits is the highest execution count of an instruction of the line
	// (0 when it never ran).
	Hits uint64
}

// File is the coverage of one source file.
type File struct {
	Path     string // project-relative, slash separated
	Lines    []Line // code lines, in line order
	Executed int
}

// Percent is the share of the code lines that ran, from 0 to 100 (100 for a
// file without code).
func (f *File) Percent() float64 { return percent(f.Executed, len(f.Lines)) }

// Report is the coverage of a build.
type Report struct {
	Files []File // in path order
	// Truncated is set when the report hit a limit: the percentages may be
	// off.
	Truncated bool

	idx map[string]int
}

// Total gives the code lines and the executed ones over all files.
func (r *Report) Total() (code, executed int) {
	for i := range r.Files {
		code += len(r.Files[i].Lines)
		executed += r.Files[i].Executed
	}
	return
}

// Percent is the total share of the code lines that ran.
func (r *Report) Percent() float64 { c, e := r.Total(); return percent(e, c) }

func percent(e, c int) float64 {
	if c == 0 {
		return 100
	}
	return 100 * float64(e) / float64(c)
}

// StateOf gives the state of a 1-based line of a project-relative file.
func (r *Report) StateOf(file string, line int) State {
	if r == nil {
		return NoCode
	}
	i, ok := r.idx[strings.ReplaceAll(file, `\`, "/")]
	if !ok {
		return NoCode
	}
	ls := r.Files[i].Lines
	j := sort.Search(len(ls), func(k int) bool { return ls[k].Line >= line })
	if j == len(ls) || ls[j].Line != line {
		return NoCode
	}
	if ls[j].Hits > 0 {
		return Executed
	}
	return Missed
}

// Ran is one instruction that ran: its address and how often.
type Ran struct {
	Addr  uint16
	Count uint64
}

// Options of [Compute].
type Options struct {
	// Source, when set, gives the lines of a project-relative file (nil when
	// unknown); lines that are data directives are not code. Called once per
	// file.
	Source func(file string) []string
}

// Compute builds the report. info may be nil (an empty report).
func Compute(info *debuginfo.Info, ran []Ran, o Options) *Report {
	r := &Report{idx: map[string]int{}}
	if info == nil {
		return r
	}
	counts := make([]uint64, 1<<16)
	for _, e := range ran {
		counts[e.Addr] += e.Count
	}
	rmq := newRangeMax(counts)
	type acc struct {
		path  string
		lines map[int]uint64
		skip  map[int]bool
	}
	fileIdx := map[string]int{}
	var files []*acc
	srcs := map[string][]string{}
	isData := func(path string, line int) bool {
		if o.Source == nil {
			return false
		}
		ls, ok := srcs[path]
		if !ok {
			ls = o.Source(path)
			srcs[path] = ls
		}
		return line >= 1 && line <= len(ls) && IsDataDirective(ls[line-1])
	}
	for _, lr := range info.LineRanges() {
		if lr.Data || lr.Basic != 0 {
			continue
		}
		path := strings.ReplaceAll(lr.File, `\`, "/")
		fi, ok := fileIdx[path]
		if !ok {
			if len(files) >= MaxFiles {
				r.Truncated = true
				continue
			}
			fi = len(files)
			fileIdx[path] = fi
			files = append(files, &acc{path: path, lines: map[int]uint64{}, skip: map[int]bool{}})
		}
		a := files[fi]
		if a.skip[lr.Line] {
			continue
		}
		if _, seen := a.lines[lr.Line]; !seen {
			if len(a.lines) >= MaxLinesPerFile {
				r.Truncated = true
				continue
			}
			if isData(path, lr.Line) {
				a.skip[lr.Line] = true
				continue
			}
			a.lines[lr.Line] = 0
		}
		if c := rmq.max(int(lr.Start), int(lr.End)); c > a.lines[lr.Line] {
			a.lines[lr.Line] = c
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	for _, a := range files {
		if len(a.lines) == 0 {
			continue
		}
		f := File{Path: a.path}
		for n, h := range a.lines {
			f.Lines = append(f.Lines, Line{Line: n, Hits: h})
			if h > 0 {
				f.Executed++
			}
		}
		sort.Slice(f.Lines, func(i, j int) bool { return f.Lines[i].Line < f.Lines[j].Line })
		r.idx[f.Path] = len(r.Files)
		r.Files = append(r.Files, f)
	}
	return r
}

// rangeMax answers "largest count in [start, end)" in O(log n) after a build
// that is linear in the address space, so a debug info with many large line
// ranges costs ranges times log, not ranges times span. It keeps only the
// addresses that ran, in a sparse table.
type rangeMax struct {
	addrs []int      // addresses with a count, ascending
	table [][]uint64 // table[k][i] = max of 2^k counts from i
}

func newRangeMax(counts []uint64) *rangeMax {
	m := &rangeMax{}
	var base []uint64
	for a, c := range counts {
		if c > 0 {
			m.addrs = append(m.addrs, a)
			base = append(base, c)
		}
	}
	if len(base) == 0 {
		return m
	}
	m.table = append(m.table, base)
	for k := 1; 1<<k <= len(base); k++ {
		prev := m.table[k-1]
		cur := make([]uint64, len(base)-(1<<k)+1)
		for i := range cur {
			cur[i] = max(prev[i], prev[i+1<<(k-1)])
		}
		m.table = append(m.table, cur)
	}
	return m
}

// max returns the largest count of the addresses start <= a < end.
func (m *rangeMax) max(start, end int) uint64 {
	if len(m.addrs) == 0 || end <= start {
		return 0
	}
	lo := sort.SearchInts(m.addrs, start)
	hi := sort.SearchInts(m.addrs, end) // exclusive
	n := hi - lo
	if n <= 0 {
		return 0
	}
	k := bits.Len(uint(n)) - 1
	t := m.table[k]
	return max(t[lo], t[hi-(1<<k)])
}

// dataWords are the directives that make data of a line (lower case).
var dataWords = map[string]bool{
	"!byte": true, "!by": true, "!8": true, "!word": true, "!wo": true, "!16": true, "!24": true, "!32": true,
	"!fill": true, "!fi": true, "!text": true, "!tx": true, "!pet": true, "!scr": true, "!raw": true,
	"!binary": true, "!bin": true, "!le16": true, "!be16": true, "!le24": true,
	"!be24": true, "!le32": true, "!be32": true, "!align": true, "!skip": true,
	".byte": true, ".byt": true, ".word": true, ".wo": true, ".fill": true, ".text": true, ".ptext": true,
	".null": true, ".shift": true, ".shiftl": true, ".binary": true, ".dword": true, ".long": true, ".int": true,
	".sint": true, ".char": true, ".lint": true, ".rta": true, ".align": true, ".addr": true, ".res": true,
	".screen": true, ".petscii": true, ".dbyt": true, ".dw": true, ".db": true, ".defb": true, ".defw": true,
	".bits": true, ".bytes": true, ".words": true, ".ds": true, ".dc": true, ".incbin": true,
	"byte": true, "word": true, "dc.b": true, "dc.w": true, "dc.l": true, "ds.b": true, "ds.w": true,
	"hex": true, "dcb": true, "db": true, "dw": true, "ds": true, "fcb": true, "fdb": true, "res": true,
}

// IsDataDirective reports whether a line of assembly source holds only data:
// a (labelled) directive such as !byte, .word, .text or dc.b. It is a hint
// for the toolchains whose debug information does not mark data.
func IsDataDirective(line string) bool {
	s := line
	if i := strings.IndexByte(s, ';'); i >= 0 {
		s = s[:i]
	}
	f := strings.Fields(s)
	labelled := len(s) > 0 && s[0] != ' ' && s[0] != '\t'
	for k := 0; k < len(f) && k < 2; k++ {
		w := strings.ToLower(f[k])
		if dataWords[w] {
			return true
		}
		// The first word may be a label (in column 0, or ended by a colon);
		// the second is then the directive.
		if k == 0 && (labelled || strings.HasSuffix(w, ":")) {
			continue
		}
		return false
	}
	return false
}

// WriteLCOV writes the report in LCOV tracefile format ("SF", "DA", "LF",
// "LH", "end_of_record"), paths relative to the project root.
func (r *Report) WriteLCOV(w io.Writer) error {
	var b strings.Builder
	b.WriteString("TN:pagezero\n")
	for i := range r.Files {
		f := &r.Files[i]
		fmt.Fprintf(&b, "SF:%s\n", lcovPath(f.Path))
		for _, l := range f.Lines {
			fmt.Fprintf(&b, "DA:%d,%d\n", l.Line, l.Hits)
		}
		fmt.Fprintf(&b, "LF:%d\nLH:%d\nend_of_record\n", len(f.Lines), f.Executed)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// lcovPath makes a path safe for an SF line: a control character (a line
// break would start a forged record) becomes "?".
func lcovPath(p string) string {
	clean := true
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			clean = false
			break
		}
	}
	if clean {
		return p
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return '?'
		}
		return r
	}, p)
}

// WriteText writes a summary: one line per file and the total.
func (r *Report) WriteText(w io.Writer) error {
	var b strings.Builder
	width := 5
	for i := range r.Files {
		width = max(width, len(r.Files[i].Path))
	}
	for i := range r.Files {
		f := &r.Files[i]
		fmt.Fprintf(&b, "%-*s  %5.1f%%  %d/%d lines\n", width, f.Path, f.Percent(), f.Executed, len(f.Lines))
	}
	c, e := r.Total()
	fmt.Fprintf(&b, "%-*s  %5.1f%%  %d/%d lines\n", width, "Total", r.Percent(), e, c)
	_, err := io.WriteString(w, b.String())
	return err
}

// MapFiles returns the report with the files renamed: f gives the new name of
// a file and whether it changed. The report itself is not changed (it may be
// shared with other goroutines); r is returned when no file moves.
func (r *Report) MapFiles(f func(string) (string, bool)) *Report {
	if r == nil {
		return nil
	}
	var files []File
	for i := range r.Files {
		if n, ok := f(r.Files[i].Path); ok {
			if files == nil {
				files = append([]File(nil), r.Files...)
			}
			files[i].Path = n
		}
	}
	if files == nil {
		return r
	}
	c := &Report{Files: files, Truncated: r.Truncated, idx: make(map[string]int, len(files))}
	for i := range files {
		c.idx[files[i].Path] = i
	}
	return c
}
