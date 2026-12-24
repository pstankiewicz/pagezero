package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Trusted folders.
//
// A folder is trusted when the user said so; PageZero then runs the
// configured compilers on its files without being asked (the 6502 panel
// compiles C and Prog8 as you type). The list lives in the user's settings
// only ([trust] folders): a project file has no way to name it, so a project
// cannot trust itself.

// MaxTrustedFolders bounds the list.
const MaxTrustedFolders = 256

// Trust holds the folders the user trusts.
type Trust struct {
	// Folders are absolute folder paths, as CanonicalFolder gives them. A
	// folder is trusted with everything below it.
	Folders []string `toml:"folders"`
}

// CanonicalFolder returns the absolute, clean path of a folder with its
// symbolic links resolved. The part of the path that does not exist yet is
// kept as written, so the answer is the same before and after the folder is
// created.
func CanonicalFolder(p string) (string, error) {
	if p == "" {
		return "", errors.New("settings: empty folder")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("settings: %w", err)
	}
	abs = filepath.Clean(abs)
	var tail []string
	cur := abs
	for range 4096 {
		r, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				r = filepath.Join(r, tail[i])
			}
			return r, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("settings: %w", err)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
	return "", errors.New("settings: path is too deep")
}

// foldsCase reports whether file names are compared without case here.
func foldsCase() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

// trustKey turns a path into the text two paths are compared by: slashes
// only, no "." and ".." or repeated separators, no trailing separator, and
// lower case when the file system ignores the case (which also folds the
// drive letter). windows says that a backslash separates elements. A UNC
// prefix ("//host/share") keeps its two slashes.
func trustKey(p string, windows, fold bool) string {
	if windows {
		p = strings.ReplaceAll(p, `\`, "/")
	}
	if fold {
		p = strings.ToLower(p)
	}
	unc := strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///")
	p = path.Clean(p)
	if unc {
		p = "/" + p
	}
	return p
}

// hostKey is trustKey for this OS.
func hostKey(p string) string {
	return trustKey(p, runtime.GOOS == "windows", foldsCase())
}

// isRootKey reports whether a key is a file system root ("/" or "c:/"): it
// is never a trusted folder, as it would trust the whole disk.
func isRootKey(k string) bool {
	return k == "/" || k == "" || len(k) == 3 && k[1] == ':' && k[2] == '/' || len(k) == 2 && k[1] == ':'
}

// below reports whether the key p is the key dir or lies under it.
func below(p, dir string) bool {
	if p == dir {
		return true
	}
	if !strings.HasPrefix(p, dir) {
		return false
	}
	return strings.HasSuffix(dir, "/") || p[len(dir)] == '/'
}

// matchTrust reports whether the keys name the same folder, or the folder
// lies under the entry.
func matchTrust(entry, folder string) bool {
	return !isRootKey(entry) && below(folder, entry)
}

// TrustedBy returns the entry of Trust.Folders that makes a folder trusted
// (the folder itself or one of its parents), or "" when none does. Paths are
// compared as canonical absolute paths: symbolic links are resolved, a
// drive letter and the case are folded where the OS does so, a backslash is a
// separator on Windows, and a sibling that shares a prefix ("/a/projx" next
// to "/a/proj") is not below it.
func (s Settings) TrustedBy(folder string) string {
	c, err := CanonicalFolder(folder)
	if err != nil {
		return ""
	}
	fk := hostKey(c)
	for _, e := range s.Trust.Folders {
		if e == "" {
			continue
		}
		if matchTrust(hostKey(e), fk) {
			return e
		}
		// An entry written by hand may go through a link.
		if r, err := CanonicalFolder(e); err == nil && matchTrust(hostKey(r), fk) {
			return e
		}
	}
	return ""
}

// Trusts reports whether a folder is trusted.
func (s Settings) Trusts(folder string) bool { return s.TrustedBy(folder) != "" }

// ErrTrustRoot is returned when the user tries to trust a file system root.
var ErrTrustRoot = errors.New("settings: a disk root cannot be trusted")

// AddTrustedFolder writes a folder into the trusted list of the settings
// file at path (created when there is none). Only the [trust] folders value
// changes; the rest of the file stays as the user wrote it. It returns the
// canonical path that was stored.
func AddTrustedFolder(file, folder string) (string, error) {
	c, err := CanonicalFolder(folder)
	if err != nil {
		return "", err
	}
	if isRootKey(hostKey(c)) {
		return "", ErrTrustRoot
	}
	err = editTrust(file, func(list []string) ([]string, error) {
		for _, e := range list {
			if hostKey(e) == hostKey(c) {
				return list, nil
			}
		}
		if len(list) >= MaxTrustedFolders {
			return nil, fmt.Errorf("settings: more than %d trusted folders", MaxTrustedFolders)
		}
		return append(list, c), nil
	})
	return c, err
}

// RemoveTrustedFolder removes a folder from the list. A folder that is
// trusted only through a parent stays trusted: remove the parent (see
// TrustedBy).
func RemoveTrustedFolder(file, folder string) error {
	c, err := CanonicalFolder(folder)
	if err != nil {
		return err
	}
	ck := hostKey(c)
	return editTrust(file, func(list []string) ([]string, error) {
		out := list[:0:0]
		for _, e := range list {
			if hostKey(e) == ck {
				continue
			}
			if r, err := CanonicalFolder(e); err == nil && hostKey(r) == ck {
				continue
			}
			out = append(out, e)
		}
		return out, nil
	})
}

func editTrust(file string, f func([]string) ([]string, error)) error {
	return editSettingsText(file, func(text string) (string, error) {
		cur, _, err := Parse([]byte(text))
		if err != nil {
			return "", newEditError(EditBroken, "", err) // never overwrite a file that cannot be read
		}
		list, err := f(append([]string(nil), cur.Trust.Folders...))
		if err != nil {
			return "", err
		}
		return setTableKey(text, "trust", "folders", tomlStringArray(list))
	})
}

// tomlStringArray writes a list of strings as a one-line TOML array.
func tomlStringArray(list []string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, s := range list {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('"')
		for _, r := range s {
			switch {
			case r == '\\' || r == '"':
				b.WriteByte('\\')
				b.WriteRune(r)
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&b, `\u%04X`, r)
			default:
				b.WriteRune(r)
			}
		}
		b.WriteByte('"')
	}
	b.WriteByte(']')
	return b.String()
}

// validate checks the list read from the file.
func (t Trust) validate() error {
	if len(t.Folders) > MaxTrustedFolders {
		return fmt.Errorf("settings: trust.folders has more than %d entries", MaxTrustedFolders)
	}
	for _, f := range t.Folders {
		if err := checkValue(f); err != nil {
			return fmt.Errorf("settings: trust.folders: %w", err)
		}
	}
	return nil
}
