package disk

import (
	"errors"
	"fmt"
)

// REL (relative) files: fixed length records kept in a chain of data blocks,
// with side sectors that list the blocks.
//
// Directory entry: type $84, first data block in bytes 3-4, the record length
// in byte 23, and in bytes 21-22 the first side sector (1541, 1571) or, on a
// 1581, the super side sector. The block count in bytes 30-31 includes the
// side sectors and the super side sector.
//
// Side sector (256 bytes): bytes 0-1 link to the next side sector; in the
// last one byte 0 is 0 and byte 1 is the index of the last byte in use. Byte 2
// is its number in its group (0-5), byte 3 the record length, bytes 4-15 the
// track and sector of the (up to six) side sectors of the group, bytes 16-255
// up to 120 track and sector pairs of data blocks. A group is six side
// sectors; a file of more than 720 blocks has several groups (on a 1581 only).
//
// Super side sector (1581): bytes 0-1 the first side sector, byte 2 is 254,
// bytes 3 onward the first side sector of each group.
//
// Data blocks hold the record stream, 254 bytes each, records running over
// block ends. An empty record starts with $FF followed by zeros. The last
// block's byte 1 is the index of the last byte of the last whole record.
//
// The layout follows what the drives' DOS writes, checked against the source
// of VICE's virtual drive (vdrive-rel.c) and, where c1541 is installed, with
// its "validate" (PAGEZERO_VICE_TESTS=1, see c1541_test.go).

const (
	sideData   = 120 // data block pairs in a side sector
	sideGroup  = 6   // side sectors in a group
	sideFirst  = 16  // offset of the first data pair
	superMax   = 126 // groups in a super side sector
	maxRecLen  = 254
	relDataMax = 700 // data blocks of a REL file on a 1541 or 1571
	relD81Max  = 3000
)

// Errors of REL files.
var (
	ErrNotREL    = errors.New("the entry is not a relative file")
	ErrRecordLen = errors.New("record length must be 1 to 254")
	ErrRecord    = errors.New("no such record")
	ErrRELFull   = errors.New("relative file is too big for the format")
	ErrRELDamage = errors.New("damaged relative file")
)

// RELInfo describes a relative file.
type RELInfo struct {
	RecordLen  int
	Records    int // whole records in the chain
	DataBlocks int
	SideBlocks int // side sectors, and the super side sector on a 1581
}

func (im *Image) relMax() int {
	if im.g.format == D81 {
		return relD81Max
	}
	return relDataMax
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

// relStream is the content of n bytes of a new record stream starting at byte
// offset off: every record begins with $FF.
func relStream(off, n, recLen int) []byte {
	b := make([]byte, n)
	for i := range b {
		if (off+i)%recLen == 0 {
			b[i] = 0xFF
		}
	}
	return b
}

// relLayout works out how many blocks a file with the given number of data
// blocks needs.
func (im *Image) relLayout(nb int) (sides, super int) {
	sides = ceilDiv(nb, sideData)
	if im.g.format == D81 {
		super = 1
	}
	return sides, super
}

// relEntry returns the raw directory entry of REL entry i.
func (im *Image) relEntry(i int) ([]byte, error) {
	sl, err := im.entrySlot(i)
	if err != nil {
		return nil, err
	}
	raw := im.raw(sl)
	if FileType(raw[2]&7) != REL || raw[2]&0x80 == 0 {
		return nil, ErrNotREL
	}
	return raw, nil
}

// CreateREL makes a relative file with room for at least records records of
// recLen bytes, all empty, and returns the index of its entry.
func (im *Image) CreateREL(name []byte, recLen, records int) (int, error) {
	if err := im.writable(); err != nil {
		return 0, err
	}
	if err := checkRawName(name); err != nil {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("file name %q: %v", ASCII(name), err), err: err}
	}
	if recLen < 1 || recLen > maxRecLen {
		return 0, ErrRecordLen
	}
	if records < 1 {
		return 0, ErrRecord
	}
	if im.nameTaken(name, -1) {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("%v %q", ErrDuplicate, ASCII(name)), err: ErrDuplicate}
	}
	nb := ceilDiv(records*recLen, blockPayload)
	if nb > im.relMax() {
		return 0, ErrRELFull
	}
	sides, super := im.relLayout(nb)
	if nb+sides+super > im.FreeBlocks() {
		return 0, ErrDiskFull
	}
	sl, err := im.freeSlot()
	if err != nil {
		return 0, err
	}
	used := nb * blockPayload / recLen * recLen
	ft, fs, _, err := im.writeChain(relStream(0, used, recLen))
	if err != nil {
		return 0, err
	}
	data := im.chainOf(ft, fs)
	sidesAt, superAt, err := im.allocSides(data[len(data)-1], sides, super)
	if err != nil {
		return 0, err
	}
	im.writeSides(sidesAt, superAt, data, recLen)
	im.fillSlot(sl, 0x80|byte(REL), name, ft, fs, nb+sides+super)
	raw := im.raw(sl)
	if super == 1 {
		raw[21], raw[22] = byte(superAt[0]), byte(superAt[1])
	} else {
		raw[21], raw[22] = byte(sidesAt[0][0]), byte(sidesAt[0][1])
	}
	raw[23] = byte(recLen)
	return im.indexOf(sl), nil
}

