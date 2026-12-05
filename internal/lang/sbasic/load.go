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
	lines := splitLines(data)
	for i := 0; i < len(lines); i++ {
		if c.total++; c.total > maxSourceLines {
			if c.total == maxSourceLines+1 {
				c.diag(fi, i, 0, 1, Error, CodeInclude, "the source is too long: over 200000 lines")
			}
			return
		}
		text := lines[i]
		trim := strings.TrimLeft(text, " \t")
		off := len(text) - len(trim)
		switch {
		case isDirective(trim):
			// a #dialect line is no program text; the main file's are checked
			if dir, ok := c.dirs[i]; ok && fi == 0 {
				if sev, msg, bad := dir.Problem(); bad {
					s := Warning
					if sev == basic.Error {
						s = Error
					}
					c.diag(fi, i, dir.Col, dir.End, s, CodeDialect, msg)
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
				c.diag(fi, blk.head.line, off, off+3, Error, CodeBlock, "ASM without its END ASM")
			}
			c.units = append(c.units, unit{asm: blk})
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
			c.units = append(c.units, unit{parts: parts})
		}
	}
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
		c.diag(fi, line, off, off+7, Error, CodeInclude, `include "file" needs the file name in quotes`)
		return
	}
	j := strings.IndexByte(rest[1:], '"')
	if j < 0 {
		c.diag(fi, line, at, at+len(rest), Error, CodeInclude, "the file name has no closing quote")
		return
	}
	name := rest[1 : 1+j]
	after := strings.TrimSpace(rest[j+2:])
	if after != "" && after[0] != '\'' {
		c.diag(fi, line, at+j+2, at+len(rest), Error, CodeInclude, "nothing may follow the file name")
	}
	if name == "" {
		c.diag(fi, line, at, at+2, Error, CodeInclude, "empty file name")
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
	case depth+1 > max:
		c.diag(fi, line, at, end, Error, CodeInclude, "includes nested deeper than "+itoa(max))
		return
	case c.opts.FS == nil:
		c.diag(fi, line, at, end, Error, CodeInclude, "include is not available here: no file access")
		return
	}
	key := strings.ToLower(path)
	for _, s := range stack {
		if s == key {
			c.diag(fi, line, at, end, Error, CodeInclude, "include cycle: "+path+" includes itself")
			return
		}
	}
	data, err := c.opts.FS.ReadFile(path)
	if err != nil {
		c.diag(fi, line, at, end, Error, CodeInclude, "cannot read "+path+": "+err.Error())
		return
	}
	c.loadFile(path, data, depth+1, stack)
}
