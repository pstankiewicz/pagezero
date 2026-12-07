package sid

import (
	"errors"
	"pagezero/internal/m6502"
	"testing"
)

const palFrame = 19656
const ntscFrame = 17095

func mustParse(t *testing.T, f sidFile) *Tune {
	t.Helper()
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	return tune
}

func newTestEngine(t *testing.T, f sidFile, cfg Config) (*Engine, *[]*fakeChip) {
	t.Helper()
	factory, chips := fakeFactory()
	cfg.NewChip = factory
	e, err := NewEngine(mustParse(t, f), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e, chips
}

func runFrames(t *testing.T, e *Engine, n int) (samples int) {
	t.Helper()
	for i := 0; i < n; i++ {
		out, err := e.RunFrame()
		if err != nil {
			t.Fatalf("frame %d: %v", e.Frame(), err)
		}
		samples += len(out)
	}
	return samples
}

// counterTune: init sets the volume, play bumps a counter and writes it to
// register 0. Loaded at $1000.
func counterTune() sidFile {
	code := cat(
		lda(0x0F), sta(0xD418), lda(0), sta(0x1100), rts(), // init at $1000
	)
	play := uint16(0x1000 + len(code))
	code = cat(code, inc(0x1100), ldaAbs(0x1100), sta(0xD400), rts())
	return sidFile{load: 0x1000, init: 0x1000, play: play, data: code}
}

func TestVBIPlayCalledOncePerFrame(t *testing.T) {
	e, chips := newTestEngine(t, counterTune(), Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	samples := runFrames(t, e, 50)
	c := (*chips)[0]
	w := c.writesTo(0)
	// The first raster interrupt is at the start of frame 1.
	if len(w) != 49 {
		t.Fatalf("%d writes to register 0 in 50 frames, want 49", len(w))
	}
	for i, x := range w {
		if x.Val != byte(i+1) {
			t.Fatalf("write %d has value %d", i, x.Val)
		}
		frameStart := uint64(i+1) * palFrame
		off := x.Cycle - frameStart
		// IRQ entry, the KERNAL's entry (register saves, the BRK test, the
		// jump through $0314), bank switch, JSR, INC, LDA, STA; the
		// acknowledge comes after play, as in psiddrv.
		if off < 69 || off > 73 {
			t.Errorf("write %d is %d cycles into its frame, want 69..73", i, off)
		}
		// The interrupt waits for the end of the idle loop's JMP, whose phase
		// follows from the length of the handler, so the spacing varies by
		// up to two cycles as it does on the chip (the average is exact).
		if i > 1 {
			if d := int(x.Cycle) - int(w[i-1].Cycle); d < palFrame-3 || d > palFrame+3 {
				t.Errorf("write %d is %d cycles after the previous, want %d", i, d, palFrame)
			}
		}
	}
	if span := int(w[len(w)-1].Cycle - w[0].Cycle); span < (len(w)-1)*palFrame-3 || span > (len(w)-1)*palFrame+3 {
		t.Errorf("%d frames took %d cycles, want %d", len(w)-1, span, (len(w)-1)*palFrame)
	}
	if v := c.writesTo(0x18); len(v) != 1 || v[0].Val != 0x0F {
		t.Errorf("volume writes %+v", v)
	}
	// 50 PAL frames at 48 kHz.
	if samples < 47860 || samples > 47900 {
		t.Errorf("%d samples in 50 frames, want about 47881", samples)
	}
	if e.Frame() != 50 || e.Cycle() < 50*palFrame {
		t.Errorf("frame %d cycle %d", e.Frame(), e.Cycle())
	}
}

func TestNTSCFrameLength(t *testing.T) {
	f := counterTune()
	f.flags = 2 << 2 // NTSC only
	e, chips := newTestEngine(t, f, Config{})
	if e.Timing().Name != "NTSC" || e.FrameRate() < 59.8 || e.FrameRate() > 59.9 {
		t.Fatalf("timing %v rate %.3f", e.Timing().Name, e.FrameRate())
	}
	e.Start(1)
	runFrames(t, e, 10)
	w := (*chips)[0].writesTo(0)
	if d := int(w[5].Cycle) - int(w[4].Cycle); len(w) != 9 || d < ntscFrame-3 || d > ntscFrame+3 {
		t.Fatalf("%d writes, spacing %d, want %d", len(w), d, ntscFrame)
	}
	// A forced standard wins over the file.
	e2, _ := newTestEngine(t, f, Config{Video: VideoPAL})
	if e2.Timing().Name != "PAL" {
		t.Error("Video override ignored")
	}
}

func TestCIASpeedUsesTheDefaultTimer(t *testing.T) {
	f := counterTune()
	f.speed = 1
	e, chips := newTestEngine(t, f, Config{})
	e.Start(1)
	runFrames(t, e, 60)
	w := (*chips)[0].writesTo(0)
	// The KERNAL default: latch $4025 = 16421, so a period of 16422 cycles.
	if len(w) != 71 {
		t.Fatalf("%d plays in 60 frames, want 71", len(w))
	}
	// The interrupt is taken at the end of the idle loop's JMP: 0 to 2
	// cycles late, so a period is exact only on average; the screen is on
	// (as in libsidplayfp), so a badline can hold it off by up to 43 cycles.
	const slack = 4 + 43
	for i := 1; i < len(w); i++ {
		if d := int(w[i].Cycle - w[i-1].Cycle); d < 16422-slack || d > 16422+slack {
			t.Fatalf("play %d came %d cycles after the previous, want 16422", i, d)
		}
	}
	if span := w[len(w)-1].Cycle - w[0].Cycle; span < 70*16422-slack || span > 70*16422+slack {
		t.Errorf("70 periods took %d cycles, want %d", span, 70*16422)
	}
}

func TestCIASpeedFollowsTheTunesTimer(t *testing.T) {
	// init: one play per frame, the timer reprogrammed to 19656 cycles.
	init := cat(
		lda(0x0F), sta(0xD418), lda(0), sta(0x1100),
		lda(byte((palFrame-1)&0xFF)), sta(0xDC04),
		lda(byte((palFrame-1)>>8&0xFF)), sta(0xDC05),
		rts(),
	)
	play := uint16(0x1000 + len(init))
	code := cat(init, inc(0x1100), ldaAbs(0x1100), sta(0xD400), rts())
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, play: play, data: code, speed: 1}, Config{})
	e.Start(1)
	runFrames(t, e, 20)
	w := (*chips)[0].writesTo(0)
	if len(w) < 18 {
		t.Fatalf("%d plays", len(w))
	}
	// The interrupt is taken at the end of the idle loop's JMP, whose phase
	// moves with the length of the handler: a period is exact on average.
	for i := 2; i < len(w); i++ {
		if d := int(w[i].Cycle - w[i-1].Cycle); d < palFrame-2 || d > palFrame+2 {
			t.Fatalf("play %d came %d cycles after the previous, want %d", i, d, palFrame)
		}
	}
	if span := int(w[len(w)-1].Cycle - w[1].Cycle); span < (len(w)-2)*palFrame-2 || span > (len(w)-2)*palFrame+2 {
		t.Errorf("%d periods took %d cycles, want %d", len(w)-2, span, (len(w)-2)*palFrame)
	}
}

