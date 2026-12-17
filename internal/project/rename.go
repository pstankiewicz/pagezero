package project

import "strings"

// pathKeys are the keys of pagezero.toml whose strings are project-relative
// paths: sources, include_dirs, output, eapi, [debug] drive_code, a disk
// "files" or cartridge "chips" path, a loader part or music file, a music
// song and the file and out of a [[tiles]] entry.
var pathKeys = map[string]bool{
	"sources": true, "include_dirs": true, "drive_code": true,
	"output": true, "eapi": true, "path": true, "file": true,
	"song": true, "out": true,
}

// RenamePaths makes every path of the project file of the folder root that is
// the project-relative slash path from, or lies below it, point to the same
// place below to. It is for a rename or a move of a file or folder. It edits
// the text of those strings only; comments, order and line ends stay. The
// result must load again as a valid project, else nothing is written. It
// returns the number of paths it changed (0 writes nothing).
func RenamePaths(root, from, to string) (int, error) {
	n := 0
	err := editFile(root, func(text string, _ *Project) (string, error) {
		out, c := renameInText(text, from, to, FoldCase())
		n = c
		return out, nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// renamedValue gives the new form of a path value, or false when it is not the
// renamed entry or below it.
func renamedValue(v, from, to string, fold bool) (string, bool) {
	if len(v) < len(from) {
		return "", false
	}
	head := v[:len(from)]
	if !samePath(head, from, fold) {
		return "", false
	}
	rest := v[len(from):]
	if rest != "" && rest[0] != '/' {
		return "", false
	}
	return to + rest, true
}

// renameInText rewrites the path strings of the values of pathKeys, in
// arrays, in inline tables ({ path = "x" }) and over several lines. A string
// with a backslash is not a valid project path and is left alone. It reads
// the text once, left to right.
func renameInText(text, from, to string, fold bool) (string, int) {
	type frame struct {
		table bool // an inline table, else an array
		saved bool // cur before the frame was opened
	}
	var (
		b       strings.Builder
		stack   []frame
		cur     bool // the value being read belongs to a path key
		keyNext = true
		count   int
	)
	i, n := 0, len(text)
	for i < n {
		c := text[i]
		switch {
		case c == '\n':
			b.WriteByte(c)
			i++
			if len(stack) == 0 {
				keyNext = true
			}
		case c == '#':
			j := strings.IndexByte(text[i:], '\n')
			if j < 0 {
				j = n - i
			}
			b.WriteString(text[i : i+j])
			i += j
		case keyNext && len(stack) == 0 && c == '[': // a table header: skip the line
			j := strings.IndexByte(text[i:], '\n')
			if j < 0 {
				j = n - i
			}
			b.WriteString(text[i : i+j])
			i += j
			cur = false
		case keyNext && (c == ' ' || c == '\t' || c == '\r' || c == ','):
			b.WriteByte(c)
			i++
		case keyNext && c != '"' && c != '\'' && c != '}':
			j := i
			for j < n && text[j] != '=' && text[j] != '\n' {
				j++
			}
			cur = pathKeys[strings.TrimSpace(text[i:j])]
			keyNext = false
			if j < n && text[j] == '=' {
				j++
			}
			b.WriteString(text[i:j])
			i = j
		case c == '[':
			stack = append(stack, frame{false, cur})
			b.WriteByte(c)
			i++
		case c == '{':
			stack = append(stack, frame{true, cur})
			cur, keyNext = false, true
			b.WriteByte(c)
			i++
		case c == ']' || c == '}':
			if k := len(stack); k > 0 {
				cur = stack[k-1].saved
				stack = stack[:k-1]
			}
			keyNext = false
			b.WriteByte(c)
			i++
		case c == ',':
			if k := len(stack); k > 0 && stack[k-1].table {
				keyNext = true
			}
			b.WriteByte(c)
			i++
		case c == '"' || c == '\'':
			j := i + 1
			for j < n && text[j] != c && text[j] != '\n' {
				if c == '"' && text[j] == '\\' {
					j++
				}
				j++
			}
			if j >= n || text[j] != c {
				b.WriteString(text[i:j])
				i = j
				break
			}
			val := text[i+1 : j]
			if nv, ok := renamedValue(val, from, to, fold); ok && cur && !strings.Contains(val, `\`) {
				b.WriteString(string(c) + nv + string(c))
				count++
			} else {
				b.WriteString(text[i : j+1])
			}
			i = j + 1
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), count
}
