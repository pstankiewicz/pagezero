package disk

import (
	"fmt"
	"path"
	"strings"
)

// ParseName converts the text of a name field to PETSCII: ordinary ASCII the
// way PETSCII does it, and {$xx} for any byte (graphic characters, a shifted
// space). The quote has no place in a name unless written as {$22}.
func ParseName(s string) ([]byte, error) {
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '{' {
			j := strings.IndexByte(s[i:], '}')
			if j < 0 || j > 5 {
				return nil, fmt.Errorf("name: unterminated {$xx} at character %d", i+1)
			}
			v, ok := parseHexByte(s[i+1 : i+j])
			if !ok {
				return nil, fmt.Errorf("name: %q is not {$xx}", s[i:i+j+1])
			}
			out = append(out, v)
			i += j
		} else {
			b, err := PETSCII(s[i:i+1], 1, `"`)
			if err != nil {
				return nil, err
			}
			out = append(out, b...)
		}
		if len(out) > MaxNameLen {
			return nil, ErrNameLength
		}
	}
	if len(out) == 0 {
		return nil, ErrEmptyName
	}
	return out, nil
}

// CheckFileName refuses a file name that LOAD and the DOS cannot use: a comma
// starts a file type, "*" and "?" are patterns and ":" ends the drive part.
// ParseName allows them (a disk name or a separator may hold them); the
// dialogs that name a file check it with this.
func CheckFileName(name []byte) error {
	for _, c := range name {
		switch c {
		case ',', '*', '?', ':':
			return ErrNameChar
		}
	}
	return nil
}

func parseHexByte(s string) (byte, bool) {
	s = strings.TrimPrefix(s, "$")
	if len(s) == 0 || len(s) > 2 {
		return 0, false
	}
	var v byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			c -= '0'
		case c >= 'a' && c <= 'f':
			c = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			c = c - 'A' + 10
		default:
			return 0, false
		}
		v = v<<4 | c
	}
	return v, true
}

// FormatName is the inverse of ParseName: the text that reads back to the
// same PETSCII bytes.
func FormatName(p []byte) string {
	var sb strings.Builder
	for _, c := range p {
		switch {
		case c >= 0x41 && c <= 0x5A:
			sb.WriteByte(c + 0x20)
		case c >= 0xC1 && c <= 0xDA:
			sb.WriteByte(c - 0x80)
		case c >= 0x20 && c <= 0x5F && c != '"':
			sb.WriteByte(c)
		default:
			fmt.Fprintf(&sb, "{$%02x}", c)
		}
	}
	return sb.String()
}

var hostExt = map[FileType]string{DEL: ".del", SEQ: ".seq", PRG: ".prg", USR: ".usr", REL: ".rel", CBM: ".cbm"}

// reservedHost are the device names Windows will not take as a file name.
func reservedHost(s string) bool {
	base := strings.ToUpper(s)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
		return true
	}
	return false
}

// HostName makes a file name for exporting a file: the name in ASCII with
// everything a host file system dislikes replaced by "_" and the extension of
// the type (.prg, .seq, ...). It is safe on Windows, macOS and Linux.
func HostName(name []byte, typ FileType) string {
	a := []byte(ASCII(name))
	for i, c := range a {
		switch {
		case c < 0x20 || c == 0x7F || strings.IndexByte(`<>:"/\|?*`, c) >= 0:
			a[i] = '_'
		}
	}
	s := strings.TrimRight(string(a), " .")
	s = strings.TrimLeft(s, " ")
	if s == "" {
		s = "_"
	}
	if reservedHost(s) {
		s = "_" + s
	}
	ext, ok := hostExt[typ]
	if !ok {
		ext = ".prg"
	}
	return s + ext
}

// FromHostName makes the name and type of a file to import from the name of
// a host file: the extension .prg, .seq, .usr or .del gives the type and is
// dropped; anything else is a PRG. The name is cut to 16 characters; what
// PETSCII cannot hold becomes "_".
func FromHostName(host string) (name []byte, typ FileType) {
	host = strings.ReplaceAll(host, `\`, "/")
	base := path.Base(host)
	typ = PRG
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		if t, ok := ParseType(base[i+1:]); ok {
			typ = t
			base = base[:i]
		} else if strings.EqualFold(base[i+1:], "bin") {
			base = base[:i]
		}
	}
	for i := 0; i < len(base) && len(name) < MaxNameLen; i++ {
		b, err := FileName(base[i : i+1])
		if err != nil {
			b = []byte{'_'}
		}
		name = append(name, b...)
	}
	if len(name) == 0 {
		name = []byte{'_'}
	}
	return name, typ
}

// Display is ASCII for showing a name: the horizontal line characters of
// PETSCII ($60, $C0), which separators are made of, become "─"; anything else
// that is not printable is still "?".
func Display(p []byte) string {
	var sb strings.Builder
	for _, c := range p {
		switch c {
		case 0x60, 0xC0:
			sb.WriteString("─")
		default:
			sb.WriteString(ASCII([]byte{c}))
		}
	}
	return sb.String()
}
