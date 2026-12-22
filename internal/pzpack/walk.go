package pzpack

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/fsutil"
)

// Limits of a package and of a walk. They apply to export and import alike.
const (
	MaxEntries   = 20000     // files and folders
	MaxFileSize  = 64 << 20  // one file
	MaxTotalSize = 512 << 20 // all files together, uncompressed
	MaxDepth     = 64
	// MaxRatio is the largest uncompressed/compressed ratio of one entry of
	// at least RatioFloor bytes; a zip bomb is far above it.
	MaxRatio   = 500
	RatioFloor = 8 << 20
)

// BuildDir is the folder of build output at the project root. It is never
// packed.
const BuildDir = "build"

// Entry is one file, folder or symbolic link found below the project root.
type Entry struct {
	Rel     string // slash path relative to the root
	Dir     bool
	Symlink bool
	Size    int64
}

// WalkOptions tunes Walk.
type WalkOptions struct {
	// Skip lists root-relative slash paths that are left out as well (the
	// package being written, for one).
	Skip []string
	// KeepBuild includes the build folder.
	KeepBuild bool
	// KeepIgnored includes what .gitignore names.
	KeepIgnored bool
}

// Walk lists the files and folders below root in path order. It leaves out
// ".git", the build folder and what the .gitignore files name, and never
// follows a symbolic link: a link is listed (Symlink set) but not entered.
// Names that are not valid UTF-8 are returned as they are; the caller
// decides what to do with them.
func Walk(root string, opt WalkOptions) ([]Entry, error) {
	st, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", root)
	}
	w := &walker{root: root, opt: opt}
	if err := w.dir("", nil, 0); err != nil {
		return nil, err
	}
	sort.Slice(w.out, func(i, j int) bool { return w.out[i].Rel < w.out[j].Rel })
	return w.out, nil
}

// ErrTooMany is returned when a walk meets more than MaxEntries entries.
var ErrTooMany = errors.New("too many files")

type ignoreLevel struct {
	base string // slash path of the folder holding the .gitignore, "" for the root
	f    *ignoreFile
}

type walker struct {
	root string
	opt  WalkOptions
	out  []Entry
}

func (w *walker) skipped(rel string) bool {
	for _, s := range w.opt.Skip {
		if s == rel {
			return true
		}
	}
	return false
}

func (w *walker) ignored(levels []ignoreLevel, rel string, isDir bool) bool {
	res := false
	for _, l := range levels {
		sub := rel
		if l.base != "" {
			sub = strings.TrimPrefix(rel, l.base+"/")
		}
		res = l.f.match(sub, isDir, res)
	}
	return res
}

func (w *walker) dir(rel string, levels []ignoreLevel, depth int) error {
	if depth > MaxDepth {
		return fmt.Errorf("%s: folders are nested deeper than %d", rel, MaxDepth)
	}
	abs := filepath.Join(w.root, filepath.FromSlash(rel))
	ents, err := os.ReadDir(abs)
	if err != nil {
		return err
	}
	if !w.opt.KeepIgnored {
		if data, err := readSmall(filepath.Join(abs, ".gitignore"), maxIgnoreFile); err == nil {
			levels = append(levels[:len(levels):len(levels)], ignoreLevel{base: rel, f: parseIgnore(string(data))})
		}
	}
	for _, e := range ents {
		name := e.Name()
		r := name
		if rel != "" {
			r = rel + "/" + name
		}
		if fsutil.IsLeftoverName(name) || name == ".git" || (!w.opt.KeepBuild && rel == "" && name == BuildDir) || w.skipped(r) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()
		isDir := mode.IsDir()
		if !w.opt.KeepIgnored && w.ignored(levels, r, isDir) {
			continue
		}
		if len(w.out) >= MaxEntries {
			return ErrTooMany
		}
		switch {
		case mode&os.ModeSymlink != 0:
			w.out = append(w.out, Entry{Rel: r, Symlink: true})
		case isDir:
			w.out = append(w.out, Entry{Rel: r, Dir: true})
			if err := w.dir(r, levels, depth+1); err != nil {
				return err
			}
		case mode.IsRegular():
			w.out = append(w.out, Entry{Rel: r, Size: info.Size()})
		default:
			// Sockets, devices and pipes are not project files.
			w.out = append(w.out, Entry{Rel: r, Symlink: true})
		}
	}
	return nil
}

// readSmall reads a file of at most max bytes.
func readSmall(path string, max int64) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, max)
	}
	return data, nil
}
