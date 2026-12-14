//go:build !windows

package ide

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// trash moves path to the user's trash: ~/.Trash on macOS, the XDG trash
// (files and info) on other systems. A move to another file system fails
// with ErrNoTrash.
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
			return "", "", ErrNoTrash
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
		return "", "", ErrNoTrash
	}
	return dst, infoPath, nil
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
