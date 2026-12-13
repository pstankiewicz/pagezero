package project

import (
	"fmt"
	"strings"
)

// SetDriveCode adds a file (project-relative, slash-separated) to the
// [debug] drive_code list of the project file of the folder root, or removes
// it. Only the drive_code line changes (or is added, with a [debug] table
// when there is none at the end of the file); comments, the order and the
// line ends (LF or CRLF) are kept. A list in a form the edit does not handle
// (spread over lines, dotted keys) gives [ErrUnsafeEdit] and the file stays
// as it is. The result must load again as a valid project.
func SetDriveCode(root, rel string, on bool) error {
	rel = strings.ReplaceAll(rel, `\`, "/")
	if err := CheckRelPath(rel); err != nil {
		return err
	}
	return editFile(root, func(text string, p *Project) (string, error) {
		var list []string
		has := false
		for _, f := range p.Debug.DriveCode {
			if f == rel {
				has = true
				if !on {
					continue
				}
			}
			list = append(list, f)
		}
		if on && !has {
			if len(list) >= MaxDriveCode {
				return "", fmt.Errorf("project: too many drive code files (limit %d)", MaxDriveCode)
			}
			list = append(list, rel)
		}
		if on == has {
			return text, nil
		}
		out, err := setDriveCodeText(text, list)
		if err != nil {
			return "", err
		}
		// A form the scanner misread must not be written.
		q, err := Parse([]byte(out), p.Root)
		if err != nil {
			return "", err
		}
		if strings.Join(q.Debug.DriveCode, "\x00") != strings.Join(list, "\x00") {
			return "", ErrUnsafeEdit
		}
		return out, nil
	})
}

func setDriveCodeText(text string, list []string) (string, error) {
	eol := "\n"
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		eol = "\r\n"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range list {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(tomlString(f))
	}
	b.WriteByte(']')
	value := b.String()

	lines := strings.SplitAfter(text, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	// The [debug] table: from its header to the next table header.
	start, end := -1, len(lines)
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "[") {
			if start < 0 && strings.HasPrefix(t, "debug.") {
				return "", ErrUnsafeEdit
			}
			continue
		}
		if start >= 0 {
			end = i
			break
		}
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.SplitN(t, "#", 2)[0]), "]"))
		if name == "[debug" {
			start = i
		}
	}
	if start < 0 {
		var o strings.Builder
		o.WriteString(strings.Join(lines, ""))
		if len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "\n") {
			o.WriteString(eol)
		}
		if len(lines) > 0 {
			o.WriteString(eol)
		}
		o.WriteString("[debug]" + eol + "drive_code = " + value + eol)
		return o.String(), nil
	}
	last := start // the last key line of the table
	for i := start + 1; i < end; i++ {
		t := strings.TrimLeft(lines[i], " \t")
		if tt := strings.TrimSpace(t); tt != "" && !strings.HasPrefix(tt, "#") {
			last = i
		}
		if !strings.HasPrefix(t, "drive_code") {
			continue
		}
		after := strings.TrimLeft(t[len("drive_code"):], " \t")
		if after == "" || after[0] != '=' {
			return "", ErrUnsafeEdit
		}
		vstart := len(lines[i]) - len(strings.TrimLeft(after[1:], " \t"))
		rest, ok := afterArray(lines[i][vstart:])
		if !ok {
			return "", ErrUnsafeEdit
		}
		lines[i] = lines[i][:vstart] + value + rest
		return strings.Join(lines, ""), nil
	}
	ins := last + 1
	if !strings.HasSuffix(lines[last], "\n") {
		lines[last] += eol
	}
	lines = append(lines, "")
	copy(lines[ins+1:], lines[ins:])
	lines[ins] = "drive_code = " + value + eol
	return strings.Join(lines, ""), nil
}

// afterArray returns what follows a one-line array of strings at the start
// of v (the spaces, the comment and the line end), or false when v is not
// one.
func afterArray(v string) (string, bool) {
	if v == "" || v[0] != '[' {
		return "", false
	}
	for i := 1; i < len(v); i++ {
		switch c := v[i]; c {
		case '"', '\'':
			for i++; i < len(v) && v[i] != c; i++ {
				if c == '"' && v[i] == '\\' {
					i++
				}
			}
			if i >= len(v) {
				return "", false
			}
		case ']':
			return v[i+1:], true
		case '#', '\n', '\r':
			return "", false
		}
	}
	return "", false
}
