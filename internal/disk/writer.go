package disk

import (
	"bytes"
	"errors"
	"fmt"
)

// Options describes a new disk.
type Options struct {
	Name      string // disk name, up to 16 characters
	ID        string // two characters; empty means "00"
	Tracks    int    // 35 (default) or 40 for a .d64; 70 for a .d71; 80 for a .d81
	Format    Format // D64 (default), D71 or D81
	ErrorInfo bool   // append the error bytes (all "no error")
	// Interleave is the default sector interleave of file chains; 0 is the
	// DOS default (10 on a .d64 and .d71, 1 on a .d81). See MaxInterleave.
	Interleave int
}

type file struct {
	name  []byte
	typ   FileType
	data  []byte
	inter int // 0: the disk's interleave
}

// ErrBadInterleave is a sector interleave outside 1 .. MaxInterleave.
var ErrBadInterleave = errors.New("interleave out of range")

// MaxInterleave is the largest sector interleave the format takes: one less
// than the sectors of its shortest track (16 on a .d64 and .d71, whose outer
// tracks hold 17; 39 on a .d81). A larger step would wrap past the track end
// onto the sector it started from.
func MaxInterleave(f Format) int {
	if f == D81 {
		return 39
	}
	return 16
}

// checkInterleave accepts 0 (the default) and 1 .. MaxInterleave.
func checkInterleave(f Format, n int) error {
	if n < 0 || n > MaxInterleave(f) {
		return fmt.Errorf("%w: %d (1 to %d)", ErrBadInterleave, n, MaxInterleave(f))
	}
	return nil
}

// Writer collects files and lays them out on a disk image.
type Writer struct {
	format  Format
	errInfo bool
	opts    Options
	tracks  int
	name    []byte
	id      []byte
	files   []file
}

// New starts a disk. The format is Options.Format (a .d64 when empty).
func New(o Options) (*Writer, error) {
	if o.Format == 0 {
		o.Format = D64
	}
	if err := checkInterleave(o.Format, o.Interleave); err != nil {
		return nil, err
	}
	if o.Format != D64 {
		if o.Tracks == 0 {
			o.Tracks = o.Format.DefaultTracks()
		}
		im, err := Create(o.Format, o) // validates tracks, name and ID
		if err != nil {
			return nil, err
		}
		return &Writer{format: o.Format, errInfo: o.ErrorInfo, opts: o, tracks: o.Tracks, name: im.Name(), id: im.ID()}, nil
	}
	w, err := newWriter(o)
	if err != nil {
		return nil, err
	}
	w.errInfo = o.ErrorInfo
	w.opts = o
	return w, nil
}

// newWriter is the writer of a .d64.
func newWriter(o Options) (*Writer, error) {
	w := &Writer{format: D64, tracks: o.Tracks}
	if w.tracks == 0 {
		w.tracks = Tracks35
	}
	if w.tracks != Tracks35 && w.tracks != Tracks40 {
		return nil, ErrBadTracks
	}
	var err error
	if w.name, err = DiskName(o.Name); err != nil {
		return nil, fmt.Errorf("disk name: %w", err)
	}
	id := o.ID
	if id == "" {
		id = "00"
	}
	if w.id, err = DiskID(id); err != nil {
		return nil, fmt.Errorf("disk ID: %w", err)
	}
	if len(w.id) != MaxIDLen {
		return nil, ErrIDLength
	}
	return w, nil
}

// Capacity returns the number of blocks available to files (track 18 is not
// used for file data).
func (w *Writer) Capacity() int {
	if w.format != D64 {
		if im, err := Create(w.format, w.opts); err == nil {
			return im.Capacity()
		}
		return 0
	}
	n := 0
	for t := 1; t <= w.tracks; t++ {
		if t != dirTrack {
			n += SectorsPerTrack(t)
		}
	}
	return n
}

func blocksFor(n int) int {
	if n == 0 {
		return 1
	}
	return (n + blockPayload - 1) / blockPayload
}

// Add appends a file. The data is copied when the image is made, not now, so
// the caller must not change it until Image returns. Only PRG, SEQ, USR and
// DEL files can be written.
func (w *Writer) Add(name string, typ FileType, data []byte) error {
	return w.AddInterleave(name, typ, data, 0)
}

