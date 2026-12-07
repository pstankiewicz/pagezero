# SID core

Foundation of the SID work (spec, "Music and SID"): parse `.sid` files, run
the tune on a built-in 6502 and C64 model, make the sound with reSIDfp and send
it to the audio output. Nothing here is loaded or started at startup: a chip, an
engine, a player or an audio device exists only after the caller makes one. The
user interface (the SID panel) is described at the end, "User interface".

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
  refuses (returns -1) when `cap` may be too small for the cycles. The bound
  (`pz_sid_max_samples`) is the exact ratio plus 1 % and 8 samples: the
  resamplers step by a period truncated to 1/1024 cycle and give a little more
  (10184 samples for 216892 NTSC cycles at 48 kHz, 10180 by the ratio; the
  earlier bound of the ratio plus 2 let reSIDfp write past the buffer on such a
  long call, `TestClockSampleBound`);
- `pz_sid_clock_digital(cycles)`: runs only the oscillators and the envelope
  generators (reSIDfp's `clockDigital`), without the filter, the output or the
  sampling;
- `pz_sid_enable_filter`, `pz_sid_reset`, `pz_sid_version`.

`Chip.Reset` resets the chip and then runs its digital part for `chipSettle`
(`$2000`) cycles. reSIDfp (and reSID in VICE) powers up with the envelope
counters at `$AA` and a reset keeps them; on a C64 that has been on, and in
VICE at a tune's start, they are 0, so ENV3 starts at 0 and an attack counts up
from 0. The reset restarts the rate counter, so from `$FF` the release of the
reset reaches 0 in 756 steps of 9 cycles, 6804 cycles (`TestChipSettle` checks
the bound, and that 6700 cycles are not enough). A `Start` of the one-chip test
tune costs 168 us with the settle (0.008 ms without it; a run of the whole chip
with sinc resampling took 3.8 ms). `TestVICEOSC3` reads OSC3 and ENV3 of voice 3
through a sawtooth, triangle, pulse, noise and a gate-off release, 12 reads each,
in the engine and in VICE (reSID, `-sounddev dump` and no warp: with the dummy
device or in warp VICE does not clock its chip and the readouts stand still):
they agree on PAL and NTSC. ENV3 depends on the phase of the rate counter,
which is random on a C64; the test sets `chipSettle` to VICE's cycles since its
reset (the frame plus 2; of 0 to 8 only 2 agrees on PAL and NTSC).

The library files are not edited. `internal/sid/residfp_*.cpp` are one-line
`#include`s of the vendored `.cpp` files, so cgo compiles them in the package
without symbolic links.

## Engine

`Engine` runs one tune. `Start(song)` loads the data into RAM, resets the model
and writes a small 6502 **driver** into a free page (the one the tune names in
its header, otherwise the first page from `$0400` the tune does not touch). The
driver does what a PSID host does, as ordinary code on the model:

1. for a PSID tune, turns the screen on and sets the raster compare to line
   0 (`$D011 = $1B`, `$D012 = 0`), as libsidplayfp's psiddrv and VICE's vsid do
   for every PSID tune; then sets the interrupt source for the song: raster
   line 0 for a VBI song, CIA 1 timer A for a CIA song (the KERNAL default,
   60 Hz, unless the tune reprograms it). A PSID tune starts with timer A
   loaded with that latch but stopped, as vsid leaves it, and the driver
   starts it for a CIA song; a tune without a play address gets no source
   of its own and keeps timer A running with its interrupt, whatever the
   song's speed, as in vsid;
2. sets `$01` as libsidplayfp's `iomap` does for the init address, calls init
   with the song number minus 1 in A, sets `$01 = $37` for a PSID tune with a
   play address (as psiddrv does), enables interrupts and idles;
3. the interrupt handler is a KERNAL IRQ routine: `$0314` points at it, as
   libsidplayfp's and VICE's drivers set it before init. It sets `$01` for
   the play address, calls play, restores `$01`, acknowledges both sources
   after play (`DEC $D019`, `LDA $DC0D`, as psiddrv and vsid do; until
   December 2026 it acknowledged its own source before play, and Task-F,
   Changs_Adventure and Escape_from_the_Laundry, whose play routines read
   `$DC0D` themselves, never played) and
   pulls the registers and returns itself (`PLA TAY PLA TAX PLA RTI`, as
   psiddrv; for a while in December 2026 it left through the KERNAL's exit at
   `$EA81`, and the idle loop kept the init's `$01`: 594 tunes loaded under the
   KERNAL, Commodorella_Eduskuntaan and others, then ran into their own bytes
   at `$EA81` and jammed; `TestPSIDUnderTheKERNAL`). A tune whose init points `$0314` at its own routine
   plays through that routine and its play address is not called, as with
   those drivers. (Until December 2026 the hardware vector went straight to the
   handler; Blood_n_Guts, whose play address leads to such a routine that ends
   with RTI, jammed. The KERNAL's entry makes every play start 16 cycles
   later than then.)

Every tune keeps the KERNAL IRQ chain: the IRQ vector goes to a stub in the
fake KERNAL that saves the registers and jumps through `$0314`, BRK through
`$0316`; the NMI vector goes to SEI and a jump through `$0318` and saves
nothing, as the real one (the default routine at `$FE47` saves the registers
and acknowledges CIA 2). The stub is in the RAM under the KERNAL too, so the
chain works with the KERNAL banked out.
There is no ROM data: the stub is a few bytes of code made in
`installKernal` (`c64.go`), the rest of the KERNAL area reads as RTS, the BASIC
area reads as RAM and the character ROM is the user's image from VICE when the
ROMs were found (`ROMs.Chargen`), zeros otherwise. (It read zeros always until
Blood_n_Guts read `$DC0D` with CHAREN low and got 0 where VICE gives `$99`.)

The C64 model (`c64.go`, `cia.go`) has the processor port banking, 64 KiB of
RAM and colour RAM, CIA 1 and 2 (timers A and B, the interrupt control
register, the time of day clock, the ports read as "nothing pressed"; the
serial register is not modelled), a VIC-II with its raster interrupt
(`$D011`, `$D012`, `$D019`, `$D01A`) and its bus timing (below), and up to
15 SID chips (`MaxSIDs`) at `$D400` and the addresses of the header (`$D420` to `$DFE0`),
with the first chip mirrored every 32 bytes up to `$D7FF`. The CIAs are advanced
lazily, in exact steps between underflows.

**The processor port** (`port.go`) reads as in x64sc (VICE 3.10 `c64pla.c`,
`c64mem.c`): a line set to input reads 1 on P0-P2 and P4 (pull-ups, no
cassette button), its last driven level on P3 and 0 on P5; bits 6 and 7, which
have no line, read as inputs the charge they had when they were switched from
output to input, until it falls off. x64sc lets it fall off 350000 cycles plus a
random 0 to 70000 after the switch, so its runs differ; the model takes 385000.
Before, `$01` read `$F7` where VICE reads `$37`. `TestVICEProcessorPort` reads
`$00`/`$01` in VICE for every kind of line and measures the fall-off of each bit
at six phases of a wait loop (the static reads agree exactly, the 24 fall-offs
lie within VICE's random span of the model's).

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

### CIA interrupt timing (`cia.go`, `c64.go`)

The CIA is advanced lazily, and the interrupt line is cycle exact. Measured on
x64sc (PAL and NTSC agree):

- A timer started with a force load (CRA $11, $19) in cycle w underflows at
  `u = w + 1 + latch + 1` (start delay of one cycle); a start without it
  (CRA $01, $09, latch already in the counter) takes one cycle less, `u = w +
  latch + 1`. The two timers start independently (`delayA`, `delayB`). The ICR
  flag is visible to a bus read from `u + 1`.
- A read of a counter register does not give the counter but the value it had
  two cycles earlier (three for timer B counting the underflows of timer A),
  and the value 0 shows as the latch (the sequence of a free running timer with
  the latch 3 reads 3, 2, 1, 3, 3, 2, 1, 3). The flag is not delayed like this.
  `TestVICECIAReads` (`cia_read_probe_test.go`, 4032 bytes of reads at
  different distances from the start, for starts with and without force load,
  one-shot, timer B in all modes) agrees byte for byte. Before this the model
  was off by one or two on every counter read, and the tunes that execute the
  bytes of the counters as code (the NMI vector pointing at $DC04, JMP ($DD06))
  jammed on 14 of 16 tunes, see the HVSC scan below.
- Timer B counting the underflows of timer A counts each one in the cycle after
  it (`bCount`): its own underflow, flag and NMI come a cycle after A's. The NMI
  probe has 280 timer B rows per standard (B at 0 with the latch 0, counting a
  one-shot A); 13 differed before, by one instruction boundary, and Hava_Nagila
  took its NMI 3 cycles early after a badline.
- The line edge is `e = u + 1` for a flag. Writing the mask to enable a pending
  flag at cycle k makes the edge `k + 1`.
- The CPU polls in the second last cycle of an instruction, so the NMI is taken
  at the first instruction boundary `b >= e + 2`.
- Reading the ICR at cycle r cancels an edge with `e >= r`; disabling the mask
  at cycle k cancels edges with `e >= k + 1`. This is why a tune that does
  `BIT $DD0D` right after enabling a latch-4 timer still gets its NMI (and a
  latch-5 timer does not).
- The CIA 1 IRQ follows the same rule (`irq()` at the boundary b needs
  `b >= e + 2`), with two differences found in VICE: a read or a mask write
  that takes the line away in the last cycle of an instruction is too late (the
  IRQ still comes, the CPU polled one cycle before), and a mask cleared one
  cycle after the line went active still lets the IRQ come, but one instruction
  later. The NMI is not like that.
- A taken branch that stays in its page polls one cycle earlier (before its
  third cycle), so a line that becomes visible in its last cycle is taken only
  after the next instruction, for the NMI and the IRQ alike. The CPU says so in
  `m6502.CPU.BranchEarly`, the machine shifts the boundary by one cycle for that
  instruction (`pollEarly`). A tune that waits for a raster or timer interrupt
  in a loop closed by a branch needs this: without it 67 of 180 probes with
  branches differed from VICE (the interrupt came one instruction early), now
  none does. The skip of the wait loop wakes one cycle earlier for this reason
  (`nextIRQ`). When the VIC holds the bus in the branch's third cycle (a
  badline or sprite DMA), the poll is still before that cycle, so before the
  stall: `m6502.CPU.BranchPoll` is its cycle and `pollEarly` is the distance
  to the end of the branch (1 plus the stall). Cliffhanger_BASIC needed this:
  CIA 1's interrupt came during a 9-cycle stall of a `BEQ`, VICE took it after
  the next instruction, the model at once (writes 292 and 293 came 6 and 1
  cycles early); now all 445 writes agree in cycle. `TestVICEBranchStallIRQ`
  (`branch_stall_probe_test.go`) checks the three together: a one-shot CIA 1
  timer whose interrupt comes before, in and after a badline stall (81
  delays) while a `BNE` to itself runs at each of its three phases, 243
  interrupts per standard; the cycle of each SID write of the play routine
  agrees with x64sc on PAL and NTSC, and with the poll one cycle early but
  after the stall the probe fails in both.

