package gametest

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/animcap"
	"pagezero/internal/c64/screen"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/vice/binmon"
)

// ShotDir is the folder of the project under which every screenshot of a game
// test is written.
const ShotDir = "build/"

// maxShotPath bounds the path of a screenshot.
const maxShotPath = 200

// Shot saves a picture of the screen (the 320x200 display window without the
// border, as the MCP screen tool's png does) as a PNG file at a frame.
type Shot struct {
	Frame int `toml:"frame"`
	// Path is a .png path below build/ in the project, with "/" or "\"
	// between the folders. Empty: build/gametest/NAME-fFRAME.png.
	Path string `toml:"path,omitempty"`
}

// ShotResult is a picture a replay saved.
type ShotResult struct {
	Frame int
	// Path is the file, relative to the project, with "/".
	Path string
}

// rel is the project path of the file: the written one with "/", or the default.
func (s Shot) rel(name string) string {
	if s.Path == "" {
		if name == "" {
			name = "shot"
		}
		return fmt.Sprintf("%sgametest/%s-f%d.png", ShotDir, name, s.Frame)
	}
	return strings.ReplaceAll(s.Path, `\`, "/")
}

// ShotNameOf is the name the default screenshot files of a test file start
// with: the file's path in the project without the suffix, folders joined by
// "--" and anything but letters, digits, "." and "-" turned into "_", so that
// test files of different folders do not share names. The result is at most
// 100 bytes (the end of the path is kept).
func ShotNameOf(rel string) string {
	rel = strings.TrimSuffix(strings.ReplaceAll(rel, `\`, "/"), Suffix)
	var b strings.Builder
	for _, r := range rel {
		switch {
		case r == '/':
			b.WriteString("--")
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	n := b.String()
	if len(n) > 100 {
		n = n[len(n)-100:]
	}
	return n
}

// dupShot finds the first screenshot step that writes a file an earlier step
// writes: its 1-based number and the file. With name "" (parse time, the file's
// name is not known) default steps are told apart by frame only and explicit
// paths as written; with the name, every step is compared by the file it
// resolves to. Paths are compared without case.
func (t *Test) dupShot(name string) (int, string) {
	seen := map[string]bool{}
	for i, sh := range t.Shots {
		var p string
		if name == "" && sh.Path == "" {
			p = fmt.Sprintf("%sgametest/NAME-f%d.png", ShotDir, sh.Frame)
		} else {
			p = sh.rel(name)
		}
		key := strings.ToLower(p)
		if seen[key] {
			return i + 1, p
		}
		seen[key] = true
	}
	return 0, ""
}

// checkShots refuses a test whose screenshot steps write one file twice, now
// that the default names are known.
func (t *Test) checkShots() error {
	if i, p := t.dupShot(t.ShotName); i > 0 {
		return fmt.Errorf("screenshot %d: the file %s is written twice", i, p)
	}
	return nil
}

func (s Shot) check() error {
	if s.Path == "" {
		return nil
	}
	p := s.rel("")
	if len(p) > maxShotPath {
		return keyed("path", "longer than %d characters", maxShotPath)
	}
	if err := project.CheckRelPath(p); err != nil {
		return keyed("path", "%q: %v", s.Path, err)
	}
	if !hasPrefixFold(p, ShotDir) || len(p) == len(ShotDir) {
		return keyed("path", "%q must be a path below %s", s.Path, ShotDir)
	}
	if !strings.EqualFold(filepath.Ext(p), ".png") {
		return keyed("path", "%q must end in .png", s.Path)
	}
	return nil
}

func hasPrefixFold(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	if project.FoldCase() {
		return strings.EqualFold(s[:len(prefix)], prefix)
	}
	return s[:len(prefix)] == prefix
}

// Picture is a screen grab as palette indices 0 to 15.
type Picture struct {
	Pix  []byte
	W, H int
}

// Screenshotter is a [Machine] that can grab the screen; the replay needs it
// for the screenshot steps.
type Screenshotter interface {
	Screenshot(ctx context.Context) (Picture, error)
}

// Screenshot implements [Screenshotter]: the last frame VICE drew (the
// emulator is stopped at the frame boundary).
func (d *Driver) Screenshot(ctx context.Context) (Picture, error) {
	disp, err := d.c.DisplayGet(ctx, true)
	if err != nil {
		return Picture{}, err
	}
	return pictureOf(disp)
}

// pictureOf cuts the 320x200 display window (no border) out of a grab and checks it: VICE is an
// external process, so every index must be a palette colour.
func pictureOf(disp binmon.Display) (Picture, error) {
	pix, w, h, err := animcap.Picture(disp, true, nil)
	if err != nil {
		return Picture{}, err
	}
	if w <= 0 || h <= 0 || w > 1024 || h > 1024 || len(pix) < w*h {
		return Picture{}, fmt.Errorf("screenshot: the picture is %dx%d with %d pixels", w, h, len(pix))
	}
	pix = pix[:w*h]
	for i, v := range pix {
		pix[i] = v & 15
	}
	return Picture{Pix: pix, W: w, H: h}, nil
}

// writePNG saves the picture in the C64 colours.
func writePNG(abs string, p Picture) error {
	pal := make(color.Palette, 16)
	for i := range pal {
		pal[i] = screen.Pepto[i]
	}
	img := &image.Paletted{Pix: p.Pix, Stride: p.W, Rect: image.Rect(0, 0, p.W, p.H), Palette: pal}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return fsutil.WriteAtomic(abs, 0o644, func(w io.Writer) error { return png.Encode(w, img) })
}

// ShotFile is the absolute file of a screenshot of the project at root, and
// its project path; the file lies inside the root with symbolic links resolved.
func ShotFile(root, name string, s Shot) (abs, rel string, err error) {
	if err := s.check(); err != nil {
		return "", "", err
	}
	if root == "" {
		return "", "", errors.New("screenshot: the project folder is not known")
	}
	rel = s.rel(name)
	if err := project.CheckRelPath(rel); err != nil {
		return "", "", fmt.Errorf("screenshot %q: %v", rel, err)
	}
	abs = filepath.Join(root, filepath.FromSlash(rel))
	if !project.Inside(root, abs) {
		return "", "", fmt.Errorf("screenshot %q leads outside the project", rel)
	}
	if fi, err := os.Lstat(abs); err == nil && !fi.Mode().IsRegular() {
		return "", "", fmt.Errorf("screenshot %q is not a regular file", rel)
	}
	return abs, rel, nil
}

// take saves the screenshot of step i at the current frame.
func (t *Test) take(ctx context.Context, m Machine, s Shot) (ShotResult, error) {
	sh, ok := m.(Screenshotter)
	if !ok {
		return ShotResult{}, errors.New("screenshot: this machine cannot grab the screen")
	}
	abs, rel, err := ShotFile(t.ShotRoot, t.ShotName, s)
	if err != nil {
		return ShotResult{}, err
	}
	pic, err := sh.Screenshot(ctx)
	if err != nil {
		return ShotResult{}, fmt.Errorf("screenshot at frame %d: %w", s.Frame, err)
	}
	if err := writePNG(abs, pic); err != nil {
		return ShotResult{}, fmt.Errorf("screenshot %q: %w", rel, err)
	}
	return ShotResult{Frame: s.Frame, Path: rel}, nil
}
