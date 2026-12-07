package sbasic

import (
	"strconv"

	"pagezero/internal/lang/basic"
)

// assistPath is the name the main source gets while it is checked.
const assistPath = "main.sbas"

// assistChecks are the assistant's checks that hold for the compiler's
// output: the flow and the loops are the compiler's own (it checks its
// blocks), the values, arrays, functions and DATA are the program's.
const assistChecks = basic.CheckValues | basic.CheckArrays | basic.CheckFn | basic.CheckData

// Assist runs the BASIC assistant on the program that src compiles to and
// maps what it finds back to src: Line is the 0-based line of src, and Col
// and End are 0 (the whole line). Findings in included files and those of
// a program that does not compile are left out, and so are the quick fixes
// (they edit the compiled program). d is the dialect of the file (nil: BASIC
// V2); a #dialect line overrides it.
func Assist(src []byte, d *basic.Dialect) []basic.Finding {
	if len(src) > basic.MaxAssistBytes {
		return nil
	}
	r, diags := Compile(src, Options{Path: assistPath, Dialect: d})
	if HasErrors(diags) {
		return nil
	}
	main := NormalizePath(assistPath)
	var out []basic.Finding
	for _, f := range basic.AssistChecks([]byte(r.Text), r.Dialect, assistChecks) {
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
		if part == nil || part.File != main {
			continue
		}
		f.Line, f.Col, f.End = part.Line-1, 0, 0
		f.Fixes = nil
		out = append(out, f)
	}
	return out
}
