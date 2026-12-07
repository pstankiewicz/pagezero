package debuginfo

import (
	"path"
	"path/filepath"
	"strings"
)

// maxPath bounds one path read from a tool's output.
const maxPath = 1024

// Resolver turns the file names that external tools print into
// project-relative slash paths, and refuses everything else.
//
// The work is lexical on purpose: tool output may come from another OS (a
// Windows listing opened on Linux), so both `\` and `/` separate folders and
// a drive letter starts an absolute path whatever OS PageZero runs on.
// Symbolic links are not looked at here; the Exists hook is the place to do
// that (the build wires it to the project's own symlink-checking Resolve).
type Resolver struct {
	// Root is the absolute project folder.
	Root string
	// Dir is the folder relative names in the tool's output are relative to,
	// normally the folder the tool ran in. Empty means Root.
	Dir string
	// FoldCase compares names case-insensitively when finding Root in an
	// absolute path (Windows and macOS file systems).
	FoldCase bool
	// RealRoot is Root with symbolic links resolved (optional). Some tools
	// print canonical paths (KickAssembler: /private/var/... for /var/...), so
	// an absolute name under RealRoot is accepted as well.
	RealRoot string
	// Skip lists project-relative folders whose files are left out, for
	// example the folder of generated assembly.
	Skip []string
	// Exists, when set, must say true for a project-relative file, or the
	// file is left out (library modules named in a debug file that are not
	// in the project).
	Exists func(rel string) bool
}

// Resolve returns the project-relative slash path of raw, or false when raw
// is not a usable path, lies outside the project, is under a Skip folder or
// does not exist.
func (r Resolver) Resolve(raw string) (string, bool) {
	root := cleanAbs(slashed(r.Root))
	if root == "" {
		return "", false
	}
	dir := root
	if r.Dir != "" {
		if d := cleanAbs(slashed(r.Dir)); d != "" {
			dir = d
		}
	}
	rel, ok := resolveLexical(root, dir, raw, r.FoldCase)
	if !ok && r.RealRoot != "" {
		if real := cleanAbs(slashed(r.RealRoot)); real != "" && real != root {
			rel, ok = resolveLexical(real, real, raw, r.FoldCase)
		}
	}
	if !ok {
		return "", false
	}
	for _, s := range r.Skip {
		s = strings.Trim(slashed(s), "/")
		if s == "" {
			continue
		}
		if hasPathPrefix(rel, s, r.FoldCase) {
			return "", false
		}
	}
	if r.Exists != nil && !r.Exists(rel) {
		return "", false
	}
	return rel, true
}

// slashed turns OS and Windows separators into "/".
func slashed(p string) string {
	if filepath.Separator == '\\' {
		p = filepath.ToSlash(p)
	}
	return strings.ReplaceAll(p, `\`, "/")
}

// volume returns the drive prefix ("C:") of a slash path, or "".
func volume(p string) string {
	if len(p) >= 2 && p[1] == ':' && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z') {
		return p[:2]
	}
	return ""
}

// cleanAbs cleans an absolute slash path (rooted, or with a drive letter and
// a root after it). It returns "" for anything else.
func cleanAbs(p string) string {
	v := volume(p)
	rest := p[len(v):]
	if !strings.HasPrefix(rest, "/") {
		return ""
	}
	if strings.HasPrefix(rest, "//") && v == "" { // UNC: keep the two slashes
		return "/" + path.Clean(rest)
	}
	return v + path.Clean(rest)
}

func resolveLexical(root, dir, raw string, fold bool) (string, bool) {
	if raw == "" || len(raw) > maxPath {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return "", false
		}
	}
	p := slashed(raw)
	var abs string
	if v := volume(p); v != "" {
		if !strings.HasPrefix(p[2:], "/") { // C:name is relative to a drive's own folder
			return "", false
		}
		abs = cleanAbs(p)
	} else if strings.HasPrefix(p, "/") {
		abs = cleanAbs(p)
	} else {
		abs = cleanAbs(dir + "/" + p)
	}
	if abs == "" {
		return "", false
	}
	return relativeTo(root, abs, fold)
}

// relativeTo returns abs below root as a slash path, element by element.
func relativeTo(root, abs string, fold bool) (string, bool) {
	rv, av := volume(root), volume(abs)
	if !sameElem(rv, av, true) {
		return "", false
	}
	rr, ar := root[len(rv):], abs[len(av):]
	if strings.HasPrefix(rr, "//") != strings.HasPrefix(ar, "//") {
		return "", false
	}
	rel, ok := trimPrefixPath(ar, rr, fold)
	if !ok || rel == "" {
		return "", false
	}
	return rel, true
}

// trimPrefixPath removes the folder prefix from p, whole elements only.
func trimPrefixPath(p, prefix string, fold bool) (string, bool) {
	if prefix == "/" {
		return strings.TrimPrefix(p, "/"), strings.HasPrefix(p, "/")
	}
	if len(p) <= len(prefix) || !sameElem(p[:len(prefix)], prefix, fold) || p[len(prefix)] != '/' {
		return "", false
	}
	return p[len(prefix)+1:], true
}

func hasPathPrefix(p, prefix string, fold bool) bool {
	if len(p) < len(prefix) || !sameElem(p[:len(prefix)], prefix, fold) {
		return false
	}
	return len(p) == len(prefix) || p[len(prefix)] == '/'
}

func sameElem(a, b string, fold bool) bool {
	if fold {
		return strings.EqualFold(a, b)
	}
	return a == b
}
