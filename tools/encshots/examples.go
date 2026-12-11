package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/examples"
	"pagezero/internal/guest"
	"pagezero/internal/lang/comal"
	"pagezero/internal/lang/forth"
	"pagezero/internal/lang/logo"
	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
)

// runExamples makes the screenshots of the Help > Examples window into out:
// each example is built from its own code, run in the emulator of its
// machine and the emulator writes its screen when it quits
// (-exitscreenshot). Machines whose emulator is not on PATH, and examples
// that need an image the repository cannot ship, are reported and skipped:
// the window shows a placeholder for them.
func runExamples(only string, wait time.Duration, out string) error {
	if err := examples.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	made, skipped := 0, 0
	for _, e := range examples.All() {
		if only != "" && e.ID != only {
			continue
		}
		name := filepath.Join(out, examples.ShotName(e.ID))
		err := shootExample(e, wait, name)
		if errors.Is(err, errSkip) {
			fmt.Printf("%s: skipped: %v\n", e.ID, err)
			skipped++
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", e.ID, err)
		}
		st, _ := os.Stat(name)
		fmt.Printf("%s: %d bytes\n", name, st.Size())
		made++
	}
	fmt.Printf("%d screenshots, %d skipped\n", made, skipped)
	return nil
}

var errSkip = errors.New("skip")

func skipf(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{errSkip}, a...)...)
}

