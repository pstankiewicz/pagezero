package toolchain

import (
	"strconv"
	"strings"

	"pagezero/internal/m6502"
)

// MaxMoSpeedEntries is the most ".dbg" lines read.
const MaxMoSpeedEntries = 400000

// maxMoSpeedTail is the most lines kept after the last BASIC line label when
// no end of the program is found.
const maxMoSpeedTail = 4000

// MoSpeedEntry is one assembled line of MOSpeed's ".dbg" file.
type MoSpeedEntry struct {
	Addr int
	Text string
}

// ParseMoSpeedDbg reads the ".dbg" file MOSpeed writes with -generatesrc:
// one line per assembled line, "<line number>\t.$<hex address>\t<text>". A
// line that does not fit, or has an address over $FFFF, is skipped. LF and
// CRLF both end lines; at most MaxMoSpeedEntries are kept.
func ParseMoSpeedDbg(data []byte) []MoSpeedEntry {
	var out []MoSpeedEntry
	s := string(data)
	for len(s) > 0 && len(out) < MaxMoSpeedEntries {
		line := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			line, s = s[:i], s[i+1:]
		} else {
			s = ""
		}
		line = strings.TrimRight(line, "\r")
		if len(line) > 1024 {
			continue
		}
		_, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		addr, text, ok := strings.Cut(rest, "\t")
		if !ok {
			continue
		}
		addr = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(addr), "."), "$")
		if addr == "" || len(addr) > 4 {
			continue
		}
		n, err := strconv.ParseUint(addr, 16, 16)
		if err != nil {
			continue
		}
		if text = strings.TrimSpace(text); text != "" {
			out = append(out, MoSpeedEntry{Addr: int(n), Text: text})
		}
	}
	return out
}

// MoSpeedLineLabel reads "LINE_<n>:" at the start of an assembled line and
// returns the number and the rest of the line (an instruction on the same
// line).
func MoSpeedLineLabel(text string) (n int, rest string, ok bool) {
	t, ok := strings.CutPrefix(text, "LINE_")
	if !ok {
		return 0, "", false
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' && i < 9 {
		n = n*10 + int(t[i]-'0')
		i++
	}
	if i == 0 || i >= len(t) || t[i] != ':' {
		return 0, "", false
	}
	return n, strings.TrimSpace(t[i+1:]), true
}

// MoSpeedBlock is the code of one BASIC line: the addresses [Start, End).
type MoSpeedBlock struct {
	Line       int // BASIC line number
	Start, End int
}

// MoSpeedBlocks lists the code block of every BASIC line (the artificial
// line 0 is left out) from the entries of a ".dbg" file. A block runs to the
// address of the next "LINE_<n>:" label; the last one to the end of the
// program part, which is assumed to end after the first RTS (or a JSR END /
// JMP END that no RTS follows) after the last label, before the first label
// that is not a FORLOOP one, or after maxMoSpeedTail lines. Blocks of no
// size, and ones whose end is not above their start, are dropped.
func MoSpeedBlocks(es []MoSpeedEntry) []MoSpeedBlock {
	var out []MoSpeedBlock
	last := -1
	for i, e := range es {
		if _, _, ok := MoSpeedLineLabel(e.Text); ok {
			last = i
		}
	}
	if last < 0 {
		return nil
	}
	cur := -1 // index in out of the open block, -1 for line 0
	closeAt := func(addr int) {
		if cur >= 0 && addr > out[cur].Start {
			out[cur].End = addr
		}
		cur = -1
	}
	for i := 0; i < len(es); i++ {
		e := es[i]
		if n, _, ok := MoSpeedLineLabel(e.Text); ok {
			closeAt(e.Addr)
			if n > 0 {
				out = append(out, MoSpeedBlock{Line: n, Start: e.Addr})
				cur = len(out) - 1
			}
			continue
		}
		if i <= last {
			continue
		}
		// After the last label: find the end of the program.
		if i-last > maxMoSpeedTail || MoSpeedRuntimeStart(e.Text) {
			closeAt(e.Addr)
			break
		}
		up := strings.ToUpper(e.Text)
		end := up == "RTS"
		if (up == "JSR END" || up == "JMP END") && !(i+1 < len(es) && strings.ToUpper(es[i+1].Text) == "RTS") {
			end = true
		}
		if end {
			next := e.Addr + 1 // an RTS is one byte; others are sized by the next entry
			if up != "RTS" {
				next = e.Addr + 3
			}
			if i+1 < len(es) && es[i+1].Addr > e.Addr {
				next = es[i+1].Addr
			}
			closeAt(next)
			break
		}
	}
	if cur >= 0 { // the entries ended inside the last block
		closeAt(es[len(es)-1].Addr + 1)
	}
	var kept []MoSpeedBlock
	for _, b := range out {
		if b.End > b.Start {
			kept = append(kept, b)
		}
	}
	return kept
}

// MoSpeedRuntimeStart reports whether an assembled line after the last BASIC
// line is where the runtime library begins. The generated program has only
// instructions, directives and labels with a colon ("FORLOOP0:", "RBEQ_0:");
// the runtime has its labels without one, in front of an instruction
// ("END   LDX SP_SAVE"; seen in MOSpeed 1.0.7.3), which is what this tests.
func MoSpeedRuntimeStart(text string) bool {
	w := text
	if i := strings.IndexAny(text, " \t"); i >= 0 {
		w = text[:i]
	}
	if w == "" || strings.HasSuffix(w, ":") || strings.HasPrefix(w, ".") || strings.HasPrefix(w, "*") {
		return false
	}
	return !m6502.IsMnemonic(strings.ToLower(w))
}
