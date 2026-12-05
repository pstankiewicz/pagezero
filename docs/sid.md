# SID core

Foundation of the SID work (spec, "Music and SID"): parse `.sid` files, run
the tune on a built-in 6502 and C64 model, make the sound with reSIDfp and send
it to the audio output. No user interface yet. Nothing here is loaded or started
at startup: a chip, an engine, a player or an audio device exists only after the
caller makes one.

## Packages

| Package | What it is |
| --- | --- |
| `internal/m6502` (`cpu.go`) | Cycle-counted NMOS 6502/6510, all 256 opcodes. Every cycle is a bus access (dummy reads, the dummy write of read-modify-write), so a device sees a write in the right cycle of an instruction. |
| `internal/sid` | `Chip` (reSIDfp), the PSID/RSID and MUS parsers, `Engine` and `Player`. |
| `internal/vicerom` | Finds the C64 ROM images (character, BASIC, KERNAL) in the user's VICE installation. |
| `internal/audio` | `Device`: miniaudio output and a ring buffer in C. |
| `third_party/` | Vendored libresidfp and miniaudio, see `third_party/README.md`. |

Without cgo (`CGO_ENABLED=0`) everything builds and vets: `sid.NewChip`
returns `ErrNoChip`, `audio.New` returns `ErrUnavailable`, and the tests that
need them skip. The parser, the CPU, the C64 model, the engine and the player
logic are pure Go and are tested with a recording chip and a fake output.

## The C interface over reSIDfp (`internal/sid/pzsid.h`)

One `pz_sid` is one chip. `extern "C"`, no exception crosses it, failures are 0
or negative.

- `pz_sid_create(model)`, `pz_sid_destroy`, `pz_sid_set_model` (6581 or 8580);
- `pz_sid_set_sampling(clock_hz, method, rate_hz)`: method is linear
  interpolation, sinc or none (one sample per cycle); the clock is 985248
  (PAL) or 1022727 (NTSC);
- `pz_sid_write(reg, v)`, `pz_sid_read`, `pz_sid_peek` (register `$1B` is
  OSC3 and `$1C` is ENV3, the readable outputs of voice 3);
- `pz_sid_set_voice_mute(voice, mute)`: reSIDfp has no mute, so the wrapper
  clears the gate and waveform bits of the control register writes of a muted
  voice (the technique of libsidplayfp) and re-writes the control register when
  the mute changes;
- `pz_sid_clock(cycles, buf, cap)`: runs the chip and writes the samples; it
  refuses (returns -1) when `cap` may be too small for the cycles;
- `pz_sid_enable_filter`, `pz_sid_reset`, `pz_sid_version`.

The library files are not edited. `internal/sid/residfp_*.cpp` are one-line
`#include`s of the vendored `.cpp` files, so cgo compiles them in the package
without symbolic links.

## Engine

`Engine` runs one tune. `Start(song)` loads the data into RAM, resets the model
and writes a small 6502 **driver** into a free page (the one the tune names in
its header, otherwise the first page from `$0400` the tune does not touch). The
driver does what a PSID host does, as ordinary code on the model:

1. sets the interrupt source for the song: raster line 0 for a VBI song, CIA 1
   timer A for a CIA song (the KERNAL default, 60 Hz, unless the tune
   reprograms it);
2. sets `$01` as libsidplayfp's `iomap` does for the init address, calls init
   with the song number minus 1 in A, enables interrupts and idles;
3. the interrupt handler (the hardware IRQ vector points at it) acknowledges
   the source, sets `$01` for the play address and calls play.

A tune with play address 0 and every RSID tune keep the KERNAL IRQ chain: the
IRQ vector goes to a stub in the fake KERNAL that saves the registers and
jumps through `$0314`, the NMI vector through `$0318`, BRK through `$0316`.
There is no ROM data: the stub is a few bytes of code made in
`installKernal` (`c64.go`), the rest of the KERNAL area reads as RTS, the BASIC
area reads as RAM and the character ROM as zeros.

