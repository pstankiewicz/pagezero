package sid

import (
	"errors"
	"fmt"

	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// VideoStandard selects PAL or NTSC timing.
type VideoStandard uint8

// Video standards. VideoAuto follows the tune's clock flag and falls back to
// PAL.
const (
	VideoAuto VideoStandard = iota
	VideoPAL
	VideoNTSC
)

// ModelChoice overrides the SID model.
type ModelChoice uint8

// Model choices. ModelAuto follows the tune's model flags and falls back to
// the 6581.
const (
	ModelAuto ModelChoice = iota
	Force6581
	Force8580
)

// Config is what the engine needs to run a tune.
type Config struct {
	// SampleRate is the audio rate in Hz; 0 means 48000.
	SampleRate int
	// Resample is the resampling method (the zero value is the sinc method).
	Resample Resample
	Video    VideoStandard
	Model    ModelChoice
	// NewChip makes the chips; nil means NewChip (reSIDfp).
	NewChip ChipFactory
	// Channels is 1 (mono, the default) or 2 (stereo: RunFrame returns
	// interleaved left and right samples, see stereo.go).
	Channels int
	// Pan places the chips of a stereo engine; the zero value is the default.
	Pan [MaxSIDs]Pan
	// FoldDown makes a stereo engine mix every chip into both channels.
	FoldDown bool
	// ROMs are the BASIC and KERNAL images (see LoadROMs). A BASIC tune needs
	// them. An RSID tune uses them when they are valid: it starts on a machine
	// that has booted them, as the format promises, and without them it runs on
	// a small stand-in KERNAL. A PSID tune ignores them.
	ROMs *ROMs
}

// DefaultSampleRate is the rate used when Config.SampleRate is 0.
const DefaultSampleRate = 48000

// MaxFrames is the most frames an Engine runs after Start; it is about a day
// and keeps the cycle counter far from any overflow.
const MaxFrames = 5_000_000

// Errors of the engine.
var (
	// ErrNoSong: the song number is outside the tune.
	ErrNoSong = errors.New("sid: no such song")
	// ErrNotStarted: RunFrame before Start.
	ErrNotStarted = errors.New("sid: the engine is not started")
	// ErrNoRoom: no free page for the driver.
	ErrNoRoom = errors.New("sid: no room in memory for the player driver")
	// ErrFrameLimit: the tune ran for MaxFrames frames.
	ErrFrameLimit = errors.New("sid: frame limit reached")
	// ErrPosition: a position in the song is negative or too far.
	ErrPosition = errors.New("sid: position is out of range")
	// ErrBadLoop: the fragment to loop is empty, reversed or too far.
	ErrBadLoop = errors.New("sid: bad loop fragment")
)

// JamError is returned by RunFrame when the tune's code hit a JAM opcode.
type JamError struct {
	PC    uint16
	Frame int
}

func (e *JamError) Error() string {
	return fmt.Sprintf("sid: the CPU jammed at $%04X in frame %d", e.PC, e.Frame)
}

// SIDRegisters is what the UI shows for one chip.
type SIDRegisters struct {
	// Regs holds the last value written to each of the 32 registers
	// ($D400 to $D41F for the first chip).
	Regs [32]byte
	// Osc3 and Env3 are the readable outputs of voice 3 at the end of the
	// frame.
	Osc3, Env3 byte
}

// Snapshot is the register state at the end of a frame.
type Snapshot struct {
	Frame int
	// Cycle is the CPU cycle count at the end of the frame.
	Cycle uint64
	SIDs  []SIDRegisters
}

// Engine runs a tune: the CPU, the C64 model and the SID chips. It is
// deterministic and does no I/O; the caller decides how fast frames are run.
// An Engine is not safe for concurrent use.
type Engine struct {
	// trace, when set (tests only), is called before every instruction.
	trace func(*m6502.CPU)

	tune *Tune
	cfg  Config

	m       *c64
	timing  machine.Timing
	clockHz float64
	rate    int
	models  []Model

	song    int
	started bool
	frame   int
	base    uint64   // cycle where the current frame starts
	idle    uint16   // address of the driver's idle loop
	wait    waitLoop // the KERNAL's wait for a key, found after a BASIC boot
	// waitSkips counts the passes of the wait loop that were skipped.
	waitSkips uint64

	mute     [MaxSIDs][3]bool
	channels int
	pan      [MaxSIDs]Pan
	foldDown bool
	scope    bool // the voice tap is on for some SID (see scope.go)
	// MUS tunes are played by Go players, one per SID, once per jiffy.
	mus      []*musPlayer
	musCycle uint64 // cycle of the register write being made
	mix      []int16
	err      error
}

// NewEngine makes an engine for a tune. It creates the chips, so it is the
// first place a missing reSIDfp (a build without cgo) shows up.
func NewEngine(t *Tune, cfg Config) (*Engine, error) {
	if t == nil {
		return nil, errors.New("sid: no tune")
	}
	if cfg.SampleRate == 0 {
		cfg.SampleRate = DefaultSampleRate
	}
	if cfg.SampleRate < 8000 || cfg.SampleRate > 192000 {
		return nil, fmt.Errorf("sid: sample rate %d Hz is outside 8000..192000", cfg.SampleRate)
	}
	if cfg.Channels == 0 {
		cfg.Channels = 1
	}
	if cfg.Channels < 1 || cfg.Channels > maxChannels {
		return nil, fmt.Errorf("sid: %d channels (1 or 2)", cfg.Channels)
	}
	for _, p := range cfg.Pan {
		if p > PanRight {
			return nil, fmt.Errorf("sid: unknown pan %d", p)
		}
	}
	if cfg.NewChip == nil {
		cfg.NewChip = NewChip
	}
	if t.BASIC && !cfg.ROMs.valid() {
		return nil, ErrNoBASICROM
	}
	e := &Engine{tune: t, cfg: cfg, rate: cfg.SampleRate, channels: cfg.Channels, pan: cfg.Pan, foldDown: cfg.FoldDown}

	pal := IsPAL(t, cfg.Video)
	if pal {
		e.timing, e.clockHz = machine.C64.PAL, ClockPAL
	} else {
		e.timing, e.clockHz = machine.C64.NTSC, ClockNTSC
	}
	// The TOD pins follow the mains of the machine's country.
	mains := uint64(50)
	if !pal {
		mains = 60
	}
	e.m = newC64(e.timing.CyclesPerFrame(), e.timing.CyclesPerLine, uint64(e.clockHz), mains)
	if cfg.ROMs != nil {
		e.m.setChargen(cfg.ROMs.Chargen)
	}
	if t.BASIC || t.Format == FormatRSID && !t.MUS && cfg.ROMs.valid() {
		copy(e.m.basic[:], cfg.ROMs.Basic)
		copy(e.m.kernal[:], cfg.ROMs.Kernal)
		e.m.hasROM = true
		e.m.reset() // the stub KERNAL made by newC64 is gone with the images
	} else if t.Format == FormatPSID && !t.MUS && cfg.ROMs.valid() {
		// A PSID tune sees the real ROMs too, as in libsidplayfp and vsid
		// when they have them (First_Day_Tune reads the KERNAL at $E893),
		// but the machine does not boot.
		copy(e.m.basic[:], cfg.ROMs.Basic)
		copy(e.m.kernal[:], cfg.ROMs.Kernal)
		e.m.psidROM = true
		e.m.reset()
	}

	bases := append([]uint16{0xD400}, t.ExtraSIDs...)
	for i, base := range bases {
		model := e.modelFor(i)
		e.models = append(e.models, model)
		chip, err := cfg.NewChip(model)
		if err != nil {
			e.Close()
			return nil, err
		}
		if err := chip.SetSampling(e.clockHz, cfg.Resample, float64(cfg.SampleRate)); err != nil {
			chip.Close()
			e.Close()
			return nil, err
		}
		e.m.sids = append(e.m.sids, &sidDev{base: base, chip: chip})
	}
	return e, nil
}

func (e *Engine) modelFor(i int) Model { return modelFor(e.tune, e.cfg.Model, i) }

// ModelsFor returns the model of each chip of a tune for a model choice: the
// choice when it forces one, else what the tune's flags ask for (a chip with no
// flag of its own follows the first one, and the 6581 is the fallback).
func ModelsFor(t *Tune, choice ModelChoice) []Model {
	out := make([]Model, t.SIDCount())
	for i := range out {
		out[i] = modelFor(t, choice, i)
	}
	return out
}

// IsPAL says whether an engine for the tune and the video choice runs on PAL
// timing: VideoAuto follows the tune's clock flag and falls back to PAL.
func IsPAL(t *Tune, v VideoStandard) bool {
	return v == VideoPAL || (v == VideoAuto && t.Clock != ClockOnlyNTSC)
}

func modelFor(t *Tune, choice ModelChoice, i int) Model {
	switch choice {
	case Force6581:
		return MOS6581
	case Force8580:
		return CSG8580
	}
	pick := func(f ModelFlag) (Model, bool) {
		switch f {
		case Model6581Only:
			return MOS6581, true
		case Model8580Only:
			return CSG8580, true
		}
		return MOS6581, false
	}
	if i < len(t.Models) {
		if m, ok := pick(t.Models[i]); ok {
			return m
		}
	}
	// A chip with no flag of its own follows the first one.
	if i > 0 {
		if m, ok := pick(t.Models[0]); ok {
			return m
		}
	}
	return MOS6581
}

// Close frees the chips. The engine is unusable afterwards.
func (e *Engine) Close() {
	for _, d := range e.m.sids {
		d.chip.Close()
	}
	e.m.sids = nil
	e.started = false
}

// SIDCount is the number of SID chips of the tune.
func (e *Engine) SIDCount() int { return len(e.m.sids) }

// Tune returns the tune the engine plays.
func (e *Engine) Tune() *Tune { return e.tune }

// Timing returns the video timing in use (PAL or NTSC).
func (e *Engine) Timing() machine.Timing { return e.timing }

// ClockHz is the CPU clock in Hz.
func (e *Engine) ClockHz() float64 { return e.clockHz }

// SampleRate is the audio rate in Hz.
func (e *Engine) SampleRate() int { return e.rate }

// Models returns the model of each chip.
func (e *Engine) Models() []Model { return append([]Model(nil), e.models...) }

// FrameRate is the video frames per second of the standard in use.
func (e *Engine) FrameRate() float64 { return e.clockHz / float64(e.timing.CyclesPerFrame()) }

// Song is the song that was started (1-based), 0 before Start.
func (e *Engine) Song() int { return e.song }

// Frame is the number of frames run since Start.
func (e *Engine) Frame() int { return e.frame }

// Cycle is the CPU cycle count.
func (e *Engine) Cycle() uint64 { return e.m.cpu.Cycles }

// SetVoiceMute mutes voice 0..2 of chip 0..14. It works before and after
// Start and survives it.
func (e *Engine) SetVoiceMute(sid, voice int, mute bool) {
	if sid < 0 || sid >= MaxSIDs || voice < 0 || voice > 2 {
		return
	}
	e.mute[sid][voice] = mute
	if sid < len(e.m.sids) {
		e.m.sids[sid].chip.SetVoiceMute(voice, mute)
	}
}

// VoiceMuted reports the mute state set by SetVoiceMute.
func (e *Engine) VoiceMuted(sid, voice int) bool {
	if sid < 0 || sid >= MaxSIDs || voice < 0 || voice > 2 {
		return false
	}
	return e.mute[sid][voice]
}

// WriteSID writes a register (0..31) of chip sid between frames, at the cycle
// the last frame ended, as a write of the tune would be. The register shows
// in Snapshot like a write of the tune. The chip is not clocked by it. It is
// for tools that play a chip by hand (the SID keyboard); it does nothing for
// a chip the tune does not have.
func (e *Engine) WriteSID(sid int, reg, v byte) {
	if sid < 0 || sid >= len(e.m.sids) || reg > 31 {
		return
	}
	d := e.m.sids[sid]
	d.sync(e.m.cpu.Cycles)
	d.write(reg, v)
}

// iomap is the value of the processor port a PSID player sets for code at
// an address: with the code in RAM below $A000 everything stays on, in the
// BASIC area BASIC goes off, and so on (the rules of libsidplayfp).
func iomap(addr uint16, rsid bool) byte {
	switch {
	case rsid || addr == 0:
		return 0x37
	case addr < 0xA000:
		return 0x37
	case addr < 0xD000:
		return 0x36
	case addr >= 0xE000:
		return 0x35
	}
	return 0x34
}

// driver assembles the start-up code of a song into a free page.
type driver struct {
	b []byte
}

func (d *driver) emit(b ...byte)  { d.b = append(d.b, b...) }
func (d *driver) lda(v byte)      { d.emit(0xA9, v) }
func (d *driver) sta(a uint16)    { d.emit(0x8D, byte(a), byte(a>>8)) }
func (d *driver) ldaAbs(a uint16) { d.emit(0xAD, byte(a), byte(a>>8)) }
func (d *driver) jsr(a uint16)    { d.emit(0x20, byte(a), byte(a>>8)) }
func (d *driver) jmp(a uint16)    { d.emit(0x4C, byte(a), byte(a>>8)) }

// buildDriver writes the player driver for a song. It does what a PSID host
// does, as 6502 code that runs on the model like any other: set the
// interrupt source, call init, enable interrupts and idle. For a tune with a
// play address the interrupt handler calls it. The tune can overwrite the
// driver only by overwriting its page, which is chosen to be free.
//
// With the ROM images (psidROM) it also returns the six bytes for the
// vectors at $0314-$0319; otherwise vecs is nil and the stub's stay.
func (e *Engine) buildDriver(page uint16, song int) (idle, irq uint16, vecs []byte) {
	t := e.tune
	rsid := t.Format == FormatRSID
	var d driver
	if rsid {
		d.emit(0x58) // CLI: a C64 after the KERNAL boot has interrupts on
	} else {
		d.emit(0x78) // SEI
	}
	d.emit(0xA2, 0xFF, 0x9A) // LDX #$FF TXS
	if !rsid {
		// libsidplayfp's psiddrv, and VICE's vsid, for every PSID tune (the
		// compatibility raster): the screen on, so there are badlines, and
		// the raster compare at line 0 (TestVsidPSIDVIC: vsid's init reads
		// $D011 = $1B).
		d.lda(0x1B)
		d.sta(0xD011)
		d.lda(0x00)
		d.sta(0xD012)
	}
	if t.PlayAddr != 0 {
		if t.SongSpeed(song) == SpeedCIA {
			d.lda(0x00)
			d.sta(0xD01A) // raster interrupt off
			d.lda(0x81)
			d.sta(0xDC0D) // CIA 1 timer A interrupt on
			if !rsid {
				d.lda(0x01)
				d.sta(0xDC0E) // the timer runs (a PSID tune starts with it stopped)
			}
		} else {
			d.lda(0x7F)
			d.sta(0xDC0D) // CIA 1 interrupts off
			if rsid {
				d.lda(0x00)
				d.sta(0xD012) // raster line 0 ...
				d.ldaAbs(0xD011)
				d.emit(0x29, 0x7F) // AND #$7F: ... of the 9-bit compare value
				d.sta(0xD011)
			}
			d.lda(0x01)
			d.sta(0xD019) // acknowledge
			d.sta(0xD01A) // raster interrupt on
		}
	}
	d.lda(iomap(t.InitAddr, rsid))
	d.emit(0x85, 0x01) // STA $01
	d.lda(byte(song - 1))
	d.emit(0xA2, 0x00, 0xA0, 0x00) // LDX #0 LDY #0
	d.jsr(t.InitAddr)
	if !rsid && t.PlayAddr != 0 {
		// psiddrv: the idle loop runs with the ROMs on, so the interrupt
		// goes through the KERNAL's entry even for a tune under it.
		d.lda(0x37)
		d.emit(0x85, 0x01) // STA $01
	}
	d.emit(0x58) // CLI
	idleOff := len(d.b)
	idle = page + uint16(idleOff)
	d.jmp(idle)

	if t.PlayAddr != 0 {
		// The handler is the KERNAL's IRQ routine ($0314): the entry at
		// $FF48 has saved the registers. It restores them itself, as
		// psiddrv does, not through the KERNAL's exit at $EA81, which is
		// RAM (a tune loaded under the KERNAL has its own bytes there)
		// when the idle loop runs with a $01 of the tune's.
		//
		// The sources are acknowledged after play, both of them, as
		// psiddrv (DEC $D019, LDA $DC0D) and vsid's driver do: a tune's
		// play routine may read the ICR itself and play only when timer A
		// has run out (Task-F); acknowledged before, it read 0 and never
		// played.
		irq = page + uint16(len(d.b))
		d.emit(0xA5, 0x01, 0x48) // LDA $01 PHA
		d.lda(iomap(t.PlayAddr, false))
		d.emit(0x85, 0x01) // STA $01
		d.jsr(t.PlayAddr)
		d.emit(0x68, 0x85, 0x01) // PLA STA $01
		d.emit(0xCE, 0x19, 0xD0) // DEC $D019
	}
	// psiddrv's irqret: acknowledge CIA 1 and leave. The play handler ends
	// here, and with the ROM images it is the default IRQ routine too.
	ret := page + uint16(len(d.b))
	if t.PlayAddr != 0 || e.m.psidROM && !rsid {
		d.ldaAbs(0xDC0D)
	}
	brk := page + uint16(len(d.b))
	if t.PlayAddr != 0 || e.m.psidROM && !rsid {
		d.emit(0x68, 0xA8, 0x68, 0xAA, 0x68, 0x40) // PLA TAY PLA TAX PLA RTI
	}
	if e.m.psidROM && !rsid {
		// On the real KERNAL the default targets of $0314-$0319 are its
		// own routines ($EA31 scans the keyboard and moves the jiffy
		// clock, $FE66 is BASIC's warm start), so the driver brings its
		// own, as libsidplayfp's psiddrv and vsid's driver do: an IRQ that
		// acknowledges CIA 1 and returns (psiddrv's irqret), a BRK that
		// returns, and an NMI that acknowledges CIA 2 and returns (vsid's;
		// the KERNAL's NMI entry has saved no register).
		nmi := page + uint16(len(d.b))
		d.emit(0x2C, 0x0D, 0xDD, 0x40) // BIT $DD0D RTI
		def := irq
		if def == 0 {
			def = ret
		}
		vecs = []byte{byte(def), byte(def >> 8), byte(brk), byte(brk >> 8), byte(nmi), byte(nmi >> 8)}
	}
	copy(e.m.ram[page:], d.b)
	return idle, irq, vecs
}

// freePage picks the page for the driver: the one the tune names, or the
// first one from $0400 up that the tune does not touch and that is not under
// the BASIC ROM, as libsidplayfp does. Pages $00-$03 belong to the tune (a
// tune with start page 0 may use them; Barbie_Girl and others keep their
// variables in the cassette buffer and crashed on a driver there).
func (e *Engine) freePage() (uint16, error) {
	t := e.tune
	const size = 0x80
	if t.StartPage != 0 && t.StartPage != 0xFF && t.PageLength >= 1 {
		return uint16(t.StartPage) << 8, nil
	}
	lo, hi := uint32(t.LoadAddr), t.EndAddr()
	for page := uint32(0x04); page < 0xD0; page++ {
		start := page << 8
		if (e.m.hasROM || e.m.psidROM) && page >= 0xA0 && page <= 0xBF {
			continue // the BASIC ROM is on
		}
		if start+size <= lo || start >= hi {
			return uint16(start), nil
		}
	}
	// Last resort: the cassette buffer.
	if 0x0334+size <= lo || 0x0334 >= hi {
		return 0x0334, nil
	}
	return 0, ErrNoRoom
}

// Start loads the tune, resets the machine and the chips, and begins the
// song (1-based) at frame 0. No instruction runs before the first RunFrame.
func (e *Engine) Start(song int) error {
	t := e.tune
	if song < 1 || song > t.Songs {
		return fmt.Errorf("%w: %d (the tune has %d)", ErrNoSong, song, t.Songs)
	}
	e.err = nil
	m := e.m
	m.cpu.Cycles = 0
	m.reset()
	for i, d := range m.sids {
		d.chip.Reset()
		d.last = 0
		d.out = d.out[:0]
		d.err = nil
		d.regs = [32]byte{}
		for v := 0; v < 3; v++ {
			d.chip.SetVoiceMute(v, e.mute[i][v])
		}
		for v := range d.scopeOut {
			d.scopeOut[v] = d.scopeOut[v][:0]
		}
		if t.Format == FormatPSID && !t.MUS {
			// libsidplayfp resets every chip with the volume at 15
			// (c64sid::reset, reSIDfpEmu::reset writes $18), and vsid's
			// driver writes $D418 = $0F before init: a tune that never sets
			// the volume plays in both. It is a write of the reset, not of
			// the CPU: it takes no cycle of the driver.
			d.write(0x18, 0x0F)
		}
	}
	if t.BASIC {
		return e.startBASIC(song)
	}
	if t.MUS {
		return e.startMUS(song)
	}
	// With the real ROMs an RSID tune starts on the machine as the KERNAL
	// leaves it after the boot (the boot cache has it after the first time):
	// the KERNAL's timer interrupt, the screen and the vectors are all there.
	var bootStart uint64
	if m.hasROM {
		var err error
		if bootStart, err = e.bootROMs(false); err != nil {
			return err
		}
	} else {
		// CIA 1 timer A at about 60 Hz, the KERNAL's interrupt.
		latch := uint16(0x4025)
		if e.timing.Name == "NTSC" {
			latch = 0x4295
		}
		if t.Format == FormatPSID {
			// As libsidplayfp's psiddrv and VICE's vsid leave the machine
			// (TestVsidPSIDStart): $0002-$03FF zero but for the PAL flag
			// at $02A6 and the vectors at $0314-$0319 (the stub's).
			// (With the ROM images the driver's handlers, set below.)
			var vec [6]byte
			copy(vec[:], m.ram[0x0314:])
			clear(m.ram[2:0x0400])
			if !m.psidROM {
				copy(m.ram[0x0314:], vec[:])
			}
			m.cia[0].latchA, m.cia[0].ta = latch, latch
			if t.PlayAddr == 0 {
				// vsid runs the timer, with its interrupt, for a tune
				// without a play address, whatever the song's speed
				// (TestVsidPSIDNoPlay); for one with a play address it is
				// stopped, and the driver starts it for a CIA song.
				m.cia[0].cra = 0x01
				m.cia[0].mask = ciaTA
			}
		} else {
			// Power-on state of the KERNAL's interrupt.
			m.cia[0].latchA, m.cia[0].ta = latch, latch
			m.cia[0].cra = 0x01
			m.cia[0].mask = ciaTA
		}
		if e.timing.Name == "NTSC" {
			m.ram[0x02A6] = 0
		} else {
			m.ram[0x02A6] = 1
		}
	}

	// PlaySID's special I/O: a PSID tune that asks for the PlaySID
	// environment, or has its init or play routine in $D000-$DFFF (where the
	// only way to run it is with the I/O area banked out, $01 = $34, and it
	// could not reach the SID otherwise), keeps write access to the SID
	// registers in that mode.
	inIO := func(a uint16) bool { return a >= 0xD000 && a < 0xE000 }
	m.noSerial = t.Format == FormatPSID
	m.playsid = t.Format == FormatPSID && (t.PlaySID || inIO(t.InitAddr) || (t.PlayAddr != 0 && inIO(t.PlayAddr)))
	if t.Format == FormatRSID && !m.hasROM {
		// An RSID tune starts on a C64 that has just booted: the screen is
		// on, so there are badlines (see vic.go) until the tune blanks it.
		// The SID file format document: a raster compare of $137, not enabled.
		// A PSID tune starts with the VIC at rest, as in libsidplayfp and
		// VICE's vsid (their reset goes straight to the driver), and the
		// driver turns the screen on (buildDriver).
		m.vic[0x11], m.vic[0x12], m.vic[0x16], m.vic[0x18] = 0x9B, 0x37, 0xC8, 0x15
		m.vic[0x20], m.vic[0x21] = 0x0E, 0x06
	}
	copy(m.ram[t.LoadAddr:], t.Data)
	page, err := e.freePage()
	if err != nil {
		return err
	}
	idle, irq, vecs := e.buildDriver(page, song)
	e.idle = idle
	for i, v := range vecs {
		// The tune's own bytes win, as they are loaded after the driver's
		// vectors in libsidplayfp.
		if a := uint32(0x0314 + i); a < uint32(t.LoadAddr) || a >= t.EndAddr() {
			m.ram[a] = v
		}
	}
	if irq != 0 {
		// The play handler is reached through the KERNAL's IRQ vector at
		// $0314, as libsidplayfp's and VICE's PSID drivers do: a tune whose
		// init points it at its own routine plays through that routine
		// (Blood_n_Guts: its play address leads to such a routine, which
		// leaves with RTI, and jammed when the driver called it).
		m.ram[0x0314], m.ram[0x0315] = byte(irq), byte(irq>>8)
	}
	if m.hasROM {
		// The CPU goes on from the boot: only the driver is new.
		m.cpu.PC = page
		m.cpu.SP = 0xFF
		for _, d := range m.sids {
			d.last = m.cpu.Cycles
			d.out = d.out[:0]
		}
		e.song = song
		e.frame = 0
		e.base = bootStart
		e.started = true
		return nil
	}
	m.cpu.Reset()
	m.cpu.PC = page
	m.cpu.SP = 0xFF
	e.song = song
	e.frame = 0
	e.base = 0
	e.started = true
	return nil
}

// RunFrame runs the machine for one video frame and returns the audio of
// that frame at the sample rate: mono samples, or with Config.Channels = 2
// interleaved left and right samples. The slice is reused by the next call.
func (e *Engine) RunFrame() ([]int16, error) {
	if !e.started {
		return nil, ErrNotStarted
	}
	if e.err != nil {
		return nil, e.err
	}
	if e.frame >= MaxFrames {
		return nil, errors.New("sid: frame limit reached")
	}
	m := e.m
	cpu := m.cpu
	if e.scope {
		e.resetScopeBlocks()
	}
	end := e.base + m.frameCyc
	if e.mus != nil {
		e.musFrame(end)
	}
	for e.mus == nil && cpu.Cycles < end {
		if cpu.Jammed {
			e.err = &JamError{PC: cpu.JamPC, Frame: e.frame}
			return nil, e.err
		}
		m.sync()
		if cpu.PC == e.idle && e.idleIntact() && !(cpu.IRQ && cpu.P&m6502.FlagI == 0) && !cpu.NMIPending() && e.skipIdle(end) {
			continue
		}
		if e.wait.ok && e.tryWaitLoop(end) {
			continue
		}
		if e.trace != nil {
			e.trace(cpu)
		}
		cpu.Step()
	}
	for _, d := range m.sids {
		d.sync(end)
		if d.err != nil {
			e.err = d.err
			return nil, e.err
		}
	}
	e.base = end
	e.frame++
	return e.drain(), nil
}

// skipIdle moves time forward while the CPU sits in the driver's idle loop,
// to the next moment an interrupt can be taken or to the end of the frame.
// The loop is one JMP of 3 cycles, so an interrupt is taken at the next
// multiple of 3 cycles. It stops short of the moment the VIC may hold the bus,
// so that the loop runs through it as the real one does (the stall shifts the
// phase of the loop). It returns false when it cannot move time, and the
// caller runs an instruction instead.
// idleIntact says whether the driver's idle loop is still a JMP to itself: a
// tune may overwrite the driver's page (Das Omen of Hugenroth turns it into a
// JMP $0300, into a BRK, and the KERNAL's warm start runs), and then the CPU
// must run what is there (found with the deterministic VICE start).
func (e *Engine) idleIntact() bool {
	r := &e.m.ram
	return r[e.idle] == 0x4C && r[e.idle+1] == byte(e.idle) && r[e.idle+2] == byte(e.idle>>8)
}

func (e *Engine) skipIdle(end uint64) bool {
	m := e.m
	cpu := m.cpu
	now := cpu.Cycles
	t, stall := e.nextWake(end)
	// Whole passes of the loop, also at the end of the frame, so that the
	// phase of the loop stays what running it would give.
	t = now + (t-now+2)/3*3
	// Stop before the VIC takes the bus: rounded down to the loop's
	// 3-cycle step, so that no read of a skipped pass is in a held span.
	if stall <= t { // a read in the cycle stall itself is held too
		// The skipped passes read in cycles now+1 .. t: all before stall.
		if stall < now+4 {
			return false
		}
		t = now + (stall-1-now)/3*3
	}
	if t <= now {
		t = now + 1
	}
	// The skipped passes poll the I flag as it is: a CLI right before the
	// loop takes effect for the poll after its first pass, not at once.
	if t >= now+3 {
		cpu.Idle(t)
	} else {
		cpu.Cycles = t
	}
	return true
}

// nextWake returns the first cycle after now at which the machine can need
// the CPU: the end of the frame or the first cycle an interrupt can be
// requested (CIA 1 and the VIC only if the I flag is clear, CIA 2 always),
// and the first cycle at which the VIC may hold the bus (never if none).
func (e *Engine) nextWake(end uint64) (wake, stall uint64) {
	m := e.m
	cpu := m.cpu
	now := cpu.Cycles
	t := end
	if cpu.P&m6502.FlagI == 0 {
		if n, ok := m.cia[0].nextIRQ(); ok && now+n < t {
			t = now + n
		}
		if m.vic[0x1A]&1 != 0 && m.rasterCompare() < int(m.frameCyc/m.cyclesLine) {
			if c := m.nextRasterCycle(now); c < t {
				t = c
			}
		}
		if m.vicFlags&m.vic[0x1A]&1 != 0 && now < m.vicAt+3 {
			// The flag is set but the CPU does not see the line yet (two
			// cycles, three after a taken branch): look again at once.
			t = now + 1
		}
	}
	if n, ok := m.cia[1].nextIRQ(); ok && now+n < t {
		t = now + n
	}
	return t, m.vicNextStall(now)
}

// drain mixes the samples the chips made since the last frame: into one mono
// stream, or into interleaved stereo (see stereo.go). The chips can differ by
// a sample in a frame; the mix takes what all of them have and keeps the rest
// for the next frame.
func (e *Engine) drain() []int16 {
	sids := e.m.sids
	n := len(sids[0].out)
	for _, d := range sids[1:] {
		if len(d.out) < n {
			n = len(d.out)
		}
	}
	if e.channels == 2 {
		e.drainStereo(n)
		for _, d := range sids {
			d.out = append(d.out[:0], d.out[n:]...)
		}
		return e.mix
	}
	e.mix = append(e.mix[:0], sids[0].out[:n]...)
	for _, d := range sids[1:] {
		for i := 0; i < n; i++ {
			s := int32(e.mix[i]) + int32(d.out[i])
			if s > 32767 {
				s = 32767
			} else if s < -32768 {
				s = -32768
			}
			e.mix[i] = int16(s)
		}
	}
	for _, d := range sids {
		d.out = append(d.out[:0], d.out[n:]...)
	}
	return e.mix
}

// Snapshot returns the register state now (normally called between frames).
func (e *Engine) Snapshot() Snapshot {
	s := Snapshot{Frame: e.frame, Cycle: e.m.cpu.Cycles, SIDs: make([]SIDRegisters, len(e.m.sids))}
	for i, d := range e.m.sids {
		s.SIDs[i].Regs = d.regs
		s.SIDs[i].Osc3 = d.chip.Peek(0x1B)
		s.SIDs[i].Env3 = d.chip.Peek(0x1C)
	}
	return s
}

// SeekFrame restarts the song and runs it silently to the given frame. The
// cost is the emulation of that many frames.
func (e *Engine) SeekFrame(frame int) error {
	if frame < 0 || frame > MaxFrames {
		return fmt.Errorf("sid: frame %d is out of range", frame)
	}
	// Nobody sees the frames of a seek: run without the tap.
	mask := e.ScopeMask()
	_ = e.SetScope(0)
	if err := e.Start(e.song); err != nil {
		return err
	}
	for e.frame < frame {
		if _, err := e.RunFrame(); err != nil {
			return err
		}
	}
	if mask != 0 {
		return e.SetScope(mask)
	}
	return nil
}

// SilentTune returns a tune whose init and play routines only return: an
// engine for it makes no sound by itself, and the registers are written by
// hand (Engine.WriteSID, Player.WriteSID). The SID keyboard plays on it.
func SilentTune(clock ClockSpeed, model ModelFlag) *Tune {
	return &Tune{
		Format: FormatPSID, Version: 2,
		LoadAddr: 0x1000, InitAddr: 0x1000, PlayAddr: 0x1001,
		Songs: 1, StartSong: 1,
		Data:  []byte{0x60, 0x60}, // RTS, RTS
		Clock: clock, Models: [3]ModelFlag{model},
	}
}
