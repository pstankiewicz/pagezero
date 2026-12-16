package animcap

import (
	"bufio"
	"compress/lzw"
	"errors"
	"io"
	"sync/atomic"
	"time"

	"pagezero/internal/c64/screen"
)

// A streaming GIF writer. image/gif can only encode a finished list of
// frames, which would hold the whole recording in memory. This writer takes
// one frame at a time and keeps three buffers: the frame that waits for its
// delay, the picture the viewer shows now, and the next frame.
//
// A frame is stored as the box that changed since the last one, with the
// unchanged pixels of the box transparent (colour index 16). A frame equal to
// the last one is not stored; the last one stays longer on the screen. Every
// frame leaves the previous picture in place ("do not dispose"), so the
// decoder paints the changes over it.

const (
	gifColours     = 16
	gifTransparent = 16 // index of the transparent entry in the 32-colour table
	gifMinCode     = 5  // LZW minimum code size for a 32-colour table
	gifMinDelay    = 2  // centiseconds: browsers show less than 2 as 10
	gifMaxDelay    = 0xFFFF
)

type gifWriter struct {
	w          *bufio.Writer
	cw         *countWriter
	width      int
	height     int
	pending    []byte // the frame that waits for the next one, to know its delay
	pendingAt  time.Duration
	hasPending bool
	canvas     []byte // what the viewer shows after the last stored frame
	hasCanvas  bool
	box        []byte // scratch: the changed box of a frame
	stored     int    // frames stored
	err        error
}

// newGIFWriter writes the header: the size, the 32-entry palette (the 16 C64
// colours, a transparent entry and black padding) and the loop forever mark.
func newGIFWriter(out io.Writer, width, height int, pal *screen.Palette) (*gifWriter, error) {
	if width <= 0 || height <= 0 || width > 0xFFFF || height > 0xFFFF {
		return nil, errors.New("animcap: bad picture size")
	}
	cw := &countWriter{w: out}
	g := &gifWriter{w: bufio.NewWriterSize(cw, 64<<10), cw: cw, width: width, height: height}
	g.write([]byte("GIF89a"))
	g.u16(width)
	g.u16(height)
	g.write([]byte{0x80 | 7<<4 | 4, 0, 0}) // global table of 2^(4+1) entries, background 0
	var table [32 * 3]byte
	for i := 0; i < gifColours; i++ {
		c := pal[i]
		table[i*3], table[i*3+1], table[i*3+2] = c.R, c.G, c.B
	}
	g.write(table[:])
	g.write([]byte{0x21, 0xFF, 0x0B})
	g.write([]byte("NETSCAPE2.0"))
	g.write([]byte{3, 1, 0, 0, 0}) // loop count 0: forever
	return g, g.err
}

func (g *gifWriter) write(b []byte) {
	if g.err == nil {
		_, g.err = g.w.Write(b)
	}
}

func (g *gifWriter) u16(v int) { g.write([]byte{byte(v), byte(v >> 8)}) }

// Add takes a frame (width*height palette indices 0 to 15) shown at the time
// at, measured from the start of the recording. The frame is copied.
func (g *gifWriter) Add(pix []byte, at time.Duration) error {
	if g.err != nil {
		return g.err
	}
	if len(pix) != g.width*g.height {
		return errors.New("animcap: frame has the wrong size")
	}
	if g.hasPending {
		if string(pix) == string(g.pending) {
			return nil // nothing changed: the last frame stays longer
		}
		g.flush(at)
	}
	g.pending = append(g.pending[:0], pix...)
	g.pendingAt, g.hasPending = at, true
	return g.err
}

// Close stores the frame that waits, which lasts until end, and ends the
// file. It does not close the underlying writer.
func (g *gifWriter) Close(end time.Duration) error {
	if g.hasPending {
		g.flush(end)
	}
	g.write([]byte{0x3B})
	if g.err == nil {
		g.err = g.w.Flush()
	}
	return g.err
}

// Size is the bytes written so far (what is buffered is not counted).
func (g *gifWriter) Size() int64 { return g.cw.n.Load() }

