package disk

import (
	"errors"
	"math"
)

// Writing .tap files in the standard CBM KERNAL tape format.
//
// Sources:
//   - TAP container: the VICE manual, chapter "The emulator file formats",
//     "The raw tape image format" (TAP specification by Per Hakan Sundell and
//     Markus Brenner): signature "C64-TAPE-RAW", version at $0C, platform at
//     $0D (0 = C64), video standard at $0E (0 = PAL, 1 = NTSC), data size at
//     $10 (4 bytes, little endian), then one byte per pulse: the length in
//     cycles divided by 8. Version 1 is written, so no value needs the $00
//     overflow form. Clock: 985248 Hz (PAL), 1022730 Hz (NTSC).
//   - Tape encoding: C64-Wiki, "Datassette Encoding" (written from the
//     "PET Revealed" and "Simon's Mostly Reliable Guide to the Commodore
//     Tape Format"): three pulse lengths short, medium and long, each one full
//     period. A bit is a pair: 0 is short+medium, 1 is medium+short. A byte
//     starts with the marker long+medium, then eight data bits least
//     significant first and an odd parity bit (the parity bit makes the
//     number of ones among the nine bits odd). The end-of-data marker is
//     long+short. A block is a leader of short pulses (10 s before the first
//     block of the tape, 2 s before every other block), then a countdown ($89
//     down to $81 for the first copy of the payload, $09 down to $01 for the
//     repeat), the payload, an XOR checksum of the payload, and the
//     end-of-data marker. Every block is recorded twice. Between the two
//     copies there is a short leader (the KERNAL writes 79 short pulses; the
//     wiki says a long pulse and 60 short ones; the reader here needs at
//     least 64, so 79 is used).
//   - Header block: 192 bytes: type ($01 relocatable BASIC program, $03
//     non-relocatable program, $05 end of tape), start address, end address
//     (the address after the last byte), the name (16 bytes, padded with
//     $20), the rest filled with $20. The data block of a program is the bytes
//     of the program from the start address, without the load address.
//
// The pulse lengths used are the ones every tape converter uses for a PAL
// C64: short $30, medium $42 and long $56 (384, 528 and 688 cycles). For
// NTSC they are scaled by the ratio of the clocks.
const (
	tapClockPAL  = 985248
	tapClockNTSC = 1022730

	tapShortPAL  = 0x30
	tapMediumPAL = 0x42
	tapLongPAL   = 0x56

	tapLeaderFirstSec = 10 // seconds of short pulses before the first block
	tapLeaderOtherSec = 2  // before every other block
	tapLeaderRepeat   = 79 // short pulses before the second copy of a block

	tapHeaderLen = 192 // payload of a header block

	// MaxTapeFiles bounds the files of a written .tap (a tape of 64 KB
	// programs would be far longer than the container limit anyway).
	MaxTapeFiles = 255
)

// Errors of the .tap writer.
var (
	ErrTapFiles = errors.New("too many files for a tape")
	ErrTapLarge = errors.New("the .tap would be too big")
)

// TapOptions are the options of a written tape.
type TapOptions struct {
	NTSC bool // NTSC timing; PAL when false
	// EndOfTape appends an end-of-tape header block (type $05), which stops a
	// search for a file that is not on the tape with ?DEVICE NOT PRESENT.
	EndOfTape bool
}

// TapWriter collects PRG files and writes them as a .tap.
type TapWriter struct {
	opts  TapOptions
	short byte
	med   byte
	long  byte
	clock int
	out   []byte
	blks  int
	err   error
}

// NewTapWriter starts a tape.
func NewTapWriter(o TapOptions) *TapWriter {
	w := &TapWriter{opts: o, clock: tapClockPAL}
	w.short, w.med, w.long = tapShortPAL, tapMediumPAL, tapLongPAL
	if o.NTSC {
		w.clock = tapClockNTSC
		scale := func(v int) byte { return byte(math.Round(float64(v) * tapClockNTSC / tapClockPAL)) }
		w.short, w.med, w.long = scale(tapShortPAL), scale(tapMediumPAL), scale(tapLongPAL)
	}
	return w
}

