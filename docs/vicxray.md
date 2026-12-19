# Frame X-ray: a cycle-by-cycle VIC-II model

VICE's binary monitor can stop the machine and read memory, but it cannot
say what the chip did in each cycle. To show a frame cycle by cycle,
PageZero runs the program on its own timing model: the built-in 6502 core
(`internal/m6502`) plus a model of the VIC-II bus timing in
`internal/vicii`. This document says what the model is, where its numbers
come from, what it checks itself against, and what it leaves out.

It is a model, not VICE. Anything it shows is the answer of a small
emulator that knows only bus timing. Nothing in it is the output of the
real machine, and the user interface says so.

## Sources

- Christian Bauer, "The MOS 6567/6569 video controller (VIC-II) and its
  application in the Commodore 64" (2024-09-29 edition,
  https://www.cebix.net/VIC-Article.txt). Sections 2.4.3 (bus and cycles),
  3.4 to 3.14 (display state, bad lines, sprites, border unit, raster IRQ,
  tricks). All cycle numbers below follow it unless stated.
- Measurements on VICE 3.x (`x64sc`, the cycle-exact core) through the
  tests in `internal/vicii/vice_test.go`. They run on request only (see
  Tests) and are the reason for the two deviations from the article.
- The MOS 6510 behaviour already in `internal/m6502`: an interrupt is
  polled in the second last cycle of an instruction, and a taken branch to
  the same page polls one cycle earlier.

No code was copied from another emulator. The tables are written from the
documented rules.

## Numbering

Cycles are numbered from 1 inside a line, as in the article: cycle 1 is the
one that holds the access to sprite 3 at the end of the previous
raster line on PAL. Line 0 is the first line of the frame. An absolute
cycle count (`Chip.Tick` returns one `Cycle` per tick) starts at cycle 1 of
line 0 of frame 0, so the first cycle of frame f is `f*CyclesPerFrame+1`.

- PAL (6569): 63 cycles x 312 lines = 19656 cycles per frame, 985248 Hz.
- NTSC (6567R8): 65 cycles x 263 lines = 17095 cycles per frame, 1022727 Hz.
- Not modelled: 6567R56A (64 cycles, 262 lines), 6572/6573 (PAL-N, PAL-M).

## What a cycle contains

For each cycle the chip reports (`vicii.Cycle`):

- line, X cycle, raster counter (the register value, with the line-0 quirk);
- what the VIC does in phase 1 and phase 2 (`Access`: idle, refresh, g, c,
  p, s, or "holding" while sprite data is read);
- BA and AEC;
- the display state (idle or display), VC, VCBASE, RC;
- flags: bad line, main border flip-flop, vertical border flip-flop, raster
  interrupt flag set, IRQ line low, sprite DMA mask.

The bus owner in a cycle is derived from these: the VIC owns phase 1 always
and phase 2 when AEC is low (a c- or s-access); the CPU owns phase 2 when
AEC is high; the CPU is stalled when it wants to read while BA is low.

## Rules implemented

- **BA and AEC.** BA is low three cycles before the first VIC phase-2
  access of a run, and for the whole run. AEC is low in a cycle when BA has
  been low for the three cycles before. The 6510 stops on a read while BA
  is low; writes continue (at most three in a row, which follows from the
  3-cycle lead and is checked by a test that no write falls in an AEC cycle).
- **Bad line.** DEN seen at raster $30 (the latch is set while the line
  counter is $30), line in $30 to $F7, and the low three bits of the line
  equal YSCROLL. The condition is evaluated in every cycle, so a YSCROLL
  write in the middle of a line makes the line a bad line from the next
  cycle on ("DMA delay"). BA is low in cycles 12 to 54, c-accesses are in
  15 to 54 (phase 2), g-accesses in 16 to 55 (phase 1), the refresh
  accesses in 11 to 15 take the five RAM refresh counters. A CPU doing
  only reads gets 20 of 63 cycles on a bad line on PAL; 43 are stalled
  (40 c-accesses + 3 lead).
- **Display and idle state, VC, VCBASE, RC.** Rules 3.7.2: idle to display
  on the bad line condition; display to idle in cycle 58 when RC is 7 and
  the line is not a bad line; VC loaded from VCBASE in cycle 14, VCBASE
  updated from VC in cycle 58, RC cleared on a bad line.