func shootExample(e examples.Example, wait time.Duration, name string) error {
	m, ok := machine.Get(e.Machine)
	if !ok {
		return skipf("unknown machine %s", e.Machine)
	}
	if m.Emulator != "" {
		return skipf("%s does not run in VICE", e.Machine)
	}
	exe, err := exec.LookPath(vice.ExeName(m.ViceBinary))
	if err != nil {
		return skipf("%s is not on PATH", m.ViceBinary)
	}
	exe, _ = filepath.Abs(exe)
	if why, ok := noShot[e.ID]; ok {
		return skipf("%s", why)
	}
	tmp, err := os.MkdirTemp("", "exshots-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, "p")
	if err := examples.Extract(e.ID, dir); err != nil {
		return err
	}
	p, err := project.Load(dir)
	if err != nil {
		return err
	}
	raw := filepath.Join(tmp, "exit.png")
	cfg := vice.Config{
		Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: tmp,
		Model: m.ViceModelFor(false), Memory: m.ViceMemory,
		ExtraArgs: append(append([]string{}, m.ViceArgs...), "-exitscreenshot", raw),
	}
	if g, ok := guests[e.Language]; ok {
		if err := runGuest(g, e, dir, cfg, wait); err != nil {
			return err
		}
		return palettize(raw, name, 0)
	}
	opts := build.Options{Settings: settings.Default(), Compilers: builtin.Compilers(), Trusted: true}
	if e.Language == "trse" {
		trse := findImage("PAGEZERO_TRSE", trseDefault)
		if trse == "" {
			return skipf("TRSE is not installed (PAGEZERO_TRSE)")
		}
		opts.TrseTools = &toolchain.TrseTools{Trse: trse}
	}
	res, err := build.Build(context.Background(), p, p.Targets[0].Name, opts)
	if err != nil {
		return skipf("build: %v", err)
	}
	if !res.OK {
		return skipf("build failed: %+v", res.Diagnostics)
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
	if err != nil {
		return err
	}
	if w, ok := waits[e.ID]; ok {
		wait = w
	}
	time.Sleep(wait)
	if err := s.Stop(); err != nil {
		return err
	}
	return palettize(raw, name, maskRows[e.ID])
}

// noShot lists the examples that get no picture, with the reason.
var noShot = map[string]string{
	"comal-tables":   "COMAL 2.01 answers ILLEGAL CHARACTER at the PRINT line of the example: the screen shows an error, not the program",
	"x16-vera-text":  "x16emu has no screenshot option; its GIF shows the ROM banner and logo around the program's line",
	"basic-sound":    "a sound program: the screen stays empty",
	"random-numbers": "the SID noise does not run under the dummy sound device, the screen stays empty",
}

// waits are the examples that need longer than the default to show their
// result; maskRows are the examples that start from the BASIC prompt, whose
// startup banner (ROM text) is wiped from the first text rows of the picture.
var (
	waits    = map[string]time.Duration{"disk-load": 20 * time.Second}
	maskRows = map[string]int{
		"raster-bar": 8, "sprite-joystick": 8, "sprite-multiplexer": 8, "basic-sound": 8, "basic-sprite": 8,
	}
)

// Where the programs that are not part of the repository are found: the
// environment variable, else the place the maintainer keeps them.
const (
	trseDefault = "/private/tmp/claude-501/-Users-void-projects-pagezero/d646a357-0cb6-4846-be50-03341820087e/scratchpad/tools-dl/trse/trse/trse.app/Contents/MacOS/trse"
	dfDefault   = "/private/tmp/claude-501/-Users-void-projects-pagezero/d646a357-0cb6-4846-be50-03341820087e/scratchpad/df-crt/durexforth-v5_0_0.crt"
)

func findImage(env, def string) string {
	if v := os.Getenv(env); v != "" {
		def = v
	}
	if def == "" {
		return ""
	}
	if st, err := os.Stat(def); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return def
}

// guestInfo describes an interpreter that runs inside the emulator.
type guestInfo struct {
	spec  guest.Spec
	env   string // the variable naming the cartridge or the language disk
	def   string
	start string // the command that starts the example, typed last
}

var guests = map[string]guestInfo{
	"forth": {forth.Guest, "PAGEZERO_DUREXFORTH", dfDefault, "cycle"},
	"comal": {comal.Guest, "PAGEZERO_COMAL", filepath.Join(os.Getenv("HOME"), "c64-test", "comal80.crt"), ""},
	"logo":  {logo.Guest, "PAGEZERO_LOGO", filepath.Join(os.Getenv("HOME"), "c64-test", "logo.d64"), "flower"},
}

// runGuest starts the interpreter with the example on a disk, types what the
// IDE types, and leaves the emulator to run for wait before it is stopped by
// the caller's screenshot-on-exit. The image is the user's own and is never
// copied anywhere.
func runGuest(g guestInfo, e examples.Example, dir string, cfg vice.Config, wait time.Duration) error {
	img := findImage(g.env, g.def)
	if img == "" {
		return skipf("%s is not set and not found: the interpreter image is not shipped", g.env)
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.Main)))
	if err != nil {
		return err
	}
	disk, run, probs := guest.BuildDisk(g.spec, "shot", []guest.Source{{Path: e.Main, Data: data}}, g.start)
	if len(probs) > 0 {
		return fmt.Errorf("guest disk: %+v", probs)
	}
	d64 := filepath.Join(dir, "..", "work.d64")
	if err := os.WriteFile(d64, disk, 0o600); err != nil {
		return err
	}
	cfg.Warp = true
	if g.spec.ImageDisk {
		cfg.Disk8, cfg.Disk8RO, cfg.Disk9 = img, true, d64
	} else {
		cfg.Cartridge = vice.Cartridge{Path: img}
		cfg.Disk8 = d64
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	for _, st := range run.Boot {
		if _, err := s.TypeWhenReady(ctx, st.Ready, st.Keys, st.Timeout); err != nil {
			_ = s.Stop()
			return err
		}
	}
	seen, err := s.TypeWhenReady(ctx, run.Ready, run.Keys, 60*time.Second)
	if err != nil || !seen {
		_ = s.Stop()
		return fmt.Errorf("the banner of %s never showed (%v)", e.Language, err)
	}
	if err := s.WaitSettled(ctx, 90*time.Second); err != nil {
		_ = s.Stop()
		return err
	}
	if err := vice.SetWarp(ctx, s.Client(), false); err != nil {
		_ = s.Stop()
		return err
	}
	_ = s.Client().Resume(ctx)
	if run.Last != "" {
		if _, err := s.TypeWhenReady(ctx, "", run.Last, time.Millisecond); err != nil {
			_ = s.Stop()
			return err
		}
	}
	time.Sleep(max(wait, 6*time.Second))
	return s.Stop()
}

// palettize reads VICE's screenshot, trims the empty rows and columns of
// plain border that are not needed (none: the whole picture is kept) and
// saves it as a palettized PNG of the colours it uses.
func palettize(in, out string, mask int) error {
	b, err := os.ReadFile(in)
	if err != nil {
		return fmt.Errorf("the emulator wrote no screenshot: %w", err)
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return err
	}
	r := src.Bounds()
	var pal color.Palette
	idx := map[color.RGBA]uint8{}
	dst := image.NewPaletted(image.Rect(0, 0, r.Dx(), r.Dy()), nil)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.RGBAModel.Convert(src.At(x, y)).(color.RGBA)
			c.A = 255
			i, ok := idx[c]
			if !ok {
				if len(pal) == 256 {
					return errors.New("more than 256 colours")
				}
				i = uint8(len(pal))
				idx[c] = i
				pal = append(pal, c)
			}
			dst.Pix[(y-r.Min.Y)*dst.Stride+x-r.Min.X] = i
		}
	}
	dst.Palette = pal
	if mask > 0 {
		maskBanner(dst, mask)
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, dst); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// maskBanner wipes the text of the first rows of a C64 picture: the pixels
// of the light blue BASIC text inside the 320x200 area (at 32,35 in the
// 384x272 picture) become the commonest colour of that area. The startup
// banner is ROM output, not the example's own.
func maskBanner(img *image.Paletted, rows int) {
	b := img.Bounds()
	if b.Dx() != 384 || b.Dy() != 272 {
		return
	}
	in := image.Rect(32, 35, 32+320, 35+200)
	count := map[uint8]int{}
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			count[img.ColorIndexAt(x, y)]++
		}
	}
	var bg uint8
	for i, n := range count {
		if n > count[bg] || (n == count[bg] && i < bg) {
			bg = i
		}
	}
	// The text is light blue, as is the border at power-on.
	tr, tg, tb, _ := img.At(2, 2).RGBA()
	for y := in.Min.Y; y < in.Min.Y+rows*8; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r == tr && g == tg && bl == tb {
				img.SetColorIndex(x, y, bg)
			}
		}
	}
}