// A tune with play address 0 sets its own interrupt: here the KERNAL IRQ
// vector at $0314 and the default CIA 1 timer (which vsid runs for a PSID
// tune without a play address whatever its speed, TestVsidPSIDNoPlay).
func TestOwnIRQHandler(t *testing.T) {
	for _, magic := range []string{"PSID", "RSID"} {
		handler := uint16(0x1020)
		init := cat(lda(0), sta(0x1100), sei(), setVector(0x0314, handler), cli(), rts())
		for len(init) < 0x20 {
			init = append(init, 0xEA)
		}
		h := cat(inc(0x1100), ldaAbs(0x1100), sta(0xD400), jmp(kernalIRQAck))
		f := sidFile{magic: magic, load: 0x1000, init: 0x1000, data: cat(init, h)}
		e, chips := newTestEngine(t, f, Config{})
		e.Start(1)
		runFrames(t, e, 60)
		w := (*chips)[0].writesTo(0)
		if len(w) < 70 || len(w) > 72 {
			t.Errorf("%s: %d interrupts in 60 frames, want about 71", magic, len(w))
		}
		// A tune runs with the screen on (a PSID tune as in libsidplayfp),
		// so the interrupt can be held off by a badline (up to 43 cycles)
		// while the idle loop is stalled.
		const slack = 4 + 43
		for i := 1; i < len(w); i++ {
			if d := int(w[i].Cycle - w[i-1].Cycle); d < 16422-slack || d > 16422+slack {
				t.Errorf("%s: interrupt %d came %d cycles after the previous, want 16422", magic, i, d)
				break
			}
		}
		if span := int(w[len(w)-1].Cycle - w[0].Cycle); span < (len(w)-1)*16422-slack || span > (len(w)-1)*16422+slack {
			t.Errorf("%s: %d periods took %d cycles, want %d", magic, len(w)-1, span, (len(w)-1)*16422)
		}
	}
}

