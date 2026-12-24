// Package document ties a file on disk to a buffer and its language.
package document

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/fsutil"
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
	// NotText is why the bytes are not text ("nul", "utf16" or "utf32"); a
	// document with it is read-only and never written by a text save.
	NotText string
}

// ErrNotText is returned by Save and SaveAs for a document whose file is not
// text: a text save would normalise its bytes.
var ErrNotText = errors.New("document: the file is not text")

// NotText says why data is not text for the editor: "nul" for a zero byte
// anywhere, "utf16" or "utf32" for a byte order mark of those encodings, ""
// for text. Latin-1 and PETSCII-like bytes are text: they round-trip. One
// linear pass.
func NotText(data []byte) string {
	switch {
	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xFE && data[2] == 0 && data[3] == 0,
		len(data) >= 4 && data[0] == 0 && data[1] == 0 && data[2] == 0xFE && data[3] == 0xFF:
		return "utf32"
	case len(data) >= 2 && (data[0] == 0xFF && data[1] == 0xFE || data[0] == 0xFE && data[1] == 0xFF):
		return "utf16"
	case bytes.IndexByte(data, 0) >= 0:
		return "nul"
	}
	return ""
}

// New returns an empty, unsaved document.
func New() *Document {
	return &Document{Buf: buffer.New(nil), Lang: lang.PlainText}
}

// Open reads a file.
func Open(path string) (*Document, error) {
	f, err := fsutil.OpenRegular(path)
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
	why := NotText(data)
	d := &Document{Path: path, Buf: buffer.New(data), Lang: lang.ForPath(path), NotText: why}
	if why != "" {
		d.Buf.SetReadOnly(true)
	}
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

// ErrBrokenLink is returned when the path is a symbolic link whose target
// does not exist: there is no file to save into.
var ErrBrokenLink = fsutil.ErrBrokenLink

// TempError is a failure to create the temporary file next to the target,
// so the folder is the problem and not the file.
type TempError = fsutil.TempError

// ResolveLink returns the file a save of path writes (see fsutil.ResolveLink).
func ResolveLink(path string) (target string, link bool, err error) {
	return fsutil.ResolveLink(path)
}

// WriteAtomic writes a file through fill; see fsutil.WriteAtomic.
func WriteAtomic(path string, perm os.FileMode, fill func(io.Writer) error) error {
	return fsutil.WriteAtomic(path, perm, fill)
}

// ReadOnlyFile reports whether the file Save would write has no write
// permission (the read-only attribute on Windows).
func (d *Document) ReadOnlyFile() bool {
	if d.Path == "" {
		return false
	}
	target, _, err := ResolveLink(d.Path)
	if err != nil {
		return false
	}
	st, err := os.Stat(target)
	return err == nil && st.Mode().Perm()&0o222 == 0
}

// Save writes the document to its path. It writes a temporary file next
// to the target and renames it, so a failed save never leaves a truncated
// file, and keeps the file's permissions. A symbolic link is kept and its
// target written.
func (d *Document) Save() error {
	if d.Path == "" {
		return errors.New("document: no path")
	}
	if d.NotText != "" {
		return ErrNotText
	}
	if err := WriteAtomic(d.Path, 0o644, d.Buf.Encode); err != nil {
		return err
	}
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
	d.follow(path)
	return nil
}

// Moved records that the file of the document was renamed or moved to path.
// The language follows the new extension as in SaveAs; it reports whether
// it changed (HL was replaced, the caller gives it to the views).
func (d *Document) Moved(path string) bool {
	d.Path = path
	return d.follow(path)
}

// follow sets the language of path, with a new HL when it changes.
func (d *Document) follow(path string) bool {
	l := lang.ForPath(path)
	if l.Name == d.Lang.Name {
		return false
	}
	d.Lang = l
	d.HL = nil
	if l.Lexer != nil {
		d.HL = syntax.NewHighlighter(l.Lexer)
	}
	return true
}
