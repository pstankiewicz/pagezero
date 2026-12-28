package animcap

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/c64/screen"
	"pagezero/internal/vice/binmon"
)

// display makes a debug frame of 20x10 with a visible area of 16x6 at (2,2),
// the border colour 14 and the inside filled by f(x, y) (x, y in the inside).
func display(f func(x, y int) byte) binmon.Display {
	d := binmon.Display{DebugWidth: 20, DebugHeight: 10, InnerX: 2, InnerY: 2, InnerWidth: 16, InnerHeight: 6, BitsPerPixel: 8}
	d.Pixels = make([]byte, 200)
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			v := byte(14)
			if x >= 2 && x < 18 && y >= 2 && y < 8 {
				v = f(x-2, y-2)
			}
			d.Pixels[y*20+x] = v
		}
	}
	return d
}

func TestPicture(t *testing.T) {
	d := display(func(x, y int) byte { return byte(x) | 0x30 }) // high bits must go
	pix, w, h, err := Picture(d, false, nil)
	if err != nil || w != 20 || h != 10 || len(pix) != 200 {
		t.Fatalf("full: %d %d %d %v", w, h, len(pix), err)
	}
	if pix[0] != 14 || pix[2*20+3] != 1 {
		t.Errorf("pixels %d %d", pix[0], pix[2*20+3])
	}
	pix, w, h, err = Picture(d, true, make([]byte, 5))
	if err != nil || w != 16 || h != 6 || len(pix) != 96 {
		t.Fatalf("crop: %d %d %d %v", w, h, len(pix), err)
	}
	for x := 0; x < 16; x++ {
		if pix[x] != byte(x) {
			t.Fatalf("crop row 0 at %d: %d", x, pix[x])
		}
	}
	d.BitsPerPixel = 32
	if _, _, _, err := Picture(d, false, nil); !errors.Is(err, ErrDepth) {
		t.Errorf("32 bit: %v", err)
	}
	d = display(func(x, y int) byte { return 0 })
	d.InnerWidth = 40
	if _, _, _, err := Picture(d, true, nil); err == nil {
		t.Error("an area outside the frame was accepted")
	}
	d.Pixels = d.Pixels[:10]
	if _, _, _, err := Picture(d, false, nil); err == nil {
		t.Error("short pixel data was accepted")
	}
}

func TestGIFStream(t *testing.T) {
	const w, h = 12, 8
	mk := func(f func(x, y int) byte) []byte {
		p := make([]byte, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				p[y*w+x] = f(x, y)
			}
		}
		return p
	}
	f0 := mk(func(x, y int) byte { return 6 })
	f1 := mk(func(x, y int) byte {
		if x >= 3 && x < 5 && y >= 2 && y < 4 {
			return 1
		}
		return 6
	})
	f2 := mk(func(x, y int) byte { return byte((x + y) % 16) })
	frames := [][]byte{f0, f0, f1, f2, f2}
	at := []time.Duration{0, 20 * time.Millisecond, 40 * time.Millisecond, 100 * time.Millisecond, 120 * time.Millisecond}
	var out bytes.Buffer
	if err := Encode(&out, w, h, &screen.Colodore, frames, at, 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatalf("the standard decoder refuses the file: %v", err)
	}
	if g.Config.Width != w || g.Config.Height != h {
		t.Errorf("size %dx%d", g.Config.Width, g.Config.Height)
	}
	if g.LoopCount != 0 {
		t.Errorf("loop count %d, want 0 (forever)", g.LoopCount)
	}
	// f0 and its twin are one frame, then f1, then f2 (and its twin).
	if len(g.Image) != 3 {
		t.Fatalf("%d frames stored, want 3", len(g.Image))
	}
	// Delays in centiseconds: f0 lasts 40 ms, f1 60 ms, f2 100 ms.
	want := []int{4, 6, 10}
	for i, d := range g.Delay {
		if d != want[i] {
			t.Errorf("delay %d is %d cs, want %d", i, d, want[i])
		}
	}
	// The second frame is only the box that changed.
	if r := g.Image[1].Rect; r != image.Rect(3, 2, 5, 4) {
		t.Errorf("frame 1 box %v", r)
	}
	// The palette is the C64's, entry 16 is the transparent one.
	pal := g.Image[0].Palette
	for i := 0; i < 16; i++ {
		r, gr, b, _ := pal[i].RGBA()
		c := screen.Colodore[i]
		if uint8(r>>8) != c.R || uint8(gr>>8) != c.G || uint8(b>>8) != c.B {
			t.Errorf("colour %d is %v, want %v", i, pal[i], c)
		}
	}
	if len(pal) != 32 {
		t.Errorf("palette has %d entries", len(pal))
	}
	// Playing the frames over each other gives the pictures that went in.
	canvas := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	for i, fr := range g.Image {
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		wantPix := [][]byte{f0, f1, f2}[i]
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if got := canvas.ColorIndexAt(x, y); got != wantPix[y*w+x] {
					t.Fatalf("frame %d pixel %d,%d is %d, want %d", i, x, y, got, wantPix[y*w+x])
				}
			}
		}
	}
}

