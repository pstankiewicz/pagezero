// Package animcap records a run of the emulator as an animated GIF or a
// sequence of PNG files. It grabs the screen again and again through a
// function (the debugger's display get), cuts out the picture, and streams
// the frames to the encoder, so a recording never holds more than a few
// frames in memory. The UI starts it in the background and follows the
// progress; nothing here touches a window.
//
// The monitor stops the machine for a moment at every grab, so the rate the
// user asks for is a wish: the frames are stamped with the real time they
// were grabbed at, and the GIF plays at the real speed of the program. The
// result tells the real interval.
package animcap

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
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/c64/screen"
	"pagezero/internal/vice/binmon"
)

// Format is what a recording is written as.
type Format int

const (
	GIF    Format = iota // one animated GIF file
	PNGSeq               // a folder of numbered PNG files
)

// Limits. A recording ends, and keeps what it has, when it passes one.
const (
	// MaxBytes bounds the size of the output.
	MaxBytes = 64 << 20
	// MaxPixels bounds frames x width x height, the work and the memory of
	// the decoders that will open the result.
	MaxPixels = 250_000_000
	// MaxFrames bounds the number of frames.
	MaxFrames = 3600
	// MaxDuration is the longest recording the UI offers.
	MaxDuration = 30 * time.Second
)

// Grab reads the screen of the running machine.
type Grab func(ctx context.Context) (binmon.Display, error)

// Options say what to record.
type Options struct {
	Format   Format
	Out      string // GIF: the file; PNGSeq: the folder (made when needed)
	Prefix   string // PNGSeq: the file name before the number; "frame" when empty
	FPS      int    // frames wanted per second
	Duration time.Duration
	Crop     bool // only the visible area, without the border
	Palette  *screen.Palette
	// MaxBytes and MaxPixels override the limits (tests).
	MaxBytes  int64
	MaxPixels int64
}

// End says why a recording ended.
type End int

const (
	EndDone      End = iota // the time was over
	EndStopped              // the user stopped it
	EndSize                 // the output reached MaxBytes
	EndPixels               // frames x size reached MaxPixels
	EndFrames               // MaxFrames frames
	EndGrabError            // the screen could not be read any more (the machine ended)
)

// Result is what a recording made.
type Result struct {
	Path     string // the file (GIF) or the folder (PNGSeq)
	Frames   int    // frames grabbed
	Stored   int    // frames written (GIF drops frames equal to the last one)
	Skipped  int    // frames dropped because the picture changed size
	Bytes    int64
	Width    int
	Height   int
	Elapsed  time.Duration
	Interval time.Duration // the mean time between two grabs
	End      End
	GrabErr  error // for EndGrabError
}

// FPS is the real rate, Frames over the time they span.
func (r Result) FPS() float64 {
	if r.Interval <= 0 {
		return 0
	}
	return float64(time.Second) / float64(r.Interval)
}

// ErrNoFrames means the recording ended before a single frame was grabbed.
var ErrNoFrames = errors.New("animcap: no frame was grabbed")

// ErrDepth means the display is not made of 8-bit palette indices.
var ErrDepth = errors.New("animcap: the display is not 8 bits per pixel")

// Picture cuts the picture out of a display grab into buf (reused when it is
// big enough): palette indices 0 to 15, the whole frame or the visible area.
func Picture(d binmon.Display, crop bool, buf []byte) (pix []byte, w, h int, err error) {
	if d.BitsPerPixel != 8 {
		return nil, 0, 0, ErrDepth
	}
	fw, fh := int(d.DebugWidth), int(d.DebugHeight)
	x0, y0, w, h := 0, 0, fw, fh
	if crop && d.InnerWidth > 0 && d.InnerHeight > 0 {
		x0, y0, w, h = int(d.InnerX), d.DisplayTop(), int(d.InnerWidth), int(d.InnerHeight)
	}
	return cut(d, x0, y0, w, h, buf)
}

// BorderPicture is Picture for the area VICE's window shows: the display
// window with its border (see binmon.Display.VisibleBorder). full is true
// when the frame has another size and the whole grab is returned.
func BorderPicture(d binmon.Display, buf []byte) (pix []byte, w, h int, full bool, err error) {
	if d.BitsPerPixel != 8 {
		return nil, 0, 0, false, ErrDepth
	}
	x0, y0, w, h, ok := d.VisibleBorder()
	if !ok {
		pix, w, h, err = Picture(d, false, buf)
		return pix, w, h, true, err
	}
	pix, w, h, err = cut(d, x0, y0, w, h, buf)
	return pix, w, h, false, err
}

