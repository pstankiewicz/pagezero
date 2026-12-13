# Profiler and raster timeline

Two tools of the debug dock (tabs "Profiler" and "Raster timeline"), both
working on a running debug session (F5). The raster timeline runs only when
asked. VICE's profiler is the exception: it is started with every debug
session (on a VICE that has one), because it costs the emulation nothing
measurable (0.1 % in `TestRealHeatLayers`) and then the Profiler tab and the
Heat map's exact execution layer cover the whole run. There is one profiler
run per session, shared: the Profiler tab's Restart (the Start command, while
counting) and the Heat map's Reset counts are the same action and clear both.
Stop shows the result and switches `prof` off; the Heat map's exact layer then
starts it again the next time it is shown.

- Debug menu and palette: Profile (Resets the Counts), Stop Profiling and Show Result, Show
  Profile So Far, Clear Profile, Copy Profile as CSV, Capture Raster Timeline,
  Cancel Raster Timeline. No default keys.
- The code is `internal/profiler` (parsers, attribution, timeline),
  `internal/debugger/profile.go` (the session methods), `internal/ide/profile.go`
  (background runs and state), `internal/ui/profile.go` (the tabs and the heat
  map) and `internal/editor/view/heat.go` (the gutter).

## What VICE 3.10 offers (measured with x64sc 3.10)

1. **`prof` of the text monitor** (VICE 3.8 and later) counts every CPU cycle of
   the running program, per function and per instruction. **The binary monitor
   cannot drive it**: it has no command that runs a monitor command. The text
   monitor (`-remotemonitor`, 127.0.0.1 only) is the one the debugger already
   starts for the stopwatch and the history, so it is used.
2. **The binary monitor has a CPU history command** (0x86) in 3.10: the last N
   instructions, oldest first, with the cycle counter at the start of each and
   the PC and registers before it. This is not in the manual of the earlier
   versions. The size is the resource `MonitorChisLines` (8192 by default;
   the IDE raises it to 10240, which always covers a frame: 9828 two-cycle
   instructions are one PAL frame). Changing it empties the history.

## Profiler: method and why

The profiler uses `prof` (item 1): it is exact (every cycle, no sampling error,
no bias), costs the program nothing while it runs, and gives per-instruction
cycles and execution counts, so the heat map is exact too. A sampler would
only estimate.

Flow, all under the session's internal hold (the CPU is stopped for the length
of a few commands and let go again; the UI sees no stop):

1. Start (done for you at the start of the session; again as Restart): `prof on`
   (clears the counts), the program runs on.
2. Stop, or Show So Far: `prof flat 1000` (functions, self cycles), then
   `prof disass <function>` for the hottest functions (at most 128, until
   99.99 % of the cycles are covered), then `prof off` on Stop.
3. The instructions of all functions are added by address and tied to the
   source with the debug information (`internal/profiler/attribute.go`):
   - the routine of an address is the C function holding it, else the nearest
     global label at or before it, and only where the build has code (a label
     never absorbs the ROM above it);
   - the line of an address is the source line of the build (all languages);
   - code outside the build is grouped by the VICE function it ran in
     (`$FF48`).

Things to know:

- VICE's own functions are JSR targets and interrupt entries. Code reached by
  `JMP` belongs to the function that jumped, so a handler installed in
  `$0314` shows up inside the KERNAL's `$FF48`. That is why results are made
  from instruction addresses, not from VICE's function names.
- The cycles are the CPU's. Cycles the VIC steals (badlines, sprites) are
  reported by VICE separately and are not in the counts; the raster timeline,
  which works on the clock, does include them.
- The text of `prof` follows the user's locale (no-break space or comma as
  thousands separator, decimal comma). Columns are read by byte position from
  the rule under the header and only digits count, so every locale parses the
  same. Fixtures in three locales are in `internal/profiler/testdata`.
- Banking is not tracked: the same address with ROM and RAM banked in is one
  address.
- The text monitor connection stays open for the life of the session (closing
  it would release a stop held by the binary monitor). Only `prof` commands
  are sent through `TextMonitor.Run`.
- **Fallback for a VICE without `prof`** (before 3.8, or if the answer is
  an error): the IDE samples the CPU history instead. At most four reads a
  second, each 4096 instructions, overlap counted once. Inside a window every
  cycle is exact, but the windows cover only part of the run, so the result
  says "Sampled" and shows the percentages of the sample. A VICE with neither
  `prof` nor the history command gets an "too old" message.
