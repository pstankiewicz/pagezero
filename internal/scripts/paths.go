package scripts

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// Files are read with the rules of project paths: a relative path with "/"
// between folders, no "..", no drive letter, colon or backslash (see
// project.CheckRelPath), and the file, with symbolic links followed, must be
// inside the folder.

var (
	errNoRoot  = errors.New("no project folder is open")
	errOutside = errors.New("the path leads outside the project folder")
)

// resolve turns a project path into an absolute one inside root. An empty
// path or "." is the root itself.
func resolve(root, rel string) (string, error) {
	if root == "" {
		return "", errNoRoot
	}
	rel = strings.TrimSuffix(rel, "/")
	if rel == "" || rel == "." {
		return root, nil
	}
	if err := project.CheckRelPath(rel); err != nil {
		return "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if !project.Inside(root, abs) {
		return "", errOutside
	}
	return abs, nil
}

// ReadFile reads a file of the project folder root, at most MaxReadFile
// bytes.
func ReadFile(root, rel string) ([]byte, error) {
	abs, err := resolve(root, rel)
	if err != nil {
		return nil, err
	}
	return readRegular(abs, MaxReadFile)
}

// ListFiles lists a folder of the project: the names, sorted, with "/" after
// a folder's name, at most MaxListFiles of them. Names that start with a dot
// are left out.
func ListFiles(root, rel string) ([]string, error) {
	abs, err := resolve(root, rel)
	if err != nil {
		return nil, err
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New("not a folder")
	}
	var out []string
	for len(out) < MaxListFiles {
		ents, err := f.ReadDir(256)
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), ".") || len(out) == MaxListFiles {
				continue
			}
			n := e.Name()
			if e.IsDir() {
				n += "/"
			}
			out = append(out, n)
		}
		if err != nil || len(ents) == 0 {
			break
		}
	}
	slices.Sort(out)
	return out, nil
}
