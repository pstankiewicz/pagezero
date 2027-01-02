package disk

import (
	"bytes"
	"fmt"
	"math/bits"
	"strconv"
)

// Image is a disk image (.d64, .d71 or .d81) that can be read and edited in
// place: directory, BAM and file chains follow the rules of the DOS of the
// drive. Every link is validated; a damaged image gives an error, never a
// panic or an endless loop. An Image is not safe for concurrent use.
type Image struct {
	g        *geometry
	data     []byte
	errInfo  bool
	hdrT     int // track of the header sector (18, or 40 on a 1581)
	hdrS     int
	lo, hi   int // tracks the BAM covers (all tracks, or those of a partition)
	readOnly bool
	depth    int // partition nesting
	inter    int // file interleave for the next allocations; 0 is the default
}

// Info about the layout of the image.

// Format of the image.
func (im *Image) Format() Format { return im.g.format }

// Tracks is the number of tracks.
func (im *Image) Tracks() int { return im.g.tracks }

// HasErrorInfo reports whether error bytes follow the sectors.
func (im *Image) HasErrorInfo() bool { return im.errInfo }

// ReadOnly reports whether the image cannot be changed (a partition view).
func (im *Image) ReadOnly() bool { return im.readOnly }

// Bytes is the image; it is the working copy, not a copy of it.
func (im *Image) Bytes() []byte { return im.data }

// Sectors is the number of sectors of the image.
func (im *Image) Sectors() int { return im.g.sectors }

// SectorsOn is the number of sectors of a track (0 when there is none).
func (im *Image) SectorsOn(track int) int { return im.g.spt(track) }

const (
	maxImage    = SizeD81 + 3200
	maxDirDepth = 8
)

// Open takes an image of the three formats, with or without error bytes. The
// Image keeps the slice and edits it.
func Open(data []byte) (*Image, error) {
	f, tracks, ei, ok := detect(len(data))
	if !ok {
		return nil, fmt.Errorf("%w: %d bytes is not a .d64, .d71 or .d81 image size", ErrBadImage, len(data))
	}
	im := &Image{g: newGeometry(f, tracks), data: data, errInfo: ei, hdrT: 18, hdrS: 0, lo: 1, hi: tracks}
	if f == D81 {
		im.hdrT = 40
	}
	if err := im.checkHeader(); err != nil {
		return nil, err
	}
	return im, nil
}

// checkHeader makes sure the sectors the BAM lives in exist.
func (im *Image) checkHeader() error {
	need := [][2]int{{im.hdrT, im.hdrS}}
	switch im.g.format {
	case D71:
		need = append(need, [2]int{53, 0})
	case D81:
		need = append(need, [2]int{im.hdrT, im.hdrS + 1}, [2]int{im.hdrT, im.hdrS + 2})
	}
	for _, n := range need {
		if !im.g.valid(n[0], n[1]) {
			return damaged("no sector %d/%d", n[0], n[1])
		}
	}
	return nil
}

func (im *Image) sector(t, s int) []byte {
	if !im.g.valid(t, s) {
		return nil
	}
	o := im.g.offset(t, s)
	return im.data[o : o+256 : o+256]
}

func (im *Image) header() []byte { return im.sector(im.hdrT, im.hdrS) }

// Where the name, the ID and the DOS type are in the header sector.
func (im *Image) nameOff() (name, id, dos int) {
	if im.g.format == D81 {
		return 0x04, 0x16, 0x19
	}
	return 0x90, 0xA2, 0xA5
}

// Name is the disk name (PETSCII, without the $A0 padding).
func (im *Image) Name() []byte {
	n, _, _ := im.nameOff()
	return trimPad(im.header()[n : n+16])
}

// ID is the disk ID (two bytes, PETSCII).
func (im *Image) ID() []byte {
	_, i, _ := im.nameOff()
	return trimPad(im.header()[i : i+2])
}

// DOSType is the DOS version bytes, "2A" on a 1541 and 1571, "3D" on a 1581.
func (im *Image) DOSType() []byte {
	_, _, d := im.nameOff()
	return trimPad(im.header()[d : d+2])
}

// SetName changes the disk name (PETSCII bytes, 1 to 16).
func (im *Image) SetName(name []byte) error {
	if im.readOnly {
		return ErrReadOnly
	}
	if err := checkRawName(name); err != nil {
		return err
	}
	n, _, _ := im.nameOff()
	padName(im.header()[n:n+16], name)
	return nil
}

