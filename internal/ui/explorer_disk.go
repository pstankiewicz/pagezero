package ui

import (
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"gioui.org/f32"

	"pagezero/internal/disk"
)

// Disk images in the explorer: an image (or tape) is shown like a folder.
// Its entries are virtual nodes; a 1581 partition is a folder inside. Edits
// through the explorer go to the disk tab of the image (opened when needed),
// so they are in memory, can be undone and are written by Save.

// isImageNode tells the nodes of an image file and of anything inside one.
func (n *node) inImage() bool { return n.cont || n.virt }

// writable tells whether files can be put into the image the node is part of
// (an image, not a tape; the top directory, not a partition).
func (n *node) writable() bool {
	if !n.inImage() || !n.dir {
		return false
	}
	switch n.kind {
	case "d64", "d71", "d81":
		return len(n.part) == 0
	}
	return false
}

// realDir is the folder of the file system a node lives in.
func (n *node) realDir() string {
	switch {
	case n.virt, n.cont:
		return filepath.Dir(n.img)
	case n.dir:
		return n.path
	}
	return filepath.Dir(n.path)
}

// containerOf returns the node of the image file a node belongs to.
func (n *node) containerOf() *node {
	for p := n; p != nil; p = p.parent {
		if p.cont {
			return p
		}
	}
	return nil
}

// resolveVolume follows partitions down from the root volume.
func resolveVolume(v disk.Volume, part []int) (disk.Volume, error) {
	for _, i := range part {
		im, ok := v.(*disk.Image)
		if !ok {
			return nil, disk.ErrNoEntry
		}
		p, err := im.Partition(i)
		if err != nil {
			return nil, err
		}
		v = p
	}
	return v, nil
}

// readContainer reads an image file for the explorer.
func readContainer(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, disk.MaxContainer+1))
	if err != nil {
		return nil, err
	}
	if len(data) > disk.MaxContainer {
		return nil, disk.ErrTooBig
	}
	return data, nil
}

// expLoadDisk lists the entries of an image node or partition node. An open
// tab is the truth (it may hold edits); otherwise the file is read in the
// background.
func (s *state) expLoadDisk(n *node) {
	e := &s.exp
	if d, _, _ := s.findDiskTab(n.img); d != nil {
		v, err := resolveVolume(d.vol, n.part)
		var ents []disk.Entry
		if err == nil {
			ents, err = v.Entries()
		}
		s.expApplyDisk(n, d.vol.Kind(), ents, err)
		return
	}
	if n.loading {
		return
	}
	n.loading = true
	gen, img, part, wake := e.gen, n.img, append([]int(nil), n.part...), s.wake
	go func() {
		defer func() { _ = recover() }()
		var ents []disk.Entry
		kind := ""
		data, err := readContainer(img)
		if err == nil {
			var v disk.Volume
			if v, err = disk.Load(img, data); err == nil {
				kind = v.Kind()
				if v, err = resolveVolume(v, part); err == nil {
					ents, err = v.Entries()
				}
			}
		}
		e.results <- listResult{gen: gen, n: n, vents: ents, kind: kind, virt: true, err: err}
		wake()
	}()
}

// expApplyDisk makes the children of an image node from its entries.
func (s *state) expApplyDisk(n *node, kind string, ents []disk.Entry, err error) {
	n.loading, n.loaded, n.err, n.trunc = false, true, err, false
	if kind != "" {
		n.kind = kind
	}
	old := map[int]*node{}
	for _, k := range n.kids {
		if k.virt {
			old[k.eidx] = k
		}
	}
	n.kids = n.kids[:0:0]
	for _, en := range ents {
		part := n.part
		isPart := en.Type == disk.CBM && en.Note == ""
		if isPart {
			part = append(append([]int(nil), n.part...), en.Index)
		}
		k := old[en.Index]
		if k == nil || k.dir != isPart {
			k = &node{parent: n}
		}
		label := disk.HostName(en.Name, en.Type)
		if en.IsSeparator() || en.Note != "" {
			label = "\"" + disk.ASCII(en.Name) + "\""
			k.dim = true
		}
		k.name, k.path = label, n.img+"#"+strconv.Itoa(len(part))+"/"+strconv.Itoa(en.Index)
		k.dir, k.virt, k.img, k.part, k.eidx, k.ent, k.kind = isPart, true, n.img, part, en.Index, en, n.kind
		n.kids = append(n.kids, k)
		if k.dir && k.open && !k.loaded && !k.loading {
			s.expLoadDisk(k)
		}
	}
	if s.exp.sel != nil && !s.expContains(s.exp.sel) {
		s.exp.sel = nil
	}
	s.exp.dirty = true
}

