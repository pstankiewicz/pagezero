package prgimport

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"pagezero/internal/project"
)

// Errors of Write.
var (
	ErrDirBusy = errors.New("the folder exists and is not empty")
	ErrNoDir   = errors.New("no folder given")
)

// dirFree reports whether a folder does not exist or is empty.
func dirFree(dir string) bool {
	ents, err := os.ReadDir(dir)
	return errors.Is(err, fs.ErrNotExist) || err == nil && len(ents) == 0
}

// TargetDir is the folder a project goes to when the user picked dir: dir
// itself when it does not exist or is empty, else a new subfolder named
// after the project (with -2, -3, ... when taken). Nothing is created.
func TargetDir(dir, name string) string {
	if dir == "" || dirFree(dir) {
		return dir
	}
	sub := filepath.Join(dir, name)
	for i := 2; i < 100 && !dirFree(sub); i++ {
		sub = filepath.Join(dir, name+"-"+strconv.Itoa(i))
	}
	return sub
}

// Write creates the folder (which must not exist or be empty) and the files
// of the project in it. Nothing outside the folder is touched, no existing
// file is overwritten, and what was made is removed again when a step fails.
func Write(p *Project, dir string) error {
	if dir == "" {
		return ErrNoDir
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	var made []string
	undo := func() {
		for i := len(made) - 1; i >= 0; i-- {
			_ = os.Remove(made[i])
		}
	}
	switch st, err := os.Lstat(abs); {
	case err == nil:
		if !st.IsDir() { // a file, or a link, even one to a folder
			return ErrDirBusy
		}
		if !dirFree(abs) {
			return ErrDirBusy
		}
	case errors.Is(err, fs.ErrNotExist):
		parent := filepath.Dir(abs)
		if st, err := os.Stat(parent); err != nil || !st.IsDir() {
			return fmt.Errorf("the parent folder %s does not exist", parent)
		}
		if err := os.Mkdir(abs, 0o755); err != nil {
			return err
		}
		made = append(made, abs)
	default:
		return err
	}
	for _, f := range p.Files {
		if err := project.CheckRelPath(f.Path); err != nil {
			undo()
			return fmt.Errorf("%q: %w", f.Path, err)
		}
		path := filepath.Join(abs, filepath.FromSlash(f.Path))
		if !project.Inside(abs, path) {
			undo()
			return fmt.Errorf("%q leaves the project folder", f.Path)
		}
		if err := writeNew(path, f.Data, &made); err != nil {
			undo()
			return err
		}
	}
	return nil
}

// writeNew creates a file (and its folders) that does not exist yet.
func writeNew(path string, data []byte, made *[]string) error {
	var dirs []string
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil {
			break
		}
		dirs = append(dirs, d)
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := os.Mkdir(dirs[i], 0o755); err != nil {
			return err
		}
		*made = append(*made, dirs[i])
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	*made = append(*made, path)
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
