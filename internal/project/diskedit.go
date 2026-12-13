package project

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Errors of AddDiskFile.
var (
	ErrNotDiskTarget = errors.New("project: the target is not a disk or tape target")
	ErrDiskFileDup   = errors.New("project: the file is on the target already")
)

// DiskTargets lists the targets that write a disk image or a tape.
func (p *Project) DiskTargets() []*Target {
	var out []*Target
	for i := range p.Targets {
		if p.Targets[i].Language == LangDisk {
			out = append(out, &p.Targets[i])
		}
	}
	return out
}

// TargetWritingTo returns the disk target whose output is the given
// project-relative slash path.
func (p *Project) TargetWritingTo(rel string) (*Target, bool) {
	fold := FoldCase()
	for _, t := range p.DiskTargets() {
		if samePath(t.Output, rel, fold) {
			return t, true
		}
	}
	return nil, false
}

// AddDiskFile lists the project file rel (a slash path) in the "files" of the
// disk target with the given name, in pagezero.toml of the folder root. It
// edits the text of that one entry only; the other lines, the comments and
// the line ends are kept. The result must load again as a valid project, so
// a file that does not exist or leaves the project is refused and nothing is
// written.
func AddDiskFile(root, target, rel string) error {
	return editFile(root, func(text string, p *Project) (string, error) {
		t, ok := p.Target(target)
		if !ok || t.Language != LangDisk {
			return "", ErrNotDiskTarget
		}
		for _, f := range t.Files {
			if samePath(f.Path, rel, FoldCase()) {
				return "", ErrDiskFileDup
			}
		}
		abs, err := p.Resolve(rel)
		if err != nil {
			return "", err
		}
		if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() {
			return "", fmt.Errorf("project: %s is not a file of the project", rel)
		}
		return addDiskFileText(text, t.Name, "{ path = "+tomlString(rel)+" }")
	})
}

// tomlCode returns the part of a line before a comment that starts outside
// a string.
func tomlCode(l string) string {
	var quote byte
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			return l[:i]
		}
	}
	return l
}

// bracketScan walks the code of one line and returns the bracket depth after
// it, starting from depth, and the index of the "]" that brings the depth to
// zero (-1 when none does).
func bracketScan(l string, depth int) (int, int) {
	var quote byte
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			return depth, -1
		case c == '[':
			depth++
		case c == ']':
			depth--
			if depth == 0 {
				return depth, i
			}
		}
	}
	return depth, -1
}

func tomlKey(l, key string) (string, bool) {
	t := strings.TrimLeft(l, " \t")
	if !strings.HasPrefix(t, key) {
		return "", false
	}
	after := strings.TrimLeft(t[len(key):], " \t")
	if after == "" || after[0] != '=' {
		return "", false
	}
	return strings.TrimSpace(tomlCode(after[1:])), true
}

func unquoteSimple(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

func lineEnd(l string) string {
	switch {
	case strings.HasSuffix(l, "\r\n"):
		return "\r\n"
	case strings.HasSuffix(l, "\n"):
		return "\n"
	}
	return ""
}

func addDiskFileText(text, target, item string) (string, error) {
	eol := "\n"
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		eol = "\r\n"
	}
	lines := strings.SplitAfter(text, "\n")
	// Find the block of the target.
	start, end := -1, len(lines)
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(tomlCode(lines[i]))
		if start < 0 {
			if t != "[[targets]]" {
				continue
			}
			for j := i + 1; j < len(lines); j++ {
				tj := strings.TrimSpace(tomlCode(lines[j]))
				if strings.HasPrefix(tj, "[") && strings.HasSuffix(tj, "]") && !strings.Contains(tj, "=") {
					break
				}
				if v, ok := tomlKey(lines[j], "name"); ok && unquoteSimple(v) == target {
					start = i
					break
				}
			}
			continue
		}
		if i > start && strings.HasPrefix(t, "[") && !strings.Contains(t, "=") {
			end = i
			break
		}
	}
	if start < 0 {
		return "", errors.New("project: the entry of the target could not be found in the text")
	}
	// The files key.
	for i := start + 1; i < end; i++ {
		v, ok := tomlKey(lines[i], "files")
		if !ok {
			continue
		}
		if !strings.HasPrefix(v, "[") {
			return "", ErrUnsafeEdit
		}
		// Find the line and the column of the closing bracket.
		depth := 0
		for k := i; k < end; k++ {
			src := lines[k]
			from := 0
			if k == i {
				from = strings.IndexByte(src, '=') + 1
			}
			var c int
			depth, c = bracketScan(src[from:], depth)
			if c < 0 {
				continue
			}
			c += from
			return insertItem(lines, i, k, c, item, eol)
		}
		return "", ErrUnsafeEdit
	}
	// No files key: a new line after the last line with content.
	last := start
	for i := start; i < end; i++ {
		if strings.TrimSpace(tomlCode(lines[i])) != "" {
			last = i
		}
	}
	if lineEnd(lines[last]) == "" {
		lines[last] += eol
	}
	lines[last] += "files = [" + item + "]" + eol
	return strings.Join(lines, ""), nil
}

// insertItem adds item before the "]" at column c of line k, where the array
// starts at line first.
func insertItem(lines []string, first, k, c int, item, eol string) (string, error) {
	l := lines[k]
	before := strings.TrimRight(l[:c], " \t")
	if strings.TrimSpace(before) == "" && k > first {
		// The bracket stands alone on its line: the item gets a line of its
		// own after the last element, which must end with a comma.
		prev := k - 1
		for prev > first && strings.TrimSpace(tomlCode(lines[prev])) == "" {
			prev--
		}
		indent := "  "
		code := strings.TrimRight(tomlCode(lines[prev]), " \t\r\n")
		if prev == first {
			indent = leadingSpace(l) + "  "
		} else {
			indent = leadingSpace(lines[prev])
			if !strings.HasSuffix(code, ",") {
				full := lines[prev]
				lines[prev] = code + "," + full[len(code):]
			}
		}
		lines[k] = indent + item + "," + eol + l
		return strings.Join(lines, ""), nil
	}
	// The element goes on the line of the bracket.
	sep := ", "
	body := before
	if k == first {
		// Only what follows the opening bracket counts.
		body = strings.TrimPrefix(strings.TrimSpace(before[strings.IndexByte(before, '=')+1:]), "[")
	}
	switch t := strings.TrimSpace(body); {
	case t == "":
		sep = ""
	case strings.HasSuffix(t, ","):
		sep = " "
	}
	lines[k] = before + sep + item + l[c:]
	return strings.Join(lines, ""), nil
}

func leadingSpace(l string) string {
	return l[:len(l)-len(strings.TrimLeft(l, " \t"))]
}
