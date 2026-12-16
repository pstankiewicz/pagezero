package lspserver

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// uriToPath turns a file: URI of the client into a path of this system. ok
// is false for another scheme (untitled:, git:) and for a URI that cannot be
// read. A drive letter may be written C:, c: or c%3A.
func uriToPath(uri string) (string, bool) { return uriToPathOS(uri, runtime.GOOS == "windows") }

func uriToPathOS(uri string, windows bool) (string, bool) {
	if len(uri) > 8192 || !strings.HasPrefix(strings.ToLower(uri), "file:") {
		return "", false
	}
	u, err := url.Parse(uri)
	if err != nil || u.Path == "" && u.Opaque != "" {
		return "", false
	}
	p := u.Path
	if p == "" || strings.ContainsRune(p, 0) {
		return "", false
	}
	host := u.Host
	if strings.EqualFold(host, "localhost") {
		host = ""
	}
	if windows {
		p = strings.ReplaceAll(p, "/", `\`)
		// "\C:\dir" -> "C:\dir"
		if len(p) >= 3 && p[0] == '\\' && isLetter(p[1]) && p[2] == ':' {
			p = p[1:]
		}
		if host != "" {
			return `\\` + host + p, true // a UNC share
		}
		if len(p) >= 2 && isLetter(p[0]) && p[1] == ':' {
			return strings.ToUpper(p[:1]) + p[1:], true
		}
		return "", false // a path with no drive is not a place on Windows
	}
	if host != "" {
		return "", false
	}
	return p, true
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// pathToURI is the file: URI of a path of this system.
func pathToURI(p string) string { return pathToURIOS(p, runtime.GOOS == "windows") }

func pathToURIOS(p string, windows bool) string {
	host := ""
	if windows {
		p = strings.ReplaceAll(p, `\`, "/")
		switch {
		case strings.HasPrefix(p, "//"):
			rest := p[2:]
			i := strings.IndexByte(rest, '/')
			if i < 0 {
				host, p = rest, "/"
			} else {
				host, p = rest[:i], rest[i:]
			}
		case len(p) >= 2 && isLetter(p[0]) && p[1] == ':':
			p = "/" + p
		}
	}
	u := url.URL{Scheme: "file", Host: host, Path: p}
	return u.String()
}

// pathKey is the text two paths are compared by: clean, and without case
// where the file system ignores it.
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}
