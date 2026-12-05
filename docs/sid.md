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
| `internal/sid` | `Chip` (reSIDfp), the PSID/RSID parser, `Engine` and `Player`. |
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
register, the ports read as "nothing pressed"; the time of day clock and the
serial register are not modelled), a VIC-II that knows only its raster
interrupt (`$D011`, `$D012`, `$D019`, `$D01A`; no badline stalls) and up to
three SID chips at `$D400`, the addresses of the header (`$D420` to `$DFE0`),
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

`Snapshot` returns, per chip, the 32 registers as last written and OSC3/ENV3.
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

- The per-voice oscilloscope: the engine gives the register snapshot and
  OSC3/ENV3; reSIDfp does not expose the other voices. The plan is three more
  chips that each keep one voice (the mute mask), run only while a scope is on.
- PlaySID's `$34` "special I/O" mode, the TOD clocks, VIC badline stalls and
  sprite DMA, BASIC-flag RSID tunes (they need the BASIC ROM), Compute!'s MUS
  files (rejected with `ErrUnsupported`).
- The player panel, the HVSC browser (Songlengths, STIL), the SFX editor.
