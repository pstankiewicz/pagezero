package fsutil

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// ErrBrokenLink is returned when the path is a symbolic link whose target
// does not exist: there is no file to save into.
var ErrBrokenLink = errors.New("document: the link points to a missing file")

// TempError is a failure to create the temporary file next to the target,
// so the folder is the problem and not the file.
type TempError struct {
	Dir string
	Err error
}

func (e *TempError) Error() string { return e.Err.Error() }
func (e *TempError) Unwrap() error { return e.Err }

// ResolveLink returns the file a save of path writes: path itself, or the
// target when path is a symbolic link. link reports which. A link to a missing
// file gives ErrBrokenLink. Where the system cannot resolve the link (a
// Windows junction or reparse point it refuses to follow), the path itself is
// used.
func ResolveLink(path string) (target string, link bool, err error) {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return path, false, nil
	}
	real, err := filepath.EvalSymlinks(path)
	if err == nil {
		return real, true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return path, true, ErrBrokenLink
	}
	return path, false, nil
}

// WriteAtomic writes a file through fill: a temporary file next to the
// target, renamed over it. A symbolic link at path is followed, so the link
// stays and its target is replaced. The permissions of an existing file are
// kept, perm is used for a new one.
//
// A rename would break two things, so then the target is written in place:
// a file with more than one hard link (the other names would keep the old
// text), and a file whose owner or group the new file cannot be given (the
// process may not chown). The in-place write first keeps a copy of the old
// bytes and puts them back when the write fails, so a failed save still never
// leaves a truncated file. Extended attributes (macOS Finder tags, the
// quarantine flag) are not copied by the rename path; they are kept only when
// the file is written in place.
func WriteAtomic(path string, perm os.FileMode, fill func(io.Writer) error) error {
	w, err := PrepareAtomic(path, perm, fill)
	if err != nil {
		return err
	}
	return w.Commit()
}

// PendingWrite is a file written to a temporary name and not yet put in place.
// Commit puts it in place; Discard removes it. Exactly one of them must be
// called.
type PendingWrite struct {
	target, tmp, dir string
	mode             os.FileMode
	inPlace          bool
	done             bool
}

// PrepareAtomic is the first half of WriteAtomic: it writes the new bytes to a
// temporary file next to the target and decides how Commit will put them in
// place. Nothing at path changes yet, so a set of files can be prepared first
// and committed only when every one of them was written.
func PrepareAtomic(path string, perm os.FileMode, fill func(io.Writer) error) (*PendingWrite, error) {
	target, _, err := ResolveLink(path)
	if err != nil {
		return nil, err
	}
	mode := perm
	st, statErr := os.Stat(target)
	if statErr == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, tempPattern(target))
	if err != nil {
		return nil, &TempError{Dir: dir, Err: err}
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if err := fill(tmp); err != nil {
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return nil, err
	}
	inPlace := false
	if statErr == nil && st.Mode().IsRegular() {
		inPlace = fileLinks(target, st) > 1 || keepOwner(tmpName, st) != nil
	}
	ok = true
	return &PendingWrite{target: target, tmp: tmpName, dir: dir, mode: mode, inPlace: inPlace}, nil
}

// Discard removes the temporary file; the target is untouched.
func (w *PendingWrite) Discard() {
	if w == nil || w.done {
		return
	}
	w.done = true
	os.Remove(w.tmp)
}

// Commit puts the prepared bytes in place (a rename, or an in-place write for
// a hard-linked file or an owner that cannot be kept) and removes the
// temporary file.
func (w *PendingWrite) Commit() error {
	if w.done {
		return errors.New("fsutil: the write is already done")
	}
	w.done = true
	if w.inPlace {
		defer os.Remove(w.tmp)
		return rewriteInPlace(w.target, w.tmp, w.dir, w.mode)
	}
	if runtime.GOOS == "windows" && w.mode&0o200 == 0 {
		// Windows refuses to replace a file with the read-only attribute.
		if err := os.Chmod(w.target, w.mode|0o200); err != nil {
			os.Remove(w.tmp)
			return err
		}
		defer os.Chmod(w.target, w.mode)
	}
	if err := os.Rename(w.tmp, w.target); err != nil {
		os.Remove(w.tmp)
		return err
	}
	return nil
}

// SetFile is one file of WriteSet.
type SetFile struct {
	Path string
	Data []byte
}

// WriteSet writes several files so that a failure to write any of them leaves
// every old file as it was: all are written to temporary files first, and only
// when that worked are they put in place (each as WriteAtomic does). It is not
// a transaction: a failure while putting the files in place, after every
// temporary file was written, can leave some of them new.
func WriteSet(files []SetFile, perm os.FileMode) error {
	pending := make([]*PendingWrite, 0, len(files))
	for _, f := range files {
		data := f.Data
		w, err := PrepareAtomic(f.Path, perm, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
		if err != nil {
			for _, p := range pending {
				p.Discard()
			}
			return err
		}
		pending = append(pending, w)
	}
	for i, w := range pending {
		if err := w.Commit(); err != nil {
			for _, p := range pending[i+1:] {
				p.Discard()
			}
			return err
		}
	}
	return nil
}

// rewriteInPlace replaces the bytes of target with those of the file at src,
// keeping the inode (hard links, owner, extended attributes). The old bytes
// are copied to a temporary file first and written back when the write fails;
// if even that fails, the copy is left next to the target and named in the
// error.
func rewriteInPlace(target, src, dir string, mode os.FileMode) error {
	if mode&0o200 == 0 {
		if err := os.Chmod(target, mode|0o200); err != nil {
			return err
		}
		defer os.Chmod(target, mode)
	}
	old, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	bak, err := os.CreateTemp(dir, backupPattern(target))
	if err != nil {
		return &TempError{Dir: dir, Err: err}
	}
	bakName := bak.Name()
	_, werr := bak.Write(old)
	if serr := bak.Sync(); werr == nil {
		werr = serr
	}
	if cerr := bak.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(bakName)
		return werr
	}
	data, err := os.ReadFile(src)
	if err != nil {
		os.Remove(bakName)
		return err
	}
	if err := writeTruncate(target, data); err != nil {
		if rerr := writeTruncate(target, old); rerr != nil {
			return fmt.Errorf("%w (the old text is kept in %s)", err, bakName)
		}
		os.Remove(bakName)
		return err
	}
	os.Remove(bakName)
	return nil
}

func writeTruncate(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
