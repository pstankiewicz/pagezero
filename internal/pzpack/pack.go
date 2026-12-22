// Package pzpack writes and reads a .pzproj file: a project folder in one zip
// archive, so a project can be saved on one computer and opened on another.
//
// The archive holds the files of the project (without what .gitignore names,
// ".git" and the build folder) under slash-separated relative names, and a
// manifest, pzproj.json, with the format version, the project name and the
// size and SHA-256 of every file. Nothing in it is an absolute path.
//
// Reading is defensive: every name is normalised and checked, links and
// special files are refused, the number of entries, the sizes and the
// compression ratio are capped, the hashes are verified, and nothing is
// written outside the folder chosen for the import. A failed import leaves
// that folder empty.
package pzpack

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
)

// Ext is the extension of a project package.
const Ext = ".pzproj"

// ManifestName is the name of the manifest inside the archive.
const ManifestName = "pzproj.json"

// FormatVersion is the manifest format this build writes and reads.
const FormatVersion = 1

const maxManifest = 4 << 20

// FileInfo describes one file of a package.
type FileInfo struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is the table of contents of a package.
type Manifest struct {
	Format int        `json:"format"`
	Name   string     `json:"name"`
	Files  []FileInfo `json:"files"`
}

// Errors of reading a package; the message carries the detail.
var (
	ErrFormat    = errors.New("not a PageZero project package")
	ErrNewer     = errors.New("the package was made by a newer PageZero")
	ErrUnsafe    = errors.New("unsafe package")
	ErrNotEmpty  = errors.New("the folder is not empty")
	ErrTooBig    = errors.New("the package is too big")
	ErrBadHash   = errors.New("a file does not match the manifest")
	ErrReserved  = errors.New("a file uses the reserved name " + ManifestName)
	ErrBadName   = errors.New("a file name cannot be stored in a package")
	ErrCollision = errors.New("two files differ only in letter case")
)

// Result is what an export did.
type Result struct {
	Manifest Manifest
	// Skipped lists links and special files that were left out.
	Skipped []string
}

// CleanName normalises the name of an archive entry: backslashes become
// slashes, a leading "./" and doubled slashes go. It then applies the rules of
// a portable project path (no absolute path, no "..", no drive letter, no
// control character or Windows-forbidden character, no reserved device name).
// A name with a trailing slash (a folder) loses it.
func CleanName(name string) (string, error) {
	n := strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(n, "/") {
		return "", fmt.Errorf("%w: absolute path %q", ErrUnsafe, name)
	}
	for strings.HasPrefix(n, "./") {
		n = strings.TrimLeft(n[2:], "/")
	}
	n = strings.TrimRight(n, "/")
	for strings.Contains(n, "//") {
		n = strings.ReplaceAll(n, "//", "/")
	}
	if err := project.CheckRelPath(n); err != nil {
		return "", fmt.Errorf("%w: %q: %v", ErrUnsafe, name, err)
	}
	if n == ManifestName {
		return "", fmt.Errorf("%w: %q", ErrUnsafe, name)
	}
	return n, nil
}

// Export writes the project in root as a package to w. The name goes into the
// manifest.
func Export(root string, w io.Writer, name string, opt WalkOptions) (Result, error) {
	var res Result
	entries, err := Walk(root, opt)
	if err != nil {
		return res, err
	}
	seen := map[string]string{}
	var total int64
	files := entries[:0:0]
	for _, e := range entries {
		if e.Symlink {
			res.Skipped = append(res.Skipped, e.Rel)
			continue
		}
		if e.Rel == ManifestName {
			return res, ErrReserved
		}
		if n, err := CleanName(e.Rel); err != nil || n != e.Rel {
			return res, fmt.Errorf("%w: %q", ErrBadName, e.Rel)
		}
		key := strings.ToLower(e.Rel)
		if prev, ok := seen[key]; ok {
			return res, fmt.Errorf("%w: %q and %q", ErrCollision, prev, e.Rel)
		}
		seen[key] = e.Rel
		if e.Dir {
			continue
		}
		if e.Size > MaxFileSize {
			return res, fmt.Errorf("%w: %q is larger than %d MB", ErrTooBig, e.Rel, MaxFileSize>>20)
		}
		total += e.Size
		if total > MaxTotalSize {
			return res, fmt.Errorf("%w: more than %d MB", ErrTooBig, MaxTotalSize>>20)
		}
		files = append(files, e)
	}
	zw := zip.NewWriter(w)
	man := Manifest{Format: FormatVersion, Name: name}
	for _, e := range files {
		fi, err := addFile(zw, root, e)
		if err != nil {
			return res, err
		}
		man.Files = append(man.Files, fi)
	}
	mw, err := zw.CreateHeader(&zip.FileHeader{Name: ManifestName, Method: zip.Deflate})
	if err != nil {
		return res, err
	}
	enc := json.NewEncoder(mw)
	enc.SetIndent("", "  ")
	if err := enc.Encode(man); err != nil {
		return res, err
	}
	if err := zw.Close(); err != nil {
		return res, err
	}
	res.Manifest = man
	return res, nil
}

