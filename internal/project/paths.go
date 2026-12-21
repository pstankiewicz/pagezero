package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"pagezero/internal/toolchain"
)

// maxPathLen bounds one project path as written in pagezero.toml.
const maxPathLen = 512

// FoldCase reports whether file names are compared case-insensitively on this
// OS (Windows and macOS).
func FoldCase() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

var reservedNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
	"conin$": true, "conout$": true,
	"com\u00b9": true, "com\u00b2": true, "com\u00b3": true,
	"lpt\u00b9": true, "lpt\u00b2": true, "lpt\u00b3": true,
}

// ReservedName reports whether a path element is a Windows device name
// (CON, NUL, COM1, CONIN$, COM¹, ...), with or without an extension, in any case.
func ReservedName(el string) bool {
	base := el
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	return reservedNames[strings.ToLower(base)]
}

// CheckRelPath checks the syntax of a project path as written in
// pagezero.toml: a relative, slash-separated path that stays below the project
// folder. It rejects absolute paths, "..", backslashes, drive letters (and any
// colon), UNC paths, empty elements, device names and characters Windows
// forbids, so a project means the same thing on every OS.
func CheckRelPath(p string) error {
	switch {
	case p == "":
		return toolchain.NewKeyed("path_empty", "", "path is empty")
	case len(p) > maxPathLen:
		return toolchain.NewKeyed("path_long", "", "path is too long")
	case !utf8.ValidString(p):
		return toolchain.NewKeyed("path_utf8", "", "path is not valid UTF-8")
	case strings.HasPrefix(p, "/"):
		return toolchain.NewKeyed("path_absolute", "", "absolute paths are not allowed; use a path inside the project folder")
	case strings.Contains(p, `\`):
		return toolchain.NewKeyed("path_backslash", "", `backslashes are not allowed; separate folders with "/"`)
	case strings.Contains(p, ":"):
		return toolchain.NewKeyed("path_colon", "", `":" is not allowed (drive letters and UNC paths are outside the project)`)
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`*?"<>|`, r) {
			return toolchain.NewKeyed("path_char", fmt.Sprintf("%q", r), "character %q is not allowed in a path", r)
		}
	}
	for _, el := range strings.Split(p, "/") {
		switch {
		case el == "":
			return toolchain.NewKeyed("path_empty_element", "", "path has an empty element")
		case el == "." || el == "..":
			return toolchain.NewKeyed("path_dots", el, "%q elements are not allowed; the path must stay inside the project folder", el)
		case strings.HasSuffix(el, ".") || strings.HasSuffix(el, " "):
			return toolchain.NewKeyed("path_trailing", el, "element %q ends with a dot or space", el)
		}
		if ReservedName(el) {
			return toolchain.NewKeyed("path_reserved", el, "element %q is a reserved device name", el)
		}
	}
	return nil
}

// within reports whether path is root or below it. Both must be clean absolute
// paths; fold compares them case-insensitively.
func within(root, path string, fold bool) bool {
	if fold {
		root, path = strings.ToLower(root), strings.ToLower(path)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// realPath resolves symbolic links in the deepest existing part of abs and
// appends the part that does not exist yet.
func realPath(abs string) (string, error) {
	p := abs
	for {
		if _, err := os.Lstat(p); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(p)
		if parent == p {
			return abs, nil
		}
		p = parent
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", err // for example a dangling symbolic link
	}
	rest, err := filepath.Rel(p, abs)
	if err != nil {
		return "", err
	}
	return filepath.Join(real, rest), nil
}

// resolveIn joins the project-relative slash path rel onto root and verifies
// that the result, with symbolic links resolved, is inside root. root must be
// an absolute path.
func resolveIn(root, rel string, fold bool) (string, error) {
	if err := CheckRelPath(rel); err != nil {
		return "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", toolchain.NewKeyed("path_root", err.Error(), "project folder: %v", err)
	}
	real, err := realPath(abs)
	if err != nil {
		return "", toolchain.NewKeyed("path_resolve", rel+": "+err.Error(), "cannot resolve %q: %v", rel, err)
	}
	if !within(realRoot, real, fold) {
		return "", toolchain.NewKeyed("path_symlink", rel, "%q leads outside the project folder through a symbolic link", rel)
	}
	return abs, nil
}

// samePath compares two slash paths the way the OS's file system does.
func samePath(a, b string, fold bool) bool {
	if fold {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Inside reports whether path (absolute) is root or below it once symbolic
// links are resolved, with file names compared the way the OS does. It is for
// callers that handle paths of existing or new files and folders outside the
// project file, such as the explorer.
func Inside(root, path string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	real, err := realPath(filepath.Clean(path))
	if err != nil {
		return false
	}
	return within(realRoot, real, FoldCase())
}
