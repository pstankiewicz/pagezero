package toolchain

import "strings"

// ---- clang / lld (llvm-mos) ----

// Parse reads clang's "file:line:col: error: text" (also "fatal error",
// "warning", "note" and "remark"), driver and linker messages without a
// place ("clang: error: ...", "ld.lld: error: ..."), and the place lld gives
// on the line after an error (">>> referenced by file:line").
func (llvmAdapter) Parse(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: "llvm-mos"}
	lines := splitLines(output)
	for i := 0; i < len(lines) && !c.full(); i++ {
		loc, word, text, ok := findSeverity(lines[i], "fatal error", "error", "warning", "note", "remark")
		if !ok {
			continue
		}
		sev := severityOf(word)
		switch word {
		case "fatal error":
			sev = Error
		case "remark":
			sev = Info
		}
		if file, line, col, ok := splitLocColon(loc); ok {
			c.add(file, line, col, sev, text)
			continue
		}
		if !isProgramName(loc) {
			continue // a source snippet that happens to contain ": error: "
		}
		// lld: the first ">>> referenced by" line names a place.
		placed := false
		if strings.Contains(loc, "ld") {
			for j := i + 1; j < len(lines) && j <= i+6; j++ {
				t := strings.TrimSpace(lines[j])
				rest, ok := strings.CutPrefix(t, ">>> referenced by ")
				if !ok {
					if strings.HasPrefix(t, ">>>") {
						continue
					}
					break
				}
				if file, line, _, ok := splitLocColon(lldPlace(strings.TrimSpace(rest))); ok && line > 0 {
					c.add(file, line, 0, sev, text)
					placed = true
				}
				break
			}
		}
		if !placed {
			c.add("", 0, 0, sev, text)
		}
	}
	return c.out
}

// lldPlace returns the place of a ">>> referenced by" line. lld writes
// "link.c:4 (/abs/dir/src/link.c:4)" for an object with debug information:
// the first part is the name the compiler saw (often only the base name), the
// part in parentheses the full path, which is the one to use. Other lines are
// returned as they are.
func lldPlace(s string) string {
	if !strings.HasSuffix(s, ")") {
		return s
	}
	i := strings.Index(s, " (")
	if i < 0 {
		return s
	}
	return s[i+2 : len(s)-1]
}

// isProgramName accepts the "clang", "ld.lld" or "mos-c64-clang" that starts
// a message without a place: no spaces, quotes or path separators.
func isProgramName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c == '-' || c == '.' || c == '+' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

// ---- oscar64 ----

// Parse reads oscar64's "file(line, col) : error 3002: text" (levels info,
// warning and error; Errors.cpp prints exactly this) and the form without a
// place, "oscar64: error 2001: text".
func (oscar64Adapter) Parse(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: "oscar64"}
	for _, raw := range splitLines(output) {
		if c.full() {
			break
		}
		if rest, ok := strings.CutPrefix(raw, "oscar64: "); ok {
			if sev, text, ok := oscarLevel(rest); ok {
				c.add("", 0, 0, sev, text)
			}
			continue
		}
		file, line, col, rest, ok := oscarLocation(raw)
		if !ok {
			continue
		}
		if sev, text, ok := oscarLevel(rest); ok {
			c.add(file, line, col, sev, text)
		}
	}
	return c.out
}

// oscarLocation splits "file(line, col) : rest". The file name may itself
// contain " : " or parentheses, so every " : " is tried from the left until
// one has a "(line, col)" before it and a level after it.
func oscarLocation(s string) (file string, line, col int, rest string, ok bool) {
	for off := 0; ; {
		i := strings.Index(s[off:], " : ")
		if i < 0 {
			return
		}
		i += off
		off = i + 1
		head, tail := s[:i], s[i+3:]
		if _, _, ok := oscarLevel(tail); !ok || !strings.HasSuffix(head, ")") {
			continue
		}
		open := strings.LastIndexByte(head, '(')
		if open < 0 {
			continue
		}
		l, c, found := strings.Cut(head[open+1:len(head)-1], ",")
		if !found {
			continue
		}
		ln, ok1 := atoi(strings.TrimSpace(l))
		cn, ok2 := atoi(strings.TrimSpace(c))
		if !ok1 || !ok2 {
			continue
		}
		return head[:open], ln, cn, tail, true
	}
}

// oscarLevel parses "error 3002: text"; oscar64 always prints the error number.
func oscarLevel(s string) (Severity, string, bool) {
	var sev Severity
	switch {
	case strings.HasPrefix(s, "error"):
		sev, s = Error, s[len("error"):]
	case strings.HasPrefix(s, "warning"):
		sev, s = Warning, s[len("warning"):]
	case strings.HasPrefix(s, "info"):
		sev, s = Info, s[len("info"):]
	default:
		return 0, "", false
	}
	if s == "" || s[0] != ' ' {
		return 0, "", false
	}
	s = strings.TrimLeft(s, " ")
	j := 0
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j+1 >= len(s) || s[j] != ':' || s[j+1] != ' ' {
		return 0, "", false
	}
	return sev, s[j+2:], true
}
