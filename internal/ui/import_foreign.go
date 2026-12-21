package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/foreignproj"
)

// File > Import from C64 Studio / CBM prg Studio: pick the project file of
// the other IDE, pick the target folder, convert in the background, open the
// result. Package foreignproj does the work and never touches the original.

// importForeignProject asks for the project file, then offers a folder next
// to the original (Import here, the default) or the native folder dialog.
func (s *state) importForeignProject() {
	s.ask1(s.dlg.chooseFile, func(file string) {
		dest := suggestForeignDest(file)
		s.showModal(s.tr.T("cmd_file_importProject"), s.tr.TF("status_import_dest", map[string]any{"Dir": dest}),
			modalBtn{label: s.tr.T("status_import_here"), def: true, act: func() { s.doImportForeign(file, dest) }},
			modalBtn{label: s.tr.T("status_import_choose"), act: func() {
				s.ask1(s.dlg.chooseFolder, func(d string) { s.doImportForeign(file, d) })
			}},
			modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
	})
}

// suggestForeignDest is the folder an import goes into by default: next to
// the folder of the original project, named after the project file with
// "-pagezero" added (and -2, -3, ... while that is taken). The importer
// refuses a folder inside the original, so the suggestion is a sibling.
func suggestForeignDest(file string) string {
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" || name == "." {
		name = "project"
	}
	parent := filepath.Dir(filepath.Dir(file))
	dest := filepath.Join(parent, name+"-pagezero")
	for i := 2; i < 100; i++ {
		if _, err := os.Lstat(dest); err != nil {
			break
		}
		dest = filepath.Join(parent, name+"-pagezero-"+strconv.Itoa(i))
	}
	return dest
}

func (s *state) doImportForeign(file, dest string) {
	s.status = s.tr.T("status_import_working")
	tr := s.tr
	s.bg(func() func() {
		dir, res, err := foreignproj.ImportIn(file, dest, tr)
		return func() {
			switch {
			case errors.Is(err, foreignproj.ErrFormat):
				s.status = s.tr.T("status_import_format")
			case errors.Is(err, foreignproj.ErrTargetInSrc):
				s.status = s.tr.T("status_import_inside")
			case err != nil:
				s.status = s.tr.TF("status_import_failed", map[string]any{"Err": s.osErrText(err)})
			default:
				msg := s.tr.TF("status_import_done", map[string]any{"Name": res.Name})
				if n := len(res.Warnings); n > 0 {
					// The first warning goes into the text, so the user can
					// decide before opening the report.
					first := res.FirstWarning(tr)
					if r := []rune(first); len(r) > 120 {
						first = string(r[:119]) + "…"
					}
					msg = s.tr.TF("status_import_warned", map[string]any{"Name": res.Name, "Warnings": n, "First": first})
				}
				s.status = msg
				report := filepath.Join(dir, "IMPORT.md")
				s.openFolderThen(dir, func() {
					kind := toastSuccess
					if len(res.Warnings) > 0 {
						kind = toastWarning
					}
					s.status = msg
					s.notify(notice{kind: kind, key: "import-report", text: msg, sticky: len(res.Warnings) > 0,
						acts: []toastAct{{label: s.tr.T("status_import_report"), primary: true, act: func() { s.openPath(report) }}}})
				})
			}
		}
	})
}
