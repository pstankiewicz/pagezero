package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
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
	// A .t64 is rebuilt as a whole by every change, so its undo steps hold
	// the whole container before and after (whole is set).
	whole          bool
	oldAll, newAll []byte
}

type diskPart struct {
	off      int
	old, new []byte
}

// diskModel is an open image: the bytes, the undo history and the views that
// show it. Two groups can show one image, each with a diskTab of its own
// (selection, scroll, partition entered) over the same model.
type diskModel struct {
	path string
	vol  disk.Volume // the container as opened
	img  *disk.Image // the image being edited (nil for a tape)
	tape *disk.Tape  // the .t64 being edited (nil for anything else)

	undo, redo []diskDelta
	savedPos   int // len(undo) when saved; -1: no state of the undo list is the saved one
	views      []*diskTab

	fg binFile // what the model knows of its file on disk (binguard.go)
}

// diskTab is one view of an open image.
type diskTab struct {
	*diskModel

	// trail is the partitions entered: the view shows the last one, which is
	// read only. view is what the lists show.
	trail []int
	view  disk.Volume
	// ents is the directory of view; entErr says what was wrong with it.
	ents   []disk.Entry
	entErr error

	sel int // selected entry or -1

	// What the view keeps between frames.
	scroll    int
	bamSel    [2]int // the sector under the pointer
	bam       []disk.TrackInfo
	usage     [][]int
	lastRow   int
	lastClick time.Time

	// Pointer areas.
	rows    []*hit
	btns    map[string]*btnState
	bamTag  hit
	listTag hit
	keyTag  hit
}

// newDiskTab reads an image or a tape from a file.
func newDiskTab(path string) (*diskTab, error) {
	data, err := readDiskFile(path)
	if err != nil {
		return nil, err
	}
	d, err := diskTabFrom(path, data)
	if err == nil {
		d.fg.track(path)
	}
	return d, err
}

// readDiskFile reads the bytes of an image or a tape (at most disk.MaxContainer).
func readDiskFile(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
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
	return io.ReadAll(io.LimitReader(f, disk.MaxContainer+1))
}

func diskTabFrom(path string, data []byte) (*diskTab, error) {
	v, err := disk.Load(path, data)
	if err != nil {
		return nil, err
	}
	m := &diskModel{path: path, vol: v}
	if im, ok := v.(*disk.Image); ok {
		m.img = im
	}
	if tp, ok := v.(*disk.Tape); ok {
		m.tape = tp
	}
	return m.newView(), nil
}

// newView makes a view of the model.
func (m *diskModel) newView() *diskTab {
	d := &diskTab{diskModel: m, view: m.vol, sel: -1, btns: map[string]*btnState{}, bamSel: [2]int{-1, -1}}
	d.refresh()
	if len(d.ents) > 0 {
		d.sel = 0
	}
	m.views = append(m.views, d)
	return d
}

// refreshAll reads the directory again in every view.
func (m *diskModel) refreshAll() {
	for _, v := range m.views {
		v.refresh()
	}
}

// dropView forgets a view; it reports whether the model has none left.
func (m *diskModel) dropView(d *diskTab) bool {
	for i, v := range m.views {
		if v == d {
			m.views = append(m.views[:i:i], m.views[i+1:]...)
			break
		}
	}
	return len(m.views) == 0
}

func (d *diskTab) title() string {
	n := filepath.Base(d.path)
	if d.modified() {
		n = "• " + n
	}
	return n
}

func (d *diskModel) modified() bool {
	return (d.img != nil || d.tape != nil) && d.savedPos != len(d.undo)
}

// writable tells whether the directory shown can be edited: the root of an
// image, or a partition of one (partitions write through to the image), or a
// .t64.
func (d *diskTab) writable() bool { return d.tape != nil || d.imgWritable() }

// imgWritable is writable for a disk image only: what needs a BAM, a type, a
// lock flag or a disk ID.
func (d *diskTab) imgWritable() bool {
	im := d.image()
	return d.img != nil && im != nil && !im.ReadOnly()
}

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
	p, err := d.openPartition(im, d.ents[i].Index)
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

