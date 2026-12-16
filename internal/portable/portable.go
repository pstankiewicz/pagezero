// Package portable checks that a project folder can be moved to another
// computer, another operating system or a Git repository without breaking:
// no absolute or home-directory paths, no paths that leave the project, no
// file names that clash on case-insensitive or Windows file systems, no
// program named in the project file, no line-ending traps.
//
// The check reads the folder only (it never runs anything). The scanners are
// hand written and linear in the size of what they read, and every read is
// capped. Where the repair is obvious (a path that can be written relative to
// the project) an Issue carries a Fix that ApplyFix can perform.
package portable

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/pzpack"
)

// Kind says what is wrong. The IDs are used in message keys ("port_" + Kind).
type Kind string

const (
	KindAbsolute  Kind = "absolute"  // an absolute path
	KindDrive     Kind = "drive"     // a Windows drive letter or UNC path
	KindHome      Kind = "home"      // inside a user's home directory
	KindTool      Kind = "tool"      // a path of an installed program
	KindEscape    Kind = "escape"    // a path that leaves the project folder
	KindBackslash Kind = "backslash" // a path written with backslashes
	KindCase      Kind = "case"      // names that differ only in letter case
	KindName      Kind = "name"      // a name that is invalid on Windows
	KindSymlink   Kind = "symlink"   // a symbolic link or special file
	KindProgram   Kind = "program"   // the project file names a program to run
	KindEOL       Kind = "eol"       // mixed or harmful line endings
	KindEOLAttrs  Kind = "eolattrs"  // CRLF files and no .gitattributes
	KindMore      Kind = "more"      // the list was cut
)

// Severity of an Issue.
type Severity int

const (
	Info Severity = iota
	Warning
	Error
)

// Issue is one finding. Line and Col are 1-based (0: the whole file).
type Issue struct {
	Kind     Kind
	Severity Severity
	File     string // project-relative slash path
	Line     int
	Col      int
	Arg      string // the offending text or name
	Fix      *Fix
}

// Fix replaces Old, found at Line and Col of the file, with New; with EOL set
// it converts the whole file to LF line endings instead.
type Fix struct {
	Old, New string
	EOL      bool
}

// Limits.
const (
	MaxIssues   = 500
	maxScanFile = 1 << 20
	maxScanAll  = 64 << 20
	maxLine     = 4096
)