// chainOf lists the sectors of a chain.
func (im *Image) chainOf(t, s int) [][2]int {
	var out [][2]int
	_ = im.walk(t, s, func(t, s int) bool { out = append(out, [2]int{t, s}); return true })
	return out
}

// allocSides takes the side sectors (and the super side sector) after the
// sector from.
func (im *Image) allocSides(from [2]int, sides, super int) (at [][2]int, superAt [2]int, err error) {
	t, s := from[0], from[1]
	for k := 0; k < sides+super; k++ {
		nt, ns, ok := im.allocNext(t, s)
		if !ok {
			return nil, superAt, ErrDiskFull
		}
		t, s = nt, ns
		if k < sides {
			at = append(at, [2]int{nt, ns})
		} else {
			superAt = [2]int{nt, ns}
		}
	}
	return at, superAt, nil
}

// writeSides writes the side sectors and the super side sector for a file
// whose data blocks are data.
func (im *Image) writeSides(sides [][2]int, superAt [2]int, data [][2]int, recLen int) {
	for k, at := range sides {
		sec := im.sector(at[0], at[1])
		for i := range sec {
			sec[i] = 0
		}
		if k+1 < len(sides) {
			sec[0], sec[1] = byte(sides[k+1][0]), byte(sides[k+1][1])
		}
		lo := k * sideData
		cnt := min(sideData, len(data)-lo)
		if k+1 == len(sides) {
			sec[0], sec[1] = 0, byte(sideFirst+2*cnt-1)
		}
		sec[2], sec[3] = byte(k%sideGroup), byte(recLen)
		g := k / sideGroup
		for j := 0; j < sideGroup && g*sideGroup+j < len(sides); j++ {
			x := sides[g*sideGroup+j]
			sec[4+2*j], sec[5+2*j] = byte(x[0]), byte(x[1])
		}
		for j := 0; j < cnt; j++ {
			d := data[lo+j]
			sec[sideFirst+2*j], sec[sideFirst+2*j+1] = byte(d[0]), byte(d[1])
		}
	}
	if superAt[0] != 0 && len(sides) > 0 {
		sec := im.sector(superAt[0], superAt[1])
		for i := range sec {
			sec[i] = 0
		}
		sec[0], sec[1], sec[2] = byte(sides[0][0]), byte(sides[0][1]), 254
		for g := 0; g*sideGroup < len(sides) && g < superMax; g++ {
			x := sides[g*sideGroup]
			sec[3+2*g], sec[4+2*g] = byte(x[0]), byte(x[1])
		}
	}
}

// relSides follows the side sector chain of a REL entry.
func (im *Image) relSides(raw []byte) (sides [][2]int, super [2]int, err error) {
	t, s := int(raw[21]), int(raw[22])
	if t == 0 {
		return nil, super, damagedREL("no side sector")
	}
	if im.g.format == D81 {
		if !im.g.valid(t, s) {
			return nil, super, damagedREL("bad super side sector %d/%d", t, s)
		}
		sec := im.sector(t, s)
		super = [2]int{t, s}
		t, s = int(sec[0]), int(sec[1])
	}
	err = im.walk(t, s, func(t, s int) bool {
		sides = append(sides, [2]int{t, s})
		return len(sides) <= superMax*sideGroup
	})
	if err != nil {
		return nil, super, damagedREL("%v", err)
	}
	return sides, super, nil
}

func damagedREL(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrRELDamage, fmt.Sprintf(format, a...))
}

