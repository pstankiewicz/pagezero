package gametest

import (
	"fmt"
	"strings"

	"pagezero/internal/debuginfo"
)

// Labels are the symbols of a build, by which a test names memory.
type Labels interface {
	// Addr is the address of a label.
	Addr(name string) (int, bool)
	// Names lists the labels, for the "closest name" hint.
	Names() []string
}

// maxLabelNames bounds the labels compared for the hint.
const maxLabelNames = 200000

// HasLabels says whether the test names memory by a label, so that
// [Test.Resolve] is needed before it runs.
func (t *Test) HasLabels() bool {
	for _, a := range t.Asserts {
		if isLabel(a.Mem) {
			return true
		}
	}
	for _, p := range t.Pokes {
		if isLabel(p.Mem) {
			return true
		}
	}
	for _, r := range t.Reads {
		if isLabel(r.Mem) {
			return true
		}
	}
	return false
}

// unresolved is the first label no [Test.Resolve] has turned into an address.
func (t *Test) unresolved() string {
	for _, a := range t.Asserts {
		if isLabel(a.Mem) && !a.resolved {
			return a.Mem
		}
	}
	for _, p := range t.Pokes {
		if isLabel(p.Mem) && !p.resolved {
			return p.Mem
		}
	}
	for _, r := range t.Reads {
		if isLabel(r.Mem) && !r.resolved {
			return r.Mem
		}
	}
	return ""
}

// Resolve turns the labels written as the mem of assertions and pokes into
// addresses, with the labels of the build (nil: the build has none). The first
// unknown label or address past $FFFF is an error naming the event, its line
// and key; an unknown label gets the closest known name.
func (t *Test) Resolve(l Labels) error {
	bad := func(table string, i int, key, f string, a ...any) error {
		return fmt.Errorf("%w: %s %d%s: %s", ErrFormat, table, i+1, t.where(table, i, key), fmt.Sprintf(f, a...))
	}
	look := func(table string, i int, mem string, n int) (int, error) {
		if !isLabel(mem) {
			a, _ := ParseNumber(mem, 0xFFFF)
			return a, nil
		}
		addr, ok := 0, false
		if l != nil {
			addr, ok = l.Addr(mem)
		}
		if !ok {
			hint := ""
			if l != nil {
				if c := closestName(mem, l.Names()); c != "" {
					hint = fmt.Sprintf(" (closest: %q)", c)
				}
			} else {
				hint = " (the build gave no labels)"
			}
			return 0, bad(table, i, "mem", "unknown label %q%s", mem, hint)
		}
		if addr < 0 || addr+n > 0x10000 {
			return 0, bad(table, i, "mem", "label %q is $%04X, %d bytes there go past $FFFF", mem, addr, n)
		}
		return addr, nil
	}
	for i := range t.Pokes {
		p := &t.Pokes[i]
		addr, err := look("poke", i, p.Mem, len(p.Bytes))
		if err != nil {
			return err
		}
		p.addr, p.resolved = addr, true
	}
	for i := range t.Reads {
		r := &t.Reads[i]
		addr, err := look("read", i, r.Mem, r.n())
		if err != nil {
			return err
		}
		r.addr, r.resolved = addr, true
	}
	for i := range t.Asserts {
		a := &t.Asserts[i]
		if a.Mem == "" {
			continue
		}
		n := a.width()
		if !a.valueMode() {
			b, _ := ParseBytes(a.Eq)
			n = len(b)
		}
		addr, err := look("assert", i, a.Mem, n)
		if err != nil {
			return err
		}
		a.addr, a.resolved = addr, true
	}
	return nil
}

// closestName finds the name nearest to want: the same name in another case,
// else the smallest edit distance, when it is small. "" for none.
func closestName(want string, names []string) string {
	if len(names) > maxLabelNames {
		names = names[:maxLabelNames]
	}
	lw := strings.ToLower(want)
	best, bd := "", 1<<30
	limit := max(2, len(want)/3)
	for _, n := range names {
		if strings.ToLower(n) == lw {
			return n
		}
		if d := len(n) - len(want); d > limit || -d > limit || len(n) > 64 {
			continue
		}
		if d := editDistance(lw, strings.ToLower(n)); d < bd {
			best, bd = n, d
		}
	}
	if bd > limit {
		return ""
	}
	return best
}

// editDistance is the Levenshtein distance of two short strings.
func editDistance(a, b string) int {
	if len(a) > 64 {
		a = a[:64]
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

type infoLabels struct{ in *debuginfo.Info }

func (l infoLabels) Addr(name string) (int, bool) {
	s, ok := l.in.Lookup(name)
	return int(s.Addr), ok
}

func (l infoLabels) Names() []string {
	syms := l.in.Symbols()
	out := make([]string, len(syms))
	for i, s := range syms {
		out[i] = s.Name
	}
	return out
}

// InfoLabels gives the symbols of a build's debug information as [Labels];
// nil for a build without any.
func InfoLabels(in *debuginfo.Info) Labels {
	if in == nil {
		return nil
	}
	return infoLabels{in}
}
