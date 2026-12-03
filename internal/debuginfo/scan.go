package debuginfo

import "bytes"

// Limits on what is read from files that external tools wrote. A value over
// a limit is dropped (and reported in Info.Warnings), never trusted.
const (
	// MaxFileSize is the largest debug file, listing or label file read.
	MaxFileSize = 32 << 20
	// MaxLineLen is the longest line a parser looks at; longer lines are
	// skipped.
	MaxLineLen = 64 << 10
	// MaxEntries bounds the source-line ranges of one Info.
	MaxEntries = 1 << 20
	// MaxSymbols bounds the symbols of one Info.
	MaxSymbols = 1 << 20
	// MaxFiles bounds the distinct source files of one Info.
	MaxFiles = 1 << 16
	// MaxRecords bounds the records of one kind a parser keeps in memory
	// (ld65 files, spans, segments, lines, scopes).
	MaxRecords = 1 << 20
	// maxName bounds a symbol name.
	maxName = 256
	// maxWarnings bounds Info.Warnings.
	maxWarnings = 50
)

// eachLine calls fn for every line of data, without its line end (LF, CRLF
// or a lone CR all end a line). Lines over MaxLineLen are not passed on; the
// number of those is returned. The work is linear in len(data). fn returns
// false to stop.
func eachLine(data []byte, fn func(n int, line []byte) bool) (skipped int) {
	n := 0
	for len(data) > 0 {
		i := bytes.IndexAny(data, "\r\n")
		var line []byte
		if i < 0 {
			line, data = data, nil
		} else {
			line = data[:i]
			if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
				i++
			}
			data = data[i+1:]
		}
		n++
		if len(line) > MaxLineLen {
			skipped++
			continue
		}
		if !fn(n, line) {
			break
		}
	}
	return skipped
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && isSpace(b[0]) {
		b = b[1:]
	}
	for len(b) > 0 && isSpace(b[len(b)-1]) {
		b = b[:len(b)-1]
	}
	return b
}

// parseDec parses a non-empty run of decimal digits of at most 9 digits.
func parseDec(b []byte) (int, bool) {
	if len(b) == 0 || len(b) > 9 {
		return 0, false
	}
	v := 0
	for _, c := range b {
		if !isDigit(c) {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

// parseHex parses a non-empty run of at most 8 hex digits.
func parseHex(b []byte) (uint32, bool) {
	if len(b) == 0 || len(b) > 8 {
		return 0, false
	}
	var v uint32
	for _, c := range b {
		h := hexVal(c)
		if h < 0 {
			return 0, false
		}
		v = v<<4 | uint32(h)
	}
	return v, true
}

// parseNumber parses "123", "$1F", "0x1F" or "-5" (as the ld65 and
// KickAssembler files write numbers) into at most 31 bits.
func parseNumber(b []byte) (int64, bool) {
	b = trimSpace(b)
	neg := false
	if len(b) > 0 && b[0] == '-' {
		neg, b = true, b[1:]
	}
	var v int64
	switch {
	case len(b) > 1 && b[0] == '$':
		u, ok := parseHex(b[1:])
		if !ok || u > 1<<31-1 {
			return 0, false
		}
		v = int64(u)
	case len(b) > 2 && b[0] == '0' && (b[1] == 'x' || b[1] == 'X'):
		u, ok := parseHex(b[2:])
		if !ok || u > 1<<31-1 {
			return 0, false
		}
		v = int64(u)
	default:
		d, ok := parseDec(b)
		if !ok {
			return 0, false
		}
		v = int64(d)
	}
	if neg {
		v = -v
	}
	return v, true
}

// nextField returns the part of b up to the first space or tab (the field)
// and the rest after the white space that followed it.
func nextField(b []byte) (field, rest []byte) {
	for len(b) > 0 && isSpace(b[0]) {
		b = b[1:]
	}
	i := 0
	for i < len(b) && !isSpace(b[i]) {
		i++
	}
	field, rest = b[:i], b[i:]
	for len(rest) > 0 && isSpace(rest[0]) {
		rest = rest[1:]
	}
	return field, rest
}