// expDiskChanged shows an edit of a disk tab in the explorer at once.
func (s *state) expDiskChanged(d *diskTab) {
	n := s.expFind(d.path)
	if n == nil || !n.cont || !n.loaded {
		return
	}
	var walk func(n *node)
	walk = func(n *node) {
		if !n.open || !n.loaded {
			return
		}
		s.expLoadDisk(n)
		for _, k := range n.kids {
			if k.virt && k.dir {
				walk(k)
			}
		}
	}
	walk(n)
}

// expDiskGone lists an image again from its file, after its tab closed.
func (s *state) expDiskGone(path string) {
	if n := s.expFind(path); n != nil && n.cont && n.loaded {
		s.expLoadDisk(n)
	}
}

// ---- actions ----

// expActivateDisk opens the disk tab for an image or one of its entries.
func (s *state) expActivateDisk(n *node) {
	c := n.containerOf()
	if c == nil {
		return
	}
	if n.cont || n.dir {
		s.expToggle(n)
		if n.cont {
			s.openDisk(n.img)
		}
		return
	}
	if s.openDisk(n.img) {
		if d, _, _ := s.findDiskTab(n.img); d != nil && len(d.trail) == 0 && n.eidx < len(d.ents) {
			d.sel = n.eidx
		}
	}
}

// expDiskExport writes the file a virtual node stands for into a folder.
func (s *state) expDiskExport(n *node, dir string) bool {
	d := s.diskTabFor(n.img)
	if d == nil {
		return false
	}
	v, err := resolveVolume(d.vol, n.part)
	if err != nil {
		s.diskFail(err)
		return false
	}
	data, err := v.Export(n.eidx)
	if err != nil {
		s.diskFail(err)
		return false
	}
	p, err := writeNew(dir, disk.HostName(n.ent.Name, n.ent.Type), data)
	if err != nil {
		s.diskFail(err)
		return false
	}
	s.status = s.tr.TF("disk_exported", map[string]any{"Name": filepath.Base(p), "Dir": dir})
	s.expReload(dir)
	return true
}

// expDiskImport puts host files into an image node.
func (s *state) expDiskImport(n *node, paths ...string) bool {
	c := n.containerOf()
	if c == nil || !n.writable() {
		s.diskFail(disk.ErrReadOnly)
		return false
	}
	d := s.diskTabFor(c.img)
	if d == nil {
		return false
	}
	ok := true
	for _, p := range paths {
		if !s.diskImport(d, p) {
			ok = false
			break
		}
	}
	return ok
}

// expDiskCopy copies a file of one image into another (or the same).
func (s *state) expDiskCopy(src, dst *node) bool {
	sd := s.diskTabFor(src.img)
	if sd == nil || !dst.writable() {
		return false
	}
	v, err := resolveVolume(sd.vol, src.part)
	if err != nil {
		s.diskFail(err)
		return false
	}
	data, err := v.Export(src.eidx)
	if err != nil {
		s.diskFail(err)
		return false
	}
	dd := s.diskTabFor(dst.containerOf().img)
	if dd == nil {
		return false
	}
	typ := src.ent.Type
	if typ > disk.USR {
		typ = disk.PRG
	}
	if _, err := dd.importData(src.ent.Name, typ, data); err != nil {
		s.diskFail(err)
		return false
	}
	s.status = s.tr.TF("disk_imported", map[string]any{"Name": disk.ASCII(src.ent.Name)})
	s.diskChanged(dd)
	return true
}

