package ide

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/editor/document"
	"pagezero/internal/m6502"
	"pagezero/internal/symidx"
)

// Why a rename is refused. The window turns each into a message.
var (
	ErrRenameLang      = errors.New("rename: language not supported")
	ErrRenameLocal     = errors.New("rename: local label")
	ErrRenameScope     = errors.New("rename: symbol of an inner scope")
	ErrRenameUnknown   = errors.New("rename: not a symbol of the project")
	ErrRenameAmbiguous = errors.New("rename: defined more than once")
	ErrRenameBadName   = errors.New("rename: not a valid name")
	ErrRenameExists    = errors.New("rename: the new name is already in use")
	ErrRenameSame      = errors.New("rename: the name does not change")
	ErrRenameTooMany   = errors.New("rename: too many uses")
	ErrRenameQualified = errors.New("rename: used with a qualified name")
)

// RenamePlan is what a rename would change.
type RenamePlan struct {
	Old, New string
	Lang     string
	Refs     []WordRef // by file (in the order of the sources), then line
	Files    []string  // the files with a use, slash separated, in order
	// Aliases are the other spellings of a BASIC variable that the ROM reads
	// as the same name (SC and SCORE); they change too.
	Aliases []string
	basic   *basicPlan
}

// RenameSupported says the language can be renamed: assembly and C are the
// languages whose global names the word search tells apart from locals.
func RenameSupported(lang string) bool { return lang == symidx.LangAsm || lang == symidx.LangC }

// PlanRename finds the uses of old, a symbol defined in the program of the
// file from, and checks the rename to new (an empty new only checks old and
// lists its uses). It reads each source once (the
// text of an unsaved buffer stands in for its file) and changes nothing.
func PlanRename(x *SymbolIndex, srcs []RefSource, from, lang, old, new string) (*RenamePlan, error) {
	if !RenameSupported(lang) {
		return nil, ErrRenameLang
	}
	if err := checkOldName(lang, old); err != nil {
		return nil, err
	}
	if new != "" {
		if err := CheckNewName(lang, new); err != nil {
			return nil, err
		}
		if old == new {
			return nil, ErrRenameSame
		}
	}
	defs := x.Definitions(from, lang, old)
	switch {
	case len(defs) == 0:
		return nil, ErrRenameUnknown
	case len(defs) > 1:
		return nil, ErrRenameAmbiguous
	}
	d := defs[0]
	if lang == symidx.LangC && d.Kind != symidx.KindFunc && d.Kind != symidx.KindMacro && d.Kind != symidx.KindConst && d.Kind != symidx.KindType {
		return nil, ErrRenameScope // a variable may be a local
	}
	if new != "" {
		for _, h := range x.Lookup(new) {
			if h.Lang == lang {
				return nil, ErrRenameExists
			}
		}
	}
	root := x.Root()
	// Read every source once, with the unsaved text where there is one.
	data := make([][]byte, len(srcs))
	loaded := make([]RefSource, 0, len(srcs))
	for i, src := range srcs {
		b := src.Data
		if b == nil {
			if !safeRel(src.Rel) {
				continue
			}
			var ok bool
			if b, ok = readLimited(filepath.Join(root, filepath.FromSlash(src.Rel))); !ok {
				continue
			}
		}
		data[i] = b
		loaded = append(loaded, RefSource{Rel: src.Rel, Data: b})
		if lang == symidx.LangAsm && foldKey(src.Rel) == foldKey(d.File) && asmScopeDepthAt(b, d.Line) > 0 {
			return nil, ErrRenameScope
		}
		if lang == symidx.LangAsm && hasQualifiedUse(b, old) {
			return nil, ErrRenameQualified
		}
	}
	if new != "" {
		if used, _ := FindWordRefs(root, loaded, new, lang); len(used) > 0 {
			return nil, ErrRenameExists
		}
	}
	refs, trunc := FindWordRefs(root, loaded, old, lang)
	if trunc {
		return nil, ErrRenameTooMany
	}
	p := &RenamePlan{Old: old, New: new, Lang: lang}
	for _, r := range refs {
		if lang == symidx.LangC && strings.HasPrefix(r.Text, "#") && strings.Contains(r.Text, "include") {
			continue // a header name, not a use
		}
		p.Refs = append(p.Refs, r)
		if n := len(p.Files); n == 0 || p.Files[n-1] != r.File {
			p.Files = append(p.Files, r.File)
		}
	}
	if len(p.Refs) == 0 {
		return nil, ErrRenameUnknown
	}
	return p, nil
}

