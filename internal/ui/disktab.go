package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/ui/gfxed"
)

// A disk tab shows a disk image (.d64, .d71, .d81) or a tape (.t64, .tap):
// the directory with an editor for it, and the BAM. Tapes and partitions are
// read only. Edits change the image in memory, can be undone, and are written
// to the file by Save through a temporary file and a rename.

const (
	maxDiskUndo   = 200
	maxImportSize = 1 << 20 // bytes of one file put on a disk
)

// diskDelta is one edit as the sectors it changed.
type diskDelta struct {
	parts []diskPart
}

type diskPart struct {
	off      int
	old, new []byte
}

// diskTab is the state of one open image.
type diskTab struct {
	path string
	vol  disk.Volume // the container as opened
	img  *disk.Image // the image being edited (nil for a tape)

	// trail is the partitions entered: the view shows the last one, which is
	// read only. view is what the lists show.
	trail []int
	view  disk.Volume
	// ents is the directory of view; entErr says what was wrong with it.
	ents   []disk.Entry
	entErr error

	sel        int // selected entry or -1
	undo, redo []diskDelta
	savedPos   int // len(undo) when saved; -1: no state of the undo list is the saved one

	// What the view keeps between frames.
	scroll    int
	bamSel    [2]int // the sector under the pointer
	bam       []disk.TrackInfo
	usage     [][]int
	lastRow   int
	lastClick time.Time

	// Pointer areas.
	rows    []*hit
	btns    map[string]*hit
	bamTag  hit
	listTag hit
	keyTag  hit
}

// newDiskTab reads an image or a tape from a file.
func newDiskTab(path string) (*diskTab, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > disk.MaxContainer {
		return nil, disk.ErrTooBig
	}
	data, err := io.ReadAll(io.LimitReader(f, disk.MaxContainer+1))
	if err != nil {
		return nil, err
	}
	return diskTabFrom(path, data)
}

func diskTabFrom(path string, data []byte) (*diskTab, error) {
	v, err := disk.Load(path, data)
	if err != nil {
		return nil, err
	}
	d := &diskTab{path: path, vol: v, view: v, sel: -1, btns: map[string]*hit{}, bamSel: [2]int{-1, -1}}
	if im, ok := v.(*disk.Image); ok {
		d.img = im
	}
	d.refresh()
	d.savedPos = 0
	if len(d.ents) > 0 {
		d.sel = 0
	}
	return d, nil
}

func (d *diskTab) title() string {
	n := filepath.Base(d.path)
	if d.modified() {
		n = "• " + n
	}
	return n
}

func (d *diskTab) modified() bool { return d.img != nil && d.savedPos != len(d.undo) }

// writable tells whether the directory shown can be edited.
func (d *diskTab) writable() bool { return d.img != nil && len(d.trail) == 0 }

// refresh reads the directory again.
func (d *diskTab) refresh() {
	d.bam, d.usage = nil, nil
	d.ents, d.entErr = d.view.Entries()
	if d.sel >= len(d.ents) {
		d.sel = len(d.ents) - 1
	}
}

// image is the image the lists show: the root or the partition entered.
func (d *diskTab) image() *disk.Image {
	im, _ := d.view.(*disk.Image)
	return im
}

// enter opens the partition entry i.
func (d *diskTab) enter(i int) error {
	im := d.image()
	if im == nil || i < 0 || i >= len(d.ents) || d.ents[i].Type != disk.CBM {
		return disk.ErrNoEntry
	}
	p, err := im.Partition(d.ents[i].Index)
	if err != nil {
		return err
	}
	d.trail = append(d.trail, i)
	d.view = p
	d.sel = -1
	d.scroll = 0
	d.refresh()
	if len(d.ents) > 0 {
		d.sel = 0
	}
	return nil
}

// leave goes back from a partition.
func (d *diskTab) leave() bool {
	if len(d.trail) == 0 {
		return false
	}
	d.trail = d.trail[:len(d.trail)-1]
	d.view = d.vol
	for _, i := range d.trail { // the images are views of one byte slice: walk down again
		ents, _ := d.view.Entries()
		if i >= len(ents) {
			break
		}
		p, err := d.view.(*disk.Image).Partition(ents[i].Index)
		if err != nil {
			break
		}
		d.view = p
	}
	d.sel = -1
	d.refresh()
	if len(d.ents) > 0 {
		d.sel = 0
	}
	return true
}

// ---- editing with undo ----

