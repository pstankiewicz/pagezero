// Package sdcopy copies a built program, disk image or cartridge file to a
// folder the user chose, normally the root of a mounted SD card for a Kung Fu
// Flash, an SD2IEC or another cartridge that reads files from a card. The
// file gets a safe name, an existing file is replaced only when asked, and
// the write goes through a temporary file so a pulled card never holds half
// a program.
package sdcopy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"pagezero/internal/fsutil"
)

// MaxFileSize bounds what is copied (a .d81 is 800 KB, a big .crt 1 MB).
const MaxFileSize = 16 << 20

// maxBase is the longest name part kept: a C64 file name has 16 characters,
// and the menus of the cartridges show about that many.
const maxBase = 16

// Errors.
var (
	ErrKind      = errors.New("sdcopy: only .prg, .crt and disk or tape images are copied")
	ErrBadFolder = errors.New("sdcopy: the folder is not a usable path")
	ErrNotDir    = errors.New("sdcopy: the folder does not exist or is not a folder")
	ErrTooLarge  = errors.New("sdcopy: the file is too large to copy")
	ErrNotFile   = errors.New("sdcopy: the target name is a folder or a link")
)

// ExistsError says the file is already on the card; Path is where.
type ExistsError struct{ Path string }

func (e *ExistsError) Error() string { return "sdcopy: " + e.Path + " already exists" }

// kinds are the extensions that are copied, as the cartridges read them.
var kinds = map[string]bool{
	".prg": true, ".crt": true, ".d64": true, ".d71": true, ".d81": true, ".g64": true, ".t64": true, ".tap": true,
}

// Kind returns the lower case extension of a file that can be copied
// (".prg"), or "" for anything else.
func Kind(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if kinds[ext] {
		return ext
	}
	return ""
}

// windowsDevices are the names Windows reserves for devices; a file of that
// name cannot be made on a FAT card from there.
var windowsDevices = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}

func reservedWindows(base string) bool {
	u := strings.ToUpper(base)
	if windowsDevices[u] {
		return true
	}
	return len(u) == 4 && (strings.HasPrefix(u, "COM") || strings.HasPrefix(u, "LPT")) && u[3] >= '1' && u[3] <= '9'
}

// SafeName makes the name a file gets on the card from the path of the build
// output: the base name reduced to letters, digits, "-" and "_" (at most 16
// characters; Latin diacritics become ASCII, and a name that was cut or lost
// characters gets "~xyz", a short hash of the original), with the lower case extension. Names Windows reserves get a
// leading underscore; an empty name becomes "program".
func SafeName(src string) (string, error) {
	// Both separators: a path of one system can be handled on another.
	base := src
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	ext := Kind(base)
	if ext == "" {
		return "", ErrKind
	}
	base = base[:len(base)-len(ext)]
	full := base
	var b strings.Builder
	lossy := false
	for _, r := range fsutil.FoldASCII(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '.':
			b.WriteByte('_')
		case r >= 0x80:
			lossy = true // a letter with no ASCII form is dropped
		}
	}
	name := b.String()
	if len(name) > maxBase {
		name, lossy = name[:maxBase], true
	}
	if lossy {
		// A cut or dropped name could meet another program's: a short
		// hash of the whole name keeps them apart.
		if len(name) > maxBase-4 {
			name = name[:maxBase-4]
		}
		if strings.Trim(name, "_") == "" {
			name = "program"
		}
		name += "~" + fsutil.ShortHash(full)
	}
	if strings.Trim(name, "_") == "" {
		name = "program"
	}
	if reservedWindows(name) {
		name = "_" + name
	}
	return name + ext, nil
}

// ValidFolder checks the folder path the user chose, for the system goos
// ("windows", or any other for a Unix path): absolute, without ".." parts,
// not the root of a Unix system; on Windows a drive path ("E:\" or
// "E:\games") or a share ("\\server\share"), without a stream or device
// name.
func ValidFolder(goos, p string) error {
	if p == "" || len(p) > 1024 || strings.ContainsAny(p, "\x00\r\n") {
		return ErrBadFolder
	}
	sep := "/"
	if goos == "windows" {
		sep = `\`
		p = strings.ReplaceAll(p, "/", `\`)
	}
	var rest string
	switch {
	case goos == "windows" && len(p) >= 3 && p[1] == ':' && p[2] == '\\' && isLetter(p[0]):
		rest = p[3:]
	case goos == "windows" && len(p) == 2 && p[1] == ':' && isLetter(p[0]):
		return ErrBadFolder // "E:" is the current folder of the drive, not its root
	case goos == "windows" && strings.HasPrefix(p, `\\`) && !strings.HasPrefix(p, `\\.\`) && !strings.HasPrefix(p, `\\?\`):
		rest = p[2:]
		if strings.Count(rest, `\`) < 1 {
			return ErrBadFolder
		}
	case goos != "windows" && strings.HasPrefix(p, "/"):
		rest = p[1:]
		if strings.Trim(rest, "/") == "" {
			return ErrBadFolder // the root of the file system
		}
	default:
		return ErrBadFolder
	}
	for _, part := range strings.Split(rest, sep) {
		if part == ".." || part == "." {
			return ErrBadFolder
		}
		if goos == "windows" && (strings.ContainsAny(part, `:*?"<>|`) || strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".")) {
			return ErrBadFolder
		}
	}
	return nil
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// Result says what Copy did.
type Result struct {
	Path     string // the file on the card
	Name     string // its name
	Folder   string // the folder
	Replaced bool   // an older file was replaced
	Bytes    int64
}

// Copy copies the file src into folder under its safe name. An existing file
// is an *ExistsError unless overwrite is true.
func Copy(src, folder string, overwrite bool) (Result, error) {
	var r Result
	if err := ValidFolder(runtime.GOOS, folder); err != nil {
		return r, err
	}
	name, err := SafeName(src)
	if err != nil {
		return r, err
	}
	if fi, err := os.Stat(folder); err != nil || !fi.IsDir() {
		return r, ErrNotDir
	}
	r.Name, r.Folder, r.Path = name, folder, filepath.Join(folder, name)
	if fi, err := os.Lstat(r.Path); err == nil {
		if !fi.Mode().IsRegular() {
			return r, ErrNotFile
		}
		if !overwrite {
			return r, &ExistsError{Path: r.Path}
		}
		r.Replaced = true
	}
	in, err := fsutil.OpenRegular(src)
	if err != nil {
		return r, err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(folder, ".pagezero-*.tmp")
	if err != nil {
		return r, err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	n, err := io.Copy(tmp, io.LimitReader(in, MaxFileSize+1))
	if err != nil {
		return r, err
	}
	if n > MaxFileSize {
		return r, ErrTooLarge
	}
	// The card may be slow or pulled; flush before the name appears.
	if err := tmp.Sync(); err != nil {
		return r, fmt.Errorf("sdcopy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return r, err
	}
	if err := os.Rename(tmpName, r.Path); err != nil {
		return r, err
	}
	ok = true
	r.Bytes = n
	return r, nil
}