func TestGIFMinimumDelay(t *testing.T) {
	var out bytes.Buffer
	a, b := make([]byte, 4), []byte{1, 0, 0, 0}
	// 1 ms apart would be 0 cs: browsers would show 10; the writer says 2.
	if err := Encode(&out, 2, 2, nil, [][]byte{a, b}, []time.Duration{0, time.Millisecond}, 2*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&out)
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range g.Delay {
		if d < 2 {
			t.Errorf("delay %d is %d cs", i, d)
		}
	}
}

func TestGIFBadFrame(t *testing.T) {
	if _, err := newGIFWriter(&bytes.Buffer{}, 0, 5, &screen.Pepto); err == nil {
		t.Error("an empty picture was accepted")
	}
	g, err := newGIFWriter(&bytes.Buffer{}, 4, 4, &screen.Pepto)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Add(make([]byte, 3), 0); err == nil {
		t.Error("a short frame was accepted")
	}
}

// fakeGrab gives a picture that changes every call.
func fakeGrab(n *atomic.Int32) Grab {
	return func(ctx context.Context) (binmon.Display, error) {
		i := int(n.Add(1))
		return display(func(x, y int) byte {
			if x == i%16 {
				return 1
			}
			return 6
		}), nil
	}
}

func opts(dir string, f Format) Options {
	o := Options{Format: f, FPS: 200, Duration: 80 * time.Millisecond}
	if f == GIF {
		o.Out = filepath.Join(dir, "cap", "out.gif")
	} else {
		o.Out = filepath.Join(dir, "cap", "seq")
		o.Prefix = "run"
	}
	return o
}

func TestRecordGIF(t *testing.T) {
	var n atomic.Int32
	dir := t.TempDir()
	o := opts(dir, GIF)
	var seen atomic.Int32
	res, err := Record(context.Background(), o, fakeGrab(&n), nil, func(f int, _ time.Duration) { seen.Store(int32(f)) })
	if err != nil {
		t.Fatal(err)
	}
	if res.End != EndDone || res.Frames < 5 || int(seen.Load()) != res.Frames {
		t.Errorf("result %+v, progress saw %d", res, seen.Load())
	}
	if res.Width != 20 || res.Height != 10 {
		t.Errorf("size %dx%d", res.Width, res.Height)
	}
	if res.Interval <= 0 || res.FPS() <= 0 || res.FPS() > 250 {
		t.Errorf("interval %v, %f fps", res.Interval, res.FPS())
	}
	st, err := os.Stat(o.Out)
	if err != nil || st.Size() != res.Bytes {
		t.Fatalf("file %v, result says %d bytes: %v", st, res.Bytes, err)
	}
	if _, err := os.Stat(o.Out + ".part"); err == nil {
		t.Error("the .part file is still there")
	}
	f, _ := os.Open(o.Out)
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != res.Stored || res.Stored != res.Frames {
		t.Errorf("%d frames in the file, %d stored, %d grabbed", len(g.Image), res.Stored, res.Frames)
	}
}

