package ide

import (
	"fmt"
	"strconv"
	"strings"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/vice/binmon"
)

// MsgError is an error the UI can show in its own language: Key is the ID of
// the message and Args its values ({{.Arg1}}, {{.Arg2}}); Error is the English
// text.
type MsgError struct {
	Key  string
	Args []string
	Text string
}

func (e *MsgError) Error() string { return e.Text }

func msgErr(key, text string, args ...string) error {
	return &MsgError{Key: key, Args: args, Text: text}
}

// ParseAddr reads an address the user typed: $c000 or 0xc000 (hex), plain
// digits (decimal), or the name of a label of the build (in) when it is not
// a number. in may be nil.
func ParseAddr(in *debuginfo.Info, s string) (uint16, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, msgErr("addr_empty", "empty address")
	}
	var digits string
	base := 10
	switch {
	case s[0] == '$':
		digits, base = s[1:], 16
	case len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X'):
		digits, base = s[2:], 16
	case allDigits(s):
		digits = s
	}
	if digits != "" {
		v, err := strconv.ParseUint(digits, base, 32)
		if err != nil || v > 0xFFFF {
			return 0, msgErr("addr_range", fmt.Sprintf("%q is not an address between 0 and $FFFF", s), s)
		}
		return uint16(v), nil
	}
	if in != nil {
		if sym, ok := in.Lookup(s); ok {
			return sym.Addr, nil
		}
	}
	// A bare hex number without a prefix, when no label has that name.
	if v, err := strconv.ParseUint(s, 16, 32); err == nil && v <= 0xFFFF {
		return uint16(v), nil
	}
	return 0, msgErr("addr_unknown", fmt.Sprintf("%q is not an address or a known label", s), s)
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// ParseWatch reads the text of a watchpoint: an optional access (r, w, x or a
// mix such as rw; default rw) and an address, a range or a label:
//
//	w $d020
//	rw $d800-$d81f
//	x label
//	$0400+40          (40 bytes from $0400)
func ParseWatch(in *debuginfo.Info, text string) (debugger.WatchSpec, error) {
	f := strings.Fields(text)
	spec := debugger.WatchSpec{Mode: binmon.OpLoad | binmon.OpStore}
	if len(f) == 2 {
		mode, ok := parseMode(f[0])
		if !ok {
			return spec, msgErr("watch_access", fmt.Sprintf("%q: access must be r, w, x or a mix of them", f[0]), f[0])
		}
		spec.Mode = mode
		f = f[1:]
	}
	if len(f) != 1 {
		return spec, msgErr("watch_syntax", "expected: [r|w|x] address, range (a-b) or label")
	}
	target := f[0]
	switch {
	case strings.Contains(target, ".."):
		a, b, _ := strings.Cut(target, "..")
		return rangeSpec(in, spec, a, b)
	case strings.Contains(target, "+"):
		a, n, _ := strings.Cut(target, "+")
		start, err := ParseAddr(in, a)
		if err != nil {
			return spec, err
		}
		length, err := strconv.Atoi(n)
		if err != nil || length < 1 || int(start)+length > 0x10000 {
			return spec, msgErr("watch_length", fmt.Sprintf("%q is not a length that fits", n), n)
		}
		spec.Addr, spec.Len = start, length
		return spec, nil
	case strings.Contains(target, "-") && !strings.HasPrefix(target, "-"):
		if a, b, _ := strings.Cut(target, "-"); a != "" && b != "" {
			if sp, err := rangeSpec(in, spec, a, b); err == nil {
				return sp, nil
			}
		}
	}
	start, err := ParseAddr(in, target)
	if err != nil {
		return spec, err
	}
	spec.Addr, spec.Len = start, 1
	return spec, nil
}

func rangeSpec(in *debuginfo.Info, spec debugger.WatchSpec, a, b string) (debugger.WatchSpec, error) {
	start, err := ParseAddr(in, a)
	if err != nil {
		return spec, err
	}
	end, err := ParseAddr(in, b)
	if err != nil {
		return spec, err
	}
	if end < start {
		return spec, msgErr("watch_range_order", "the range ends before it starts: "+strings.TrimSpace(a+".."+b), strings.TrimSpace(a+".."+b))
	}
	spec.Addr, spec.Len = start, int(end)-int(start)+1
	return spec, nil
}

func parseMode(s string) (binmon.CPUOp, bool) {
	var m binmon.CPUOp
	for _, c := range strings.ToLower(s) {
		switch c {
		case 'r':
			m |= binmon.OpLoad
		case 'w':
			m |= binmon.OpStore
		case 'x':
			m |= binmon.OpExec
		default:
			return 0, false
		}
	}
	return m, m != 0
}