- **Sprites.** Eight sprites. DMA for sprite n starts when the sprite is
  enabled and its Y matches the low 8 bits of the line (checked in cycles
  55 and 56 of the line), and runs for 21 lines. The p-access of sprite n is
  in `SpriteP0 + 2n` (counting around the end of the line), the two
  s-accesses follow, BA is low from three cycles before the p-access to
  the end of the s-accesses (5 cycles for one sprite, 2 more for each
  further neighbour: `3+2k` for k neighbours in a row, 19 for all eight).
  Expansion flip-flop and MC/MCBASE as in 3.8.1. `SpriteP0` is 58 on PAL
  (so sprites 3 to 7 fall into cycles 1 to 10 of the next line).
- **Border unit.** Main and vertical border flip-flops, CSEL and RSEL
  compares as in 3.9, but see "Deviations" for the cycle that the compare
  happens in. The vertical flip-flop is compared in the last cycle of the
  line (63 PAL, 65 NTSC), which is what makes the top and bottom border
  tricks work.
- **Raster interrupt.** The raster counter and the compare register set
  the flag in cycle 1 of the line, in cycle 2 on line 0 (3.12). The flag is
  set once per value of RASTER: writing the compare register again to the
  value that already fired does not fire again until the counter leaves it.
  The IRQ line is low while a flag and its enable bit are set; the CPU
  sees the line at the end of the cycle in which it went low. Reading
  `$D012` gives the raster counter and writing it sets the compare value
  (so `inc $d012` changes the compare line and `dec $d012` is a mistake).
- **Registers.** `Chip.Write` takes effect at the next tick, which is what
  "a register written in cycle N is seen by the chip in cycle N+1" needs.
  `SetPower` loads `$D011=$1B`, `$D016=$C8`, `$D018=$14`, `$D020=$0E`,
  `$D021=$06`. Colour registers are kept so that the user interface can show
  the border colour, but no pixel is ever drawn.

## The machine around the chip

`vicii.Machine` implements `m6502.Bus`:

- 64 KB RAM; the processor port at `$00/$01` banks I/O in and out; no ROM
  images (the repository never contains ROM data, and the model does not
  load them from VICE either).
- Chip registers at `$D000-$D3FF`; the writes are recorded with the cycle.
  CIA2, SID and colour RAM are plain read/write memory.
- A minimal CIA1 at `$DC00`: timers A and B counting system cycles with
  latch, force load, one-shot, ICR with its one-cycle line delay, the port
  registers reading "nothing pressed". Not modelled: TOD, the serial
  register, timer B counting timer A underflows, the SDR, the port B timer
  outputs, and CIA2 (so no NMI at all).
- A stub KERNAL: the IRQ vector at `$FFFE` leads to a short handler that
  acknowledges CIA1 and returns; BRK and NMI vectors are present and
  point to a return. The system IRQ comes from CIA1 timer A with the
  latch values `$4025` (PAL) and `$4295` (NTSC), as the KERNAL sets it up,
  so the period is right; the stub handler is much shorter than the ROM
  one, so the cycles a real IRQ would spend in the ROM are not shown.
  `Options.NoSystemIRQ` leaves the timer off.
- `LoadPRG`: loads a PRG and starts it, reading a BASIC `SYS` line at
  `$0801` for the start address, or taking an explicit one. The stack
  holds a return address into a wait loop.

The CPU is the same `m6502` core as the rest of the IDE. The model hooks
the bus: a read in a cycle with BA low advances the chip until BA is high
and counts the stall; `RunTo` and `RunFrames` run whole frames and record
`Recording`: per cycle the VIC state, who owned the bus, the CPU access
(address, data, instruction), per instruction `InstrRec` and per register
write `RegAccess`.

## Deviations from the article, and why

1. **Border compare cycles shifted by one.** Bauer's X coordinates for the
   border compares (right edge at X=$14F or $15F, left at $18/$1F...)
   assume the border unit acts one cycle (8 pixels) later than the plain
   X counter; he notes that in 3.9. The model uses cycles 56 (right,
   CSEL=0) and 57 (right, CSEL=1), 17 (left, CSEL=1) and 18 (left,
   CSEL=0), and the vertical compare in the last cycle. VICE screenshots
   of a program that writes `$D016` in cycles 54 to 57 and 16 to 18 match
   (see below).
