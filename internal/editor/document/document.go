// Package document ties a file on disk to a buffer and its language.
package document

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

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
	target, _, err := ResolveLink(path)
	if err != nil {
		return err
	}
	mode := perm
	st, statErr := os.Stat(target)
	if statErr == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".pagezero-*")
	if err != nil {
		return &TempError{Dir: dir, Err: err}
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
	inPlace := false
	if statErr == nil && st.Mode().IsRegular() {
		inPlace = fileLinks(target, st) > 1 || keepOwner(tmpName, st) != nil
	}
	if inPlace {
		if err := rewriteInPlace(target, tmpName, dir, mode); err != nil {
			return err
		}
		return nil
	}
	if runtime.GOOS == "windows" && mode&0o200 == 0 {
		// Windows refuses to replace a file with the read-only attribute.
		if err := os.Chmod(target, mode|0o200); err != nil {
			return err
		}
		defer os.Chmod(target, mode)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	ok = true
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
	bak, err := os.CreateTemp(dir, "."+filepath.Base(target)+".pagezero-bak-*")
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
	if l := lang.ForPath(path); l.Name != d.Lang.Name {
		d.Lang = l
		d.HL = nil
		if l.Lexer != nil {
			d.HL = syntax.NewHighlighter(l.Lexer)
		}
	}
	return nil
}
