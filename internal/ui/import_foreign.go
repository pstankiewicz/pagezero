package ui

import (
	"errors"

	"pagezero/internal/foreignproj"
)

// File > Import from C64 Studio / CBM prg Studio: pick the project file of
// the other IDE, pick the target folder, convert in the background, open the
// result. Package foreignproj does the work and never touches the original.

func (s *state) importForeignProject() {
	s.ask1(s.dlg.chooseFile, func(file string) {
		s.ask1(s.dlg.chooseFolder, func(dest string) { s.doImportForeign(file, dest) })
	})
}

func (s *state) doImportForeign(file, dest string) {
	s.status = s.tr.T("status_import_working")
	s.bg(func() func() {
		dir, res, err := foreignproj.Import(file, dest)
		return func() {
			switch {
			case errors.Is(err, foreignproj.ErrFormat):
				s.status = s.tr.T("status_import_format")
			case errors.Is(err, foreignproj.ErrTargetInSrc):
				s.status = s.tr.T("status_import_inside")
			case err != nil:
				s.status = s.tr.TF("status_import_failed", map[string]any{"Err": err})
			default:
				s.status = s.tr.TF("status_import_done", map[string]any{"Name": res.Name, "Warnings": len(res.Warnings)})
				s.openFolderPath(dir)
			}
		}
	})
}
