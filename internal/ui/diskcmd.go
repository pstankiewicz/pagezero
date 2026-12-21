package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/disk"
	"pagezero/internal/ide"
)

// diskState is what the window keeps about disk tabs.
type diskState struct {
	models   []*diskModel // every open image
	cur      *diskTab     // the view shown in the focused group, or nil
	focusReq bool
	// origin is the window position of the body of the group a disk tab was
	// drawn in, for the menus opened from it.
	origin image.Point
	rel    relUI // the record editor (disk_rel_ui.go)
	// runDir is the folder the PRG of the last Run in the Disk tab was
	// extracted to; the next run, closing the last image and quitting remove it.
	runDir string
}

func isDiskPath(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".d64", ".d71", ".d81", ".t64", ".tap":
		return true
	}
	return false
}

// diskErr words an error of the disk code.
func (s *state) diskErr(err error) string {
	switch {
	case errors.Is(err, disk.ErrReadOnly), errors.Is(err, disk.ErrPartition):
		return s.tr.T("disk_err_readonly")
	case errors.Is(err, disk.ErrNameChar):
		return s.tr.T("disk_err_name_char")
	case errors.Is(err, disk.ErrNotExportable):
		return s.tr.T("disk_err_not_exportable")
	case errors.Is(err, disk.ErrNoEntry):
		return s.tr.T("disk_err_no_entry")
	case errors.Is(err, disk.ErrNotD81):
		return s.tr.T("disk_err_not_d81")
	case errors.Is(err, disk.ErrNoRoom):
		return s.tr.T("disk_err_no_room")
	case errors.Is(err, disk.ErrBadPartition):
		return s.tr.T("disk_err_bad_partition")
	case errors.Is(err, disk.ErrNotPartition):
		return s.tr.T("disk_err_not_partition")
	case errors.Is(err, disk.ErrNotREL):
		return s.tr.T("disk_err_not_rel")
	case errors.Is(err, disk.ErrRecordLen):
		return s.tr.T("disk_err_record_len")
	case errors.Is(err, disk.ErrRecord):
		return s.tr.T("disk_err_record")
	case errors.Is(err, disk.ErrRELFull):
		return s.tr.T("disk_err_rel_full")
	case errors.Is(err, disk.ErrRELDamage):
		return s.tr.TF("disk_damaged", map[string]any{"Err": s.osErrText(err)})
	case errors.Is(err, disk.ErrDamaged), errors.Is(err, disk.ErrBadImage), errors.Is(err, disk.ErrTooBig):
		return s.tr.TF("disk_damaged", map[string]any{"Err": s.osErrText(err)})
	}
	if k := disk.Problem(err); k != nil && k.Key != disk.KeyOtherProbl {
		if txt, ok := s.keyedMessage(k.Key, k.Arg); ok {
			return txt
		}
	}
	return err.Error()
}

func (s *state) diskFail(err error) {
	s.status = s.tr.TF("disk_error", map[string]any{"Err": s.diskErr(err)})
}

// findDiskTab returns the open tab of an image file and where it is.
func (s *state) findDiskTab(path string) (*diskTab, *group, int) {
	key := ide.PathKey(path)
	for _, g := range s.groups() {
		for i, t := range g.tabs {
			if t.dt != nil && ide.PathKey(t.dt.path) == key {
				return t.dt, g, i
			}
		}
	}
	return nil, nil, -1
}

// openDisk shows an image or a tape in a tab, the existing one when open.
func (s *state) openDisk(path string) bool {
	path = filepath.Clean(path)
	if _, g, i := s.findDiskTab(path); g != nil {
		s.activate(g, i)
		s.disk.focusReq = true
		return true
	}
	d, err := s.newDiskView(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(path), "Err": s.diskErr(err)})
		return false
	}
	s.insertTab(s.fgroup(), &tab{dt: d})
	s.disk.focusReq = true
	s.recordRecent(path, false)
	return true
}

// diskTabFor returns the tab of an image, opening one when there is none.
func (s *state) diskTabFor(path string) *diskTab {
	if d, _, _ := s.findDiskTab(path); d != nil {
		return d
	}
	if !s.openDisk(path) {
		return nil
	}
	d, _, _ := s.findDiskTab(path)
	return d
}

// newDiskView makes a view of an image: of the open model when there is one,
// else of a model read from the file.
func (s *state) newDiskView(path string) (*diskTab, error) {
	key := ide.PathKey(path)
	for _, m := range s.disk.models {
		if ide.PathKey(m.path) == key {
			return m.newView(), nil
		}
	}
	d, err := newDiskTab(path)
	if err != nil {
		return nil, err
	}
	s.disk.models = append(s.disk.models, d.diskModel)
	return d, nil
}

