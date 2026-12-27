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
// hit. After a build of that file the tool moves a .sbas line to the next line
// with code in the same SUB; any line it cannot move is set as given, with a
// warning. A file the build did not contain, or that changed since, is not
// checked.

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

// lineKnown says the last build describes the file as it is now: the file is
// in the build's line table, is not drive code, and has the size and time the
// build recorded. Any other file (another target, a new file, one edited
// since) has no addresses for its lines, so nothing can be said of them.
func lineKnown(ctl *ide.Controller, p *project.Project, file string) bool {
	info := ctl.DebugInfo()
	if info == nil || ctl.Breakpoints.LineUnit(file) != 0 {
		return false
	}
	want := strings.ToLower(strings.Trim(strings.ReplaceAll(file, `\`, "/"), "/"))
	for _, f := range info.Files() {
		if strings.ToLower(strings.Trim(strings.ReplaceAll(f, `\`, "/"), "/")) != want {
			continue
		}
		st, ok := info.StampOf(f)
		if !ok {
			return true // the build recorded nothing to compare
		}
		abs, err := p.Resolve(f)
		if err != nil {
			return false
		}
		fi, err := os.Stat(abs)
		return err == nil && fi.Size() == st.Size && fi.ModTime().UnixNano() == st.ModTime
	}
	return false
}

// mapLineBP checks a line breakpoint against the last build. It returns the
// line to use and a note when it moved or has no code. It never refuses: a
// line the build cannot speak for is set as given. Only a structured BASIC
// (.sbas) line moves, to the next line with code in the same SUB; any other
// line without code is set as given, with a warning.
func mapLineBP(ctl *ide.Controller, p *project.Project, file string, line int) (use int, note string) {
	known, has := ctl.Breakpoints.LineCode(file, line)
	if !known || has || !lineKnown(ctl, p, file) {
		return line, ""
	}
	name := cli.OneLine(file, 100)
	if strings.HasSuffix(strings.ToLower(file), ".sbas") {
		if next, ok := ctl.Breakpoints.NextCodeLine(file, line, scanBound(p, file, line)); ok {
			return next, fmt.Sprintf("Line %d of %s has no code (a SUB line, a comment or a blank line), so the breakpoint is on line %d, the next line with code.",
				line, name, next)
		}
	}
	return line, fmt.Sprintf("Line %d of %s has no code in the last build (and no line after it in the same SUB has), so it may never stop.", line, name)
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
