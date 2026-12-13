package ide

import (
	"errors"
	"path/filepath"
	"strings"

	"pagezero/internal/m6502"
	"pagezero/internal/symidx"
)

// Local and scoped assembly labels.
//
// A local label (`.loop` in ACME, `@loop` in ca65, `_loop` in 64tass) belongs
// to the routine above it: the lines from the last global label at the start
// of a line up to the next one. A label defined inside `{ }`, `.proc`,
// `.scope`, `.block` or a macro belongs to that block. Both are renamed
// within their range of lines only, in the file that defines them.

// PlanRenameAt is PlanRename for the name at a line of the file from (0-based
// line): it also renames the local and the scoped labels of assembly files,
// which PlanRename refuses. A name that is neither is planned as before.
func PlanRenameAt(x *SymbolIndex, srcs []RefSource, from, lang, old, new string, line int) (*RenamePlan, error) {
	if lang == symidx.LangAsm && checkOldName(lang, old) == ErrRenameLocal {
		return planLocalRename(x, srcs, from, old, new, line)
	}
	p, err := PlanRename(x, srcs, from, lang, old, new)
	if lang == symidx.LangAsm && errors.Is(err, ErrRenameScope) {
		return planScopedRename(x, srcs, from, old, new)
	}
	return p, err
}

// localLabel gives the first character of a local label name and whether name
// is one (a dotted name such as `proc.label` is a qualified use, not a local).
func localLabel(name string) (prefix byte, ok bool) {
	if len(name) < 2 || name[0] != '.' && name[0] != '@' && name[0] != '_' {
		return 0, false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return 0, false
		}
	}
	return name[0], true
}

// checkLocalNewName gives the full name of a local label renamed to new: the
// prefix of old is added when new has none.
func checkLocalNewName(prefix byte, new string) (string, error) {
	if new == "" || len(new) > 120 {
		return "", ErrRenameBadName
	}
	rest := new
	if new[0] == prefix {
		rest = new[1:]
	}
	if rest == "" {
		return "", ErrRenameBadName
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return "", ErrRenameBadName
		}
	}
	if m6502.IsMnemonic(strings.ToLower(rest)) && prefix != '.' {
		return "", ErrRenameBadName
	}
	return string(prefix) + rest, nil
}

// sourceOf finds the text of the file rel among srcs (the unsaved text when
// there is one).
func sourceOf(x *SymbolIndex, srcs []RefSource, rel string) ([]byte, string, bool) {
	for _, src := range srcs {
		if foldKey(src.Rel) != foldKey(rel) || !safeRel(src.Rel) {
			continue
		}
		if src.Data != nil {
			return src.Data, src.Rel, true
		}
		if x != nil {
			if b, ok := readLimited(filepath.Join(x.Root(), filepath.FromSlash(src.Rel))); ok {
				return b, src.Rel, true
			}
		}
	}
	return nil, "", false
}

// planInRange lists the uses of old in the lines [lo,hi) of data, and checks
// that exactly one of them defines it (at the start of its line, or on defLine
// when that is not negative).
func planInRange(rel string, data []byte, old, new string, lo, hi, defLine int) (*RenamePlan, error) {
	var all []WordRef
	wordRefsIn(rel, data, old, symidx.LangAsm, false, &all)
	p := &RenamePlan{Old: old, New: new, Lang: symidx.LangAsm}
	defs := 0
	for _, r := range all {
		if r.Line < lo || r.Line >= hi {
			continue
		}
		p.Refs = append(p.Refs, r)
		if r.Col == 0 || r.Line == defLine {
			defs++
		}
	}
	switch {
	case len(p.Refs) == 0 || defs == 0:
		return nil, ErrRenameUnknown
	case defs > 1:
		return nil, ErrRenameAmbiguous
	}
	if new != "" {
		var used []WordRef
		wordRefsIn(rel, data, new, symidx.LangAsm, false, &used)
		for _, r := range used {
			if r.Line >= lo && r.Line < hi {
				return nil, ErrRenameExists
			}
		}
	}
	p.Files = []string{rel}
	return p, nil
}

func planLocalRename(x *SymbolIndex, srcs []RefSource, from, old, new string, line int) (*RenamePlan, error) {
	prefix, ok := localLabel(old)
	if !ok {
		return nil, ErrRenameLocal
	}
	if new != "" {
		full, err := checkLocalNewName(prefix, new)
		if err != nil {
			return nil, err
		}
		if full == old {
			return nil, ErrRenameSame
		}
		new = full
	}
	data, rel, ok := sourceOf(x, srcs, from)
	if !ok || len(data) > symidx.MaxFileBytes {
		return nil, ErrRenameUnknown
	}
	lo, hi := asmLocalRange(data, line)
	return planInRange(rel, data, old, new, lo, hi, -1)
}

