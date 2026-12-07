package portable

import (
	"path"
	"strings"
)

// Extensions of files a project refers to by path. A string that ends in one
// of them (or has a slash) is taken for a path.
var pathExts = map[string]bool{
	"asm": true, "s": true, "a": true, "inc": true, "i": true, "src": true, "bin": true, "prg": true,
	"sid": true, "bas": true, "sbas": true, "sbs": true, "tsb": true, "c": true, "h": true, "cpp": true,
	"p8": true, "d64": true, "d71": true, "d81": true, "t64": true, "tap": true, "crt": true,
	"koa": true, "kla": true, "png": true, "gif": true, "scr": true, "chr": true, "spd": true,
	"mus": true, "sng": true, "txt": true, "map": true, "lbl": true, "sym": true, "cfg": true,
	"ld": true, "raw": true, "dat": true, "vsf": true, "json": true, "toml": true, "jar": true, "exe": true,
}

// Names of keys and tables that would name a program to run. The project file
// never does that (the loader refuses unknown keys), but a file written by
// hand or by another tool may, and then it must not travel.
var programKeys = map[string]bool{
	"exe": true, "args": true, "command": true, "commands": true, "cmd": true, "exec": true, "program": true,
	"shell": true, "script": true, "pre_build": true, "post_build": true, "prebuild": true, "postbuild": true,
	"run": true, "launch": true, "emulator": true, "vice": true, "java": true,
	"assembler_path": true, "compiler_path": true, "tool_path": true,
}

var programTables = map[string]bool{
	"tools": true, "vice": true, "commands": true, "hooks": true, "emulator": true, "scripts": true,
}

type strSpan struct {
	start int    // byte offset of the first content byte in the line
	raw   string // as written
	val   string // unescaped
}

// scanStrings finds the quoted strings of a line. In TOML and JSON (esc) a
// backslash escapes the next character; in other files it is an ordinary
// character, because Windows paths use it. Only double quotes start a string
// there; an apostrophe is a character literal or a word.
func scanStrings(line string, esc bool) []strSpan {
	var out []strSpan
	for i := 0; i < len(line); i++ {
		q := line[i]
		if q != '"' && !(esc && q == '\'') {
			continue
		}
		j := i + 1
		for j < len(line) {
			if esc && q == '"' && line[j] == '\\' {
				j += 2
				continue
			}
			if line[j] == q {
				break
			}
			j++
		}
		if j >= len(line) {
			break
		}
		raw := line[i+1 : j]
		val := raw
		if esc && q == '"' && strings.IndexByte(raw, '\\') >= 0 {
			val = unescape(raw)
		}
		out = append(out, strSpan{start: i + 1, raw: raw, val: val})
		i = j
	}
	return out
}

func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\', '"', '/':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func hasPathExt(v string) bool {
	i := strings.LastIndexByte(v, '.')
	if i < 0 || len(v)-i > 6 {
		return false
	}
	return pathExts[strings.ToLower(v[i+1:])]
}

