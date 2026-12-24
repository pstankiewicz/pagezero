package sbasic

import (
	"strings"

	"pagezero/internal/lang/basic"
)

const (
	defaultIncludeDepth = 16
	maxSourceLines      = 200000 // across all files: stops include bombs
)

// srcLine is one line of a source file.
type srcLine struct {
	file, line int // line is 0-based
	text       string
}

// unit is a logical source line (physical lines joined by a trailing
// backslash) or an asm block.
type unit struct {
	parts []srcLine
	asm   *asmBlock
	alone bool // under #pack off: its statements get numbered lines of their own
}

type asmBlock struct {
	head  srcLine
	rest  string // after the word asm: origin and comment
	lines []srcLine
}

// splitLines splits on CRLF, CR and LF and drops a UTF-8 byte order mark.
func splitLines(data []byte) []string {
	s := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			out = append(out, s[start:i])
			start = i + 1
		case '\r':
			out = append(out, s[start:i])
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// loadFile reads one file into units, following include lines.
func (c *compiler) loadFile(path string, data []byte, depth int, stack []string) {
	fi := len(c.files)
	c.files = append(c.files, path)
	stack = append(stack, strings.ToLower(path))
	// #pack off holds to the end of the file it is in: an included file
	// starts with the setting of the includer and does not change it.
	defer func(was bool) { c.noPack = was }(c.noPack)
	lines := splitLines(data)
	for i := 0; i < len(lines); i++ {
		if c.total++; c.total > maxSourceLines {
			if c.total == maxSourceLines+1 {
				c.diag(fi, i, 0, 1, Error, CodeInclude, "sb_too_long")
			}
			return
		}
		text := lines[i]
		trim := strings.TrimLeft(text, " \t")
		off := len(text) - len(trim)
		switch {
		case isPackDirective(trim):
			c.packDirective(fi, i, off, trim)
		case isDirective(trim):
			// a #dialect line is no program text; the main file's are checked
			if dir, ok := c.dirs[i]; ok && fi == 0 {
				if sev, key, args, bad := dir.ProblemKey(); bad {
					s := Warning
					if sev == basic.Error {
						s = Error
					}
					c.diag(fi, i, dir.Col, dir.End, s, CodeDialect, key, args...)
				}
			}
		case wordAt(trim, 0, "include"):
			c.include(fi, i, off, trim, depth, stack)
		case wordAt(trim, 0, "asm") && asmHeadOK(trim[3:]):
			blk := &asmBlock{head: srcLine{fi, i, text}, rest: trim[3:]}
			closed := false
			for i++; i < len(lines); i++ {
				c.total++
				if isEndAsm(lines[i]) {
					closed = true
					break
				}
				blk.lines = append(blk.lines, srcLine{fi, i, lines[i]})
			}
			if !closed {
				c.diag(fi, blk.head.line, off, off+3, Error, CodeBlock, "sb_asm_no_end")
			}
			c.units = append(c.units, unit{asm: blk, alone: c.noPack})
		default:
			parts := []srcLine{{fi, i, text}}
			for {
				end, rem := codeEnd(text)
				body := strings.TrimRight(text[:end], " \t")
				if rem || !strings.HasSuffix(body, "\\") || i+1 >= len(lines) {
					break
				}
				parts[len(parts)-1].text = body[:len(body)-1]
				i++
				c.total++
				text = lines[i]
				parts = append(parts, srcLine{fi, i, text})
			}
			c.units = append(c.units, unit{parts: parts, alone: c.noPack})
		}
	}
}

// packWord starts the packing directive: "#pack off" gives every statement
// line below it a numbered line of its own, "#pack on" packs again.
const packWord = "#pack"

// isPackDirective tells whether a line (without its indentation) is a
// #pack line.
func isPackDirective(trim string) bool {
	if len(trim) < len(packWord) || !strings.EqualFold(trim[:len(packWord)], packWord) {
		return false
	}
	return len(trim) == len(packWord) || trim[len(packWord)] == ' ' || trim[len(packWord)] == '\t'
}

// packDirective reads a #pack line: on or off, then nothing but a comment.
func (c *compiler) packDirective(fi, line, off int, trim string) {
	rest := strings.TrimLeft(trim[len(packWord):], " \t")
	word := rest
	if i := strings.IndexAny(rest, " \t'"); i >= 0 {
		word = rest[:i]
	}
	tail := strings.TrimSpace(rest[len(word):])
	switch {
	case tail != "" && tail[0] != '\'':
	case strings.EqualFold(word, "off"):
		c.noPack = true
		return
	case strings.EqualFold(word, "on"):
		c.noPack = false
		return
	}
	c.diag(fi, line, off, off+len(strings.TrimRight(trim, " \t")), Error, CodeSyntax, "sb_pack_arg")
}

func isDirective(trim string) bool {
	_, ok := basic.ParseDirective([]byte(trim))
	return ok
}

// asmHeadOK tells whether the text after the word ASM is empty, a number
// or a comment, so a variable like "asm = 1" is not taken for a block.
func asmHeadOK(rest string) bool {
	r := strings.TrimSpace(rest)
	if r == "" || r[0] == '\'' || r[0] == ';' {
		return true
	}
	return r[0] == '$' || r[0] == '%' || isDigit(r[0])
}

func isEndAsm(line string) bool {
	t := strings.TrimLeft(line, " \t")
	if !wordAt(t, 0, "end") {
		return false
	}
	t = strings.TrimLeft(t[3:], " \t")
	if !wordAt(t, 0, "asm") {
		return false
	}
	t = strings.TrimSpace(t[3:])
	return t == "" || t[0] == '\'' || t[0] == ';'
}

func (c *compiler) include(fi, line, off int, trim string, depth int, stack []string) {
	rest := strings.TrimLeft(trim[len("include"):], " \t")
	at := off + len(trim) - len(rest)
	if rest == "" || rest[0] != '"' {
		c.diag(fi, line, off, off+7, Error, CodeInclude, "sb_inc_quote")
		return
	}
	j := strings.IndexByte(rest[1:], '"')
	if j < 0 {
		c.diag(fi, line, at, at+len(rest), Error, CodeInclude, "sb_inc_close")
		return
	}
	name := rest[1 : 1+j]
	after := strings.TrimSpace(rest[j+2:])
	if after != "" && after[0] != '\'' {
		c.diag(fi, line, at+j+2, at+len(rest), Error, CodeInclude, "sb_inc_trailing")
	}
	if name == "" {
		c.diag(fi, line, at, at+2, Error, CodeInclude, "sb_inc_empty")
		return
	}
	path := NormalizePath(name)
	if !isAbs(path) {
		path = NormalizePath(dirOf(c.files[fi]) + name)
	}
	end := at + j + 2
	max := c.opts.MaxIncludeDepth
	if max <= 0 {
		max = defaultIncludeDepth
	}
	switch {
	case c.opts.Root != "" && !within(path, NormalizePath(c.opts.Root)):
		c.diag(fi, line, at, end, Error, CodeInclude, "sb_inc_outside", name)
		return
	case depth+1 > max:
		c.diag(fi, line, at, end, Error, CodeInclude, "sb_inc_deep", itoa(max))
		return
	case c.opts.FS == nil:
		c.diag(fi, line, at, end, Error, CodeInclude, "sb_inc_nofs")
		return
	}
	key := strings.ToLower(path)
	for _, s := range stack {
		if s == key {
			c.diag(fi, line, at, end, Error, CodeInclude, "sb_inc_cycle", path)
			return
		}
	}
	data, err := c.opts.FS.ReadFile(path)
	if err != nil {
		c.diag(fi, line, at, end, Error, CodeInclude, "sb_inc_read", path, err.Error())
		return
	}
	c.loadFile(path, data, depth+1, stack)
}

// within reports whether a normalized path lies inside the normalized folder
// root (case ignored: Windows and macOS folders usually ignore it).
func within(path, root string) bool {
	root = strings.TrimSuffix(root, "/")
	return len(path) > len(root)+1 && path[len(root)] == '/' && strings.EqualFold(path[:len(root)], root) &&
		!strings.HasPrefix(path[len(root)+1:], "../")
}