// openPartition opens a partition for writing when the image can be written
// (a tape cannot; the root of an image that is read only cannot).
func (d *diskTab) openPartition(im *disk.Image, i int) (*disk.Image, error) {
	if d.img != nil && !im.ReadOnly() {
		return im.PartitionRW(i)
	}
	return im.Partition(i)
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
	if !d.imgWritable() {
		return disk.ErrReadOnly
	}
	data := d.img.Bytes() // the partition views share these bytes
	before := append([]byte(nil), data...)
	if err := f(d.image()); err != nil {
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
	d.push(delta)
	return nil
}

// editTape runs one change of the .t64. If it fails the tape is as it was.
func (d *diskTab) editTape(f func(t *disk.Tape) error) error {
	if d.tape == nil || len(d.trail) > 0 {
		return disk.ErrReadOnly
	}
	before := append([]byte(nil), d.tape.Bytes()...)
	if err := f(d.tape); err != nil {
		_ = d.tape.Restore(before)
		return err
	}
	after := append([]byte(nil), d.tape.Bytes()...)
	if string(before) != string(after) {
		d.push(diskDelta{whole: true, oldAll: before, newAll: after})
	}
	d.refreshAll()
	return nil
}

// push records a change in the undo list.
func (d *diskModel) push(delta diskDelta) {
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
}

func (d *diskModel) apply(dl diskDelta, forward bool) {
	if dl.whole {
		b := dl.oldAll
		if forward {
			b = dl.newAll
		}
		_ = d.tape.Restore(append([]byte(nil), b...))
		d.refreshAll()
		return
	}
	data := d.img.Bytes()
	for _, p := range dl.parts {
		if forward {
			copy(data[p.off:], p.new)
		} else {
			copy(data[p.off:], p.old)
		}
	}
	d.refreshAll()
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
	f, err := fsutil.OpenRegular(path)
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

// importFiles puts several host files on the disk as one change (one undo
// step). A file that cannot be added is skipped; the first error is returned
// with the number added. When nothing could be added the image is unchanged.
func (d *diskTab) importFiles(paths []string) (added int, first error) {
	if d.tape != nil {
		return d.importFilesTape(paths)
	}
	type item struct {
		name []byte
		typ  disk.FileType
		data []byte
	}
	var items []item
	for _, p := range paths {
		name, typ := disk.FromHostName(filepath.Base(p))
		data, err := readImportFile(p)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		items = append(items, item{name, typ, data})
	}
	if len(items) == 0 {
		return 0, first
	}
	at := -1
	err := d.edit(func(im *disk.Image) error {
		for _, it := range items {
			i, err := im.AddFile(it.name, it.typ, it.data)
			if err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			added++
			at = i
		}
		if added == 0 {
			return first
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if at >= 0 {
		d.sel = at
	}
	return added, first
}

// readImportFile reads a host file, limited in size.
func readImportFile(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxImportSize {
		return nil, disk.ErrTooBig
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxImportSize+1))
}

// importEntries puts the files of other images on this disk as one change.
func (d *diskTab) importEntries(names [][]byte, types []disk.FileType, datas [][]byte) (added int, first error) {
	if d.tape != nil {
		return d.importEntriesTape(names, types, datas)
	}
	at := -1
	err := d.edit(func(im *disk.Image) error {
		for i := range names {
			j, err := im.AddFile(names[i], types[i], datas[i])
			if err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			added++
			at = j
		}
		if added == 0 {
			return first
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if at >= 0 {
		d.sel = at
	}
	return added, first
}

func (d *diskTab) importData(name []byte, typ disk.FileType, data []byte) (int, error) {
	at := -1
	if d.tape != nil {
		if typ != disk.PRG {
			return -1, disk.ErrTapePRGOnly
		}
		err := d.editTape(func(t *disk.Tape) error {
			i, err := t.AddFile(name, data)
			at = i
			return err
		})
		if err != nil {
			return -1, err
		}
		d.sel = at
		return at, nil
	}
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

// writeNew writes a file that does not exist yet: a taken name gets -2,
// -3 and so on (see numbered), so nothing is overwritten.
func writeNew(dir, name string, data []byte) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		cand := numbered(base, ext, n)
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
	return "", errNoFreeName
}

// save writes the image to its file, atomically.
func (d *diskModel) save() error {
	var data []byte
	switch {
	case d.img != nil:
		data = d.img.Bytes()
	case d.tape != nil:
		data = d.tape.Bytes()
	default:
		return disk.ErrReadOnly
	}
	if err := gfxed.WriteFileAtomic(d.path, data); err != nil {
		return err
	}
	d.savedPos = len(d.undo)
	return nil
}

// kindOf tells the line under the title.
func (d *diskModel) kindLabel() string { return strings.ToUpper(d.vol.Kind()) }

// importFilesTape puts host files on the .t64 as one change; only PRG files
// go on a tape.
func (d *diskTab) importFilesTape(paths []string) (added int, first error) {
	var names [][]byte
	var types []disk.FileType
	var datas [][]byte
	for _, p := range paths {
		name, typ := disk.FromHostName(filepath.Base(p))
		data, err := readImportFile(p)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		names, types, datas = append(names, name), append(types, typ), append(datas, data)
	}
	if len(names) == 0 {
		return 0, first
	}
	n, err := d.importEntriesTape(names, types, datas)
	if first == nil {
		first = err
	}
	return n, first
}

// importEntriesTape puts files on the .t64 as one change (one undo step).
// What is not a PRG is skipped; the first error is returned with the number
// added.
func (d *diskTab) importEntriesTape(names [][]byte, types []disk.FileType, datas [][]byte) (added int, first error) {
	at := -1
	err := d.editTape(func(t *disk.Tape) error {
		for i := range names {
			if types[i] != disk.PRG {
				if first == nil {
					first = disk.ErrTapePRGOnly
				}
				continue
			}
			j, err := t.AddFile(names[i], datas[i])
			if err != nil {
				if first == nil {
					first = err
				}
				continue
			}
			added++
			at = j
		}
		if added == 0 {
			return first
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if at >= 0 {
		d.sel = at
	}
	return added, first
}
