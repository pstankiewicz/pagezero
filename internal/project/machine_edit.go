package project

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/machine"
)

// ErrUnsafeEdit says pagezero.toml has a form of the key that a minimal
// edit cannot handle (a dotted or multi-line value, a duplicate key). The
// file is left as it is; the user edits it by hand.
var ErrUnsafeEdit = errors.New("project: the machine setting in pagezero.toml has a form that cannot be edited safely")

// SetMachine writes the machine (and, for a VIC-20, its RAM expansion) into
// the project file of the folder root. Only the lines of "machine" and
// "expansion" change: other lines, comments (also after the value), the
// order and the line ends (LF or CRLF) are kept. The result must load again
// as a valid project (a C64-only feature such as a tune refuses another
// machine); if it does not, or the keys are in a form the edit does not
// handle, nothing is written. expansion is ignored for a machine without
// expansions and defaults to the first of the list for one that has them.
func SetMachine(root, id, expansion string) error {
	if _, ok := machine.Target(id); !ok {
		return fmt.Errorf("project: unknown machine %q", id)
	}
	list := machine.Expansions(id)
	if list != nil {
		if expansion == "" {
			expansion = list[0]
		}
		ok := false
		for _, e := range list {
			ok = ok || e == expansion
		}
		if !ok {
			return fmt.Errorf("project: unknown RAM expansion %q for machine %q", expansion, id)
		}
	}
	return editFile(root, func(text string, _ *Project) (string, error) {
		return setMachineText(text, id, expansion, list != nil)
	})
}

// kvLine is a "key = value" line of the file's header (before the first
// table), split so that the value can be replaced.
type kvLine struct {
	idx    int    // index in the lines
	prefix string // everything up to the value: indent, key, "=", spaces
	rest   string // after the value: spaces, comment and line end
}

func setMachineText(text, id, expansion string, hasExp bool) (string, error) {
	eol := "\n"
	if i := strings.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		eol = "\r\n"
	}
	lines := strings.SplitAfter(text, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	// The header ends at the first table line.
	header := len(lines)
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			header = i
			break
		}
	}
	find := func(key string) (*kvLine, error) {
		var found *kvLine
		for i := 0; i < header; i++ {
			t := strings.TrimLeft(lines[i], " \t")
			if !strings.HasPrefix(t, key) {
				continue
			}
			after := strings.TrimLeft(t[len(key):], " \t")
			if after == "" || after[0] != '=' {
				if len(t) > len(key) && (t[len(key)] == '.' || t[len(key)] == '"' || t[len(key)] == '\'') {
					return nil, ErrUnsafeEdit
				}
				continue // another key with the same start (machines = ...)
			}
			if found != nil {
				return nil, ErrUnsafeEdit
			}
			// The value: one basic or literal string on the line.
			vstart := len(lines[i]) - len(strings.TrimLeft(after[1:], " \t"))
			val := lines[i][vstart:]
			if val == "" || (val[0] != '"' && val[0] != '\'') || strings.HasPrefix(val, `"""`) || strings.HasPrefix(val, `'''`) {
				return nil, ErrUnsafeEdit
			}
			end := -1
			for j := 1; j < len(val); j++ {
				if val[0] == '"' && val[j] == '\\' {
					j++
					continue
				}
				if val[j] == val[0] {
					end = j + 1
					break
				}
				if val[j] == '\n' || val[j] == '\r' {
					break
				}
			}
			if end < 0 {
				return nil, ErrUnsafeEdit
			}
			found = &kvLine{idx: i, prefix: lines[i][:vstart], rest: val[end:]}
		}
		return found, nil
	}
	mk, err := find("machine")
	if err != nil {
		return "", err
	}
	ek, err := find("expansion")
	if err != nil {
		return "", err
	}
	// Expansion first (a later index is not shifted by an earlier insert).
	insertAt := func(at int, line string) {
		lines = append(lines, "")
		copy(lines[at+1:], lines[at:])
		lines[at] = line
		header++
	}
	// The line a new key goes after: the last key line of the header, else
	// before the first table's own comment block.
	anchor := func() int {
		last := -1
		for i := 0; i < header; i++ {
			t := strings.TrimSpace(lines[i])
			if t != "" && !strings.HasPrefix(t, "#") {
				last = i
			}
		}
		if last >= 0 {
			return last + 1
		}
		at := header
		for at > 0 && strings.HasPrefix(strings.TrimSpace(lines[at-1]), "#") {
			at--
		}
		return at
	}
	line := func(key, val string) string { return key + " = " + tomlString(val) + eol }
	ensureEOL := func(at int) {
		if at > 0 && !strings.HasSuffix(lines[at-1], "\n") {
			lines[at-1] += eol
		}
	}
	// machine
	switch {
	case mk != nil:
		lines[mk.idx] = mk.prefix + tomlString(id) + mk.rest
	case id != machine.C64.ID:
		at := anchor()
		ensureEOL(at)
		insertAt(at, line("machine", id))
		if ek != nil && ek.idx >= at {
			ek.idx++
		}
		mk = &kvLine{idx: at}
	}
	// expansion
	switch {
	case !hasExp && ek != nil:
		rest := strings.TrimSpace(ek.rest)
		if strings.HasPrefix(rest, "#") {
			lines[ek.idx] = rest + eol // keep the comment, drop the key
		} else {
			lines = append(lines[:ek.idx], lines[ek.idx+1:]...)
			header--
		}
	case hasExp && ek != nil:
		lines[ek.idx] = ek.prefix + tomlString(expansion) + ek.rest
	case hasExp && expansion != "none":
		at := anchor()
		if mk != nil {
			at = mk.idx + 1
		}
		ensureEOL(at)
		insertAt(at, line("expansion", expansion))
	}
	return strings.Join(lines, ""), nil
}