// Rows returns the uses in one file.
func (p *RenamePlan) Rows(file string) []WordRef {
	var out []WordRef
	for _, r := range p.Refs {
		if r.File == file {
			out = append(out, r)
		}
	}
	return out
}

// Spans turns the uses of one file into byte ranges of data, ascending. It
// fails when the text no longer holds the old name where a use was found (the
// file changed since the search). Line ends are not touched: a line is cut at
// "\n" and the column counts from its start.
func (p *RenamePlan) Spans(file string, data []byte) ([][2]int, bool) {
	if p.basic != nil {
		return p.basic.check(file, data)
	}
	rows := p.Rows(file)
	spans := make([][2]int, 0, len(rows))
	line, start := 0, 0
	for _, r := range rows {
		for line < r.Line {
			i := bytes.IndexByte(data[start:], '\n')
			if i < 0 {
				return nil, false
			}
			start += i + 1
			line++
		}
		a := start + r.Col
		b := a + len(p.Old)
		if r.Line != line || b > len(data) || string(data[a:b]) != p.Old {
			return nil, false
		}
		spans = append(spans, [2]int{a, b})
	}
	return spans, true
}

// ErrRenameReadOnly is returned by RewriteFile for a file without write
// permission: it is left unchanged.
var ErrRenameReadOnly = errors.New("read-only file")

// RewriteFile applies the plan to a closed file of the project on disk,
// through a temporary file and a rename, and returns how many uses it
// changed. A file that is not a plain file of the project, or that changed
// since the search, is left alone and reported as an error.
func (p *RenamePlan) RewriteFile(root, file string) (int, error) {
	if !safeRel(file) {
		return 0, os.ErrInvalid
	}
	abs := filepath.Join(root, filepath.FromSlash(file))
	st, err := os.Lstat(abs)
	if err != nil {
		return 0, err
	}
	if !st.Mode().IsRegular() {
		return 0, os.ErrInvalid
	}
	data, ok := readLimited(abs)
	if !ok {
		return 0, os.ErrInvalid
	}
	spans, ok := p.Spans(file, data)
	if !ok {
		return 0, os.ErrInvalid
	}
	if len(spans) > 0 && st.Mode().Perm()&0o222 == 0 {
		return 0, ErrRenameReadOnly // the user marked it read-only on purpose
	}
	out := make([]byte, 0, len(data)+len(spans)*(len(p.New)-len(p.Old)+1))
	pos := 0
	for _, sp := range spans {
		out = append(out, data[pos:sp[0]]...)
		out = append(out, p.New...)
		pos = sp[1]
	}
	out = append(out, data[pos:]...)
	return len(spans), writeKeepMode(abs, out, st.Mode().Perm())
}

