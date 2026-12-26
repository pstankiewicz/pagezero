package mcp

import (
	"fmt"
	"os"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// A line breakpoint needs a line with code. In the structured BASIC the "sub"
// line, a comment and a blank line have none, so a breakpoint on one never
// hit. After a build the tool moves it to the next line with code in the
// same SUB, or refuses it.

const (
	maxBPScan = 500     // lines looked at after a line without code
	maxBPFile = 4 << 20 // bytes of source read to find the end of the SUB
	bpNoBuild = "There is no build yet, so it is not known whether the line has code; run reports unresolved_breakpoints, and a line without code never stops."
)

// scanBound returns the last line (1-based) the search for code may reach: the
// line before the END SUB (or the next SUB) after line, or line+maxBPScan.
func scanBound(p *project.Project, file string, line int) int {
	bound := line + maxBPScan
	abs, err := p.Resolve(file)
	if err != nil {
		return bound
	}
	f, err := os.Open(abs)
	if err != nil {
		return bound
	}
	defer f.Close()
	buf := make([]byte, maxBPFile)
	n, _ := f.Read(buf)
	lines := strings.Split(strings.ReplaceAll(string(buf[:n]), "\r\n", "\n"), "\n")
	for l := line + 1; l <= len(lines) && l <= bound; l++ {
		t := strings.ToLower(strings.TrimSpace(lines[l-1]))
		f := strings.Fields(t)
		if len(f) > 0 && f[0] == "end" && len(f) > 1 {
			f = f[1:]
		}
		if len(f) > 0 && (f[0] == "sub" || f[0] == "proc" || f[0] == "function") {
			return l - 1
		}
	}
	return bound
}

// mapLineBP checks a line breakpoint against the last build. It returns the
// line to use, a note when it moved or cannot be checked, and a refusal.
func mapLineBP(ctl *ide.Controller, p *project.Project, file string, line int) (use int, note string, refuse *toolResult) {
	known, has := ctl.Breakpoints.LineCode(file, line)
	if !known {
		return line, "", nil
	}
	if has {
		return line, "", nil
	}
	if next, ok := ctl.Breakpoints.NextCodeLine(file, line, scanBound(p, file, line)); ok {
		return next, fmt.Sprintf("Line %d of %s has no code (a SUB line, a comment or a blank line), so the breakpoint is on line %d, the next line with code.",
			line, cli.OneLine(file, 100), next), nil
	}
	return line, "", errResult(fmt.Sprintf("Line %d of %s has no code and no line after it in the same SUB has, so a breakpoint there would never stop. "+
		"Give a line with a statement.", line, cli.OneLine(file, 100)))
}

// unresolvedJSON lists the line breakpoints that have no code, for run.
func unresolvedJSON(ctl *ide.Controller) []string {
	var out []string
	for _, b := range ctl.Breakpoints.Unresolved() {
		out = append(out, fmt.Sprintf("%s:%d", b.File, b.Line))
		if len(out) >= 20 {
			break
		}
	}
	return out
}