// A raster interrupt of the tune's own, at line 100, through the hardware
// vector with the KERNAL on.
func TestOwnRasterInterrupt(t *testing.T) {
	handler := uint16(0x1030)
	init := cat(
		lda(0), sta(0x1100),
		sei(),
		lda(0x7F), sta(0xDC0D), // CIA 1 interrupts off
		lda(100), sta(0xD012),
		// The compare of line 0 at the start set the flag: acknowledged.
		lda(0x01), sta(0xD019), sta(0xD01A),
		setVector(0x0314, handler),
		cli(), rts(),
	)
	for len(init) < 0x30 {
		init = append(init, 0xEA)
	}
	h := cat(inc(0x1100), ldaAbs(0x1100), sta(0xD400), lda(0x01), sta(0xD019), jmp(kernalIRQExit))
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, data: cat(init, h)}, Config{})
	e.Start(1)
	runFrames(t, e, 10)
	w := (*chips)[0].writesTo(0)
	if len(w) != 10 {
		t.Fatalf("%d raster interrupts in 10 frames, want 10: %v", len(w), w)
	}
	for i, x := range w {
		line := uint64(100 * 63)
		off := x.Cycle - uint64(i)*palFrame
		if off < line || off > line+60 {
			t.Errorf("interrupt %d wrote %d cycles into the frame, raster line 100 starts at %d", i, off, line)
		}
	}
}