// SetID changes the disk ID (two PETSCII bytes). The 1581 keeps it in the BAM
// sectors as well.
func (im *Image) SetID(id []byte) error {
	if im.readOnly {
		return ErrReadOnly
	}
	if len(id) != MaxIDLen {
		return ErrIDLength
	}
	_, i, _ := im.nameOff()
	copy(im.header()[i:], id)
	if im.g.format == D81 {
		for k := 1; k <= 2; k++ {
			copy(im.sector(im.hdrT, im.hdrS+k)[4:], id)
		}
	}
	return nil
}

func checkRawName(n []byte) error {
	switch {
	case len(n) == 0:
		return ErrEmptyName
	case len(n) > MaxNameLen:
		return ErrNameLength
	}
	return nil
}

// ---- BAM ----

// bamLoc gives the index in the image of the free count of a track, of its
// bitmap and the length of the bitmap in bytes. The track must exist.
func (im *Image) bamLoc(t int) (cnt, bm, n int) {
	g := im.g
	switch g.format {
	case D81:
		sec, first := im.hdrS+1, 1
		if t > 40 {
			sec, first = im.hdrS+2, 41
		}
		cnt = g.offset(im.hdrT, sec) + 0x10 + (t-first)*6
		return cnt, cnt + 1, 5
	case D71:
		if t > 35 {
			return g.offset(18, 0) + 0xDD + (t - 36), g.offset(53, 0) + (t-36)*3, 3
		}
	}
	base := g.offset(18, 0)
	if t > 35 {
		cnt = base + bamExtOffset + (t-36)*4
	} else {
		cnt = base + 4 + (t-1)*4
	}
	return cnt, cnt + 1, 3
}

func (im *Image) isFree(t, s int) bool {
	_, bm, _ := im.bamLoc(t)
	return im.data[bm+s/8]&(1<<(s%8)) != 0
}

// freeIn counts the free sectors of a track from its bitmap.
func (im *Image) freeIn(t int) int {
	n := im.g.spt(t)
	if n == 0 {
		return 0
	}
	_, bm, _ := im.bamLoc(t)
	c := 0
	for s := 0; s < n; s += 8 {
		b := im.data[bm+s/8]
		if n-s < 8 {
			b &= 1<<(n-s) - 1
		}
		c += bits.OnesCount8(b)
	}
	return c
}

// setFree marks a sector free or used and updates the count of its track.
func (im *Image) setFree(t, s int, free bool) {
	cnt, bm, _ := im.bamLoc(t)
	if free {
		im.data[bm+s/8] |= 1 << (s % 8)
	} else {
		im.data[bm+s/8] &^= 1 << (s % 8)
	}
	im.data[cnt] = byte(im.freeIn(t))
}

// isFileTrack tells the tracks files may use: not the ones of the BAM and the
// directory.
func (im *Image) isFileTrack(t int) bool {
	if t < 1 || t > im.g.tracks {
		return false
	}
	switch im.g.format {
	case D71:
		return t != 18 && t != 53
	}
	return t != im.hdrT
}

// FreeBlocks counts the free sectors the way the DOS lists them: the tracks
// of the directory are not counted.
func (im *Image) FreeBlocks() int {
	n := 0
	for t := im.lo; t <= im.hi; t++ {
		if im.isFileTrack(t) {
			n += im.freeIn(t)
		}
	}
	return n
}

// Capacity is the number of sectors files can use on an empty disk.
func (im *Image) Capacity() int {
	n := 0
	for t := im.lo; t <= im.hi; t++ {
		if im.isFileTrack(t) {
			n += im.g.spt(t)
		}
	}
	return n
}

// TrackInfo describes one track in the BAM view.
type TrackInfo struct {
	Track   int
	Free    int
	Used    []bool // per sector
	Reserve bool   // a track of the directory, not used for files
}

// BAM lists the tracks the BAM covers with their sectors.
func (im *Image) BAM() []TrackInfo {
	out := make([]TrackInfo, 0, im.hi-im.lo+1)
	for t := im.lo; t <= im.hi; t++ {
		n := im.g.spt(t)
		ti := TrackInfo{Track: t, Used: make([]bool, n), Reserve: !im.isFileTrack(t)}
		for s := 0; s < n; s++ {
			ti.Used[s] = !im.isFree(t, s)
		}
		ti.Free = im.freeIn(t)
		out = append(out, ti)
	}
	return out
}

// Sector owners in Usage.
const (
	OwnerNone   = 0  // free
	OwnerSystem = -1 // header, BAM, directory
	OwnerOrphan = -2 // used in the BAM and owned by no file
)

