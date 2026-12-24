package extools

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Limits of a download.
const (
	// MaxDownload caps any download (the largest recipe, VICE for Windows,
	// is 47 MB).
	MaxDownload = 256 << 20
	// MaxUnpacked caps the total size of what an archive unpacks to.
	MaxUnpacked = 1 << 30
	// MaxEntries caps the number of entries of an archive.
	MaxEntries   = 20000
	maxRedirects = 10
	// downloadTimeout bounds one download.
	downloadTimeout = 10 * 60 // seconds
)

// Errors of a download.
var (
	ErrNotHTTPS     = errors.New("only https addresses are used")
	ErrTooLarge     = errors.New("the download is larger than expected")
	ErrHashMismatch = errors.New("the download does not match its SHA-256; it was not unpacked")
	ErrUnsafePath   = errors.New("the archive has a path outside its folder")
	ErrLink         = errors.New("the archive has a link; links are not unpacked")
	// ErrNoBinary: the download holds no file of the recipe's binary name.
	ErrNoBinary = errors.New("the download has no such program")
	// ErrForeignFolder: the target folder exists and PageZero did not make it.
	ErrForeignFolder = errors.New("the folder exists and was not made by PageZero; it was left alone")
)

// NamedError is a sentinel with the name (a file or a folder) it is about,
// so the UI can say it in its own words. errors.Is finds the sentinel.
type NamedError struct {
	Err  error
	Name string
}

func (e *NamedError) Error() string { return e.Err.Error() + ": " + e.Name }
func (e *NamedError) Unwrap() error { return e.Err }

// Getter opens the body of an https address for reading. Close must stop
// the transfer. PageZero's own is Curl (the system's curl program, so the
// binary carries no TLS stack); tests use a local TLS server.
type Getter func(ctx context.Context, rawURL string, max int64) (io.ReadCloser, error)

// Fetch downloads rawURL into the file dst (created, never overwritten
// through a link) and checks its size and its SHA-256 against want. At most
// max bytes are read; size, when above 0, must match exactly. dst is
// removed when anything fails.
func Fetch(ctx context.Context, get Getter, rawURL, want string, size, max int64, dst string, progress io.Writer) (err error) {
	if CheckURL(rawURL) != nil {
		return ErrNotHTTPS
	}
	if len(want) != 64 {
		return errors.New("the recipe has no SHA-256")
	}
	if size > max {
		return ErrTooLarge
	}
	body, err := get(ctx, rawURL, max)
	if err != nil {
		return err
	}
	defer body.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dst)
		}
	}()
	h := sha256.New()
	var w io.Writer = io.MultiWriter(f, h)
	if progress != nil {
		w = io.MultiWriter(w, &progressWriter{out: progress, total: size})
	}
	n, err := io.Copy(w, io.LimitReader(body, max+1))
	if n > max || size > 0 && n > size {
		return ErrTooLarge
	}
	if err != nil {
		return err
	}
	if size > 0 && n != size {
		return fmt.Errorf("%w: %d bytes, not %d", ErrTooLarge, n, size)
	}
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(want) {
		return ErrHashMismatch
	}
	return nil
}

// progressWriter writes "\rN of M MB" now and then.
type progressWriter struct {
	out          io.Writer
	n, total     int64
	lastReported int64
	lastBytes    int64 // the last count given to a byteReporter
}

// byteReporter is a progress writer that also takes the numbers (Log).
type byteReporter interface{ ReportBytes(n, total int64) }

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if r, ok := p.out.(byteReporter); ok && (p.n-p.lastBytes >= 64<<10 || p.n == p.total) {
		p.lastBytes = p.n
		r.ReportBytes(p.n, p.total)
	}
	if p.n-p.lastReported >= 1<<20 || p.n == p.total {
		p.lastReported = p.n
		if p.total > 0 {
			fmt.Fprintf(p.out, "\r%.1f of %.1f MB", float64(p.n)/(1<<20), float64(p.total)/(1<<20))
		} else {
			fmt.Fprintf(p.out, "\r%.1f MB", float64(p.n)/(1<<20))
		}
	}
	return len(b), nil
}

