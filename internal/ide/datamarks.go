package ide

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
)

// MarkKind says how the disassembly shows a marked range.
type MarkKind string

// Kinds of marks. Code overrides data that the debug information says (a
// 64tass listing marks its data); the others show the bytes as data.
const (
	MarkCode   MarkKind = "code"
	MarkData   MarkKind = "data"
	MarkWord   MarkKind = "word"
	MarkText   MarkKind = "text"   // PETSCII
	MarkScreen MarkKind = "screen" // screen codes
)

// MaxDataMarks is the most ranges a project keeps.
const MaxDataMarks = 2000

func (k MarkKind) valid() bool {
	switch k {
	case MarkCode, MarkData, MarkWord, MarkText, MarkScreen:
		return true
	}
	return false
}

func (k MarkKind) style() m6502.DataStyle {
	switch k {
	case MarkWord:
		return m6502.DataWords
	case MarkText:
		return m6502.DataText
	case MarkScreen:
		return m6502.DataScreen
	}
	return m6502.DataBytes
}

// DataMark is a marked range, Start to End inclusive.
type DataMark struct {
	Start, End uint16
	Kind       MarkKind
}

// DataMarks is the set of marked ranges of the project. They are kept in the
// project's session and used by the disassembly. The ranges never overlap: a
// new mark replaces what it covers. Safe for concurrent use.
type DataMarks struct {
	mu    sync.Mutex
	items []DataMark // sorted by Start
	seq   uint64
}

// Seq changes whenever the set changes.
func (m *DataMarks) Seq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq
}

// List returns the ranges in address order.
func (m *DataMarks) List() []DataMark {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]DataMark(nil), m.items...)
}

// Len is the number of ranges.
func (m *DataMarks) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.items)
}

// cut removes [start, end] from the ranges, splitting those it falls inside.
// The caller holds the lock.
func (m *DataMarks) cut(start, end uint16) {
	var out []DataMark
	for _, x := range m.items {
		switch {
		case x.End < start || x.Start > end:
			out = append(out, x)
		default:
			if x.Start < start {
				out = append(out, DataMark{x.Start, start - 1, x.Kind})
			}
			if x.End > end {
				out = append(out, DataMark{end + 1, x.End, x.Kind})
			}
		}
	}
	m.items = out
}

// Mark marks [start, end] (inclusive) with a kind, replacing what was there.
func (m *DataMarks) Mark(start, end uint16, kind MarkKind) error {
	if !kind.valid() {
		return msgErr("mark_kind", fmt.Sprintf("%q is not a kind of mark", kind), string(kind))
	}
	if end < start {
		return msgErr("mark_order", "the range ends before it starts")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cut(start, end)
	if len(m.items) >= MaxDataMarks {
		return msgErr("mark_full", fmt.Sprintf("at most %d marked ranges", MaxDataMarks), fmt.Sprint(MaxDataMarks))
	}
	m.items = append(m.items, DataMark{start, end, kind})
	sort.Slice(m.items, func(i, j int) bool { return m.items[i].Start < m.items[j].Start })
	m.merge()
	m.seq++
	return nil
}

// merge joins touching ranges of the same kind.
func (m *DataMarks) merge() {
	out := m.items[:0]
	for _, x := range m.items {
		if n := len(out); n > 0 && out[n-1].Kind == x.Kind && int(out[n-1].End)+1 == int(x.Start) {
			out[n-1].End = x.End
			continue
		}
		out = append(out, x)
	}
	m.items = out
}

// Clear removes every mark in [start, end].
func (m *DataMarks) Clear(start, end uint16) {
	if end < start {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	before := len(m.items)
	m.cut(start, end)
	if len(m.items) != before {
		m.seq++
	}
}

// ClearAll removes all marks.
func (m *DataMarks) ClearAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.items) > 0 {
		m.items, m.seq = nil, m.seq+1
	}
}

// At returns the mark that covers addr.
func (m *DataMarks) At(addr uint16) (DataMark, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.at(addr)
}

func (m *DataMarks) at(addr uint16) (DataMark, bool) {
	i := sort.Search(len(m.items), func(i int) bool { return m.items[i].Start > addr })
	if i > 0 && m.items[i-1].End >= addr {
		return m.items[i-1], true
	}
	return DataMark{}, false
}

// DataMarkState is a saved mark.
type DataMarkState struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Kind  string `json:"kind"`
}

// Export returns the marks to be saved in the session.
func (m *DataMarks) Export() []DataMarkState {
	var out []DataMarkState
	for _, x := range m.List() {
		out = append(out, DataMarkState{int(x.Start), int(x.End), string(x.Kind)})
	}
	return out
}