// looksLikePath says whether a string that is not absolute is meant as a
// path: it has a folder separator and a known extension, or climbs with "..".
func looksLikePath(v string) bool {
	if v == "" || len(v) > 260 || strings.Contains(v, "://") || strings.ContainsAny(v, "%\n\r\t") {
		return false
	}
	if !strings.ContainsAny(v, `/\`) {
		return false
	}
	if hasPathExt(v) {
		return true
	}
	for _, s := range segments(v) {
		if s == ".." {
			return true
		}
	}
	return false
}

// scanFile scans one text file and reports whether it has CRLF line ends.
func (c *checker) scanFile(rel string, data []byte) bool {
	base := strings.ToLower(path.Base(rel))
	ext := strings.ToLower(path.Ext(rel))
	isToml := rel == "pagezero.toml"
	esc := ext == ".toml" || ext == ".json"
	isC := ext == ".c" || ext == ".h" || ext == ".cc" || ext == ".cpp" || ext == ".hpp" || ext == ".cxx"
	flags := base == "compile_flags.txt"
	sev := Warning
	if isToml {
		sev = Error
	}
	crlf, lf := 0, 0
	lineNo := 0
	for off := 0; off < len(data); {
		end := off
		for end < len(data) && data[end] != '\n' {
			end++
		}
		lineNo++
		line := string(data[off:end])
		if end < len(data) {
			if strings.HasSuffix(line, "\r") {
				line = line[:len(line)-1]
				crlf++
			} else {
				lf++
			}
		}
		off = end + 1
		if len(line) > maxLine {
			continue
		}
		if len(c.out) >= MaxIssues*2 {
			continue
		}
		if flags {
			c.scanFlag(rel, lineNo, line)
		}
		for _, sp := range scanStrings(line, esc) {
			c.checkValue(rel, lineNo, sp, sev, isC, isToml)
		}
		if isToml {
			c.scanTomlKey(rel, lineNo, line)
		}
	}
	if ext != ".bat" && ext != ".cmd" {
		switch {
		case crlf > 0 && lf > 0:
			c.add(Issue{Kind: KindEOL, Severity: Warning, File: rel, Arg: "mixed", Fix: &Fix{EOL: true}})
		case crlf > 0 && eolSensitive(base, ext):
			c.add(Issue{Kind: KindEOL, Severity: Warning, File: rel, Arg: "crlf", Fix: &Fix{EOL: true}})
		}
	}
	return crlf > 0
}

func eolSensitive(base, ext string) bool {
	switch base {
	case "makefile", "gnumakefile", ".gitattributes", ".gitmodules":
		return true
	}
	return ext == ".sh" || ext == ".bash" || ext == ".mk"
}

func (c *checker) checkValue(rel string, line int, sp strSpan, sev Severity, isC, isToml bool) {
	k := classify(sp.val)
	col := sp.start + 1
	switch k {
	case KindHome, KindAbsolute, KindDrive, KindTool:
		is := Issue{Kind: k, Severity: sev, File: rel, Line: line, Col: col, Arg: sp.val}
		if r := c.relativeTo(rel, sp.val); r != "" {
			is.Fix = &Fix{Old: sp.raw, New: r}
		}
		c.add(is)
		return
	}
	if !looksLikePath(sp.val) {
		return
	}
	norm := strings.ReplaceAll(sp.val, `\`, "/")
	dir := path.Dir(rel)
	if isToml {
		dir = "."
	}
	if escapes(dir, norm) {
		c.add(Issue{Kind: KindEscape, Severity: sev, File: rel, Line: line, Col: col, Arg: sp.val})
		return
	}
	if strings.Contains(sp.val, `\`) && (!isC || isToml) {
		c.add(Issue{Kind: KindBackslash, Severity: sev, File: rel, Line: line, Col: col, Arg: sp.val, Fix: &Fix{Old: sp.raw, New: norm}})
	}
}

// scanFlag looks at a line of compile_flags.txt, one compiler argument per
// line, which names folders as "-I/path".
func (c *checker) scanFlag(rel string, line int, text string) {
	t := strings.TrimSpace(text)
	skip := strings.Index(text, t)
	for _, p := range []string{"-isystem", "-iquote", "--sysroot=", "-I", "-F", "-L"} {
		if strings.HasPrefix(t, p) {
			t = t[len(p):]
			skip += len(p)
			break
		}
	}
	k := classify(t)
	switch k {
	case KindHome, KindAbsolute, KindDrive, KindTool:
		is := Issue{Kind: k, Severity: Warning, File: rel, Line: line, Col: skip + 1, Arg: t}
		if r := c.relativeTo(rel, t); r != "" {
			is.Fix = &Fix{Old: t, New: r}
		}
		c.add(is)
	}
}

// scanTomlKey finds keys and tables of pagezero.toml that name a program.
func (c *checker) scanTomlKey(rel string, lineNo int, line string) {
	t := strings.TrimSpace(line)
	if t == "" || t[0] == '#' {
		return
	}
	if t[0] == '[' {
		name := strings.Trim(t, "[] \t")
		if i := strings.IndexAny(name, ".#"); i >= 0 {
			name = strings.TrimSpace(name[:i])
		}
		if programTables[strings.ToLower(strings.Trim(name, `"'`))] {
			c.add(Issue{Kind: KindProgram, Severity: Error, File: rel, Line: lineNo, Col: strings.Index(line, "[") + 1, Arg: name})
		}
		return
	}
	i := strings.IndexByte(t, '=')
	if i <= 0 {
		return
	}
	key := strings.Trim(strings.TrimSpace(t[:i]), `"'`)
	if programKeys[strings.ToLower(key)] {
		c.add(Issue{Kind: KindProgram, Severity: Error, File: rel, Line: lineNo, Col: strings.Index(line, t) + 1, Arg: key})
	}
}