// Usage tells for every sector of each track (indexed like BAM) who owns it:
// OwnerNone, OwnerSystem, OwnerOrphan or the entry index + 1.
func (im *Image) Usage() [][]int {
	owner := make([][]int, im.hi-im.lo+1)
	for t := im.lo; t <= im.hi; t++ {
		row := make([]int, im.g.spt(t))
		for s := range row {
			if !im.isFree(t, s) {
				row[s] = OwnerOrphan
			}
		}
		owner[t-im.lo] = row
	}
	set := func(t, s, v int) {
		if t >= im.lo && t <= im.hi && im.g.valid(t, s) {
			owner[t-im.lo][s] = v
		}
	}
	set(im.hdrT, im.hdrS, OwnerSystem)
	switch im.g.format {
	case D71:
		for s := 0; s < im.g.spt(53); s++ {
			set(53, s, OwnerSystem)
		}
	case D81:
		set(im.hdrT, im.hdrS+1, OwnerSystem)
		set(im.hdrT, im.hdrS+2, OwnerSystem)
	}
	secs, _ := im.dirSectors()
	for _, ts := range secs {
		set(ts[0], ts[1], OwnerSystem)
	}
	ents, _ := im.Entries()
	for i, e := range ents {
		if e.Type == CBM && e.Closed && im.g.format == D81 {
			for t := e.Track; t < e.Track+e.Blocks/40 && t <= im.g.tracks; t++ {
				for s := 0; s < im.g.spt(t); s++ {
					set(t, s, i+1)
				}
			}
			continue
		}
		if e.Type == CBM || !e.Closed {
			continue
		}
		im.walk(e.Track, e.Sector, func(t, s int) bool { set(t, s, i+1); return true })
		if e.Type == REL {
			if raw := im.slotRaw(i); raw != nil {
				im.walk(int(raw[21]), int(raw[22]), func(t, s int) bool { set(t, s, i+1); return true })
			}
		}
	}
	return owner
}

// walk follows a sector chain, calling f for each sector, until the chain
// ends, f returns false, a link is bad or the chain loops. It reports why it
// stopped: nil at the natural end.
func (im *Image) walk(t, s int, f func(t, s int) bool) error {
	seen := make([]bool, im.g.sectors)
	for n := 0; ; n++ {
		if !im.g.valid(t, s) {
			return damaged("bad sector link %d/%d", t, s)
		}
		idx := im.g.start[t] + s
		if seen[idx] {
			return damaged("sector chain loops at %d/%d", t, s)
		}
		seen[idx] = true
		if !f(t, s) {
			return nil
		}
		sec := im.sector(t, s)
		if sec[0] == 0 {
			return nil
		}
		t, s = int(sec[0]), int(sec[1])
	}
}

// ---- directory ----

// slotRef is the place of a directory entry: sector and entry number.
type slotRef struct{ t, s, e int }

func (im *Image) dirStart() (t, s int) {
	h := im.header()
	return int(h[0]), int(h[1])
}

// dirSectors follows the directory chain. On damage it returns what it found
// and an error.
func (im *Image) dirSectors() ([][2]int, error) {
	t, s := im.dirStart()
	if t == 0 {
		return nil, nil
	}
	var out [][2]int
	err := im.walk(t, s, func(t, s int) bool {
		out = append(out, [2]int{t, s})
		return true
	})
	return out, err
}

// usedSlots lists the slots of the directory that hold an entry.
func (im *Image) usedSlots() ([]slotRef, error) {
	secs, err := im.dirSectors()
	var out []slotRef
	for _, ts := range secs {
		sec := im.sector(ts[0], ts[1])
		for e := 0; e < 8; e++ {
			if sec[e*32+2] != 0 {
				out = append(out, slotRef{ts[0], ts[1], e})
			}
		}
	}
	return out, err
}

func (im *Image) raw(sl slotRef) []byte {
	sec := im.sector(sl.t, sl.s)
	return sec[sl.e*32 : sl.e*32+32 : sl.e*32+32]
}

// slotRaw returns the 32 raw bytes of entry i, nil when out of range.
func (im *Image) slotRaw(i int) []byte {
	sl, _ := im.usedSlots()
	if i < 0 || i >= len(sl) {
		return nil
	}
	return im.raw(sl[i])
}