func (w *TapWriter) pulse(p byte, n int) {
	for i := 0; i < n; i++ {
		w.out = append(w.out, p)
	}
}

func (w *TapWriter) leader(seconds int) {
	w.pulse(w.short, seconds*w.clock/(int(w.short)*8))
}

func (w *TapWriter) byteOut(b byte) {
	w.out = append(w.out, w.long, w.med)
	parity := byte(1)
	for i := 0; i < 8; i++ {
		bit := b >> i & 1
		parity ^= bit
		w.bit(bit)
	}
	w.bit(parity)
}

func (w *TapWriter) bit(v byte) {
	if v == 0 {
		w.out = append(w.out, w.short, w.med)
	} else {
		w.out = append(w.out, w.med, w.short)
	}
}

// block writes the two copies of a payload.
func (w *TapWriter) block(payload []byte) {
	var sum byte
	for _, b := range payload {
		sum ^= b
	}
	for rep := 0; rep < 2; rep++ {
		switch {
		case rep == 1:
			w.pulse(w.short, tapLeaderRepeat)
		case w.blks == 0:
			w.leader(tapLeaderFirstSec)
		default:
			w.leader(tapLeaderOtherSec)
		}
		first := byte(0x89)
		if rep == 1 {
			first = 0x09
		}
		for k := byte(0); k < 9; k++ {
			w.byteOut(first - k)
		}
		for _, b := range payload {
			w.byteOut(b)
		}
		w.byteOut(sum)
		w.out = append(w.out, w.long, w.short)
	}
	w.blks++
}

func (w *TapWriter) header(typ byte, start, end int, name []byte) {
	h := make([]byte, tapHeaderLen)
	for i := range h {
		h[i] = 0x20
	}
	h[0] = typ
	h[1], h[2] = byte(start), byte(start>>8)
	h[3], h[4] = byte(end), byte(end>>8)
	copy(h[5:21], name)
	w.block(h)
}

// AddFile records a PRG (load address and data) under a PETSCII name of 1 to
// 16 bytes. A program that starts at $0801 gets the relocatable type $01, any
// other the type $03. The first error is kept and returned by Bytes too.
func (w *TapWriter) AddFile(name, prg []byte) error {
	err := w.addFile(name, prg)
	if err != nil && w.err == nil {
		w.err = err
	}
	return err
}

func (w *TapWriter) addFile(name, prg []byte) error {
	switch {
	case len(name) == 0:
		return ErrEmptyName
	case len(name) > MaxNameLen:
		return ErrNameLength
	case len(prg) < 2:
		return ErrNotAPRG
	case len(prg) == 2:
		return ErrNoData
	}
	start := int(prg[0]) | int(prg[1])<<8
	body := prg[2:]
	if start+len(body) > 0x10000 {
		return ErrTooLarge
	}
	if w.files() >= MaxTapeFiles {
		return ErrTapFiles
	}
	typ := byte(3)
	if start == 0x0801 {
		typ = 1
	}
	before, blks := len(w.out), w.blks
	w.header(typ, start, (start+len(body))&0xFFFF, name)
	w.block(body)
	if len(w.out)+tapHeader > MaxContainer {
		w.out, w.blks = w.out[:before], blks
		return ErrTapLarge
	}
	return nil
}

func (w *TapWriter) files() int { return w.blks / 2 }

// Bytes returns the .tap file.
func (w *TapWriter) Bytes() ([]byte, error) {
	if w.err != nil {
		return nil, w.err
	}
	c := *w // an end-of-tape block goes on a copy: Bytes can be called again
	c.out = append([]byte(nil), w.out...)
	if w.opts.EndOfTape {
		c.header(5, 0, 0, nil)
	}
	n := len(c.out)
	if n+tapHeader > MaxContainer {
		return nil, ErrTapLarge
	}
	hdr := make([]byte, tapHeader, tapHeader+n)
	copy(hdr, tapSig)
	hdr[12] = 1 // version
	hdr[13] = 0 // platform: C64
	if w.opts.NTSC {
		hdr[14] = 1
	}
	hdr[16], hdr[17], hdr[18], hdr[19] = byte(n), byte(n>>8), byte(n>>16), byte(n>>24)
	return append(hdr, c.out...), nil
}