// AddInterleave is Add with a sector interleave for this file's chain; 0
// uses the interleave of the disk (Options.Interleave).
func (w *Writer) AddInterleave(name string, typ FileType, data []byte, inter int) error {
	if err := checkInterleave(w.format, inter); err != nil {
		return err
	}
	pn, err := FileName(name)
	if err != nil {
		return &nameError{name: name, msg: fmt.Sprintf("file name %q: %v", name, err), err: err}
	}
	if typ > USR {
		return fmt.Errorf("file type %v cannot be written", typ)
	}
	if len(w.files) >= MaxFiles(w.format) {
		return fmt.Errorf("%w (%d entries)", ErrDirFull, MaxFiles(w.format))
	}
	for _, f := range w.files {
		if bytes.Equal(f.name, pn) {
			return &nameError{name: name, msg: fmt.Sprintf("%v %q", ErrDuplicate, name), err: ErrDuplicate}
		}
	}
	if len(data) > w.Capacity()*blockPayload {
		return &nameError{name: name, msg: fmt.Sprintf("%q: %v", name, ErrDiskFull), err: ErrDiskFull}
	}
	w.files = append(w.files, file{name: pn, typ: typ, data: data, inter: inter})
	return nil
}

// layout is the working state of the image: which sectors are used.
type layout struct {
	inter  int // interleave of file chains
	tracks int
	img    []byte
	used   [41][21]bool
	free   [41]int
}

func newLayout(tracks int) *layout {
	l := &layout{tracks: tracks, inter: fileInter}
	l.img = make([]byte, trackStart[tracks+1]*256)
	for t := 1; t <= tracks; t++ {
		l.free[t] = SectorsPerTrack(t)
	}
	return l
}

func (l *layout) take(t, s int) {
	if !l.used[t][s] {
		l.used[t][s] = true
		l.free[t]--
	}
}

// findFree returns the first free sector at or after want on the track,
// wrapping around; false when the track is full.
func (l *layout) findFree(t, want int) (int, bool) {
	n := SectorsPerTrack(t)
	if l.free[t] == 0 {
		return 0, false
	}
	for i := 0; i < n; i++ {
		s := (want + i) % n
		if !l.used[t][s] {
			return s, true
		}
	}
	return 0, false
}

// interleaved gives the sector the DOS tries after cur: add the interleave
// and, when it wraps past the end of the track, subtract one more (except
// when it lands on sector 0).
func interleaved(cur, inter, n int) int {
	s := cur + inter
	if s >= n {
		s -= n
		if s != 0 {
			s--
		}
	}
	return s
}

// firstFree picks the start of a file: the nearest track to the directory
// that has a free sector, below the directory track before above it.
func (l *layout) firstFree() (t, s int, ok bool) {
	for d := 1; d < 40; d++ {
		for _, c := range [2]int{dirTrack - d, dirTrack + d} {
			if c >= 1 && c <= l.tracks && l.free[c] > 0 {
				s, ok = l.findFree(c, 0)
				return c, s, ok
			}
		}
	}
	return 0, 0, false
}

// nextTrack gives the track after a full one: down to track 1 for tracks
// below the directory, then up from track 19; up to the last track for tracks
// above it, then back to track 17.
func (l *layout) nextTrack(t int) int {
	switch {
	case t < dirTrack && t > 1:
		return t - 1
	case t == 1:
		return dirTrack + 1
	case t < l.tracks:
		return t + 1
	}
	return dirTrack - 1
}

// nextFree continues a file chain after sector (t, s).
func (l *layout) nextFree(t, s int) (nt, ns int, ok bool) {
	if l.free[t] > 0 {
		ns, ok = l.findFree(t, interleaved(s, l.inter, SectorsPerTrack(t)))
		return t, ns, ok
	}
	for i := 0; i < 2*l.tracks; i++ {
		t = l.nextTrack(t)
		if t == dirTrack || l.free[t] == 0 {
			continue
		}
		ns, ok = l.findFree(t, interleaved(s, l.inter, SectorsPerTrack(t)))
		return t, ns, ok
	}
	return 0, 0, false
}

// interOf is the interleave for a file's chain: its own, else the disk's,
// else the DOS default (0 falls through to it).
func (w *Writer) interOf(f file) int {
	switch {
	case f.inter > 0:
		return f.inter
	case w.opts.Interleave > 0:
		return w.opts.Interleave
	}
	if w.format == D81 {
		return 1
	}
	return fileInter
}

// MaxFiles is the number of files a directory of the format holds.
func MaxFiles(f Format) int {
	if f == D81 {
		return 37 * 8
	}
	return MaxEntries
}

// Image lays the files out and returns the image bytes.
func (w *Writer) Image() ([]byte, error) {
	if w.format != D64 {
		im, err := Create(w.format, w.opts)
		if err != nil {
			return nil, err
		}
		for _, f := range w.files {
			im.inter = w.interOf(f)
			_, err := im.AddFile(f.name, f.typ, f.data)
			im.inter = 0
			if err != nil {
				return nil, err
			}
		}
		return im.Bytes(), nil
	}
	img, err := w.image()
	if err != nil || !w.errInfo {
		return img, err
	}
	return appendErrorInfo(img, trackStart[w.tracks+1]), nil
}

