package watch

import (
	"fmt"
	"strconv"
	"strings"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/c64/petscii"
)

// Kind of a display format.
type formatKind uint8

const (
	fmtDefault formatKind = iota
	fmtHex
	fmtDec
	fmtSDec
	fmtBin
	fmtBCD
	fmtFlags
	fmtAddr
	fmtPetscii
	fmtScreen
	fmtByte
	fmtWord
	fmtLong
	fmtBytes
	fmtWords
	fmtPet
	fmtScr
	fmtFloat
)

// Format is how a watch shows its value.
type Format struct {
	kind formatKind
	n    int // bytes or words shown by the memory formats
}

type formatInfo struct {
	kind  formatKind
	count int // default count of a memory format; 0 for a value format
}

var formats = map[string]formatInfo{
	"hex": {fmtHex, 0}, "dec": {fmtDec, 0}, "sdec": {fmtSDec, 0}, "bin": {fmtBin, 0},
	"bcd": {fmtBCD, 0}, "flags": {fmtFlags, 0}, "addr": {fmtAddr, 0},
	"petscii": {fmtPetscii, 0}, "screen": {fmtScreen, 0},
	"byte": {fmtByte, 0}, "word": {fmtWord, 0}, "long": {fmtLong, 0},
	"bytes": {fmtBytes, 8}, "words": {fmtWords, 4}, "pet": {fmtPet, 16}, "scr": {fmtScr, 16},
	"float": {fmtFloat, 1},
}

// Formats lists the format names, for help texts.
func Formats() []string {
	return []string{"hex", "dec", "sdec", "bin", "bcd", "flags", "addr", "petscii", "screen",
		"byte", "word", "long", "bytes[N]", "words[N]", "pet[N]", "scr[N]", "float"}
}

// parseFormat reads "hex", "bytes16", "scr 40" and the like.
func parseFormat(s string) (Format, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	i := 0
	for i < len(s) && s[i] >= 'a' && s[i] <= 'z' {
		i++
	}
	name, num := s[:i], strings.TrimSpace(s[i:])
	info, ok := formats[name]
	if !ok {
		return Format{}, errf(ErrFormat, s)
	}
	f := Format{kind: info.kind, n: info.count}
	if num != "" {
		n, err := strconv.Atoi(num)
		if err != nil || info.count == 0 || n < 1 || n > MaxShown {
			return Format{}, errf(ErrFormat, s)
		}
		if info.kind == fmtWords && n > MaxShown/2 || info.kind == fmtFloat && n > 16 {
			return Format{}, errf(ErrFormat, s)
		}
		f.n = n
	}
	return f, nil
}

// Result is an evaluated watch.
type Result struct {
	Text  string // the value as shown
	Value Value  // the number it came from
}

// Eval evaluates the watch against env. The error is an *Error.
func (e *Expr) Eval(env Env) (Result, error) {
	c := &evalCtx{env: env}
	v, err := e.root.eval(c)
	if err != nil {
		return Result{}, err
	}
	text, err := e.spec.render(c, v)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: text, Value: v}, nil
}

// width is the number of bytes the value is shown with.
func width(v Value) int {
	if v.Width > 0 {
		return v.Width
	}
	n := v.N
	if n < 0 {
		n = -n - 1
	}
	switch {
	case n > 0xFFFF:
		return 4
	case n > 0xFF:
		return 2
	}
	return 1
}

func mask(n int64, w int) uint64 { return uint64(n) & (1<<(uint(w)*8) - 1) }

func hexText(n int64, w int) string { return fmt.Sprintf("$%0*X", w*2, mask(n, w)) }

