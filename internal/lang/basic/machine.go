package basic

import "pagezero/internal/machine"

// BASIC 3.5 (C16, C116, Plus/4) and BASIC 7.0 (C128) as dialects. The spec
// takes them as syntax for moving code between the machines: the programs
// are tokenized, listed, coloured and checked here, but a C64 does not run
// them (see docs/basic-dialects.md).
//
// Both start with the words of BASIC V2 (same bytes, $80-$CB) and add their
// own words behind them. BASIC 7.0 also has two prefix tokens, $CE and $FE,
// each followed by the number of a word.
//
// A real VICE (xplus4, x128) gave the rules below, see
// TestRealVICEMachineWords:
//   - The ROM takes the first word in table order that fits, for a whole
//     word as for an abbreviation (a lower case prefix and a shifted letter).
//   - In BASIC 3.5 the table is the one of the token numbers: $80-$FD.
//   - In BASIC 7.0 the words of the $CE and $FE tables come before the
//     main table. That is why DOPEN is $FE $0D and not DO and PEN, why pO is
//     POT ($CE $02) and not POKE, and sT is STASH, not STOP.

// machineWord is one word of a machine's BASIC, in search order.
type machineWord struct {
	text string
	tok  uint16 // $80-$FD, or prefix<<8 | number
}

// machineTable is the vocabulary of one machine's BASIC.
type machineTable struct {
	words  []machineWord // search order
	byByte [256][]int32  // first byte of the text -> positions in words
	single [0x100 - 0x80]string
	ext    map[uint16]string
	groups []extGroup
}

// extGroup is a table of words behind a prefix token. Without nums the
// first word has the number 2 and the next ones follow (BASIC 7.0); with
// nums, nums[i] is the number of words[i] (the Commander X16).
type extGroup struct {
	prefix byte
	words  []string
	nums   []byte
}

// num is the number of words[i].
func (g extGroup) num(i int) byte {
	if g.nums != nil {
		return g.nums[i]
	}
	return byte(i + 2)
}

// newMachineTable builds the table of a BASIC whose ROM searches the prefix
// tables before the main table (BASIC 3.5 and 7.0).
func newMachineTable(single []Keyword, groups []extGroup) *machineTable {
	return buildMachineTable(single, groups, false)
}

// buildMachineTable builds a table; with mainFirst the ROM searches the main
// table first and the prefix tables after it (the X16's BASIC).
func buildMachineTable(single []Keyword, groups []extGroup, mainFirst bool) *machineTable {
	m := &machineTable{ext: map[uint16]string{}, groups: groups}
	addSingle := func() {
		for _, k := range single {
			m.words = append(m.words, machineWord{k.Text, uint16(k.Token)})
			m.single[k.Token-0x80] = k.Text
		}
	}
	if mainFirst {
		addSingle()
	}
	for _, g := range groups {
		for i, w := range g.words {
			if w == "" {
				continue
			}
			tok := uint16(g.prefix)<<8 | uint16(g.num(i))
			m.words = append(m.words, machineWord{w, tok})
			m.ext[tok] = w
		}
	}
	if !mainFirst {
		addSingle()
	}
	for i, w := range m.words {
		c := w.text[0]
		m.byByte[c] = append(m.byByte[c], int32(i))
	}
	return m
}

// isPrefix reports whether b is a token that a number follows.
func (m *machineTable) isPrefix(b byte) bool {
	for _, g := range m.groups {
		if g.prefix == b {
			return true
		}
	}
	return false
}

// prefixLen is the count of numbers (from 0) that the table behind the
// prefix b covers: a number below it with no word is an unused slot. A
// table with its own numbers has no such slots (0).
func (m *machineTable) prefixLen(b byte) int {
	for _, g := range m.groups {
		if g.prefix == b && g.nums == nil {
			return len(g.words) + 2
		}
	}
	return 0
}

// text returns the word of a token.
func (m *machineTable) text(tok uint16) (string, bool) {
	if tok >= 0x80 && tok < 0x100 {
		s := m.single[tok-0x80]
		return s, s != ""
	}
	s, ok := m.ext[tok]
	return s, ok
}

