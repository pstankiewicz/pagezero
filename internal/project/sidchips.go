package project

import (
	"fmt"
	"strings"

	"pagezero/internal/vice"
)

// The SID chips of a run. VICE has one SID chip at $D400; a project that
// uses more (a tune of PSID version 3 or later with a second or third chip,
// or a program that drives several) lists the base addresses of the others:
//
//	sid_chips = [0xD420, 0xD440]
//
// PageZero starts VICE with -sidextra and -sid2address... for them and for the
// extra chips the project's tunes name in their headers. Addresses only: a
// project never gives options or programs. Each must be an address VICE takes
// (vice.ValidSIDAddress) and there are at most vice.MaxExtraSIDs.

// Issue keys of sid_chips; the UI translates them (Arg is the value).
const (
	KeySIDChipsMany = "prj_sid_chips_many"
	KeySIDChip      = "prj_sid_chip"
	KeySIDChipDup   = "prj_sid_chip_dup"
)

// checkSIDChips validates the addresses.
func checkSIDChips(chips []int, add addFunc) {
	if len(chips) > vice.MaxExtraSIDs {
		add("sid_chips", KeySIDChipsMany, fmt.Sprint(vice.MaxExtraSIDs), "too many SID chips (VICE has %d besides the one at $D400)", vice.MaxExtraSIDs)
		return
	}
	for i, a := range chips {
		field := fmt.Sprintf("sid_chips[%d]", i)
		if a < 0 || a > 0xFFFF || !vice.ValidSIDAddress(uint16(a)) {
			add(field, KeySIDChip, fmt.Sprintf("%d", a), "%d is not an address VICE takes for a SID chip ($D420 to $D7E0 or $DE00 to $DFE0, in steps of $20)", a)
			continue
		}
		for _, o := range chips[:i] {
			if o == a {
				add(field, KeySIDChipDup, fmt.Sprintf("$%04X", a), "the SID chip at $%04X is listed twice", a)
				break
			}
		}
	}
}

// SIDChipAddrs returns the validated extra chip addresses of the project.
func (p *Project) SIDChipAddrs() []uint16 {
	out := make([]uint16, 0, len(p.SIDChips))
	for _, a := range p.SIDChips {
		out = append(out, uint16(a))
	}
	return out
}

// BadSIDChip is the error of ParseSIDChips: Token is the part of the text
// that is not an address (shortened when it is long).
type BadSIDChip struct{ Token string }

func (e *BadSIDChip) Error() string {
	return fmt.Sprintf("project: %q is not a SID chip address", e.Token)
}

func badChip(tok string) error {
	if r := []rune(tok); len(r) > 16 {
		tok = string(r[:16]) + "..."
	}
	return &BadSIDChip{Token: tok}
}

// ParseSIDChips reads a list of addresses as a user types them: "$D420
// $D440", "0xD420,0xD440" or "d420" (hex, with or without the prefix),
// separated by spaces, commas or semicolons. It returns a *BadSIDChip naming
// the first thing it cannot take, and refuses a list longer than 16 or 256
// characters; the addresses themselves are checked by SetSIDChips (and
// vice.ValidSIDAddress).
func ParseSIDChips(s string) ([]uint16, error) {
	if len(s) > 256 {
		return nil, badChip(s)
	}
	var out []uint16
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\t' }) {
		t := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(f), "$"), "0x"), "0")
		if t == "" || len(t) > 4 {
			return nil, badChip(f)
		}
		var v uint16
		for _, c := range t {
			d := strings.IndexRune("0123456789abcdef", c)
			if d < 0 {
				return nil, badChip(f)
			}
			v = v<<4 | uint16(d)
		}
		out = append(out, v)
		if len(out) > 16 {
			return nil, badChip(f)
		}
	}
	return out, nil
}

// sidChipsLine is the text of the key.
func sidChipsLine(chips []uint16) string {
	parts := make([]string, len(chips))
	for i, a := range chips {
		parts[i] = fmt.Sprintf("0x%04X", a)
	}
	return "sid_chips = [" + strings.Join(parts, ", ") + "]"
}

// SetSIDChips writes sid_chips of the project file of the folder root (an
// empty list removes the key). The key is a line at the top level, before the
// first table; an existing one on a single line is replaced, with the rest
// of the text kept as it is. The result must load again as a valid project;
// if it does not (an address VICE does not take, too many chips), nothing is
// written and the error says what is wrong.
func SetSIDChips(root string, chips []uint16) error {
	return editFile(root, func(text string, p *Project) (string, error) {
		lines := strings.SplitAfter(text, "\n")
		first := len(lines) // the first table
		keyAt := -1
		for i, l := range lines {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "[") && first == len(lines) {
				first = i
			}
			if first == len(lines) && keyAt < 0 && isKeyLine(t, "sid_chips") {
				keyAt = i
			}
		}
		eol := "\n"
		if strings.Contains(text, "\r\n") {
			eol = "\r\n"
		}
		line := ""
		if len(chips) > 0 {
			line = sidChipsLine(chips) + eol
		}
		switch {
		case keyAt >= 0 && !strings.Contains(lines[keyAt], "]"):
			return "", fmt.Errorf("project: sid_chips is on several lines; edit it by hand")
		case keyAt >= 0:
			lines[keyAt] = line
		case line != "":
			// After the last top-level key line, so the comments of the header stay on top.
			at := 0
			for i := 0; i < first; i++ {
				if t := strings.TrimSpace(lines[i]); t != "" && !strings.HasPrefix(t, "#") {
					at = i + 1
				}
			}
			if at > 0 && !strings.HasSuffix(lines[at-1], "\n") {
				lines[at-1] += eol
			}
			lines = append(lines[:at], append([]string{line}, lines[at:]...)...)
		}
		return strings.Join(lines, ""), nil
	})
}

// isKeyLine says whether the trimmed line is "key = ...".
func isKeyLine(t, key string) bool {
	if !strings.HasPrefix(t, key) {
		return false
	}
	rest := strings.TrimSpace(t[len(key):])
	return strings.HasPrefix(rest, "=")
}
