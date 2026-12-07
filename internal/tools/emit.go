package tools

import (
	"strconv"
	"strings"

	"pagezero/internal/gfx/source"
)

// Limits of the data the tools write.
const (
	// MaxValues is the most values one table or colour list has.
	MaxValues = 8192
	// MaxName is the longest label or array name.
	MaxName = 48
)

// EmitOpts says how Emit writes values as source data.
type EmitOpts struct {
	// Dialect is the syntax of the file the data goes into: an assembler
	// (acme, 64tass, kickass, ca65, dasm), C or BASIC. An empty or unknown
	// dialect is written as ACME.
	Dialect source.Dialect
	// Name is the label or array name; it is made a valid identifier.
	Name string
	// Word writes 16-bit values (little endian in the BASIC output, which
	// has bytes only).
	Word bool
	// Signed tells that the values may be negative. Assemblers get the
	// two's complement of them; C gets a signed type.
	Signed bool
	// Decimal writes decimal numbers instead of hexadecimal ones (BASIC is
	// always decimal).
	Decimal bool
	// PerLine is the values on a line (default 8 for bytes, 8 for words).
	PerLine int
	// FirstLine is the number of the first BASIC line (default 1000); the
	// step is 10.
	FirstLine int
}

// Name returns an identifier made from s: letters, digits and underscores,
// not starting with a digit, at most MaxName long; "table" when nothing is
// left.
func Name(s string) string {
	var b []byte
	for i := 0; i < len(s) && len(b) < MaxName; i++ {
		c := s[i]
		switch {
		case isNameStart(c):
			b = append(b, c)
		case isDigit(c) && len(b) > 0:
			b = append(b, c)
		case (c == ' ' || c == '-' || c == '.') && len(b) > 0:
			b = append(b, '_')
		}
	}
	if len(b) == 0 {
		return "table"
	}
	return string(b)
}

// Emit writes vals as data in the syntax of o.Dialect, ending with a new
// line. It writes at most MaxValues values.
func Emit(vals []int, o EmitOpts) string {
	if len(vals) > MaxValues {
		vals = vals[:MaxValues]
	}
	name := Name(o.Name)
	per := o.PerLine
	if per <= 0 {
		per = 8
	}
	switch o.Dialect {
	case source.C:
		return emitC(vals, name, per, o)
	case source.BASIC:
		return emitBasic(vals, o)
	}
	return emitAsm(vals, name, per, o)
}

// wrap makes v fit its width: negative values become two's complement.
func wrap(v int, word bool) int {
	if word {
		return v & 0xFFFF
	}
	return v & 0xFF
}

func hexDigits(v, n int, prefix string) string {
	const digits = "0123456789ABCDEF"
	b := make([]byte, 0, len(prefix)+n)
	b = append(b, prefix...)
	for i := n - 1; i >= 0; i-- {
		b = append(b, digits[v>>(4*uint(i))&15])
	}
	return string(b)
}

func asmDirective(d source.Dialect, word bool) string {
	if d == source.ACME || d == "" || !d.IsAsm() {
		if word {
			return "!word"
		}
		return "!byte"
	}
	if word {
		return ".word"
	}
	return ".byte"
}

func asmLabel(d source.Dialect, name string) string {
	switch d {
	case source.KickAss, source.CA65:
		return name + ":"
	}
	return name
}

