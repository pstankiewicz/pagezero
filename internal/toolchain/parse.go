package toolchain

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits applied to everything read from a tool's output.
const (
	maxOutputLines  = 100000
	maxLineLen      = 4096
	maxDiagnostics  = 200
	maxMessageLen   = 1000
	maxFileNameLen  = 1024
	maxLineNumber   = 10000000
	maxColumnNumber = 100000
)

// Mapper maps file names printed by a tool back into the project.
type Mapper struct {
	Root string // absolute project folder
	Dir  string // working directory of the tool: relative names are relative to it
	Fold bool   // compare case-insensitively
	// Real is Root with symbolic links resolved (optional): some tools print
	// resolved paths.
	Real string
}

// NewMapper builds a Mapper for a project folder and working directory.
func NewMapper(root, dir string, fold bool) Mapper {
	m := Mapper{Root: filepath.Clean(root), Dir: dir, Fold: fold}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		m.Real = r
	}
	return m
}

// Map returns the project-relative slash path of name, or "" when name is
// empty, malformed or outside the project.
func (m Mapper) Map(name string) string {
	if name == "" || len(name) > maxFileNameLen || !utf8.ValidString(name) {
		return ""
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f || strings.IndexByte(`<>"|*?`, c) >= 0 || c == ':' && i != 1 {
			return ""
		}
	}
	p := filepath.Clean(name)
	if !filepath.IsAbs(p) {
		// On Windows a path rooted without a drive ("\x", "/x") or with a
		// drive but no root ("C:x") is not absolute; it must never be taken
		// as relative to the tool's directory.
		if m.Dir == "" || os.IsPathSeparator(p[0]) || filepath.VolumeName(p) != "" {
			return ""
		}
		p = filepath.Join(m.Dir, p)
	}
	for _, root := range []string{m.Root, m.Real} {
		if root == "" {
			continue
		}
		if rel, ok := relUnder(root, p, m.Fold); ok {
			return rel
		}
	}
	return ""
}

// relUnder returns p relative to root (slash separated, spelling of p kept)
// when p is strictly below root.
func relUnder(root, p string, fold bool) (string, bool) {
	sep := string(filepath.Separator)
	r := strings.Split(root, sep)
	q := strings.Split(p, sep)
	if len(q) <= len(r) {
		return "", false
	}
	for i := range r {
		if fold && !strings.EqualFold(r[i], q[i]) || !fold && r[i] != q[i] {
			return "", false
		}
	}
	return strings.Join(q[len(r):], "/"), true
}

// splitLines splits tool output into lines, accepting LF, CRLF and CR, and
// drops lines that are too long. At most maxOutputLines lines are returned.
func splitLines(s string) []string {
	var out []string
	for len(s) > 0 && len(out) < maxOutputLines {
		i := strings.IndexAny(s, "\r\n")
		var line string
		if i < 0 {
			line, s = s, ""
		} else {
			line = s[:i]
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			s = s[i+1:]
		}
		if len(line) > maxLineLen {
			continue
		}
		out = append(out, line)
	}
	return out
}

// collector builds a bounded list of sane diagnostics.
type collector struct {
	m    Mapper
	tool string
	out  []Diagnostic
}

func (c *collector) full() bool { return len(c.out) >= maxDiagnostics }

// add validates and appends a diagnostic. file is the name as printed.
func (c *collector) add(file string, line, col int, sev Severity, msg string) {
	if c.full() {
		return
	}
	if line < 0 || line > maxLineNumber {
		line = 0
	}
	if col < 0 || col > maxColumnNumber {
		col = 0
	}
	msg = cleanMessage(msg)
	if msg == "" {
		return
	}
	d := Diagnostic{Line: line, Col: col, Severity: sev, Message: msg, Tool: c.tool}
	if file != "" {
		d.File = c.m.Map(file)
		if d.File == "" {
			// outside the project or malformed: keep the name in the text
			where := cleanMessage(filepath.Base(file))
			if line > 0 {
				where += ":" + strconv.Itoa(line)
			}
			d.Message = cleanMessage(where + ": " + msg)
			d.Line, d.Col = 0, 0
		} else if line == 0 {
			d.Col = 0
		}
	}
	c.out = append(c.out, d)
}

// cleanMessage trims a message, replaces control characters and bounds its
// length without splitting a UTF-8 sequence.
func cleanMessage(s string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, "�"))
	if len(s) > maxMessageLen {
		s = s[:maxMessageLen]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// atoi parses a small decimal number; ok is false for anything else.
func atoi(s string) (int, bool) {
	if s == "" || len(s) > 9 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

// splitLocColon splits "file:line[:col]" from the right, so a Windows drive
// letter in file does not confuse it.
func splitLocColon(p string) (file string, line, col int, ok bool) {
	i := strings.LastIndexByte(p, ':')
	if i < 0 {
		return "", 0, 0, false
	}
	n1, ok1 := atoi(p[i+1:])
	if !ok1 {
		return "", 0, 0, false
	}
	rest := p[:i]
	if j := strings.LastIndexByte(rest, ':'); j >= 0 {
		if n0, ok0 := atoi(rest[j+1:]); ok0 {
			return rest[:j], n0, n1, true
		}
	}
	return rest, n1, 0, true
}

// splitLocParen splits "file(line)" or "file (line)".
func splitLocParen(p string) (file string, line int, ok bool) {
	p = strings.TrimRight(p, " \t")
	if !strings.HasSuffix(p, ")") {
		return "", 0, false
	}
	i := strings.LastIndexByte(p, '(')
	if i < 0 {
		return "", 0, false
	}
	n, ok := atoi(p[i+1 : len(p)-1])
	if !ok {
		return "", 0, false
	}
	return strings.TrimRight(p[:i], " \t"), n, true
}

// findSeverity looks for ": <word>: " in s, scanning left to right for the
// first match among words (compared case-insensitively). It returns the text
// before the marker, the word that matched and the text after it.
func findSeverity(s string, words ...string) (before, word, after string, ok bool) {
	for i := 0; i+2 < len(s); i++ {
		if s[i] != ':' || s[i+1] != ' ' {
			continue
		}
		rest := s[i+2:]
		for _, w := range words {
			if len(rest) >= len(w)+2 && strings.EqualFold(rest[:len(w)], w) && rest[len(w)] == ':' && rest[len(w)+1] == ' ' {
				return s[:i], w, rest[len(w)+2:], true
			}
		}
	}
	return "", "", "", false
}

func severityOf(word string) Severity {
	switch strings.ToLower(word) {
	case "warning":
		return Warning
	case "note":
		return Info
	}
	return Error
}
