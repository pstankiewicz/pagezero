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

// renameInText rewrites the path strings of the values of pathKeys. Arrays
// may span lines. A string with a backslash is not a valid project path and
// is left alone.
func renameInText(text, from, to string, fold bool) (string, int) {
	var b strings.Builder
	count := 0
	depth := 0 // open brackets of a path value that goes on in the next line
	for len(text) > 0 {
		line := text
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i+1], text[i+1:]
		} else {
			text = ""
		}
		active := depth > 0
		start := 0
		if !active {
			t := strings.TrimLeft(line, " \t")
			k := strings.IndexByte(t, '=')
			if k > 0 && pathKeys[strings.TrimSpace(t[:k])] {
				active = true
				start = len(line) - len(t) + k + 1
			}
		}
		if !active {
			b.WriteString(line)
			continue
		}
		b.WriteString(line[:start])
		i := start
	scan:
		for i < len(line) {
			switch c := line[i]; c {
			case '#':
				break scan
			case '[':
				depth++
			case ']':
				if depth > 0 {
					depth--
				}
			case '"', '\'':
				j := i + 1
				for j < len(line) && line[j] != c {
					if c == '"' && line[j] == '\\' {
						j++
					}
					j++
				}
				if j >= len(line) {
					break scan // unterminated: leave the rest
				}
				val := line[i+1 : j]
				if nv, ok := renamedValue(val, from, to, fold); ok && !strings.Contains(val, `\`) {
					b.WriteString(line[start:i])
					b.WriteString(string(c) + nv + string(c))
					start = j + 1
					count++
				}
				i = j
			}
			i++
		}
		b.WriteString(line[start:])
	}
	return b.String(), count
}
