package disk

import (
	"errors"
	"fmt"
)

// 1581 partitions. A partition is a run of whole tracks that the root
// directory lists as an entry of type CBM. Its first sector (track t, sector
// 0) is a header like the root's: the name, the ID, the "3D" DOS type, then the
// BAM in sectors 1 and 2 and the directory from sector 3. The BAM of a
// partition has the same layout as the root's, indexed by absolute track
// numbers; the tracks outside the partition are marked used in it. The root BAM
// marks every sector of the partition used.

// Limits of a partition.
const (
	MinPartitionTracks = 3  // header, BAM and directory plus room for a file
	MaxPartitionTracks = 78 // all tracks but the root's directory track
)

// Errors of partitions.
var (
	ErrNotD81       = errors.New("partitions exist on .d81 images only")
	ErrNoRoom       = errors.New("no run of free tracks that long")
	ErrBadPartition = errors.New("the partition does not fit there")
	ErrNotPartition = errors.New("the entry is not a partition")
)

func (im *Image) isRoot() bool { return im.g.format == D81 && !im.readOnly && im.depth == 0 }

// trackFullyFree reports whether every sector of a file track is free.
func (im *Image) trackFullyFree(t int) bool {
	return im.isFileTrack(t) && im.freeIn(t) == im.g.spt(t)
}

// findTracks returns the first track of the lowest run of n fully free tracks.
func (im *Image) findTracks(n int) (int, bool) {
	run := 0
	for t := 1; t <= im.g.tracks; t++ {
		if im.trackFullyFree(t) {
			run++
			if run == n {
				return t - n + 1, true
			}
		} else {
			run = 0
		}
	}
	return 0, false
}

// CreatePartition adds a partition of the given number of tracks, starting at
// track start (0 picks the first run of free tracks), and returns the index of
// its entry. name is PETSCII. The tracks must be completely free.
func (im *Image) CreatePartition(name []byte, tracks, start int) (int, error) {
	if im.g.format != D81 {
		return 0, ErrNotD81
	}
	if err := im.writable(); err != nil {
		return 0, err
	}
	if im.depth > 0 {
		return 0, ErrPartition
	}
	if err := checkRawName(name); err != nil {
		return 0, err
	}
	if tracks < MinPartitionTracks || tracks > MaxPartitionTracks {
		return 0, fmt.Errorf("%w: %d tracks (%d to %d)", ErrBadPartition, tracks, MinPartitionTracks, MaxPartitionTracks)
	}
	if im.nameTaken(name, -1) {
		return 0, &nameError{name: ASCII(name), msg: fmt.Sprintf("%v %q", ErrDuplicate, ASCII(name)), err: ErrDuplicate}
	}
	if start == 0 {
		var ok bool
		if start, ok = im.findTracks(tracks); !ok {
			return 0, ErrNoRoom
		}
	}
	if start < 1 || start+tracks-1 > im.g.tracks {
		return 0, ErrBadPartition
	}
	for t := start; t < start+tracks; t++ {
		if !im.trackFullyFree(t) {
			return 0, fmt.Errorf("%w: track %d is not free", ErrBadPartition, t)
		}
	}
	sl, err := im.freeSlot()
	if err != nil {
		return 0, err
	}
	// The partition's own view writes its header and BAM.
	p := &Image{g: im.g, data: im.data, errInfo: im.errInfo, hdrT: start, hdrS: 0,
		lo: start, hi: start + tracks - 1, depth: 1}
	for t := 1; t <= im.g.tracks; t++ {
		for s := 0; s < im.g.spt(t); s++ {
			p.setFree(t, s, t >= p.lo && t <= p.hi)
		}
	}
	p.initD81Header(name, im.ID())
	for t := p.lo; t <= p.hi; t++ {
		for s := 0; s < im.g.spt(t); s++ {
			im.setFree(t, s, false)
		}
	}
	im.fillSlot(sl, 0x80|byte(CBM), name, start, 0, tracks*40)
	return im.indexOf(sl), nil
}

// DeletePartition removes the partition of entry i, with everything in it,
// and frees its tracks.
func (im *Image) DeletePartition(i int) error {
	if err := im.writable(); err != nil {
		return err
	}
	sl, err := im.entrySlot(i)
	if err != nil {
		return err
	}
	raw := im.raw(sl)
	e := parseEntry(raw, i)
	if e.Type != CBM {
		return ErrNotPartition
	}
	n := e.Blocks / 40
	if im.g.format != D81 || n < 1 || !im.g.valid(e.Track, e.Sector) {
		return damaged("bad partition entry")
	}
	for t := e.Track; t < e.Track+n && t <= im.g.tracks; t++ {
		if !im.isFileTrack(t) {
			continue
		}
		for s := 0; s < im.g.spt(t); s++ {
			sec := im.sector(t, s)
			for k := range sec {
				sec[k] = 0
			}
			im.setFree(t, s, true)
		}
	}
	raw[2] = 0
	return nil
}

// PartitionRW opens the partition of entry i for reading and writing. The view
// shares the image's bytes: a file added to it changes the image.
func (im *Image) PartitionRW(i int) (*Image, error) {
	if err := im.writable(); err != nil {
		return nil, err
	}
	p, err := im.Partition(i)
	if err != nil {
		return nil, err
	}
	p.readOnly = false
	return p, nil
}