`TestVICECrossNMI` and `TestVICECrossIRQ` (`nmi_probe_test.go`,
`PAGEZERO_VICE_TESTS=1`) build 765 probe programs each (latch, start and mask
order, ICR reads, instruction in flight; the screen is off and the probe waits
two frames first, or a badline stall of 43 cycles shows up in VICE now and
then) and run them on the model and on VICE; all agree for PAL and NTSC.
`TestIRQTimingRowsOfVICE` and `TestIRQAfterATakenBranch` keep rows of that as
plain expectations.
Two more rules of the ICR, found with the CPU history of VICE (`chis`, the text
monitor) on Power_at_Sea and Eternal: bit 7 of the ICR (IR) is set when an
enabled flag is set and stays set until the ICR is read, also when the mask is
cleared (`TestCIAICRBit7SurvivesMaskClear`), and an IRQ that has been active for
more than a cycle stays active when the mask is cleared, until the ICR is read
(`TestCIAIRQStaysAfterMaskClear`; the NMI is an edge, the edge is already there).
`TestNMIFromCIA2` asserts the exact boundary for every NMI of a 123-cycle
interrupt train. The distance between two NMIs can be 126 cycles rather than
123 only because an IRQ routine's instruction in flight (a 4 cycle PLA, for
example) delays the boundary by up to three cycles.

### CIA serial data register

Register `$0C` of a CIA keeps what was written and gives it back (the shift
register itself is not modelled). A tune can rely on that: "Artillery
(credits)" and "The Tuneful Eight (tune 4)" of HVSC 85 write `$40` to `$DD0C` and
end their digi interrupt with `JMP $DD0C`, so that the CPU executes an RTI out of
the chip. With a register that read 0 the jump was a BRK that entered the tune's
IRQ routine at every sample, and the music stood still (only `$D418` was written,
with a constant value, which looked like a silent tune). Tests:
`cia_sdr_test.go`.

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
  58+2n (PAL) or 59+2n (NTSC; it was 60+2n until `TestVICEColorRAM` showed the
  CPU timing and the sprite pointers of x64sc one cycle earlier), the last five
  (NTSC: four) in the next line. Spans that touch join.
- **The raster register.** `$D011`/`$D012` show the last line of the frame in
  the first cycle of line 0 (the counter goes to 0 a cycle late in x64sc; a wait
  for bit 7 of `$D011` to clear left its loop a round later in VICE). The
  compare of line 0 comes a cycle late with it: its interrupt reaches the CPU a
  cycle later than that of any other line (`TestVICERasterIRQCycle`: eight
  lines, line 0 among them, at every phase of the idle loop, PAL and NTSC).
- **The compare in every cycle.** x64sc compares the raster line with
  `$D011`/`$D012` in every cycle and sets the flag when no match becomes a match.
  So a write that makes the compare value equal to the line the raster is in
  sets the flag at once (from the cycle after the write), and a write that
  takes a match away before the line starts keeps it from being set. A VIC
  register access in cycle c sees the compare of cycle c (VICE runs the VIC's
  cycle before the CPU's access): `$D019` read in the first cycle of the
  compare line shows the flag, the cycle before does not.
  `TestVICERasterCompareWriteCycles` puts the write at each of the 13 cycles
  around a line start for seven cases (`$FE` to 5 at the start and at the end of
  line 5, 6 to `$FE`, bit 8 cleared through `$D011`, `$FE` to 0 at the start and
  end of line 0, 0 to `$FE`) and reads `$D019` after it; `TestVICERasterCompareWrite`
  lets the CPU take the interrupt. Both agree with VICE on PAL and NTSC; before,
  a compare write never interrupted.
- **Colour RAM reads** (`colorbus.go`). The high nibble of a read at
  `$D800-$DBFF` is the data bus, which in x64sc holds what the VIC fetched in the
  first half of the cycle: a sprite pointer (`$3F8+n` of the video matrix) or
  the middle byte of its data (an idle fetch without DMA), a DRAM refresh at
  `$3F00` plus a counter that is `$FF` at line 0 and counts down per refresh
  (cycles 11 to 15), the graphics fetch of the display state (character ROM,
  bitmap, ECM) in cycles 16 to 55, and `$3FFF` (`$39FF` with ECM) otherwise, in
  the VIC bank that CIA 2 selects. It is computed when a tune reads, not every
  cycle. The character ROM comes from the user's VICE (`ROMs.Chargen`,
  optional; zero without it). `TestVICEColorRAM` reads `$D800` every 25 cycles
  in seven set-ups (text, the frame end, screen off, bitmap, ECM, VIC bank 1,
  eight sprites with DMA), with the CIA 1 timer kept at each read: 0 of 1792
  samples differ on PAL and on NTSC. Before, the model gave `$F0`; the KERNAL
  keeps such a read in `$0287`, which was `$FE` after the boot and is `$0E` as in
  VICE now.