func parseEntry(raw []byte, idx int) Entry {
	typ := raw[2]
	return Entry{
		Name: trimPad(raw[5:21]), Type: FileType(typ & 7), Closed: typ&0x80 != 0, Locked: typ&0x40 != 0,
		Track: int(raw[3]), Sector: int(raw[4]), Blocks: int(raw[30]) | int(raw[31])<<8, Index: idx,
	}
}

// Entries lists the directory in order. A damaged directory gives the
// entries found before the damage and an error.
func (im *Image) Entries() ([]Entry, error) {
	sl, err := im.usedSlots()
	out := make([]Entry, len(sl))
	for i, s := range sl {
		out[i] = parseEntry(im.raw(s), i)
	}
	return out, err
}

// IsSeparator tells a directory line that is no file: a closed DEL entry
// that points to no block (track 0), as used to draw lines in a directory.
func (e Entry) IsSeparator() bool { return e.Closed && e.Type == DEL && e.Track == 0 }

// ReadFile returns the data of entry i (the bytes of the chain, without the
// links). A damaged chain is an error.
func (im *Image) ReadFile(i int) ([]byte, error) {
	sl, _ := im.usedSlots()
	if i < 0 || i >= len(sl) {
		return nil, ErrNoEntry
	}
	e := parseEntry(im.raw(sl[i]), i)
	return im.readEntry(e)
}

func (im *Image) readEntry(e Entry) ([]byte, error) {
	if e.Type == CBM {
		return nil, ErrPartition
	}
	if e.IsSeparator() || e.Track == 0 {
		return nil, nil
	}
	var out []byte
	last := false
	err := im.walk(e.Track, e.Sector, func(t, s int) bool {
		sec := im.sector(t, s)
		if sec[0] == 0 {
			n := int(sec[1])
			if n < 1 {
				return false
			}
			out = append(out, sec[2:n+1]...)
			last = true
			return false
		}
		out = append(out, sec[2:]...)
		return true
	})
	if err != nil {
		return nil, err
	}
	if !last {
		return nil, damaged("bad length in the last sector")
	}
	return out, nil
}

// Partition opens the sub-directory (1581 partition) an entry of type CBM
// stands for. The result is read only.
func (im *Image) Partition(i int) (*Image, error) {
	sl, _ := im.usedSlots()
	if i < 0 || i >= len(sl) {
		return nil, ErrNoEntry
	}
	e := parseEntry(im.raw(sl[i]), i)
	if im.g.format != D81 || e.Type != CBM {
		return nil, fmt.Errorf("disk: entry %d is not a partition", i)
	}
	if im.depth >= maxDirDepth {
		return nil, damaged("partitions nested too deep")
	}
	if !im.g.valid(e.Track, e.Sector) {
		return nil, damaged("bad partition start %d/%d", e.Track, e.Sector)
	}
	n := e.Blocks / 40
	if n < 1 {
		return nil, damaged("bad partition size")
	}
	p := &Image{g: im.g, data: im.data, errInfo: im.errInfo, hdrT: e.Track, hdrS: e.Sector,
		lo: e.Track, hi: min(e.Track+n-1, im.g.tracks), readOnly: true, depth: im.depth + 1}
	if err := p.checkHeader(); err != nil {
		return nil, err
	}
	return p, nil
}

// ---- allocation ----

// interleave of file data and of the directory.
func (im *Image) fileInterleave() int {
	if im.inter > 0 {
		return im.inter
	}
	if im.g.format == D81 {
		return 1
	}
	return fileInter
}

func (im *Image) dirInterleave() int {
	if im.g.format == D81 {
		return 1
	}
	return dirInter
}

// side gives the tracks (lo..hi) and the directory track of the side of the
// disk a track is on.
func (im *Image) side(t int) (lo, hi, d int) {
	switch im.g.format {
	case D71:
		if t > 35 {
			return 36, 70, 53
		}
		return 1, 35, 18
	case D81:
		return 1, 80, im.hdrT
	}
	return 1, im.g.tracks, 18
}

func (im *Image) sides() []int {
	if im.g.format == D71 {
		return []int{1, 36}
	}
	return []int{1}
}

// findFree returns the first free sector at or after want on the track,
// wrapping around; false when the track is full.
func (im *Image) findFree(t, want int) (int, bool) {
	n := im.g.spt(t)
	if n == 0 {
		return 0, false
	}
	for i := 0; i < n; i++ {
		s := (want + i) % n
		if im.isFree(t, s) {
			return s, true
		}
	}
	return 0, false
}