// match finds the word at the start of s, the first in search order. With
// fold the case of s is ignored (the editor); without it the letters of s
// must be lower case (the tokenizer).
func (m *machineTable) match(s []byte, fold bool) (machineWord, bool) {
	if len(s) == 0 {
		return machineWord{}, false
	}
	c := s[0]
	if fold {
		c = lower(c)
	}
	for _, i := range m.byByte[c] {
		w := m.words[i]
		if len(s) < len(w.text) {
			continue
		}
		ok := true
		for x := 1; x < len(w.text); x++ {
			b := s[x]
			if fold {
				b = lower(b)
			}
			if b != w.text[x] {
				ok = false
				break
			}
		}
		if ok {
			return w, true
		}
	}
	return machineWord{}, false
}

// abbrev finds the word an abbreviation of n bytes stands for: the first in
// search order that starts with them (the case of s is ignored).
func (m *machineTable) abbrev(s []byte, n int) (machineWord, bool) {
	if n == 0 || n > len(s) {
		return machineWord{}, false
	}
	for _, i := range m.byByte[lower(s[0])] {
		w := m.words[i]
		if len(w.text) < n {
			continue
		}
		ok := true
		for x := 1; x < n; x++ {
			if lower(s[x]) != w.text[x] {
				ok = false
				break
			}
		}
		if ok {
			return w, true
		}
	}
	return machineWord{}, false
}

// singleWords is the main table of a machine: the words of BASIC V2 and the
// machine's words, one byte each.
func singleWords(tail []string) []Keyword {
	out := append([]Keyword(nil), Keywords...)
	for i, w := range tail {
		if w != "" {
			out = append(out, Keyword{w, byte(0xcc + i)})
		}
	}
	return out
}

var (
	table35 = newMachineTable(singleWords(tail35), nil)
	table7  = newMachineTable(singleWords(tail7), []extGroup{{prefix: 0xce, words: ext7CE}, {prefix: 0xfe, words: ext7FE}})
)

// DetectDialect guesses the dialect of a BASIC .prg from its load address,
// through the machine profiles (machine.ForBasicStart): $1001 is BASIC 3.5,
// $1C01 and $4001 (a program saved after GRAPHIC took the bitmap area) are
// BASIC 7.0. Any other address, $0801 included, gives nil: BASIC V2, for
// which the caller's own choice (Simons' BASIC, TSB) stands. A short file
// gives nil.
func DetectDialect(prg []byte) *Dialect {
	if len(prg) < 2 {
		return nil
	}
	if p, ok := machine.ForBasicStart(uint16(prg[0]) | uint16(prg[1])<<8); ok {
		if d, ok := DialectByID(p.BasicDialect); ok && d.IsMachine() {
			return d
		}
	}
	return nil
}

// DialectFor returns the BASIC of a machine profile: BASIC V2 for the C64,
// BASIC 3.5 for the Plus/4 and BASIC 7.0 for the C128.
func DialectFor(p machine.Profile) *Dialect {
	if d, ok := DialectByID(p.BasicDialect); ok {
		return d
	}
	return V2
}

// DetokenizeAuto lists a BASIC .prg in the dialect its load address says
// (DetectDialect), or in def (nil is BASIC V2) when the address says none.
// It also returns the dialect it used.
func DetokenizeAuto(prg []byte, def *Dialect) ([]byte, *Dialect, error) {
	d := DetectDialect(prg)
	if d == nil {
		d = def.orV2()
	}
	out, err := DetokenizeDialect(prg, d)
	return out, d, err
}

// DetokenizeListing is DetokenizeAuto for tools that map a text line to a
// program line: a $0D byte inside a program line is spelled {return} in
// quotes and {$0d} outside, so it never splits the line.
func DetokenizeListing(prg []byte, def *Dialect) ([]byte, *Dialect, error) {
	d := DetectDialect(prg)
	if d == nil {
		d = def.orV2()
	}
	out, err := detokenize(prg, d, true)
	return out, d, err
}