- An RSID tune starts with the screen on (`$D011 = $9B`, as the KERNAL leaves
  it), so its raster-timed code sees badlines unless it blanks the screen. A
  PSID tune starts with the VIC at rest, as in libsidplayfp and vsid (their
  reset goes straight to the driver, not through the KERNAL), and the driver
  turns the screen on (`$D011 = $1B`), so it sees badlines too. Until December
  2026 a PSID tune ran with the screen off. `TestVsidPSIDVIC` plays a tune in
  vsid (its dump sound device records the writes) and in the engine: init
  stores what it reads of `$D011`, `$D016`, `$D018`, `$D020`, `$D021`, `$D01A`,
  `$01` and `$D015` (the same in both; `$D011` reads `$1B`) and then a 13-cycle
  loop stores `$D012`: the loop stalls by 40 to 43 cycles before the same raster
  lines in both, every line `$33`, `$3B`, ... `$F3`, on PAL and NTSC. vsid's
  driver leaves CIA 1 timer A stopped for a VBI song (`$DC0E` reads 0); the
  model's ran (`$01`) until the PSID start followed vsid (see "RSID tunes with
  the real ROMs").
- The idle loop of the driver is a loop of `JMP`s. Time is skipped in whole
  passes of the loop (3 cycles), and never into a span where the VIC may hold the
  bus: there the loop runs instruction by instruction, so the stall shifts its
  phase as on the chip. A raster interrupt therefore arrives up to 2 cycles late,
  by the phase of the loop, and the spacing of the plays of a VBI tune varies by
  those 2 cycles around the exact frame length. `TestIdleSkipAgreesWith...`
  checks skipping against running the loop. A skip leaves the CPU's interrupt
  poll as the passes of the loop would (`m6502.CPU.Idle`): the CLI before the
  loop takes effect after its first pass, and a skip from right after the CLI
  had kept the old I flag, so the first interrupt came a pass (3 cycles) late
  (`TestIdleSkipTakesInterruptAsStepping`).

The raster interrupt reaches the CPU two cycles after the compare, like a CIA
interrupt (`vicAt`, `updateLines`): measured on x64sc by catching the first
instruction of the handler with an execution checkpoint and reading the raster
line and the cycle from the monitor (LIN and CYC are valid at such a stop, but
not at the stops of the store checkpoints of the register trace). For four kinds
of main loop (NOPs, `JMP *`, `LDA #0; BEQ`, three zero page instructions and a
`JMP`) and the lines 40, 100 and 200, the handler began in VICE in the cycles
9, 10 and 11 (up to 13 for the longer loop), with the same counts per cycle as
the model, which gives the cycles one higher in its numbering; before the
change it was two cycles too early. `TestRasterIRQComesTwoCyclesAfterTheCompare`
keeps the sets. Tunes that stabilise the raster (a second interrupt on the next
line, jitter removed by `LDA $D012` compares) depend on this; some of the
jams of the collection did. `goldenEngineHash` changed with it, since a play
routine now starts two cycles later.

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

### Unstable opcodes (`m6502`)

`TestVICEUnstable` (`unstable_probe_test.go`, `PAGEZERO_VICE_TESTS=1`) runs 728
cases on the model and on x64sc and compares the results, the flags, the stack
pointer and every byte of a RAM sandbox: ANE $8B (216 combinations of A, X and
the operand), LXA $AB (128), and SHA $9F and $93, SHX $9E, SHY $9C, TAS $9B and
LAS $BB (384, each with and without a page crossing and at two base addresses).
The model first differed in one place: ANE (XAA) ORs $EF into A in VICE, not
$EE as the model did (LXA does use $EE). With that changed all agree, the stores
with a page crossing (the high byte of the target is replaced by the stored
value) included. VICE has no setting for the magic constant that depends on the
chip model; the same value is used for the 6581 and the 8580.

### VICE write trace (`vice_trace_test.go`)

`TestVICEWriteTrace` and `TestVICEJam` (`PAGEZERO_VICE_TESTS=1`, one tune from
`PZ_TRACE_TUNE=<file.sid>`, slow on purpose) compare every write of a tune to
`$D400-$D41C` with x64sc. VICE gets what the player gives the CPU: the tune in
RAM, the driver page (`buildDriver`: init, then the play call or the idle loop)
and the interrupt vectors, set up through the binary monitor (memory set, then
the PC set to the driver), and one store checkpoint per register. Every hit is a
stop; the harness reads the register back, resumes, and goes on until the engine's
number of writes (plus 1000) is there. VICE runs with `-warp -sounddev dummy`.
RSID tunes run on the real KERNAL in both. The two lists are compared write by
write (register and value); the engine's list starts after the boot, and the
cycle of an engine write is shown for orientation (VICE's is not measured).
`TestVICEJam` also reports whether VICE's own CPU jammed (it does not say so in
an event: the harness looks at the opcode at the PC that VICE stops at).

- `PZ_TRACE_SONG`, `PZ_TRACE_FRAMES` (engine frames, default 600),
  `PZ_TRACE_LIST=first,count` (print the two lists side by side),
  `PZ_TRACE_PEEK=addr:len,...` (RAM of both sides and the CIA registers at the
  end), `PZ_TRACE_DEBUG` (registers of the first hits and those around the 45th).
- The limit is the round trip of a stop and a resume (a few milliseconds): a tune
  with a digi at 8 kHz or more (hundreds of writes per frame) needs a short run
  (`PZ_TRACE_FRAMES=8`), and a tune that writes nothing costs the 10 s wait for
  the first event.
- `PZ_TRACE_AUTOSTART=1`: an RSID tune loaded at `$0800` or `$0801` (BASIC tunes,
  and RSID tunes with a SYS line) is not started through the driver: the program
  is put in the RAM, BASIC's pointers (`$2D`, `$2F`, `$31`) are set to the end of
  its text, `RUN` is typed, and the 29 writes of the boot that some tunes show
  first are dropped (`alignStart`). Where the BASIC link at `$0801` is 0 there is
  no program and `RUN` does nothing: those tunes go through the driver.
- `PZ_TRACE_LOOSE=1`: a run of identical writes, or of two alternating writes,
  counts once after its fourth (`collapseLoops`), for a wait loop that goes round a
  different number of times because VICE starts the tune at another phase of its
  timers; the test logs both differences when the loose one remains.
- `PZ_TRACE_POKE=addr=value,...` (hex) sets bytes of the RAM of VICE before the
  start (a proof that a difference comes from a byte the tune reads and never
  wrote). The test logs how many writes it compared: when VICE made fewer writes
  than the engine only those are compared, and 0 means nothing was.
- VICE's RAM is not the same on every start (it has single bit flips) and the
  CIA and jiffy phases at the start are arbitrary, so a tune that reads RAM it never
  wrote, or waits for a timer in a loop that writes, can differ from run to run.
- `TestVICEWriteTraceInvented` runs invented PSID and RSID tunes
  (voices, a raster IRQ, a CIA timer IRQ, an NMI digi) as the part that is always
  checked.

#### Synced start (`vice_sync_test.go`)

An RSID tune with the ROMs is compared from the same cycle in both. x64sc runs
with `-raminitrandomchance 0` (no bit flips in the power-on RAM) and is reset
hard through the monitor; its stopwatch, zeroed at the reset, then counts the
same cycles as the model's `cpu.Cycles`. The CPU's reset sequence takes 6 cycles
before the first opcode fetch (`resetCycles`): with it the boot of the model
meets VICE's to the cycle, the first `$E5CD` at cycle 2141788 (PAL) and 2133250
(NTSC), with the same raster position, registers, CIA counters and RAM
(`TestVICEBootAgrees`). The harness runs VICE to the instruction boundary before
the engine's start (an exec checkpoint with a raster condition), steps one
instruction, checks clock, PC and registers, copies the engine's RAM and KERNAL
differences in (it logs them; more than 8 differing bytes fail), and then
compares every write with its cycle (an interrupt right after a store moves
VICE's stop by the 7 cycles of the sequence, which is accepted).
`PZ_TRACE_UNSYNCED=1` gives the old start. Tools: `PZ_TRACE_CYCLES`,
`PZ_TRACE_CHIS` (the CPU history of both around a write), `PZ_TRACE_RAMDIFF`,
`PZ_TRACE_AT=cycle` with `PZ_TRACE_STEPS=n` (single-step VICE and the engine
from a cycle and report the first instruction that differs),
`TestSkipAgreesWithStepping` (the frame runner against plain stepping on a real
tune).

A PSID tune (the stub KERNAL) is started in VICE on the engine's machine too
(`viceTracePSIDSynced`). VICE is launched with the engine's stub as its KERNAL
image and the engine's `$A000-$BFFF` as its BASIC image (temporary files; the
monitor cannot write a ROM), its reset vector pointing at `LDX #$FF; SEI` as in
the real KERNAL, so the hard reset stops at `$FCE5` at cycle 10. A sled of NOPs
runs it to the end of its first frame; there it gets the engine's RAM, colour
RAM, port, VIC registers, CIA registers and counters and CPU registers, and the
engine's cycle c is VICE's frame + c. A timer started through the monitor counts
one cycle later than the engine's (`psidStartLag`), so its counter is set one
lower. `TestVICEPSIDSyncedStart` reads the CIA 1 counters, the raster and the
port in the init and play routines of a tune and wants the same values at the
same cycles; the probes `TestVICERasterIRQCycle`, `TestVICERasterCompareWrite`,
`TestVICERasterCompareWriteCycles` and `TestVICEProcessorPort` run on it.
`stepCompare` takes an interrupt sequence of the engine with the instruction
before it, as a VICE step does.

