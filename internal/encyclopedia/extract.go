package encyclopedia

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"pagezero/internal/project"
)

// ErrNotEmpty is returned when the target folder holds something already.
var ErrNotEmpty = errors.New("the folder is not empty")

// StepFiles returns the files of a step as a project: the step's own files,
// plus a pagezero.toml (one built-in assembler target "main" for
// src/main.asm) and a README.md when the step has none.
func (e *Entry) StepFiles(step string) ([]File, error) {
	s := e.Step(step)
	if s == nil {
		return nil, fmt.Errorf("%s has no step %s", e.ID, step)
	}
	out := append([]File(nil), s.Files...)
	if _, ok := s.File("pagezero.toml"); !ok {
		out = append(out, File{Path: "pagezero.toml", Data: []byte(stepProject(e.ID, step))})
	}
	if _, ok := s.File("README.md"); !ok {
		out = append(out, File{Path: "README.md", Data: []byte(stepReadme(e, step))})
	}
	return out, nil
}

func stepProject(id, step string) string {
	return "name = " + strconv.Quote(id+"-step-"+step) + "\n" +
		"machine = \"c64\"\n\n" +
		"[[targets]]\n" +
		"name = \"main\"\n" +
		"language = \"asm\"\n" +
		"assembler = \"zpasm\"\n" +
		"sources = [\"src/main.asm\"]\n"
}

func stepReadme(e *Entry, step string) string {
	return "# " + e.Title.EN + ", step " + step + "\n\n" +
		e.Summary.EN + "\n\n" +
		"This project is step " + step + " of the entry \"" + e.Title.EN + "\" of the PageZero\n" +
		"encyclopedia (Help > Encyclopedia), which explains it line by line.\n"
}

// Extract writes a step as a project into dir, which must not exist or be
// empty. Nothing is overwritten and nothing is written outside dir; on a
// failure what was made is removed again.
func (e *Entry) Extract(step, dir string) error {
	fl, err := e.StepFiles(step)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	var made []string
	created := false
	undo := func() {
		if created {
			_ = os.RemoveAll(dir)
			return
		}
		for i := len(made) - 1; i >= 0; i-- {
			_ = os.Remove(made[i])
		}
	}
	switch ents, err := os.ReadDir(dir); {
	case err == nil:
		if len(ents) > 0 {
			return ErrNotEmpty
		}
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		created = true
	default:
		return err
	}
	for _, f := range fl {
		if err := project.CheckRelPath(f.Path); err != nil {
			undo()
			return fmt.Errorf("%s step %s: %q: %w", e.ID, step, f.Path, err)
		}
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			undo()
			return err
		}
		if !project.Inside(dir, p) {
			undo()
			return fmt.Errorf("%s step %s: %q leaves the folder", e.ID, step, f.Path)
		}
		fh, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, err = fh.Write(f.Data)
			if cerr := fh.Close(); err == nil {
				err = cerr
			}
			made = append(made, p)
		}
		if err != nil {
			undo()
			return err
		}
	}
	return nil
}