// firstFreeOn picks a start next to the directory of one side.
func (im *Image) firstFreeOn(side int) (t, s int, ok bool) {
	lo, hi, d := im.side(side)
	for k := 1; k <= hi-lo+1; k++ {
		for _, c := range [2]int{d - k, d + k} {
			if c >= lo && c <= hi && im.isFileTrack(c) && im.freeIn(c) > 0 {
				s, ok = im.findFree(c, 0)
				return c, s, ok
			}
		}
	}
	return 0, 0, false
}

// nextTrack gives the track after a full one: away from the directory
// track and back to the other side of it (see the 1541 DOS).
func (im *Image) nextTrack(t int) int {
	lo, hi, d := im.side(t)
	switch {
	case t < d && t > lo:
		return t - 1
	case t == lo:
		return d + 1
	case t < hi:
		return t + 1
	}
	return d - 1
}

// anyFree finds a free file sector anywhere (the last resort).
func (im *Image) anyFree() (t, s int, ok bool) {
	for t = im.lo; t <= im.hi; t++ {
		if im.isFileTrack(t) {
			if s, ok = im.findFree(t, 0); ok {
				return t, s, true
			}
		}
	}
	return 0, 0, false
}

// allocFirst takes the first sector of a new file.
func (im *Image) allocFirst() (t, s int, ok bool) {
	for _, sd := range im.sides() {
		if t, s, ok = im.firstFreeOn(sd); ok {
			break
		}
	}
	if !ok {
		if t, s, ok = im.anyFree(); !ok {
			return 0, 0, false
		}
	}
	im.setFree(t, s, false)
	return t, s, true
}

// allocNext takes the sector after (t, s) in a file chain.
func (im *Image) allocNext(t, s int) (nt, ns int, ok bool) {
	inter := im.fileInterleave()
	if im.freeIn(t) > 0 {
		if ns, ok = im.findFree(t, interleaved(s, inter, im.g.spt(t))); ok {
			im.setFree(t, ns, false)
			return t, ns, true
		}
	}
	_, hi, _ := im.side(t)
	lo, _, d := im.side(t)
	nt = t
	for i := 0; i < 2*(hi-lo+1); i++ {
		nt = im.nextTrack(nt)
		if nt == d || nt < 1 || nt > im.g.tracks || im.freeIn(nt) == 0 {
			continue
		}
		if ns, ok = im.findFree(nt, interleaved(s, inter, im.g.spt(nt))); ok {
			im.setFree(nt, ns, false)
			return nt, ns, true
		}
	}
	if im.g.format == D71 {
		other := 1
		if t <= 35 {
			other = 36
		}
		if nt, ns, ok = im.firstFreeOn(other); ok {
			im.setFree(nt, ns, false)
			return nt, ns, true
		}
	}
	if nt, ns, ok = im.anyFree(); ok {
		im.setFree(nt, ns, false)
		return nt, ns, true
	}
	return 0, 0, false
}

func blocksOf(n int) int {
	if n == 0 {
		return 1
	}
	return (n + blockPayload - 1) / blockPayload
}

// writeChain stores data in a new chain; the free space must be checked.
func (im *Image) writeChain(data []byte) (t, s, blocks int, err error) {
	nb := blocksOf(len(data))
	t, s, ok := im.allocFirst()
	if !ok {
		return 0, 0, 0, ErrDiskFull
	}
	ft, fs := t, s
	pos := 0
	for b := 0; b < nb; b++ {
		sec := im.sector(t, s)
		chunk := data[pos:min(pos+blockPayload, len(data))]
		pos += len(chunk)
		for i := range sec {
			sec[i] = 0
		}
		copy(sec[2:], chunk)
		if b == nb-1 {
			sec[0], sec[1] = 0, byte(len(chunk)+1)
			break
		}
		nt, ns, ok := im.allocNext(t, s)
		if !ok {
			return 0, 0, 0, ErrDiskFull
		}
		sec[0], sec[1] = byte(nt), byte(ns)
		t, s = nt, ns
	}
	return ft, fs, nb, nil
}

// freeChain gives the sectors of a chain back to the BAM. Only sectors of
// file tracks are freed, so a damaged link cannot free the directory.
func (im *Image) freeChain(t, s int) {
	if t == 0 {
		return
	}
	_ = im.walk(t, s, func(t, s int) bool {
		if im.isFileTrack(t) {
			im.setFree(t, s, true)
		}
		return true
	})
}

