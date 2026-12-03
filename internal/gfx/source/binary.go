package source

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Limits of binary references.
const (
	MaxBinary     = 4 << 20  // bytes read from the referenced range
	maxBinaryFile = 16 << 20 // largest file that is rewritten
	maxRefs       = 10000
	maxRefNumber  = 1 << 24
)

// BinaryRef is a reference from the source to a binary file: ACME
// !binary "file",size,skip; 64tass .binary "file",skip,size; KickAssembler
// .import binary "file",skip,size; ca65 .incbin "file",skip,size; DASM
// incbin "file".
type BinaryRef struct {
	Dialect   Dialect // the dialect the directive belongs to
	Directive string  // as written
	Path      string  // as written, without the quotes
	PathStart int     // offsets of the path text
	PathEnd   int
	Start     int // the line without its line ending
	End       int
	// Skip is the number of bytes skipped at the start of the file; Size is
	// the number of bytes taken, -1 for the rest of the file.
	Skip, Size int
	// Dynamic is set when skip or size is an expression that is not a
	// literal; the range cannot be known then.
	Dynamic bool
}

// parseRefNumber reads a literal: $hex, %bin, 0xhex, 0bbin or decimal.
func parseRefNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	base, digits := 10, s
	switch {
	case strings.HasPrefix(s, "$"):
		base, digits = 16, s[1:]
	case strings.HasPrefix(s, "%"):
		base, digits = 2, s[1:]
	case len(s) > 2 && (s[:2] == "0x" || s[:2] == "0X"):
		base, digits = 16, s[2:]
	case len(s) > 2 && (s[:2] == "0b" || s[:2] == "0B"):
		base, digits = 2, s[2:]
	}
	if digits == "" || len(digits) > 10 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(digits); i++ {
		d := digitValue(digits[i])
		if d < 0 || d >= base {
			return 0, false
		}
		n = n*base + d
		if n > maxRefNumber {
			return 0, false
		}
	}
	return n, true
}

// codeBeforeComment cuts the comment (";" or "//") that is outside quotes.
func codeBeforeComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ';':
			return line[:i]
		case c == '/' && i+1 < len(line) && line[i+1] == '/':
			return line[:i]
		}
	}
	return line
}

// parseBinaryLine reads one source line as a binary reference.
func parseBinaryLine(line string) (BinaryRef, bool) {
	code := codeBeforeComment(line)
	i := 0
	if len(code) > 0 && !isBlank(code[0]) && code[0] != '!' && code[0] != '.' {
		for i < len(code) && !isBlank(code[i]) {
			i++
		}
	}
	for i < len(code) && isBlank(code[i]) {
		i++
	}
	ds := i
	for i < len(code) && !isBlank(code[i]) && code[i] != '"' && code[i] != '\'' {
		i++
	}
	dir := code[ds:i]
	ref := BinaryRef{Directive: dir, Size: -1}
	sizeFirst := false
	switch strings.ToLower(dir) {
	case "!binary", "!bin", "!bi":
		ref.Dialect, sizeFirst = ACME, true
	case ".binary":
		ref.Dialect = Tass64
	case ".incbin":
		ref.Dialect = CA65
	case "incbin":
		ref.Dialect = DASM
	case ".import":
		j := i
		for j < len(code) && isBlank(code[j]) {
			j++
		}
		k := j
		for k < len(code) && !isBlank(code[k]) && code[k] != '"' && code[k] != '\'' {
			k++
		}
		if !strings.EqualFold(code[j:k], "binary") {
			return BinaryRef{}, false
		}
		ref.Dialect = KickAss
		ref.Directive = code[ds:k]
		i = k
	default:
		return BinaryRef{}, false
	}
	for i < len(code) && isBlank(code[i]) {
		i++
	}
	if i >= len(code) || (code[i] != '"' && code[i] != '\'') {
		return BinaryRef{}, false
	}
	q := code[i]
	e := strings.IndexByte(code[i+1:], q)
	if e <= 0 {
		return BinaryRef{}, false
	}
	ref.Path = code[i+1 : i+1+e]
	ref.PathStart, ref.PathEnd = i+1, i+1+e
	rest := code[i+1+e+1:]
	if strings.TrimSpace(rest) != "" {
		rest = strings.TrimSpace(rest)
		if rest[0] != ',' {
			return BinaryRef{}, false
		}
		parts := strings.Split(rest[1:], ",")
		if len(parts) > 2 {
			return BinaryRef{}, false
		}
		vals := [2]int{-1, -1}
		for k, p := range parts {
			if strings.TrimSpace(p) == "" {
				continue
			}
			n, ok := parseRefNumber(p)
			if !ok {
				ref.Dynamic = true
				continue
			}
			vals[k] = n
		}
		if sizeFirst {
			ref.Size, ref.Skip = vals[0], max(vals[1], 0)
		} else {
			ref.Skip, ref.Size = max(vals[0], 0), vals[1]
		}
	}
	return ref, true
}

// FindBinaryRefs lists the binary references of text, in order (at most
// 10000).
func FindBinaryRefs(text string) []BinaryRef {
	var refs []BinaryRef
	for start := 0; start < len(text) && len(refs) < maxRefs; {
		end, next := len(text), len(text)
		if i := strings.IndexByte(text[start:], '\n'); i >= 0 {
			end, next = start+i, start+i+1
		}
		le := end
		if le > start && text[le-1] == '\r' {
			le--
		}
		line := text[start:le]
		if ref, ok := parseBinaryLine(line); ok {
			ref.PathStart += start
			ref.PathEnd += start
			ref.Start, ref.End = start, le
			refs = append(refs, ref)
		}
		start = next
	}
	return refs
}

