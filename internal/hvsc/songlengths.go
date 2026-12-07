package hvsc

import (
	"bufio"
	"errors"
	"io"
	"time"
)

// Limits on what is read from Songlengths.md5 (a real file is about 4 MB and
// has about 60 thousand lines).
const (
	MaxSonglengthsSize    = 64 << 20
	MaxSonglengthsEntries = 500_000
	maxLineLen            = 4096
	maxSongsPerEntry      = 256
	// maxSongLength is the longest song length accepted; a longer one is
	// taken for a damaged line.
	maxSongLength = 100 * time.Hour
)

// Lengths holds the song lengths of Songlengths.md5: for every tune (by the
// MD5 hash of the file) the length of each of its songs.
type Lengths struct {
	byHash map[[16]byte][]uint32 // milliseconds
}

// Len is the number of tunes in the database.
func (l *Lengths) Len() int {
	if l == nil {
		return 0
	}
	return len(l.byHash)
}

// Lookup returns the song lengths of the tune with this MD5 hash, one per
// song, or false when the database does not know it.
func (l *Lengths) Lookup(hash [16]byte) ([]time.Duration, bool) {
	if l == nil {
		return nil, false
	}
	ms, ok := l.byHash[hash]
	if !ok {
		return nil, false
	}
	out := make([]time.Duration, len(ms))
	for i, m := range ms {
		out[i] = time.Duration(m) * time.Millisecond
	}
	return out, true
}

// ParseSonglengths reads Songlengths.md5: optional section headers in
// brackets, comment lines that begin with a semicolon (each names the file
// the next line is for), and lines "hash=length length ...", where the hash
// is 32 hexadecimal digits and a length is m:ss or m:ss.mmm, optionally
// followed by attribute letters in parentheses. Anything it does not
// understand is skipped. It reads at most MaxSonglengthsSize bytes and keeps
// at most MaxSonglengthsEntries tunes; the error is only for a failing reader.
func ParseSonglengths(r io.Reader) (*Lengths, error) {
	l := &Lengths{byHash: map[[16]byte][]uint32{}}
	br := bufio.NewReaderSize(io.LimitReader(r, MaxSonglengthsSize), 64<<10)
	for {
		line, err := readLine(br, maxLineLen)
		if len(line) > 0 {
			l.addLine(line)
		}
		if errors.Is(err, io.EOF) {
			return l, nil
		}
		if err != nil {
			return l, err
		}
		if len(l.byHash) >= MaxSonglengthsEntries {
			return l, nil
		}
	}
}

// readLine reads a line without its end of line (LF, CRLF or CR alone is not
// a break), keeping at most limit bytes of it; the rest of a longer line is
// dropped. It returns io.EOF with the last line, if any, at the end.
func readLine(br *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	for {
		chunk, isPrefix, err := br.ReadLine()
		if len(line) < limit {
			room := limit - len(line)
			line = append(line, chunk[:min(len(chunk), room)]...)
		}
		if err != nil {
			return line, err
		}
		if !isPrefix {
			return line, nil
		}
	}
}

func (l *Lengths) addLine(line []byte) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	line = line[i:]
	if len(line) < 34 || line[0] == ';' || line[0] == '[' {
		return
	}
	var h [16]byte
	for k := 0; k < 16; k++ {
		hi, ok1 := hexVal(line[2*k])
		lo, ok2 := hexVal(line[2*k+1])
		if !ok1 || !ok2 {
			return
		}
		h[k] = hi<<4 | lo
	}
	if line[32] != '=' {
		return
	}
	var ms []uint32
	for _, f := range splitFields(line[33:]) {
		if len(ms) >= maxSongsPerEntry {
			break
		}
		d, ok := ParseLength(string(f))
		if !ok {
			break
		}
		ms = append(ms, uint32(d/time.Millisecond))
	}
	if len(ms) > 0 {
		l.byHash[h] = ms
	}
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func splitFields(b []byte) [][]byte {
	var out [][]byte
	start := -1
	for i, c := range b {
		sp := c == ' ' || c == '\t'
		switch {
		case !sp && start < 0:
			start = i
		case sp && start >= 0:
			out = append(out, b[start:i])
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, b[start:])
	}
	return out
}

// ParseLength reads a song length: minutes, a colon, seconds and optionally a
// point and 1 to 3 digits of a fraction ("3:25", "0:09.480"), followed by
// nothing or by attribute text in parentheses ("3:25(G)"). It reports false
// for anything else, and for more than 100 hours.
func ParseLength(s string) (time.Duration, bool) {
	i := 0
	num := func(maxDigits int) (int, int, bool) {
		start, v := i, 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if i-start >= maxDigits {
				return 0, 0, false
			}
			v = v*10 + int(s[i]-'0')
			i++
		}
		return v, i - start, i > start
	}
	mins, _, ok := num(6)
	if !ok || i >= len(s) || s[i] != ':' {
		return 0, false
	}
	i++
	sec, n, ok := num(2)
	if !ok || n != 2 && n != 1 || sec > 59 {
		return 0, false
	}
	frac := 0
	if i < len(s) && s[i] == '.' {
		i++
		f, n, ok := num(3)
		if !ok {
			return 0, false
		}
		for ; n < 3; n++ {
			f *= 10
		}
		frac = f
	}
	if i < len(s) && s[i] != '(' {
		return 0, false
	}
	d := time.Duration(mins)*time.Minute + time.Duration(sec)*time.Second + time.Duration(frac)*time.Millisecond
	if d > maxSongLength {
		return 0, false
	}
	return d, true
}
