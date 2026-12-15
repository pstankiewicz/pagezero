//go:build !windows

package ide

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// trash moves path to the user's trash: ~/.Trash on macOS, the XDG trash
// (files and info) on other systems. An item on another file system goes to
// the trash of that volume (see trashInVolume); only when that is not possible
// either does the move fail with ErrNoTrash. A permission error is returned as
// it is, not as "no trash".
func trash(path string) error {
	_, _, err := trashTo(path)
	return err
}

// trashUndo is trash that also returns a function putting the entry back.
func trashUndo(path string) (func() error, error) {
	dst, info, err := trashTo(path)
	if err != nil {
		return nil, err
	}
	abs, aerr := filepath.Abs(path)
	if aerr != nil {
		return nil, nil
	}
	return func() error {
		if _, err := os.Lstat(abs); err == nil {
			return ErrExists
		}
		if err := os.Rename(dst, abs); err != nil {
			return err
		}
		if info != "" {
			_ = os.Remove(info)
		}
		return nil
	}, nil
}

// trashTo moves path to the trash and returns where it went and its info
// file ("" on macOS).
func trashTo(path string) (dst, infoPath string, err error) {
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", ErrNoTrash
		}
		dir := filepath.Join(home, ".Trash")
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return "", "", ErrNoTrash
		}
		dst := uniqueIn(dir, filepath.Base(path))
		if err := os.Rename(path, dst); err != nil {
			return trashFailed(path, err)
		}
		return dst, "", nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", ErrNoTrash
		}
		data = filepath.Join(home, ".local", "share")
	}
	files, info := filepath.Join(data, "Trash", "files"), filepath.Join(data, "Trash", "info")
	if os.MkdirAll(files, 0o700) != nil || os.MkdirAll(info, 0o700) != nil {
		return "", "", ErrNoTrash
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", ErrNoTrash
	}
	dst = uniqueIn(files, filepath.Base(path))
	name := filepath.Base(dst)
	meta := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: abs}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
	infoPath = filepath.Join(info, name+".trashinfo")
	if err := os.WriteFile(infoPath, []byte(meta), 0o600); err != nil {
		return "", "", ErrNoTrash
	}
	if err := os.Rename(path, dst); err != nil {
		_ = os.Remove(infoPath)
		return trashFailed(path, err)
	}
	return dst, infoPath, nil
}

// trashFailed turns a failed rename into the right answer: another file
// system (EXDEV) tries the trash of the volume of path, a permission error is
// reported as it is, anything else is "no trash here".
func trashFailed(path string, err error) (dst, infoPath string, _ error) {
	switch {
	case errors.Is(err, syscall.EXDEV):
		abs, aerr := filepath.Abs(path)
		if aerr != nil {
			return "", "", ErrNoTrash
		}
		top := mountPoint(abs)
		if top == "" {
			return "", "", ErrNoTrash
		}
		return trashInVolume(abs, top, runtime.GOOS != "darwin")
	case errors.Is(err, fs.ErrPermission):
		return "", "", err
	}
	return "", "", ErrNoTrash
}

// mountPoint is the top folder of the file system that holds path: the
// highest parent that is on the same device. "" when it cannot be found.
func mountPoint(path string) string {
	dev := func(p string) (uint64, bool) {
		st, err := os.Lstat(p)
		if err != nil {
			return 0, false
		}
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok {
			return 0, false
		}
		return uint64(sys.Dev), true
	}
	d, ok := dev(path)
	if !ok {
		return ""
	}
	cur := filepath.Dir(path)
	for i := 0; i < 4096; i++ {
		next := filepath.Dir(cur)
		if next == cur {
			return cur
		}
		if nd, ok := dev(next); !ok || nd != d {
			return cur
		}
		cur = next
	}
	return ""
}

// trashInVolume moves abs into the trash that belongs to the volume mounted at
// top: <top>/.Trash-<uid> (files and info, as the XDG trash spec says) or, on
// macOS, <top>/.Trashes/<uid>. The info file of the XDG trash holds the path
// relative to top. A volume that cannot hold a trash folder gives ErrNoTrash.
func trashInVolume(abs, top string, xdg bool) (dst, infoPath string, err error) {
	uid := strconv.Itoa(os.Getuid())
	if !xdg {
		// <top>/.Trashes is normally root-owned and sticky; only the folder of
		// this user below it must be ours and no symlink.
		parent := filepath.Join(top, ".Trashes")
		dir := filepath.Join(parent, uid)
		if os.MkdirAll(parent, 0o755) != nil || !mkOwnDir(dir) {
			return "", "", ErrNoTrash
		}
		dst = uniqueIn(dir, filepath.Base(abs))
		if err := os.Rename(abs, dst); err != nil {
			return trashVolumeErr(err)
		}
		return dst, "", nil
	}
	base := filepath.Join(top, ".Trash-"+uid)
	files, info := filepath.Join(base, "files"), filepath.Join(base, "info")
	if !mkOwnDir(base) || !mkOwnDir(files) || !mkOwnDir(info) {
		return "", "", ErrNoTrash
	}
	rel, rerr := filepath.Rel(top, abs)
	if rerr != nil {
		return "", "", ErrNoTrash
	}
	dst = uniqueIn(files, filepath.Base(abs))
	meta := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: filepath.ToSlash(rel)}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
	infoPath = filepath.Join(info, filepath.Base(dst)+".trashinfo")
	if err := os.WriteFile(infoPath, []byte(meta), 0o600); err != nil {
		return "", "", ErrNoTrash
	}
	if err := os.Rename(abs, dst); err != nil {
		_ = os.Remove(infoPath)
		return trashVolumeErr(err)
	}
	return dst, infoPath, nil
}

// mkOwnDir creates dir (its parent exists) unless it is there, and checks it
// with ownDir. Mkdir does not follow a link that sits at dir, so nothing is
// created through one.
func mkOwnDir(dir string) bool {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return false
	}
	return ownDir(dir)
}

// ownDir tells that dir is a real folder (not a symlink) owned by the current
// user. MkdirAll follows symlinks, so another user could have planted a link
// where the volume trash should be.
func ownDir(dir string) bool {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(sys.Uid) == os.Getuid()
}

func trashVolumeErr(err error) (string, string, error) {
	if errors.Is(err, fs.ErrPermission) {
		return "", "", err
	}
	return "", "", ErrNoTrash
}

// uniqueIn returns a path in dir for name that does not exist yet: name, or
// "name 2", "name 3"... before the extension.
func uniqueIn(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 10000; i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s %d%s", stem, i, ext))
		if _, err := os.Lstat(p); err != nil {
			return p
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s %d%s", stem, time.Now().UnixNano(), ext))
}
