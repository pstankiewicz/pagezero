package teensyrom

import (
	"fmt"
	"strings"

	"pagezero/internal/fsutil"
)

// Folder is where PageZero puts what it sends, on the card or the drive.
const Folder = "/PageZero"

// RemotePath makes the path of a file on the cartridge from the name of a
// build output: "/PageZero/<safe name>". Latin diacritics become
// ASCII; the name is reduced to letters, digits, "-", "_" and "." so no path from a project can leave the folder.
func RemotePath(name string) (string, error) {
	base := name
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	var b strings.Builder
	lossy := false
	for _, r := range fsutil.FoldASCII(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
			if r >= 0x80 {
				lossy = true // a letter with no ASCII form
			}
		}
	}
	s := strings.Trim(b.String(), ".")
	if s == "" {
		return "", ErrBadPath
	}
	if len(s) > 64 {
		lossy = true
	}
	if lossy {
		// Names that were cut or lost characters get a short hash of the
		// original, so different programs never share one path (Send
		// deletes what is there).
		ext := ""
		if i := strings.LastIndexByte(s, '.'); i > 0 && len(s)-i <= 8 {
			ext = s[i:]
		}
		stem := s[:len(s)-len(ext)]
		if len(stem) > 64-len(ext)-4 {
			stem = stem[:64-len(ext)-4]
		}
		s = stem + "~" + fsutil.ShortHash(base) + ext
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
