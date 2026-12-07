package sid

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"runtime"
	"testing"
)

func needChip(t *testing.T) {
	t.Helper()
	if !Available() {
		t.Skip("built without cgo: no reSIDfp")
	}
}

// toneProgram is a register sequence: voice 1, sawtooth, instant attack, full
// sustain, full volume. Frequency register $1CD6 = about 440 Hz on a PAL
// clock (440 * 16777216 / 985248 = 7493 = $1D45).
func toneProgram(c Chip) {
	c.Write(0x00, 0x45)
	c.Write(0x01, 0x1D)
	c.Write(0x05, 0x00)
	c.Write(0x06, 0xF0)
	c.Write(0x18, 0x0F)
	c.Write(0x04, 0x21)
}

func render(t *testing.T, m Model, method Resample, mute bool) []int16 {
	t.Helper()
	c, err := NewChip(m)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetSampling(ClockPAL, method, 48000); err != nil {
		t.Fatal(err)
	}
	c.SetVoiceMute(0, mute)
	toneProgram(c)
	var out []int16
	for i := 0; i < 50; i++ { // 50 frames of 19656 cycles = 1 s
		out, err = c.Clock(19656, out)
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func hashOf(s []int16) string {
	h := sha256.New()
	var b [2]byte
	for _, v := range s {
		binary.LittleEndian.PutUint16(b[:], uint16(v))
		h.Write(b[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestChipVersion(t *testing.T) {
	needChip(t)
	if v := Version(); v != "1.3.0" {
		t.Errorf("version %q", v)
	}
}

func TestChipMakesSound(t *testing.T) {
	needChip(t)
	for _, m := range []Model{MOS6581, CSG8580} {
		out := render(t, m, ResampleSinc, false)
		if n := len(out); n < 47860 || n > 47900 {
			t.Errorf("%v: %d samples for 50 PAL frames at 48 kHz, want about 47881", m, n)
		}
		var sum float64
		for _, v := range out[2000:] {
			sum += float64(v) * float64(v)
		}
		rms := math.Sqrt(sum / float64(len(out)-2000))
		if rms < 500 {
			t.Errorf("%v: RMS %.1f, expected an audible sawtooth", m, rms)
		}
	}
}

// The pitch of the sawtooth: count rising zero crossings (a sawtooth has one
// per period).
func TestChipPitch(t *testing.T) {
	needChip(t)
	out := render(t, MOS6581, ResampleSinc, false)
	crossings := 0
	for i := 4801; i < len(out); i++ {
		if out[i-1] < 0 && out[i] >= 0 {
			crossings++
		}
	}
	// 440 Hz over the last 0.9 s is about 396 periods.
	if crossings < 385 || crossings > 410 {
		t.Errorf("%d rising crossings in 0.9 s, expected about 396 (440 Hz)", crossings)
	}
}

func TestChipIsDeterministic(t *testing.T) {
	needChip(t)
	a := hashOf(render(t, MOS6581, ResampleSinc, false))
	b := hashOf(render(t, MOS6581, ResampleSinc, false))
	if a != b {
		t.Errorf("two runs differ: %s %s", a, b)
	}
	if c := hashOf(render(t, CSG8580, ResampleSinc, false)); c == a {
		t.Error("6581 and 8580 gave the same samples")
	}
	checkGolden(t, "chip 6581 sinc, saw 440 Hz, 50 PAL frames", a, goldenChipHash)
}

// The golden hashes were produced on macOS arm64 and are the same on Linux
// arm64 and amd64 (checked in Docker): the build has no fused multiply-add
// and no fast-math flags. They are not checked on Windows, where the
// toolchain (llvm-mingw) has not been compared; a mismatch there is logged.
// The engine hash changed when RAM started with the VICE power-on pattern: the
// test tune now clears its counter in init, which moves its play routine. The
// new value was produced on macOS arm64 only. It changed again when the
// raster interrupt of line 0 moved a cycle later and the driver's idle loop
// polled the I flag as a running loop does (macOS arm64 only), and when the
// play routine came to be called through the KERNAL's vector at $0314. The
// engine, MUS and stereo hashes changed when the chips started to settle after
// a reset (chipSettle: the envelopes at 0, not $AA), and again when the settle
// came to run the digital part only. The engine and stereo hashes changed when
// the PSID driver came to turn the screen on ($D011 = $1B, badlines), and the
// engine hash when the driver came to idle with $01 = $37 and leave its
// handler itself.
const (
	goldenChipHash   = "d7f5459dc4dad6214d44fc54df0b8d14450324e1c88a93b7a7b1b020fe1fabe1"
	goldenEngineHash = "b3e0e355b6a04a4a693461ac753e862fd936d18e4e5dad9e18740299dbb2ece8"
)

func checkGolden(t *testing.T, what, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	if runtime.GOOS == "windows" {
		t.Logf("%s: hash %s differs from the golden one (not enforced on Windows)", what, got)
		return
	}
	t.Errorf("%s: hash %s, want %s (a new reSIDfp or other build flags change the audio: update the golden hash on purpose)", what, got, want)
}

func TestVoiceMute(t *testing.T) {
	needChip(t)
	on := render(t, MOS6581, ResampleLinear, false)
	off := render(t, MOS6581, ResampleLinear, true)
	rms := func(s []int16) float64 {
		var sum float64
		for _, v := range s[4800:] {
			sum += float64(v) * float64(v)
		}
		return math.Sqrt(sum / float64(len(s)-4800))
	}
	t.Logf("RMS: unmuted %.0f, muted %.0f", rms(on), rms(off))
	if rms(on) < 1000 || rms(off) > rms(on)/10 {
		t.Errorf("RMS unmuted %.0f, muted %.0f", rms(on), rms(off))
	}

	// A muted voice is the same as a voice whose control register is 0: the
	// gate and the waveform bits are masked, the chip keeps its own noise.
	c, err := NewChip(MOS6581)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetSampling(ClockPAL, ResampleLinear, 48000); err != nil {
		t.Fatal(err)
	}
	c.Write(0x00, 0x45)
	c.Write(0x01, 0x1D)
	c.Write(0x05, 0x00)
	c.Write(0x06, 0xF0)
	c.Write(0x18, 0x0F)
	c.Write(0x04, 0x00)
	var ref []int16
	for i := 0; i < 50; i++ {
		ref, _ = c.Clock(19656, ref)
	}
	if hashOf(ref) != hashOf(off) {
		t.Error("a muted voice differs from a voice with control register 0")
	}
}

// Unmuting a voice that was written while muted brings the tune's last
// control value back.
func TestUnmuteRestoresControl(t *testing.T) {
	needChip(t)
	c, err := NewChip(MOS6581)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetSampling(ClockPAL, ResampleLinear, 48000); err != nil {
		t.Fatal(err)
	}
	c.SetVoiceMute(0, true)
	if !c.VoiceMuted(0) || c.VoiceMuted(1) {
		t.Fatal("VoiceMuted")
	}
	toneProgram(c)
	c.SetVoiceMute(0, false)
	var out []int16
	for i := 0; i < 10; i++ {
		out, _ = c.Clock(19656, out)
	}
	peak := 0
	for _, v := range out[2400:] {
		if a := int(v); a > peak {
			peak = a
		} else if -a > peak {
			peak = -a
		}
	}
	if peak < 1000 {
		t.Errorf("peak %d after unmuting", peak)
	}
}

func TestOsc3AndEnv3(t *testing.T) {
	needChip(t)
	c, err := NewChip(MOS6581)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetSampling(ClockPAL, ResampleLinear, 48000); err != nil {
		t.Fatal(err)
	}
	// Voice 3 sawtooth at a fast pitch, instant attack.
	c.Write(0x0E, 0x00)
	c.Write(0x0F, 0x40)
	c.Write(0x13, 0x00)
	c.Write(0x14, 0xF0)
	c.Write(0x12, 0x21)
	seen := map[uint8]bool{}
	var buf []int16
	for i := 0; i < 200; i++ {
		buf, _ = c.Clock(1000, buf[:0])
		seen[c.Peek(0x1B)] = true
	}
	if len(seen) < 20 {
		t.Errorf("OSC3 took only %d different values", len(seen))
	}
	if c.Peek(0x1C) == 0 {
		t.Error("ENV3 is 0 with the gate on")
	}
}

// A reset runs the envelopes down to 0 (chipSettle): from $AA at power-on
// and from $FF, the longest release (756 steps of 9 cycles, 6804 cycles).
func TestChipSettle(t *testing.T) {
	needChip(t)
	c, err := NewChip(MOS6581)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetSampling(ClockPAL, ResampleLinear, 48000); err != nil {
		t.Fatal(err)
	}
	// ENV3 shows the counter from the first cycle on.
	if _, err := c.Clock(1, nil); err != nil {
		t.Fatal(err)
	}
	if v := c.Peek(0x1C); v != 0xAA {
		t.Errorf("ENV3 at power-on is $%02X, want $AA", v)
	}
	c.Reset()
	if v := c.Peek(0x1C); v != 0 {
		t.Errorf("ENV3 after the reset of a fresh chip is $%02X, want 0", v)
	}
	full := func() {
		t.Helper()
		c.Write(0x13, 0x00)
		c.Write(0x14, 0xF0)
		c.Write(0x12, 0x01)
		if _, err := c.Clock(5000, nil); err != nil {
			t.Fatal(err)
		}
		if v := c.Peek(0x1C); v != 0xFF {
			t.Fatalf("ENV3 after the attack is $%02X, want $FF", v)
		}
	}
	full()
	c.Reset()
	if v := c.Peek(0x1C); v != 0 {
		t.Errorf("ENV3 after a reset from $FF is $%02X, want 0", v)
	}
	// The bound is close: 6700 cycles are not enough.
	old := chipSettle
	defer func() { chipSettle = old }()
	full()
	chipSettle = 6700
	c.Reset()
	if v := c.Peek(0x1C); v == 0 {
		t.Error("ENV3 reached 0 in 6700 cycles from $FF: the bound is wrong")
	}
}

// The resamplers give a little more samples than the exact ratio (their
// period is truncated to 1/1024 cycle): a long Clock must still fit the
// buffer the wrapper reserves (pz_sid_max_samples). A fresh chip gave 10184
// samples for 216892 NTSC cycles at 48 kHz with linear interpolation, where
// the old bound was 10182, and reSIDfp wrote past the buffer.
func TestClockSampleBound(t *testing.T) {
	needChip(t)
	for _, method := range []Resample{ResampleLinear, ResampleSinc} {
		for _, clock := range []float64{ClockPAL, ClockNTSC} {
			for _, rate := range []float64{44100, 48000} {
				c, err := NewChip(MOS6581)
				if err != nil {
					t.Fatal(err)
				}
				if err := c.SetSampling(clock, method, rate); err != nil {
					t.Fatal(err)
				}
				for _, cycles := range []int{216892, 1 << 20, 19656, 1} {
					out, err := c.Clock(cycles, nil)
					if err != nil {
						t.Fatal(err)
					}
					want := float64(cycles) * rate / clock
					if n := float64(len(out)); n < want-2 || n > want*1.01+8 {
						t.Errorf("method %v, %.0f Hz, %.0f Hz, %d cycles: %d samples, %.1f by the ratio", method, clock, rate, cycles, len(out), want)
					}
				}
				c.Close()
			}
		}
	}
}

func TestClockLimits(t *testing.T) {
	needChip(t)
	c, err := NewChip(MOS6581)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Clock(100, nil); err == nil {
		t.Error("Clock before SetSampling did not fail")
	}
	if err := c.SetSampling(ClockPAL, ResampleSinc, 100); err == nil {
		t.Error("a 100 Hz rate was accepted")
	}
	if err := c.SetSampling(0, ResampleSinc, 48000); err == nil {
		t.Error("a 0 Hz clock was accepted")
	}
	if err := c.SetSampling(ClockPAL, ResampleSinc, 48000); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Clock(MaxClockCycles+1, nil); err == nil {
		t.Error("an oversize Clock was accepted")
	}
	if _, err := c.Clock(-1, nil); err == nil {
		t.Error("a negative Clock was accepted")
	}
	c.Close()
	c.Close() // twice is fine
	if _, err := c.Clock(10, nil); err == nil {
		t.Error("Clock on a closed chip did not fail")
	}
}