// newDirSector appends a sector to the directory.
func (im *Image) newDirSector(last [2]int) (slotRef, error) {
	d := im.hdrT
	if last[0] == 0 {
		return slotRef{}, ErrDirFull
	}
	// The sectors of the header and the BAM are never free, so the search
	// cannot hand them out.
	s, ok := im.findFree(d, interleaved(last[1], im.dirInterleave(), im.g.spt(d)))
	if !ok {
		return slotRef{}, ErrDirFull
	}
	im.setFree(d, s, false)
	sec := im.sector(d, s)
	for i := range sec {
		sec[i] = 0
	}
	sec[1] = 0xFF
	prev := im.sector(last[0], last[1])
	prev[0], prev[1] = byte(d), byte(s)
	return slotRef{d, s, 0}, nil
}

// freeSlot finds an unused directory slot or makes one.
func (im *Image) freeSlot() (slotRef, error) {
	secs, err := im.dirSectors()
	if err != nil {
		return slotRef{}, err
	}
	for _, ts := range secs {
		sec := im.sector(ts[0], ts[1])
		for e := 0; e < 8; e++ {
			if sec[e*32+2] == 0 {
				return slotRef{ts[0], ts[1], e}, nil
			}
		}
	}
	if len(secs) == 0 {
		return slotRef{}, ErrDirFull
	}
	return im.newDirSector(secs[len(secs)-1])
}

// MaxDirEntries is the number of entries the directory of the format holds.
func (im *Image) MaxDirEntries() int {
	if im.g.format == D81 {
		return 37 * 8
	}
	return MaxEntries
}

// ---- editing ----

func (im *Image) writable() error {
	if im.readOnly {
		return ErrReadOnly
	}
	return nil
}

func (im *Image) nameTaken(name []byte, except int) bool {
	ents, _ := im.Entries()
	for _, e := range ents {
		if e.Index != except && !e.IsSeparator() && bytes.Equal(e.Name, name) {
			return true
		}
	}
	return false
}

// AddFile stores a file and returns the index of its entry. name is PETSCII
// (see FileName for a conversion from ASCII).
func (im *Image) AddFile(name []byte, typ FileType, data []byte) (int, error) {
	if err := im.writable(); err != nil {
		return 0, err
	}
	if err := checkRawName(name); err != nil {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("file name %q: %v", ASCII(name), err), err: err}
	}
	if typ > USR {
		return 0, fmt.Errorf("file type %v cannot be written", typ)
	}
	if im.nameTaken(name, -1) {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("%v %q", ErrDuplicate, ASCII(name)), err: ErrDuplicate}
	}
	if blocksOf(len(data)) > im.FreeBlocks() {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("%q: %v", ASCII(name), ErrDiskFull), err: ErrDiskFull}
	}
	sl, err := im.freeSlot()
	if err != nil {
		return 0, err
	}
	t, s, nb, err := im.writeChain(data)
	if err != nil {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("%q: %v", ASCII(name), err), err: err}
	}
	im.fillSlot(sl, 0x80|byte(typ), name, t, s, nb)
	return im.indexOf(sl), nil
}

func (im *Image) fillSlot(sl slotRef, typ byte, name []byte, t, s, blocks int) {
	raw := im.raw(sl)
	link0, link1 := raw[0], raw[1]
	for i := range raw {
		raw[i] = 0
	}
	if sl.e == 0 {
		raw[0], raw[1] = link0, link1
	}
	raw[2] = typ
	raw[3], raw[4] = byte(t), byte(s)
	padName(raw[5:21], name)
	raw[30], raw[31] = byte(blocks), byte(blocks>>8)
}

func (im *Image) indexOf(sl slotRef) int {
	all, _ := im.usedSlots()
	for i, s := range all {
		if s == sl {
			return i
		}
	}
	return -1
}

// AddSeparator inserts a directory line that is no file (a closed DEL entry
// without blocks) and returns its index.
func (im *Image) AddSeparator(name []byte) (int, error) {
	if err := im.writable(); err != nil {
		return 0, err
	}
	if err := checkRawName(name); err != nil {
		return 0, err
	}
	sl, err := im.freeSlot()
	if err != nil {
		return 0, err
	}
	im.fillSlot(sl, 0x80|byte(DEL), name, 0, 0, 0)
	return im.indexOf(sl), nil
}

func (im *Image) entrySlot(i int) (slotRef, error) {
	sl, err := im.usedSlots()
	if i < 0 || i >= len(sl) {
		if err != nil {
			return slotRef{}, err
		}
		return slotRef{}, ErrNoEntry
	}
	return sl[i], nil
}

