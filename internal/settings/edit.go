package settings

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SetEditorMinimap writes "minimap = on" in the [editor] table of the
// settings file at path, creating the file when there is none. Only that one
// line is touched: comments, unknown keys and the order of the file stay, so
// a toggle in the window never rewrites what the user wrote.
func SetEditorMinimap(path string, on bool) error {
	return setEditorBool(path, "minimap", on)
}

// SetEditorAsmInfo writes "asm_info = on" in the [editor] table, like
// SetEditorMinimap does for the minimap.
func SetEditorAsmInfo(path string, on bool) error {
	return setEditorBool(path, "asm_info", on)
}

// SetEditorGitMarkers writes "git_markers = on" in the [editor] table, like
// SetEditorMinimap does for the minimap.
func SetEditorGitMarkers(path string, on bool) error {
	return setEditorBool(path, "git_markers", on)
}

func setEditorBool(path, key string, on bool) error {
	var data []byte
	f, err := os.Open(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("settings: %w", err)
	default:
		data, err = io.ReadAll(io.LimitReader(f, MaxFileSize+1))
		f.Close()
		if err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		if len(data) > MaxFileSize {
			return fmt.Errorf("settings: %s is larger than %d bytes", path, MaxFileSize)
		}
	}
	out := setTableKey(string(data), "editor", key, fmt.Sprint(on))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	name := tmp.Name()
	if _, err := tmp.WriteString(out); err != nil {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

// setTableKey sets "key = value" in [table] of TOML text: it replaces the
// line of the key if the table has one, else adds the line at the end of the
// table, else adds the table. One pass over the lines, no pattern matching.
func setTableKey(text, table, key, value string) string {
	lines := strings.Split(text, "\n")
	in := false
	last := -1 // the last non-blank line of [table]
	for i, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "["):
			in = t == "["+table+"]" || strings.HasPrefix(t, "["+table+"]") && strings.HasPrefix(strings.TrimSpace(t[len(table)+2:]), "#")
			if in {
				last = i
			}
		case in && t != "":
			name, _, ok := strings.Cut(t, "=")
			if ok && strings.TrimSpace(name) == key {
				lines[i] = key + " = " + value
				return strings.Join(lines, "\n")
			}
			last = i
		}
	}
	if last >= 0 {
		lines = append(lines[:last+1], append([]string{key + " = " + value}, lines[last+1:]...)...)
		return strings.Join(lines, "\n")
	}
	out := strings.TrimRight(text, "\n")
	if out != "" {
		out += "\n\n"
	}
	return out + "[" + table + "]\n" + key + " = " + value + "\n"
}
