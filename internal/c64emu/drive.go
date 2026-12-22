package c64emu

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
)

// Drive is the virtual drive: the KERNAL's LOAD and SAVE for its device
// number are served from a folder of the host or from a disk image
// (.d64, .d71, .d81) in memory. There is no drive CPU and no serial bus:
// OPEN, the command channel and fast loaders do not reach it.
//
// File names are PETSCII. A name may start with a drive prefix ("0:" or
// ":") and "@" (replace on SAVE), and may end with ",P" and the like, which
// are ignored. In a LOAD, "?" matches any one character and "*" matches the
// rest of the name. "$" loads the directory as a BASIC program, as the real
// drive makes it ("$:A*" lists only the matching names).
//
// In a folder, only regular files directly in it with the extension .prg,
// .seq or .usr are files of the drive (no sub-folders, no links, so nothing
// outside the folder is ever read or written); the name is the host name
// without the extension, upper and lower case letters match each other. On a
// disk image names match exactly, as on the real drive. SAVE to an image
// changes the image in memory; ImageBytes returns it for the caller to store.
type Drive struct {
	// Device is the device number (8 by default).
	Device byte

	folder string
	img    *disk.Image
	status string
	dirty  bool
}

// Limits of a folder drive.
const (
	maxFolderFiles = 1000
	maxFileSize    = 0x10000 + 2
)

// Drive returns the virtual drive.
func (m *Machine) Drive() *Drive { return &m.drive }

// MountFolder serves the files of a folder.
func (d *Drive) MountFolder(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("c64emu: %s is not a folder", path)
	}
	d.Unmount()
	d.folder = path
	return nil
}

// MountImage serves a disk image; the drive keeps a copy of data.
func (d *Drive) MountImage(data []byte) error {
	im, err := disk.Open(append([]byte(nil), data...))
	if err != nil {
		return err
	}
	d.Unmount()
	d.img = im
	return nil
}

// Unmount leaves the drive empty (LOAD gives DEVICE NOT PRESENT).
func (d *Drive) Unmount() {
	d.folder, d.img, d.dirty = "", nil, false
	d.status = ""
}

// Mounted reports whether a folder or an image is mounted.
func (d *Drive) Mounted() bool { return d.folder != "" || d.img != nil }

// ImageBytes returns the mounted image (nil for a folder) and whether a SAVE
// changed it since it was mounted.
func (d *Drive) ImageBytes() ([]byte, bool) {
	if d.img == nil {
		return nil, false
	}
	return d.img.Bytes(), d.dirty
}

// Status is the drive's error channel as the last command left it
// ("00, OK,00,00" style).
func (d *Drive) Status() string {
	if d.status == "" {
		return "00, OK,00,00"
	}
	return d.status
}

func (d *Drive) setStatus(code int, text string) {
	d.status = fmt.Sprintf("%02d,%s,00,00", code, text)
}

// file is a file of the drive.
type file struct {
	name   []byte
	typ    disk.FileType
	blocks int
	closed bool
	locked bool
	// path (folder) or index (image) to read it
	path  string
	index int
}

// files lists the drive's files in directory order.
func (d *Drive) files() ([]file, error) {
	if d.img != nil {
		ents, err := d.img.Entries()
		out := make([]file, 0, len(ents))
		for _, e := range ents {
			out = append(out, file{name: e.Name, typ: e.Type, blocks: e.Blocks, closed: e.Closed, locked: e.Locked, index: e.Index})
		}
		return out, err
	}
	ents, err := os.ReadDir(d.folder)
	if err != nil {
		return nil, err
	}
	sort.Slice(ents, func(i, j int) bool { return ents[i].Name() < ents[j].Name() })
	var out []file
	for _, e := range ents {
		if len(out) >= maxFolderFiles {
			break
		}
		if !e.Type().IsRegular() {
			continue
		}
		host := e.Name()
		ext := strings.ToLower(filepath.Ext(host))
		if ext != ".prg" && ext != ".seq" && ext != ".usr" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		name, typ := disk.FromHostName(host)
		blocks := int((info.Size() + 253) / 254)
		if blocks > 0xFFFF {
			blocks = 0xFFFF
		}
		out = append(out, file{name: name, typ: typ, blocks: blocks, closed: true, path: filepath.Join(d.folder, host)})
	}
	return out, nil
}