func addFile(zw *zip.Writer, root string, e Entry) (FileInfo, error) {
	f, err := fsutil.OpenRegular(filepath.Join(root, filepath.FromSlash(e.Rel)))
	if err != nil {
		return FileInfo{}, err
	}
	defer f.Close()
	hdr := &zip.FileHeader{Name: e.Rel, Method: zip.Deflate}
	hdr.SetMode(0o644)
	zf, err := zw.CreateHeader(hdr)
	if err != nil {
		return FileInfo{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(zf, h), io.LimitReader(f, e.Size+1))
	if err != nil {
		return FileInfo{}, err
	}
	if n != e.Size {
		return FileInfo{}, fmt.Errorf("%s changed while it was packed", e.Rel)
	}
	return FileInfo{Path: e.Rel, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// ExportFile writes the package of the project in root to the file out,
// through a temporary file in the same folder. When out is inside root it is
// left out of the package.
func ExportFile(root, out, name string) (Result, error) {
	opt := WalkOptions{}
	if absRoot, err := filepath.Abs(root); err == nil {
		if absOut, err := filepath.Abs(out); err == nil {
			if rel, err := filepath.Rel(absRoot, absOut); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				opt.Skip = append(opt.Skip, filepath.ToSlash(rel))
			}
		}
	}
	tmp, err := fsutil.CreateTemp(filepath.Dir(out), ".pzproj-*.tmp", out)
	if err != nil {
		return Result{}, err
	}
	tmpName := tmp.Name()
	res, err := exportTo(root, tmp, name, opt)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmpName, out)
	}
	if err != nil {
		_ = os.Remove(tmpName)
		return Result{}, err
	}
	return res, nil
}

// exportTo walks first, so the temporary file (made by the caller before)
// is skipped by name when it lies in the root.
func exportTo(root string, tmp *os.File, name string, opt WalkOptions) (Result, error) {
	if absRoot, err := filepath.Abs(root); err == nil {
		if rel, err := filepath.Rel(absRoot, tmp.Name()); err == nil && !strings.HasPrefix(rel, "..") {
			opt.Skip = append(opt.Skip, filepath.ToSlash(rel))
		}
	}
	return Export(root, tmp, name, opt)
}

