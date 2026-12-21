package ui

import (
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// maxReload caps what a tab of a text file reads back after an edit.
const maxReload = 1 << 20

// tomlDoc is the open document of the project's pagezero.toml, or nil.
func (s *state) tomlDoc() *openDoc {
	p := s.ws.Project
	if p == nil {
		return nil
	}
	return s.docByPath(filepath.Join(p.Root, project.FileName))
}

// tomlEditBlocked is the text to show when pagezero.toml may not be edited on
// disk now: its tab holds changes that are not saved, and writing under it
// would lose them (or the next Save would lose the edit). Empty when the
// edit may go ahead. Every code path that edits pagezero.toml on disk asks
// this first and calls tomlEdited after a successful write.
func (s *state) tomlEditBlocked() string {
	if od := s.tomlDoc(); od != nil && od.doc.Buf.Modified() {
		return s.tr.T("toml_open_dirty")
	}
	return ""
}

// tomlEdited reloads the tab of pagezero.toml (when one is open and clean)
// from the file after an edit on disk, so a later Save cannot write the old
// text over the edit.
func (s *state) tomlEdited() {
	if p := s.ws.Project; p != nil {
		s.docReloaded(filepath.Join(p.Root, project.FileName))
	}
}

// docReloaded reloads the tab of the text file at path (when one is open and
// clean) after something else wrote the file on disk, so a later edit and
// Save cannot write the old text over the new file. It is the one helper
// every export, replace and edit of a file on disk calls afterwards.
func (s *state) docReloaded(path string) {
	if od := s.docByPath(path); od != nil {
		s.reloadFromDisk(od)
	}
	s.binReloaded(path)
}

// reloadFromDisk is docReloaded for a document that is known: a clean one
// takes the text of its file (up to maxReload bytes) through reloadDoc.
func (s *state) reloadFromDisk(od *openDoc) {
	if od.doc.Buf.Modified() {
		return
	}
	now := statSig(od.doc.Path)
	f, err := fsutil.OpenRegular(od.doc.Path)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReload+1))
	if err != nil || len(data) > maxReload {
		return
	}
	_ = s.reloadDoc(od, buffer.New(data), now, false)
}

// writeBlocked is the text to show when the file at abs may not be written
// now: a tab holds unsaved changes to it (writing under it would lose them,
// or the next Save would lose the write), or a graphics tab has it open.
// Empty when the write may go ahead; call docReloaded after it.
func (s *state) writeBlocked(abs string) string {
	if od := s.docByPath(abs); od != nil && od.doc.Buf.Modified() {
		return s.tr.TF("replace_open_dirty", map[string]any{"Name": filepath.Base(abs)})
	}
	for _, t := range s.gfx.tabs {
		if t.link == nil && t.bin == nil && t.ed.File.Path != "" && sameFile(t.ed.File.Path, abs) {
			return s.tr.TF("replace_open_gfx", map[string]any{"Name": filepath.Base(abs)})
		}
	}
	for _, b := range s.binSubjects() {
		if b.dirty && sameFile(b.path, abs) && !(b.g == &s.mus.sfx.fg && s.mus.sfx.writing) {
			return s.tr.TF("replace_open_dirty", map[string]any{"Name": filepath.Base(abs)})
		}
	}
	return ""
}

// tomlFailed shows why an edit of pagezero.toml was refused and offers to open
// the file, at the mistake when err names one (a TOML syntax error).
func (s *state) tomlFailed(text string, err error) {
	s.status = text
	if s.ws.Project == nil {
		return
	}
	line, col := tomlErrPos(err, s.readTomlFile(s.ws.Project.Root))
	s.notify(notice{kind: toastError, key: "toml-edit", text: text, acts: []toastAct{{
		label: s.tr.T("toml_open_action"), primary: true,
		act: func() { s.openFileLine(project.FileName, line, col) },
	}}})
}

// readTomlFile is the text of pagezero.toml in dir (at most 1 MiB), or "".
func (s *state) readTomlFile(dir string) string {
	f, err := fsutil.OpenRegular(filepath.Join(dir, project.FileName))
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxReload))
	if err != nil {
		return ""
	}
	return string(b)
}

// tomlErrPos is the line (1-based) and column (0-based) of the mistake that
// err names in pagezero.toml (src is its text), or the start of the file. A
// validation issue that names a field ("targets[0].output") is placed at that
// key, or at the nearest table or key above it that exists.
func tomlErrPos(err error, src string) (line, col int) {
	line, col = 1, 0
	var pe toml.ParseError
	var ve *project.ValidationError
	switch {
	case errors.As(err, &pe):
		line, col = pe.Position.Line, max(pe.Position.Col-1, 0)
	case errors.As(err, &ve):
		for _, is := range ve.Issues {
			if is.Key == "prj_syntax" && is.Line > 0 {
				line, col = is.Line, max(is.Col-1, 0)
				return line, col
			}
		}
		var at map[string]int // built once, on the first issue that names a field
		for _, is := range ve.Issues {
			if is.Field == "" {
				continue
			}
			if at == nil {
				at = tomlFieldLines(src)
			}
			if l := tomlLookup(at, is.Field); l > 0 {
				return l, 0
			}
		}
	}
	return line, col
}