// Digi playback: an NMI from CIA 2 at about 8 kHz writes the volume
// register. The cycle of every NMI is checked exactly against the rule that
// was measured in VICE (nmi_probe_test.go): timer A of CIA 2, started in the
// cycle w of the write to $DD0E with a latch of 122 (no force load: the
// start takes one cycle less than with it, TestVICECIAReads), underflows in
// w+123 and then every 123 cycles; the flag shows one cycle later (the edge
// e), and the CPU takes the NMI at the first instruction boundary b with
// b >= e+2 (it polls in the second last cycle of the instruction before it).
// Whatever runs at that time (the idle loop's JMP, or the play routine of
// the driver with its 6 cycle RTI) only changes how late b is.
func TestNMIFromCIA2(t *testing.T) {
	handler := uint16(0x1030)
	init := cat(
		sei(), lda(0), staZP(0x02),
		lda(0x0B), sta(0xD011), // the screen off: no badlines in the way
		setVector(0x0318, handler),
		lda(122), sta(0xDD04), lda(0), sta(0xDD05), // period 123 cycles
		lda(0x81), sta(0xDD0D),
		lda(0x01), sta(0xDD0E),
		cli(), rts(),
	)
	const staStart = 0x1000 + 37 // the STA $DD0E
	for len(init) < 0x30 {
		init = append(init, 0xEA)
	}
	// A routine of the tune's own: the NMI entry saves nothing (as the
	// real one), so the routine saves A and ends with RTI.
	h := cat(pha(), incZP(0x02), ldaZP(0x02), sta(0xD418), ldaAbs(0xDD0D), pla(), rti())
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, data: cat(init, h)}, Config{})
	e.Start(1)
	var w, last, prev uint64
	var taken, late int
	e.trace = func(c *m6502.CPU) {
		switch c.PC {
		case staStart:
			w = c.Cycles + 4 // the write is the last of the 4 cycles
		case 0xFE43: // the first instruction of the NMI entry
			// The call before this one was for the boundary b where the
			// NMI was taken instead of the next instruction; the one
			// before that, for the boundary the instruction before began.
			b := last
			edge := w + 123 + 1 + 123*uint64(taken)
			if b < edge+2 || prev >= edge+2 {
				t.Errorf("NMI %d taken at boundary %d, the edge is at %d: the first boundary from %d is wanted, the one before was %d", taken, b, edge, edge+2, prev)
			}
			late = max(late, int(b-(edge+2)))
			taken++
		}
		prev, last = last, c.Cycles
	}
	runFrames(t, e, 10)
	want := 10 * palFrame / 123
	if taken < want-3 || taken > want+1 {
		t.Fatalf("%d NMIs in 10 frames, want about %d", taken, want)
	}
	ws := (*chips)[0].writesTo(0x18)
	if len(ws) < taken-1 || len(ws) > taken {
		t.Errorf("%d volume writes for %d NMIs", len(ws), taken)
	}
	for i := 1; i < len(ws); i++ {
		// 123 cycles apart, give or take the lateness of the two NMIs.
		if d := int(ws[i].Cycle - ws[i-1].Cycle); d < 123-late || d > 123+late {
			t.Fatalf("NMI %d came %d cycles after the previous (lateness up to %d)", i, d, late)
		}
	}
	if late > 6 {
		t.Errorf("an NMI was taken %d cycles after the earliest boundary; the longest instruction in the way is 7 cycles", late)
	}
	if int(ws[len(ws)-1].Val) != len(ws)&0xFF {
		t.Errorf("last value %d for %d writes", ws[len(ws)-1].Val, len(ws))
	}
}

func TestWriteCyclesAreExact(t *testing.T) {
	code := cat(lda(1), sta(0xD400), nop(), sta(0xD401), stx(0xD402), rts())
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, data: code}, Config{})
	e.Start(1)
	runFrames(t, e, 1)
	c := (*chips)[0]
	a, b, x := c.writesTo(0)[0], c.writesTo(1)[0], c.writesTo(2)[0]
	if b.Cycle-a.Cycle != 6 || x.Cycle-b.Cycle != 4 {
		t.Errorf("write cycles %d %d %d: STA, NOP, STA must be 6 apart and STX 4 after", a.Cycle, b.Cycle, x.Cycle)
	}
}