// RELInfo describes REL entry i.
func (im *Image) RELInfo(i int) (RELInfo, error) {
	raw, err := im.relEntry(i)
	if err != nil {
		return RELInfo{}, err
	}
	data := im.chainOf(int(raw[3]), int(raw[4]))
	n, err := im.relUsed(data)
	if err != nil {
		return RELInfo{}, err
	}
	rl := int(raw[23])
	if rl < 1 {
		return RELInfo{}, damagedREL("record length 0")
	}
	sides, super, _ := im.relSides(raw)
	sb := len(sides)
	if super[0] != 0 {
		sb++
	}
	return RELInfo{RecordLen: rl, Records: n / rl, DataBlocks: len(data), SideBlocks: sb}, nil
}

// relUsed is the number of bytes of the record stream in the chain.
func (im *Image) relUsed(data [][2]int) (int, error) {
	if len(data) == 0 {
		return 0, damagedREL("no data")
	}
	last := im.sector(data[len(data)-1][0], data[len(data)-1][1])
	if last[0] != 0 || last[1] < 1 {
		return 0, damagedREL("bad end of the data chain")
	}
	return (len(data)-1)*blockPayload + int(last[1]) - 1, nil
}

// ReadRecord returns record n (0-based) of REL entry i: RecordLen bytes.
func (im *Image) ReadRecord(i, n int) ([]byte, error) {
	raw, err := im.relEntry(i)
	if err != nil {
		return nil, err
	}
	rl := int(raw[23])
	data := im.chainOf(int(raw[3]), int(raw[4]))
	used, err := im.relUsed(data)
	if err != nil {
		return nil, err
	}
	if rl < 1 || n < 0 || (n+1)*rl > used {
		return nil, ErrRecord
	}
	out := make([]byte, rl)
	im.relCopy(data, n*rl, out, false)
	return out, nil
}

// relCopy copies between the record stream and buf starting at stream offset
// off; write says which way.
func (im *Image) relCopy(data [][2]int, off int, buf []byte, write bool) {
	for done := 0; done < len(buf); {
		blk, pos := (off+done)/blockPayload, (off+done)%blockPayload
		sec := im.sector(data[blk][0], data[blk][1])
		n := min(len(buf)-done, blockPayload-pos)
		if write {
			copy(sec[2+pos:2+pos+n], buf[done:done+n])
		} else {
			copy(buf[done:done+n], sec[2+pos:2+pos+n])
		}
		done += n
	}
}

// WriteRecord stores record n (0-based) of REL entry i. data may be shorter
// than the record length; the rest of the record is filled with zeros. A
// record beyond the end makes the file grow (the records in between stay
// empty).
func (im *Image) WriteRecord(i, n int, data []byte) error {
	if err := im.writable(); err != nil {
		return err
	}
	raw, err := im.relEntry(i)
	if err != nil {
		return err
	}
	rl := int(raw[23])
	if rl < 1 || len(data) > rl {
		return ErrRecordLen
	}
	if n < 0 {
		return ErrRecord
	}
	chain := im.chainOf(int(raw[3]), int(raw[4]))
	used, err := im.relUsed(chain)
	if err != nil {
		return err
	}
	if (n+1)*rl > used {
		if chain, err = im.relGrow(raw, chain, used, rl, (n+1)*rl); err != nil {
			return err
		}
	}
	rec := make([]byte, rl)
	copy(rec, data)
	im.relCopy(chain, n*rl, rec, true)
	return nil
}

