package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/fsutil"
)

// removeUltimatePassword removes the line "password = ..." of the [ultimate]
// table (or a top-level "ultimate.password = ..." line) from the settings
// file at path and changes nothing else: comments, other tables, multi-line
// values, line endings (LF or CRLF) and the file mode stay as they are. The
// file is replaced atomically. It returns false, with the file untouched,
// when there is no such line, when the line is not a plain one-line value, or
// when the result would not parse without the password.
func removeUltimatePassword(path string) (bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	f.Close()
	if err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	if len(data) > MaxFileSize {
		return false, fmt.Errorf("settings: %s is larger than %d bytes", path, MaxFileSize)
	}
	out, ok := dropPasswordLine(data)
	if !ok {
		return false, nil
	}
	// Never write something that does not parse or still has the password.
	s, _, err := Parse(out)
	if err != nil || s.Ultimate.Password != "" {
		return false, nil
	}
	if err := writeAtomic(path, out, fi.Mode().Perm()); err != nil {
		return false, err
	}
	return true, nil
}

// dropPasswordLine returns data without the password line of [ultimate]. The
// scanner is linear: it follows strings (including multi-line ones), comments
// and brackets just far enough to know which lines are table headers and
// keys at the start of a statement.
func dropPasswordLine(data []byte) ([]byte, bool) {
	var (
		pos     int
		table   string // current table name, "" at the top
		ml      string // delimiter of a multi-line string we are in, or ""
		depth   int    // open [ and { of a value that goes over lines
		dropAt  = -1
		dropEnd int
	)
	for pos < len(data) {
		end := bytes.IndexByte(data[pos:], '\n')
		next := len(data)
		if end >= 0 {
			next = pos + end + 1
		}
		line := data[pos:next]
		if ml == "" && depth == 0 {
			t := bytes.TrimSpace(line)
			switch {
			case len(t) > 0 && t[0] == '[':
				table = headerName(t)
				ml, depth = scanValue(nil, 0, "")
			case len(t) > 0 && t[0] != '#':
				key := keyName(t)
				if (table == "ultimate" && key == "password") || (table == "" && key == "ultimate.password") {
					if dropAt >= 0 {
						return nil, false
					}
					ml2, d2 := scanValue(valueOf(t), 0, "")
					if ml2 != "" || d2 != 0 {
						return nil, false // not a one-line value
					}
					dropAt, dropEnd = pos, next
				} else {
					ml, depth = scanValue(valueOf(t), 0, "")
				}
			}
		} else {
			ml, depth = scanValue(line, depth, ml)
		}
		pos = next
	}
	if dropAt < 0 {
		return nil, false
	}
	out := make([]byte, 0, len(data))
	out = append(out, data[:dropAt]...)
	out = append(out, data[dropEnd:]...)
	return out, true
}

// headerName returns the name of the table in a header line such as
// "[ultimate]  # note" or "[[x]]"; array tables and anything odd give a name
// that matches nothing.
func headerName(t []byte) string {
	if len(t) > 1 && t[1] == '[' {
		return "[["
	}
	i := bytes.IndexByte(t, ']')
	if i < 0 {
		return "?"
	}
	name := string(bytes.TrimSpace(t[1:i]))
	if len(name) >= 2 && (name[0] == '"' || name[0] == '\'') && name[len(name)-1] == name[0] {
		name = name[1 : len(name)-1]
	}
	return name
}

// keyName returns the key of a "key = value" line without spaces and quotes
// around its parts; "" when the line has no "=".
func keyName(t []byte) string {
	i := bytes.IndexByte(t, '=')
	if i < 0 {
		return ""
	}
	k := bytes.TrimSpace(t[:i])
	var b []byte
	for _, c := range k {
		if c == ' ' || c == '\t' || c == '"' || c == '\'' {
			continue
		}
		b = append(b, c)
	}
	return string(b)
}

// valueOf returns what follows the first "=" of a key line.
func valueOf(t []byte) []byte {
	if i := bytes.IndexByte(t, '='); i >= 0 {
		return t[i+1:]
	}
	return nil
}

// scanValue reads s (a value or the rest of one) with the state of the
// previous line: ml is the delimiter of an open multi-line string, depth the
// number of open brackets. It returns the state after s.
func scanValue(s []byte, depth int, ml string) (string, int) {
	i := 0
	for i < len(s) {
		if ml != "" {
			j := bytes.Index(s[i:], []byte(ml))
			if j < 0 {
				return ml, depth
			}
			// In a basic multi-line string a backslash can escape a quote.
			if ml == `"""` && j > 0 && backslashes(s[:i+j])%2 == 1 {
				i += j + 1
				continue
			}
			i += j + 3
			ml = ""
			continue
		}
		switch c := s[i]; c {
		case '#':
			return "", depth
		case '"', '\'':
			if bytes.HasPrefix(s[i:], bytes.Repeat([]byte{c}, 3)) {
				ml = string([]byte{c, c, c})
				i += 3
				continue
			}
			i++
			for i < len(s) && s[i] != c {
				if c == '"' && s[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case '[', '{':
			depth++
			i++
		case ']', '}':
			if depth > 0 {
				depth--
			}
			i++
		default:
			i++
		}
	}
	return ml, depth
}

// backslashes counts the backslashes at the end of b.
func backslashes(b []byte) int {
	n := 0
	for i := len(b) - 1; i >= 0 && b[i] == '\\'; i-- {
		n++
	}
	return n
}

// writeAtomic replaces path with data through a temporary file in the same
// directory, keeping mode.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}