// Restore replaces the marks with saved ones (nil clears them). Invalid
// entries are dropped.
func (m *DataMarks) Restore(saved []DataMarkState) {
	m.mu.Lock()
	m.items = nil
	m.seq++
	m.mu.Unlock()
	for _, s := range cleanDataMarks(saved) {
		_ = m.Mark(uint16(s.Start), uint16(s.End), MarkKind(s.Kind))
	}
}

// cleanDataMarks keeps the saved marks that are valid: a known kind, a range
// inside the address space, and at most MaxDataMarks.
func cleanDataMarks(in []DataMarkState) []DataMarkState {
	var out []DataMarkState
	for _, s := range in {
		if s.Start < 0 || s.End > 0xFFFF || s.End < s.Start || !MarkKind(s.Kind).valid() || len(out) >= MaxDataMarks {
			continue
		}
		out = append(out, s)
	}
	return out
}

// ParseMark reads what the user typed for a mark: a kind (data, word, text,
// screen, code, or clear to remove marks) and optionally where it ends or
// what range it covers:
//
//	data               the byte at from
//	text +16           16 bytes from from
//	word $c010         from from to $c010
//	code $c000-$c01f   an explicit range
//
// from is where the user pointed. in resolves labels and may be nil. clear is
// set for "clear".
func ParseMark(in *debuginfo.Info, from uint16, text string) (start, end uint16, kind MarkKind, clear bool, err error) {
	f := strings.Fields(text)
	if len(f) == 0 || len(f) > 2 {
		return 0, 0, "", false, msgErr("mark_syntax", "expected: data|word|text|screen|code|clear [end | +length | start-end]")
	}
	word := strings.ToLower(f[0])
	if word == "clear" {
		clear = true
	} else {
		kind = MarkKind(word)
		if !kind.valid() {
			return 0, 0, "", false, msgErr("mark_kind", fmt.Sprintf("%q is not a kind of mark", f[0]), f[0])
		}
	}
	start, end = from, from
	if len(f) == 2 {
		arg := f[1]
		switch {
		case strings.HasPrefix(arg, "+"):
			n, ok := parseLen(arg[1:])
			if !ok || int(from)+n > 0x10000 {
				return 0, 0, "", false, msgErr("watch_length", fmt.Sprintf("%q is not a length that fits", arg), arg)
			}
			end = from + uint16(n-1)
		case strings.Contains(arg, ".."):
			a, b, _ := strings.Cut(arg, "..")
			if start, err = ParseAddr(in, a); err != nil {
				return 0, 0, "", false, err
			}
			if end, err = ParseAddr(in, b); err != nil {
				return 0, 0, "", false, err
			}
		default:
			if a, b, ok := strings.Cut(arg, "-"); ok && a != "" && b != "" {
				if s, err1 := ParseAddr(in, a); err1 == nil {
					if e, err2 := ParseAddr(in, b); err2 == nil {
						start, end = s, e
						break
					}
				}
			}
			if end, err = ParseAddr(in, arg); err != nil {
				return 0, 0, "", false, err
			}
		}
	}
	if end < start {
		return 0, 0, "", false, msgErr("mark_order", "the range ends before it starts")
	}
	return start, end, kind, clear, nil
}

func parseLen(s string) (int, bool) {
	if s == "" || len(s) > 5 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, n >= 1 && n <= 0x10000
}

// marker is the DataMarker the disassembly uses: the user's marks first, then
// what the debug information says is data (a listing that marks data).
type marker struct {
	marks *DataMarks
	info  *debuginfo.Info
	list  []DataMark // snapshot of the marks
}

func newMarker(marks *DataMarks, info *debuginfo.Info) *marker {
	mk := &marker{info: info}
	if marks != nil {
		mk.list = marks.List()
	}
	return mk
}

func (k *marker) mark(addr uint16) (DataMark, bool) {
	i := sort.Search(len(k.list), func(i int) bool { return k.list[i].Start > addr })
	if i > 0 && k.list[i-1].End >= addr {
		return k.list[i-1], true
	}
	return DataMark{}, false
}

// DataEnd implements m6502.DataMarker.
func (k *marker) DataEnd(addr uint16) (uint32, bool) {
	if mk, ok := k.mark(addr); ok {
		if mk.Kind == MarkCode {
			return 0, false
		}
		return uint32(mk.End) + 1, true
	}
	if k.info == nil {
		return 0, false
	}
	loc, ok := k.info.LineAt(addr)
	if !ok || !loc.Data {
		return 0, false
	}
	end := uint32(addr) + 1
	for end < 0x10000 && end < uint32(addr)+8 {
		if _, user := k.mark(uint16(end)); user {
			break
		}
		if l, ok := k.info.LineAt(uint16(end)); !ok || !l.Data {
			break
		}
		end++
	}
	return end, true
}

// StyleAt implements m6502.StyledMarker.
func (k *marker) StyleAt(addr uint16) m6502.DataStyle {
	if mk, ok := k.mark(addr); ok {
		return mk.Kind.style()
	}
	return m6502.DataBytes
}