The C64 model (`c64.go`, `cia.go`) has the processor port banking, 64 KiB of
RAM and colour RAM, CIA 1 and 2 (timers A and B, the interrupt control
register, the time of day clock, the ports read as "nothing pressed"; the
serial register is not modelled), a VIC-II with its raster interrupt
(`$D011`, `$D012`, `$D019`, `$D01A`) and its bus timing (below), and up to
15 SID chips (`MaxSIDs`) at `$D400` and the addresses of the header (`$D420` to `$DFE0`),
with the first chip mirrored every 32 bytes up to `$D7FF`. The CIAs are advanced
lazily, in exact steps between underflows.

**Timing.** The CPU cycle counter is the clock of everything. Before every SID
access the chip is run to that cycle (`Chip.Clock`), then written, so the chip
sees each write at the cycle of the instruction. A frame is 19656 PAL or 17095
NTSC cycles; `RunFrame` runs one and returns the mono audio of it (sinc
resampled, 48 kHz by default). When the CPU sits in the driver's idle loop time
is skipped to the next possible interrupt (a multiple of 3 cycles, the length of
the loop's JMP, so the interrupt latency is as on the chip); a tune costs host
time only for the code it really runs. Chips are mixed by saturating sum.

### CIA time of day clocks (`tod.go`)

Each CIA has its TOD clock: BCD tenths, seconds, minutes and hours with AM/PM,
counting the pulses of the TOD pin. The pin is fed at 50 Hz (PAL) or 60 Hz
(NTSC) and pulse k arrives at cycle `ceil(k * clock / mains)`, in integers, so the
clock is exact over any span; bit 7 of control register A says whether 5 or 6
pulses make a tenth, and a wrong setting runs fast or slow as on the chip.
Modelled: the latch on reading the hours (released by reading the tenths), the
halt on writing the hours (released by writing the tenths), writes to the alarm
with bit 7 of control register B, the alarm flag (ICR bit 2) and its interrupt,
and the 12 AM/PM write quirk. At power on the clock reads 01:00:00.0 and is
stopped. A CIA timer also takes one cycle to start (`cia.go`); VICE agrees to the
cycle (`vice_cross_test.go`).

### VIC-II bus timing (`vic.go`)

The VIC holds the CPU as the real one does, from the description of the chip
by Christian Bauer (sections 3.5, 3.6.3, 3.8.1):

- **Badlines.** A line from `$30` to `$F7` whose low three bits equal YSCROLL, when
  DEN was set in line `$30`, holds BA low from cycle 12. A CPU read in cycles 12
  to 54 waits and happens in cycle 55; writes go on for the first three cycles.
  43 cycles are lost, 20 of 63 (PAL) are left. A YSCROLL write inside the line
  that makes it a badline holds the CPU from the next cycle.
- **Sprite DMA.** The DMA of a sprite starts when it is enabled and its Y matches
  the line (checked in cycles 55 and 56), runs for 21 lines (42 with Y
  expansion) and takes 2 cycles with BA low 3 cycles before: sprite n in cycles
  58+2n (PAL) or 60+2n (NTSC), the last five in the next line. Spans that touch
  join.
- An RSID tune starts with the screen on (`$D011 = $1B`), so its raster-timed
  code sees badlines unless it blanks the screen; a PSID tune runs with the VIC
  at rest.
- The idle loop of the driver is a loop of `JMP`s. Time is skipped in whole
  passes of the loop (3 cycles), and never into a span where the VIC may hold the
  bus: there the loop runs instruction by instruction, so the stall shifts its
  phase as on the chip. A raster interrupt therefore arrives up to 2 cycles late,
  by the phase of the loop, and the spacing of the plays of a VBI tune varies by
  those 2 cycles around the exact frame length. `TestIdleSkipAgreesWith...`
  checks skipping against running the loop.

The model was compared with VICE 3.10 (`PAGEZERO_VICE_TESTS=1 go test
./internal/sid -run VICECross`, about 6 minutes): the same program runs in both
and the CIA timer, which counts every cycle, tells how long a delay took with the
CPU held. 20 variants on PAL and on NTSC give the same timer to the cycle: the
screen off, two badlines, each of the 8 sprites alone, pairs and groups of
sprites, all eight, Y expansion on all or some, eight sprites at different
lines, sprites on badlines. The program waits for a raster line with a 9-cycle
loop, so where it starts in the line depends on when VICE booted; the test picks
for each variant a delay whose end is clear of every edge of a stall for all nine
phases (an end exactly at the start of a span made a first run of the test
disagree by one span, depending on the phase, not on the model).

### PlaySID special I/O

A PSID tune that asks for the PlaySID environment (header flag bit 1), or has
its init or play routine in `$D000-$DFFF`, runs with `$01 = $34` (RAM only, the
I/O hidden) as `iomap` says. In that mode, as in PlaySID, a write to a SID
register still reaches the chip and also goes to the RAM below. Reads stay RAM.
This is our reading of PlaySID's "special I/O"; no tune that needs more is known.

### BASIC tunes (`basic.go`)

An RSID tune with the BASIC flag is a BASIC program loaded at `$0801`. BASIC V2
is in two ROM chips (SYS and the maths functions are in the KERNAL chip), so the
engine needs the user's BASIC and KERNAL images, read from VICE with
`sid.LoadROMs(exe)` and passed in `Config.ROMs`; without them `NewEngine`
returns `ErrNoBASICROM` (`sid.ErrorText` gives the message in English or Polish).
`Start` resets the machine, lets the real KERNAL boot to READY (2.2 million
cycles, about 40 ms of host time; the SID is not clocked), runs to the next frame
boundary, loads the program as LOAD does, types RUN and begins frame 0. The song
number minus one is in `$030C`, which SYS loads into the accumulator; this is
what the HVSC SID file format document says ("If the C64 BASIC flag is set, the
value at $030C MUST be set with the song number to be played (0x00 for song 1)",
section "For RSID Files").

The boot is done once per pair of ROM images and video standard
(`bootcache.go`): the machine at READY (RAM, colour RAM, port, CIAs, VIC state,
CPU, and the writes the boot made to the SID, which was not clocked) is kept
in a small shared cache, and every later `Start` (a new song, a seek, a loop,
another engine) copies it back. A start takes about 0.6 ms instead of 40 to 110
ms. Tests compare the machine after a restored start with a fresh boot, field by
field, and the register writes and audio of the 60 frames after it, with
synthetic images and with the real ROMs.

While the program sits at READY the CPU runs the KERNAL's wait for a key
(`waitloop.go`). The loop is found by watching the CPU after the boot, not by an
address: the first address reached twice with the same registers, the same cycle
count between the visits, no changed byte of RAM and no I/O access (the
machine counts both). A pass is skipped only when the last pass was identical;
whole passes are skipped up to the first cycle an interrupt can be requested
or the VIC may hold the bus and the rest runs for real, so the interrupts come at
the same cycles as when the loop is run (tests compare the two, with synthetic
images and with the real ROMs). A BASIC tune at READY costs next to nothing.
Tests with the real ROMs are opt-in
(`PAGEZERO_VICE_TESTS=1`, `x64sc` on the path); the others use synthetic images.

### MUS files (`mus.go`)

`ParseMUS(mus, str)` reads Compute!'s Sidplayer files (and a second file for
the stereo tune, SID at `$D500`); a PSID file with the MUS flag works too. The
player is our own, in Go, written from the published description of the file
format (no 6502 code, no third-party binary: the original routine is
Compute! Publications' code with no licence PageZero could rely on, so it is not
used, nor is any disassembly or the copy in libsidplayfp). It runs once per jiffy
(CIA 1 timer A at 60 Hz) and writes the SID registers through the engine.
Implemented: every command of the format description. Notes (whole to 64th,
dotted, double dotted, tied), rests, tempo, volume and its bump, ADSR, waveform,
pulse width, sweep and vibrato, sync, ring, filter (mode, resonance, routing,
cutoff, sweep, auto filter), transpose, relative transpose, detune, vibrato,
portamento, repeats, phrases, point release, hold, voice 3 off, the modulation
group (LFO and its rate, source LFO/OSC3/ENV3, destination frequency/pulse
width/cutoff, scale, max), P&V and the jiffy clock (JIF, which changes the period
of the player). The utility jiffies, the flag, AUX and the measure number have no
sound; `Engine.MUSStatus` gives their values to the program that plays the file.

