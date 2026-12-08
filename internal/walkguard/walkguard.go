// Package walkguard decides which folders a recursive walker (file index,
// symbol index, text search, picture scan) may enter. Walking a home folder or
// a file system root would read the whole disk, and on macOS it makes the
// system ask the user for access to Photos, Music, Documents and more.
package walkguard

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Limits shared by the walkers. Every walker also keeps its own cap on files.
const (
	MaxDirs  = 10000 // folders looked at in one walk
	MaxDepth = 16    // folder depth below the root
)

// SkipTree names folders no walker enters, wherever they are.
var SkipTree = map[string]bool{
	".git": true, ".hg": true, ".svn": true, "node_modules": true, "__pycache__": true,
}

// macProtected are the folders below the home folder that macOS guards with
// privacy prompts (TCC), as names relative to home.
var macProtected = []string{
	"library", "music", "pictures", "movies", "desktop", "documents",
	"downloads", "applications", "library/mobile documents",
}

// candidate holds the last path element of every protected folder.
var candidate = map[string]bool{
	"library": true, "music": true, "pictures": true, "movies": true, "desktop": true,
	"documents": true, "downloads": true, "applications": true, "mobile documents": true, "volumes": true,
}

// Refused reports whether root must not be walked: the home folder, a folder
// above it (such as /Users), or a file system or drive root.
func Refused(root string) bool {
	return refused(norm(resolve(root), fold()), norm(home(), fold()))
}

// Skip reports whether a walker started at root must not descend into dir
// (an absolute path below root): the protected folders of macOS and the
// volumes folder, unless root itself is inside them.
func Skip(root, dir string) bool {
	if runtime.GOOS != "darwin" || !candidate[strings.ToLower(filepath.Base(dir))] {
		return false // cheap exit: most folders are not a protected name
	}
	return skip(norm(resolve(root), true), norm(resolve(dir), true), norm(home(), true), true)
}

func fold() bool { return runtime.GOOS == "darwin" || runtime.GOOS == "windows" }

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return resolve(h)
}

// resolve follows symbolic links when it can (/var is /private/var on macOS).
func resolve(p string) string {
	if p == "" {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// norm turns a path into a clean slash path, lower case when fold is set,
// without a trailing slash (a root stays "/" or "c:/"). Backslashes are
// separators, so Windows paths work on any host.
func norm(p string, fold bool) string {
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, `\`, "/")
	p = strings.TrimPrefix(p, "//?/") // the \\?\C:\ form
	if fold {
		p = strings.ToLower(p)
	}
	var parts []string
	abs := strings.HasPrefix(p, "/")
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
		case "..":
			if n := len(parts); n > 0 && !strings.HasSuffix(parts[n-1], ":") {
				parts = parts[:n-1]
			}
		default:
			parts = append(parts, s)
		}
	}
	out := strings.Join(parts, "/")
	if abs {
		return "/" + out
	}
	if len(parts) == 1 && strings.HasSuffix(parts[0], ":") {
		return out + "/" // a drive root
	}
	return out
}

func isRoot(n string) bool {
	if n == "/" {
		return true
	}
	return len(n) == 3 && n[1] == ':' && n[2] == '/'
}

func within(n, dir string) bool {
	return n == dir || strings.HasPrefix(n, strings.TrimSuffix(dir, "/")+"/")
}

func refused(root, home string) bool {
	if root == "" || isRoot(root) {
		return true
	}
	if home == "" {
		return false
	}
	return within(home, root)
}

func skip(root, dir, home string, mac bool) bool {
	if !mac {
		return false
	}
	for _, name := range macProtected {
		if (home != "" && dir == home+"/"+name) || otherHome(dir, name) {
			return !within(root, dir)
		}
	}
	return dir == "/volumes" && !within(root, "/volumes")
}

// otherHome reports whether dir is /users/<someone>/<name>: the protected
// folders of any account are left alone, not only ours.
func otherHome(dir, name string) bool {
	rest, ok := strings.CutPrefix(dir, "/users/")
	if !ok {
		return false
	}
	user, sub, ok := strings.Cut(rest, "/")
	return ok && user != "" && sub == name
}