- **The last results outlive the debug session.** The window keeps the last
  profile and the last timeline when the session ends: the heat map stays in
  the editor, and the dock stays with its two profiler tabs only (no registers,
  no session tabs), the status saying "from the last debug session". They go
  away when the user clears them (Clear in the tab, or the commands Clear
  Profile and Clear Raster Timeline), when a new profile is started (the
  timeline is replaced by the next capture), or when the session is started
  again and replaces them. After a build the line map of the new build is
  compared with the one the result was measured on (`ide.SameLayout`: the same
  source lines at the same addresses). A rebuild of the same code changes
  nothing; if the code moved, the heat map is switched off and the lists say
  "from an older build". Copy as CSV works without a session.

Heat map: a bar next to the line number and a faint tint over the line, scaled
by the square root of the share of the hottest line; colours are
`Style.HeatCold` and `Style.HeatHot`. Off (no hook cost) until a result exists;
Clear Profile turns it off. The hottest list sorts by clicking the column
heads; a click on a row opens the routine's source (or the memory view for code
without source). "Copy CSV" puts the routines and the lines on the clipboard
(formula-looking names are defused).

## Raster timeline: method and why

Item 2. The cycle counter in the history and the video beam are one clock, so
cycle `c` lies on line `((c - phase) mod frame) / cyclesPerLine` of frame
`(c - phase) / frame` (frame = 63 x 312 PAL, 65 x 263 NTSC). Measured on
x64sc 3.10, PAL and NTSC: the phase is 0. It is checked against the raster
registers (LIN and CYC) of every stop; within 8 cycles the phase is taken as
exactly 0, otherwise it is derived from the registers (then accurate to about
two cycles and the tab says so).

- A capture stops the program (hold), reads 10240 instructions and the
  registers, and lets it go. One capture holds one to three frames; the IDE
  takes four captures (at least 60 ms apart) and cancels on request.
  VICE services monitor commands at the start of a frame, so a capture
  normally ends at line 0 and its frames are complete.
- Every instruction's cycles (the distance to the next instruction's clock,
  stolen cycles included) are split across the lines it covers and added to its
  routine. A line belongs to the routine with most cycles on it; runs of lines
  with one owner are the spans of the chart. The 7 cycles of an interrupt entry
  count for the interrupted routine.
- The tab shows the chart (one pixel column group per line, 312 PAL / 263 NTSC),
  per-line hover text (routine, its line range, cycles on the line), a routine
  table (lines and cycles per frame, first and last line) and click to the
  source. `<` and `>` choose one frame or "all complete frames" (the default).
- **Player time in raster lines**: a routine is the music player if its name has
  the word `music`, `mus`, `sid`, `player` or `tracker` (split at `_`, `.`,
  digits and case changes, so `display` does not match), if it is called
  `play`, or if it lies in a music segment of the memory map. The tab shows its
  lines per frame in the player colour.
- **Tunes**: the tunes of the project (`[[music]]` entries, and the tune segments
  of the memory map) are given to the profiler (`Debug.SetTunes`,
  `profiler.Tune`, `InfoSource.WithTunes`; `docs/music.md`, "The profiler
  link"). Code in the memory of a tune is the music player and is attributed to
  the tune: where the build has no code there, the whole range is one routine
  named after the tune (not part of the project, but not counted as "outside"
  either), with the play address (else init) as its entry; where the build has
  code, the routine keeps its name and `Routine.Tune` names the tune (the
  table shows `name (tune)`). The init and play code of a tune share one
  memory range, so they are one routine. Real-VICE test: `PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run RealProfileTune`.

## Accuracy achieved

Real VICE 3.10 (`PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run RealProfile -v`)
with a zpasm program (display off so that the VIC steals nothing) with a raster
interrupt on line 100 and a handler that runs 1010 cycles:

- Profiler: the handler's cycles are exactly 1010 per call (204020 cycles in
  202 calls in one run); the hottest function and the hottest source line are
  the main routine's busy loop. 4 seconds of CPU are 3.9 million cycles.
- Timeline: the handler takes 1010.0 cycles per frame (PAL and NTSC), on
  lines 101-116 PAL and 101-115 NTSC (the dominant-owner rule gives the first
  line to the KERNAL's entry code); the phase is 0 on both.

## Settings

`settings.toml`:

```toml
[profiler]
timeline_captures = 4   # reads of the CPU history per timeline; 0 = 4, at most 16
```

A value outside 0 to 16 makes the settings file invalid (the usual error
message names the key). It is read when a debug session starts.

## Limits

- A debug session is needed (the text monitor is only started for those).
- The timeline needs a history of 10240 instructions; a pause in the first
  moments after the size change finds it empty and is retried for 3 seconds.
- Not done: scroll sync, saving results, per-frame differences, banked code.