// appendErrorInfo adds one "no error" byte per sector.
func appendErrorInfo(img []byte, sectors int) []byte {
	for i := 0; i < sectors; i++ {
		img = append(img, 1)
	}
	return img
}

// image lays out a .d64 without error bytes.
func (w *Writer) image() ([]byte, error) {
	l := newLayout(w.tracks)
	// Track 18 is reserved for the BAM and the directory.
	l.take(dirTrack, 0)
	// Directory sectors: 1, then interleave 3.
	nDir := (len(w.files) + 7) / 8
	if nDir == 0 {
		nDir = 1
	}
	dirSecs := make([]int, 0, nDir)
	for i := 0; i < nDir; i++ {
		var s int
		var ok bool
		if i == 0 {
			s, ok = 1, true
		} else {
			s, ok = l.findFree(dirTrack, interleaved(dirSecs[i-1], dirInter, SectorsPerTrack(dirTrack)))
		}
		if !ok {
			return nil, ErrDirFull
		}
		l.take(dirTrack, s)
		dirSecs = append(dirSecs, s)
	}
	// Files never use track 18.
	reserved18 := l.free[dirTrack]
	l.free[dirTrack] = 0

	type placed struct {
		t, s, blocks int
	}
	places := make([]placed, len(w.files))
	for i, f := range w.files {
		nb := blocksFor(len(f.data))
		l.inter = w.interOf(f)
		t, s, ok := l.firstFree()
		if !ok {
			return nil, &nameError{name: ASCII(f.name), msg: fmt.Sprintf("%q: %v", ASCII(f.name), ErrDiskFull), err: ErrDiskFull}
		}
		places[i] = placed{t, s, nb}
		pos := 0
		for b := 0; b < nb; b++ {
			l.take(t, s)
			sec := l.img[sectorOffset(t, s) : sectorOffset(t, s)+256]
			chunk := f.data[pos:min(pos+blockPayload, len(f.data))]
			pos += len(chunk)
			copy(sec[2:], chunk)
			if b == nb-1 {
				sec[0], sec[1] = 0, byte(len(chunk)+1)
				break
			}
			nt, ns, ok := l.nextFree(t, s)
			if !ok {
				return nil, &nameError{name: ASCII(f.name), msg: fmt.Sprintf("%q: %v", ASCII(f.name), ErrDiskFull), err: ErrDiskFull}
			}
			sec[0], sec[1] = byte(nt), byte(ns)
			// Reserve the successor now so nextFree cannot return it again.
			t, s = nt, ns
		}
	}
	l.free[dirTrack] = reserved18

	// Directory sectors.
	for i, ds := range dirSecs {
		sec := l.img[sectorOffset(dirTrack, ds) : sectorOffset(dirTrack, ds)+256]
		if i+1 < len(dirSecs) {
			sec[0], sec[1] = dirTrack, byte(dirSecs[i+1])
		} else {
			sec[0], sec[1] = 0, 0xFF
		}
		for e := 0; e < 8 && i*8+e < len(w.files); e++ {
			f, p := w.files[i*8+e], places[i*8+e]
			ent := sec[e*32 : e*32+32]
			if e > 0 {
				ent[0], ent[1] = 0, 0
			}
			ent[2] = 0x80 | byte(f.typ)
			ent[3], ent[4] = byte(p.t), byte(p.s)
			padName(ent[5:21], f.name)
			ent[30], ent[31] = byte(p.blocks), byte(p.blocks>>8)
		}
	}

	// Header and BAM.
	bam := l.img[sectorOffset(dirTrack, 0) : sectorOffset(dirTrack, 0)+256]
	bam[0], bam[1], bam[2] = dirTrack, 1, 'A'
	for t := 1; t <= w.tracks; t++ {
		off := 4 + (t-1)*4
		if t > 35 {
			off = bamExtOffset + (t-36)*4
		}
		n := SectorsPerTrack(t)
		bam[off] = byte(l.free[t])
		for s := 0; s < n; s++ {
			if !l.used[t][s] {
				bam[off+1+s/8] |= 1 << (s % 8)
			}
		}
	}
	padName(bam[0x90:0xA0], w.name)
	bam[0xA0], bam[0xA1] = 0xA0, 0xA0
	bam[0xA2], bam[0xA3], bam[0xA4] = w.id[0], w.id[1], 0xA0
	bam[0xA5], bam[0xA6] = '2', 'A'
	for i := 0xA7; i <= 0xAA; i++ {
		bam[i] = 0xA0
	}
	return l.img, nil
}

func padName(dst, name []byte) {
	n := copy(dst, name)
	for ; n < len(dst); n++ {
		dst[n] = 0xA0
	}
}