// edit runs one change of the image. Everything it changed can be undone; if
// it fails nothing is changed.
func (d *diskTab) edit(f func(im *disk.Image) error) error {
	if !d.writable() {
		return disk.ErrReadOnly
	}
	data := d.img.Bytes()
	before := append([]byte(nil), data...)
	if err := f(d.img); err != nil {
		copy(data, before)
		return err
	}
	var delta diskDelta
	for off := 0; off < len(data); off += 256 {
		end := min(off+256, len(data))
		if string(before[off:end]) != string(data[off:end]) {
			delta.parts = append(delta.parts, diskPart{off: off, old: append([]byte(nil), before[off:end]...), new: append([]byte(nil), data[off:end]...)})
		}
	}
	if len(delta.parts) == 0 {
		return nil
	}
	if d.savedPos > len(d.undo) {
		d.savedPos = -1
	}
	d.undo = append(d.undo, delta)
	if len(d.undo) > maxDiskUndo {
		d.undo = d.undo[1:]
		d.savedPos--
		if d.savedPos < 0 {
			d.savedPos = -1
		}
	}
	d.redo = nil
	d.refresh()
	return nil
}

func (d *diskTab) apply(dl diskDelta, forward bool) {
	data := d.img.Bytes()
	for _, p := range dl.parts {
		if forward {
			copy(data[p.off:], p.new)
		} else {
			copy(data[p.off:], p.old)
		}
	}
	d.refresh()
}

func (d *diskTab) doUndo() bool {
	if !d.writable() || len(d.undo) == 0 {
		return false
	}
	dl := d.undo[len(d.undo)-1]
	d.undo = d.undo[:len(d.undo)-1]
	d.redo = append(d.redo, dl)
	d.apply(dl, false)
	return true
}

func (d *diskTab) doRedo() bool {
	if !d.writable() || len(d.redo) == 0 {
		return false
	}
	dl := d.redo[len(d.redo)-1]
	d.redo = d.redo[:len(d.redo)-1]
	d.undo = append(d.undo, dl)
	d.apply(dl, true)
	return true
}

// entryIndex is the index of entry i in the directory of the image (the
// directory as the image numbers it).
func (d *diskTab) entryIndex(i int) int {
	if i < 0 || i >= len(d.ents) {
		return -1
	}
	return d.ents[i].Index
}

// ---- operations on the selection ----

// importFile puts a host file on the disk after the selected entry.
func (d *diskTab) importFile(path string) (int, error) {
	st, err := os.Stat(path)
	if err != nil {
		return -1, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxImportSize {
		return -1, disk.ErrTooBig
	}
	f, err := os.Open(path)
	if err != nil {
		return -1, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImportSize+1))
	if err != nil {
		return -1, err
	}
	name, typ := disk.FromHostName(filepath.Base(path))
	return d.importData(name, typ, data)
}

func (d *diskTab) importData(name []byte, typ disk.FileType, data []byte) (int, error) {
	at := -1
	err := d.edit(func(im *disk.Image) error {
		i, err := im.AddFile(name, typ, data)
		at = i
		return err
	})
	if err != nil {
		return -1, err
	}
	d.sel = at
	return at, nil
}

// exportEntry gives the host name and the bytes of entry i.
func (d *diskTab) exportEntry(i int) (string, []byte, error) {
	if i < 0 || i >= len(d.ents) {
		return "", nil, disk.ErrNoEntry
	}
	e := d.ents[i]
	if e.IsSeparator() {
		return "", nil, disk.ErrNotExportable
	}
	data, err := d.view.Export(e.Index)
	if err != nil {
		return "", nil, err
	}
	return disk.HostName(e.Name, e.Type), data, nil
}

// exportTo writes entry i into a folder under a name that is free there.
func (d *diskTab) exportTo(i int, dir string) (string, error) {
	name, data, err := d.exportEntry(i)
	if err != nil {
		return "", err
	}
	return writeNew(dir, name, data)
}

// writeNew writes a file that does not exist yet: a taken name gets " (2)",
// " (3)" and so on, so nothing is overwritten.
func writeNew(dir, name string, data []byte) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		cand := name
		if n > 1 {
			cand = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		p := filepath.Join(dir, cand)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			_ = os.Remove(p)
			return "", werr
		}
		return p, nil
	}
	return "", errors.New("no free file name")
}

// save writes the image to its file, atomically.
func (d *diskTab) save() error {
	if d.img == nil {
		return disk.ErrReadOnly
	}
	if err := gfxed.WriteFileAtomic(d.path, d.img.Bytes()); err != nil {
		return err
	}
	d.savedPos = len(d.undo)
	return nil
}

// kindOf tells the line under the title.
func (d *diskTab) kindLabel() string { return strings.ToUpper(d.vol.Kind()) }
