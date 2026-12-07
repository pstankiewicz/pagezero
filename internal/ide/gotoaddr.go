package ide

import (
	"errors"
	"strings"

	"pagezero/internal/addrref"
	"pagezero/internal/debuginfo"
)

// maxGotoText is the longest text of the go to address prompt that is read.
const maxGotoText = 200

// oneLine is a one-line document for the address resolver.
type oneLine string

func (o oneLine) Len() int                      { return len(o) }
func (o oneLine) Lines() int                    { return 1 }
func (o oneLine) LineOf(off int) (int, int)     { return 0, off }
func (o oneLine) LineStart(int) int             { return 0 }
func (o oneLine) Line(_ int, dst []byte) []byte { return append(dst, o...) }
func (o oneLine) Version() uint64               { return 1 }

// ErrNoAddress is returned by ParseGotoAddr for text that is no address.
var ErrNoAddress = errors.New("not an address")

// ParseGotoAddr reads the address typed in the go to address prompt: a number
// in any notation the memory documentation understands ($c000, 0xC000,
// 49152, %1100000000000000, &HC000), an address expression ($c000+3), or the
// name of a symbol of env. The text is read as an assembler operand first and
// as a BASIC argument next, so both notations of a hex or binary number work.
func ParseGotoAddr(text string, env addrref.Env) (uint16, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxGotoText || strings.ContainsAny(text, "\r\n") {
		return 0, ErrNoAddress
	}
	try := func(lang, prefix string) (uint16, bool) {
		src := oneLine(prefix + text)
		doc := addrref.Scan(lang, nil, src)
		for _, r := range doc.Resolve(src, len(prefix), env, nil) {
			if r.Known && r.Addr >= 0 && r.Addr <= 0xFFFF {
				return uint16(r.Addr), true
			}
		}
		return 0, false
	}
	if a, ok := try(addrref.LangAsm, "lda "); ok {
		return a, nil
	}
	if a, ok := try(addrref.LangBasic, "sys "); ok {
		return a, nil
	}
	return 0, ErrNoAddress
}

// AddrLine says where an address came from in the source.
type AddrLine struct {
	File string // project-relative, slash separated
	Line int    // 1-based
	Col  int    // 1-based, 0 when not known
}

// FindAddrLine returns the source line that produced the byte at addr.
func FindAddrLine(in *debuginfo.Info, addr uint16) (AddrLine, bool) {
	if in == nil {
		return AddrLine{}, false
	}
	loc, ok := in.LineAt(addr)
	if !ok || loc.File == "" || loc.Line < 1 {
		return AddrLine{}, false
	}
	return AddrLine{File: loc.File, Line: loc.Line, Col: loc.Col}, true
}

// LineSource is the text FindBasicLine reads. *buffer.Buffer is one.
type LineSource interface {
	Lines() int
	Line(line int, dst []byte) []byte
}

// BasicLineNumber reads the BASIC line number at the start of a source line
// (spaces before it are allowed); ok is false when the line has none.
func BasicLineNumber(line []byte) (n int, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	j := i
	for j < len(line) && line[j] >= '0' && line[j] <= '9' {
		if j-i >= 6 {
			return 0, false
		}
		n = n*10 + int(line[j]-'0')
		j++
	}
	return n, j > i
}

// FindBasicLine returns the 0-based source line of BASIC line number num: the
// first source line that starts with it. It reads each line once.
func FindBasicLine(t LineSource, num int) (int, bool) {
	var buf []byte
	for i := 0; i < t.Lines(); i++ {
		buf = t.Line(i, buf[:0])
		if len(buf) > 4096 {
			buf = buf[:4096]
		}
		if n, ok := BasicLineNumber(buf); ok && n == num {
			return i, true
		}
	}
	return 0, false
}