// safeName checks an archive entry name and returns it as a relative
// slash path. Absolute names, drive letters, ".." anywhere and empty names
// are refused; a backslash counts as a separator (Windows archives). Names
// that mean something else on Windows are refused on every system: a colon
// (an NTFS alternate data stream), a device name (CON, NUL, COM1, ... with
// any extension) and a part that ends in a dot or a space.
func safeName(name string) (string, error) {
	n := strings.ReplaceAll(name, `\`, "/")
	if n == "" || strings.HasPrefix(n, "/") || strings.ContainsRune(n, 0) || len(n) > 1024 {
		return "", ErrUnsafePath
	}
	if strings.ContainsRune(n, ':') {
		return "", ErrUnsafePath
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return "", ErrUnsafePath
		}
	}
	c := path.Clean(n)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", ErrUnsafePath
	}
	for _, part := range strings.Split(c, "/") {
		if winSpecial(part) {
			return "", ErrUnsafePath
		}
	}
	return c, nil
}

// winSpecial reports whether one part of a name is a Windows device name or
// ends in a dot or a space (Windows drops those characters, so the name would
// land somewhere else).
func winSpecial(part string) bool {
	if part == "" || part == "." {
		return false
	}
	if last := part[len(part)-1]; last == '.' || last == ' ' {
		return true
	}
	stem := part
	if i := strings.IndexByte(stem, '.'); i >= 0 {
		stem = stem[:i]
	}
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) {
		return stem[3] >= '1' && stem[3] <= '9'
	}
	return false
}

// unpackTarget joins a checked name to dir.
func unpackTarget(dir, name string) (string, error) {
	rel, err := safeName(name)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if r, err := filepath.Rel(dir, p); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", ErrUnsafePath
	}
	return p, nil
}

// writeEntry creates the file p (its folders first) from r, counting the
// bytes against *budget. Folders are made inside dir only, and an existing
// link on the way is refused (the folder is new, so there is none unless
// the archive made it, and archives may not make links).
func writeEntry(dir, p string, r io.Reader, mode os.FileMode, budget *int64) error {
	if err := mkdirInside(dir, filepath.Dir(p)); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, *budget+1))
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	*budget -= n
	if *budget < 0 {
		return ErrTooLarge
	}
	return nil
}

func mkdirInside(root, dir string) error {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ErrUnsafePath
	}
	cur := root
	if rel == "." {
		return nil
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		switch {
		case err == nil && fi.Mode()&os.ModeSymlink != 0:
			return ErrLink
		case err == nil && !fi.IsDir():
			return ErrUnsafePath
		case err == nil:
		default:
			if err := os.Mkdir(cur, 0o755); err != nil {
				return err
			}
		}
	}
	return nil
}

// Unzip unpacks the zip file src into the folder dir, which must exist and
// be empty. Links, paths that leave dir and more than MaxEntries entries or
// MaxUnpacked bytes are refused.
func Unzip(src, dir string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	if len(zr.File) > MaxEntries {
		return ErrTooLarge
	}
	budget := int64(MaxUnpacked)
	for _, f := range zr.File {
		p, err := unpackTarget(dir, f.Name)
		if err != nil {
			return fmt.Errorf("%w: %q", err, f.Name)
		}
		m := f.Mode()
		switch {
		case m&os.ModeSymlink != 0:
			return fmt.Errorf("%w: %q", ErrLink, f.Name)
		case m.IsDir() || strings.HasSuffix(f.Name, "/"):
			if err := mkdirInside(dir, p); err != nil {
				return err
			}
			continue
		case !m.IsRegular():
			return fmt.Errorf("%w: %q", ErrLink, f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeEntry(dir, p, rc, fileMode(m), &budget)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// UntarGz unpacks a .tar.gz with the same rules as Unzip; hard and
// symbolic links and device files are refused.
func UntarGz(src, dir string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	budget := int64(MaxUnpacked)
	for n := 0; ; n++ {
		if n > MaxEntries {
			return ErrTooLarge
		}
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		p, err := unpackTarget(dir, h.Name)
		if err != nil {
			return fmt.Errorf("%w: %q", err, h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := mkdirInside(dir, p); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeEntry(dir, p, tr, fileMode(h.FileInfo().Mode()), &budget); err != nil {
				return err
			}
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
		default:
			return fmt.Errorf("%w: %q", ErrLink, h.Name)
		}
	}
}

// fileMode keeps only the execute bits of an entry: files are 0644 or
// 0755, never setuid or writable by others.
func fileMode(m os.FileMode) os.FileMode {
	if m&0o111 != 0 {
		return 0o755
	}
	return 0o644
}

// Install downloads and unpacks a Download recipe into toolsDir/r.Dir and
// returns the path of r.Binary there. A folder that a previous install of
// the same release left (it holds the marker with the same SHA-256) is used
// again without a download. Nothing is written outside toolsDir, and no
// administrator rights are needed.
func Install(ctx context.Context, get Getter, r Recipe, toolsDir string, log *Log) (string, error) {
	if r.Method != Download {
		return "", ErrNotRunnable
	}
	if !filepath.IsAbs(toolsDir) {
		return "", errors.New("the tools folder is not absolute")
	}
	if _, err := safeName(r.Dir); err != nil || strings.Contains(r.Dir, "/") {
		return "", ErrUnsafePath
	}
	bin, err := safeName(r.Binary)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(toolsDir, r.Dir)
	exe := filepath.Join(dest, filepath.FromSlash(bin))
	marker := filepath.Join(dest, markerName)
	if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == r.SHA256 {
		if fi, err := os.Lstat(exe); err == nil && fi.Mode().IsRegular() {
			log.Printf("Already installed: %s", dest)
			return exe, nil
		}
	}
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(toolsDir, ".install-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, "download")
	log.Printf("Downloading %s", r.URL)
	if err := Fetch(ctx, get, r.URL, r.SHA256, r.Size, MaxDownload, archive, log); err != nil {
		log.Printf("")
		return "", err
	}
	log.Printf("")
	log.Printf("SHA-256 checked: %s", r.SHA256)
	out := filepath.Join(tmp, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		return "", err
	}
	switch r.Format {
	case FormatZip:
		err = Unzip(archive, out)
	case FormatTarGz:
		err = UntarGz(archive, out)
	case FormatFile:
		err = os.Rename(archive, filepath.Join(out, filepath.FromSlash(bin)))
	default:
		err = fmt.Errorf("unknown format %q", r.Format)
	}
	if err != nil {
		return "", err
	}
	got := filepath.Join(out, filepath.FromSlash(bin))
	fi, err := os.Lstat(got)
	if err != nil || !fi.Mode().IsRegular() {
		return "", &NamedError{Err: ErrNoBinary, Name: r.Binary}
	}
	if runtime.GOOS != "windows" && r.Format != FormatFile {
		if err := os.Chmod(got, 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(out, markerName), []byte(r.SHA256+"\n"), 0o644); err != nil {
		return "", err
	}
	// Replace an older copy only if PageZero made it (it has the marker).
	if _, err := os.Lstat(dest); err == nil {
		if _, err := os.Lstat(marker); err != nil {
			return "", &NamedError{Err: ErrForeignFolder, Name: dest}
		}
		if err := os.RemoveAll(dest); err != nil {
			return "", err
		}
	}
	if err := os.Rename(out, dest); err != nil {
		return "", err
	}
	log.Printf("Installed in %s", dest)
	return exe, nil
}

// markerName is the file in an install folder that says which release it
// holds.
const markerName = ".pagezero-sha256"