// writeKeepMode writes data to p through document.WriteAtomic (hard links,
// owner and symlinks kept; a failure never leaves half a file).
func writeKeepMode(p string, data []byte, perm os.FileMode) error {
	return document.WriteAtomic(p, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// checkOldName refuses the names that are local to a scope in the language.
func checkOldName(lang, name string) error {
	if lang == symidx.LangAsm && (name[0] == '.' || name[0] == '@' || name[0] == '_' || strings.Contains(name, ".")) {
		return ErrRenameLocal
	}
	return nil
}

var cKeywords = map[string]bool{
	"auto": true, "break": true, "case": true, "char": true, "const": true, "continue": true, "default": true, "do": true,
	"double": true, "else": true, "enum": true, "extern": true, "float": true, "for": true, "goto": true, "if": true,
	"int": true, "long": true, "register": true, "return": true, "short": true, "signed": true, "sizeof": true,
	"static": true, "struct": true, "switch": true, "typedef": true, "union": true, "unsigned": true, "void": true,
	"volatile": true, "while": true, "inline": true, "restrict": true, "bool": true, "true": true, "false": true,
	"NULL": true, "define": true, "include": true, "ifdef": true, "ifndef": true, "endif": true, "pragma": true,
}

// CheckNewName says whether name can be a global name in the language.
func CheckNewName(lang, name string) error {
	if name == "" || len(name) > 120 {
		return ErrRenameBadName
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		switch {
		case letter:
		case c == '_' && (i > 0 || lang == symidx.LangC):
		case c >= '0' && c <= '9' && i > 0:
		default:
			return ErrRenameBadName
		}
	}
	switch lang {
	case symidx.LangAsm:
		low := strings.ToLower(name)
		if m6502.IsMnemonic(low) || len(name) == 1 && (low == "a" || low == "x" || low == "y" || low == "z" || low == "s") {
			return ErrRenameBadName
		}
	case symidx.LangC:
		if cKeywords[name] {
			return ErrRenameBadName
		}
	}
	return nil
}

// scopeOpen and scopeClose are the directives that open and close a named
// scope without braces (64tass, ca65).
var scopeOpen = map[string]bool{".proc": true, ".scope": true, ".block": true, ".namespace": true, ".macro": true, ".segment_scope": true}
var scopeClose = map[string]bool{".endproc": true, ".endscope": true, ".bend": true, ".endn": true, ".endnamespace": true, ".endblock": true, ".endmacro": true, ".endm": true}

// asmScopeDepthAt returns how many scopes (braces, .proc, .scope, .block,
// macros) are open at the start of line (0-based). Comments and strings are
// skipped. Zero means a label there is global.
func asmScopeDepthAt(data []byte, line int) int {
	depth := 0
	inBlock := false
	n := 0
	for start := 0; start <= len(data) && n <= line; n++ {
		end := start
		for end < len(data) && data[end] != '\n' {
			end++
		}
		row := data[start:end]
		start = end + 1
		if n == line {
			// A "{" or a scope directive on the label's own line opens a scope
			// after the label: the label is outside it.
			break
		}
		depth += asmRowDepth(row, &inBlock)
		if depth < 0 {
			depth = 0
		}
	}
	return depth
}

// asmRowDepth is the change of the scope depth over one row.
func asmRowDepth(row []byte, inBlock *bool) int {
	d := 0
	var quote byte
	braces := false
	words := 0
	var kw string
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
			if c == quote {
				quote = 0
			}
			continue
		case c == '"' || c == '\'':
			quote = c
			continue
		case c == ';':
			i = len(row)
			continue
		case c == '/' && i+1 < len(row) && row[i+1] == '/':
			i = len(row)
			continue
		case c == '/' && i+1 < len(row) && row[i+1] == '*':
			*inBlock = true
			i++
			continue
		case c == '{':
			d++
			braces = true
			continue
		case c == '}':
			d--
			continue
		}
		if c == '.' && words < 3 && (i == 0 || row[i-1] == ' ' || row[i-1] == '\t') {
			j := i + 1
			for j < len(row) && (row[j] >= 'a' && row[j] <= 'z' || row[j] >= 'A' && row[j] <= 'Z') {
				j++
			}
			w := strings.ToLower(string(row[i:j]))
			switch {
			case scopeOpen[w]:
				d++
				kw = w
			case scopeClose[w]:
				d--
			}
			words++
			i = j - 1
		}
	}
	if kw != "" && braces {
		d-- // "{" and the directive are one scope
	}
	return d
}

// hasQualifiedUse says data uses name as the start of a dotted name
// ("name.field") in code (not in a comment or string), which a rename of name
// would leave behind.
func hasQualifiedUse(data []byte, name string) bool { return scanDotted(data, name, false) }

// scanDotted says data has, in code, a dotted name that starts with "name."
// (suffix false) or ends with ".name" (suffix true).
func scanDotted(data []byte, name string, suffix bool) bool {
	pat := name + "."
	if suffix {
		pat = "." + name
	}
	if !bytes.Contains(data, []byte(pat)) {
		return false
	}
	for start := 0; start <= len(data); {
		end := start
		for end < len(data) && data[end] != '\n' {
			end++
		}
		row := data[start:end]
		start = end + 1
		var quote byte
		for i := 0; i < len(row); i++ {
			c := row[i]
			switch {
			case quote != 0:
				if c == quote {
					quote = 0
				}
				continue
			case c == '"' || c == '\'':
				quote = c
				continue
			case c == ';':
				i = len(row)
				continue
			}
			if !isRefChar(c, symidx.LangAsm) || i > 0 && isRefChar(row[i-1], symidx.LangAsm) {
				continue
			}
			j := i
			for j < len(row) && isRefChar(row[j], symidx.LangAsm) {
				j++
			}
			w := string(row[i:j])
			if len(w) > len(pat) && (!suffix && strings.HasPrefix(w, pat) || suffix && strings.HasSuffix(w, pat)) {
				return true
			}
			i = j - 1
		}
	}
	return false
}
