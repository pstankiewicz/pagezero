package sid

import (
	"fmt"
	"strings"
)

// Compute!'s Sidplayer (MUS) files.
//
// A MUS file holds the music of three voices as streams of two-byte
// commands, and needs a player routine that is not in the file. PageZero does
// not use the original routine (it is Compute! Publications' code and the
// copies in circulation come without a licence PageZero could rely on): the
// player here is our own, written in Go from the published description of the
// file format, and runs inside the engine instead of as 6502 code. It writes
// the SID registers with the same kind of timing the original has: once per
// jiffy, the period of the CIA 1 timer A interrupt (60 Hz on PAL and NTSC).
//
// The file format (all words little endian):
//
//	2 bytes   load address (ignored: $0900 in practice)
//	3 words   the sizes of the voice 1, 2 and 3 streams
//	          the three streams, each of 2-byte commands, ending in HLT
//	          the credits: PETSCII text lines ended by a 0 byte
//
// A second file (MUS+STR, "stereo Sidplayer") holds the music of the three
// voices of a second SID chip at $D500.
//
// What the player does: notes with their durations (whole to 64th, dotted,
// double dotted, tied), rests, the tempo, the volume, the envelope, the
// waveform, pulse width and its sweep, sync and ring modulation, the filter
// (mode, resonance, routing, cutoff and its sweep, auto filter), transpose,
// relative transpose, detune, vibrato, portamento, repeats (HED/TAL), phrases
// (DEF/CALL/END), point release, hold time, voice 3 off, the modulation
// commands (LFO, its rate, SRC, DST, SCA, MAX) and the jiffy clock (JIF).
// The utility jiffies, the flag, AUX and the measure number have no sound; they
// are kept for the program that plays the file (MUSStatus).
//
// The description gives the bit layout of every command and a word or two of
// meaning, but no rates, depths or scales. Where the behaviour is ours, it is
// chosen by ear and listed here; these are interpretations, not the original's
// numbers:
//
//   - vibrato: a triangle of the rate given, deviating the note by up to 6 %
//     at depth 127; portamento: a slide of the given number of register units
//     per jiffy; pulse sweep: the given value times 4 per jiffy; filter sweep:
//     the given value per jiffy in 1/16 of a cutoff step;
//   - modulation: the source (LFO, OSC3 or ENV3, as -127..127) is scaled by
//     MAX/255 and by the scale (-7 to 7) and goes to the destination: the note
//     frequency (1/8192 of it per unit, up to 11 %), the pulse width (4 per
//     unit) or the filter cutoff (1/4 per unit; the cutoff is shared, so the
//     voices that modulate it add up). The LFO is a triangle or a pulse wave
//     whose phase moves by its rate (0 to 31) of 256 per jiffy; RUP sets the
//     rate, RDN sets it running backwards;
//   - JIF: the timer value is the option byte as the high byte and the two bits
//     of the command byte as the top of the low byte (steps of 64 cycles);
//   - auto filter: at each note the cutoff is set to twice the note number plus
//     the value, so the filter follows the pitch;
//   - 3-O is the command with the high nibble 2 of the option; BMP is the
//     other ones with the low bits 011 that no named command uses; P&V
//     switches vibrato and portamento off and on for all voices.

// MUS limits.
const (
	musHeader    = 8 // load address and three sizes
	musMaxVoice  = 0xFFFF
	musMaxCredit = 32 // lines kept
	musPhrases   = 24
	musMaxDepth  = 16 // nested repeats and calls
	// musMaxCommands is the most commands one voice runs between two notes.
	musMaxCommands = 4096
)

var musHLT = [2]byte{0x01, 0x4F}

// musVoices are the three streams of one MUS file.
type musVoices [3][]byte

