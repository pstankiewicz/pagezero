package asmtest

import (
	"context"
	"strconv"
	"strings"

	"pagezero/internal/toolchain"
)

// Execute runs the tests on the program. The ROM images are read (through
// roms, which may be nil) only when there is a test to run; a failed read
// runs the tests without ROMs, which reports a call into a ROM.
func Execute(ctx context.Context, prog Program, tests []Test, roms func() (basic, kernal, chargen []byte, err error)) []Result {
	var rs *ROMs
	if len(tests) > 0 && roms != nil {
		if b, k, c, err := roms(); err == nil {
			rs = &ROMs{Basic: b, Kernal: k, Chargen: c}
		}
	}
	return Run(ctx, prog, rs, tests)
}

// Tally counts the passed tests, the failed ones (a mismatch or an error) and
// the ones that need a ROM.
func Tally(results []Result) (pass, fail, rom int) {
	for _, r := range results {
		switch r.Status {
		case Pass:
			pass++
		case NeedsROM:
			rom++
		default:
			fail++
		}
	}
	return pass, fail, rom
}

// MaxMismatches bounds the differences one row lists.
const MaxMismatches = 8

// Problems makes the rows of the Problems panel and of the command line.
// Message is the English text (for logs, tests and the command line); the
// panel shows the translation of Key with the values packed in Arg. A file outside a project has no path.
func Problems(results []Result, errs []ParseError, lone bool) []toolchain.Diagnostic {
	out := make([]toolchain.Diagnostic, 0, len(results)+len(errs))
	file := func(f string) string {
		if lone {
			return ""
		}
		return f
	}
	for _, e := range errs {
		out = append(out, toolchain.Diagnostic{File: file(e.File), Line: e.Line, Col: e.Col, Severity: toolchain.Error,
			Tool: "6502 test", Key: e.Code, Arg: e.Arg, Message: "6502 test: " + e.Code + " " + e.Arg})
	}
	for _, r := range results {
		t := r.Test
		cyc := strconv.FormatUint(r.Cycles, 10)
		p := toolchain.Diagnostic{File: file(t.File), Line: t.Line, Col: t.Col, Tool: "6502 test"}
		var args []string
		switch r.Status {
		case Pass:
			p.Severity, p.Key = toolchain.Info, "t65_pass"
			args = []string{t.Name, cyc}
			p.Message = "Test \"" + t.Name + "\" passed in " + cyc + " cycles."
		case Fail:
			p.Severity, p.Key = toolchain.Error, "t65_fail"
			args = []string{t.Name, cyc}
			var det []string
			for i, m := range r.Mismatches {
				if i == MaxMismatches {
					break
				}
				args = append(args, m.What, m.Got, m.Want, m.Hint)
				d := m.What + " = " + m.Got + ", expected " + m.Want
				switch m.Hint {
				case HintROM:
					d += " (reads the ROM; use ram[...] for the RAM underneath)"
				case HintIO:
					d += " (reads the I/O area; use ram[...] for the RAM underneath)"
				}
				det = append(det, d)
			}
			p.Message = "Test \"" + t.Name + "\" failed after " + cyc + " cycles: " + strings.Join(det, "; ")
		case NeedsROM:
			p.Severity, p.Key = toolchain.Warning, r.Code
			args = append([]string{t.Name}, r.Args...)
			p.Message = "Test \"" + t.Name + "\" needs the " + strings.Join(r.Args[1:], "") + " ROM."
		default:
			p.Severity, p.Key = toolchain.Error, r.Code
			args = append([]string{t.Name}, r.Args...)
			p.Message = "Test \"" + t.Name + "\": " + r.Code + " " + strings.Join(r.Args, " ")
		}
		p.Arg = toolchain.PackArgs(args)
		out = append(out, p)
	}
	return out
}