// Check scans the project folder at root.
func Check(root string) ([]Issue, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	entries, err := pzpack.Walk(root, pzpack.WalkOptions{})
	if err != nil {
		return nil, err
	}
	c := &checker{root: root, slashRoot: filepath.ToSlash(root)}
	c.names(entries)
	var scanned int64
	crlfFiles := false
	hasAttrs := false
	for _, e := range entries {
		if e.Dir || e.Symlink {
			continue
		}
		if e.Rel == ".gitattributes" {
			hasAttrs = true
		}
		if e.Size > maxScanFile || scanned+e.Size > maxScanAll {
			continue
		}
		scanned += e.Size
		data, err := readFile(filepath.Join(root, filepath.FromSlash(e.Rel)), maxScanFile)
		if err != nil || isBinary(data) {
			continue
		}
		if c.scanFile(e.Rel, data) {
			crlfFiles = true
		}
		if len(c.out) >= MaxIssues {
			break
		}
	}
	if crlfFiles && !hasAttrs {
		c.add(Issue{Kind: KindEOLAttrs, Severity: Info})
	}
	sort.SliceStable(c.out, func(i, j int) bool {
		a, b := c.out[i], c.out[j]
		if a.Severity != b.Severity {
			return a.Severity > b.Severity
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	if len(c.out) > MaxIssues {
		c.out = append(c.out[:MaxIssues], Issue{Kind: KindMore, Severity: Info})
	}
	return c.out, nil
}

type checker struct {
	root, slashRoot string
	out             []Issue
}

func (c *checker) add(i Issue) { c.out = append(c.out, i) }

func readFile(p string, max int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%s is too big", p)
	}
	return data, nil
}

func isBinary(data []byte) bool {
	n := min(len(data), 8192)
	return bytes.IndexByte(data[:n], 0) >= 0
}

// ---- names ----

var windowsReserved = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// badElement says why a file name (one path element) is invalid on Windows or
// unusable in a project; "" when it is fine.
func badElement(el string) string {
	switch {
	case el == "":
		return "empty"
	case strings.HasSuffix(el, ".") || strings.HasSuffix(el, " "):
		return "trailing"
	}
	for _, r := range el {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`*?"<>|:\`, r) {
			return "char"
		}
	}
	base := el
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if windowsReserved[strings.ToLower(strings.TrimRight(base, " "))] {
		return "reserved"
	}
	return ""
}

func (c *checker) names(entries []pzpack.Entry) {
	folded := map[string][]string{}
	for _, e := range entries {
		el := e.Rel
		if i := strings.LastIndexByte(el, '/'); i >= 0 {
			el = el[i+1:]
		}
		if why := badElement(el); why != "" {
			c.add(Issue{Kind: KindName, Severity: Error, File: e.Rel, Arg: why})
		}
		folded[strings.ToLower(e.Rel)] = append(folded[strings.ToLower(e.Rel)], e.Rel)
		if e.Symlink {
			c.symlink(e.Rel)
		}
	}
	var keys []string
	for k, v := range folded {
		if len(v) > 1 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := folded[k]
		sort.Strings(v)
		for _, f := range v {
			c.add(Issue{Kind: KindCase, Severity: Error, File: f, Arg: strings.Join(v, ", ")})
		}
	}
}

func (c *checker) symlink(rel string) {
	abs := filepath.Join(c.root, filepath.FromSlash(rel))
	target, err := os.Readlink(abs)
	if err != nil {
		c.add(Issue{Kind: KindSymlink, Severity: Warning, File: rel})
		return
	}
	t := filepath.ToSlash(target)
	if isAbsLike(t) || escapes(path.Dir(rel), t) {
		c.add(Issue{Kind: KindEscape, Severity: Error, File: rel, Arg: target})
		return
	}
	c.add(Issue{Kind: KindSymlink, Severity: Warning, File: rel, Arg: target})
}

// ---- path classification ----

func isDriveLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// isAbsLike reports whether p (slash or backslash separated) is an absolute
// path of any OS.
func isAbsLike(p string) bool {
	switch {
	case strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`):
		return len(p) > 1
	case len(p) >= 3 && isDriveLetter(p[0]) && p[1] == ':' && (p[2] == '/' || p[2] == '\\'):
		return true
	}
	return false
}

var unixRoots = map[string]bool{
	"users": true, "home": true, "tmp": true, "opt": true, "usr": true, "var": true, "volumes": true,
	"mnt": true, "etc": true, "applications": true, "library": true, "srv": true, "root": true,
	"bin": true, "sbin": true, "private": true, "media": true, "nix": true,
}

// segments splits a path at slashes and backslashes, dropping empty parts.
func segments(p string) []string {
	f := func(r rune) bool { return r == '/' || r == '\\' }
	return strings.FieldsFunc(p, f)
}

// classify says what kind of machine-specific path v is, or "" when it is not
// one. v is a string value as written (after unescaping).
func classify(v string) Kind {
	if v == "" || len(v) > 1024 || strings.ContainsAny(v, "\n\r") {
		return ""
	}
	low := strings.ToLower(v)
	for _, p := range []string{"~/", `~\`, "$home", "${home}", "%userprofile%", "%homepath%", "%appdata%", "%localappdata%"} {
		if strings.HasPrefix(low, p) {
			return KindHome
		}
	}
	if low == "~" {
		return KindHome
	}
	if !isAbsLike(v) {
		return ""
	}
	segs := segments(v)
	drive := len(v) >= 3 && isDriveLetter(v[0]) && v[1] == ':'
	unc := strings.HasPrefix(v, `\\`) || strings.HasPrefix(v, "//") && len(segs) >= 2 && !unixRoots[strings.ToLower(segs[0])]
	rest := segs
	if drive && len(rest) > 0 {
		rest = rest[1:] // "C:" is the first piece
	}
	if len(rest) == 0 {
		return ""
	}
	first := strings.ToLower(rest[0])
	if (first == "users" || first == "home") && len(rest) >= 2 {
		return KindHome
	}
	if !drive && !unc && len(rest) < 2 && !unixRoots[first] {
		return "" // "/n", "/s": format strings and the like
	}
	if looksLikeTool(low) {
		return KindTool
	}
	if drive || unc {
		return KindDrive
	}
	return KindAbsolute
}

var toolMarkers = []string{
	"/applications/", "/program files", "/opt/homebrew", "/usr/local/bin", "/usr/bin/", "/usr/sbin", "/bin/",
	".app/", "/snap/", "/windows/system32",
}

var toolSuffixes = []string{".exe", ".jar", ".app", "/x64sc", "/x64", "/acme", "/64tass", "/java", "/ca65", "/cl65", "/ld65", "/dasm", "/oscar64", "/exomizer", "/tscrunch", "/dali", "/zx0", "/sidreloc", "/c1541"}

func looksLikeTool(low string) bool {
	norm := strings.ReplaceAll(low, `\`, "/")
	for _, m := range toolMarkers {
		if strings.Contains(norm, m) {
			return true
		}
	}
	for _, s := range toolSuffixes {
		if strings.HasSuffix(norm, s) {
			return true
		}
	}
	return false
}

// escapes reports whether the relative path p, taken from folder dir (a slash
// path inside the project, "." for the root), leaves the project folder.
func escapes(dir, p string) bool {
	p = strings.ReplaceAll(p, `\`, "/")
	joined := path.Clean(path.Join(dir, p))
	return joined == ".." || strings.HasPrefix(joined, "../")
}

// ---- fixes ----

// relativeTo tries to express the machine-specific path v, written in the
// file rel, as a path relative to the file that exists in the project. It
// matches the part of v below the project folder, or below a folder with the
// project's name, or the longest tail that exists in the project.
func (c *checker) relativeTo(rel, v string) string {
	n := strings.ReplaceAll(v, `\`, "/")
	target := ""
	if p, ok := cutPrefixFold(n, c.slashRoot+"/"); ok && c.exists(p) {
		target = p
	}
	if target == "" {
		segs := segments(n)
		if len(segs) > 64 {
			segs = segs[len(segs)-64:]
		}
		base := filepath.Base(c.root)
		for i := 0; i+1 < len(segs) && target == ""; i++ {
			if cand := strings.Join(segs[i+1:], "/"); strings.EqualFold(segs[i], base) && c.exists(cand) {
				target = cand
			}
		}
		for i := 1; i+1 < len(segs) && target == ""; i++ { // tails of two or more elements
			if cand := strings.Join(segs[i:], "/"); c.exists(cand) {
				target = cand
			}
		}
	}
	if target == "" {
		return ""
	}
	dir := path.Dir(rel)
	if dir == "." {
		return target
	}
	r, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(target))
	if err != nil {
		return ""
	}
	return filepath.ToSlash(r)
}

func pzpackClean(p string) error {
	n, err := pzpack.CleanName(p)
	if err != nil {
		return err
	}
	if n != p {
		return fmt.Errorf("not clean")
	}
	return nil
}

func (c *checker) exists(rel string) bool {
	if pzpackClean(rel) != nil {
		return false
	}
	st, err := os.Lstat(filepath.Join(c.root, filepath.FromSlash(rel)))
	return err == nil && (st.Mode().IsRegular() || st.IsDir())
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return "", false
}

// ApplyFix performs the fix of an issue in the project folder at root. It
// changes the file only when the text is still where the check found it. The
// file is replaced atomically.
func ApplyFix(root string, is Issue) error {
	if is.Fix == nil {
		return fmt.Errorf("no fix for %s", is.File)
	}
	if err := pzpackClean(is.File); err != nil {
		return err
	}
	abs := filepath.Join(root, filepath.FromSlash(is.File))
	if st, err := os.Lstat(abs); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file of the project", is.File)
	}
	data, err := readFile(abs, maxScanFile)
	if err != nil {
		return err
	}
	var out []byte
	if is.Fix.EOL {
		out = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	} else {
		off := lineOffset(data, is.Line)
		if off < 0 || is.Col < 1 {
			return fmt.Errorf("%s: the line is gone", is.File)
		}
		at := off + is.Col - 1
		if at+len(is.Fix.Old) > len(data) || string(data[at:at+len(is.Fix.Old)]) != is.Fix.Old {
			return fmt.Errorf("%s:%d: the text has changed", is.File, is.Line)
		}
		out = append(append(append([]byte{}, data[:at]...), is.Fix.New...), data[at+len(is.Fix.Old):]...)
	}
	return writeAtomic(abs, out)
}

// lineOffset returns the byte offset of the start of the 1-based line, or -1.
func lineOffset(data []byte, line int) int {
	if line < 1 {
		return -1
	}
	off := 0
	for n := 1; n < line; n++ {
		i := bytes.IndexByte(data[off:], '\n')
		if i < 0 {
			return -1
		}
		off += i + 1
	}
	return off
}

func writeAtomic(abs string, data []byte) error {
	st, err := os.Stat(abs)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".pz-fix-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, st.Mode().Perm())
	}
	if err == nil {
		err = os.Rename(name, abs)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// FixAll applies the fix of every issue that has one and returns how many it
// applied. Fixes in one file go from the end to the start so that the places
// of the others stay valid. The first failure stops it.
func FixAll(root string, issues []Issue) (int, error) {
	var fixes []Issue
	for _, is := range issues {
		if is.Fix != nil {
			fixes = append(fixes, is)
		}
	}
	sort.SliceStable(fixes, func(i, j int) bool {
		a, b := fixes[i], fixes[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Fix.EOL != b.Fix.EOL {
			return !a.Fix.EOL // text fixes first: the EOL one rewrites the file
		}
		if a.Line != b.Line {
			return a.Line > b.Line
		}
		return a.Col > b.Col
	})
	n := 0
	for _, is := range fixes {
		if err := ApplyFix(root, is); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
