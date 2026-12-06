package sid

import (
	"strings"
	"time"
)

// Version 5 of the SID file format, as the HVSC document "SID file format
// description (v1-v5)" defines it: up to 15 SID chips with generated
// addresses, panning layouts and modes, variable-length strings, embedded song
// lengths and the FM OPL flag.

// MaxSIDs is the most SID chips a tune can have (version 5).
const MaxSIDs = 15

// The SID address configurations of a version 5 header (multiSidConfig bits
// 4-7): the steps from one SID to the next, applied cyclically, and the
// address of SID #2 when the header gives none.
var (
	v5Steps = [7][]uint16{
		{0x20}, {0x40}, {0x80}, {0x100},
		{0x20, 0x60}, {0x20, 0xE0}, {0x100, 0x300},
	}
	v5Start = [7]uint16{0xD420, 0xD440, 0xD480, 0xD500, 0xD420, 0xD420, 0xD500}
)

// v5Addresses returns the addresses of SID #2 and the SIDs after it, count
// chips in all, for the configuration and start byte of the header. The
// addresses stay in $D400-$D7E0 and $DE00-$DFE0: a step past $D7E0 goes on at
// $DE00 with the rest of the step, a step past $DFE0 ends the list. It returns
// false when there are not count-1 addresses.
func v5Addresses(count, cfg int, startByte byte) ([]uint16, bool) {
	steps := v5Steps[cfg]
	addr := v5Start[cfg]
	// The steps run from SID #1, so with the default start the next step is
	// the second one; a start byte of the header makes the first one next.
	next := 1
	if startByte >= 0x42 && startByte <= 0x7E && startByte&1 == 0 || startByte >= 0xE0 && startByte <= 0xFE && startByte&1 == 0 {
		addr = 0xD000 + uint16(startByte)*16
		next = 0
	}
	var out []uint16
	for len(out) < count-1 {
		if len(out) > 0 {
			addr += steps[next%len(steps)]
			next++
			if addr > 0xD7E0 && addr < 0xDE00 {
				addr = 0xDE00 + (addr - 0xD800)
			}
		}
		if addr > 0xDFE0 {
			return nil, false
		}
		out = append(out, addr)
	}
	return out, true
}

// parseMultiSIDv5 reads +7A and +7B of a version 5 header.
func (t *Tune) parseMultiSIDv5(cfgByte, startByte byte, fm bool) error {
	count := int(cfgByte & 0x0F)
	cfg := int(cfgByte >> 4)
	if count <= 1 {
		if cfgByte != 0 || startByte != 0 {
			t.warnf("w_multi", "multi-SID fields $%02X $%02X with a single SID; ignored", cfgByte, startByte)
		}
		return nil
	}
	if cfg > 6 {
		return malformed("cfg_reserved", "SID address configuration %d is reserved", cfg)
	}
	addrs, ok := v5Addresses(count, cfg, startByte)
	if !ok {
		return malformed("cfg_fit", "%d SID chips do not fit the address configuration %d", count, cfg)
	}
	for _, a := range addrs {
		if fm && a >= 0xDF00 {
			return malformed("fm_overlap", "SID at $%s overlaps the FM OPL registers", hex4(int(a)))
		}
	}
	t.ExtraSIDs = addrs
	return nil
}

// Pans returns where each of the tune's SID chips is heard by the header (the
// panning layout and mode of version 5; the standard layout for the older
// versions).
func (t *Tune) Pans() []Pan { return PanLayout(t.SIDCount(), int(t.PanLayout), int(t.PanMode)) }

// PanLayout gives the placement of n chips (1 to 15) for a version 5 panning
// layout (0 standard, 1 L/C/R, 2 center first, 3 fully centered) and mode (0
// direct, 1 reverse, 2 group, 3 spread). Out of range values give the standard
// direct one.
func PanLayout(n, layout, mode int) []Pan {
	if n < 1 {
		return nil
	}
	if n > MaxSIDs {
		n = MaxSIDs
	}
	out := make([]Pan, 0, n)
	rep := func(p Pan, k int) {
		for i := 0; i < k && len(out) < n; i++ {
			out = append(out, p)
		}
	}
	if n == 1 || layout == 3 {
		rep(PanCentre, n)
		return out
	}
	switch mode {
	case 1: // reverse
		return reversePans(PanLayout(n, layout, 0), layout)
	case 2: // group
		return groupPans(n, layout)
	case 3: // spread
		l := n / 3
		switch layout {
		case 1:
			rep(PanLeft, l)
			rep(PanCentre, n-2*l)
			rep(PanRight, l)
		case 2:
			rep(PanCentre, n-2*l)
			rep(PanLeft, l)
			rep(PanRight, l)
		default:
			l = (n + 1) / 2
			rep(PanLeft, l)
			rep(PanRight, n-l)
		}
		return out
	}
	// direct
	switch layout {
	case 1:
		for i := 0; i < n; i++ {
			out = append(out, [3]Pan{PanLeft, PanCentre, PanRight}[i%3])
		}
	case 2:
		rep(PanCentre, n-n/3*2)
		for i := 0; len(out) < n; i++ {
			out = append(out, [2]Pan{PanLeft, PanRight}[i%2])
		}
	default:
		for i := 0; i < n; i++ {
			out = append(out, [2]Pan{PanLeft, PanRight}[i%2])
		}
	}
	return out
}

