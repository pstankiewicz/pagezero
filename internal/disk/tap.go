package disk

import (
	"fmt"
	"sort"
)

// A .tap file is a list of pulse lengths. This reader decodes the standard
// KERNAL (ROM loader) format: a leader of short pulses, then bytes made of a
// marker (long, medium), nine pulse pairs (eight bits, least significant
// first, and an odd parity bit; short+medium is 0 and medium+short is 1) and
// an end marker (long, short). A block is recorded twice. The first byte
// after the leader counts down from $89 (first copy) or $09 (repeat) to 1;
// the payload ends with the XOR of its bytes. A header block (192 bytes: type,
// start and end address, name) is followed by one data block with the file.
// Pulses of any other kind of tape (turbo loaders) are listed as unknown
// blocks.
const (
	tapSig       = "C64-TAPE-RAW"
	tapHeader    = 20
	maxTapEntry  = 1024
	maxTapStore  = 16 << 20 // bytes of file data kept
	maxTapSeq    = 1 << 20  // bytes of one sequential file
	minLeader    = 64       // short pulses that start a block
	minUnknown   = 400      // pulses of an undecoded stretch that are worth listing
	maxBlockData = 0x10000 + 16
	palClock     = 985248
)

// Pulse classes.
const (
	pcOther = iota
	pcShort
	pcMedium
	pcLong
	pcPause
)

func classify(cycles int) byte {
	switch {
	case cycles >= 30000:
		return pcPause
	case cycles >= 256 && cycles < 456:
		return pcShort
	case cycles >= 456 && cycles < 608:
		return pcMedium
	case cycles >= 608 && cycles < 900:
		return pcLong
	}
	return pcOther
}

// Tap is a .tap file, decoded. It is read only.
type Tap struct {
	Version int
	Pulses  int
	Seconds int // length of the tape at the PAL clock
	entries []Entry
	data    [][]byte // what Export returns, per entry
}

// forEachPulse calls f with the length in cycles of every pulse (a full
// wave: version 2 files hold half waves, which are added up in pairs).
func forEachPulse(d []byte, version int, f func(cycles int)) {
	pending := -1
	emit := func(c int) {
		if version == 2 {
			if pending < 0 {
				pending = c
				return
			}
			c += pending
			pending = -1
		}
		f(c)
	}
	for p := 0; p < len(d); {
		b := d[p]
		p++
		switch {
		case b != 0:
			emit(int(b) * 8)
		case version == 0:
			emit(256 * 8)
		case p+3 <= len(d):
			emit(int(d[p]) | int(d[p+1])<<8 | int(d[p+2])<<16)
			p += 3
		default:
			p = len(d)
		}
	}
}

type tapBlock struct {
	from, to int // pulse range, leader included
	rep      bool
	payload  []byte
	ok       bool // the checksum matched
}

// OpenTAP decodes a .tap. A truncated data length is tolerated; a missing
// signature or an unknown version is an error.
func OpenTAP(data []byte) (*Tap, error) {
	if len(data) < tapHeader || string(data[:len(tapSig)]) != tapSig {
		return nil, fmt.Errorf("%w: not a .tap file", ErrBadImage)
	}
	ver := int(data[12])
	if ver > 2 {
		return nil, fmt.Errorf("%w: unknown .tap version %d", ErrBadImage, ver)
	}
	body := data[tapHeader:]
	if n := le32(data[16:]); n < int64(len(body)) {
		body = body[:n]
	}
	cls := make([]byte, 0, len(body))
	total := 0
	forEachPulse(body, ver, func(c int) {
		cls = append(cls, classify(c))
		total += c
	})
	t := &Tap{Version: ver, Pulses: len(cls), Seconds: total / palClock}
	blocks := decodeBlocks(cls)

	type found struct {
		e    Entry
		at   int // pulse index
		data []byte
	}
	var out []found
	stored := 0
	add := func(e Entry, at int, d []byte) {
		if len(out) < maxTapEntry && stored+len(d) <= maxTapStore {
			stored += len(d)
			out = append(out, found{e, at, d})
		}
	}
	// Pair the two copies of every block.
	type pair struct {
		b    tapBlock
		from int
		to   int
	}
	var pairs []pair
	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		pr := pair{b: b, from: b.from, to: b.to}
		if !b.rep && i+1 < len(blocks) && blocks[i+1].rep {
			r := blocks[i+1]
			if !b.ok && r.ok {
				pr.b = r
			}
			pr.to = r.to
			i++
		}
		pairs = append(pairs, pr)
	}
	unknownBlock := func(from, to int) {
		add(unknownEntry(to-from), from, nil)
	}
	for k := 0; k < len(pairs); {
		p := pairs[k].b.payload
		if len(p) == 192 && (p[0] == 1 || p[0] == 3) && k+1 < len(pairs) {
			d := pairs[k+1].b
			start, end := le16(p[1:]), le16(p[3:])
			dbody := d.payload
			if end > start && end-start < len(dbody) {
				dbody = dbody[:end-start]
			}
			e := Entry{Name: trimTape(p[5:21]), Type: PRG, Closed: true, Size: len(dbody), Damaged: !pairs[k].b.ok || !d.ok}
			e.Blocks = (len(dbody) + blockPayload - 1) / blockPayload
			add(e, pairs[k].from, prgBytes(start, dbody))
			k += 2
			continue
		}
		if len(p) == 192 && p[0] == 4 {
			e := Entry{Name: trimTape(p[5:21]), Type: SEQ, Closed: true, Damaged: !pairs[k].b.ok}
			at := pairs[k].from
			var body []byte
			k++
			for k < len(pairs) {
				q := pairs[k].b
				if len(q.payload) == 192 && q.payload[0] == 2 {
					if len(body)+191 <= maxTapSeq {
						body = append(body, q.payload[1:]...)
					}
					e.Damaged = e.Damaged || !q.ok
					k++
					continue
				}
				if len(q.payload) == 192 && q.payload[0] == 5 {
					k++
				}
				break
			}
			e.Size = len(body)
			e.Blocks = (len(body) + blockPayload - 1) / blockPayload
			add(e, at, body)
			continue
		}
		if len(p) == 192 && p[0] == 5 {
			k++ // end of tape marker
			continue
		}
		unknownBlock(pairs[k].from, pairs[k].to)
		k++
	}
	// Stretches the decoder could not read.
	prev := 0
	gap := func(from, to int) {
		active := 0
		for i := from; i < to; i++ {
			if cls[i] != pcPause {
				active++
			}
		}
		if active >= minUnknown {
			add(unknownEntry(active), from, nil)
		}
	}
	for _, p := range pairs {
		gap(prev, p.from)
		prev = p.to
	}
	gap(prev, len(cls))

	sort.SliceStable(out, func(i, j int) bool { return out[i].at < out[j].at })
	// Time of every entry: a second pass over the pulses.
	idx := 0
	pos := 0
	cyc := 0
	forEachPulse(body, ver, func(c int) {
		for idx < len(out) && out[idx].at == pos {
			out[idx].e.At = cyc / palClock
			idx++
		}
		pos++
		cyc += c
	})
	for idx < len(out) {
		out[idx].e.At = total / palClock
		idx++
	}
	for i, f := range out {
		f.e.Index = i
		t.entries = append(t.entries, f.e)
		t.data = append(t.data, f.data)
	}
	return t, nil
}

