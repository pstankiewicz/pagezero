package sbasic

import (
	"bytes"
	"strconv"
	"strings"

	"pagezero/internal/lang/basic"
)

// assistPath is the name the main source gets while it is checked.
const assistPath = "main.sbas"

// assistChecks are the assistant's checks that hold for the compiler's
// output: the flow and the loops are the compiler's own (it checks its
// blocks), the values, arrays, functions and DATA are the program's.
const assistChecks = basic.CheckValues | basic.CheckArrays | basic.CheckFn | basic.CheckData

// SourceFinding is a finding of the assistant in a source file: Line is the
// 0-based line of File (a normalized path), Col and End are 0 (the whole
// line).
type SourceFinding struct {
	basic.Finding
	File string
}

// mapped is a finding with the BASIC line it was found in.
type mapped struct {
	SourceFinding
	gen  int  // index in Result.Lines
	part Part // the stretch of the BASIC line it is in
}

// AssistResult runs the BASIC assistant on a compiled program and maps what
// it finds back to the source files. Quick fixes are left out: they edit the
// listing (see Assist for those that can be made in the source).
func AssistResult(r *Result) []SourceFinding {
	var out []SourceFinding
	for _, m := range assistMapped(r) {
		m.Fixes = nil
		out = append(out, m.SourceFinding)
	}
	return out
}

func assistMapped(r *Result) []mapped {
	if r == nil || len(r.Text) > basic.MaxAssistBytes {
		return nil
	}
	var out []mapped
	for _, f := range basic.AssistChecksRoutines([]byte(r.Text), r.Dialect, assistChecks, r.routineLines()) {
		if f.Line < 0 || f.Line >= len(r.Lines) {
			continue
		}
		ln := r.Lines[f.Line]
		col := f.Col - len(strconv.Itoa(ln.Number)) - 1
		var part *Part
		for k := range ln.Parts {
			p := &ln.Parts[k]
			if part == nil || p.Start <= col && col < p.End {
				part = p
			}
		}
		if part == nil {
			continue
		}
		gen := f.Line
		f.Line, f.Col, f.End = part.Line-1, 0, 0
		out = append(out, mapped{SourceFinding: SourceFinding{Finding: f, File: part.File}, gen: gen, part: *part})
	}
	return out
}

// Assist runs the BASIC assistant on the program that src compiles to and
// maps what it finds back to src: Line is the 0-based line of src, and Col
// and End are 0 (the whole line). Findings in included files and those of
// a program that does not compile are left out. A quick fix is kept when its
// edit can be made in src without doubt: a value written once in the source
// line, or a DIM at the start of the program. d is the dialect of the file
// (nil: BASIC V2); a #dialect line overrides it.
func Assist(src []byte, d *basic.Dialect) []basic.Finding {
	return AssistDefines(src, d, nil)
}

// AssistDefines is Assist with the defines of the build (the default
// profile's), so a name that a define makes a const is not taken as a variable.
func AssistDefines(src []byte, d *basic.Dialect, defines map[string]int64) []basic.Finding {
	if len(src) > basic.MaxAssistBytes {
		return nil
	}
	r, diags := Compile(src, Options{Path: assistPath, Dialect: d, Defines: defines})
	if HasErrors(diags) {
		return nil
	}
	main := NormalizePath(assistPath)
	starts := lineStarts(src)
	var out []basic.Finding
	for _, m := range assistMapped(&r) {
		if m.File != main {
			continue
		}
		f := m.Finding
		var fixes []basic.Fix
		for _, fx := range f.Fixes {
			if e, ok := mapFix(src, starts, &r, f.Line, fx); ok {
				fx.Edits = []basic.Edit{e}
				fixes = append(fixes, fx)
			}
		}
		f.Fixes = fixes
		out = append(out, f)
	}
	return out
}

func lineStarts(src []byte) []int {
	starts := []int{0}
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// mapFix finds the edit of a fix of the listing in the source.
func mapFix(src []byte, starts []int, r *Result, line int, fx basic.Fix) (basic.Edit, bool) {
	if len(fx.Edits) != 1 || line < 0 || line >= len(starts) {
		return basic.Edit{}, false
	}
	e := fx.Edits[0]
	switch fx.Key {
	case "fix_low_byte", "fix_wrap":
		if e.Start < 0 || e.End > len(r.Text) || e.End <= e.Start {
			return basic.Edit{}, false
		}
		old := []byte(r.Text[e.Start:e.End])
		ls := starts[line]
		le := len(src)
		if line+1 < len(starts) {
			le = starts[line+1] - 1
		}
		text := src[ls:le]
		at := -1
		for i := 0; i+len(old) <= len(text); i++ {
			if !bytes.Equal(text[i:i+len(old)], old) || alnum(text, i-1) || alnum(text, i+len(old)) {
				continue
			}
			if at >= 0 {
				return basic.Edit{}, false // written twice: which one is meant is not known
			}
			at = i
		}
		if at < 0 || inQuotes(text, at) {
			return basic.Edit{}, false
		}
		return basic.Edit{Start: ls + at, End: ls + at + len(old), Text: e.Text}, true
	case "fix_add_dim":
		// the array's name in the source, and a DIM before the first line
		arg := ""
		if len(fx.Args) > 0 {
			arg = fx.Args[0]
		}
		open := strings.IndexByte(arg, '(')
		if open <= 0 {
			return basic.Edit{}, false
		}
		name, ok := r.SourceName(strings.ToLower(arg[:open]))
		if !ok {
			name = strings.ToLower(arg[:open])
		}
		at := 0
		for _, s := range starts {
			end := bytes.IndexByte(src[s:], '\n')
			if end < 0 {
				end = len(src) - s
			}
			t := bytes.TrimSpace(src[s : s+end])
			if len(t) > 0 && t[0] == '#' {
				continue // #dialect stays first
			}
			at = s
			break
		}
		return basic.Edit{Start: at, End: at, Text: "dim " + name + strings.ToLower(arg[open:]) + "\n"}, true
	}
	return basic.Edit{}, false
}

func alnum(text []byte, i int) bool {
	if i < 0 || i >= len(text) {
		return false
	}
	c := text[i]
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.'
}

// inQuotes reports whether column i of a line is inside a string.
func inQuotes(text []byte, i int) bool {
	q := false
	for k := 0; k < i && k < len(text); k++ {
		if text[k] == '"' {
			q = !q
		}
	}
	return q
}

// routineLines returns the numbers of the BASIC lines made only of SUB,
// PROC and FUNCTION bodies: they run when called, not in listing order.
func (r *Result) routineLines() map[int]bool {
	if len(r.Subs) == 0 {
		return nil
	}
	in := func(p Part) bool {
		for _, s := range r.Subs {
			if s.End > 0 && s.File == p.File && p.Line >= s.Pos.Line && p.Line <= s.End {
				return true
			}
		}
		return false
	}
	out := map[int]bool{}
	for _, ln := range r.Lines {
		all := len(ln.Parts) > 0
		for _, p := range ln.Parts {
			all = all && in(p)
		}
		if all {
			out[ln.Number] = true
		}
	}
	return out
}
