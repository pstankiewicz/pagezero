# Reverse debugging (rewind)

Design of the reverse stepping in PageZero's debugger: Step Back, Step Back
Over, Run Back to Cursor or Breakpoint, and the Rewind tab with the recorded
stops. It works in a VICE debug session (C64, VIC-20, Plus/4, C128) for
machine code and, by BASIC line, for BASIC V2 programs. It is refused for the
Commander X16, the MEGA65 and the guest languages (COMAL, Logo, Pascal,
Forth), which have no VICE debug session of PageZero's.

## What was there

- `internal/debugger`: the session over VICE's binary monitor. Every public
  stop carries registers, the source line and the stopwatch. Commands run
  under one operation lock (`opMu`); the event loop turns VICE's events into
  stops.
- `internal/vice/binmon`: the client. It already had `Dump` and `Undump`
  (VICE snapshots, files on VICE's side), `Advance` (n instructions), the
  CPU history command 0x86 (last instructions with registers and the CPU
  clock at their start), checkpoints, and resources.
- The History tab (text monitor `chis`), the raster timeline and the heat map
  (binary CPU history), the profiler (`prof`), the project's named
  snapshots (`internal/snapshot`, files in the project).

## Measured on VICE 3.10 (x64sc, macOS, arm64)

- `Dump` without ROMs and disks: 0.74 to 1.0 ms, 193,261 bytes (C64 with the
  1541 true drive emulation on). With ROMs: 230,169 bytes.
- `Undump`: 1.3 to 2.2 ms. VICE stays in the monitor afterwards (no
  resume event). Checkpoints are monitor state and survive an undump; the
  `Speed` resource survives it; warp switched on in the monitor does not.
- The CPU history is not reset by an undump: the items of the abandoned
  future stay in the ring and the new ones follow them, so the clock goes
  backwards inside the ring. The strict parser rejected such a history.
- `Advance(n)` right after an undump runs n instructions, and so does one
  after a stop that a step ended. The first `Advance` after the monitor was
  entered by a command (a pause) runs none. Replays therefore always start
  from an undump. Even so, the first `Advance` after an undump now and then
  runs n - 1, so `Advance(1)` runs none: in about one of three runs of
  `TestRealRewind`, a replay from the same snapshot with the same count
  ended one instruction early (no stray stop event), or a one-instruction
  replay did not move and the marker on top of the history was taken for a
  new item ("the target is too far back"). The replay therefore checks after
  the first advance since a restore whether the CPU is still at the
  restored point (the marker on top of the history, the same registers and
  raster position) and then advances once more; a replay to a counted
  target that ends short runs on one instruction at a time (at most 4), and
  the check of the clock and the registers still decides.
- `Advance` stops early at an enabled execute checkpoint (a checkpoint-hit
  event, then the stop) and does not stop at the checkpoint of the address it
  starts from.
- Replay speed: `Advance(65535)` takes 240 ms at normal speed and 18 ms with
  the `Speed` resource at 100000 % (the emulator then runs as fast as the
  host allows, about 11 to 12 times real time here). Replays raise `Speed`
  for their duration and put the old value back.
- Replay is deterministic: the same undump plus the same `Advance` gives the
  same registers, raster position and clock every time.
- The finished feature (`TestRealRewind`): Step Back 2 to 5.5 ms per step
  between single steps; Step Back after 0.7 s of free running 15 to 17 ms;
  Run Back to a breakpoint that the loop hits every 21 cycles 1.6 to 2.1 s
  with a stop per hit, 12 to 56 ms with the history scan (20 runs, no hang;
  with stops VICE hung in about one run of eight). 32 recorded
  points took 6.2 MB.

## Options considered

1. **CPU history only** (VICE `chis`): gives PC and registers of the last
   instructions but no memory, I/O or drive state. Stepping back could only
   show registers. Rejected.
2. **Copies of RAM and registers kept by PageZero**: 64 KB plus registers
   per stop in PageZero's memory, but the VIC, SID, CIAs, the colour RAM
   banking, the drive and the timers are missing, so going back is not exact
   and running forward from there diverges. Also costs PageZero's RAM budget.
   Rejected.
3. **VICE snapshots plus deterministic replay** (chosen). A snapshot is the
   whole machine, so going to a recorded point is exact; any instruction in
   between is reached by restoring the nearest earlier snapshot and running
   forward a counted number of instructions.
4. **Snapshots only, no replay**: exact at recorded points only; Step Back
   after a Continue could not go one instruction back. Rejected.

## Design

### The timeline

A position in time is named by **K**, the CPU clock at the start of the last
instruction executed before it (the clock of the newest CPU history item).
Positions are ordered by K.

The session keeps a **timeline** of entries, sorted by K. Each entry is a
VICE snapshot file plus PC, registers, raster position, the reason of the
stop and its source line. Entries are made:

- at every public stop (a breakpoint, a step, a pause, a rewind), before the
  stop is published, so the user's next command cannot race it;
- every second of wall time while the program runs under the debugger
  (`Every`, a short internal hold: ping, dump, resume, about 3 ms), so that
  no replay is longer than about a second of emulated time;
- right after anything the debugger changes in the machine (register and
  memory writes, Apply Changes, keyboard input it types), so that a replay
  never has to cross a change it cannot repeat.

The files live in a private temporary folder (mode 0700) made for the
session and removed when it ends. VICE can only write snapshots to files;
reading them into PageZero would only cost PageZero's RAM. **PageZero keeps
only the metadata** (about 200 bytes per entry), so the RAM budget is not
touched. The files are bounded by `[debug] rewind_memory_mb` (default 64, 8
to 1024) and by at most 4096 entries. When over the cap, the oldest periodic
entry goes first while periodic entries use more than half the cap, else the
oldest entry of any kind. The entry of the current position is never evicted.

When the program runs forward from a position in the past, the entries after
it are dropped (like the redo list of an editor): the program may take
another path now. A reset, an autostart, loading a project snapshot, or a new
VICE (Rebind) clears the timeline.

### Trusting the CPU history after an undump

Before every undump the debugger notes the newest history item (the
*marker*). Items after the marker are the new timeline; items before it, or
before a place where the clock goes backwards or an item is empty (the history
was resized), are not trusted. The marker also gives K when nothing ran
since the undump: it is the K of the restored entry. The raster timeline and
the History tab use the same cut, so they never mix two timelines.

### Reaching a position (replay)

`reach(T)` with a target K_T (and, when known, its PC and registers):

1. S = the newest entry with K ≤ K_T. If K_S = K_T, restore S: done, exact.
2. Count the instructions n from S to T:
   - from the trusted history, when it covers S (the item with clock K_S is
     in it, or the history starts right at S's undump): n = items with
     K_S < clock ≤ K_T;
   - else by a scan: restore S, advance in chunks (at most (K_T − K)/8
     instructions, at least one, at most 65535; small near the target so the
     history covers the overshoot), read the newest clock after each chunk
     until it passes K_T, then find the item with clock K_T in the history:
     n = instructions run − items after it.
3. Restore S again and advance exactly n.
4. Check: the newest clock must be K_T, and PC and registers those expected.
   A difference is a **divergence**: the position is not reachable the same
   way (see below). The debugger then goes back to the position it started
   from (an exact restore of its entry) and reports the divergence.

All checkpoints are disabled for the replay (VICE reports their state; the
ones that were enabled are enabled again afterwards), so breakpoints,
logpoints, the interrupt stops and the exact write count neither stop nor
count re-executed code. `Speed` is raised during the replay.

### The commands

- **Step Back** (`debug.stepBack`): to the position before the last
  instruction. K_T is the clock of the second newest trusted history item;
  PC and registers are those of the newest item. With no trusted history
  (right after a restore), the previous entry is replayed up to here first.
  In a BASIC program: back to the start of the previous BASIC line (a run
  back to the interpreter's line hook, see Run Back).
- **Step Back Over** (`debug.stepBackOver`): like Step Back, but when the
  last instruction was an RTS or RTI it goes to the instruction before the
  call or the interrupt: the newest trusted item before it with the same
  stack pointer as now. Not found in the history (a very long subroutine):
  for an RTS a run back to the JSR (an execute checkpoint at PC − 3 on the
  condition SP = now), for an RTI an error.
- **Run Back to Cursor or Breakpoint** (`debug.runBack`): to the most recent
  earlier position where the CPU was about to run the caret's line or hit an
  enabled breakpoint or watchpoint. It searches the timeline backwards, one
  interval between two entries at a time: restore the older entry and replay
  to the newer one. The newest hit before the start position is the target,
  reached with `reach` (one more replay). Two ways to find the hits:
  - **History scan** (the usual way): the replay runs with no checkpoint in
    chunks of at most the history size and reads the CPU history after
    each chunk; an item whose PC is a search address (and whose SP matches,
    for Step Back Over) is a hit, its K is the item before. It never stops
    per hit. Used when everything searched is an execute address: the
    caret's line, breakpoints and execute watchpoints without a condition,
    the BASIC line hook, the JSR of Step Back Over.
  - **Checkpoint stops** (the fallback): only the search checkpoints are
    enabled and every hit is a stop (K, registers). Used for what the
    history cannot show: load and store watchpoints, conditions, BASIC line
    points, the BASIC line through CURLIN, or a history shorter than 64
    items. A breakpoint in a hot loop means thousands of stops, each a few
    commands; VICE 3.10 now and then stops answering in such a storm (about
    one Run Back in eight in `TestRealRewind` before the scan), which is
    why the scan exists.

  Ignore counts are not applied (every hit counts). The search is bounded:
  20 million cycles of replay (about 20 seconds of C64 time), 20,000 hits
  (checkpoint stops) and the command's timeout. Not found: back to the start
  position, with a message.
- **Rewind tab**: the timeline, newest first: K (cycles), PC, the reason,
  the source line; the current position is marked. A click restores that
  entry (exact). The tab's header shows the count, the space used and the cap.

Every rewind ends in a stop with the reason "rewind": registers, memory,
disassembly, source line and the other panels read the rewound machine like
after any stop.

## Determinism: what can diverge

VICE replays deterministically from a snapshot as long as nothing comes
from outside the emulated machine. Things that do:

- **Keyboard and joystick** input typed into the VICE window, and the mouse.
  PageZero does not record them. A replay over such input takes another path.
- **Things done in VICE's own monitor or menus** (memory edits, a reset, a
  disk swap) between two entries.
- **Real-time sources**: a host-clock RTC cartridge, the Ultimate, network
  and MIDI emulation.
- **Drive**: with true drive emulation the drive is in the snapshot (that is
  why it is about 190 KB). With virtual device traps or a host file system
  device, reads come from the host and can differ.
- **Sound**: the SID is in the snapshot; sampled input is not.

Divergence is detected: after a replay the newest clock, PC and registers
must equal what was recorded. Otherwise the rewind is undone (exact restore
of the starting entry) and the debugger says "the replay diverged (keyboard,
joystick or other input since the recorded point?)". Restoring an entry
itself never diverges: it is the whole machine.

## Limits

- At most about 64 MB of snapshot files by default (about 330 entries of a
  C64 with the 1541 emulated); the oldest go first.
- The profiler counts the replayed instructions again (VICE's `prof` cannot
  be paused without clearing); the heat map and coverage include them.
- The stopwatch (cycles since the previous stop) restarts after a rewind.
- Ignore counts of breakpoints are not applied by Run Back.
- The periodic entry stops the emulator for about 3 ms once a second while
  it runs under the debugger with rewind on; `[debug] rewind = false` turns
  the whole feature off (no files, no holds).

## Code

- `internal/debugger/rewind.go`: the timeline (entries, files, cap,
  eviction, truncation).
- `internal/debugger/rewindplay.go`: reach, step back, step back over and the
  search, over a small machine interface (`rwMachine`), so the logic is
  tested with a simulated CPU.
- `internal/debugger/rewindvice.go`: the session side: recording at stops and
  while running, the VICE adapter, the public commands, publishing the stop.
- `internal/vice/binmon/history.go`: `CPUHistoryLoose`, the history without
  the order checks, for the cut described above.
- `internal/ide/rewind.go`, `internal/ui/dock_rewind.go`: commands, keys,
  the Rewind tab.