// splitMUS finds the three voice streams in the data of a MUS file that starts
// at the three sizes (the load address already removed). It also returns the
// credits that follow.
func splitMUS(b []byte) (musVoices, []byte, error) {
	var v musVoices
	if len(b) < 6 {
		return v, nil, malformed("mus_sizes", "a MUS file needs the three voice sizes, this one has %d bytes", len(b))
	}
	pos := 6
	for i := 0; i < 3; i++ {
		n := int(b[2*i]) | int(b[2*i+1])<<8
		if n < 2 || n%2 != 0 || pos+n > len(b) {
			return v, nil, malformed("mus_voice_size", "MUS voice %d has a size of %d bytes (file has %d after the header)", i+1, n, len(b)-pos)
		}
		v[i] = b[pos : pos+n]
		if v[i][n-2] != musHLT[0] || v[i][n-1] != musHLT[1] {
			return v, nil, malformed("mus_voice_end", "MUS voice %d does not end with the HLT command", i+1)
		}
		pos += n
	}
	return v, b[pos:], nil
}

// petscii turns a line of PETSCII text into plain text: letters, digits and
// punctuation are kept, everything else dropped.
func petscii(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		switch {
		case c >= 0x41 && c <= 0x5A: // upper case letters (shifted in lower case mode)
			sb.WriteByte(c)
		case c >= 0xC1 && c <= 0xDA:
			sb.WriteByte(c - 0x80)
		case c >= 0x20 && c <= 0x40, c == 0x5B, c == 0x5D:
			sb.WriteByte(c)
		}
	}
	return strings.TrimSpace(sb.String())
}