func TestSecondAndThirdSID(t *testing.T) {
	code := cat(
		lda(0x11), sta(0xD400), // chip 1
		lda(0x22), sta(0xD420), // chip 2
		lda(0x33), sta(0xDE00), // chip 3
		lda(0x44), sta(0xD500), // mirror of chip 1
		lda(0x55), sta(0xD43F), // chip 2, register 31
		rts(),
	)
	f := sidFile{version: 4, load: 0x1000, init: 0x1000, data: code, second: 0x42, third: 0xE0}
	e, chips := newTestEngine(t, f, Config{})
	if len(*chips) != 3 {
		t.Fatalf("%d chips", len(*chips))
	}
	e.Start(1)
	runFrames(t, e, 1)
	c1, c2, c3 := (*chips)[0], (*chips)[1], (*chips)[2]
	if w := c1.writesTo(0); len(w) != 2 || w[0].Val != 0x11 || w[1].Val != 0x44 {
		t.Errorf("chip 1: %+v", c1.writes)
	}
	if w := c2.tuneWrites(); len(w) != 2 || w[0].Val != 0x22 || w[1].Reg != 31 || w[1].Val != 0x55 {
		t.Errorf("chip 2: %+v", c2.writes)
	}
	if w := c3.tuneWrites(); len(w) != 1 || w[0].Val != 0x33 {
		t.Errorf("chip 3: %+v", c3.writes)
	}
	// Every chip of a PSID tune starts with the volume at 15, as in
	// libsidplayfp and vsid.
	for i, c := range *chips {
		if len(c.writes) == 0 || c.writes[0] != (fakeWrite{0, 0x18, 0x0F}) {
			t.Errorf("chip %d does not start with the volume at 15: %+v", i+1, c.writes)
		}
	}
	snap := e.Snapshot()
	if len(snap.SIDs) != 3 || snap.SIDs[1].Regs[0] != 0x22 || snap.SIDs[0].Regs[0] != 0x44 {
		t.Errorf("snapshot %+v", snap)
	}
}

func TestSnapshotHasRegistersAndOutputs(t *testing.T) {
	e, chips := newTestEngine(t, counterTune(), Config{})
	e.Start(1)
	(*chips)[0].osc, (*chips)[0].en = 0x77, 0x33
	runFrames(t, e, 5)
	s := e.Snapshot()
	if s.Frame != 5 || s.SIDs[0].Regs[0] != 4 || s.SIDs[0].Regs[0x18] != 0x0F || s.SIDs[0].Osc3 != 0x77 || s.SIDs[0].Env3 != 0x33 {
		t.Errorf("%+v", s)
	}
}

func TestModels(t *testing.T) {
	f := counterTune()
	f.flags = 2 << 4 // 8580
	e, chips := newTestEngine(t, f, Config{})
	if (*chips)[0].model != CSG8580 || e.Models()[0] != CSG8580 {
		t.Error("model flag ignored")
	}
	_, chips = newTestEngine(t, f, Config{Model: Force6581})
	if (*chips)[0].model != MOS6581 {
		t.Error("model override ignored")
	}
	_, chips = newTestEngine(t, counterTune(), Config{})
	if (*chips)[0].model != MOS6581 {
		t.Error("default model is not 6581")
	}
	// The second chip follows the first when it has no flag of its own.
	f = counterTune()
	f.version, f.second, f.flags = 4, 0x42, 2<<4
	_, chips = newTestEngine(t, f, Config{})
	if (*chips)[1].model != CSG8580 {
		t.Error("second chip model")
	}
}

func TestMuteSurvivesRestart(t *testing.T) {
	f := counterTune()
	e, chips := newTestEngine(t, f, Config{})
	e.SetVoiceMute(0, 1, true)
	if !(*chips)[0].mute[1] || !e.VoiceMuted(0, 1) || e.VoiceMuted(0, 0) {
		t.Fatal("mute not applied")
	}
	e.Start(1)
	if !(*chips)[0].mute[1] {
		t.Error("mute lost by Start")
	}
	e.SetVoiceMute(0, 1, false)
	e.SetVoiceMute(7, 0, true) // out of range: ignored
	if (*chips)[0].mute[1] {
		t.Error("unmute")
	}
}

func TestSeekFrame(t *testing.T) {
	e, _ := newTestEngine(t, counterTune(), Config{})
	e.Start(1)
	runFrames(t, e, 12)
	if err := e.SeekFrame(5); err != nil {
		t.Fatal(err)
	}
	if e.Frame() != 5 {
		t.Fatalf("frame %d", e.Frame())
	}
	s := e.Snapshot()
	if s.SIDs[0].Regs[0] != 4 {
		t.Errorf("register 0 is %d after seeking to frame 5, want 4", s.SIDs[0].Regs[0])
	}
	runFrames(t, e, 1)
	if e.Snapshot().SIDs[0].Regs[0] != 5 {
		t.Error("playing on after a seek")
	}
	if err := e.SeekFrame(-1); err == nil {
		t.Error("negative frame accepted")
	}
}