// isTomlErr is true when err is a mistake in the text of pagezero.toml (a
// syntax error or a validation issue), so that opening the file helps.
func isTomlErr(err error) bool {
	var pe toml.ParseError
	var ve *project.ValidationError
	return errors.As(err, &pe) || errors.As(err, &ve)
}

// tomlFieldLine finds the line (1-based) where a field such as
// "targets[0].output" is set in the TOML text src: its key, else its table
// header, else the nearest parent that is there. 0 when nothing fits. The scan
// is one pass over the lines. It knows [table], [[array of tables]] and dotted
// keys; it does not read inside inline tables or multi-line values.
func tomlFieldLine(src, field string) int {
	return tomlLookup(tomlFieldLines(src), field)
}

// tomlStripIndex drops the "[n]" array indices of a canonical field name
// ("targets[0].output" -> "targets.output").
func tomlStripIndex(k string) string {
	if !strings.Contains(k, "[") {
		return k
	}
	var b strings.Builder
	for i := 0; i < len(k); i++ {
		if k[i] == '[' {
			if j := strings.IndexByte(k[i:], ']'); j > 0 {
				i += j
				continue
			}
		}
		b.WriteByte(k[i])
	}
	return b.String()
}

// tomlFieldLines maps every key and table header of src to its first line,
// both with array indices ("targets[1].output") and without
// ("targets.output", first element wins), because the decoder reports
// unknown keys without indices.
func tomlFieldLines(src string) map[string]int {
	at := map[string]int{} // canonical field -> first line
	put := func(k string, line int) {
		if _, ok := at[k]; !ok {
			at[k] = line
		}
		put2 := tomlStripIndex(k)
		if _, ok := at[put2]; !ok {
			at[put2] = line
		}
	}
	arrays := map[string]int{}
	prefix := "" // canonical name of the current table
	inMulti := ""
	line := 0
	for rest := src; rest != ""; {
		var ln string
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			ln, rest = rest[:i], rest[i+1:]
		} else {
			ln, rest = rest, ""
		}
		line++
		ln = strings.TrimSpace(strings.TrimSuffix(ln, "\r"))
		if inMulti != "" { // inside a multi-line string value
			if strings.Contains(ln, inMulti) {
				inMulti = ""
			}
			continue
		}
		if ln == "" || ln[0] == '#' {
			continue
		}
		if ln[0] == '[' {
			array := strings.HasPrefix(ln, "[[")
			end := strings.IndexByte(ln, ']')
			if end < 0 {
				continue
			}
			name := ln[1:end]
			if array {
				name = ln[2:end]
			}
			segs := tomlSplitKey(name)
			canon := ""
			for i, sg := range segs {
				if canon != "" {
					canon += "."
				}
				canon += sg
				if v, ok := arrays[canon]; ok && !(array && i == len(segs)-1) {
					canon += "[" + strconv.Itoa(v) + "]"
				}
			}
			if array {
				n, ok := arrays[canon]
				if !ok {
					n = -1
				}
				arrays[canon] = n + 1
				canon += "[" + strconv.Itoa(n+1) + "]"
			}
			prefix = canon
			put(prefix, line)
			continue
		}
		eq := strings.IndexByte(ln, '=')
		if eq <= 0 {
			continue
		}
		k := prefix
		for _, sg := range tomlSplitKey(strings.TrimSpace(ln[:eq])) {
			if k != "" {
				k += "."
			}
			k += sg
		}
		put(k, line)
		val := strings.TrimSpace(ln[eq+1:])
		for _, q := range []string{`"""`, `'''`} {
			if strings.HasPrefix(val, q) && !strings.Contains(val[3:], q) {
				inMulti = q
			}
		}
	}
	return at
}

// tomlLookup finds field in the map of tomlFieldLines, else its nearest
// parent that is there; 0 when nothing fits.
func tomlLookup(at map[string]int, field string) int {
	for f := field; f != ""; {
		if l, ok := at[f]; ok {
			return l
		}
		if strings.HasSuffix(f, "]") {
			i := strings.LastIndexByte(f, '[')
			if i < 0 {
				break
			}
			f = f[:i]
		} else if i := strings.LastIndexByte(f, '.'); i >= 0 {
			f = f[:i]
		} else {
			break
		}
	}
	return 0
}

// tomlSplitKey splits a dotted TOML key into its parts, dropping quotes.
func tomlSplitKey(k string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(k); i++ {
		c := k[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '.':
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(out, strings.TrimSpace(cur.String()))
}