// BinaryRefAt returns the reference on the line containing pos.
func BinaryRefAt(text string, pos int) (BinaryRef, bool) {
	if pos < 0 || pos > len(text) {
		return BinaryRef{}, false
	}
	start, end, _ := lineBounds(text, pos)
	ref, ok := parseBinaryLine(text[start:end])
	if !ok {
		return BinaryRef{}, false
	}
	ref.PathStart += start
	ref.PathEnd += start
	ref.Start, ref.End = start, end
	return ref, true
}

// Resolver turns a project-relative slash path into an absolute path and
// checks that it stays inside the project (*project.Project does).
type Resolver interface {
	Resolve(rel string) (string, error)
}

// ResolveBinary returns the absolute path of the file ref names, relative
// to the source file sourceRel (a project-relative path) and confined to the
// project: absolute paths, drive letters, UNC paths and paths that climb
// out of the project are refused. Backslashes in the source are read as
// separators.
func ResolveBinary(res Resolver, sourceRel string, ref BinaryRef) (string, error) {
	p := strings.ReplaceAll(ref.Path, `\`, "/")
	switch {
	case p == "":
		return "", errors.New("source: the file name is empty")
	case strings.ContainsRune(p, 0):
		return "", errors.New("source: the file name has a NUL byte")
	case strings.HasPrefix(p, "/"):
		return "", fmt.Errorf("source: %q is an absolute path; use a path inside the project", ref.Path)
	case strings.Contains(p, ":"):
		return "", fmt.Errorf("source: %q names a drive or a stream, which is outside the project", ref.Path)
	}
	src := strings.ReplaceAll(sourceRel, `\`, "/")
	joined := path.Join(path.Dir(src), p)
	if joined == ".." || strings.HasPrefix(joined, "../") {
		return "", fmt.Errorf("source: %q leads outside the project", ref.Path)
	}
	return res.Resolve(joined)
}

func checkRange(ref BinaryRef) error {
	switch {
	case ref.Dynamic:
		return errors.New("source: the skip or size is an expression, not a number")
	case ref.Skip < 0 || ref.Skip > maxRefNumber:
		return errors.New("source: the skip is out of range")
	case ref.Size < -1 || ref.Size > maxRefNumber:
		return errors.New("source: the size is out of range")
	}
	return nil
}

// ReadBinary reads the byte range ref selects from the file at abs: from
// Skip, Size bytes (the rest of the file when Size is -1).
func ReadBinary(abs string, ref BinaryRef) ([]byte, error) {
	if err := checkRange(ref); err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("source: %s is not a regular file", filepath.Base(abs))
	}
	size := fi.Size()
	if int64(ref.Skip) > size {
		return nil, fmt.Errorf("source: skip %d is beyond the end of the file (%d bytes)", ref.Skip, size)
	}
	n := size - int64(ref.Skip)
	if ref.Size >= 0 {
		if int64(ref.Size) > n {
			return nil, fmt.Errorf("source: the file has %d bytes after the skip, the reference wants %d", n, ref.Size)
		}
		n = int64(ref.Size)
	}
	if n > MaxBinary {
		return nil, fmt.Errorf("source: %d bytes are too many to edit", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(io.NewSectionReader(f, int64(ref.Skip), n), buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// WriteBinary replaces the byte range ref selects in the file at abs with
// data. With a Size, data must have exactly that many bytes; without one,
// data replaces everything from Skip to the end (the file may grow or
// shrink). The file is replaced atomically (temporary file, then rename)
// and keeps its permissions.
func WriteBinary(abs string, ref BinaryRef, data []byte) error {
	if err := checkRange(ref); err != nil {
		return err
	}
	if len(data) > MaxBinary {
		return fmt.Errorf("source: %d bytes are too many to write", len(data))
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	fi, err := os.Stat(real)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("source: %s is not a regular file", filepath.Base(real))
	}
	if fi.Size() > maxBinaryFile {
		return fmt.Errorf("source: %s is too large to rewrite", filepath.Base(real))
	}
	old, err := os.ReadFile(real)
	if err != nil {
		return err
	}
	if ref.Skip > len(old) {
		return fmt.Errorf("source: skip %d is beyond the end of the file (%d bytes)", ref.Skip, len(old))
	}
	var next []byte
	if ref.Size >= 0 {
		if len(data) != ref.Size {
			return fmt.Errorf("source: the reference holds %d bytes, %d given", ref.Size, len(data))
		}
		if ref.Skip+ref.Size > len(old) {
			return fmt.Errorf("source: the file has %d bytes after the skip, the reference wants %d", len(old)-ref.Skip, ref.Size)
		}
		next = append([]byte(nil), old...)
		copy(next[ref.Skip:], data)
	} else {
		next = append(append([]byte(nil), old[:ref.Skip]...), data...)
	}
	return writeAtomic(real, next, fi.Mode().Perm())
}

func writeAtomic(name string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".pagezero-*.tmp")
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
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, name); err != nil {
		return err
	}
	ok = true
	return nil
}