func planScopedRename(x *SymbolIndex, srcs []RefSource, from, old, new string) (*RenamePlan, error) {
	if new != "" {
		if err := CheckNewName(symidx.LangAsm, new); err != nil {
			return nil, err
		}
		if old == new {
			return nil, ErrRenameSame
		}
	}
	defs := x.Definitions(from, symidx.LangAsm, old)
	if len(defs) != 1 {
		return nil, ErrRenameScope
	}
	d := defs[0]
	data, rel, ok := sourceOf(x, srcs, d.File)
	if !ok || len(data) > symidx.MaxFileBytes {
		return nil, ErrRenameScope
	}
	lo, hi, ok := asmScopeRange(data, d.Line)
	if !ok {
		return nil, ErrRenameScope
	}
	// A use as `scope.name` from anywhere would be left behind.
	for _, src := range srcs {
		b := src.Data
		if b == nil {
			if !safeRel(src.Rel) || symidx.LangOf(src.Rel) != symidx.LangAsm {
				continue
			}
			if b, ok = readLimited(filepath.Join(x.Root(), filepath.FromSlash(src.Rel))); !ok {
				continue
			}
		}
		if scanDotted(b, old, true) {
			return nil, ErrRenameQualified
		}
	}
	return planInRange(rel, data, old, new, lo, hi+1, d.Line)
}

// asmRows calls fn for each line of data (without "\r"), with whether the line
// starts inside a block comment.
func asmRows(data []byte, fn func(n int, row []byte, inBlock bool) bool) {
	n := 0
	inBlock := false
	for start := 0; start <= len(data); n++ {
		end := start
		for end < len(data) && data[end] != '\n' {
			end++
		}
		row := data[start:end]
		if k := len(row); k > 0 && row[k-1] == '\r' {
			row = row[:k-1]
		}
		was := inBlock
		if !fn(n, row, was) {
			return
		}
		asmRowDepth(row, &inBlock)
		start = end + 1
	}
}

// asmGlobalLabelRow says the row defines a global label at its start: the
// scope boundary of local labels.
func asmGlobalLabelRow(row []byte) bool {
	if len(row) == 0 {
		return false
	}
	c := row[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
		return false
	}
	i := 1
	for i < len(row) && (row[i] == '_' || row[i] >= '0' && row[i] <= '9' || row[i] >= 'a' && row[i] <= 'z' || row[i] >= 'A' && row[i] <= 'Z') {
		i++
	}
	colon := i < len(row) && row[i] == ':'
	if colon {
		i++
	}
	if !colon && m6502.IsMnemonic(strings.ToLower(string(row[:i]))) {
		return false
	}
	for i < len(row) && (row[i] == ' ' || row[i] == '\t') {
		i++
	}
	return !(i < len(row) && row[i] == '=') // a constant starts no scope
}

// asmLocalRange returns the lines [lo,hi) of the routine that holds line: from
// the last global label at or above it to the next one.
func asmLocalRange(data []byte, line int) (lo, hi int) {
	lo, hi = 0, -1
	asmRows(data, func(n int, row []byte, inBlock bool) bool {
		if inBlock || !asmGlobalLabelRow(row) {
			return true
		}
		if n <= line {
			lo = n
			return true
		}
		hi = n
		return false
	})
	if hi < 0 {
		hi = 1 << 30
	}
	return lo, hi
}

// asmScopeRange returns the first and last line of the innermost block
// (braces, .proc, .scope, .block, macro) that holds a label defined at line.
// ok is false when the label is in no block.
func asmScopeRange(data []byte, line int) (lo, hi int, ok bool) {
	var stack []int
	size := -1
	hi = 1 << 30
	asmRows(data, func(n int, row []byte, inBlock bool) bool {
		d := asmRowDepth(row, &inBlock)
		if n == line {
			if size = len(stack); size == 0 {
				return false
			}
			lo = stack[size-1]
		}
		for ; d > 0; d-- {
			stack = append(stack, n)
		}
		for ; d < 0 && len(stack) > 0; d++ {
			stack = stack[:len(stack)-1]
		}
		if size > 0 && n >= line && len(stack) < size {
			hi = n
			return false
		}
		return true
	})
	return lo, hi, size > 0
}
