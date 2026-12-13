package ide

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/project"
)

// MaxDirEntries bounds how many entries of one folder the explorer lists.
const MaxDirEntries = 5000

// Entry is one file or folder in a listing.
type Entry struct {
	Name string
	Path string // absolute
	Dir  bool
	// Dim marks what the explorer draws dimmed: hidden files and the build
	// output folders.
	Dim bool
}

// skipped names are never listed: version-control internals and the files
// file managers make.
var skipped = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".DS_Store": true, "Thumbs.db": true, "desktop.ini": true,
}

// ListDir lists a folder: folders first, then files, each group sorted by
// name ignoring case. It reads one folder only (the explorer loads a folder
// when it is expanded) and stops at MaxDirEntries; truncated says so. dimDirs
// holds absolute paths of folders to dim, such as the build output.
func ListDir(dir string, dimDirs map[string]bool) (entries []Entry, truncated bool, err error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, false, err
	}
	for _, de := range des {
		name := de.Name()
		if skipped[name] {
			continue
		}
		if len(entries) >= MaxDirEntries {
			truncated = true
			break
		}
		p := filepath.Join(dir, name)
		isDir := de.IsDir()
		if !isDir && de.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				isDir = true
			}
		}
		e := Entry{Name: name, Path: p, Dir: isDir}
		e.Dim = strings.HasPrefix(name, ".") || (isDir && dimDirs[p])
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	return entries, truncated, nil
}

// BuildDirs returns the absolute paths of the folders a project builds into:
// the folder of every target's output, below the root. Nothing for no project.
func BuildDirs(p *project.Project) map[string]bool {
	m := map[string]bool{}
	if p == nil {
		return m
	}
	for _, t := range p.Targets {
		out := t.Output
		if out == "" {
			continue
		}
		dir := filepath.Dir(filepath.FromSlash(out))
		if dir == "." || dir == "" {
			continue
		}
		// The first element: "build/x/y.prg" dims "build".
		first := strings.Split(filepath.ToSlash(dir), "/")[0]
		m[filepath.Join(p.Root, first)] = true
	}
	return m
}

