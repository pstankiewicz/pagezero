// Package scratchpad turns what a user types into the scratchpad (a 6502
// REPL) into code for the built-in core: it assembles the lines with the
// built-in assembler (zpasm, 64tass syntax) and says where the errors are.
// The machine that runs it is asmtest.Session.
package scratchpad

import (
	"strings"

	"pagezero/internal/asmtest"
	"pagezero/internal/zpasm"
)

const (
	// Origin is where an entry is assembled when it has no `*=` of its own.
	Origin = 0xC000
	// CycleLimit stops a run that does not end (an endless loop).
	CycleLimit = 1_000_000
	// MaxChanges bounds the changed bytes a run lists.
	MaxChanges = 64
	// MaxSource bounds one entry, in bytes.
	MaxSource = 16 << 10
	// MaxSymbols bounds the project symbols the entries can use.
	MaxSymbols = 4000
)

// The Kind of a Diag.
const (
	KindAsm     = "asm"     // an error of the assembler: Message is its text
	KindTooLong = "toolong" // the entry is longer than MaxSource
)

// Diag is a problem of an entry. Line and Col are 1-based in the entry as
// typed (0 when the problem has no place).
type Diag struct {
	Kind    string
	Line    int
	Col     int
	Message string
}

// Assemble assembles one entry. symbols are extra constants (the project's
// labels) the entry can use. On success the entry is ready for
// asmtest.Session.Run; otherwise the errors are returned, in source order.
func Assemble(src string, symbols map[string]int64) (asmtest.Entry, []Diag) {
	if len(src) > MaxSource {
		return asmtest.Entry{}, []Diag{{Kind: KindTooLong}}
	}
	// The origin goes on a line of its own in front, so that a user's own
	// `*=` still wins; the lines are counted back below.
	text := "* = $c000\n" + Normalize(src) + "\n"
	r := zpasm.Assemble(zpasm.Options{
		Dialect: zpasm.Tass64,
		Entry:   "scratch.asm",
		Files:   zpasm.MapSource{"scratch.asm": text},
		Defines: symbols,
	})
	if !r.OK() {
		var out []Diag
		for _, d := range r.Diagnostics {
			if d.Severity != zpasm.SevError {
				continue
			}
			line := d.Line - 1
			if line < 1 {
				line = 0
			}
			out = append(out, Diag{Kind: KindAsm, Line: line, Col: d.Col, Message: d.Message})
		}
		return asmtest.Entry{}, out
	}
	e := asmtest.Entry{Load: uint16(r.Start), Data: r.Image()}
	e.Start = uint16(r.End) // data only: nothing to run
	first := true
	for _, it := range r.Items {
		if it.Kind != zpasm.ItemInstr {
			continue
		}
		if first {
			e.Start, first = uint16(it.PAddr), false
		}
		e.Code = append(e.Code, [2]int{it.PAddr, it.PAddr + len(it.Bytes)})
	}
	return e, nil
}

// Normalize rewrites the numbers written 0x1F as $01F (the same length, so
// that columns of errors stay right), outside strings and comments. Every
// other number is left to the assembler, which knows $, % and decimal.
func Normalize(src string) string {
	if !strings.Contains(src, "0x") && !strings.Contains(src, "0X") {
		return src
	}
	b := []byte(src)
	var quote byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case quote != 0:
			if c == quote || c == '\n' {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ';':
			for i < len(b) && b[i] != '\n' {
				i++
			}
		case c == '0' && i+2 < len(b) && (b[i+1] == 'x' || b[i+1] == 'X') && isHex(b[i+2]) && (i == 0 || !isWord(b[i-1])):
			b[i], b[i+1] = '$', '0'
			i++
		}
	}
	return string(b)
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isWord(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$' || c == '%'
}

// Symbols picks the symbols of a build that an entry can use as constants:
// plain names (letters, digits, underscore), at most MaxSymbols. A name
// defined at two addresses is left out.
func Symbols(names []string, addrs []uint16) map[string]int64 {
	out := make(map[string]int64, min(len(names), MaxSymbols))
	dup := map[string]bool{}
	for i, n := range names {
		if !plainName(n) || dup[n] {
			continue
		}
		if v, ok := out[n]; ok && v != int64(addrs[i]) {
			delete(out, n)
			dup[n] = true
			continue
		}
		if len(out) >= MaxSymbols {
			break
		}
		out[n] = int64(addrs[i])
	}
	return out
}

func plainName(s string) bool {
	if s == "" || len(s) > 64 || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}