2. **NTSC sprite fetch at cycle 59.** The article's NTSC table starts the
   sprite 0 p-access in cycle 60. Measuring BA stalls under real VICE with
   seven sprite masks gives cycle 59 for every mask. The same value is in
   `internal/sid`, which already lines up with VICE. The model uses 59.

## Tests

Everything that needs only the model is in the normal `go test`:

- cycles per line and frame, the walk of a whole frame (`facts_test.go`);
- the bad line stall: cycles 12 to 54, 43 stalls, 20 CPU cycles, 25 bad
  lines per frame, none with DEN off, no write in an AEC cycle;
- sprite stall counts `3+2k` for 1 to 8 neighbours on PAL and NTSC, and
  DMA on lines Y to Y+20;
- the raster flag in cycle 1 (cycle 2 on line 0), once per frame;
- the raster IRQ latency range of a `jmp *` loop;
- the stable raster (the double IRQ technique) giving one start position and
  a wrong delay giving jitter, on both variants;
- the open side border shapes and the open bottom border;
- the DMA delay stall;
- the CIA1 system IRQ period and the PRG loader.

The comparison with real VICE is gated, because it needs the emulator and
takes a few minutes:

```
PAGEZERO_VICE_TESTS=1 go test ./internal/vicii -run VICE -v
```

It needs `x64sc` on the PATH and runs it with `-sounddev dummy`. A probe
program (BASIC stub, stabilised with the double IRQ, eight trials with a
varying delay so that jitter is covered) writes its measurements into RAM,
and the test reads them over the binary monitor and compares them cycle for
cycle with the model running the same program. Compared, on PAL and NTSC,
with all trials agreeing:

- bad line stall (`$DC04` timer differences across the stall);
- sprite DMA with masks `$FF $01 $04 $05 $18 $81 $24`;
- change time of `$D012` and set time of the `$D019` raster flag;
- the DMA delay by a mid-line YSCROLL write;
- the border shape of seven lines with `$D016` written in cycles 54 to 57
  and 16 to 18, read from `DisplayGet` screenshots (opens, closes, left and
  right width).

Because every probe goes through the stabilised double IRQ, the interrupt
latency and the first-IRQ entry cycles are checked as well.

## Not modelled

- Pixels and sprite collisions, light pen, and the data values read
  (c-data and g-data are not fetched, and the CPU does not see `$FF` from
  a late BA).
- The late-BA corner cases: sprite crunch, a sprite DMA enabled in the cycle
  before the check, the "idle-state c-access" quirk, and the bad line
  condition in the first cycles of the line.
- The NTSC vertical-compare cycle: assumed to be the last cycle (65) like on
  PAL, not measured.
- NMI, CIA2, TOD, SID, the real KERNAL and BASIC. A program that depends on
  the ROM or on a system NMI will not run the same.
- The 6567R56A, other board revisions, and the grey-dot and other
  analogue effects.
- Disk, tape, cartridges. The model is given a PRG.

A program that calls ROM routines (the real KERNAL or BASIC) lands in the
stub and does not do what it would do on a machine. The model does not
detect that; the view's empty state and the manual say so.

## The Frame X-ray view

The view (`internal/ui/xray.go`, `xray_panel.go`) is a bottom panel like the
Flow view. It builds the program the way the Flow view does (the built-in
assembler's result for the entry source, else the last build's program file
and debug information), runs it with `vicii.Record` on a goroutine (progress
in tenths of a percent, cancel through a context), keeps the one recorded
frame, and draws the grid from `vicii.Frame` (the owner of each cycle,
`Frame.Stats`). The source of an instruction comes from the assembler's items
or from `debuginfo.LineAt`. The colours are theme tokens (`Hue.Green`,
`Hue.Cyan`, `Hue.Orange`, `Hue.Purple`, `Hue.Grey`); they are not
contrast-checked as fills in every theme, and no state is carried by colour
alone (the side list, the status line and the hover text say it in words).
The view shows the frame number counted from the start of the program (the
first frame shown is frame 2, because the first frames are start-up).