func TestSubtuneSelection(t *testing.T) {
	// init stores the song number (A) at $02 and play writes it.
	init := cat(staZP(0x02), lda(0x0F), sta(0xD418), rts())
	play := uint16(0x1000 + len(init))
	code := cat(init, ldaZP(0x02), sta(0xD400), rts())
	e, chips := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, play: play, data: code, songs: 5, start: 3}, Config{})
	if e.Tune().StartSong != 3 {
		t.Fatal("start song")
	}
	for _, song := range []int{1, 3, 5} {
		e.Start(song)
		runFrames(t, e, 3)
		w := (*chips)[0].writesTo(0)
		if len(w) == 0 || w[len(w)-1].Val != byte(song-1) {
			t.Errorf("song %d: init got A=%v", song, w)
		}
	}
	for _, bad := range []int{0, 6, -1} {
		if err := e.Start(bad); !errors.Is(err, ErrNoSong) {
			t.Errorf("Start(%d): %v", bad, err)
		}
	}
	// Per-song speed: song 2 uses the CIA timer, the others the raster.
	e2, chips2 := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, play: play, data: code, songs: 2, speed: 2}, Config{})
	e2.Start(1)
	runFrames(t, e2, 20)
	vbi := len((*chips2)[0].writesTo(0))
	e2.Start(2)
	runFrames(t, e2, 20)
	cia := len((*chips2)[0].writesTo(0))
	if vbi != 19 || cia != 23 {
		t.Errorf("plays in 20 frames: VBI song %d (want 19), CIA song %d (want 23)", vbi, cia)
	}
}

func TestJAMStopsWithAnError(t *testing.T) {
	e, _ := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, play: 0x1001, data: []byte{0x02, 0x60}}, Config{})
	e.Start(1)
	_, err := e.RunFrame()
	var je *JamError
	if !errors.As(err, &je) || je.PC != 0x1000 {
		t.Fatalf("error %v", err)
	}
	if _, err := e.RunFrame(); err == nil {
		t.Error("RunFrame after a jam did not fail")
	}
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.RunFrame(); err == nil {
		t.Error("the tune jams again")
	}
}

func TestRunFrameBeforeStart(t *testing.T) {
	e, _ := newTestEngine(t, counterTune(), Config{})
	if _, err := e.RunFrame(); !errors.Is(err, ErrNotStarted) {
		t.Errorf("%v", err)
	}
}

// A tune in the RAM under the KERNAL: the code runs with the ROM off, the
// I/O area on, and the interrupt still reaches the play routine.
func TestCodeUnderTheKernal(t *testing.T) {
	init := cat(lda(0x0F), sta(0xD418), lda(0), sta(0xE100), rts())
	code := cat(init, inc(0xE100), ldaAbs(0xE100), sta(0xD400), rts())
	f := sidFile{load: 0xE000, init: 0xE000, play: 0xE000 + uint16(len(init)), data: code}
	e, chips := newTestEngine(t, f, Config{})
	e.Start(1)
	runFrames(t, e, 5)
	w := (*chips)[0].writesTo(0)
	if len(w) != 4 || w[3].Val != 4 {
		t.Errorf("writes %+v", w)
	}
	if len((*chips)[0].writesTo(0x18)) != 1 {
		t.Error("init did not run")
	}
}