// ValidName checks a file or folder name typed by the user: one element,
// valid on every OS (the rules of project paths).
func ValidName(name string) error {
	if name == "" {
		return errors.New("the name is empty")
	}
	if strings.ContainsAny(name, `/\`) {
		return errors.New("the name must not contain / or \\")
	}
	if len(name) > 255 {
		return errors.New("the name is too long")
	}
	return project.CheckRelPath(name)
}

// JoinInside returns dir/name after checking that name is a valid single
// element and that the result stays inside root (symbolic links resolved).
// dir must be absolute.
func JoinInside(root, dir, name string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	p := filepath.Join(dir, name)
	if !project.Inside(root, p) {
		return "", fmt.Errorf("%q is outside the folder %s", name, root)
	}
	return p, nil
}

// CreateFile makes an empty file; it fails if the name is taken.
func CreateFile(root, dir, name string) (string, error) {
	p, err := JoinInside(root, dir, name)
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	return p, f.Close()
}

// CreateFolder makes a folder; it fails if the name is taken.
func CreateFolder(root, dir, name string) (string, error) {
	p, err := JoinInside(root, dir, name)
	if err != nil {
		return "", err
	}
	return p, os.Mkdir(p, 0o755)
}

// Rename gives path a new name in the same folder; it fails if the new name
// is taken (a case-only change on a case-insensitive file system is allowed).
func Rename(root, path, name string) (string, error) {
	p, err := JoinInside(root, filepath.Dir(path), name)
	if err != nil {
		return "", err
	}
	if !project.Inside(root, path) {
		return "", errors.New("the file is outside the project folder")
	}
	if p == path {
		return p, nil
	}
	if st, err := os.Lstat(p); err == nil {
		if old, err := os.Lstat(path); err != nil || !os.SameFile(st, old) {
			return "", fmt.Errorf("%q already exists", name)
		}
	}
	return p, os.Rename(path, p)
}

// ErrExists is returned by Move when the target folder already has an entry
// with that name; nothing is overwritten.
var ErrExists = errors.New("already exists in the target folder")

// Move puts path into the folder destDir, keeping its name, and returns the new
// path. Both must be inside root (symbolic links resolved) and root itself
// cannot be moved. A folder cannot go into itself, and an existing entry of the
// same name is never replaced (ErrExists). Moving into the folder it is in is
// not a change.
func Move(root, path, destDir string) (string, error) {
	if filepath.Clean(path) == filepath.Clean(root) || !project.Inside(root, path) {
		return "", errors.New("the file is outside the project folder")
	}
	if st, err := os.Stat(destDir); err != nil || !st.IsDir() {
		return "", errors.New("the target is not a folder")
	}
	name := filepath.Base(path)
	dest, err := JoinInside(root, destDir, name)
	if err != nil {
		return "", err
	}
	if PathKey(filepath.Dir(path)) == PathKey(destDir) {
		return path, nil
	}
	if st, err := os.Lstat(path); err == nil && st.IsDir() {
		k := PathKey(path) + string(filepath.Separator)
		if d := PathKey(destDir); d == PathKey(path) || strings.HasPrefix(d+string(filepath.Separator), k) {
			return "", errors.New("a folder cannot be moved into itself")
		}
	}
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("%q %w", name, ErrExists)
	}
	return dest, os.Rename(path, dest)
}

// ErrNoTrash is returned by Trash when the OS has no trash this program can
// reach (the caller asks the user before deleting for good).
var ErrNoTrash = errors.New("no trash available")

// Remove deletes a file or a folder with its contents for good, after
// checking it lies inside root and is not root itself.
func Remove(root, path string) error {
	if err := checkRemovable(root, path); err != nil {
		return err
	}
	return os.RemoveAll(path)
}

func checkRemovable(root, path string) error {
	if filepath.Clean(path) == filepath.Clean(root) || !project.Inside(root, path) {
		return errors.New("refusing to delete outside the project folder")
	}
	return nil
}

// MoveToTrash moves a file or folder to the OS trash. It returns ErrNoTrash
// when that is not possible here; nothing was changed then.
func MoveToTrash(root, path string) error {
	if err := checkRemovable(root, path); err != nil {
		return err
	}
	if TrashHook != nil {
		return TrashHook(path)
	}
	return trash(path)
}

// TrashHook replaces the OS trash when set. Tests use it so that they never
// touch the real trash of the user running them.
var TrashHook func(path string) error

// PathKey is what a path is compared by: lower case on the file systems that
// ignore case.
func PathKey(p string) string {
	p = filepath.Clean(p)
	if project.FoldCase() {
		return strings.ToLower(p)
	}
	return p
}

// RelSlash returns path relative to root with slashes, or "" when path is
// outside root.
func RelSlash(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// maxDupEntries bounds how many entries Duplicate copies from a folder.
const maxDupEntries = 20000

// DuplicateName picks a free name next to path: "a.asm" becomes
// "a copy.asm", then "a copy 2.asm", and so on.
func DuplicateName(path string) string {
	dir, base := filepath.Split(path)
	ext := filepath.Ext(base)
	st, err := os.Lstat(path)
	if err == nil && st.IsDir() {
		ext = ""
	}
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		suffix := " copy"
		if i > 1 {
			suffix = fmt.Sprintf(" copy %d", i)
		}
		p := filepath.Join(dir, stem+suffix+ext)
		if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
}

// Duplicate copies a file or a folder (with its contents) to a free name
// next to it and returns the new path. Symbolic links are not followed and
// not copied. Both ends must lie inside root.
func Duplicate(root, path string) (string, error) {
	if err := checkRemovable(root, path); err != nil {
		return "", errors.New("refusing to copy outside the project folder")
	}
	st, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("symbolic links are not copied")
	}
	dst := DuplicateName(path)
	if !project.Inside(root, dst) {
		return "", errors.New("the copy would be outside the project folder")
	}
	count := 0
	if err := copyTree(path, dst, st, &count, 0); err != nil {
		_ = os.RemoveAll(dst)
		return "", err
	}
	return dst, nil
}

func copyTree(src, dst string, st os.FileInfo, count *int, depth int) error {
	if *count++; *count > maxDupEntries || depth > 64 {
		return errors.New("too many entries to copy")
	}
	if st.IsDir() {
		if err := os.Mkdir(dst, 0o755); err != nil {
			return err
		}
		des, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range des {
			info, err := de.Info()
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 || !(info.IsDir() || info.Mode().IsRegular()) {
				continue
			}
			if err := copyTree(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name()), info, count, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if !st.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