func (f Format) render(c *evalCtx, v Value) (string, error) {
	w := width(v)
	switch f.kind {
	case fmtDefault:
		if v.Addr {
			return addrText(c, v), nil
		}
		if v.Signed || v.N < 0 {
			return fmt.Sprintf("%s (%d)", hexText(v.N, w), signedOf(v.N, w, v.Signed)), nil
		}
		return fmt.Sprintf("%s (%d)", hexText(v.N, w), v.N), nil
	case fmtHex:
		return hexText(v.N, w), nil
	case fmtDec:
		if v.N < 0 {
			return strconv.FormatInt(v.N, 10), nil
		}
		return strconv.FormatUint(mask(v.N, w), 10), nil
	case fmtSDec:
		return strconv.FormatInt(signedOf(v.N, w, true), 10), nil
	case fmtByte:
		return hexText(v.N, 1) + fmt.Sprintf(" (%d)", mask(v.N, 1)), nil
	case fmtWord:
		return hexText(v.N, 2) + fmt.Sprintf(" (%d)", mask(v.N, 2)), nil
	case fmtLong:
		return hexText(v.N, 4) + fmt.Sprintf(" (%d)", mask(v.N, 4)), nil
	case fmtBin:
		return fmt.Sprintf("%%%0*b", w*8, mask(v.N, w)), nil
	case fmtBCD:
		return bcdText(mask(v.N, w), w), nil
	case fmtFlags:
		return flagsText(uint8(v.N)), nil
	case fmtAddr:
		return addrText(c, Value{N: v.N & 0xFFFF, Width: 2, Addr: true}), nil
	case fmtPetscii:
		return fmt.Sprintf("%s '%c'", hexText(v.N, 1), plainRune(petscii.Rune(byte(v.N), false))), nil
	case fmtScreen:
		r, _ := petscii.ScreenCode(byte(v.N), false)
		return fmt.Sprintf("%s '%c'", hexText(v.N, 1), plainRune(r)), nil
	}
	// The formats that read memory at the value.
	switch f.kind {
	case fmtBytes, fmtWords, fmtPet, fmtScr:
		n := f.n
		if f.kind == fmtWords {
			n *= 2
		}
		if v.N >= 0 && v.N < 0x10000 {
			n = min(n, 0x10000-int(v.N)) // stop at the end of memory
		}
		b, err := c.read(v.N, n)
		if err != nil {
			return "", err
		}
		return memText(f.kind, uint16(v.N), b), nil
	case fmtFloat:
		b, err := c.read(v.N, 5)
		if err != nil {
			return "", err
		}
		return basicvars.FormatFloat(basicvars.MFLPT(b)), nil
	}
	return "", errf(ErrFormat, "")
}

func signedOf(n int64, w int, signed bool) int64 {
	if n < 0 {
		return n
	}
	if !signed {
		return n
	}
	return signExtend(int64(mask(n, w)), w)
}

func plainRune(r rune) rune {
	if r >= 0x20 && r < 0x7f {
		return r
	}
	return '.'
}

func addrText(c *evalCtx, v Value) string {
	s := hexText(v.N, 2)
	if v.N >= 0 && v.N <= 0xFFFF {
		if name := c.env.NameOf(uint16(v.N)); name != "" {
			s += " " + name
		}
	}
	return s
}

func bcdText(n uint64, w int) string {
	var sb strings.Builder
	sb.WriteByte('$')
	for i := w*2 - 1; i >= 0; i-- {
		d := n >> (uint(i) * 4) & 15
		if d > 9 {
			sb.WriteByte('?')
		} else {
			sb.WriteByte(byte('0' + d))
		}
	}
	return sb.String()
}

func flagsText(p uint8) string {
	const names = "NV-BDIZC"
	out := make([]byte, 8)
	for i := 0; i < 8; i++ {
		bit := uint8(0x80) >> uint(i)
		switch {
		case names[i] == '-':
			out[i] = '-'
		case p&bit != 0:
			out[i] = names[i]
		default:
			out[i] = names[i] + 'a' - 'A'
		}
	}
	return string(out)
}

func memText(kind formatKind, addr uint16, b []byte) string {
	var sb strings.Builder
	switch kind {
	case fmtBytes:
		for i, x := range b {
			if i > 0 {
				sb.WriteByte(' ')
			}
			fmt.Fprintf(&sb, "%02X", x)
		}
	case fmtWords:
		for i := 0; i+1 < len(b); i += 2 {
			if i > 0 {
				sb.WriteByte(' ')
			}
			fmt.Fprintf(&sb, "$%04X", uint16(b[i])|uint16(b[i+1])<<8)
		}
	case fmtPet:
		sb.WriteByte('"')
		for _, x := range b {
			sb.WriteRune(plainRune(petscii.Rune(x, false)))
		}
		sb.WriteByte('"')
	case fmtScr:
		sb.WriteByte('"')
		for _, x := range b {
			r, _ := petscii.ScreenCode(x, false)
			sb.WriteRune(plainRune(r))
		}
		sb.WriteByte('"')
	}
	return sb.String()
}