// expDrop finishes an in-app drag from src onto over.
func (s *state) expDrop(src, over *node) {
	if src == nil || over == nil || src == over {
		return
	}
	switch {
	case src.virt && !src.dir && !src.ent.IsSeparator() && src.ent.Note == "":
		if over.inImage() {
			if over.dir && over.writable() {
				s.expDiskCopy(src, over)
			} else if !over.dir && over.virt && over.containerOf() != nil && over.parent != nil && over.parent.writable() {
				s.expDiskCopy(src, over.parent)
			}
			return
		}
		s.expDiskExport(src, over.realDir())
	case !src.inImage() && !src.dir:
		switch {
		case over.inImage() && over.dir:
			s.expDiskImport(over, src.path)
		case over.virt && over.parent != nil:
			s.expDiskImport(over.parent, src.path)
		}
	}
}

// expDiskMenu is the context menu of an image node or an entry in one.
func (s *state) expDiskMenu(n *node, at image.Point) {
	var items []menuItem
	switch {
	case n.cont:
		items = append(items,
			menuItem{label: s.tr.T("explorer_open_disk"), act: func() { s.openDisk(n.img) }},
			menuItem{label: s.tr.T("disk_btn_import"), disabled: !n.writable(), act: func() {
				s.ask1(s.dlg.chooseFile, func(p string) { s.expDiskImport(n, p) })
			}},
			menuItem{sep: true},
			menuItem{label: s.tr.T("explorer_rename"), act: func() { s.expRename(n) }},
			menuItem{label: s.tr.T("explorer_delete"), act: func() { s.expDelete(n) }},
			menuItem{sep: true},
			menuItem{label: s.tr.T("explorer_reveal"), act: func() { s.expReveal(n) }},
			menuItem{label: s.tr.T("explorer_copy_path"), act: func() { s.copyPath(n.path) }})
	default:
		file := !n.dir && !n.ent.IsSeparator() && n.ent.Note == ""
		items = append(items,
			menuItem{label: s.tr.T("explorer_open_disk"), act: func() { s.expActivateDisk(n) }},
			menuItem{label: s.tr.T("disk_btn_export"), disabled: !file, act: func() {
				s.ask1(s.dlg.chooseFolder, func(dir string) { s.expDiskExport(n, dir) })
			}},
			menuItem{label: s.tr.T("explorer_export_here"), disabled: !file, act: func() {
				if c := n.containerOf(); c != nil {
					s.expDiskExport(n, filepath.Dir(c.img))
				}
			}})
		if n.dir {
			items = append(items, menuItem{label: s.tr.T("disk_btn_import"), disabled: !n.writable(), act: func() {
				s.ask1(s.dlg.chooseFile, func(p string) { s.expDiskImport(n, p) })
			}})
		}
		w := n.parent != nil && n.parent.writable()
		items = append(items, menuItem{sep: true},
			menuItem{label: s.tr.T("explorer_rename"), disabled: !w, act: func() { s.expRename(n) }},
			menuItem{label: s.tr.T("explorer_delete"), disabled: !w, act: func() { s.expDelete(n) }})
	}
	s.openContext(items, at)
}

// expDiskRename renames an entry through the disk tab.
func (s *state) expDiskRename(n *node) {
	d := s.diskTabFor(n.img)
	if d == nil || len(d.trail) != 0 || n.eidx >= len(d.ents) {
		return
	}
	d.sel = n.eidx
	s.diskRename(d)
}

// expDiskDelete deletes an entry through the disk tab.
func (s *state) expDiskDelete(n *node) {
	d := s.diskTabFor(n.img)
	if d == nil || len(d.trail) != 0 || n.eidx >= len(d.ents) {
		return
	}
	d.sel = n.eidx
	s.diskDelete(d)
}

// diskEntryChip is the icon of an entry of an image.
func diskEntryChip(e disk.Entry) chip {
	switch {
	case e.Note != "" || e.IsSeparator():
		return chipOther
	case e.Type == disk.SEQ || e.Type == disk.USR || e.Type == disk.REL:
		return chipText
	}
	return chipBin
}

// dragState is an in-app drag in the explorer.
type dragState struct {
	src    *node
	start  f32.Point
	active bool
	over   *node
}

// dragThreshold is the distance in pixels after which a press becomes a drag.
const dragThreshold = 6
