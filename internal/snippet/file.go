// Package snippet reads the user's and the project's snippet files and
// parses snippet bodies. It has no UI code.
//
// A snippet file is TOML with one [[snippet]] table per snippet:
//
//	[[snippet]]
//	prefix = "loop"                # typed, then Tab or Enter in the completion list
//	name = "Counted loop"          # optional; shown in lists
//	description = "..."            # optional
//	body = """
//	ldx #${1:0}
//	"""
//
// The files are snippets/all.toml (every language) and snippets/<language>.toml,
// in PageZero's folder and in the project's .pagezero folder. A later source
// replaces an earlier snippet with the same prefix: built in, user, project.
package snippet

import (
	"bytes"
	"embed"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// Limits. A file or a body over them is refused with a message.
const (
	MaxFile     = 256 << 10 // bytes of one file
	MaxSnippets = 500       // snippets of one file
	MaxPrefix   = 64        // bytes of a prefix
	MaxFiles    = 64        // files in a folder
	MaxName     = 200       // bytes of a name or a description
)

// DirName is the folder of the snippet files, in PageZero's folder and in
// the project's .pagezero folder.
const DirName = "snippets"

// AllName is the file (without .toml) whose snippets are for every language.
const AllName = "all"

// Source says where a snippet comes from; a later one overrides an earlier.
type Source uint8

// Sources, from the weakest to the strongest.
const (
	Builtin Source = iota
	User
	Project
)

// Snippet is one snippet.
type Snippet struct {
	Prefix, Name, Description string
	Tpl                       *Template
	Source                    Source
	File                      string // the file's name for messages
	Line                      int    // 1-based line of its [[snippet]] header
}

// Issue is a mistake in a snippet file. Key is the message ID and Arg its
// value (the UI translates; Msg is the English text).
type Issue struct {
	File string
	Line int
	Col  int
	Key  string
	Arg  string
	Msg  string
}

type fileDoc struct {
	Snippet []map[string]any `toml:"snippet"`
}

// ParseFile reads one file. A snippet with a mistake is left out and
// described in the issues; the others still load. name is used in the
// issues and the snippets.
func ParseFile(name string, data []byte, src Source) ([]Snippet, []Issue) {
	issue := func(line int, key, arg, msg string) Issue {
		return Issue{File: name, Line: max(line, 1), Key: key, Arg: arg, Msg: msg}
	}
	if len(data) > MaxFile {
		return nil, []Issue{issue(1, "snip_too_big", "", "the file is too big")}
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var doc fileDoc
	if _, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		line := 1
		var pe toml.ParseError
		if errors.As(err, &pe) {
			line = pe.Position.Line
		}
		return nil, []Issue{issue(line, "snip_toml", tomlMsg(err), err.Error())}
	}
	heads := headerLines(data)
	if len(doc.Snippet) > MaxSnippets {
		return nil, []Issue{issue(1, "snip_too_many", itoa(MaxSnippets), "too many snippets")}
	}
	var out []Snippet
	var issues []Issue
	for i, m := range doc.Snippet {
		line := 1
		if i < len(heads) {
			line = heads[i]
		}
		sn, is := oneSnippet(m, name, line, src)
		issues = append(issues, is...)
		if sn != nil {
			out = append(out, *sn)
		}
	}
	return out, issues
}

// tomlMsg is the reason of a TOML error without Go's prefix.
func tomlMsg(err error) string {
	var pe toml.ParseError
	if errors.As(err, &pe) {
		return pe.Message
	}
	return err.Error()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

var snippetKeys = map[string]bool{"prefix": true, "name": true, "description": true, "body": true}

func oneSnippet(m map[string]any, file string, line int, src Source) (*Snippet, []Issue) {
	issue := func(key, arg, msg string) Issue {
		return Issue{File: file, Line: line, Key: key, Arg: arg, Msg: msg}
	}
	var issues []Issue
	keys := make([]string, 0, len(m))
	for k := range m {
		if !snippetKeys[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		issues = append(issues, issue("snip_unknown_key", clip(k, 40), "unknown key "+k))
	}
	str := func(k string) (string, bool) {
		v, ok := m[k]
		if !ok {
			return "", true
		}
		s, ok := v.(string)
		return s, ok
	}
	prefix, ok1 := str("prefix")
	name, ok2 := str("name")
	desc, ok3 := str("description")
	if !ok1 || !ok2 || !ok3 {
		return nil, append(issues, issue("snip_not_text", "", "prefix, name and description must be text"))
	}
	var body string
	switch v := m["body"].(type) {
	case nil:
		return nil, append(issues, issue("snip_no_body", "", "no body"))
	case string:
		body = v
	case []any:
		parts := make([]string, 0, len(v))
		for _, x := range v {
			s, ok := x.(string)
			if !ok {
				return nil, append(issues, issue("snip_body_type", "", "body must be text or a list of lines"))
			}
			parts = append(parts, s)
		}
		body = strings.Join(parts, "\n")
	default:
		return nil, append(issues, issue("snip_body_type", "", "body must be text or a list of lines"))
	}
	switch {
	case prefix == "":
		return nil, append(issues, issue("snip_no_prefix", "", "no prefix"))
	case len(prefix) > MaxPrefix || strings.ContainsAny(prefix, " \t\r\n"):
		return nil, append(issues, issue("snip_bad_prefix", clip(prefix, 40), "a prefix is one word of at most 64 bytes"))
	case len(name) > MaxName || len(desc) > MaxName:
		return nil, append(issues, issue("snip_long_name", clip(prefix, 40), "name or description too long"))
	}
	body = strings.TrimSuffix(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	if body == "" {
		return nil, append(issues, issue("snip_no_body", clip(prefix, 40), "empty body"))
	}
	tpl, err := ParseBody(body)
	if err != nil {
		var eb *ErrBody
		if errors.As(err, &eb) {
			is := issue("snip_body_"+eb.Code, clip(prefix, 40)+"\x1f"+itoa(eb.Line)+"\x1f"+itoa(eb.Col), eb.Error())
			return nil, append(issues, is)
		}
		return nil, append(issues, issue("snip_body", clip(prefix, 40), err.Error()))
	}
	if name == "" {
		name = prefix
	}
	return &Snippet{Prefix: prefix, Name: name, Description: desc, Tpl: tpl, Source: src, File: file, Line: line}, issues
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}

// headerLines finds the 1-based lines of the [[snippet]] headers, in order.
func headerLines(data []byte) []int {
	var out []int
	line := 1
	for len(data) > 0 {
		var l []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			l, data = data[:i], data[i+1:]
		} else {
			l, data = data, nil
		}
		l = bytes.TrimSpace(l)
		if rest, ok := bytes.CutPrefix(l, []byte("[[snippet]]")); ok {
			rest = bytes.TrimSpace(rest)
			if len(rest) == 0 || rest[0] == '#' {
				out = append(out, line)
			}
		}
		line++
	}
	return out
}

// Files is the snippets of one source by language ("all" for every one).
type Files map[string][]Snippet

// ReadDir reads the *.toml files of dir. shown names a file for messages
// ("snippets/asm.toml" for the project, a prefix for the user's). root, when
// not empty, is the project folder: a file or folder that leads outside it
// is skipped. A missing dir is not an error.
func ReadDir(dir string, src Source, root string, shown func(base string) string) (Files, []Issue) {
	if dir == "" {
		return nil, nil
	}
	if root != "" && !project.Inside(root, dir) {
		return nil, nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	ents, _ := f.ReadDir(MaxFiles + 1)
	slices.SortFunc(ents, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	files := Files{}
	var issues []Issue
	for i, e := range ents {
		base := e.Name()
		if !strings.EqualFold(filepath.Ext(base), ".toml") || e.IsDir() {
			continue
		}
		name := shown(base)
		if i >= MaxFiles {
			issues = append(issues, Issue{File: name, Line: 1, Key: "snip_too_many_files", Arg: itoa(MaxFiles), Msg: "too many files"})
			break
		}
		path := filepath.Join(dir, base)
		if root != "" && !project.Inside(root, path) {
			continue
		}
		data, err := readRegular(path)
		if err != nil {
			key := "snip_read"
			if errors.Is(err, errTooBig) {
				key = "snip_too_big"
			}
			issues = append(issues, Issue{File: name, Line: 1, Key: key, Arg: clip(err.Error(), 100), Msg: err.Error()})
			continue
		}
		lang := strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
		sn, is := ParseFile(name, data, src)
		issues = append(issues, is...)
		files[lang] = append(files[lang], sn...)
	}
	return files, issues
}

var errTooBig = errors.New("the file is too big")

func readRegular(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if st.Size() > MaxFile {
		return nil, errTooBig
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFile {
		return nil, errTooBig
	}
	return data, nil
}

//go:embed builtin/*.toml
var builtinFS embed.FS

// BuiltinFiles returns the snippets that come with PageZero.
func BuiltinFiles() Files {
	files := Files{}
	ents, _ := builtinFS.ReadDir("builtin")
	for _, e := range ents {
		data, err := builtinFS.ReadFile("builtin/" + e.Name())
		if err != nil {
			continue
		}
		lang := strings.TrimSuffix(e.Name(), ".toml")
		sn, _ := ParseFile("builtin/"+e.Name(), data, Builtin)
		files[lang] = sn
	}
	return files
}

// Set is every snippet, by source.
type Set struct {
	Builtin, User, Project Files
}

// For returns the snippets for a language: those of all.toml and of the
// language's file from every source, a stronger source replacing a weaker one
// with the same prefix (inside one source a language's file wins over all.toml
// and a later definition over an earlier). The order is by prefix.
func (s *Set) For(lang string) []Snippet {
	if s == nil {
		return nil
	}
	by := map[string]Snippet{}
	for _, fs := range []Files{s.Builtin, s.User, s.Project} {
		for _, l := range []string{AllName, lang} {
			if l == AllName && lang == AllName {
				continue
			}
			for _, sn := range fs[l] {
				by[sn.Prefix] = sn
			}
		}
	}
	out := make([]Snippet, 0, len(by))
	for _, sn := range by {
		out = append(out, sn)
	}
	slices.SortFunc(out, func(a, b Snippet) int { return strings.Compare(a.Prefix, b.Prefix) })
	return out
}

// Count is how many snippets there are for a language, without the built-in
// ones.
func (s *Set) Count(lang string) int {
	n := 0
	for _, sn := range s.For(lang) {
		if sn.Source != Builtin {
			n++
		}
	}
	return n
}