// musCredits returns the text lines of the credits, at most musMaxCredit.
func musCredits(b []byte) []string {
	var out []string
	var line []byte
	for _, c := range b {
		if c == 0 {
			break
		}
		if c == 0x0D || c == 0x8D {
			if len(out) < musMaxCredit {
				out = append(out, petscii(line))
			}
			line = line[:0]
			continue
		}
		if len(line) < 200 {
			line = append(line, c)
		}
	}
	if len(line) > 0 && len(out) < musMaxCredit {
		out = append(out, petscii(line))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// ParseMUS makes a tune of a MUS file, and of its second part (the .str file
// of a stereo tune) if there is one. Both are whole files with their load
// address. A tune has one song, played at the jiffy rate.
func ParseMUS(mus, str []byte) (*Tune, error) {
	if len(mus) > MaxFileSize || len(str) > MaxFileSize {
		return nil, malformed("mus_limit", "MUS file over the limit of %d bytes", MaxFileSize)
	}
	if len(mus) < 2+6 {
		return nil, malformed("mus_short", "a MUS file has at least %d bytes, this one %d", 2+6, len(mus))
	}
	v1, credits, err := splitMUS(mus[2:])
	if err != nil {
		return nil, err
	}
	t := &Tune{Format: FormatPSID, Version: 2, LoadAddr: 0x0900, Songs: 1, StartSong: 1,
		SpeedBits: 1, Clock: ClockAnyVideo, MUS: true, Data: append([]byte(nil), mus[2:]...)}
	t.mus = []musVoices{v1}
	t.Comment = musCredits(credits)
	if len(str) > 0 {
		if len(str) < 2+6 {
			return nil, malformed("mus_second_short", "the second MUS file is too short")
		}
		v2, credits2, err := splitMUS(str[2:])
		if err != nil {
			return nil, err
		}
		t.mus = append(t.mus, v2)
		t.Data2 = append([]byte(nil), str[2:]...)
		t.ExtraSIDs = []uint16{0xD500}
		t.Comment = append(t.Comment, musCredits(credits2)...)
		if len(t.Comment) > musMaxCredit {
			t.Comment = t.Comment[:musMaxCredit]
		}
	}
	if len(t.Comment) > 0 {
		t.Title = t.Comment[0]
	}
	if len(t.Comment) > 1 {
		t.Author = t.Comment[1]
	}
	if len(t.Comment) > 2 {
		t.Released = t.Comment[2]
	}
	return t, nil
}

// musFromPSID reads the streams of a PSID file whose flags say MUS: the data is
// the MUS file with or without its load address.
func (t *Tune) musFromPSID() error {
	v, _, err := splitMUS(t.Data)
	if err != nil && len(t.Data) > 2 {
		var err2 error
		if v, _, err2 = splitMUS(t.Data[2:]); err2 == nil {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	t.mus = []musVoices{v}
	return nil
}

// --- the player ---

// musSemitone are 2^(k/12) in Q20 for the 12 semitones of an octave.
var musSemitone = [12]uint64{1048576, 1110928, 1176987, 1246974, 1321123, 1399681, 1482910, 1571089, 1664511, 1763488, 1868350, 1979448}

const musC0Q20 = 17145893 // 16.3516 Hz, C0, in Q20

// musFreq is the SID frequency register for a MIDI note number at a CPU clock
// in Hz, from integers only so that it is the same on every platform.
func musFreq(midi int, clock uint64) int {
	if midi < 12 {
		midi = 12
	}
	if midi > 107 {
		midi = 107
	}
	oct, semi := uint(midi/12-1), midi%12
	hz := (musC0Q20 * musSemitone[semi]) >> 20 // Hz of C0..B0 in Q20
	reg := ((hz<<oct)*16 + clock/2) / clock    // x 2^24 / 2^20, rounded
	if reg > 0xFFFF {
		reg = 0xFFFF
	}
	return int(reg)
}

// musJiffy64 is a note length in 64ths of a whole note by the duration code.
var musJiffy64 = [8]int{1, 1, 64, 32, 16, 8, 4, 2}

// musTri is a triangle wave of the phase 0..255 as -127..127.
func musTri(phase int) int {
	p := phase & 0xFF
	switch {
	case p < 64:
		return p * 2
	case p < 192:
		return 254 - p*2
	}
	return p*2 - 510
}

type musLoop struct {
	pos   int // the first command after HED
	count int // repeats left; 0 is endless
}

type musVoice struct {
	data   []byte
	pos    int
	halted bool
	left   int // jiffies left of the note

	loops   []musLoop
	returns []int
	phrase  [musPhrases]int // the position after DEF, or -1

	atk, dcy, sus, rel byte
	wave               byte // 3 bits: triangle, sawtooth, pulse (0: noise)
	pw                 int
	pwSweep            int
	pwVibDepth         int
	pwVibRate          int
	sync, ring         bool
	filt               bool
	vibDepth, vibRate  int
	vibPhase           int
	porta              int
	detune             int
	transpose          int
	relTranspose       int
	hasRel             bool
	hold, point        int

	// the note being played
	gate      bool
	tied      bool // the note was tied to the next
	prevMidi  int
	freq      int // register value now
	target    int // register value of the note (before vibrato)
	age       int // jiffies since the note started
	noteLen   int
	started   bool
	curMidi   int
	pwPhase   int
	releaseAt int // gate off when left drops to this (0: with the note)

	// modulation
	modSrc, modDst int  // source 0 LFO, 1 OSC3, 2 ENV3; destination 0 off, 1 frequency, 2 pulse width, 3 cutoff
	modScale       int  // -7..7
	modMax         int  // 0..255
	lfoPulse       bool // the LFO is a pulse wave, else a triangle
	lfoRate        int  // phase step per jiffy, -31..31
	lfoPhase       int
	freqMod, pwMod int // what vibrato and modulation add now
	autoFilter     bool
	autoOffset     int
	utility        int // the utility jiffy of the voice, counts down
	measure        int
}

// musPlayer plays one MUS file on one SID.
type musPlayer struct {
	clock  uint64
	period uint64 // cycles per jiffy
	v      [3]musVoice
	tempo  int
	vol    byte
	mode   byte // filter mode bits 0-2 (low, band, high)
	res    byte
	cutoff int // 0..255 scaled by 256 for the sweep
	sweep  int
	route  byte // bits 0-2 per voice, bit 3 external
	voice3 bool
	pvOff  bool // vibrato and portamento off (P&V)
	cutMod int  // what the modulations add to the cutoff this jiffy
	flag   byte
	aux    byte
	util   int // the utility jiffy of all voices, counts down
	next   uint64
	read   func(reg byte) byte // reads a SID register (OSC3 and ENV3), may be nil

	regs  [25]byte
	valid [25]bool
	write func(reg, val byte)
}

func newMUSPlayer(v musVoices, clock uint64, period uint64, write func(reg, val byte)) *musPlayer {
	p := &musPlayer{clock: clock, period: period, tempo: 0x80, vol: 15, write: write}
	for i := range p.v {
		x := &p.v[i]
		x.data = v[i]
		x.left = 1 // the first jiffy starts the first note
		x.wave = 4 // pulse
		x.pw = 0x800
		x.sus = 15
		x.modMax = 255
		x.phrase = [musPhrases]int{}
		for j := range x.phrase {
			x.phrase[j] = -1
		}
	}
	return p
}

// set writes a register if its value changed.
func (p *musPlayer) set(reg int, val byte) {
	if p.valid[reg] && p.regs[reg] == val {
		return
	}
	p.valid[reg], p.regs[reg] = true, val
	p.write(byte(reg), val)
}

// Halted reports whether every voice has reached HLT.
func (p *musPlayer) halted() bool {
	return p.v[0].halted && p.v[1].halted && p.v[2].halted
}

// tick runs one jiffy.
func (p *musPlayer) tick() {
	p.cutMod = 0
	if p.util > 0 {
		p.util--
	}
	for i := range p.v {
		if p.v[i].utility > 0 {
			p.v[i].utility--
		}
		p.tickVoice(i)
	}
	p.sweepFilter()
	p.setGlobals()
}

func (p *musPlayer) sweepFilter() {
	if p.sweep != 0 {
		p.cutoff += p.sweep * 16
		if p.cutoff < 0 {
			p.cutoff = 0
		}
		if p.cutoff > 255*256 {
			p.cutoff = 255 * 256
		}
	}
}

func (p *musPlayer) setGlobals() {
	p.set(0x15, 0)
	cut := p.cutoff>>8 + p.cutMod
	if cut < 0 {
		cut = 0
	}
	if cut > 255 {
		cut = 255
	}
	p.set(0x16, byte(cut))
	p.set(0x17, p.res<<4|p.route&0x0F)
	m := p.vol&0x0F | p.mode&7<<4
	if p.voice3 {
		m |= 0x80
	}
	p.set(0x18, m)
}

func (p *musPlayer) control(i int) byte {
	v := &p.v[i]
	c := v.wave << 4
	if v.wave == 0 {
		c = 0x80 // noise
	}
	if v.sync {
		c |= 0x02
	}
	if v.ring {
		c |= 0x04
	}
	if v.gate {
		c |= 0x01
	}
	return c
}

func (p *musPlayer) writeVoice(i int) {
	v := &p.v[i]
	b := 7 * i
	f := v.freq + v.detune + v.freqMod
	if f < 0 {
		f = 0
	}
	if f > 0xFFFF {
		f = 0xFFFF
	}
	pw := v.pw + v.pwMod
	if v.pwVibDepth > 0 {
		pw += musTri(v.pwPhase) * v.pwVibDepth / 8
	}
	if pw < 0 {
		pw = 0
	}
	if pw > 0xFFF {
		pw = 0xFFF
	}
	p.set(b+0, byte(f))
	p.set(b+1, byte(f>>8))
	p.set(b+2, byte(pw))
	p.set(b+3, byte(pw>>8))
	p.set(b+5, v.atk<<4|v.dcy)
	p.set(b+6, v.sus<<4|v.rel)
	p.set(b+4, p.control(i))
}

func (p *musPlayer) tickVoice(i int) {
	v := &p.v[i]
	if v.halted {
		return
	}
	v.left--
	if v.left > 0 {
		p.effects(i)
		return
	}
	// A stream of commands without a note (an endless repeat of settings) must
	// not hold the player: after musMaxCommands the voice is halted.
	for n := 0; ; n++ {
		if v.pos+2 > len(v.data) || n >= musMaxCommands {
			p.halt(i)
			return
		}
		c, o := v.data[v.pos], v.data[v.pos+1]
		v.pos += 2
		if c&3 == 0 {
			p.startNote(i, c, o)
			return
		}
		p.command(i, c, o)
		if v.halted {
			p.halt(i)
			return
		}
	}
}

func (p *musPlayer) halt(i int) {
	v := &p.v[i]
	v.halted, v.gate = true, false
	p.writeVoice(i)
}

// startNote starts the note of a command pair.
func (p *musPlayer) startNote(i int, c, o byte) {
	v := &p.v[i]
	units := musJiffy64[c>>2&7]
	num, den := p.tempo*units, 64
	switch {
	case c&0x80 != 0:
		num, den = num*7, den*4
	case c&0x20 != 0:
		num, den = num*3, den*2
	}
	n := num / den
	if n < 1 {
		n = 1
	}
	wasTied := v.tied
	v.tied = c&0x40 != 0
	v.left, v.noteLen, v.age = n, n, 0
	v.releaseAt = 0

	semi := [8]int{0, 0, 2, 4, 5, 7, 9, 11}[o&7]
	if o&7 == 0 { // a rest
		v.gate = false
		v.started = false
		p.writeVoice(i)
		return
	}
	octave := int(^o>>3) & 7
	midi := (octave+1)*12 + semi
	switch o >> 6 {
	case 1:
		midi++
	case 3:
		midi--
	}
	if v.hasRel {
		midi = v.prevMidi + v.relTranspose
		v.hasRel = false
	} else {
		midi += v.transpose
	}
	v.prevMidi = midi
	v.curMidi = midi
	target := musFreq(midi, p.clock)
	if v.porta > 0 && !p.pvOff && v.started && v.freq != 0 {
		v.target = target // the frequency glides there
	} else {
		v.freq, v.target = target, target
	}
	// Gate: a new note retriggers the envelope, unless the previous one was
	// tied to it.
	if !(wasTied && v.gate) {
		if v.gate {
			v.gate = false
			p.writeVoice(i) // gate off first, then on
		}
		v.gate = true
	}
	v.started = true
	if v.autoFilter {
		c := midi*2 + v.autoOffset
		if c < 0 {
			c = 0
		}
		if c > 255 {
			c = 255
		}
		p.cutoff = c << 8
	}
	p.modulate(i, false)
	if v.hold > 0 && v.hold < n {
		v.releaseAt = n - v.hold // the gate stays on for hold jiffies
	} else if v.point > 0 && v.point < n {
		v.releaseAt = v.point
	} else if !v.tied {
		v.releaseAt = 1 // release in the last jiffy
	}
	p.writeVoice(i)
}

// effects runs the per-jiffy work of a note that goes on.
func (p *musPlayer) effects(i int) {
	v := &p.v[i]
	v.age++
	if v.gate && v.releaseAt > 0 && v.left <= v.releaseAt {
		v.gate = false
	}
	if v.porta > 0 && !p.pvOff && v.freq != v.target {
		if v.freq < v.target {
			v.freq += v.porta
			if v.freq > v.target {
				v.freq = v.target
			}
		} else {
			v.freq -= v.porta
			if v.freq < v.target {
				v.freq = v.target
			}
		}
	}
	if v.pwSweep != 0 {
		v.pw += v.pwSweep * 4
		if v.pw < 0 {
			v.pw = 0
		}
		if v.pw > 0xFFF {
			v.pw = 0xFFF
		}
	}
	v.pwPhase += v.pwVibRate + 1
	v.lfoPhase += v.lfoRate
	p.modulate(i, true)
	p.writeVoice(i)
}

// modulate works out what vibrato and the modulation commands add to the
// frequency, the pulse width and the cutoff of voice i now.
func (p *musPlayer) modulate(i int, advance bool) {
	v := &p.v[i]
	v.freqMod, v.pwMod = 0, 0
	if v.vibDepth > 0 && !p.pvOff {
		if advance {
			v.vibPhase += v.vibRate + 1
		}
		v.freqMod = v.target * v.vibDepth * musTri(v.vibPhase) / (127 * 127 * 16)
	}
	if v.modDst == 0 || v.modScale == 0 {
		return
	}
	var s int
	switch v.modSrc {
	case 0:
		if v.lfoPulse {
			s = 127
			if v.lfoPhase&0xFF >= 128 {
				s = -127
			}
		} else {
			s = musTri(v.lfoPhase)
		}
	case 1, 2:
		s = 0
		if p.read != nil {
			s = int(p.read(byte(0x1A+v.modSrc))) - 128
		}
	}
	m := s * v.modMax / 255 * v.modScale
	switch v.modDst {
	case 1:
		v.freqMod += v.target * m / 8192
	case 2:
		v.pwMod = m * 4
	case 3:
		p.cutMod += m / 4
	}
}

func (p *musPlayer) command(i int, c, o byte) {
	switch c & 3 {
	case 3: // POR
		p.v[i].porta = int(c>>2)<<8 | int(o)
	case 2:
		p.commandGroupA(i, c, o)
	case 1:
		p.commandGroupB(i, c, o)
	}
}

// commandGroupA handles the commands whose command byte ends in 10.
func (p *musPlayer) commandGroupA(i int, c, o byte) {
	v := &p.v[i]
	switch c & 0x0F {
	case 0x2: // P-W
		v.pw = int(c>>4)<<8 | int(o)
	case 0xA: // DTN: 12 bit signed
		d := int(c>>4)<<8 | int(o)
		if d&0x800 != 0 {
			d -= 0x1000
		}
		v.detune = d
	case 0x6:
		switch c >> 4 {
		case 0x0: // TEM
			if o != 0 {
				p.tempo = int(o)
			} else {
				p.tempo = 256
			}
		case 0x2: // PNT
			v.point = int(o)
		case 0x3: // HED
			if len(v.loops) < musMaxDepth {
				v.loops = append(v.loops, musLoop{pos: v.pos, count: int(o)})
			}
		case 0x1: // UTL
			p.util = int(o)
		case 0x4: // FLG
			p.flag = o
		case 0x5: // P-S
			v.pwSweep = int(int8(o))
		case 0x6: // F-S
			p.sweep = int(int8(o))
		case 0x7: // VDP
			v.vibDepth = int(o & 0x7F)
		case 0x8: // VRT
			v.vibRate = int(o & 0x7F)
		case 0xA: // TPS
			v.transpose = int(int8(o))
		case 0x9: // AUT
			v.autoFilter, v.autoOffset = true, int(int8(o))
		case 0xB: // AUX
			p.aux = o
		case 0xC: // PVD
			v.pwVibDepth = int(o & 0x7F)
		case 0xD: // PVR
			v.pwVibRate = int(o & 0x7F)
		case 0xE: // MAX
			v.modMax = int(o)
		case 0xF: // UTV
			v.utility = int(o)
		}
	case 0xE:
		switch c >> 4 & 3 {
		case 0: // F-C (hi nibble 0), HLD (4)
			if c>>4 == 0 {
				p.cutoff = int(o) << 8
			} else if c>>4 == 4 {
				v.hold = int(o)
			}
		case 2: // RTP (high nibble 2), SCA (6)
			if c>>4 == 2 {
				v.relTranspose = int(int8(o))
				v.hasRel = true
			} else if c>>4 == 6 {
				s := int(int8(o))
				if s < -7 {
					s = -7
				}
				if s > 7 {
					s = 7
				}
				v.modScale = s
			}
		case 1: // MS#: the measure number, 10 bits
			v.measure = int(c>>6)<<8 | int(o)
		case 3: // JIF: the timer of the jiffy clock
			t := uint64(o)<<8 | uint64(c>>6)<<6
			if t < 1000 {
				t = 1000
			}
			p.period = t + 1
		}
	}
}

// commandGroupB handles the commands whose command byte ends in 01: the
// option byte says which.
func (p *musPlayer) commandGroupB(i int, c, o byte) {
	v := &p.v[i]
	switch o & 0x0F {
	case 0x0E: // VOL
		p.vol = o >> 4
		return
	case 0x02: // CALL
		n := int(o >> 4)
		if n < musPhrases && v.phrase[n] >= 0 && len(v.returns) < musMaxDepth {
			v.returns = append(v.returns, v.pos)
			v.pos = v.phrase[n]
		}
		return
	case 0x06: // DEF
		n := int(o >> 4)
		if n < musPhrases {
			v.phrase[n] = v.pos
		}
		p.skipToEnd(i)
		return
	case 0x0A: // RES
		p.res = o >> 4
		return
	case 0x00: // DCY
		v.dcy = o >> 4
		return
	case 0x08: // REL
		v.rel = o >> 4
		return
	case 0x04, 0x0C:
		if o&0x80 == 0 { // ATK
			v.atk = o >> 3 & 0x0F
		} else { // SUS
			v.sus = o >> 3 & 0x0F
		}
		return
	}
	switch o & 7 {
	case 3:
		on := o&8 != 0
		switch o >> 4 {
		case 0x1: // FLT
			if on {
				p.route |= 1 << uint(i)
			} else {
				p.route &^= 1 << uint(i)
			}
		case 0x3: // SNC
			v.sync = on
		case 0x4: // F-X
			if on {
				p.route |= 8
			} else {
				p.route &^= 8
			}
		case 0x5: // RNG
			v.ring = on
		case 0x2: // 3-O: voice 3 off
			p.voice3 = on
		case 0x6: // LFO: pulse wave (c=1) or triangle
			v.lfoPulse = on
		case 0x7: // P&V: vibrato and portamento off (c=1) or on
			p.pvOff = on
		default: // BMP: volume up (c=0) or down
			if on && p.vol > 0 {
				p.vol--
			} else if !on && p.vol < 15 {
				p.vol++
			}
		}
	case 1: // RUP: the LFO rate
		v.lfoRate = int(o >> 3)
	case 5: // RDN: the LFO rate, running backwards
		v.lfoRate = -int(o >> 3)
	case 7:
		switch {
		case o&0x1F == 0x07: // WAV
			v.wave = o >> 5
		case o&0x1F == 0x17: // F-M
			p.mode = o >> 5 & 7
		case o&0x1F == 0x1F: // SRC
			if s := int(o >> 5); s <= 2 {
				v.modSrc = s
			}
		case o&0x80 != 0 && o&0x10 == 0: // DST
			v.modDst = int(o >> 5 & 3)
		default:
			switch o {
			case 0x0F: // TAL
				p.tail(i)
			case 0x2F: // END
				if n := len(v.returns); n > 0 {
					v.pos = v.returns[n-1]
					v.returns = v.returns[:n-1]
				}
			case 0x4F: // HLT
				v.halted = true
			}
		}
	}
}

// skipToEnd moves the stream past the END of the phrase being defined.
func (p *musPlayer) skipToEnd(i int) {
	v := &p.v[i]
	for v.pos+2 <= len(v.data) {
		c, o := v.data[v.pos], v.data[v.pos+1]
		v.pos += 2
		if c&3 == 1 && o == 0x2F {
			return
		}
	}
}

// tail goes back to the HED, or past it when the count is used up.
func (p *musPlayer) tail(i int) {
	v := &p.v[i]
	n := len(v.loops)
	if n == 0 {
		return
	}
	l := &v.loops[n-1]
	if l.count == 0 { // endless
		v.pos = l.pos
		return
	}
	l.count--
	if l.count > 0 {
		v.pos = l.pos
		return
	}
	v.loops = v.loops[:n-1]
}

// String is for tests and logs.
func (p *musPlayer) String() string {
	return fmt.Sprintf("mus tempo %d vol %d", p.tempo, p.vol)
}