The description gives the bit layout and a word or two of meaning, but no rates,
depths or scales, and two commands (BMP and 3-O) share their bits. So the numbers
and these decodings are our interpretation, listed in the comment at the top
of `mus.go`: vibrato and sweep rates, the modulation scale (frequency 1/8192 per
unit, pulse width 4, cutoff 1/4), the LFO phase step (RUP forwards, RDN
backwards), the JIF timer layout, auto filter as twice the note number plus the
value, 3-O as the option high nibble 2, and the defaults (pulse wave, sustain 15,
tempo `$80`). A MUS tune is therefore not bit-exact with Compute!'s player.

## Oscilloscope (`scope.go`)

reSIDfp does not expose the voices, so the vendored copy has a small patch, the
voice tap (`third_party/README.md`, `third_party/patches/`; GPL-2.0-or-later,
listed in `THIRD_PARTY_NOTICES.md` as a modification). While the tap is on for a
SID, the filter adds the three voice values it computes for every cycle anyway to
running sums, and the chip stores their mean next to every audio sample it makes.
So a scope block has exactly the length of the audio of the frame
(`Engine.Scope()`, `Player.Scope()`; `SetScope(mask)`, bit i is SID i).

- **What it shows:** the voice as the mixer receives it (waveform times
  envelope with the chip's DAC nonlinearities), **before the filter and the master
  volume**, with the level of silence removed, at the sample rate of the engine. A
  voice muted for the audio is silent in the scope too (the mute works on the
  chip's registers).
- **Exact at any time:** the tap reads the running chip; nothing is copied or
  replayed. Switched on mid-song it gives the same samples as one that was on from
  the start, except the first sample, which is a mean over part of its cycles.
- **Cost:** detached, one pointer test per cycle inside the library and nothing
  in the engine (no chips, no calls); the golden hashes did not change. Attached,
  about 5 to 25 % more than a frame (`BenchmarkEngineFrameScope` against
  `BenchmarkEngineFrame`, noisy on a loaded machine; the three-extra-chips design
  this replaced cost six times a frame). Seeking runs with the tap off.
- **Tests:** the audio hash is unchanged with the scope on; a late attach equals an
  early one; each voice follows the solo render of that voice (correlation of 0.99
  or better at the best shift of the resampler's delay, 8580 with no filter); the
  voices sum to the mix; detached means no calls to the chip.

## SID file format version 5 (`psid5.go`)

`Parse` reads versions 1 to 5 of the HVSC SID file format document. Version 5:
up to 15 SID chips with addresses generated from `multiSidConfig` and
`sidAddressConfigStart` (7 configurations, steps past `$D7E0` go on at `$DE00`
plus the rest of the step, a count the configuration cannot fit is rejected, as
is a SID in `$DF00-$DFFF` when the FM OPL flag is set); the SID model of bits
4-5 for every chip (bits 6-9 are the panning, not the models of chips 2 and 3);
the panning layout and mode (`Tune.PanLayout`, `PanMode`, `Pans()`); variable
length NUL-terminated Windows-1252 name, author and released strings with the
fallback to three fixed fields; the embedded song length table
(`Tune.SongLengths`, cut off the payload; an invalid table is ignored with a
warning); the FM OPL flag (`Tune.FMOPL`: the chip is not emulated, the flag is
only reported). Reserved flag bits and a count of 1 with other multi-SID fields
give warnings. The engine, the mutes, the pans and the scope work on all 15
chips (`Player.ScopeAll`, scope masks are 16 bits now); 15 chips cost 15 times
the chip emulation of one.

## Stereo (`stereo.go`)

`Config.Channels = 2` makes `RunFrame` return interleaved left and right
samples; the `Player` takes a stereo `Output` then (the target of the ring is
counted in samples of all channels). Each chip is placed left, centre or right
(`SetPan`, `Player.SetPan`, live). The default is what the file asks for: the
panning layout and mode of a version 5 header (`PanLayout`, all 240 entries of
the document's tables are in the tests), and for older files the "standard"
layout (one chip centre, otherwise left and right alternating from the left).
A centre chip is at full level on both
channels when every chip is centred (a one-chip tune is as loud as in mono) and 3
dB down when others are panned. `SetFoldDown` (or a mono engine) mixes every chip
into both channels at full level, the same samples as mono. The scope is mono.

## Golden hashes

`goldenChipHash`, `goldenEngineHash`, `goldenMUSHash` and `goldenStereoHash`
were made on macOS arm64 (same build rules as before: no FMA, no fast-math).
`goldenEngineHash` changed in this branch because the idle loop is now skipped in
whole passes (see above). After the engine changes of this branch (including the voice tap patch)
`go test ./internal/sid ./internal/m6502 ./internal/audio ./internal/vicerom` was
run in the release images `pagezero-release-arm64` (native) and
`pagezero-release-amd64` (emulated) with Go 1.27.4: all four golden hashes
match the macOS ones, so the cross-architecture stability is as before. Windows
was not run here.

, the 32 registers as last written and OSC3/ENV3.
`SeekFrame` restarts the song and runs it silently to a frame. A JAM opcode
ends the run with a `JamError`.

## Player and audio

`Player` runs an `Engine` in a goroutine in real time and feeds an `Output`.
The goroutine keeps the output about 20 ms ahead (`DefaultBufferMs`); the
audio device has a buffer of 30 ms in 3 periods of its own; the whole delay is
within 20 to 40 ms. The goroutine exists only while the player plays: `Pause`
ends it and pauses the output (the device stays open), `Stop` ends it and
closes the device. Mute, seek and the loop of a fragment (`SetLoop`) are
requests the goroutine applies between frames, so they are safe from the UI
thread. A loop jump re-runs the song silently to the loop start; a loop that
starts late in the song makes a pause at each wrap.

`audio.Device` holds the ring buffer in C. The miniaudio callback only reads it
(C11 atomics, one writer and one reader) and never calls Go, so a garbage
collection pause cannot stall the sound; when the ring runs dry it plays silence
and counts an underrun. The device is opened by `Start` and closed by `Stop`;
while it is stopped no audio thread runs. miniaudio is compiled with only the
backends PageZero needs (WASAPI, Core Audio, PulseAudio, ALSA, null) and without
decoding, encoding and the engine; the system libraries are loaded with
`dlopen` or `LoadLibrary` when a device opens.

Tests never open a real device: they use `audio.BackendNull` (a real callback
thread, no hardware) or a fake `Output`. The real output is played only by
`PAGEZERO_AUDIO_TESTS=1 go test -p 1 ./internal/audio ./internal/sid -run Real` (one at a time: two devices at once starve each other).

## Not done

- The scope shows the voices before the filter; the post-filter solo sound of one
  voice is not available (it needed extra chips).
- VIC: the DMA delay tricks (only the YSCROLL-write case is modelled), line 0's
  IRQ one cycle later, the 64-cycle 6567R56A, the display state and anything
  drawn; the sprite rule 7a (MxYE cleared in cycle 15). Badlines and sprite DMA
  match VICE in the cross test; other cases are from the description only.
- PlaySID's sample registers (`$D41D` and up) are not emulated, and no tune that
  needs more than the write mode of "special I/O" is known.
- MUS: the numbers behind the effects and a few decodings are our interpretation
  (above); a MUS tune is not bit-exact with Compute!'s player.
- The CIA serial register and ports, the VIC's drawing, the SID reads of the
  paddles.
- The player panel, the HVSC browser (Songlengths, STIL), the SFX editor.
