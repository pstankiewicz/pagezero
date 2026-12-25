package settings

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
)

// SetEditorMinimap writes "minimap = on" in the [editor] table of the
// settings file at path, creating the file when there is none. Only that one
// line is touched: comments, unknown keys and the order of the file stay, so
// a toggle in the window never rewrites what the user wrote.
func SetEditorMinimap(path string, on bool) error {
	return setEditorBool(path, "minimap", on)
}

// SetUILanguage writes "language" in the [ui] table of the settings file at
// path, touching only that line.
func SetUILanguage(path, tag string) error {
	if err := (Settings{UI: UI{Language: tag}}).Validate(); err != nil {
		return err
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "ui", "language", tomlString(tag))
	})
}

// SetUITheme writes "theme" in the [ui] table of the settings file at path,
// touching only that line.
func SetUITheme(path, id string) error {
	if err := checkThemeID(id); err != nil {
		return err
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "ui", "theme", tomlString(id))
	})
}

// SetUIReduceMotion writes "reduce_motion" in the [ui] table of the
// settings file at path (MotionSystem, MotionReduce or MotionFull),
// touching only that line.
func SetUIReduceMotion(path, mode string) error {
	switch mode {
	case MotionSystem, MotionReduce, MotionFull:
	default:
		return fmt.Errorf("settings: ui.reduce_motion %q is not system, on or off", mode)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "ui", "reduce_motion", tomlString(mode))
	})
}

// SetEditorWordWrap writes "word_wrap" in the [editor] table: "text", "on" or
// "off" (see Editor.WordWrap), touching only that line.
func SetEditorWordWrap(path, mode string) error {
	switch mode {
	case "text", "on", "off":
	default:
		return fmt.Errorf("settings: editor.word_wrap %q is not text, on or off", mode)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "editor", "word_wrap", tomlString(mode))
	})
}

// SetEditorBasicCost writes "basic_cost = on" in the [editor] table.
func SetEditorBasicCost(path string, on bool) error {
	return setEditorBool(path, "basic_cost", on)
}

// SetEditorAsmInfo writes "asm_info = on" in the [editor] table, like
// SetEditorMinimap does for the minimap.
func SetEditorAsmInfo(path string, on bool) error {
	return setEditorBool(path, "asm_info", on)
}

// SetEditorInlayHints writes "inlay_hints = on" in the [editor] table.
func SetEditorInlayHints(path string, on bool) error {
	return setEditorBool(path, "inlay_hints", on)
}

// SetEditorAutoNumber writes "auto_number = on" in the [editor] table.
func SetEditorAutoNumber(path string, on bool) error {
	return setEditorBool(path, "auto_number", on)
}

// SetEditorGitMarkers writes "git_markers = on" in the [editor] table, like
// SetEditorMinimap does for the minimap.
func SetEditorGitMarkers(path string, on bool) error {
	return setEditorBool(path, "git_markers", on)
}

// SetEditorStickyScroll writes "sticky_scroll = on" in the [editor] table.
func SetEditorStickyScroll(path string, on bool) error {
	return setEditorBool(path, "sticky_scroll", on)
}

// SetEditorBreadcrumbs writes "breadcrumbs = on" in the [editor] table.
func SetEditorBreadcrumbs(path string, on bool) error {
	return setEditorBool(path, "breadcrumbs", on)
}

// SetEditorPixelFont writes "pixel_font = on" in the [editor] table.
func SetEditorPixelFont(path string, on bool) error {
	return setEditorBool(path, "pixel_font", on)
}

// SetEditorPetsciiGlyphs writes "petscii_glyphs = on" in the [editor] table.
func SetEditorPetsciiGlyphs(path string, on bool) error {
	return setEditorBool(path, "petscii_glyphs", on)
}

// SetEditorVim writes "vim = on" in the [editor] table.
func SetEditorVim(path string, on bool) error {
	return setEditorBool(path, "vim", on)
}

// SetGuideEnabled writes "enabled" in the [guide] table, touching only that
// line.
func SetGuideEnabled(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "guide", "enabled", fmt.Sprint(on))
	})
}

// SetSIDHVSCPath writes "hvsc_path" in the [sid] table of the settings file at
// path (creating the file when there is none), touching only that line.
func SetSIDHVSCPath(path, value string) error {
	if err := checkValue(value); err != nil {
		return fmt.Errorf("settings: sid.hvsc_path: %w", err)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "sid", "hvsc_path", tomlString(value))
	})
}

// tomlString quotes a value as a TOML basic string: backslashes (Windows
// paths), quotes and control characters are escaped.
func tomlString(v string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range v {
		switch {
		case r == '\\' || r == '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7F:
			fmt.Fprintf(&b, "\\u%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func setEditorBool(path, key string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "editor", key, fmt.Sprint(on))
	})
}

// editSettingsText reads the settings file at path (empty when there is
// none), lets f change its text and writes the result atomically (a temporary
// file renamed over it). Nothing is written when f fails or when the result
// would not load (an *EditError).
func editSettingsText(path string, f func(text string) (string, error)) error {
	observeWrite(path)
	var data []byte
	fh, err := fsutil.OpenRegular(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("settings: %w", err)
	default:
		data, err = io.ReadAll(io.LimitReader(fh, MaxFileSize+1))
		fh.Close()
		if err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		if len(data) > MaxFileSize {
			return fmt.Errorf("settings: %s is larger than %d bytes", path, MaxFileSize)
		}
	}
	_, _, inErr := Parse(data)
	out, err := f(string(data))
	if err != nil {
		return err
	}
	// The general guard (R65E-B1): never write a file that Load refuses. A
	// file that does not load now is written only when the edit repairs it.
	if _, _, outErr := Parse([]byte(out)); outErr != nil {
		if inErr != nil {
			return newEditError(EditBroken, "", inErr)
		}
		return newEditError(EditWouldBreak, "", outErr)
	}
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
	if err := renameRetry(name, path); err != nil {
		os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	notifyWritten(path, out)
	return nil
}

// valueEnd returns the index of the last line of the value that starts on
// line i: that line, unless the value opens an array or a multi-line string
// that goes on. One pass over the characters.
func valueEnd(lines []string, i int) int {
	depth := 0
	var quote byte // ' or " inside a one-line string
	multi := ""    // three quotes, inside a multi-line string
	_, v, _ := strings.Cut(lines[i], "=")
	for j := i; j < len(lines); j++ {
		l := v
		if j > i {
			l = lines[j]
		}
		for k := 0; k < len(l); k++ {
			c := l[k]
			switch {
			case multi != "":
				if strings.HasPrefix(l[k:], multi) {
					multi, k = "", k+2
				} else if c == '\\' && multi[0] == '"' {
					k++
				}
			case quote != 0:
				if c == '\\' && quote == '"' {
					k++
				} else if c == quote {
					quote = 0
				}
			case c == '#':
				k = len(l)
			case c == '"' || c == '\'':
				if t := string([]byte{c, c, c}); strings.HasPrefix(l[k:], t) {
					multi, k = t, k+2
				} else {
					quote = c
				}
			case c == '[':
				depth++
			case c == ']':
				depth--
			}
		}
		quote = 0 // a one-line string ends with its line
		if depth <= 0 && multi == "" {
			return j
		}
	}
	return len(lines) - 1
}
