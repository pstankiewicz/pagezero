package teensyrom

import (
	"fmt"
	"strings"
)

// Folder is where PageZero puts what it sends, on the card or the drive.
const Folder = "/PageZero"

// RemotePath makes the path of a file on the cartridge from the name of a
// build output: "/PageZero/<safe name>". The name is reduced to letters,
// digits, "-", "_" and "." so no path from a project can leave the folder.
func RemotePath(name string) (string, error) {
	base := name
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), ".")
	if s == "" {
		return "", ErrBadPath
	}
	if len(s) > 64 {
		// Keep the extension.
		ext := ""
		if i := strings.LastIndexByte(s, '.'); i >= 0 && len(s)-i <= 8 {
			ext = s[i:]
		}
		s = s[:64-len(ext)] + ext
	}
	p := Folder + "/" + s
	return p, ValidateRemotePath(p)
}

// ValidateRemotePath checks a path before it is sent: absolute, printable
// ASCII, no ".." or empty parts, and short enough for the firmware's buffer.
func ValidateRemotePath(p string) error {
	if p == "" || p[0] != '/' || len(p) > MaxPath {
		return ErrBadPath
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] >= 0x7f || p[i] == '\\' {
			return ErrBadPath
		}
	}
	parts := strings.Split(p[1:], "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("%w: %q", ErrBadPath, p)
		}
	}
	return nil
}