// dropDisk forgets a view that is closed, and the image with its last view.
func (s *state) dropDisk(d *diskTab) {
	if s.disk.cur == d {
		s.disk.cur = nil
	}
	if !d.dropView(d) {
		return
	}
	for i, x := range s.disk.models {
		if x == d.diskModel {
			s.disk.models = append(s.disk.models[:i:i], s.disk.models[i+1:]...)
			break
		}
	}
	if len(s.disk.models) == 0 {
		s.cleanRunDir()
	}
	s.expDiskGone(d.path)
}

// diskViews is the number of views of the image of a tab.
func (d *diskTab) viewCount() int { return len(d.views) }

func (s *state) saveDiskTab(d *diskTab) bool { return s.saveDiskModel(d.diskModel) }

func (s *state) saveDiskModel(d *diskModel) bool {
	if d.img == nil && d.tape == nil {
		s.status = s.tr.T("disk_err_readonly")
		return false
	}
	if !d.modified() {
		return true
	}
	b := s.diskSubject(d)
	if s.binSaveAsks(b) {
		return false
	}
	if err := s.binWrite(b, d.save); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(d.path), "Err": s.osErrText(err)})
		return false
	}
	s.status = s.tr.TF("disk_saved", map[string]any{"Name": filepath.Base(d.path)})
	return true
}

// diskChanged tells the explorer the directory of an image changed.
func (s *state) diskChanged(d *diskTab) {
	s.expDiskChanged(d)
	d.refreshAll()
	s.touch()
}

// ---- the commands of the toolbar ----

func (s *state) diskEnter(t *diskTab, i int) {
	if err := t.enter(i); err != nil {
		s.diskFail(err)
		return
	}
	s.touch()
}

func (s *state) diskUndo(t *diskTab) {
	if t.doUndo() {
		s.diskChanged(t)
	}
}

func (s *state) diskRedo(t *diskTab) {
	if t.doRedo() {
		s.diskChanged(t)
	}
}

func (s *state) selEntry(t *diskTab) (disk.Entry, bool) {
	if t.sel < 0 || t.sel >= len(t.ents) {
		return disk.Entry{}, false
	}
	return t.ents[t.sel], true
}

func (s *state) diskRename(t *diskTab) {
	e, ok := s.selEntry(t)
	if !ok || !t.writable() {
		return
	}
	s.ask(s.tr.T("disk_prompt_rename"), disk.FormatName(e.Name), nil, func(text string) {
		name, err := disk.ParseName(text)
		if err == nil {
			err = disk.CheckFileName(name)
		}
		if err == nil && t.tape != nil {
			err = t.editTape(func(tp *disk.Tape) error { return tp.Rename(e.Index, name) })
		} else if err == nil {
			err = t.edit(func(im *disk.Image) error { return im.Rename(e.Index, name) })
		}
		if err != nil {
			s.diskFail(err)
			return
		}
		s.diskChanged(t)
	})
}

func (s *state) diskRenameDisk(t *diskTab) {
	if !t.writable() {
		return
	}
	cur := t.view.Title()
	s.ask(s.tr.T("disk_prompt_diskname"), disk.FormatName(cur), nil, func(text string) {
		name, err := disk.ParseName(text)
		if err == nil && t.tape != nil {
			err = t.editTape(func(tp *disk.Tape) error { return tp.SetName(name) })
		} else if err == nil {
			err = t.edit(func(im *disk.Image) error { return im.SetName(name) })
		}
		if err != nil {
			s.diskFail(err)
			return
		}
		s.diskChanged(t)
	})
}

func (s *state) diskSetID(t *diskTab) {
	if !t.imgWritable() {
		return
	}
	s.ask(s.tr.T("disk_prompt_id"), disk.FormatName(t.image().ID()), nil, func(text string) {
		id, err := disk.ParseName(text)
		if err == nil {
			err = t.edit(func(im *disk.Image) error { return im.SetID(id) })
		}
		if err != nil {
			s.diskFail(err)
			return
		}
		s.diskChanged(t)
	})
}

func (s *state) diskCycleType(t *diskTab) {
	e, ok := s.selEntry(t)
	if !ok || !t.imgWritable() || e.Type > disk.USR {
		return
	}
	next := map[disk.FileType]disk.FileType{disk.PRG: disk.SEQ, disk.SEQ: disk.USR, disk.USR: disk.DEL, disk.DEL: disk.PRG}[e.Type]
	if err := t.edit(func(im *disk.Image) error { return im.SetType(e.Index, next) }); err != nil {
		s.diskFail(err)
		return
	}
	s.diskChanged(t)
}

