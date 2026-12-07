package ide

import (
	"fmt"
	"pagezero/internal/addrref"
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

// ParseAddr reads an address the user typed. It is the one resolver of the
// IDE's address prompts (watchpoints, memory view, go to address): a number in
// any notation the memory documentation understands ($c000, 0xc000, 49152,
// %1100..., &HC000), an expression such as $c000+3, or the name of a label of
// the build (in; it may be nil). A bare hex number without a prefix is read
// last, when no label has that name.
func ParseAddr(in *debuginfo.Info, s string) (uint16, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, msgErr("addr_empty", "empty address")
	}
	if a, err := ParseGotoAddr(s, InfoEnv(in)); err == nil {
		return a, nil
	}
	if v, err := strconv.ParseUint(s, 16, 32); err == nil && v <= 0xFFFF {
		return uint16(v), nil
	}
	if strings.HasPrefix(s, "$") || strings.HasPrefix(s, "0x") || allDigits(s) {
		return 0, msgErr("addr_range", fmt.Sprintf("%q is not an address between 0 and $FFFF", s), s)
	}
	return 0, msgErr("addr_unknown", fmt.Sprintf("%q is not an address or a known label", s), s)
}

// InfoEnv is a resolver environment that knows the labels of a build.
func InfoEnv(in *debuginfo.Info) addrref.Env {
	if in == nil {
		return addrref.Env{}
	}
	return addrref.Env{Symbol: func(name string) (addrref.SymInfo, bool) {
		sym, ok := in.Lookup(name)
		return addrref.SymInfo{Value: int64(sym.Addr), Label: true}, ok
	}}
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
// mix such as rw; default rw) and an address, a range or a label. Every address
// goes through ParseAddr, the one resolver (any notation, labels); the forms
// "a..b", "a-b" (a range) and "a+n" (n bytes) are the watch syntax around it:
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
			sp, err := rangeSpec(in, spec, a, b)
			if err == nil {
				return sp, nil
			}
			// Two addresses with a minus between them are a range, never
			// the difference of them.
			_, ea := ParseAddr(in, a)
			_, eb := ParseAddr(in, b)
			if ea == nil && eb == nil {
				return spec, err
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