// cut copies the rectangle x0, y0, w, h out of the grab, masked to 4 bits.
func cut(d binmon.Display, x0, y0, w, h int, buf []byte) (pix []byte, rw, rh int, err error) {
	fw, fh := int(d.DebugWidth), int(d.DebugHeight)
	if w <= 0 || h <= 0 || x0+w > fw || y0+h > fh || len(d.Pixels) < fw*fh {
		return nil, 0, 0, fmt.Errorf("animcap: bad display %dx%d", fw, fh)
	}
	if cap(buf) < w*h {
		buf = make([]byte, w*h)
	}
	pix = buf[:w*h]
	for y := 0; y < h; y++ {
		src := d.Pixels[(y0+y)*fw+x0 : (y0+y)*fw+x0+w]
		dst := pix[y*w : (y+1)*w]
		for i, v := range src {
			dst[i] = v & 15
		}
	}
	return pix, w, h, nil
}

// sink takes frames in order.
type sink interface {
	Add(pix []byte, at time.Duration) error
	Close(end time.Duration) error
	Size() int64
	Stored() int
}

type item struct {
	pix []byte
	at  time.Duration
}

// Record grabs frames until the time is over, stop is closed (the recording
// ends and is kept), or ctx is cancelled (the output is removed and ctx's
// error returned). progress, when set, is called after every frame with the
// frames so far and the time. At most MaxFrames frames are taken.
//
// The grabs and the encoding run in two goroutines, so that the time the
// encoder needs does not stretch the time between grabs.
func Record(ctx context.Context, o Options, grab Grab, stop <-chan struct{}, progress func(frames int, elapsed time.Duration)) (Result, error) {
	if o.FPS <= 0 || o.Duration <= 0 {
		return Result{}, errors.New("animcap: need a rate and a duration")
	}
	if o.Palette == nil {
		o.Palette = &screen.Pepto
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = MaxBytes
	}
	if o.MaxPixels <= 0 {
		o.MaxPixels = MaxPixels
	}
	interval := time.Second / time.Duration(o.FPS)
	res := Result{Path: o.Out}

	var (
		enc     sink
		items   chan item
		free    chan []byte
		encErr  = make(chan error, 1)
		failMu  sync.Mutex
		failed  error // the encoder's first error
		start   time.Time
		first   time.Duration
		last    time.Duration
		cleanup = func() {}
	)
	begin := func(w, h int) error {
		var err error
		enc, cleanup, err = openSink(o, w, h)
		if err != nil {
			return err
		}
		res.Width, res.Height = w, h
		items = make(chan item, 6)
		free = make(chan []byte, 8)
		go func() {
			var err error
			for it := range items {
				if err == nil {
					if err = enc.Add(it.pix, it.at); err != nil {
						failMu.Lock()
						failed = err
						failMu.Unlock()
					}
				}
				select {
				case free <- it.pix:
				default:
				}
			}
			encErr <- err
		}()
		return nil
	}
	// finish ends the encoder goroutine and returns its error.
	finish := func() error {
		if items == nil {
			return nil
		}
		close(items)
		items = nil
		return <-encErr
	}
	fail := func(err error) (Result, error) {
		_ = finish()
		cleanup()
		return res, err
	}

	start = time.Now()
	next := start
	var buf []byte
	for {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		select {
		case <-stop:
			res.End = EndStopped
		default:
		}
		if res.End == EndStopped {
			break
		}
		if time.Since(start) >= o.Duration {
			res.End = EndDone
			break
		}
		if res.Frames >= MaxFrames {
			res.End = EndFrames
			break
		}
		if wait := time.Until(next); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-t.C:
			case <-stop:
				t.Stop()
				res.End = EndStopped
			case <-ctx.Done():
				t.Stop()
				return fail(ctx.Err())
			}
			if res.End == EndStopped {
				break
			}
		}
		d, err := grab(ctx)
		at := time.Since(start)
		if err != nil {
			if cerr := ctx.Err(); cerr != nil {
				return fail(cerr)
			}
			if res.Frames == 0 {
				return fail(err)
			}
			res.End, res.GrabErr = EndGrabError, err
			break
		}
		select {
		case b := <-free:
			buf = b
		default:
			buf = nil
		}
		pix, w, h, err := Picture(d, o.Crop, buf)
		if err != nil {
			return fail(err)
		}
		if enc == nil {
			if err := begin(w, h); err != nil {
				return fail(err)
			}
			first = at
		} else if w != res.Width || h != res.Height {
			res.Skipped++
			next = time.Now().Add(interval)
			continue
		}
		if int64(res.Frames+1)*int64(w)*int64(h) > o.MaxPixels {
			res.End = EndPixels
			break
		}
		select {
		case items <- item{pix: pix, at: at - first}:
		case <-ctx.Done():
			return fail(ctx.Err())
		}
		res.Frames++
		last = at
		if progress != nil {
			progress(res.Frames, at)
		}
		failMu.Lock()
		err = failed
		failMu.Unlock()
		if err != nil {
			// The encoder gave up (a full disk): keep nothing.
			return fail(err)
		}
		if enc.Size() >= o.MaxBytes {
			res.End = EndSize
			break
		}
		// The next grab is due one interval after this one was due; a grab
		// that was late does not make the next ones come in a burst.
		next = next.Add(interval)
		if now := time.Now(); next.Before(now) {
			next = now
		}
	}
	if res.Frames == 0 {
		return fail(ErrNoFrames)
	}
	res.Elapsed = last - first
	if res.Frames > 1 {
		res.Interval = res.Elapsed / time.Duration(res.Frames-1)
	}
	if err := finish(); err != nil {
		cleanup()
		return res, err
	}
	// The last frame lasts one interval, or the time it really took.
	hold := res.Interval
	if hold <= 0 {
		hold = interval
	}
	if err := enc.Close(res.Elapsed + hold); err != nil {
		cleanup()
		return res, err
	}
	res.Bytes, res.Stored = enc.Size(), enc.Stored()
	if err := commit(o); err != nil {
		cleanup()
		return res, err
	}
	return res, nil
}

