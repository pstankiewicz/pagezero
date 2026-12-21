package fsutil

import (
	"errors"
	"io"
	"os"
)

// ErrNotRegular means a path is not a regular file (a folder, a FIFO, a
// device). It is returned before the file is opened, because opening a FIFO
// for reading waits until a writer shows up.
var ErrNotRegular = errors.New("not a regular file")

// OpenRegular opens a regular file for reading. It follows symbolic links
// and refuses what they lead to when it is not a regular file. The check
// comes before the open, and the open does not block on a FIFO swapped in
// between (see openNonblock); the opened file is checked once more.
func OpenRegular(path string) (*os.File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, &os.PathError{Op: "open", Path: path, Err: ErrNotRegular}
	}
	f, err := openNonblock(path)
	if err != nil {
		return nil, err
	}
	st, err = f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !st.Mode().IsRegular() {
		f.Close()
		return nil, &os.PathError{Op: "open", Path: path, Err: ErrNotRegular}
	}
	return f, nil
}

// ReadRegular is os.ReadFile for a regular file: it never blocks on a FIFO.
func ReadRegular(path string) ([]byte, error) {
	f, err := OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
