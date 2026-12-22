package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
)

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
	return renameInTextKeys(text, from, to, fold, pathKeys)
}

// renameInTextKeys is renameInText for the path strings of the given keys.
func renameInTextKeys(text, from, to string, fold bool, keys map[string]bool) (string, int) {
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
			cur = keys[strings.TrimSpace(text[i:j])]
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

// RenamePathsIn is RenamePaths for another TOML file of the project (such as
// vars.toml or a game test): rel is its project-relative slash path and keys
// the names of the keys whose strings are project paths. The file must lie in
// the project folder (no "..", no absolute path) and must be a regular file.
// It returns the number of paths changed (0 writes nothing). A file that
// is reached through a link out of the project is refused with ErrOutside,
// one without write permission is left alone with ErrReadOnly.
func RenamePathsIn(root, rel string, keys []string, from, to string) (int, error) {
	return RenamePathsInKeep(root, rel, keys, from, to, nil)
}

// Errors of RenamePathsIn for a file left alone.
var (
	ErrRenameOutside  = errors.New("outside the project folder")
	ErrRenameReadOnly = errors.New("read-only file")
)

// RenamePathsInKeep is RenamePathsIn; keep (when not nil) gets the old text
// of the file just before it is rewritten, for the local history.
func RenamePathsInKeep(root, rel string, keys []string, from, to string, keep func(old []byte)) (int, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, `\`) {
		return 0, fmt.Errorf("project: %q is not a project path", rel)
	}
	for _, el := range strings.Split(rel, "/") {
		if el == ".." || el == "" {
			return 0, fmt.Errorf("project: %q is not a project path", rel)
		}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return 0, err
	}
	name := filepath.Join(abs, filepath.FromSlash(rel))
	if !Inside(abs, filepath.Dir(name)) {
		return 0, ErrRenameOutside
	}
	fi, err := os.Lstat(name)
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() {
		return 0, fmt.Errorf("project: %s is not a regular file", rel)
	}
	f, err := fsutil.OpenRegular(name)
	if err != nil {
		return 0, err
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	f.Close()
	if err != nil {
		return 0, err
	}
	if len(data) > MaxFileSize {
		return 0, fmt.Errorf("project: %s is larger than %d bytes", rel, MaxFileSize)
	}
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	out, n := renameInTextKeys(string(data), from, to, FoldCase(), set)
	if n == 0 || len(out) > MaxFileSize || bytes.Equal([]byte(out), data) {
		return 0, nil
	}
	if fi.Mode().Perm()&0o222 == 0 {
		return 0, ErrRenameReadOnly
	}
	if keep != nil {
		keep(data)
	}
	werr := fsutil.WriteAtomic(name, fi.Mode().Perm(), func(w io.Writer) error {
		_, err := io.WriteString(w, out)
		return err
	})
	if werr != nil {
		return 0, werr
	}
	return n, nil
}