// Delete removes entry i and frees its blocks.
func (im *Image) Delete(i int) error {
	if err := im.writable(); err != nil {
		return err
	}
	sl, err := im.entrySlot(i)
	if err != nil {
		return err
	}
	raw := im.raw(sl)
	e := parseEntry(raw, i)
	if e.Type == CBM {
		return ErrPartition
	}
	raw[2] = 0
	if e.Track != 0 {
		im.freeChain(e.Track, e.Sector)
	}
	if e.Type == REL && raw[21] != 0 {
		im.freeChain(int(raw[21]), int(raw[22]))
	}
	return nil
}

// Rename changes the name of entry i (PETSCII). A separator may be renamed
// to anything; a file may not take the name of another file.
func (im *Image) Rename(i int, name []byte) error {
	if err := im.writable(); err != nil {
		return err
	}
	if err := checkRawName(name); err != nil {
		return err
	}
	sl, err := im.entrySlot(i)
	if err != nil {
		return err
	}
	e := parseEntry(im.raw(sl), i)
	if e.Type == CBM {
		return ErrPartition
	}
	if !e.IsSeparator() && im.nameTaken(name, i) {
		return &nameError{name: ASCII(name), msg: fmt.Sprintf("%v %q", ErrDuplicate, ASCII(name)), err: ErrDuplicate}
	}
	padName(im.raw(sl)[5:21], name)
	return nil
}

// SetType changes the type of a file (PRG, SEQ, USR or DEL), keeping the
// closed and locked flags.
func (im *Image) SetType(i int, typ FileType) error {
	if err := im.writable(); err != nil {
		return err
	}
	if typ > USR {
		return fmt.Errorf("file type %v cannot be set", typ)
	}
	sl, err := im.entrySlot(i)
	if err != nil {
		return err
	}
	raw := im.raw(sl)
	if FileType(raw[2]&7) >= REL {
		return ErrPartition
	}
	raw[2] = raw[2]&^7 | byte(typ)
	return nil
}

// SetLocked sets or clears the lock flag of entry i.
func (im *Image) SetLocked(i int, locked bool) error {
	if err := im.writable(); err != nil {
		return err
	}
	sl, err := im.entrySlot(i)
	if err != nil {
		return err
	}
	raw := im.raw(sl)
	if locked {
		raw[2] |= 0x40
	} else {
		raw[2] &^= 0x40
	}
	return nil
}

// Move takes entry from out of the directory and puts it at index to.
func (im *Image) Move(from, to int) error {
	if err := im.writable(); err != nil {
		return err
	}
	sl, err := im.usedSlots()
	if err != nil {
		return err
	}
	if from < 0 || from >= len(sl) || to < 0 || to >= len(sl) {
		return ErrNoEntry
	}
	if from == to {
		return nil
	}
	recs := make([][]byte, len(sl))
	for i, s := range sl {
		recs[i] = append([]byte(nil), im.raw(s)[2:]...)
	}
	r := recs[from]
	recs = append(recs[:from], recs[from+1:]...)
	recs = append(recs[:to], append([][]byte{r}, recs[to:]...)...)
	for i, s := range sl {
		copy(im.raw(s)[2:], recs[i])
	}
	return nil
}

// ---- creating ----

// Create makes an empty image. Name and ID are ASCII (see DiskName and DiskID);
// Tracks is 0 or the track count of the format.
func Create(f Format, o Options) (*Image, error) {
	o.Format = f
	if o.Tracks == 0 {
		o.Tracks = f.DefaultTracks()
	}
	if !f.ValidTracks(o.Tracks) {
		if f == D64 {
			return nil, ErrBadTracks
		}
		n := strconv.Itoa(f.DefaultTracks())
		return nil, &nameError{name: n, msg: fmt.Sprintf("tracks must be %s for a %s image", n, f.Ext()), err: ErrBadTracks}
	}
	name, err := DiskName(o.Name)
	if err != nil {
		return nil, fmt.Errorf("disk name: %w", err)
	}
	id := o.ID
	if id == "" {
		id = "00"
	}
	idb, err := DiskID(id)
	if err != nil {
		return nil, fmt.Errorf("disk ID: %w", err)
	}
	if len(idb) != MaxIDLen {
		return nil, ErrIDLength
	}
	var data []byte
	if f == D64 {
		w, err := newWriter(o)
		if err != nil {
			return nil, err
		}
		if data, err = w.image(); err != nil {
			return nil, err
		}
	} else {
		data = make([]byte, newGeometry(f, o.Tracks).sectors*256)
	}
	im := &Image{g: newGeometry(f, o.Tracks), data: data, hdrT: 18, lo: 1, hi: o.Tracks}
	if f == D81 {
		im.hdrT = 40
	}
	switch f {
	case D71:
		im.initD71(name, idb)
	case D81:
		im.initD81(name, idb)
	}
	if o.ErrorInfo {
		ei := make([]byte, im.g.sectors)
		for i := range ei {
			ei[i] = 1
		}
		im.data = append(im.data, ei...)
		im.errInfo = true
	}
	return im, nil
}