Fixes the synced start found, each with a test:

- VIC registers read as in x64sc: `$D013`/`$D014` (light pen) and
  `$D01E`/`$D01F` (collisions) read 0 and cannot be written, `$D016` reads with
  `$C0`, `$D018` with `$01`, the colours with `$F0`, `$D02F` and up read `$FF`
  (`TestVICEVICRegisters`). Still_Floateeng counts with `DEC $D013`; it agrees
  with VICE for all 121874 writes of 200 frames, in values and cycles.
- The idle loop of the driver is only skipped while it is still the driver's
  `JMP` (`idleIntact`): tunes that write their own code over it (Bakakaj,
  Polly_Rock, My_C64, Storebror, Das_Omen, Funny_Fresh, Smooth_Wings,
  Africa_Corps, GBK-Test) ran the driver's loop instead of theirs; all nine
  agree with VICE now (28 to 186814 writes).
- The skip of the idle loop stops before a read that falls into the first held
  cycle of a stall, not only inside it (`TestIdleSkipAgreesWith...`, a sweep of
  24 timer latches). Barbie_Girl, Tie_Tycoon and Contact_Demo_tune_1 agree
  fully.
- The driver page (above, "RSID tunes with the real ROMs"), the cascaded timer B
  (above, "CIA interrupt timing"), the zero page of PSID tunes, the colour RAM
  bus, the raster register in line 0 and the NTSC sprite cycles (above).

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

### RSID tunes with the real ROMs

An RSID tune expects a machine that has booted: the KERNAL's interrupt routine,
its vectors, the screen, the jiffy clock. When `Config.ROMs` holds valid images,
an RSID tune that is not a MUS file starts on the same booted machine as a BASIC
tune: `Start` calls `bootROMs` (the boot of the previous section, with the same
boot cache), then runs the init routine of the tune from the READY state instead
of from the stand-in KERNAL. The driver page is the first free page from `$04`
up, skipping `$A0-$BF` (the BASIC ROM), as libsidplayfp does: pages `$00-$03`
belong to the tune (it was `$0334`, the cassette buffer, where Barbie_Girl,
Tie_Tycoon, Stella_2600_by_Starlight, Happy_Yummy_Bear and Hava_Nagila keep
variables at `$0392-$03A6`; VICE jammed exactly like the model with the driver
there). The VIC override of the stand-in is not applied, because the real KERNAL
has set the VIC itself.