func unknownEntry(pulses int) Entry {
	name, _ := FileName("unknown block")
	return Entry{Name: name, Type: PRG, Closed: true, Note: NoteUnknown, Size: pulses}
}

// decodeBlocks finds the KERNAL blocks in the pulse classes in one pass.
func decodeBlocks(cls []byte) []tapBlock {
	var out []tapBlock
	n := len(cls)
	for i := 0; i < n; {
		if cls[i] != pcShort {
			i++
			continue
		}
		j := i
		for j < n && cls[j] == pcShort {
			j++
		}
		if j-i < minLeader {
			i = j
			continue
		}
		blk, next, ok := readBlock(cls, j)
		if ok {
			blk.from = i
			blk.to = next
			out = append(out, blk)
			i = next
			continue
		}
		i = max(j, next)
	}
	return out
}

// readBlock decodes the bytes after a leader. On failure it returns the
// position where it gave up.
func readBlock(cls []byte, p int) (tapBlock, int, bool) {
	n := len(cls)
	var bs []byte
	for {
		if p+1 >= n {
			return tapBlock{}, n, false
		}
		if cls[p] == pcLong && cls[p+1] == pcShort {
			p += 2
			break
		}
		if cls[p] != pcLong || cls[p+1] != pcMedium {
			return tapBlock{}, p, false
		}
		p += 2
		var v byte
		ones := 0
		for b := 0; b < 9; b++ {
			if p+1 >= n {
				return tapBlock{}, n, false
			}
			a, c := cls[p], cls[p+1]
			bit := 0
			switch {
			case a == pcShort && c == pcMedium:
			case a == pcMedium && c == pcShort:
				bit = 1
			default:
				return tapBlock{}, p, false
			}
			p += 2
			ones += bit
			if b < 8 {
				v |= byte(bit) << b
			}
		}
		if ones%2 != 1 {
			return tapBlock{}, p, false
		}
		bs = append(bs, v)
		if len(bs) > maxBlockData {
			return tapBlock{}, p, false
		}
	}
	if len(bs) < 10 || (bs[0] != 0x89 && bs[0] != 0x09) {
		return tapBlock{}, p, false
	}
	for k := 1; k < 9; k++ {
		if bs[k] != bs[0]-byte(k) {
			return tapBlock{}, p, false
		}
	}
	pay := bs[9 : len(bs)-1]
	var x byte
	for _, b := range pay {
		x ^= b
	}
	return tapBlock{rep: bs[0] == 0x09, payload: pay, ok: x == bs[len(bs)-1]}, p, true
}

// Kind implements Volume.
func (t *Tap) Kind() string { return "tap" }

// Title implements Volume: a tape has no name.
func (t *Tap) Title() []byte { return nil }

// Writable implements Volume: a .tap is read only.
func (t *Tap) Writable() bool { return false }

// Entries implements Volume.
func (t *Tap) Entries() ([]Entry, error) { return append([]Entry(nil), t.entries...), nil }

// Export implements Volume: a PRG with its load address, or the bytes of a
// sequential file.
func (t *Tap) Export(i int) ([]byte, error) {
	if i < 0 || i >= len(t.entries) {
		return nil, ErrNoEntry
	}
	if t.entries[i].Note != "" {
		return nil, ErrNotExportable
	}
	return append([]byte(nil), t.data[i]...), nil
}
