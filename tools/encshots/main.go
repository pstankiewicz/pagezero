// Command encshots makes the screenshots of the encyclopedia: every step
// that an entry shows with "@shot NN" is built with the built-in assembler,
// run in VICE (x64sc on PATH or -vice, sound on the dummy device, the
// binary monitor on 127.0.0.1), and after a few seconds the screen is read
// through the monitor's display command and saved as a 16-colour palettized
// PNG in internal/encyclopedia/data/shots/<entry>-<step>.png.
//
// It is run by hand on a machine with VICE, never by the tests:
//
//	go run ./tools/encshots [-entry id] [-wait 6s] [-vice /path/to/x64sc]
//
// The images come from the entries' own code only, so they hold no personal
// data. Run go run ./tools/zdata afterwards if an entry text was changed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/c64/screen"
	"pagezero/internal/encyclopedia"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// The border kept around the 320x200 picture, in pixels.
const (
	borderX = 32
	borderY = 24
)

func main() {
	only := flag.String("entry", "", "only this entry")
	wait := flag.Duration("wait", 6*time.Second, "how long each step runs before the screen is taken")
	viceExe := flag.String("vice", "", "the x64sc executable (default: from PATH)")
	out := flag.String("out", filepath.Join("internal", "encyclopedia", "data", "shots"), "output folder")
	exs := flag.Bool("examples", false, "make the screenshots of Help > Examples (-entry picks one example) into internal/examples/data/shots")
	flag.Parse()
	if *exs {
		o := *out
		if o == filepath.Join("internal", "encyclopedia", "data", "shots") {
			o = filepath.Join("internal", "examples", "data", "shots")
		}
		if err := runExamples(*only, *wait, o); err != nil {
			fail(err)
		}
		return
	}
	exe := *viceExe
	if exe == "" {
		p, err := exec.LookPath(vice.DefaultExeName())
		if err != nil {
			fail(fmt.Errorf("%s is not on PATH; pass -vice", vice.DefaultExeName()))
		}
		exe = p
	}
	exe, _ = filepath.Abs(exe)
	c := encyclopedia.Load()
	if errs := c.Errs(); len(errs) > 0 {
		fail(errors.Join(errs...))
	}
	n := 0
	for _, e := range c.All() {
		if *only != "" && e.ID != *only {
			continue
		}
		for _, step := range shotSteps(e) {
			name := filepath.Join(*out, encyclopedia.ShotName(e.ID, step))
			if err := shoot(exe, e, step, *wait, name); err != nil {
				fail(fmt.Errorf("%s step %s: %w", e.ID, step, err))
			}
			st, _ := os.Stat(name)
			fmt.Printf("%s: %d bytes\n", name, st.Size())
			n++
		}
	}
	fmt.Printf("%d screenshots\n", n)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "encshots:", err)
	os.Exit(1)
}

// shotSteps lists the steps an entry shows as screenshots, in either
// language.
func shotSteps(e *encyclopedia.Entry) []string {
	seen := map[string]bool{}
	var out []string
	for _, sec := range encyclopedia.Sections {
		for _, txt := range []string{e.Text[sec].EN, e.Text[sec].PL} {
			for _, line := range strings.Split(txt, "\n") {
				if s, ok := strings.CutPrefix(strings.TrimSpace(line), "@shot "); ok && !seen[s] {
					seen[s] = true
					out = append(out, strings.TrimSpace(s))
				}
			}
		}
	}
	return out
}

func shoot(exe string, e *encyclopedia.Entry, step string, wait time.Duration, name string) error {
	tmp, err := os.MkdirTemp("", "encshots-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, "step")
	if err := e.Extract(step, dir); err != nil {
		return err
	}
	p, err := project.Load(dir)
	if err != nil {
		return err
	}
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, build.Options{
		Settings: settings.Default(), Compilers: builtin.Compilers(),
	})
	if err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("build failed: %+v", res.Diagnostics)
	}
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: tmp}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
	if err != nil {
		return err
	}
	defer s.Stop()
	time.Sleep(wait)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d, err := s.Client().DisplayGet(ctx, true)
	if err != nil {
		return err
	}
	if d.BitsPerPixel != 8 {
		return fmt.Errorf("display depth %d", d.BitsPerPixel)
	}
	w, h := int(d.DebugWidth), int(d.DebugHeight)
	// VICE reports the 320x200 area one row lower than its buffer holds it
	// (see internal/gfx/display/real_test.go).
	x0, y0 := int(d.InnerX), int(d.InnerY)-1
	r := image.Rect(x0-borderX, y0-borderY, x0+int(d.InnerWidth)+borderX, y0+int(d.InnerHeight)+borderY).Intersect(image.Rect(0, 0, w, h))
	pal := make(color.Palette, 16)
	for i, c := range screen.Pepto {
		pal[i] = c
	}
	img := image.NewPaletted(image.Rect(0, 0, r.Dx(), r.Dy()), pal)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.Pix[(y-r.Min.Y)*img.Stride+x-r.Min.X] = d.Pixels[y*w+x] & 15
		}
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