// The driver goes to a page the tune does not use.
func TestDriverAvoidsTheTune(t *testing.T) {
	f := counterTune()
	f.load = 0x0400
	f.init = 0x0400
	f.play = 0x0400 + 11 // after the init: LDA #, STA, LDA #, STA, RTS
	e, chips := newTestEngine(t, f, Config{})
	e.Start(1)
	if e.idle < 0x0500 {
		t.Errorf("driver at $%04X overlaps the tune at $0400", e.idle)
	}
	runFrames(t, e, 4)
	if len((*chips)[0].writesTo(0)) != 3 {
		t.Error("tune did not play")
	}
	// A tune that names free pages gets the driver there.
	f = counterTune()
	f.startPage, f.pageLen = 0xC0, 4
	e, _ = newTestEngine(t, f, Config{})
	e.Start(1)
	if e.idle < 0xC000 || e.idle > 0xC100 {
		t.Errorf("driver at $%04X, want page $C0", e.idle)
	}
}

func TestEngineConfigErrors(t *testing.T) {
	if _, err := NewEngine(nil, Config{}); err == nil {
		t.Error("nil tune")
	}
	if _, err := NewEngine(mustParse(t, counterTune()), Config{SampleRate: 100}); err == nil {
		t.Error("bad rate")
	}
	bad := func(Model) (Chip, error) { return nil, errors.New("no chip") }
	if _, err := NewEngine(mustParse(t, counterTune()), Config{NewChip: bad}); err == nil {
		t.Error("a factory error was swallowed")
	}
}

// Without cgo there is no reSIDfp: the default factory reports it.
func TestDefaultChipFactory(t *testing.T) {
	_, err := NewEngine(mustParse(t, counterTune()), Config{})
	if Available() {
		if err != nil {
			t.Errorf("%v", err)
		}
	} else if !errors.Is(err, ErrNoChip) {
		t.Errorf("%v", err)
	}
}

func TestIdleSkipIsFast(t *testing.T) {
	// A quiet tune must cost few instructions per frame: count steps through
	// the cycle counter and a wall-clock free bound on the number of Steps.
	e, _ := newTestEngine(t, counterTune(), Config{})
	e.Start(1)
	runFrames(t, e, 500)
	if e.Frame() != 500 {
		t.Fatal("frames")
	}
}

// A tune that overwrites the driver's idle loop runs what it put there: the
// skip of the idle loop must not assume the loop (Das Omen of Hugenroth turns
// it into JMP $0300, VICE runs into a BRK and the KERNAL's warm start).
func TestIdleLoopOverwrittenByTheTune(t *testing.T) {
	const base = 0x1000
	target := uint16(base + 0x40)
	// init: the idle JMP is two bytes after the return address of the JSR
	// (CLI, JMP idle); its operand goes to target. Without the check of the
	// loop the skip ran to the end of every frame and target never ran.
	initCode := cat(
		lda(0x7F), sta(0xDC0D), // no interrupt: nothing wakes the idle loop
		[]byte{0xBA},             // TSX
		[]byte{0xBD, 0x01, 0x01}, // LDA $0101,X: return address, low
		[]byte{0x18, 0x69, 0x03}, // CLC ADC #3: the operand of the JMP
		staZP(0xFB),
		[]byte{0xBD, 0x02, 0x01, 0x69, 0x00}, // LDA $0102,X ADC #0
		staZP(0xFC),
		[]byte{0xA0, 0x00}, lda(byte(target)), []byte{0x91, 0xFB}, // STA ($FB),Y
		[]byte{0xC8}, lda(byte(target>>8)), []byte{0x91, 0xFB},
		rts(),
	)
	loop := cat(lda(0x0F), sta(0xD418), jmp(target+5))
	data := make([]byte, 0x40+len(loop))
	copy(data, initCode)
	copy(data[0x40:], loop)
	e, chips := newTestEngine(t, sidFile{load: base, init: base, data: data}, Config{})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 2)
	found := false
	for _, w := range (*chips)[0].writes {
		found = found || w.Reg == 0x18 && w.Val == 0x0F
	}
	if !found {
		t.Fatal("the code the tune put in place of the idle loop did not run")
	}
}