// splitName takes the drive prefix, the replace flag and the options off a
// name.
func splitName(name []byte) (base []byte, replace bool) {
	if len(name) > 0 && name[0] == '@' {
		replace = true
		name = name[1:]
	}
	if i := indexByte(name, ':'); i >= 0 && i <= 2 {
		name = name[i+1:]
	}
	if i := indexByte(name, ','); i >= 0 {
		name = name[:i]
	}
	if len(name) > disk.MaxNameLen {
		name = name[:disk.MaxNameLen]
	}
	return name, replace
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// fold makes letters of both PETSCII cases (and ASCII lower case) equal.
func fold(c byte) byte {
	switch {
	case c >= 0xC1 && c <= 0xDA:
		return c - 0x80
	case c >= 0x61 && c <= 0x7A:
		return c - 0x20
	}
	return c
}

// match compares a name with a pattern: "?" is any character, "*" ends the
// pattern and matches the rest. It is linear in the length of the pattern.
func match(pattern, name []byte, caseless bool) bool {
	for i, p := range pattern {
		if p == '*' {
			return true
		}
		if i >= len(name) {
			return false
		}
		if p == '?' {
			continue
		}
		c := name[i]
		if caseless {
			p, c = fold(p), fold(c)
		}
		if p != c {
			return false
		}
	}
	return len(pattern) == len(name)
}

// load returns the program file for a LOAD of name, or the directory.
func (d *Drive) load(raw []byte) ([]byte, bool) {
	if len(raw) > 0 && raw[0] == '$' {
		pat := raw[1:]
		if i := indexByte(pat, ':'); i >= 0 {
			pat = pat[i+1:]
		} else {
			pat = nil
		}
		b, err := d.directory(pat)
		if err != nil {
			d.setStatus(74, "DRIVE NOT READY")
			return nil, false
		}
		d.setStatus(0, " OK")
		return b, true
	}
	name, _ := splitName(raw)
	files, _ := d.files()
	for _, f := range files {
		if !f.closed || f.typ == disk.DEL || f.typ == disk.REL || f.typ == disk.CBM {
			continue
		}
		if !match(name, f.name, d.img == nil) {
			continue
		}
		b, err := d.read(f)
		if err != nil {
			d.setStatus(66, "ILLEGAL TRACK OR SECTOR")
			return nil, false
		}
		d.setStatus(0, " OK")
		return b, true
	}
	d.setStatus(62, "FILE NOT FOUND")
	return nil, false
}

func (d *Drive) read(f file) ([]byte, error) {
	if d.img != nil {
		return d.img.ReadFile(f.index)
	}
	return fsutil.ReadCapped(f.path, maxFileSize)
}

// save stores a program file.
func (d *Drive) save(raw []byte, prg []byte) {
	name, replace := splitName(raw)
	if len(name) == 0 || indexByte(name, '*') >= 0 || indexByte(name, '?') >= 0 || name[0] == '$' {
		d.setStatus(33, "SYNTAX ERROR")
		return
	}
	if d.img != nil {
		d.saveImage(name, replace, prg)
		return
	}
	host := disk.HostName(name, disk.PRG)
	if filepath.Base(host) != host || strings.ContainsAny(host, `/\`) {
		d.setStatus(33, "SYNTAX ERROR")
		return
	}
	path := filepath.Join(d.folder, host)
	if _, err := os.Lstat(path); err == nil && !replace {
		d.setStatus(63, "FILE EXISTS")
		return
	}
	if err := fsutil.WriteAtomic(path, 0o644, func(w io.Writer) error {
		_, err := w.Write(prg)
		return err
	}); err != nil {
		d.setStatus(25, "WRITE ERROR")
		return
	}
	d.setStatus(0, " OK")
}

func (d *Drive) saveImage(name []byte, replace bool, prg []byte) {
	ents, _ := d.img.Entries()
	for _, e := range ents {
		if e.Closed && string(e.Name) == string(name) {
			if !replace {
				d.setStatus(63, "FILE EXISTS")
				return
			}
			if err := d.img.Delete(e.Index); err != nil {
				d.setStatus(25, "WRITE ERROR")
				return
			}
			break
		}
	}
	if _, err := d.img.AddFile(append([]byte(nil), name...), disk.PRG, prg); err != nil {
		switch {
		case errors.Is(err, disk.ErrDiskFull):
			d.setStatus(72, "DISK FULL")
		default:
			d.setStatus(25, "WRITE ERROR")
		}
		return
	}
	d.dirty = true
	d.setStatus(0, " OK")
}

// directory makes the directory listing as the drive sends it: a BASIC
// program loaded at $0401 whose lines are the header (line 0, the disk name
// in reverse), one line per file (the blocks as the line number) and the
// free blocks.
func (d *Drive) directory(pattern []byte) ([]byte, error) {
	files, err := d.files()
	if err != nil && files == nil {
		return nil, err
	}
	var title, id []byte
	free := 664
	if d.img != nil {
		title = d.img.Name()
		id = append(d.img.ID(), ' ')
		id = append(id, d.img.DOSType()...)
		free = d.img.FreeBlocks()
	} else {
		title = []byte(strings.ToUpper(asciiOnly(filepath.Base(d.folder))))
		id = []byte("PZ 2A")
	}
	load := 0x0401
	out := []byte{byte(load), byte(load >> 8)}
	line := func(num int, text []byte) {
		next := load + len(out) - 2 + 4 + len(text) + 1
		out = append(out, byte(next), byte(next>>8), byte(num), byte(num>>8))
		out = append(out, text...)
		out = append(out, 0)
	}
	head := []byte{0x12, '"'}
	head = append(head, padName(title)...)
	head = append(head, '"', ' ')
	head = append(head, padTo(id, 5)...)
	line(0, head)
	for _, f := range files {
		if len(out) > 0xF000 {
			break
		}
		if pattern != nil && !match(pattern, f.name, d.img == nil) {
			continue
		}
		var t []byte
		switch {
		case f.blocks < 10:
			t = append(t, "   "...)
		case f.blocks < 100:
			t = append(t, "  "...)
		case f.blocks < 1000:
			t = append(t, ' ')
		}
		t = append(t, '"')
		t = append(t, f.name...)
		t = append(t, '"')
		for i := len(f.name); i < disk.MaxNameLen; i++ {
			t = append(t, ' ')
		}
		if f.closed {
			t = append(t, ' ')
		} else {
			t = append(t, '*')
		}
		t = append(t, strings.ToUpper(f.typ.String())...)
		if f.locked {
			t = append(t, '<')
		} else {
			t = append(t, ' ')
		}
		line(f.blocks, t)
	}
	line(free, []byte("BLOCKS FREE.             "))
	out = append(out, 0, 0)
	return out, nil
}

// padName pads a name to 16 characters with spaces ($A0 padding shows as a
// space too).
func padName(b []byte) []byte {
	out := make([]byte, 0, disk.MaxNameLen)
	for _, c := range b {
		if len(out) == disk.MaxNameLen {
			break
		}
		if c == 0xA0 {
			c = ' '
		}
		out = append(out, c)
	}
	return padTo(out, disk.MaxNameLen)
}

func padTo(b []byte, n int) []byte {
	out := append([]byte(nil), b...)
	for i := range out {
		if out[i] == 0xA0 {
			out[i] = ' '
		}
	}
	for len(out) < n {
		out = append(out, ' ')
	}
	return out[:n]
}

// asciiOnly keeps the characters of s that PETSCII shows as they are.
func asciiOnly(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 0x20 && c < 0x7B && c != '"' {
			sb.WriteByte(c)
		}
	}
	return sb.String()
}
