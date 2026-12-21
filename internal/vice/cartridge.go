package vice

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
)

// Cartridge is an extension image VICE attaches at start, for a program in a
// BASIC dialect (Simons' BASIC, TSB). The user supplies the file; it comes
// from the user's settings, never from a project.
type Cartridge struct {
	// Path is the absolute path of the image.
	Path string
	// RawOption is the VICE option for an image that is not a .crt file
	// ("-cartsimon" for a raw 16 KiB Simons' BASIC image); empty accepts
	// only .crt files.
	RawOption string
	// RawSize is the size a raw image must have (16384 for Simons' BASIC).
	RawSize int64
}

// crtMagic starts every .crt file.
var crtMagic = []byte("C64 CARTRIDGE")

// args returns the VICE options that attach the image: -cartcrt for a CRT
// file (found by its header, not its name), RawOption for a raw image of
// RawSize bytes.
func (c Cartridge) args() ([]string, error) {
	if c.Path == "" {
		return nil, nil
	}
	if !filepath.IsAbs(c.Path) {
		return nil, fmt.Errorf("vice: cartridge path %q is not absolute", c.Path)
	}
	if strings.ContainsAny(c.Path, "\x00\r\n") {
		return nil, errors.New("vice: bad cartridge path")
	}
	f, err := fsutil.OpenRegular(c.Path)
	if err != nil {
		return nil, fmt.Errorf("vice: cartridge: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("vice: cartridge: %w", err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("vice: cartridge %q is not a file", c.Path)
	}
	head := make([]byte, len(crtMagic))
	n, _ := io.ReadFull(f, head)
	if bytes.Equal(head[:n], crtMagic) {
		return []string{"-cartcrt", c.Path}, nil
	}
	if c.RawOption != "" && st.Size() == c.RawSize {
		return []string{c.RawOption, c.Path}, nil
	}
	if c.RawOption != "" {
		return nil, fmt.Errorf("vice: cartridge %q is neither a .crt file nor a raw image of %d bytes", filepath.Base(c.Path), c.RawSize)
	}
	return nil, fmt.Errorf("vice: cartridge %q is not a .crt file", filepath.Base(c.Path))
}