func (g *gifWriter) flush(until time.Duration) {
	cs := int(until/(10*time.Millisecond)) - int(g.pendingAt/(10*time.Millisecond))
	cs = min(max(cs, gifMinDelay), gifMaxDelay)
	g.hasPending = false
	x0, y0, x1, y1 := 0, 0, g.width, g.height
	transparent := false
	if g.hasCanvas {
		x0, y0, x1, y1 = g.diffBox()
		transparent = true
		if x1 <= x0 {
			return // cannot happen: Add drops equal frames
		}
	}
	w, h := x1-x0, y1-y0
	if cap(g.box) < w*h {
		g.box = make([]byte, w*h)
	}
	box := g.box[:w*h]
	for y := 0; y < h; y++ {
		src := g.pending[(y0+y)*g.width+x0 : (y0+y)*g.width+x1]
		row := box[y*w : (y+1)*w]
		if !transparent {
			copy(row, src)
			continue
		}
		old := g.canvas[(y0+y)*g.width+x0 : (y0+y)*g.width+x1]
		for i, v := range src {
			if v == old[i] {
				v = gifTransparent
			}
			row[i] = v
		}
	}
	flags := byte(1 << 2) // disposal: leave in place
	if transparent {
		flags |= 1
	}
	g.write([]byte{0x21, 0xF9, 4, flags, byte(cs), byte(cs >> 8), gifTransparent, 0})
	g.write([]byte{0x2C})
	g.u16(x0)
	g.u16(y0)
	g.u16(w)
	g.u16(h)
	g.write([]byte{0, gifMinCode})
	if g.err == nil {
		bw := &blockWriter{w: g.w}
		zw := lzw.NewWriter(bw, lzw.LSB, gifMinCode)
		if _, err := zw.Write(box); err != nil {
			g.err = err
		} else if err := zw.Close(); err != nil {
			g.err = err
		}
		if g.err == nil {
			g.err = bw.close()
		}
	}
	g.canvas = append(g.canvas[:0], g.pending...)
	g.hasCanvas = true
	g.stored++
}

// diffBox is the smallest box holding every pixel of the pending frame that
// differs from the canvas (x1 <= x0 when none does).
func (g *gifWriter) diffBox() (x0, y0, x1, y1 int) {
	x0, y0, x1, y1 = g.width, g.height, 0, 0
	for y := 0; y < g.height; y++ {
		a := g.pending[y*g.width : (y+1)*g.width]
		b := g.canvas[y*g.width : (y+1)*g.width]
		if string(a) == string(b) {
			continue
		}
		y0 = min(y0, y)
		y1 = y + 1
		for x := 0; x < g.width; x++ {
			if a[x] != b[x] {
				x0 = min(x0, x)
				break
			}
		}
		for x := g.width - 1; x >= 0; x-- {
			if a[x] != b[x] {
				x1 = max(x1, x+1)
				break
			}
		}
	}
	return
}

// blockWriter cuts what it gets into GIF data sub-blocks of at most 255 bytes.
type blockWriter struct {
	w   io.Writer
	buf [255]byte
	n   int
	err error
}

func (b *blockWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 && b.err == nil {
		c := copy(b.buf[b.n:], p)
		b.n += c
		p = p[c:]
		if b.n == len(b.buf) {
			b.emit()
		}
	}
	return total, b.err
}

func (b *blockWriter) emit() {
	if b.n == 0 || b.err != nil {
		return
	}
	if _, err := b.w.Write([]byte{byte(b.n)}); err != nil {
		b.err = err
		return
	}
	_, b.err = b.w.Write(b.buf[:b.n])
	b.n = 0
}

// close writes the last block and the zero block that ends the data.
func (b *blockWriter) close() error {
	b.emit()
	if b.err == nil {
		_, b.err = b.w.Write([]byte{0})
	}
	return b.err
}

// countWriter counts the bytes that pass.
type countWriter struct {
	w io.Writer
	n atomic.Int64 // read by another goroutine while the encoder writes
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n.Add(int64(n))
	return n, err
}
