package ui

import (
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/disk"
)

// New Disk Image: three strips ask for the file (a path without extension,
// and the format by button or Enter for a .d64), the disk name and the disk
// ID. The empty formatted image is written into the project and opened in the
// Disk tab. A name that is taken gets a number; nothing is overwritten.

// askNewDisk asks for the path and the format.
func (s *state) askNewDisk() {
	if s.ws.Project == nil {
		s.status = s.tr.T("disk_new_image_noproject")
		return
	}
	var a *askStrip
	text := func() string { return strings.TrimSpace(a.ed.Text()) }
	var btns []askButton
	for _, f := range []disk.Format{disk.D64, disk.D71, disk.D81} {
		f := f
		btns = append(btns, askButton{label: strings.ToUpper(f.String()), act: func() { s.newDiskPath(text(), f) }})
	}
	btns = append(btns, askButton{label: "T64", act: func() { s.newTapePath(text()) }})
	s.ask(s.tr.T("disk_new_image_prompt"), "disks/new", btns, func(t string) { s.newDiskPath(strings.TrimSpace(t), disk.D64) })
	a = s.gfx.ask
}

// newDiskPath picks a free file for the image, then asks for its name.
func (s *state) newDiskPath(name string, f disk.Format) {
	if name == "" {
		s.status = s.tr.T("disk_new_image_usage")
		return
	}
	if strings.EqualFold(filepath.Ext(name), f.Ext()) {
		name = name[:len(name)-len(f.Ext())]
	}
	abs, err := s.freeUserPath(name, f.Ext())
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": name + f.Ext(), "Err": s.osErrText(err)})
		return
	}
	def := strings.ToUpper(filepath.Base(name))
	if len(def) > disk.MaxNameLen {
		def = def[:disk.MaxNameLen]
	}
	s.ask(s.tr.T("disk_new_image_name"), def, nil, func(dn string) {
		dn = strings.TrimSpace(dn)
		if _, err := disk.DiskName(dn); err != nil || dn == "" {
			if err == nil {
				err = disk.ErrEmptyName
			}
			s.diskFail(err)
			return
		}
		s.ask(s.tr.T("disk_new_image_id"), "00", nil, func(id string) {
			s.makeDisk(abs, f, dn, strings.TrimSpace(id))
		})
	})
}

// newTapePath picks a free file for a T64 tape, then asks for its name.
func (s *state) newTapePath(name string) {
	if name == "" {
		s.status = s.tr.T("disk_new_image_usage")
		return
	}
	const ext = ".t64"
	if strings.EqualFold(filepath.Ext(name), ext) {
		name = name[:len(name)-len(ext)]
	}
	abs, err := s.freeUserPath(name, ext)
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": name + ext, "Err": s.osErrText(err)})
		return
	}
	def := strings.ToUpper(filepath.Base(name))
	if len(def) > disk.MaxTapeName {
		def = def[:disk.MaxTapeName]
	}
	s.ask(s.tr.T("disk_new_image_name"), def, nil, func(tn string) { s.makeTape(abs, strings.TrimSpace(tn)) })
}

// makeTape writes an empty T64 to abs (which must not exist) and opens it.
func (s *state) makeTape(abs, name string) bool {
	pn, err := disk.TapeName(name)
	var tp *disk.Tape
	if err == nil && name == "" {
		err = disk.ErrEmptyName
	}
	if err == nil {
		tp, err = disk.NewT64(pn)
	}
	if err != nil {
		s.diskFail(err)
		return false
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0o755); err == nil {
		err = writeExcl(abs, tp.Bytes())
	}
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(abs), "Err": s.osErrText(err)})
		return false
	}
	s.notifyWritten(abs, false)
	s.expReloadFor(abs)
	s.openDisk(abs)
	s.status = s.tr.TF("disk_new_image_made", map[string]any{"Name": s.gfxDisplayPath(abs)})
	return true
}

// freeUserPath resolves name+ext in the project and numbers it until no file
// has that name.
func (s *state) freeUserPath(name, ext string) (string, error) {
	for n := 1; n < 1000; n++ {
		cand := name + ext
		if n > 1 {
			cand = name + "-" + itoa(n) + ext
		}
		p, err := s.resolveUserPath(cand)
		if err != nil {
			return "", err
		}
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return p, nil
		}
	}
	return "", errNoFreeName
}

// makeDisk formats the image, writes it to abs (which must not exist) and
// opens it.
func (s *state) makeDisk(abs string, f disk.Format, name, id string) bool {
	im, err := disk.Create(f, disk.Options{Name: name, ID: id})
	if err != nil {
		s.diskFail(err)
		return false
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0o755); err == nil {
		err = writeExcl(abs, im.Bytes())
	}
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(abs), "Err": s.osErrText(err)})
		return false
	}
	s.notifyWritten(abs, false)
	s.expReloadFor(abs)
	s.openDisk(abs)
	s.status = s.tr.TF("disk_new_image_made", map[string]any{"Name": s.gfxDisplayPath(abs)})
	return true
}

// writeExcl writes a file that must not exist yet.
func writeExcl(p string, data []byte) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(p)
	}
	return werr
}