A PSID tune runs on the machine that libsidplayfp and vsid give it (their
reset goes straight to the driver, not through the KERNAL's boot). With the
images (`psidROM`) it sees the real BASIC and KERNAL, as those players do when
they have the ROMs (First_Day_Tune reads the KERNAL at `$E893` and made other
writes on the stand-in), and nothing of a boot: the screen and the RAM under
the ROMs keep the power-on pattern, and the driver brings the handlers of
`$0314-$0319` (an IRQ that reads `$DC0D` and returns, psiddrv's `irqret`; a
BRK that returns; an NMI that reads `$DD0D` and returns, as vsid's), since
the KERNAL's defaults are its keyboard scan and BASIC's warm start. Without
the images it runs on the stand-in KERNAL. In both: `$0002-$03FF` are zero but for
`$02A6` (the PAL flag) and the vectors at `$0314-$0319`; CIA 1 as in the
driver's step 1; `$DD00` bits 6 and 7 (the serial bus, with no drive on it)
read 0 (`TestVsidCIA2PortA`). `TestVsidPSIDStart` compares `$0000-$03FF`
(less the stack and the vectors), the CIA registers, `$D011` and `$D01A` with
vsid for a VBI song, a CIA song and a tune without a play address. From
December 2026 until this change a PSID tune got the zero page, stack page and
page 2 of a machine the ROMs had booted to READY (`$FF` = `$20`, the sign of
the "BYTES FREE" number, which Prohibition reads); with zeros Prohibition still
makes the same 2177 writes as vsid in 3 s, and Marlboro (Fozzie), which was
silent with the booted zero page, makes vsid's 2820 (`TestVsidRealTunes`,
below). The x64sc harness stays the reference for RSID and BASIC tunes.

`sidplay` loads the images for every tune it plays that is not a MUS file (`deps.LoadROMs`, from the
user's VICE). If they are not there, the error is ignored and the tune runs on the
stand-in KERNAL (`installKernal`), which has the entries and the IRQ and NMI tails
that tunes are known to use. The tests with the real ROMs are opt-in as above.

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
was not run here. `goldenEngineHash` changed once more with the two cycles of the
raster interrupt (see VIC-II bus timing) and once more when the RAM started with the
power-on pattern of x64sc (the test tune now clears its counter in `init`, which
moves its play routine); both were made on macOS arm64 only, the release images
were not run again. `goldenEngineHash` and `goldenStereoHash` changed again
when a PSID tune's chips started with the volume at 15 (the tone tune; the
stereo tune's second chip, which plays nothing, now has the volume step of a
6581); `goldenChipHash` and `goldenMUSHash` did not. `goldenEngineHash`
changed once more when the driver acknowledged after play (the play call
comes 6 cycles earlier).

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
  IRQ one cycle later (the register read is modelled), the 64-cycle 6567R56A,
  anything drawn (the display state is only used for the colour RAM bus); the sprite rule 7a (MxYE cleared in cycle 15). Badlines and sprite DMA
  match VICE in the cross test; other cases are from the description only.
- PlaySID's sample registers (`$D41D` and up) are not emulated, and no tune that
  needs more than the write mode of "special I/O" is known.
- MUS: the numbers behind the effects and a few decodings are our interpretation
  (above); a MUS tune is not bit-exact with Compute!'s player.
- The CIA serial register and ports, the VIC's drawing, the SID reads of the
  paddles.
- The SFX editor, music in the project and music debugging (another branch).
- Drag and drop of files onto the window: Gio 0.10 has no event for it, so
  tunes are opened through File > Open, the explorer, the recent list, the
  command palette (quick open) and the HVSC browser.

## User interface

The SID panel is a panel under the editor (View > SID, `sid.toggle`), with three
tabs: the player, the HVSC browser and the keyboard. It lives in
`internal/ui/sid_*.go`; the logic that needs no window is in `internal/sidplay`
(`Session`, `Keyboard`), `internal/hvsc` (index, search, STIL, Songlengths) and
`internal/sidregs` (register decoding, note names, note tables, piano layout);
`sid.Player.WriteSID`, `sid.SilentTune`, `sid.ModelsFor` and `sid.IsPAL` are the
small additions to the engine for them.

**Cost when unused.** `sidUI` is zero values until a tune is opened or a tab is
shown: no session, chip, engine, audio device, goroutine, timer or frame request.
Startup, RAM and idle CPU are those of the window without it (bench). While a
tune plays the panel asks for a frame 30 times a second when it is shown and once
a second when it is hidden (to notice the end of the song); stopped, it asks for
none. Stop closes the audio output and drops the engine, so a stopped player holds
no chip. Hiding the panel does not stop a tune; it does stop the keyboard and let
go of the HVSC index.

**Player tab.** File > Open, the explorer and the recent list open a `.sid` or
`.mus` here (a MUS file takes a `.str` file of the same name beside it as its
second, stereo file) and start it. The header shows title, author, released,
format and version, SID model per chip (with the override), clock, number of SIDs
and their addresses, songs, speed, load, init and play addresses, the BASIC, MUS
and PlaySID flags, the warnings of the parser and a warning when the file needs
an FM OPL chip (not emulated). Controls: play and pause, stop, previous and next
song (a song that ends goes on to the next one when Next is on, else the player
stops), a seek bar (click, drag, Left and Right: 5 s, with Shift 30 s; a seek runs
the song silently from the start, so a late position takes time), a loop of a
fragment (A and B take the position now, Loop turns it on; with no fragment it
loops the whole song), the clock (Auto, PAL, NTSC) and the SID model (Auto, 6581,
8580) for every chip (a change restarts the player at the same place), the chip
shown (`<` and `>`), a mute button for each of its three voices, its panning (L, C,
R, or the tune's own) and Mono (every chip into both channels). The length of the
song is the table of a version 5 file, else the entry of Songlengths.md5 when the
HVSC folder is set (looked up by the MD5 of the file, and by the older "classic"
hash of the data, addresses, song count and speeds; the real HVSC uses the first,
see below), else unknown (the song then does not end). The
registers of the shown chip are decoded: frequency with the note name, cents and
Hz, pulse width, waveform, gate, sync, ring and test, ADSR with the envelope times,
filter cutoff, resonance, routing and mode, volume, OSC3 and ENV3, and the 25
registers in hex. The oscilloscope shows the three voices of the shown chip, one
scale for all, before the filter and the volume. The player keeps the last
100 ms of every voice of the chips that have the scope on (`Player.ScopeHistory`,
a ring filled by the player goroutine; nothing is kept while the scope is off),
and each voice is drawn from a rising crossing of its middle level over a whole
number of periods, at most four (`sidregs.ScopeSpan`: the period is the median
distance of the crossings, a crossing needs the wave to have been an eighth of
its height below the middle, and silence, noise and a period over half the
history are drawn untriggered), so a held note stands still and a low note shows
whole periods. The scope tap is on only while the panel is shown on this tab with
this chip on screen and a tune plays (`Session.SetScope`). When the right part is
too narrow for the registers and the scope together (under about 75 characters
beyond the left column) a button switches between them.

**HVSC tab.** The folder is the user setting `[sid] hvsc_path` (settings file
only; a project cannot name it). The button "Choose folder" writes it with the
system dialog. With no folder the tab explains how to set it; nothing is
downloaded. The folder may be the one with `DOCUMENTS` and `MUSICIANS`, or its
parent (the archive unpacks to `C64Music`). The first time the tab is shown a
worker indexes the tree (`hvsc.Load`: `.sid` and `.mus` files, the title, author
and released text from each header; symbolic links are not followed; capped at
300000 tunes, 24 levels and 200000 folders; cancelled when the panel is hidden or
the folder changes) and the index is cached in the user cache folder
(`hvsc-<hash of the folder>.idx`), valid while the modification time of every
folder of the collection is what it was. The cache is read as untrusted data.
Search is one linear pass: every word of the query must be in the path, title,
author or released text, ignoring case and diacritics (Latin-1 and Latin
Extended-A letters, so "Lukasz" finds "Łukasz"). The list shows up to 5000
matches. Enter or a double click plays; the detail shows the title, author,
released, the song lengths from Songlengths.md5 and the STIL comments (a
subtune's marked `#n`). STIL.txt and Songlengths.md5 (`DOCUMENTS/`) are read in a
second worker the first time a tune is opened or the tab is shown; both parsers
are one pass, skip what they do not understand and are capped (lines 4 KiB, 64 MiB
per file, 200000 STIL entries and 500000 lengths) and fuzzed. Hiding the panel
lets go of the index and the STIL; the lengths stay.

**Keyboard tab.** The keys Z S X D C V G B H N J M , L . ; / (lower row, with the
row above them for the sharps) and Q 2 W 3 E R 5 T 6 Y 7 U I 9 O 0 P (an octave
higher) play notes; Up and Down change the octave (C-0 to C-6 for the lower
row's C). The frequency comes from the PAL or NTSC table of the chip's clock
(`sidregs.FreqFor`; A-4 is 440 Hz). Three voices play, taking a free voice
first, else the oldest. A stolen voice is still gated, and the envelope only
restarts on a rising gate that the chip has seen low, so it gets the hard restart
of trackers: the gate goes off with sustain 0 and release 0 at once (the level
falls to zero in 6 ms), and one frame (20 ms) later the new pitch, the pulse
width, the envelope and the gate on are written (`Player.WriteSIDAfter`: a write
that waits whole frames after the writes before it; `CancelWrites` takes back a
restart whose key was let go in between). The writes of one action (a key
down, a key up, a change of the sound) go to the player as one batch
(`Player.WriteSIDs`), so the goroutine that plays applies them between the
same two frames: written one by one, a note could be split over two frames,
and the frame between them played a half-written voice (it showed as a flaky
`TestKeyboardWritesTheRegisters`, which saw the frequency without the
control and envelope registers; `TestWriteSIDsIsOneBatch`). The TEST-bit variant was not used: it
needs the oscillator reset too, which would click. The sound is set on the screen: waveform bits and ring
and sync, pulse width, the four envelope values, the filter (routing of the three
voices, LP, BP, HP, cutoff, resonance) and the volume; these are written to
registers `$D400-$D418` of a silent tune on a live engine (`Player.WriteSID`,
applied between frames), and the registers as the engine has them and the last
writes are shown. The engine and the audio start with the first key (a tune that
plays in the player is stopped), pause 3 seconds after the last key is let go
(the next key resumes), and stop when the tab is left or the panel is hidden; the
notes are released when the panel loses the keys. PAL or NTSC and 6581 or 8580 restart the engine.

**Height.** A bar of 5 dp at the top of the panel is a splitter: drag it, or
focus it with Tab and press Up and Down (a row; with Shift four rows). The
height is kept in the session file (`sid_panel_height`, in dp, 100 to 4000)
like the other splits and limited to 80 % of the column and at least six rows.
Zoom still gives the panel the whole column.

**Keyboard access.** The panel takes the keys when it is focused (View > SID,
a click, or opening a tune). Tab and Shift+Tab move over every control (tabs,
buttons, bars, the list), Space or Enter activates, Left and Right change a bar,
Up and Down move in the list, Escape hides the panel and gives the keys back to the
editor. In the HVSC search field Escape and the arrow keys leave the field. The
commands `sid.toggle`, `sid.playPause`, `sid.stop`, `sid.hvsc` and `sid.keyboard`
are in the palette and the View > SID menu and can be given keys in `keymap.toml`.

**Error messages.** The packages keep English error texts (for logs and tests)
but give every error a sentinel that the interface can match: `sid.ErrNotSID`,
`ErrMalformed` (a `*sid.FormatError` carries a `sid.Message`: an ID and its
values), `ErrUnsupported`, `ErrNoSong`, `ErrNotStarted`, `ErrNoRoom`,
`ErrFrameLimit`, `ErrPosition`, `ErrBadLoop`, `ErrNoBASICROM`, `ErrBASICStart`,
`*JamError`, `ErrNoChip`; `sidplay.ErrNoTune`, `ErrTooLarge`, `ErrOutput`;
`hvsc.ErrNoFolder`, `ErrNotFolder`, `ErrBadPath`. The parser's warnings are also
kept as messages (`Tune.WarningMsgs`). `sid.ErrorText` and `sid.MessageText`
turn them into text in the language of the interface (`sid_err_*` and
`sid_m_*` in the locale files); the panel adds the file system errors and the
HVSC ones (`sid_hv_err_*`). A test reads the source of the package and fails when
a parser message has no ID, no text in a language, or the Polish text is the
English one. A message the panel does not know is shown as the English text.

**Tests.** `internal/ui/sid_test.go` drives the panel headless with a fake audio
output and synthetic tunes (the HVSC tests build a fake tree and its documents;
no real tune or HVSC file is in the repository): nothing at startup, throttling,
real mouse clicks and keyboard focus, scope only for the chip on screen,
the keyboard tab, the HVSC index with its cache, cancellation, search and
playback, and the missing folder. `internal/hvsc` tests the index, the cache
(also cut and corrupted files), the search, the caps and the two parsers, with
Go fuzz tests (`go test -fuzz FuzzParseSTIL ./internal/hvsc`, also
`FuzzParseSonglengths`, `FuzzParseLength`, `FuzzFoldAndSearch`). Screenshots of
every tab with synthetic data: `PZ_SHOTS=<dir> go test -run TestSIDScreenshots
./internal/ui`.

**Checked against the real HVSC 85** (the complete archive from hvsc.c64.org,
June 2026, 61157 tunes, 18898 STIL entries; read in a scratch folder, nothing of
it is in the repository). `PZ_HVSC_REAL=<C64Music> go test -run TestRealHVSC
./internal/hvsc` and `go test -run TestRealHVSCPlayback ./internal/sid` repeat
the check on a copy of the collection (both skip without the variable).

- `DOCUMENTS/Songlengths.md5` is keyed by the MD5 of the whole file, as the
  "Songlengths.faq" in HVSC says (only this new format has been in HVSC since
  #71). All 61157 tunes are found by the whole-file hash, the number of lengths
  equals the number of songs for every one, and each hash line equals the MD5 of
  the file named in the comment above it. The classic hash is no longer needed by
  HVSC itself; it stays for older databases from other sources. The file has CRLF
  line ends; lengths are `m:ss` or `m:ss.mmm`.
- `DOCUMENTS/STIL.txt` is CRLF and Latin-1 text with a few Windows-1252
  characters, and its keywords are right-aligned to eight columns, so `NAME:` has
  three spaces before it (the first version of the parser took two and lost
  these entries; it also showed the Latin-1 bytes as damaged text). Now all 18898
  entries (248 of folders) and 50991 fields are read, and every file path in it is
  a tune of the index.
- Index: 61157 tunes in 6.0 s from a cold walk (it was 10.6 to 14.9 s with one
  reader; the headers of a folder are read by 8 workers), 16 to 41 ms from the
  cache (5.5 MiB file), 7 MiB of heap, no cap reached
  (the caps are 300000 tunes, 24 levels). Search over all tunes takes 7 to 9 ms.
- Playback: 53 tunes, chosen evenly in classes by their header (PSID, RSID, 2SID,
  3SID, BASIC with the ROM images of a Homebrew VICE, CIA speed, NTSC), were run
  for 6 s of tune time each at the engine, at 0.3 to 1.3 s of real time (4 to 20
  times faster than real time; 3 SID tunes are the slowest). HVSC 85 has no
  4-chip tune, no MUS file and no tune with the PlaySID flag, so those stay
  tested with synthetic data only. The check found a bug: the NMI entry of the
  fake KERNAL saved the registers before jumping through `$0318`, so a tune's own
  NMI routine (a digi, for example) that saves what it uses and ends with RTI
  returned to the wrong place. The entry is now the real one (SEI, JMP ($0318));
  the default routine saves the registers and acknowledges CIA 2.
- `MUSICIANS/L/LMan/Deep_Kiss.sid` (RSID) jammed at `$EA3A` in frame 43. Cause:
  the model took the CIA 2 NMI at instruction granularity and lost it when
  `BIT $DD0D` read the ICR before the lazy CIA sync had raised the line (see
  "CIA interrupt timing" below). Fixed; it plays now.
- Every tune, default song, 3 s of tune time (`PZ_HVSC_REAL=<C64Music>
  PZ_HVSC_ALL=1 go test -run TestRealHVSCAll -timeout 0 ./internal/sid`; 7 workers
  on 8 cores, about 4 hours; `PZ_HVSC_LIST` plays a list of paths, `PZ_HVSC_REPORT`
  writes the findings, `PZ_HVSC_ROMS=1` gives every tune the ROM images). First
  run, 61157 tunes: no error, no panic, no frame limit, 60987 played to the end;
  170 jams, 167 with an unstable undocumented opcode, 655 with a constant level
  after the first second. Two engine causes were found in the findings and fixed:
  - the serial data register of the CIA read 0 (see "CIA serial data register"):
    "Artillery (credits)", "The Tuneful Eight (tune 4)" and others played nothing;
  - the fake KERNAL had nothing at `$EA7B`, where the tail of the real IRQ routine
    is: more than 150 RSID tunes (one player, `$9FD0` init, `$CBxx` handler) leave
    their IRQ handler with `JMP $EA7B`; the zeros there were BRKs that climbed the
    stack until the CPU jammed on `$01xx`. The stub has the three bytes of the scan
    (NOPs), the read of the ICR and the exit.
  The 866 tunes that had any finding were played again with both fixes (the others
  cannot be touched by them): 16 jams, 363 constant level, 42 unstable opcodes.
- Second run of all 61157 tunes, with the CIA counter reads and start delays of
  `TestVICECIAReads` (see "CIA interrupt timing"; 77 minutes with 6 workers, ROMs
  for every tune): no error, no panic, 15 jams, 355 constant level, 49 unstable
  opcodes. The 16 jams of the first rerun:
  - 14 were the model's CIA: a counter read gave the counter of the current cycle
    instead of two cycles ago, and a timer started without a force load counted one
    cycle late. The tunes that execute the bytes of the counters (the NMI vector
    pointing at `$DC04`, `JMP ($DD06)`, a branch on `CPY $DC06`) ran into data.
    Boys_without_Dicks_Unite, Clawfinger, Night_Falls_over_Amygdala, Turska,
    Im_Telling_Ya, Boing_Boom_Tschak, Channels, Concert_Logo_Commofalco,
    Dedication, Synthmeld, Fanta_in_Space and Flat_Beat_25_Years_Flat_Eric play
    now and agree with VICE write for write (`TestVICEJam`: 5000 to 24000 writes
    each, `PZ_TRACE_FRAMES=40`; Fanta and Flat_Beat start through `RUN`,
    `PZ_TRACE_AUTOSTART=1`); Still_Floateeng agrees for 4689 writes, then one
    value of `$D40F` differs (`$00` and `$FF`) and the rest follows the same
    path. HBFS plays; with `RUN` it agrees for 1827 writes and then differs in one
    bit of `$D412` (`$10`, VICE `$11`); it is not the unstable opcode (see the
    third run below).
  - Street_Gang is a tune bug: VICE jams at `$3E3A` too, after the same 48 writes
    (`knownTuneBugs`).
  - Power_at_Sea did not jam, but it was not right: the first 48 writes agreed
    with VICE, then VICE ran the NMI routine of a digi (`$5777`, writes `$D418`
    with samples) that the model did not. Fixed in the third run (below).
  - The cost of the fix: 7 tunes that played before jam now, and VICE jams at
    `$0008` for all seven (the interrupt routine returns by RTI into the zero
    page): Might_tune_1, Evil_Garden_ingame_1-2 and 3-6, Amiga_Works_II parts 1 to
    4 (`knownTuneBugs`; VICE makes 2 to 96 writes before the jam, the
    model 99 to 109, so the last instructions before the jam differ a little).
    Six more jam on the model (Hava_Nagila, Barbie_Girl, Stella_2600_by_Starlight,
    Tie_Tycoon, Happy_Yummy_Bear, Contact_Demo_tune_1), and VICE does not play them
    either: the trace has one write, the `$D418` of the KERNAL's reset (the tune
    ends in a reset or a return to BASIC in VICE), but the failure is not the same
    one, and they are not in `knownTuneBugs`. They played with the old start delay.
  - 355 have a constant level after the first second (it was 363; 18 of those play
    now, 10 are new): 103 write no voice or filter register (volume only, or
    nothing), 121 write 1 to 48 voice registers (the setup), 131 keep writing
    voices with the level still constant (a pause, a silent subtune, or a volume at
    0); 105 of the 355 are BASIC tunes. 36 of them (12 of each kind, no BASIC) were
    compared with VICE (`TestVICEJam`, 300 frames): 26 agree for every write the
    model makes (so VICE is silent in the same way), 5 cannot be compared (an RSID
    tune with no BASIC stub, VICE does not start it: Bakakaj, Polly_Rock, My_C64,
    Vicious_SID_part_2, Storebror), 5 differ: Song_Writer-Follow_Me (write 2075;
    agrees when the model's RAM starts with the x64sc power-on pattern, see below),
    Song_Writer-Life (1853), Eternal (1, VICE plays voices, the model idles in
    `JMP $2012` with its NMI in the first stage), Prohibition (14) and Lucifer (7,
    first play call; both PSID: the VICE RAM is not zero). Only the first two
    kinds of finding are silent for sure; the five are not understood.
  - The RAM of the model was zero at this point; the third run below has the
    x64sc power-on pattern.
  - 49 execute an unstable undocumented opcode (it was 42; 7 are new), whose
    result on a real chip depends on analog state. They were compared with x64sc,
    see "Unstable opcodes" below.
  - "Happy Birthday (BASIC)" is silent for the first 55 s on purpose: the BASIC
    program copies the character set with a FOR loop (about 17000 cycles per round,
    2048 rounds) and shows "HANG ON WHILE I SET UP", then plays for 25.2 s; the
    HVSC length of the tune is 0:25.
- Third run of all 61157 tunes (47 minutes with 6 workers, ROMs for every tune),
  after the changes below: no error, no panic, 7 jams (Street_Gang, a tune bug,
  and the 6 listed under "Known issues"), 350 constant level, 50 unstable opcodes
  (HBFS, Hitech, GBK-Test, Das_Omen, Funny_Fresh, Smooth_Wings, Africa_Corps and the
  43 of before). What changed:
  - The RAM starts with the x64sc power-on pattern for every tune, PSID too. A dump
    of the whole RAM of a booted VICE (`MemoryGet` of bank
    1) agrees with it everywhere the KERNAL has not written, except for single bit
    flips (about one byte in 117, different on every start of VICE, not
    modelled): runs of four `$FF` and four `$00` bytes, `$FF` at `$4000-$4001`
    and `$00` at `$4002-$4005`, the whole pattern inverted in the blocks of 16 KB
    at `$0000` and `$8000`. Without ROMs the stub boot also does what the real
    KERNAL boot does to the RAM: RAMTAS clears `$02-$FF` and `$0200-$03FF`, and the
    screen is filled with spaces. Effect on the tunes that read RAM they never
    wrote: Lucifer now agrees with VICE for 1542 writes (it was write 7);
    Song_Writer-Follow_Me and Song_Writer-Life get further (write 2075 to 6155, 1853
    to 4357, see "Known issues"); Prohibition goes from write 7 to 14, and with
    `PZ_TRACE_POKE=ff=0` (the zero page `$FF` that the booted BASIC leaves at `$20`)
    it agrees with VICE for 8800 writes, so what is left is a byte of the booted
    KERNAL's zero page that the stub does not have, not the model. The 7 tunes that
    jammed at `$0008` (VICE jams there too, `knownTuneBugs`) no longer jam in the
    model: their RTI goes into RAM that holds the pattern, which runs on as
    garbage instead of jamming. VICE makes 42 to 104 writes before its jam (it is
    different on every run, the RAM flips), the model agrees with every one of them
    (`TestVICEJam`).
  - Power_at_Sea (found with the CPU history of VICE, `chis` through the text
    monitor, from the setup of CIA 2): in the NMI routine the tune writes `$7F` to
    `$DD0D` and reads `$DD0D` back to see whether the interrupt is its own; bit 7
    of that read (IR) is still set in VICE, the model had cleared it with the mask.
    IR stays set until the ICR is read. Power_at_Sea agrees with VICE for 7987
    writes (`TestCIAICRBit7SurvivesMaskClear`).
  - Eternal (same method): the tune leaves the KERNAL's timer interrupt pending
    behind SEI, clears the mask, and takes the interrupt at its CLI; VICE keeps the
    IRQ line active when the mask is cleared more than a cycle after the line went
    active (until the ICR is read), the model dropped it, so the tune's frame
    routine never ran and its NMI chain stayed in its first stage
    (`TestCIAIRQStaysAfterMaskClear`; `TestVICECrossIRQ`, `TestVICECrossNMI` and
    `TestVICECIAReads` still agree with VICE). Eternal plays now (48377 writes),
    see "Known issues" for where it differs from VICE.
  - The VICE harness (`PZ_TRACE_LOOSE=1`: a wait loop that goes round a different
    number of times counts once; `PZ_TRACE_POKE=addr=value`: bytes of the VICE RAM
    before the start; the test logs how many writes it compared).
- VICE comparisons of the third run (`TestVICEJam`, x64sc):
  - Power_at_Sea 7987 writes, Lucifer 1542, Vicious_SID_part_2 44782: agree.
  - 12 BASIC constant-level tunes (every 9th of the 105, through `RUN`): 7 agree
    for every write both make (25 to 89 writes: Arrival_of_the_Queen_of_Sheba,
    Jingle_Bells, Boccia, Lead_De-tuned, Taking_Steps, Fibich_Poem, Hackers_Rap),
    5 are not compared (VICE makes no write in the time of the test:
    El-Shaddai, Teddys_Song, Medley, Ragtime, Trucking_USA).
  - The RSID tunes with no BASIC stub (Bakakaj, Polly_Rock, My_C64, Storebror) and
    Das_Omen, Funny_Fresh, Smooth_Wings, Africa_Corps cannot be compared: started
    like the engine starts them (the driver, `PC` set through the monitor after
    the KERNAL boot) VICE makes no write, or one, or jams at an address of the
    tune's own (Polly_Rock `$202C`, My_C64 `$1E3C`, Storebror `$0408`), while the
    model plays 28 to 186814 writes. The start of VICE is the open question, not
    the model.
  - Unstable opcodes: HBFS differs at write 1827 in bit 0 of `$D412` (`$10`, VICE
    `$11`; the next one `$00` and `$01`), but the writes are `STA`, `SAX` and `STX`
    at `$003C-$0042` of a zero page routine that loads an operand which the tune
    copied from `$D8`, not an unstable opcode; GBK-Test and Hitech cannot be
    compared (VICE jams at `$0340` and writes a different value of `$D418` at write
    10); the four `$8B` tunes cannot be compared (above).
- Known issues of the third run, and what the synced start (section "Synced
  start") showed (`TestVICEJam`, x64sc, values and cycles of every write):
  - Hava_Nagila, Barbie_Girl, Stella_2600_by_Starlight, Tie_Tycoon,
    Happy_Yummy_Bear and Contact_Demo_tune_1 jammed: the driver was in the
    cassette buffer, where they keep variables (VICE jammed the same way with
    the driver there). With the driver from page `$04` up all six play;
    Barbie_Girl (3638 writes), Tie_Tycoon (3691), Contact_Demo_tune_1 (39737),
    Stella (3028), Happy_Yummy_Bear (3029) and Hava_Nagila (4204, after the
    timer B fix) agree with VICE. None is a tune bug.
  - Song_Writer-Follow_Me (50580 writes over 200 frames) and Song_Writer-Life
    (15625) agree: the difference was the start phase.
  - Eternal (Deathlok, NTSC RSID) agrees for all 2346 writes of 40 frames: the
    difference at write 16 was the arbitrary start of VICE.
  - Still_Floateeng agrees for 121874 writes (the `DEC $D013` read).
  - Prohibition agrees for 22545 writes (300 frames), with the booted zero page
    and also with VICE's `$FF` poked to 0: the earlier difference at write 14 no
    longer comes, and the tune does not read `$FF` in that time.
  - HBFS agrees for all 4226 writes VICE made in a 10-frame run (it differed
    at write 1827 before); Hitech agrees for 2218 writes of 20 frames (it
    differed at write 10). Neither needed a change of its own: the synced start
    and the fixes above. (A 60-frame Hitech run and a 100-frame one ended in a
    timeout of the monitor connection while the collection scan loaded the
    machine, with no differing write.)
  - Constant-level tunes that were not compared with VICE: 93 of the 105 BASIC
    tunes (12 were sampled, 5 of those without a result); the 4 RSID tunes with
    no BASIC stub are compared now (above).
- Fourth run of all 61157 tunes (63 minutes with 6 workers, `PZ_HVSC_ROMS=1`, so
  PSID tunes get the booted zero page and every tune the colour RAM bus, the
  cascaded timer B, the raster register of line 0 and the NTSC sprite cycles):
  no error, no panic, 61155 played to the end of 3 s, 954 used stable
  undocumented opcodes, 43 unstable, 367 with a constant level after the first
  second. 2 jams:
  - Street_Gang (`knownTuneBugs`, as before);
  - Blood_n_Guts (Haard_Lars, PSID), new: it jams at `$7AF2` in frame 1 after
    89 writes, through a `BRK` at `$BE71` (the power-on RAM above its data). It
    did not jam with a zero page of zeros; with the booted zero page it takes
    another path. VICE does not jam in the same time (1089 writes), but VICE
    and the model differ from write 44 with either zero page. Resolved after
    the run, with the synced PSID start: the differences were the model's
    (the raster interrupt of line 0, the idle skip's interrupt poll, the
    processor port, the character ROM reads, the compare in every cycle); with
    those fixed, VICE on the engine's machine jammed exactly as the model, at
    `$3531` after 149 writes, while VICE's own player (`vsid`) plays the tune.
    The cause was the driver: the tune's init points `$0314` at its own IRQ
    routine, and its play address leads into that routine, which ends with
    RTI; called with JSR it returned into the driver's code. With the handler
    on `$0314` (above, "Engine") the model and VICE agree for all 6886 writes
    of 1500 frames, in values and cycles.
  - The 7 tunes that VICE jams on at `$0008` play on (as in the third run).
- Fifth run of all 61157 tunes (59 minutes with 6 workers, `PZ_HVSC_ROMS=1`),
  with the PSID driver as libsidplayfp's (play through `$0314`, the screen on,
  `$01 = $37` while idle, its own exit from the handler), the chips settled
  after the reset and the branch poll before a stall: `TestRealHVSCAll` passes.
  No jam, no error, no panic, all 61157 played to the end of 3 s, 954 used
  stable undocumented opcodes, 43 unstable, 367 with a constant level after
  the first second (the numbers of the fourth run, less its 2 jams).
  - Blood_n_Guts plays (above).
  - Street_Gang no longer jams in 3 s, and x64sc on the engine's machine does
    not either: all 6349 writes of 300 frames agree in values and cycles
    (with the VIC at rest and the old driver both jammed at `$3E3A`). Its
    `knownTuneBugs` entry was removed.
  - A first pass of this run, before the driver's `$01` and exit were fixed,
    had 594 jams (tunes under the KERNAL, see "Engine"); with the fix all 594
    play, and Commodorella_Eduskuntaan agrees with x64sc in all 7450 writes of
    300 frames.
- Sixth run of all 61157 tunes (72 minutes with 6 workers, `PZ_HVSC_ROMS=1`),
  with the PSID start as vsid's (zero low RAM, CIA 1 timer A stopped for a
  VBI song, no serial bus): `TestRealHVSCAll` passes. No jam, no error, no
  panic, all 61157 played to the end of 3 s, 954 used stable undocumented
  opcodes, 43 unstable, 339 with a constant level after the first second
  (367 before). 28 PSID tunes that were constant play now, none went the
  other way: Marlboro and 8 more of Fozzie, 3 of ELA, 7 Megazine tunes
  (Rage, Widding_Roy_Johan, Scroll), 2 of Dokken, 1 of Drumtex, Kostaja,
  Tango_Ballet, A_Fistful_of_Bucks, Urban_Spaceman, Lonely_Fly and
  Pro_Mountain_Bike_Simulator. In the fifth run all but the last made 3 to
  26 writes in 3 s, on a zero page they did not expect.
  - `TestVsidRealTunes` (opt-in, `PZ_VSID_TUNES`) compares the register and
    value of every write of a tune's first 150 frames with vsid. Of the 339
    constant tunes, 131 are PSID tunes for one chip (the first count, 138,
    took in 7 tunes for two chips, whose writes vsid's dump does not tell
    apart): 119 made the same writes as vsid, Prohibition (2177) and
    Marlboro (2820) among them. After the fixes below 124 agree in every
    write and count, and the other 7 are explained.
  - 34 of the 131 never write the volume register in 3 s (Amiga,
    Circus_Charlie, Spy_vs_Spy_III, Explorer, Buddha, Super_Deal and others,
    most with the same writes as vsid). vsid's driver writes `$D418 = $0F`
    before init, and libsidplayfp resets every chip with the volume at 15
    (`c64sid::reset`, `reSIDfpEmu::reset`), so they play there; the engine's
    chips started at volume 0 and they were silent. Now `Start` writes `$0F`
    to `$18` of every chip of a PSID tune (not MUS) with the reset, which
    takes no cycle of the driver, so write traces and cycles stay as they
    were: all 34 have a changing level in the scan, and 28 make vsid's
    writes (the other 6 are among those below).
  - 12 differed. `TestVsidInitState` (opt-in, `PZ_VSID_STATE`) stops vsid
    at init (or at `PZ_VSID_STOPAT`) through its binary monitor and compares
    the 64 KiB of RAM with the engine's; `TestVsidRealTunesOnVsidRAM` plays
    a tune on vsid's RAM. The causes:
    - First_Day_Tune read the KERNAL (`$E893`): the real ROMs for PSID
      (above). It agrees now.
    - Task-F, Changs_Adventure and Escape_from_the_Laundry read `$DC0D` in
      play: the acknowledge after play (above). They agree now.
    - Mysterious_Mountain reads `$D404` after writing `$D401`, which gives
      the bus value: the engine's reSIDfp gave it, the harness's stand-in
      chip gave 0. The harness forwards every read to reSIDfp now; it
      agrees.
    - Lucifer, Anomaly, Arrivo_v1, El_Joe, Elia and Guerra read RAM they
      never wrote. They agree with vsid on vsid's RAM. vsid's power-on
      pattern is `$80` bytes of `$FF`, then `$80` of `$00`; the engine's is
      libsidplayfp's (`SystemRAMBank::reset`: `00 00 FF FF FF FF 00 00`,
      inverted every `$4000`, which is also x64sc's), checked byte for
      byte. The two reference players differ here; the engine keeps
      libsidplayfp's.
    - Man_from_N-10 makes no write in vsid: vsid puts its driver right
      after the tune, at `$2200`, and the tune's variables at `$2220-$2221`
      overwrite it. libsidplayfp puts its driver at `$0400`, as the engine
      does, and the tune plays.
- Seventh run of all 61157 tunes (93 minutes with 6 workers on a loaded
  machine, `PZ_HVSC_ROMS=1`), with the volume at 15, the real ROMs for PSID
  and the acknowledge after play: `TestRealHVSCAll` passes. No jam, no
  error, no panic, all 61157 played to the end of 3 s, 954 used stable
  undocumented opcodes, 43 unstable, 302 with a constant level after the
  first second (339 in the sixth run). 37 tunes left the constant class (the
  34 that never set the volume, Task-F, Changs_Adventure and
  Escape_from_the_Laundry) and none entered it.
- NTSC tunes with sprite DMA: of the 3097 NTSC tunes, one enables sprites in
  its first 3 s, Cliffhanger_BASIC (Hilty_James). Through `RUN` it agrees with
  VICE for 31 writes, including the sprite set-up; write 32 is a frequency that
  the BASIC program computes from `PEEK(54299)` (`$D41B`, the output of voice
  3), which the harness's stand-in chip did not give as reSID does. With
  `PZ_TRACE_REALCHIP=1` the harness reads OSC3 and ENV3 from reSIDfp, VICE runs
  its reSID (see `TestVICEOSC3`) and the chip settles to VICE's cycles since
  its reset: all 445 writes of 600 frames agree in value and in cycle (after
  the fix of the branch poll in a stall, see the interrupt poll above). The
  NTSC sprite timing rests on
  `TestVICEColorRAM` (8 sprites with DMA, the CIA timer at every sample, 0 of
  1792 differ).
- The harness starts VICE with `-raminitrandomchance 0` for the unsynced (PSID)
  start too, so its power-on RAM is the model's.