// reversePans mirrors a direct layout: left and right swap; for center first
// the centred chips then go to the end.
func reversePans(p []Pan, layout int) []Pan {
	swap := func(x Pan) Pan {
		switch x {
		case PanLeft:
			return PanRight
		case PanRight:
			return PanLeft
		}
		return x
	}
	out := make([]Pan, 0, len(p))
	var centred int
	for _, x := range p {
		if layout == 2 && x == PanCentre {
			centred++
			continue
		}
		out = append(out, swap(x))
	}
	for i := 0; i < centred; i++ {
		out = append(out, PanCentre)
	}
	return out
}

// groupPans is the group mode.
func groupPans(n, layout int) []Pan {
	var out []Pan
	rep := func(p Pan, k int) {
		for i := 0; i < k; i++ {
			out = append(out, p)
		}
	}
	switch layout {
	case 1:
		groups := []int{n}
		if n >= 10 {
			groups = []int{6, n - 6}
		}
		for _, g := range groups {
			l := (g + 1) / 3
			rep(PanLeft, l)
			rep(PanCentre, g-2*l)
			rep(PanRight, l)
		}
	case 2:
		l := n / 3
		rep(PanCentre, n-2*l)
		switch {
		case l == 0:
		case l == 1:
			rep(PanLeft, 1)
			rep(PanRight, 1)
		default:
			left := l
			if l%2 == 1 {
				rep(PanLeft, 3)
				rep(PanRight, 3)
				left = l - 3
			}
			for left > 0 {
				rep(PanLeft, 2)
				rep(PanRight, 2)
				left -= 2
			}
		}
	default:
		if n == 2 {
			return []Pan{PanLeft, PanRight}
		}
		for i := 0; i < n; i += 2 {
			k := 2
			if n-i < 2 {
				k = 1
			}
			rep([2]Pan{PanLeft, PanRight}[i/2%2], k)
		}
	}
	return out[:n]
}

// cp1252High maps the bytes $80-$9F of Windows-1252 to Unicode (0 for the five
// that are not assigned).
var cp1252High = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// cp1252String turns Windows-1252 bytes into UTF-8, dropping control
// characters.
func cp1252String(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		switch {
		case c < 0x20 || c == 0x7F:
		case c >= 0x80 && c < 0xA0:
			if r := cp1252High[c-0x80]; r != 0 {
				sb.WriteRune(r)
			}
		default:
			sb.WriteRune(rune(c))
		}
	}
	return strings.TrimSpace(sb.String())
}

// v5Strings reads the name, author and released strings of the 96-byte
// metadata area of a version 5 header: three non-empty NUL-terminated strings
// with NUL padding between them (the last may fill the area), or, when that
// does not work, three fixed fields of 32 bytes.
func v5Strings(area []byte) (name, author, released string) {
	pos := 0
	// next reads a string from pos: the bytes up to a NUL (or, for the last one,
	// the end of the area), after skipping the padding NULs when skip is set.
	next := func(skip, last bool) ([]byte, bool) {
		for skip && pos < len(area) && area[pos] == 0 {
			pos++
		}
		start := pos
		for pos < len(area) && area[pos] != 0 {
			pos++
		}
		terminated := pos < len(area)
		return area[start:pos], pos > start && (terminated || last)
	}
	n, ok1 := next(false, false)
	a, ok2 := next(true, false)
	r, ok3 := next(true, true)
	if ok1 && ok2 && ok3 {
		return cp1252String(n), cp1252String(a), cp1252String(r)
	}
	return cp1252String(area[0:32]), cp1252String(area[32:64]), cp1252String(area[64:96])
}

// embeddedLengths reads the song length table: one entry per song of two
// big-endian words (BCD minutes and seconds, BCD milliseconds).
func embeddedLengths(b []byte, songs int) ([]time.Duration, error) {
	out := make([]time.Duration, songs)
	bcd := func(v byte) (int, bool) {
		hi, lo := int(v>>4), int(v&15)
		return hi*10 + lo, hi < 10 && lo < 10
	}
	for i := 0; i < songs; i++ {
		e := b[4*i : 4*i+4]
		min, ok1 := bcd(e[0])
		sec, ok2 := bcd(e[1])
		ms1, ok3 := bcd(e[3])
		if !(ok1 && ok2 && ok3) || sec > 59 || e[2]&0xF0 != 0 || e[2]&0x0F > 9 {
			return nil, malformed("bcd", "song length %d is not valid BCD", i+1)
		}
		ms := int(e[2]&0x0F)*100 + ms1
		out[i] = time.Duration(min)*time.Minute + time.Duration(sec)*time.Second + time.Duration(ms)*time.Millisecond
	}
	return out, nil
}