// Import unpacks the package at path into dest, which must be empty or not
// exist, and returns its manifest. Every entry is validated before anything is
// written; the hashes are verified while the files are written. On any error
// the folder is left as it was (empty, or removed when Import made it).
func Import(path, dest string) (Manifest, error) {
	var man Manifest
	zr, err := zip.OpenReader(path)
	if err != nil {
		return man, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	defer zr.Close()
	man, files, err := readPlan(&zr.Reader)
	if err != nil {
		return Manifest{}, err
	}
	created, err := prepareDest(dest)
	if err != nil {
		return Manifest{}, err
	}
	if err := extract(man, files, dest); err != nil {
		cleanDest(dest, created)
		return Manifest{}, err
	}
	return man, nil
}

// readPlan reads and checks the manifest and matches it against the entries.
func readPlan(zr *zip.Reader) (Manifest, map[string]*zip.File, error) {
	var man Manifest
	if len(zr.File) > MaxEntries+MaxEntries/2 {
		return man, nil, fmt.Errorf("%w: %d entries", ErrTooBig, len(zr.File))
	}
	entries := map[string]*zip.File{}
	var mf *zip.File
	var declared uint64
	for _, f := range zr.File {
		if f.Flags&1 != 0 {
			return man, nil, fmt.Errorf("%w: %q is encrypted", ErrUnsafe, f.Name)
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return man, nil, fmt.Errorf("%w: %q uses an unsupported compression", ErrUnsafe, f.Name)
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !mode.IsDir()) {
			return man, nil, fmt.Errorf("%w: %q is a link or a special file", ErrUnsafe, f.Name)
		}
		norm := strings.ReplaceAll(f.Name, `\`, "/")
		if norm == ManifestName {
			if mf != nil {
				return man, nil, fmt.Errorf("%w: two manifests", ErrFormat)
			}
			mf = f
			continue
		}
		isDir := mode.IsDir() || strings.HasSuffix(norm, "/")
		name, err := CleanName(f.Name)
		if err != nil {
			return man, nil, err
		}
		if isDir {
			if f.UncompressedSize64 != 0 {
				return man, nil, fmt.Errorf("%w: folder %q has data", ErrUnsafe, f.Name)
			}
			continue
		}
		if _, dup := entries[name]; dup {
			return man, nil, fmt.Errorf("%w: %q twice", ErrUnsafe, name)
		}
		if f.UncompressedSize64 > MaxFileSize {
			return man, nil, fmt.Errorf("%w: %q is larger than %d MB", ErrTooBig, name, MaxFileSize>>20)
		}
		declared += f.UncompressedSize64
		if declared > MaxTotalSize {
			return man, nil, fmt.Errorf("%w: more than %d MB", ErrTooBig, MaxTotalSize>>20)
		}
		if f.UncompressedSize64 >= RatioFloor && f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > MaxRatio {
			return man, nil, fmt.Errorf("%w: %q compresses suspiciously well", ErrUnsafe, name)
		}
		entries[name] = f
	}
	if mf == nil {
		return man, nil, fmt.Errorf("%w: no %s", ErrFormat, ManifestName)
	}
	if mf.UncompressedSize64 > maxManifest {
		return man, nil, fmt.Errorf("%w: the manifest is too big", ErrTooBig)
	}
	rc, err := mf.Open()
	if err != nil {
		return man, nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	data, err := io.ReadAll(io.LimitReader(rc, maxManifest+1))
	rc.Close()
	if err != nil || len(data) > maxManifest {
		return man, nil, fmt.Errorf("%w: the manifest cannot be read", ErrFormat)
	}
	if err := json.Unmarshal(data, &man); err != nil {
		return Manifest{}, nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	switch {
	case man.Format > FormatVersion:
		return Manifest{}, nil, fmt.Errorf("%w (format %d)", ErrNewer, man.Format)
	case man.Format < 1:
		return Manifest{}, nil, fmt.Errorf("%w: format %d", ErrFormat, man.Format)
	case len(man.Files) > MaxEntries:
		return Manifest{}, nil, fmt.Errorf("%w: %d files", ErrTooBig, len(man.Files))
	case len(man.Name) > 256:
		return Manifest{}, nil, fmt.Errorf("%w: the name is too long", ErrFormat)
	}
	plan := map[string]*zip.File{}
	folded := map[string]string{}
	var total int64
	for i := range man.Files {
		fi := &man.Files[i]
		name, err := CleanName(fi.Path)
		if err != nil {
			return Manifest{}, nil, err
		}
		fi.Path = name
		if _, dup := plan[name]; dup {
			return Manifest{}, nil, fmt.Errorf("%w: %q twice in the manifest", ErrUnsafe, name)
		}
		if prev, ok := folded[strings.ToLower(name)]; ok {
			return Manifest{}, nil, fmt.Errorf("%w: %q and %q", ErrCollision, prev, name)
		}
		folded[strings.ToLower(name)] = name
		if fi.Size < 0 || fi.Size > MaxFileSize {
			return Manifest{}, nil, fmt.Errorf("%w: %q", ErrTooBig, name)
		}
		total += fi.Size
		if total > MaxTotalSize {
			return Manifest{}, nil, fmt.Errorf("%w: more than %d MB", ErrTooBig, MaxTotalSize>>20)
		}
		if b, err := hex.DecodeString(fi.SHA256); err != nil || len(b) != sha256.Size {
			return Manifest{}, nil, fmt.Errorf("%w: bad hash of %q", ErrFormat, name)
		}
		f, ok := entries[name]
		if !ok {
			return Manifest{}, nil, fmt.Errorf("%w: %q is in the manifest but not in the archive", ErrFormat, name)
		}
		if int64(f.UncompressedSize64) != fi.Size {
			return Manifest{}, nil, fmt.Errorf("%w: size of %q", ErrBadHash, name)
		}
		plan[name] = f
	}
	for name := range entries {
		if _, ok := plan[name]; !ok {
			return Manifest{}, nil, fmt.Errorf("%w: %q is not in the manifest", ErrFormat, name)
		}
	}
	// A file may not sit below another file.
	for name := range plan {
		for i := 0; i < len(name); i++ {
			if name[i] == '/' {
				if _, ok := plan[name[:i]]; ok {
					return Manifest{}, nil, fmt.Errorf("%w: %q is a file and a folder", ErrUnsafe, name[:i])
				}
			}
		}
	}
	return man, plan, nil
}

// prepareDest makes sure dest is an empty folder, creating it when needed.
// created tells whether it did.
func prepareDest(dest string) (created bool, err error) {
	st, err := os.Stat(dest)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return false, err
		}
		return true, nil
	case err != nil:
		return false, err
	case !st.IsDir():
		return false, fmt.Errorf("%s is not a folder", dest)
	}
	ents, err := os.ReadDir(dest)
	if err != nil {
		return false, err
	}
	if len(ents) > 0 {
		return false, ErrNotEmpty
	}
	return false, nil
}

func cleanDest(dest string, created bool) {
	if created {
		_ = os.RemoveAll(dest)
		return
	}
	if ents, err := os.ReadDir(dest); err == nil {
		for _, e := range ents {
			_ = os.RemoveAll(filepath.Join(dest, e.Name()))
		}
	}
}

func extract(man Manifest, plan map[string]*zip.File, dest string) error {
	var total int64
	for _, fi := range man.Files {
		f := plan[fi.Path]
		target := filepath.Join(dest, filepath.FromSlash(fi.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		n, err := extractOne(f, target, fi)
		if err != nil {
			return err
		}
		total += n
		if total > MaxTotalSize {
			return ErrTooBig
		}
	}
	return nil
}

func extractOne(f *zip.File, target string, fi FileInfo) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(rc, fi.Size+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	if n != fi.Size || hex.EncodeToString(h.Sum(nil)) != strings.ToLower(fi.SHA256) {
		return 0, fmt.Errorf("%w: %s", ErrBadHash, fi.Path)
	}
	return n, nil
}