func (s *state) diskToggleLock(t *diskTab) {
	e, ok := s.selEntry(t)
	if !ok || !t.imgWritable() {
		return
	}
	if err := t.edit(func(im *disk.Image) error { return im.SetLocked(e.Index, !e.Locked) }); err != nil {
		s.diskFail(err)
		return
	}
	s.diskChanged(t)
}

func (s *state) diskMove(t *diskTab, delta int) {
	e, ok := s.selEntry(t)
	if !ok || !t.writable() {
		return
	}
	to := e.Index + delta
	if to < 0 || to >= len(t.ents) {
		return
	}
	var err error
	if t.tape != nil {
		err = t.editTape(func(tp *disk.Tape) error { return tp.Move(e.Index, to) })
	} else {
		err = t.edit(func(im *disk.Image) error { return im.Move(e.Index, to) })
	}
	if err != nil {
		s.diskFail(err)
		return
	}
	t.sel = to
	s.diskChanged(t)
}

func (s *state) diskDelete(t *diskTab) {
	e, ok := s.selEntry(t)
	if !ok || !t.writable() {
		return
	}
	var err error
	if t.tape != nil {
		err = t.editTape(func(tp *disk.Tape) error { return tp.Delete(e.Index) })
	} else {
		err = t.edit(func(im *disk.Image) error {
			if e.Type == disk.CBM {
				return im.DeletePartition(e.Index)
			}
			return im.Delete(e.Index)
		})
	}
	if err != nil {
		s.diskFail(err)
		return
	}
	s.status = s.tr.TF("disk_deleted", map[string]any{"Name": disk.ASCII(e.Name)})
	s.diskChanged(t)
}

// diskSeparator adds a separator line after the selected entry.
func (s *state) diskSeparator(t *diskTab) {
	if !t.imgWritable() {
		return
	}
	add := func(name []byte) {
		at := t.sel + 1
		err := t.edit(func(im *disk.Image) error {
			i, err := im.AddSeparator(name)
			if err != nil {
				return err
			}
			if at > 0 && at < i {
				return im.Move(i, at)
			}
			at = i
			return nil
		})
		if err != nil {
			s.diskFail(err)
			return
		}
		t.sel = at
		s.diskChanged(t)
	}
	line := make([]byte, disk.MaxNameLen)
	dashes := make([]byte, disk.MaxNameLen)
	for i := range line {
		line[i], dashes[i] = 0xC0, '-'
	}
	s.ask(s.tr.T("disk_sep_choose"), "", []askButton{
		{label: s.tr.T("disk_sep_dashes"), act: func() { add(dashes) }},
		{label: s.tr.T("disk_sep_line"), act: func() { add(line) }},
		{label: s.tr.T("disk_sep_custom"), act: func() {
			s.ask(s.tr.T("disk_prompt_rename"), "", nil, func(text string) {
				name, err := disk.ParseName(text)
				if err != nil {
					s.diskFail(err)
					return
				}
				add(name)
			})
		}},
	}, nil)
}

// diskImportDialog asks for a file and puts it on the disk.
func (s *state) diskImportDialog(t *diskTab) {
	if !t.writable() {
		s.diskFail(disk.ErrReadOnly)
		return
	}
	s.askImportPath(func(ps []string) { s.diskImportMany(t, ps) })
}

// maxImportPaths bounds how many comma separated paths one import question takes.
const maxImportPaths = 64

// askImportPath asks which host files to import into a disk image and calls
// do with them. With a project open the question takes the path of a file of
// the project (a typed name is relative to the project folder) and Browse
// opens the system chooser, which cannot be told where to start; with no
// project the chooser opens at once. The disk tab and the explorer use it.
func (s *state) askImportPath(do func(paths []string)) {
	browse := func() { s.askFiles(s.dlg.chooseFiles, do) }
	p := s.ws.Project
	if p == nil || s.ws.Implicit {
		browse()
		return
	}
	start := ""
	if st, err := os.Stat(filepath.Join(p.Root, "assets")); err == nil && st.IsDir() {
		start = "assets/"
	}
	s.ask(s.tr.T("disk_import_prompt"), start, []askButton{{label: s.tr.T("newproj_browse"), act: browse}}, func(text string) {
		var paths []string
		for _, part := range splitImportPaths(text) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if len(paths) >= maxImportPaths {
				break
			}
			abs, err := s.resolveUserPath(part)
			if err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": part, "Err": s.osErrText(err)})
				return
			}
			if st, err := os.Stat(abs); err != nil || st.IsDir() {
				s.status = s.tr.TF("disk_import_not_file", map[string]any{"Name": part})
				return
			}
			paths = append(paths, abs)
		}
		if len(paths) == 0 {
			return
		}
		do(paths)
	})
	s.gfx.ask.wide = true
}

