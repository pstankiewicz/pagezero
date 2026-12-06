package gitrepo

import (
	"runtime"
	"strings"
	"unicode/utf8"
)

// Limits of the names this package accepts.
const (
	maxPath    = 4096
	maxRefName = 255
	maxURL     = 2048
	maxCommit  = 1 << 20 // bytes of a commit message
)

// ValidPath checks a path given to git: relative to the repository root,
// slash separated, with no ".." or "." element, no drive letter, no
// backslash, no control character. Paths from git itself pass (a file named
// with a newline does not: PageZero does not act on those).
func ValidPath(p string) error {
	switch {
	case p == "":
		return usage("path", "the path is empty")
	case len(p) > maxPath:
		return usage("path", "the path is too long")
	case !utf8.ValidString(p):
		return usage("path", "the path is not valid UTF-8")
	case p[0] == '/' || p[0] == '\\':
		return usage("path", "the path is absolute")
	case strings.Contains(p, "\\"):
		return usage("path", "the path has a backslash")
	case runtime.GOOS == "windows" && strings.Contains(p, ":"):
		return usage("path", "the path has a colon")
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			return usage("path", "the path has a control character")
		}
	}
	for _, el := range strings.Split(p, "/") {
		switch el {
		case "", ".", "..":
			return usage("path", "the path has an empty, \".\" or \"..\" element")
		}
		if el == ".git" || strings.EqualFold(el, ".git") {
			return usage("path", "the path is inside the git folder")
		}
	}
	return nil
}

// ValidRef checks the name of a branch (or a remote branch, "origin/x"):
// the rules of git check-ref-format, and never a leading "-", so a name can
// never be read as an option.
func ValidRef(name string) error {
	switch {
	case name == "":
		return usage("ref", "the name is empty")
	case len(name) > maxRefName:
		return usage("ref", "the name is too long")
	case !utf8.ValidString(name):
		return usage("ref", "the name is not valid UTF-8")
	case name[0] == '-':
		return usage("ref", "the name starts with a dash")
	case name[0] == '/' || name[len(name)-1] == '/' || name[len(name)-1] == '.':
		return usage("ref", "the name starts or ends with a separator or a dot")
	case name == "@" || strings.HasSuffix(name, ".lock"):
		return usage("ref", "the name is reserved")
	case strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.Contains(name, "//"):
		return usage("ref", "the name has \"..\", \"@{\" or \"//\"")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(" ~^:?*[\\", r) {
			return usage("ref", "the name has a character that is not allowed")
		}
	}
	for _, el := range strings.Split(name, "/") {
		if strings.HasPrefix(el, ".") || strings.HasSuffix(el, ".lock") {
			return usage("ref", "an element of the name starts with a dot or ends with .lock")
		}
	}
	return nil
}

// ValidHash checks an abbreviated or full object name: hex digits only.
func ValidHash(h string) error {
	if len(h) < 4 || len(h) > 64 {
		return usage("hash", "not a commit name")
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return usage("hash", "not a commit name")
		}
	}
	return nil
}

// ValidURL checks the address of a repository to clone: a URL of a plain
// transport, a scp-like "host:path", or a local path. A leading dash (an
// option) and the "transport::address" form (remote helpers, "ext::" runs
// any command) are refused.
func ValidURL(u string) error {
	switch {
	case u == "":
		return usage("clone", "the address is empty")
	case len(u) > maxURL:
		return usage("clone", "the address is too long")
	case !utf8.ValidString(u):
		return usage("clone", "the address is not valid UTF-8")
	case u[0] == '-':
		return usage("clone", "the address starts with a dash")
	}
	for i := 0; i < len(u); i++ {
		if u[i] <= 0x20 || u[i] == 0x7f {
			return usage("clone", "the address has a space or a control character")
		}
	}
	head := u
	if i := strings.IndexAny(u, "/\\"); i >= 0 {
		head = u[:i]
	}
	if strings.Contains(head, "::") {
		return usage("clone", "remote helpers (transport::address) are not allowed")
	}
	if i := strings.Index(u, "://"); i >= 0 {
		switch strings.ToLower(u[:i]) {
		case "https", "http", "ssh", "git", "file", "ssh+git", "git+ssh":
		default:
			return usage("clone", "this kind of address is not allowed")
		}
	}
	return nil
}

// RepoNameFromURL gives the folder name a clone of u would get: the last
// element of the address without ".git". It may be empty or unfit as a
// folder name; the caller validates it.
func RepoNameFromURL(u string) string {
	u = strings.TrimRight(strings.TrimSpace(u), "/\\")
	if i := strings.LastIndexAny(u, "/\\:"); i >= 0 {
		u = u[i+1:]
	}
	return strings.TrimSuffix(u, ".git")
}

// ValidMessage checks a commit message.
func ValidMessage(m string) error {
	switch {
	case strings.TrimSpace(m) == "":
		return usage("commit", "the message is empty")
	case len(m) > maxCommit:
		return usage("commit", "the message is too long")
	case strings.IndexByte(m, 0) >= 0 || !utf8.ValidString(m):
		return usage("commit", "the message is not valid text")
	}
	return nil
}
