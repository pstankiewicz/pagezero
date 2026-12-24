package basic

import (
	"errors"
	"strconv"
)

// Errors returned by Detokenize together with the text decoded so far.
var (
	ErrTooShort  = errors.New("basic: file too short for a BASIC program")
	ErrTruncated = errors.New("basic: program ends inside a line")
)

// maxListedLines bounds the work done for one program: a BASIC program with
// more lines than this cannot fit in 64 KiB anyway.
const maxListedLines = 1 << 14

// Detokenize lists a BASIC .prg as petcat text, exactly what `petcat -nh -2`
// prints: the header line ("; file ==0801==") is left out, each line starts
// with its number right-aligned in 5 columns, keywords are spelled in lower
// case and PETSCII bytes become {names} as petcat writes them. Spaces before
// the number are harmless to Tokenize, so the output can be tokenized again.
//
// The first two bytes (the load address) are skipped. Lines are found by
// walking the text, not by following the link pointers, so a damaged or
// cyclic chain cannot make it loop or read outside prg. When the data ends
// inside a line the lines decoded so far are returned together with
// ErrTruncated; Detokenize never panics.
func Detokenize(prg []byte) ([]byte, error) { return DetokenizeDialect(prg, nil) }

// DetokenizeDialect is Detokenize for a program in a dialect (nil is BASIC
// V2): the two byte tokens $64 n are listed as the dialect's words. A $64
// that is not followed by a word of the dialect is listed as in BASIC V2.
//
// For BASIC 3.5 and 7.0 the bytes are the tokens of that BASIC, with the
// load address of their machine ($1001, $1C01) in front; links are not
// followed, so the address does not matter. As `petcat -nh -3` and `-70`
// do, a number behind $CE or $FE that has no word is listed as ($fe99), and
// an unused number in the table as nothing. Unlike petcat, a prefix at the
// end of a line is listed as ($ce) and the line ends there.
func DetokenizeDialect(prg []byte, d *Dialect) ([]byte, error) {
	return detokenize(prg, d, false)
}

// detokenize is DetokenizeDialect. With crName a $0D byte inside a line is
// spelled {return} (in quotes) or {$0d} (outside) instead of ending the text
// line as petcat does, so every program line is exactly one text line.
func detokenize(prg []byte, d *Dialect, crName bool) ([]byte, error) {
	if len(prg) < 2 {
		return nil, ErrTooShort
	}
	var out []byte
	pos := 2
	for n := 0; n < maxListedLines; n++ {
		if pos+2 > len(prg) {
			if n == 0 {
				return out, ErrTooShort
			}
			return out, nil // no end marker: list what is there
		}
		if prg[pos] == 0 && prg[pos+1] == 0 {
			return out, nil
		}
		if pos+4 > len(prg) {
			return out, ErrTruncated
		}
		num := int(prg[pos+2]) | int(prg[pos+3])<<8
		var complete bool
		out, pos, complete = appendLine(d, out, num, prg, pos+4, crName)
		if !complete {
			return out, ErrTruncated
		}
	}
	return out, ErrTruncated
}

// appendLine lists the line text that starts at prg[pos]. It returns the new
// output, the position after the line's terminator, and false when prg ends
// before the terminator.
func appendLine(d *Dialect, out []byte, num int, prg []byte, pos int, crName bool) ([]byte, int, bool) {
	s := strconv.Itoa(num)
	for i := len(s); i < 5; i++ {
		out = append(out, ' ')
	}
	out = append(out, s...)
	out = append(out, ' ')
	quote := false
	for ; pos < len(prg); pos++ {
		b := prg[pos]
		switch {
		case b == 0:
			return append(out, '\n'), pos + 1, true
		case b == '"':
			quote = !quote
			out = append(out, '"')
		case d.IsMachine() && !quote && b >= 0x80 && b != 0xff:
			var more int
			out, more = appendMachine(d, out, prg, pos)
			pos += more
		case b == PrefixToken && !quote && !d.IsMachine() && pos+1 < len(prg) && dialectHas(d, prg[pos+1]):
			w, _ := d.WordFor(prg[pos+1])
			out = append(out, w...)
			pos++
		case b == 0x64 && !quote && !d.IsMachine():
			// petcat treats this byte as the start of a two byte token it
			// does not know: it prints ($64) and then the next byte, even
			// when that byte is the line terminator.
			out = append(out, "($64)"...)
			if pos+1 < len(prg) {
				pos++
				if prg[pos] == 0 {
					// petcat now reads on into the next line's link and
					// prints garbage; end the line instead.
					return append(out, "{$00}\n"...), pos + 1, true
				}
				if prg[pos] == '"' {
					out = append(out, '"')
				} else {
					out = appendListed(out, prg[pos], false, crName)
				}
			}
		default:
			out = appendListed(out, b, quote, crName)
		}
	}
	return append(out, '\n'), pos, false
}

// appendMachine lists the token of BASIC 3.5 or 7.0 at prg[pos]. It returns
// how many bytes it used beyond the first.
func appendMachine(d *Dialect, out, prg []byte, pos int) ([]byte, int) {
	b := prg[pos]
	if w, ok := d.mt.text(uint16(b)); ok {
		return append(out, w...), 0
	}
	if !d.mt.isPrefix(b) {
		return out, 0 // a byte with no word: petcat prints nothing
	}
	if pos+1 >= len(prg) || prg[pos+1] == 0 {
		out = append(out, "($"...)
		out = append(out, hexDigits[b>>4], hexDigits[b&15], ')')
		return out, 0
	}
	n := prg[pos+1]
	if w, ok := d.mt.text(uint16(b)<<8 | uint16(n)); ok {
		return append(out, w...), 1
	}
	if int(n) >= d.mt.prefixLen(b) {
		out = append(out, "($"...)
		out = append(out, hexDigits[b>>4], hexDigits[b&15], hexDigits[n>>4], hexDigits[n&15], ')')
	}
	return out, 1
}

const hexDigits = "0123456789abcdef"

func appendHex(out []byte, b byte) []byte {
	return append(out, '{', '$', hexDigits[b>>4], hexDigits[b&15], '}')
}

// appendListed spells one byte the way petcat -2 does.
func appendListed(out []byte, b byte, quote, crName bool) []byte {
	switch {
	case b == '\r' && crName:
		if quote {
			return append(out, "{return}"...)
		}
		return appendHex(out, b)
	case b == '\r':
		return append(out, '\n')
	case b == 0xff:
		return append(out, '~')
	case b >= 0x41 && b <= 0x5a:
		return append(out, b+0x20)
	case b >= 0x20 && b <= 0x5f:
		return append(out, b)
	case b == 0x0a:
		return appendHex(out, b)
	case b < 0x20:
		return appendName(out, b)
	case b >= 0x60 && b <= 0x7f:
		return appendHex(out, b)
	case !quote:
		if b <= tokenGo {
			return append(out, Keywords[b-0x80].Text...)
		}
		return out // 0xcc-0xfe: petcat prints nothing
	case b >= 0xc1 && b <= 0xda:
		return append(out, b-0x80)
	}
	return appendName(out, b)
}

func appendName(out []byte, b byte) []byte {
	if n, ok := ControlName(b); ok {
		out = append(out, '{')
		out = append(out, n...)
		return append(out, '}')
	}
	return appendHex(out, b)
}

func dialectHas(d *Dialect, sub byte) bool {
	_, ok := d.WordFor(sub)
	return ok
}