// diskImportMany puts host files on the disk as one change.
func (s *state) diskImportMany(t *diskTab, paths []string) bool {
	added, first := t.importFiles(paths)
	ok := s.diskImported(t, added, first, len(paths))
	if ok && len(paths) == 1 {
		s.status = s.tr.TF("disk_imported", map[string]any{"Name": filepath.Base(paths[0])})
	}
	return ok
}

// diskImported reports the result of an import of want files.
func (s *state) diskImported(t *diskTab, added int, first error, want int) bool {
	switch {
	case added == 0:
		if first != nil {
			s.diskFail(first)
		}
		return false
	case added < want:
		s.status = s.tr.TF("disk_imported_some", map[string]any{"N": added, "Of": want, "Err": s.diskErr(first)})
	case want == 1:
		s.status = s.tr.TF("disk_imported", map[string]any{"Name": "1"})
	default:
		s.status = s.tr.TF("disk_imported_n", map[string]any{"N": added})
	}
	s.diskChanged(t)
	return added == want
}

// diskImport puts a host file on the disk.
func (s *state) diskImport(t *diskTab, path string) bool {
	return s.diskImportMany(t, []string{path})
}

// diskExportDialog asks for a folder and writes the selected file there.
func (s *state) diskExportDialog(t *diskTab) {
	if _, ok := s.selEntry(t); !ok {
		return
	}
	i := t.sel
	s.ask1(s.dlg.chooseFolder, func(dir string) { s.diskExport(t, i, dir) })
}

func (s *state) diskExport(t *diskTab, i int, dir string) bool {
	p, err := t.exportTo(i, dir)
	if err != nil {
		s.diskFail(err)
		return false
	}
	s.status = s.tr.TF("disk_exported", map[string]any{"Name": filepath.Base(p), "Dir": dir})
	s.notifyWritten(p, false)
	s.expReload(dir)
	return true
}

// diskMenu is the context menu of an entry.
func (s *state) diskMenu(t *diskTab, i int, at image.Point) {
	t.sel = i
	e := t.ents[i]
	w := t.writable()
	wi := t.imgWritable()
	items := []menuItem{}
	items = append(items,
		menuItem{label: s.tr.T("disk_btn_run"), disabled: e.Type != disk.PRG || !e.Closed, act: func() { s.diskRunEntry(t) }},
		menuItem{label: s.tr.T("disk_btn_run_disk"), act: func() { s.diskRunDisk(t) }},
		menuItem{sep: true})
	if e.Type == disk.CBM {
		items = append(items, menuItem{label: s.tr.T("disk_btn_open"), act: func() { s.diskEnter(t, i) }}, menuItem{sep: true})
	}
	items = append(items,
		menuItem{label: s.tr.T("disk_btn_export"), disabled: e.IsSeparator() || e.Type == disk.CBM, act: func() { s.diskExportDialog(t) }},
		menuItem{label: s.tr.T("disk_btn_import"), disabled: !w, act: func() { s.diskImportDialog(t) }},
		menuItem{label: s.tr.T("disk_btn_new"), disabled: !wi, act: func() { s.diskNew(t) }},
		menuItem{label: s.tr.T("disk_btn_records"), disabled: e.Type != disk.REL, act: func() { s.diskRecords(t) }},
		menuItem{sep: true},
		menuItem{label: s.tr.T("disk_btn_rename"), disabled: !w, act: func() { s.diskRename(t) }},
		menuItem{label: s.tr.T("disk_btn_type"), disabled: !wi || e.Type > disk.USR || e.IsSeparator(), act: func() { s.diskCycleType(t) }},
		menuItem{label: s.tr.T("disk_btn_lock"), disabled: !wi, act: func() { s.diskToggleLock(t) }},
		menuItem{label: s.tr.T("disk_btn_up"), disabled: !w || i == 0, act: func() { s.diskMove(t, -1) }},
		menuItem{label: s.tr.T("disk_btn_down"), disabled: !w || i == len(t.ents)-1, act: func() { s.diskMove(t, 1) }},
		menuItem{label: s.tr.T("disk_btn_sep"), disabled: !wi, act: func() { s.diskSeparator(t) }},
		menuItem{sep: true},
		menuItem{label: s.tr.T("disk_btn_delete"), disabled: !w, act: func() { s.diskDelete(t) }})
	s.openContext(items, at)
}

// splitImportPaths splits the typed import paths at commas. A name that has a
// comma itself is put in double quotes ("a,b.prg"); the quotes are dropped.
// An unclosed quote runs to the end of the text.
func splitImportPaths(text string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for _, r := range text {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	return append(out, cur.String())
}