func TestRecordCropAndPNGSequence(t *testing.T) {
	var n atomic.Int32
	dir := t.TempDir()
	o := opts(dir, PNGSeq)
	o.Crop = true
	res, err := Record(context.Background(), o, fakeGrab(&n), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 16 || res.Height != 6 {
		t.Errorf("cropped size %dx%d", res.Width, res.Height)
	}
	for i := 1; i <= res.Frames; i++ {
		name := filepath.Join(o.Out, SequenceName("run", i))
		f, err := os.Open(name)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 16 || b.Dy() != 6 {
			t.Fatalf("frame %d is %v", i, b)
		}
	}
	if _, err := os.Stat(filepath.Join(o.Out, SequenceName("run", res.Frames+1))); err == nil {
		t.Error("more files than frames")
	}
	if res.Stored != res.Frames || res.Bytes <= 0 {
		t.Errorf("result %+v", res)
	}
	if got := SequenceName("", 12); got != "frame-0012.png" {
		t.Errorf("name %q", got)
	}
}

func TestRecordStopKeepsFrames(t *testing.T) {
	for _, f := range []Format{GIF, PNGSeq} {
		var n atomic.Int32
		o := opts(t.TempDir(), f)
		o.Duration = 10 * time.Second
		stop := make(chan struct{})
		start := time.Now()
		res, err := Record(context.Background(), o, fakeGrab(&n), stop, func(frames int, _ time.Duration) {
			if frames == 4 {
				close(stop)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.End != EndStopped || res.Frames < 4 || time.Since(start) > 3*time.Second {
			t.Errorf("format %d: %+v after %v", f, res, time.Since(start))
		}
		if _, err := os.Stat(o.Out); err != nil {
			t.Errorf("format %d: nothing written: %v", f, err)
		}
	}
}

func TestRecordCancelRemovesOutput(t *testing.T) {
	for _, f := range []Format{GIF, PNGSeq} {
		var n atomic.Int32
		dir := t.TempDir()
		o := opts(dir, f)
		o.Duration = 10 * time.Second
		ctx, cancel := context.WithCancel(context.Background())
		_, err := Record(ctx, o, fakeGrab(&n), nil, func(frames int, _ time.Duration) {
			if frames == 3 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("format %d: error %v", f, err)
		}
		ents, _ := os.ReadDir(filepath.Join(dir, "cap"))
		if len(ents) != 0 {
			t.Errorf("format %d: left %d entries", f, len(ents))
		}
	}
}

func TestRecordCaps(t *testing.T) {
	var n atomic.Int32
	o := opts(t.TempDir(), GIF)
	o.Duration = 10 * time.Second
	o.MaxPixels = 200 * 3 // three whole frames
	res, err := Record(context.Background(), o, fakeGrab(&n), nil, nil)
	if err != nil || res.End != EndPixels || res.Frames != 3 {
		t.Fatalf("pixel cap: %+v %v", res, err)
	}
	if _, err := gif.DecodeAll(mustOpen(t, o.Out)); err != nil {
		t.Errorf("the capped file is not a valid GIF: %v", err)
	}

	n.Store(0)
	o = opts(t.TempDir(), PNGSeq)
	o.Duration = 10 * time.Second
	o.MaxBytes = 1 // the first file passes it
	res, err = Record(context.Background(), o, fakeGrab(&n), nil, nil)
	// The PNG files are written by another goroutine, so how many frames are
	// grabbed before the loop sees the written bytes depends on the scheduler:
	// only "at least one, and far fewer than the time allows" holds.
	if err != nil || res.End != EndSize || res.Frames < 1 || res.Frames > 100 || res.Stored != res.Frames {
		t.Fatalf("size cap: %+v %v", res, err)
	}
}

func mustOpen(t *testing.T, p string) *os.File {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestRecordGrabErrors(t *testing.T) {
	boom := errors.New("vice is gone")
	o := opts(t.TempDir(), GIF)
	if _, err := Record(context.Background(), o, func(context.Context) (binmon.Display, error) { return binmon.Display{}, boom }, nil, nil); !errors.Is(err, boom) {
		t.Errorf("first grab fails: %v", err)
	}
	if _, err := os.Stat(o.Out + ".part"); err == nil {
		t.Error("a .part file was left")
	}

	// The machine ends in the middle: what was taken is kept.
	var n atomic.Int32
	inner := fakeGrab(&n)
	o = opts(t.TempDir(), GIF)
	o.Duration = 10 * time.Second
	res, err := Record(context.Background(), o, func(ctx context.Context) (binmon.Display, error) {
		if n.Load() >= 4 {
			return binmon.Display{}, boom
		}
		return inner(ctx)
	}, nil, nil)
	if err != nil || res.End != EndGrabError || !errors.Is(res.GrabErr, boom) || res.Frames != 4 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(o.Out); err != nil {
		t.Error(err)
	}
}

func TestRecordSkipsResizedFrames(t *testing.T) {
	var n atomic.Int32
	inner := fakeGrab(&n)
	o := opts(t.TempDir(), GIF)
	res, err := Record(context.Background(), o, func(ctx context.Context) (binmon.Display, error) {
		d, _ := inner(ctx)
		if n.Load() == 3 {
			d.DebugWidth, d.DebugHeight, d.InnerWidth, d.InnerHeight = 10, 20, 4, 4
			d.Pixels = make([]byte, 200)
		}
		return d, nil
	}, nil, nil)
	if err != nil || res.Skipped != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestRecordBadOptions(t *testing.T) {
	var n atomic.Int32
	o := opts(t.TempDir(), GIF)
	o.FPS = 0
	if _, err := Record(context.Background(), o, fakeGrab(&n), nil, nil); err == nil {
		t.Error("no rate was accepted")
	}
}

func TestBorderPicture(t *testing.T) {
	d := binmon.Display{DebugWidth: 504, DebugHeight: 312, InnerX: 136, InnerY: 51, InnerWidth: 320, InnerHeight: 200, BitsPerPixel: 8}
	d.Pixels = make([]byte, 504*312)
	d.Pixels[15*504+104] = 5 // first pixel of the visible border
	d.Pixels[286*504+487] = 7
	pix, w, h, full, err := BorderPicture(d, nil)
	if err != nil || full || w != 384 || h != 272 || pix[0] != 5 || pix[len(pix)-1] != 7 {
		t.Fatalf("pal: %d %d %v %v", w, h, full, err)
	}
	d.DebugHeight, d.Pixels = 300, make([]byte, 504*300)
	pix, w, h, full, err = BorderPicture(d, nil)
	if err != nil || !full || w != 504 || h != 300 || len(pix) != 504*300 {
		t.Fatalf("odd frame: %d %d %v %v", w, h, full, err)
	}
	d.BitsPerPixel = 32
	if _, _, _, _, err := BorderPicture(d, nil); !errors.Is(err, ErrDepth) {
		t.Errorf("32 bit: %v", err)
	}
}
