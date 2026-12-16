package project

import (
	"errors"
	"fmt"
	"strings"
)

// SetTargetPack writes pack = "<id>" into the target of the project file of
// the folder root (id "" removes the key) and returns the packer the target
// had before, so that the caller can undo the change. Only that line changes:
// other lines, comments and the line ends are kept. The result must load as
// a valid project (pack_options of another packer, for instance, would not);
// if it does not, or the key has a form the edit does not handle, nothing is
// written.
func SetTargetPack(root, target, id string) (prev string, err error) {
	if id != "" && !validPackID(id) {
		return "", fmt.Errorf("project: invalid packer name %q", id)
	}
	err = editFile(root, func(text string, p *Project) (string, error) {
		t, ok := p.Target(target)
		if !ok {
			return "", fmt.Errorf("project: no target %q", target)
		}
		prev = t.Pack
		return setTargetPackText(text, target, id)
	})
	return prev, err
}

func setTargetPackText(text, target, id string) (string, error) {
	eol := "\n"
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		eol = "\r\n"
	}
	lines := strings.SplitAfter(text, "\n")
	start, end := -1, len(lines)
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(tomlCode(lines[i]))
		if start < 0 {
			if t != "[[targets]]" {
				continue
			}
			for j := i + 1; j < len(lines); j++ {
				tj := strings.TrimSpace(tomlCode(lines[j]))
				if strings.HasPrefix(tj, "[") && !strings.Contains(tj, "=") {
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
	anchor := -1 // the line a new key goes after: output, else name
	for i := start + 1; i < end; i++ {
		l := lines[i]
		if v, ok := tomlKey(l, "pack"); ok {
			if len(v) < 2 || (v[0] != '"' && v[0] != '\'') || v[len(v)-1] != v[0] {
				return "", ErrUnsafeEdit
			}
			if id == "" {
				lines = append(lines[:i], lines[i+1:]...)
				return strings.Join(lines, ""), nil
			}
			// keep what comes after the value (a comment) and the line end
			code := tomlCode(l)
			cut := strings.LastIndex(code, v) + len(v)
			lines[i] = l[:strings.LastIndex(code, v)] + tomlString(id) + l[cut:]
			return strings.Join(lines, ""), nil
		}
		if _, ok := tomlKey(l, "output"); ok {
			anchor = i
		} else if _, ok := tomlKey(l, "name"); ok && anchor < 0 {
			anchor = i
		}
	}
	if id == "" {
		return strings.Join(lines, ""), nil
	}
	if anchor < 0 {
		anchor = start
	}
	if lineEnd(lines[anchor]) == "" {
		lines[anchor] += eol
	}
	lines = append(lines, "")
	copy(lines[anchor+2:], lines[anchor+1:])
	lines[anchor+1] = "pack = " + tomlString(id) + eol
	return strings.Join(lines, ""), nil
}