// ---- GIF sink ----

type gifSink struct {
	g    *gifWriter
	f    *os.File
	part string
}

func (s *gifSink) Add(p []byte, at time.Duration) error { return s.g.Add(p, at) }
func (s *gifSink) Size() int64                          { return s.g.Size() }
func (s *gifSink) Stored() int                          { return s.g.stored }
func (s *gifSink) Close(end time.Duration) error {
	err := s.g.Close(end)
	if cerr := s.f.Close(); err == nil {
		err = cerr
	}
	return err
}

// ---- PNG sequence sink ----

type pngSink struct {
	dir, prefix string
	pal         color.Palette
	w, h        int
	n           int
	bytes       atomic.Int64
	names       []string
	enc         png.Encoder
}

func (s *pngSink) Add(p []byte, _ time.Duration) error {
	img := &image.Paletted{Pix: p, Stride: s.w, Rect: image.Rect(0, 0, s.w, s.h), Palette: s.pal}
	s.n++
	name := filepath.Join(s.dir, SequenceName(s.prefix, s.n))
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	s.names = append(s.names, name)
	cw := &countWriter{w: f}
	err = s.enc.Encode(cw, img)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	s.bytes.Add(cw.n.Load())
	return err
}
func (s *pngSink) Close(time.Duration) error { return nil }
func (s *pngSink) Size() int64               { return s.bytes.Load() }
func (s *pngSink) Stored() int               { return s.n }

// SequenceName is the file name of frame n (1-based) of a PNG sequence.
func SequenceName(prefix string, n int) string {
	if prefix == "" {
		prefix = "frame"
	}
	return fmt.Sprintf("%s-%04d.png", prefix, n)
}

// openSink makes the encoder for a picture size and the function that removes
// what it wrote. A GIF is written to a ".part" file first (commit renames
// it), so a cancelled recording leaves nothing behind.
func openSink(o Options, w, h int) (sink, func(), error) {
	pal := make(color.Palette, 16)
	for i := range pal {
		pal[i] = o.Palette[i]
	}
	switch o.Format {
	case PNGSeq:
		existed := dirExists(o.Out)
		if err := os.MkdirAll(o.Out, 0o755); err != nil {
			return nil, nil, err
		}
		s := &pngSink{dir: o.Out, prefix: o.Prefix, pal: pal, w: w, h: h, enc: png.Encoder{CompressionLevel: png.BestSpeed}}
		return s, func() {
			for _, n := range s.names {
				_ = os.Remove(n)
			}
			if !existed {
				_ = os.Remove(o.Out) // only when empty
			}
		}, nil
	default:
		if err := os.MkdirAll(filepath.Dir(o.Out), 0o755); err != nil {
			return nil, nil, err
		}
		part := o.Out + ".part"
		f, err := os.Create(part)
		if err != nil {
			return nil, nil, err
		}
		g, err := newGIFWriter(f, w, h, o.Palette)
		if err != nil {
			_ = f.Close()
			_ = os.Remove(part)
			return nil, nil, err
		}
		return &gifSink{g: g, f: f, part: part}, func() { _ = os.Remove(part) }, nil
	}
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// commit moves a finished GIF to its name.
func commit(o Options) error {
	if o.Format != GIF {
		return nil
	}
	if err := os.Rename(o.Out+".part", o.Out); err != nil {
		return err
	}
	return nil
}

// Encode writes finished frames as a GIF (used by tests and tools): frames
// are palette-index pictures of one size, shown at the given times.
func Encode(w io.Writer, width, height int, pal *screen.Palette, frames [][]byte, at []time.Duration, end time.Duration) error {
	if pal == nil {
		pal = &screen.Pepto
	}
	g, err := newGIFWriter(w, width, height, pal)
	if err != nil {
		return err
	}
	for i, f := range frames {
		if err := g.Add(f, at[i]); err != nil {
			return err
		}
	}
	return g.Close(end)
}