func (im *Image) freeAll() {
	for t := 1; t <= im.g.tracks; t++ {
		for s := 0; s < im.g.spt(t); s++ {
			im.setFree(t, s, true)
		}
	}
}

func (im *Image) initD71(name, id []byte) {
	im.freeAll()
	h := im.sector(18, 0)
	h[0], h[1], h[2], h[3] = 18, 1, 'A', 0x80
	padName(h[0x90:0xA0], name)
	h[0xA0], h[0xA1] = 0xA0, 0xA0
	h[0xA2], h[0xA3], h[0xA4] = id[0], id[1], 0xA0
	h[0xA5], h[0xA6] = '2', 'A'
	for i := 0xA7; i <= 0xAA; i++ {
		h[i] = 0xA0
	}
	im.setFree(18, 0, false)
	im.setFree(18, 1, false)
	for s := 0; s < im.g.spt(53); s++ {
		im.setFree(53, s, false)
	}
	d := im.sector(18, 1)
	d[0], d[1] = 0, 0xFF
}

func (im *Image) initD81(name, id []byte) {
	im.freeAll()
	im.initD81Header(name, id)
}

// initD81Header writes the header, the two BAM sectors and the first
// directory sector at (hdrT, hdrS) and marks them used. It is the layout of
// the root of a 1581 and of a partition.
func (im *Image) initD81Header(name, id []byte) {
	t, s0 := im.hdrT, im.hdrS
	h := im.sector(t, s0)
	for i := range h {
		h[i] = 0
	}
	h[0], h[1], h[2] = byte(t), byte(s0+3), 'D'
	padName(h[4:20], name)
	h[0x14], h[0x15] = 0xA0, 0xA0
	h[0x16], h[0x17], h[0x18] = id[0], id[1], 0xA0
	h[0x19], h[0x1A], h[0x1B], h[0x1C] = '3', 'D', 0xA0, 0xA0
	for k := 1; k <= 2; k++ {
		b := im.sector(t, s0+k)
		b[2], b[3], b[4], b[5], b[6] = 'D', 0xBB, id[0], id[1], 0xC0
		if k == 1 {
			b[0], b[1] = byte(t), byte(s0+2)
		} else {
			b[1] = 0xFF
		}
	}
	for s := 0; s <= 3; s++ {
		im.setFree(t, s0+s, false)
	}
	d := im.sector(t, s0+3)
	for i := range d {
		d[i] = 0
	}
	d[0], d[1] = 0, 0xFF
}

// Check reports problems of the image: BAM counts that differ from the
// bitmaps, sectors used by two files, chains that do not end. It reads the
// whole directory and every chain once.
func (im *Image) Check() []error {
	var errs []error
	ents, err := im.Entries()
	if err != nil {
		errs = append(errs, err)
	}
	seen := make([]int, im.g.sectors)
	for i, e := range ents {
		if e.Type == CBM || e.Track == 0 {
			continue
		}
		if _, err := im.readEntry(e); err != nil {
			errs = append(errs, fmt.Errorf("file %q: %w", e.ASCIIName(), err))
			continue
		}
		if e.Type == REL && e.Closed {
			if err := im.checkREL(i); err != nil {
				errs = append(errs, fmt.Errorf("file %q: %w", e.ASCIIName(), err))
			}
		}
		_ = im.walk(e.Track, e.Sector, func(t, s int) bool {
			idx := im.g.start[t] + s
			if seen[idx] != 0 {
				errs = append(errs, fmt.Errorf("file %q: sector %d/%d is also used by entry %d", e.ASCIIName(), t, s, seen[idx]-1))
				return false
			}
			seen[idx] = i + 1
			return true
		})
	}
	for t := im.lo; t <= im.hi; t++ {
		cnt, _, _ := im.bamLoc(t)
		if int(im.data[cnt]) != im.freeIn(t) && im.isFileTrack(t) {
			errs = append(errs, fmt.Errorf("track %d: the BAM counts %d free sectors, the bitmap has %d", t, im.data[cnt], im.freeIn(t)))
		}
	}
	return errs
}
