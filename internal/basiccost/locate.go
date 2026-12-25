package basiccost

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Place is a resolved end of a span: a BASIC line, and when it came from a
// source line (or a SUB), the source line with the code.
type Place struct {
	Number int  // the BASIC line
	Shared bool // the source line is inside a BASIC line that starts with other code
	File   string
	Line   int // 1-based, 0 when a BASIC line number was given
}

// maxListed bounds the names an error lists.
const maxListed = 20

// Files are the source files that hold code, as the build names them
// (project-relative), sorted.
func (st *Static) Files() []string {
	if st == nil {
		return nil
	}
	out := make([]string, 0, len(st.keys))
	for _, f := range st.keys {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func listNames(names []string) string {
	more := ""
	if len(names) > maxListed {
		names, more = names[:maxListed], fmt.Sprintf(" and %d more", len(names)-maxListed)
	}
	return strings.Join(names, ", ") + more
}

func cleanName(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	for strings.HasPrefix(name, "./") {
		name = name[2:]
	}
	return name
}

// FindFile finds a source file by what the user typed: the path from the
// project root, a path from dir (the folder of the target's source), or a
// file name (or the end of a path) that only one file has.
func (st *Static) FindFile(name, dir string) (string, error) {
	name = cleanName(name)
	if name == "" {
		return "", fmt.Errorf("no file name given")
	}
	k := fileKey(name)
	if f, ok := st.keys[k]; ok {
		return f, nil
	}
	if dir = cleanName(dir); dir != "" && dir != "." {
		if f, ok := st.keys[fileKey(dir+"/"+name)]; ok {
			return f, nil
		}
	}
	var cands []string
	for key, f := range st.keys {
		if strings.HasSuffix(key, "/"+k) {
			cands = append(cands, f)
		}
	}
	sort.Strings(cands)
	switch len(cands) {
	case 1:
		return cands[0], nil
	case 0:
		files := st.Files()
		if len(files) == 0 {
			return "", fmt.Errorf("no source file %q: the target has no source lines with code", name)
		}
		return "", fmt.Errorf("no source file %q: give the path from the project root (a path from the source folder, or a file name only one file has, works too); the target's files with code are %s", name, listNames(files))
	}
	return "", fmt.Errorf("the file name %q is ambiguous: it matches %s; give the path from the project root", name, listNames(cands))
}

// Locate reads the end of a span: a BASIC line number ("120") or a source
// line ("main.sbas:12", 1-based, the file as FindFile takes it). A source
// line with no code moves to the next one that has some.
func (st *Static) Locate(spec, dir string) (Place, error) {
	spec = strings.TrimSpace(spec)
	if st == nil || spec == "" || len(spec) > 400 {
		return Place{}, fmt.Errorf("nothing to look up")
	}
	if n, err := strconv.Atoi(spec); err == nil {
		if _, ok := st.LineIndex(n); !ok {
			return Place{}, fmt.Errorf("the program has no BASIC line %d", n)
		}
		return Place{Number: n}, nil
	}
	i := strings.LastIndexByte(spec, ':')
	if i <= 0 {
		return Place{}, fmt.Errorf("%q is neither a BASIC line number nor file:line", spec)
	}
	line, err := strconv.Atoi(strings.TrimSpace(spec[i+1:]))
	if err != nil || line < 1 {
		return Place{}, fmt.Errorf("%q is neither a BASIC line number nor file:line (the line is 1 or more)", spec)
	}
	file, err := st.FindFile(spec[:i], dir)
	if err != nil {
		return Place{}, err
	}
	if p, ok := st.codeFrom(file, line, 1000); ok {
		return p, nil
	}
	return Place{}, fmt.Errorf("%s has no source line with code at or after line %d", file, line)
}

// codeFrom is the first source line at or after line (1-based, at most span
// lines on) of the file that has code.
func (st *Static) codeFrom(file string, line, span int) (Place, bool) {
	cs := st.cells[fileKey(file)]
	for l := line - 1; l >= 0 && l < len(cs) && l < line-1+span; l++ {
		if c := cs[l]; c.OK {
			return Place{Number: c.Basic, Shared: !c.First, File: st.keys[fileKey(file)], Line: l + 1}, true
		}
	}
	return Place{}, false
}

// FindSub finds a SUB, PROC or FUNCTION by name (any letter case), or by
// "file:name" when several files have one of that name.
func (st *Static) FindSub(spec, dir string) (Sub, error) {
	spec = strings.TrimSpace(spec)
	if st == nil || spec == "" || len(spec) > 400 {
		return Sub{}, fmt.Errorf("no SUB name given")
	}
	name, file := spec, ""
	if i := strings.LastIndexByte(spec, ':'); i > 0 {
		f, err := st.FindFile(spec[:i], dir)
		if err != nil {
			return Sub{}, err
		}
		name, file = strings.TrimSpace(spec[i+1:]), f
	}
	var found []Sub
	var all []string
	for _, s := range st.Subs {
		all = append(all, s.Name)
		if strings.EqualFold(s.Name, name) && (file == "" || fileKey(s.File) == fileKey(file)) {
			found = append(found, s)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		if len(all) == 0 {
			return Sub{}, fmt.Errorf("the program has no SUB, PROC or FUNCTION (only structured BASIC has)")
		}
		return Sub{}, fmt.Errorf("no SUB, PROC or FUNCTION %q; the program has %s", name, listNames(all))
	}
	var where []string
	for _, s := range found {
		where = append(where, fmt.Sprintf("%s:%s (line %d)", s.File, s.Name, s.Line))
	}
	return Sub{}, fmt.Errorf("%q is ambiguous: %s; write it as file:name", name, listNames(where))
}

// SubEntry is the BASIC line a call to the SUB starts at: its first line
// with code.
func (st *Static) SubEntry(s Sub) (Place, error) {
	if p, ok := st.codeFrom(s.File, s.Line, s.End-s.Line+1); ok {
		return p, nil
	}
	return Place{}, fmt.Errorf("%s %s has no code", s.Kind, s.Name)
}

// SubExit is the last BASIC line of the SUB's block (its END SUB, which
// returns): a span that ends there ends when the last line of the SUB starts.
func (st *Static) SubExit(s Sub) (Place, error) {
	cs := st.cells[fileKey(s.File)]
	for l := min(s.End, len(cs)); l >= s.Line; l-- {
		if c := cs[l-1]; c.OK {
			return Place{Number: c.Basic, Shared: !c.First, File: st.keys[fileKey(s.File)], Line: l}, nil
		}
	}
	return Place{}, fmt.Errorf("%s %s has no code", s.Kind, s.Name)
}