func emitAsm(vals []int, name string, per int, o EmitOpts) string {
	var b strings.Builder
	b.WriteString(asmLabel(o.Dialect, name))
	b.WriteByte('\n')
	dir := asmDirective(o.Dialect, o.Word)
	for i := 0; i < len(vals); i += per {
		end := min(i+per, len(vals))
		b.WriteString("        ")
		b.WriteString(dir)
		b.WriteByte(' ')
		for k := i; k < end; k++ {
			if k > i {
				b.WriteString(", ")
			}
			v := wrap(vals[k], o.Word)
			switch {
			case o.Decimal:
				b.WriteString(strconv.Itoa(v))
			case o.Word:
				b.WriteString(hexDigits(v, 4, "$"))
			default:
				b.WriteString(hexDigits(v, 2, "$"))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func emitC(vals []int, name string, per int, o EmitOpts) string {
	typ := "unsigned char"
	switch {
	case o.Word && o.Signed:
		typ = "int"
	case o.Word:
		typ = "unsigned int"
	case o.Signed:
		typ = "signed char"
	}
	var b strings.Builder
	b.WriteString("const " + typ + " " + name + "[" + strconv.Itoa(len(vals)) + "] = {\n")
	for i := 0; i < len(vals); i += per {
		end := min(i+per, len(vals))
		b.WriteString("    ")
		for k := i; k < end; k++ {
			v := vals[k]
			switch {
			case o.Decimal || (o.Signed && v < 0):
				b.WriteString(strconv.Itoa(v))
			case o.Word:
				b.WriteString(hexDigits(wrap(v, true), 4, "0x"))
			default:
				b.WriteString(hexDigits(wrap(v, false), 2, "0x"))
			}
			if k < len(vals)-1 {
				b.WriteByte(',')
				if k < end-1 {
					b.WriteByte(' ')
				}
			}
		}
		b.WriteByte('\n')
	}
	b.WriteString("};\n")
	return b.String()
}

// maxBasicLine keeps a DATA line well inside the 80 characters of the editor
// and the 88 of the BASIC line buffer.
const maxBasicLine = 72

func emitBasic(vals []int, o EmitOpts) string {
	bytes := make([]int, 0, len(vals)*2)
	for _, v := range vals {
		v = wrap(v, o.Word)
		if o.Word {
			bytes = append(bytes, v&0xFF, v>>8)
		} else {
			bytes = append(bytes, v)
		}
	}
	line := o.FirstLine
	if line <= 0 {
		line = 1000
	}
	var b strings.Builder
	for i := 0; i < len(bytes); {
		head := strconv.Itoa(line) + " DATA "
		b.WriteString(head)
		n := len(head)
		first := true
		for i < len(bytes) {
			s := strconv.Itoa(bytes[i])
			if !first && n+1+len(s) > maxBasicLine {
				break
			}
			if !first {
				b.WriteByte(',')
				n++
			}
			b.WriteString(s)
			n += len(s)
			first = false
			i++
		}
		b.WriteByte('\n')
		line += 10
	}
	return b.String()
}

// EmitSplit writes a table of 16-bit values as two byte tables, the low and
// the high bytes, named name_lo and name_hi (the form a 6502 program indexes
// with one register).
func EmitSplit(vals []int, o EmitOpts) string {
	lo := make([]int, len(vals))
	hi := make([]int, len(vals))
	for i, v := range vals {
		v = wrap(v, true)
		lo[i], hi[i] = v&0xFF, v>>8
	}
	o.Word, o.Signed = false, false
	name := Name(o.Name)
	o.Name = name + "_lo"
	out := Emit(lo, o)
	o.Name = name + "_hi"
	if o.Dialect == source.BASIC {
		o.FirstLine = max(o.FirstLine, 1000) + 10*strings.Count(out, "\n")
	}
	return out + Emit(hi, o)
}

// DialectName is the short name of a dialect for the dialogs.
func DialectName(d source.Dialect) string {
	switch d {
	case source.ACME:
		return "ACME"
	case source.Tass64:
		return "64tass"
	case source.KickAss:
		return "KickAssembler"
	case source.CA65:
		return "ca65"
	case source.DASM:
		return "DASM"
	case source.C:
		return "C"
	case source.BASIC:
		return "BASIC"
	}
	return string(d)
}

// Dialects lists the dialects the tools can write, in the order the dialogs
// cycle through them.
func Dialects() []source.Dialect {
	return []source.Dialect{source.ACME, source.Tass64, source.KickAss, source.CA65, source.DASM, source.C, source.BASIC}
}
