package ide

import (
	"path/filepath"
	"strings"

	"pagezero/internal/symidx"
)

// MaxWordRefs is the most references FindWordRefs returns.
const MaxWordRefs = 2000

// RefSource is a file to search: its project-relative path and, when the
// text differs from the disk (an unsaved buffer), the text.
type RefSource struct {
	Rel  string
	Data []byte // nil: read the file
}

// WordRef is one use of a name.
type WordRef struct {
	File      string // slash separated
	Line, Col int    // 0-based; Col is a byte offset
	Text      string // the source line, trimmed and cut
}

// FindWordRefs finds the whole-word uses of name in files of the language
// lang, skipping comments and strings. It is linear in the size of the files
// (each is read once and capped at symidx.MaxFileBytes) and stops at
// MaxWordRefs. BASIC and structured BASIC ignore case.
func FindWordRefs(root string, srcs []RefSource, name, lang string) (refs []WordRef, truncated bool) {
	if name == "" || len(name) > 120 {
		return nil, false
	}
	fold := symidx.FoldsCase(lang)
	if fold {
		name = strings.ToLower(name)
	}
	for _, src := range srcs {
		if !safeRel(src.Rel) || symidx.LangOf(src.Rel) != lang {
			continue
		}
		data := src.Data
		if data == nil {
			var ok bool
			if data, ok = readLimited(filepath.Join(root, filepath.FromSlash(src.Rel))); !ok {
				continue
			}
		}
		if len(data) > symidx.MaxFileBytes {
			continue
		}
		if wordRefsIn(src.Rel, data, name, lang, fold, &refs) {
			return refs, true
		}
	}
	return refs, false
}

func isRefChar(c byte, lang string) bool {
	if c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 {
		return true
	}
	return lang == symidx.LangAsm && (c == '.' || c == '@')
}

// wordRefsIn appends the uses in one file; it reports whether the cap was hit.
func wordRefsIn(rel string, data []byte, name, lang string, fold bool, out *[]WordRef) bool {
	inBlock := false
	line := 0
	for start := 0; start <= len(data); line++ {
		end := start
		for end < len(data) && data[end] != '\n' {
			end++
		}
		row := data[start:end]
		if n := len(row); n > 0 && row[n-1] == '\r' {
			row = row[:n-1]
		}
		next := end + 1
		if len(row) <= symidx.MaxLine {
			if hit := wordRefsLine(rel, row, line, name, lang, fold, &inBlock, out); hit {
				return true
			}
		}
		start = next
	}
	return false
}

func wordRefsLine(rel string, row []byte, line int, name, lang string, fold bool, inBlock *bool, out *[]WordRef) bool {
	n := len(name)
	var quote byte
	for i := 0; i < len(row); i++ {
		c := row[i]
		switch {
		case *inBlock:
			if c == '*' && i+1 < len(row) && row[i+1] == '/' {
				*inBlock = false
				i++
			}
			continue
		case quote != 0:
			if c == '\\' && lang != symidx.LangAsm {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		case c == '"' || c == '\'' && lang != symidx.LangBasic && lang != symidx.LangSBasic:
			quote = c
			continue
		case lang == symidx.LangC && c == '/' && i+1 < len(row) && row[i+1] == '/':
			return false
		case lang == symidx.LangC && c == '/' && i+1 < len(row) && row[i+1] == '*':
			*inBlock = true
			i++
			continue
		case c == ';' && lang != symidx.LangC && lang != symidx.LangBasic:
			return false
		case c == '\'' && lang == symidx.LangSBasic:
			return false
		}
		if !isRefChar(c, lang) || i > 0 && isRefChar(row[i-1], lang) {
			continue
		}
		// A word starts here; read it whole.
		j := i
		for j < len(row) && isRefChar(row[j], lang) {
			j++
		}
		w := string(row[i:j])
		if fold {
			w = strings.ToLower(w)
		}
		if len(w) == n && w == name {
			if len(*out) >= MaxWordRefs {
				return true
			}
			*out = append(*out, WordRef{File: rel, Line: line, Col: i, Text: cutRefText(row)})
		}
		i = j - 1
	}
	return false
}

func cutRefText(row []byte) string {
	s := strings.TrimSpace(string(row))
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}
