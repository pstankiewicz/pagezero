// Command icons renders the PageZero app icon set from the design geometry
// in design.go. It uses only the standard library and no SVG renderer.
//
// Usage, from the repository root:
//
//	go run ./tools/icons [-out assets/icons]
//
// It writes PNGs (pagezero-<size>.png), pagezero.ico, the macOS
// pagezero.iconset folder, the Linux hicolor tree, and pagezero.icns when
// the macOS iconutil tool is available.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
)

var (
	pngSizes     = []int{16, 24, 32, 48, 64, 128, 256, 512, 1024}
	icoSizes     = []int{16, 24, 32, 48, 64, 128, 256}
	hicolorSizes = []int{16, 24, 32, 48, 64, 128, 256, 512}
)

// iconsetEntry maps an .iconset file name to its pixel size.
type iconsetEntry struct {
	name string
	size int
}

var iconsetEntries = []iconsetEntry{
	{"icon_16x16.png", 16},
	{"icon_16x16@2x.png", 32},
	{"icon_32x32.png", 32},
	{"icon_32x32@2x.png", 64},
	{"icon_128x128.png", 128},
	{"icon_128x128@2x.png", 256},
	{"icon_256x256.png", 256},
	{"icon_256x256@2x.png", 512},
	{"icon_512x512.png", 512},
	{"icon_512x512@2x.png", 1024},
}

func main() {
	out := flag.String("out", filepath.Join("assets", "icons"), "output directory")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "icons:", err)
		os.Exit(1)
	}
}

func writePNG(path string, im image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, im); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func run(out string) error {
	cache := map[int]*image.NRGBA{}
	get := func(size int) *image.NRGBA {
		if im, ok := cache[size]; ok {
			return im
		}
		im := render(size)
		cache[size] = im
		return im
	}

	for _, s := range pngSizes {
		if err := writePNG(filepath.Join(out, fmt.Sprintf("pagezero-%d.png", s)), get(s)); err != nil {
			return err
		}
	}
	for _, s := range hicolorSizes {
		p := filepath.Join(out, "hicolor", fmt.Sprintf("%dx%d", s, s), "apps", "pagezero.png")
		if err := writePNG(p, get(s)); err != nil {
			return err
		}
	}

	var imgs []*image.NRGBA
	for _, s := range icoSizes {
		imgs = append(imgs, get(s))
	}
	ico, err := writeICO(imgs)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "pagezero.ico"), ico, 0o644); err != nil {
		return err
	}

	set := filepath.Join(out, "pagezero.iconset")
	for _, e := range iconsetEntries {
		if err := writePNG(filepath.Join(set, e.name), get(e.size)); err != nil {
			return err
		}
	}
	if _, err := exec.LookPath("iconutil"); err != nil {
		fmt.Println("iconutil not found: skipping pagezero.icns (run on macOS to produce it)")
		return nil
	}
	cmd := exec.Command("iconutil", "-c", "icns", set, "-o", filepath.Join(out, "pagezero.icns"))
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("iconutil: %w", err)
	}
	return nil
}
