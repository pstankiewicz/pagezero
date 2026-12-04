// Package document ties a file on disk to a buffer and its language.
package document

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/lang"
	"pagezero/internal/syntax"
)

// MaxSize is the largest file the editor opens. C64 sources are small;
// this guards against opening a disk image or a log by mistake.
const MaxSize = 64 << 20

// ErrTooLarge is returned for files over MaxSize.
var ErrTooLarge = fmt.Errorf("document: file larger than %d MB", MaxSize>>20)

// Document is an open file.
type Document struct {
	Path string // empty for a new, unsaved document
	Buf  *buffer.Buffer
	Lang lang.Language
	HL   *syntax.Highlighter // nil for plain text
}

// New returns an empty, unsaved document.
func New() *Document {
	return &Document{Buf: buffer.New(nil), Lang: lang.PlainText}
}

// Open reads a file.
func Open(path string) (*Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("document: %s is not a regular file", path)
	}
	if st.Size() > MaxSize {
		return nil, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSize {
		return nil, ErrTooLarge
	}
	d := &Document{Path: path, Buf: buffer.New(data), Lang: lang.ForPath(path)}
	if d.Lang.Lexer != nil {
		d.HL = syntax.NewHighlighter(d.Lang.Lexer)
	}
	return d, nil
}

// Name returns the file name for display.
func (d *Document) Name() string {
	if d.Path == "" {
		return ""
	}
	return filepath.Base(d.Path)
}

// Save writes the document to its path. It writes a temporary file next
// to the target and renames it, so a failed save never leaves a truncated
// file, and keeps the file's permissions.
func (d *Document) Save() error {
	if d.Path == "" {
		return errors.New("document: no path")
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(d.Path); err == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(d.Path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(d.Path)+".pagezero-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if err := d.Buf.Encode(tmp); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpName, d.Path); err != nil {
		return err
	}
	ok = true
	d.Buf.MarkSaved()
	return nil
}

// SaveAs writes the document to a new path and makes that its path. The
// language follows the new extension; when it changes, HL is replaced (the
// caller must give it to the views). On an error the document is unchanged.
func (d *Document) SaveAs(path string) error {
	old := d.Path
	d.Path = path
	if err := d.Save(); err != nil {
		d.Path = old
		return err
	}
	if l := lang.ForPath(path); l.Name != d.Lang.Name {
		d.Lang = l
		d.HL = nil
		if l.Lexer != nil {
			d.HL = syntax.NewHighlighter(l.Lexer)
		}
	}
	return nil
}