// relGrow adds data blocks so that the stream holds at least need bytes, adds
// the side sectors they need and rebuilds the side sector structure.
func (im *Image) relGrow(raw []byte, chain [][2]int, used, rl, need int) ([][2]int, error) {
	nb := ceilDiv(need, blockPayload)
	if nb > im.relMax() {
		return nil, ErrRELFull
	}
	oldSides, super, err := im.relSides(raw)
	if err != nil {
		return nil, err
	}
	wantSides, _ := im.relLayout(nb)
	extra := (nb - len(chain)) + max(wantSides-len(oldSides), 0)
	if extra > im.FreeBlocks() {
		return nil, ErrDiskFull
	}
	// Tail of the old last block: the records that ran over its end start
	// again as empty records.
	oldLast := im.sector(chain[len(chain)-1][0], chain[len(chain)-1][1])
	copy(oldLast[2+(used-(len(chain)-1)*blockPayload):], relStream(used, nb*blockPayload-used, rl))
	t, s := chain[len(chain)-1][0], chain[len(chain)-1][1]
	for len(chain) < nb {
		nt, ns, ok := im.allocNext(t, s)
		if !ok {
			return nil, ErrDiskFull
		}
		im.sector(t, s)[0], im.sector(t, s)[1] = byte(nt), byte(ns)
		sec := im.sector(nt, ns)
		sec[0], sec[1] = 0, 0
		copy(sec[2:], relStream(len(chain)*blockPayload, blockPayload, rl))
		chain = append(chain, [2]int{nt, ns})
		t, s = nt, ns
	}
	total := nb * blockPayload / rl * rl
	lastSec := im.sector(t, s)
	lastSec[0], lastSec[1] = 0, byte(total-(nb-1)*blockPayload+1)
	for len(oldSides) < wantSides {
		from := chain[len(chain)-1]
		if len(oldSides) > 0 {
			from = oldSides[len(oldSides)-1]
		}
		nt, ns, ok := im.allocNext(from[0], from[1])
		if !ok {
			return nil, ErrDiskFull
		}
		oldSides = append(oldSides, [2]int{nt, ns})
	}
	im.writeSides(oldSides, super, chain, rl)
	blocks := nb + len(oldSides)
	if super[0] != 0 {
		blocks++
	}
	raw[30], raw[31] = byte(blocks), byte(blocks>>8)
	return chain, nil
}

// checkREL validates the structure of REL entry i: the data chain, the side
// sectors and the super side sector against each other and the entry.
func (im *Image) checkREL(i int) error {
	raw, err := im.relEntry(i)
	if err != nil {
		return err
	}
	rl := int(raw[23])
	if rl < 1 {
		return damagedREL("record length %d", rl)
	}
	data := im.chainOf(int(raw[3]), int(raw[4]))
	if _, err := im.relUsed(data); err != nil {
		return err
	}
	sides, super, err := im.relSides(raw)
	if err != nil {
		return err
	}
	if want := ceilDiv(len(data), sideData); len(sides) != want {
		return damagedREL("%d side sectors for %d blocks, want %d", len(sides), len(data), want)
	}
	blocks := len(data) + len(sides)
	if im.g.format == D81 {
		blocks++
		sec := im.sector(super[0], super[1])
		if sec[2] != 254 {
			return damagedREL("super side sector byte 2 is %d", sec[2])
		}
		for g := 0; g*sideGroup < len(sides); g++ {
			if int(sec[3+2*g]) != sides[g*sideGroup][0] || int(sec[4+2*g]) != sides[g*sideGroup][1] {
				return damagedREL("super side sector group %d", g)
			}
		}
	}
	if got := int(raw[30]) | int(raw[31])<<8; got != blocks {
		return damagedREL("the directory says %d blocks, the file has %d", got, blocks)
	}
	for k, at := range sides {
		sec := im.sector(at[0], at[1])
		if int(sec[2]) != k%sideGroup || int(sec[3]) != rl {
			return damagedREL("side sector %d header", k)
		}
		g := k / sideGroup
		for j := 0; j < sideGroup; j++ {
			var want [2]int
			if g*sideGroup+j < len(sides) {
				want = sides[g*sideGroup+j]
			}
			if int(sec[4+2*j]) != want[0] || int(sec[5+2*j]) != want[1] {
				return damagedREL("side sector %d table entry %d", k, j)
			}
		}
		lo := k * sideData
		cnt := min(sideData, len(data)-lo)
		for j := 0; j < sideData; j++ {
			var want [2]int
			if j < cnt {
				want = data[lo+j]
			}
			if int(sec[sideFirst+2*j]) != want[0] || int(sec[sideFirst+2*j+1]) != want[1] {
				return damagedREL("side sector %d data pair %d", k, j)
			}
		}
		if k+1 < len(sides) {
			if int(sec[0]) != sides[k+1][0] || int(sec[1]) != sides[k+1][1] {
				return damagedREL("side sector %d link", k)
			}
		} else if sec[0] != 0 || int(sec[1]) != sideFirst+2*cnt-1 {
			return damagedREL("last side sector end %d/%d", sec[0], sec[1])
		}
	}
	return nil
}

// CheckREL reports whether the relative file at entry i is consistent.
func (im *Image) CheckREL(i int) error { return im.checkREL(i) }
