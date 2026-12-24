# Audit 66A: the debugger, second pass

Broad audit of the debugger areas that audit 65D listed as not covered, on
`f28-int` after "Merge f168-movelines". It was read-only. Probe tests were
written in `internal/debugger`, run against a real x64sc (VICE 3.10, with
`-sounddev dummy`, monitors on 127.0.0.1, every VICE stopped by the test or
killed by it) and deleted again. Only this report is committed. The audit
had a fixed turn budget; the areas it did not reach are listed at the end.

Classes: B = bug (wrong behaviour, crash, leak, security), P = rule break
that users see (UX principles, i18n), R = robustness, polish or docs.

Totals: 3 B, 0 P, 3 R.

## Method

- Drive debugging: `internal/debugger/drive.go` (`SetTarget`,
  `RefreshStop`, `republish`, `addDrive`, `syncDevice`, `driveRun`,
  `DriveStep`, `DriveRunTo`), `drivemon.go` (text monitor parsers: register
  line, hex dump by column, the prompt check), `internal/ide/drive.go`
  (`onDrive`, `driveStep`, `fetchDrive`), the routing in
  `internal/ide/debug.go` (Continue, Step*, RunToLine, RunToAddr: all go to
  the drive while it is the target), `internal/ui/drive_debug.go` (target
  cycle, true drive offer), the drive guards of the Registers panel
  (`editRegisterAt`, `toggleFlag`) and of the Memory view (`memEditBlock`,
  memory Undo/Redo). Computer steps are routed to the drive while it is the
  target; register and memory edits are refused there. No finding in the
  routing.
- Real VICE probes (deleted): 30 drive steps through `Session.DriveStep`
  with "Stop on BRK" on (the IRQ checkpoint exists, the computer's IRQ is
  skipped: no runaway, every step stops, the target stays the drive); a
  computer step onto a breakpoint (R66A-B1); drive breakpoints on loops of
  3, 7 and 93 cycles followed by binary commands (R66A-R1); `kill -9` of
  VICE during a drive Run To (state Exited after 165 ms; `DriveStep`,
  `DriveMemory` and `StepInto` afterwards return "the emulator has exited"
  at once, no hang).
- BASIC stepping: `basic.go` `BasicStep` (the line hook `$A7D8` is after
  NEWSTT stored CURLIN, checked against the BASIC V2 ROM listing;
  `BasicByCurLin` store checkpoint for other dialects), `StopOnBasicError`
  (direct mode excluded by condition), `readBasicLine`;
  `internal/c64/basicvars` `ReadArea` (bounds of the variable and array
  walks, saturated element count, strings outside memory), `MFLPT` and
  `EncodeMFLPT`. No finding.
- Reverse debugging: `internal/ide/rewind.go` (`doRewind` refuses on a
  drive, `RunBack`, `PreviousStop`), `debugger/rewindvice.go` `runBackTo`,
  `scanRanges`, `search` (R66A-B2, R66A-B3).
- `internal/xmega65/session.go` `loop`, `onHit`, `afterHold`, `reached`,
  `arm`, `disarm`, `release`: the BRA target is computed from the operand
  byte under the patch (`addr+2+int8(mem[1])`), so a self-branch (operand
  `$FE`) lands on the breakpoint and is matched by the first case; the
  patch is skipped above `$FFEF`; `disarm` does not write over a byte the
  program changed. No finding.
- Data tables: `internal/x16` (zero page r0-r15 at `$02-$21`, VIA1/VIA2,
  VERA, YM2151, emulator registers at `$9FB0-$9FBF`), the chip bases of
  `internal/vic20` (VIC `$9000`, VIA 1 `$9110`, VIA 2 `$9120`),
  `internal/plus4` (ACIA `$FD00`, 6529s, TED `$FF00-$FF1F`, banking
  `$FF3E/$FF3F`) and `internal/c128` (MMU `$D500-$D50B`, VDC `$D600`, MMU
  `$FF00-$FF04`, VIC-IIe `$D02F-$D030`). Bases checked against the
  hardware documentation, not every field.
- `internal/ui/gfx_import_tiles.go` (preview built with the tab's tile
  settings, Apply into the same tab or a new project with the defaults:
  the counts shown match what Apply does). `internal/ui/sid_kbd.go`
  (mouse notes are released when the grab ends, `sid_panel.go:831`; the
  engine pauses through `Maintain`). No finding.
- i18n: the touched panels use no literal UI strings; key parity is
  enforced by `internal/i18n` tests.

## Findings

### R66A-B1: a step from a breakpoint the previous step landed on does not move

- Where: `internal/debugger/stop.go:110-136` (every user hit counts, `p.Hits++` at `:129`, and
  publishes) with `run.go:148` (`StepInto`, binary advance) and
  `drive.go:346-351` (`DriveStep`, text monitor "z"); the same for
  `StepInstruction`.
- What: VICE checks an exec checkpoint before it runs the instruction at
  PC. After a stop caused by that checkpoint VICE lets the next step pass
  it, but after a stop that only arrived there (a step) it does not: the
  next step triggers the checkpoint at once, before any instruction runs.
  The session counts the hit and publishes a "breakpoint" stop at the same
  PC. The user presses Step and nothing happens except that the reason
  changes and the hit count goes up; an ignore count is consumed by a hit
  that never ran, and a logpoint there prints twice.
- Reproduced with real x64sc: computer breakpoints at `addrSub` and
  `addrReturn` of the test program, stop at `addrSub`, Step Into three
  times: `step $081B`, `breakpoint $081B`, `step $0812`. Drive: breakpoint
  at drive `$0502` in a seven-instruction loop, 30 drive Step Into: every
  arrival at `$0502` by a step is followed by `breakpoint $0502` (steps 7
  and 8, 15 and 16, 23 and 24).
- Fix: remember the PC at the start of a one-instruction step
  (`operation.pc0` for `opInto`, `opDrive`; also the line-step phases
  that advance). In phase 1 of `onStopped`, when the stop's PC equals
  `pc0` and every user hit is an exec checkpoint at that PC, do not count
  it: mark the decision `again` and issue the same step once more (binary
  `Advance` or `DriveGo("z")`). A regression test on the fake monitor: a
  step reported as a hit at the start PC is re-issued and publishes
  `ReasonStep` at the next PC with `Hits` unchanged; a real-VICE test
  like the probe above.

### R66A-B2: Run Back to a line of drive code searches the computer for drive addresses

- Where: `internal/ide/rewind.go:99-107` (`RunBack`).
- What: the caret's line is mapped with `NewLines(info)`, which includes
  the files marked as drive code. The session itself uses
  `NewComputerLines` for the computer (`controller.go:1627`) and
  `RunToLine` sends a drive line to `DriveRunToLine`
  (`debug.go:547`). Run Back does neither: a drive line (assembled for
  1541 RAM, `$0300-$07FF`) becomes computer addresses. The search then
  ends with "not found", which hides the real reason (the timeline is the
  computer's), or, when the computer has run code at those addresses (a
  fast loader's C64 half copied to `$0300-$03FF`, code in the tape
  buffer), goes back to a point that has nothing to do with the line.
- Scenario: a drive code file is marked, the target is the computer, the
  caret is in the drive file, Run Back (debug.runBack).
- Fix: in `RunBack`, when `d.bps != nil && d.bps.lineUnitOf(file) != 0`,
  return a new `ErrRewindDrive`-style error ("Run Back works on lines of
  the computer's code") shown by `rewindErrText`; otherwise map with
  `NewComputerLines(info, d.bps.DriveCode())`. Test in
  `internal/ide`: a drive file line gives the refusal and no search.

### R66A-B3: Run Back stops on drive breakpoints

- Where: `internal/debugger/rewindvice.go:576-597` (`scanRanges`) and
  `:541-548` (fallback checkpoint list).
- What: both walk all user points and take `PointBreak` without looking
  at `pt.Space`. A drive breakpoint's addresses are added as computer PCs
  to the history scan, and in the fallback (any point with a condition,
  or a watchpoint on data) the drive breakpoint's checkpoint numbers go
  into `m.cps`, so the replay stops when the drive hits it, and the
  computer's position at that moment is offered as the Run Back result.
  Drive code runs all the time in a fast loader project, so the fallback
  ends at the first drive hit instead of the computer's breakpoint.
- Scenario: a breakpoint in drive code at `$0500`, a computer breakpoint
  with a condition (forces the fallback), Run Back with the caret outside
  code: the machine is restored to the last time the drive passed `$0500`.
- Fix: skip points with `IsDrive(pt.Space)` in both loops (the timeline
  and its replay are the computer's, as `stop.go:225-231` already says
  for recording). Test with the fake monitor: a drive point and a
  conditional computer point, `RunBack(nil)`: only the computer
  checkpoint number is toggled by `search`.

### R66A-R1: a drive breakpoint on a very tight loop wedges the binary monitor

- Where: `internal/debugger/drive.go:1-29` (the design note), any binary
  command at a drive stop (`ReadMemory`, `AddBreakpoint`, `DriveRunTo`'s
  `CheckpointSet` at `drive.go:393`, the dock's snapshot reads).
- What: VICE lets the drive catch up before every binary command and
  reports the drive's passes through the checkpoint as hits. With the
  breakpoint on a 3-cycle loop (`JMP *`, a common "wait for IRQ" in drive
  code) the catch-up never finishes: the command does not answer. Loops of
  7 cycles (`LDA $1800 / BPL`) answer in about 160 ms, 93 cycles in 20 ms.
- Reproduced with real x64sc: drive program `JMP $0500`, drive breakpoint
  at `$0500`, after the stop three `Session.ReadMemory` calls each time
  out after 5 s; `DriveRunTo` blocks its whole context (90 s in the
  probe). The dock's panels then fail at every refresh.
- Fix: while the program is stopped with a drive as the target, disable
  the drive checkpoints through the text monitor ("disable n") before any
  binary command and enable them again at resume (`resumeWith`), or at
  least disable the checkpoint that stopped the drive. That also removes
  the catch-up hits the session already has to ignore. Document the limit
  in the manual's drive section if the fix waits.

### R66A-R2: the debug target cycle cannot reach drive 9 when drive 8 is missing

- Where: `internal/ui/drive_debug.go:46-69`.
- What: the cycle is Computer, 8, 9, Computer. When unit 8 has no drive,
  `SetTarget(8)` fails with `ErrNoDrive` and the target stays the
  computer, so the next press tries 8 again; a setup with only drive 9
  cannot be debugged through the command.
- Fix: on `ErrNoDrive` for 8, try 9 before reporting, the same way a
  missing 9 falls back to the computer.

### R66A-R3: the drive design note says the computer runs during a drive step

- Where: `internal/debugger/drive.go:26-29`.
- What: the note says a drive step lets the computer run "a few cycles ...
  up to a frame". In the probe the computer's PC stayed at `$E4DF` across
  30 drive steps with the computer idle in BASIC. The note may describe
  serial-bus traffic only; as written it misleads.
- Fix: restate it with the measured case (the computer's PC does not
  move while it waits in the KERNAL) or measure the bus case and say so.

## Not covered (budget)

- Profiler and Timeline panels beyond the earlier hover and click review;
  the SID, VIC, CIA and Graphics tabs, the Breakpoints list and the Call
  Stack panel at 600 dp (UX 5.3) were not measured; the SID keyboard's
  control row (octave, PAL/NTSC, chip, Rec, Save as effect) is laid out
  with a running x and no wrap and should be measured at 600 dp.
- Rewind restore itself (`RewindTo`, `rewindplay.go` replay and
  `rewindvice.go` restore) beyond the Run Back search.
- Structured-BASIC line mapping (`NewBasicLines` for sbas) and BASIC
  variable watch (`basicwatch.go`) beyond the gate.
- The x16emu flow (`internal/x16emu`, `ide/x16run.go`) and the field
  tables of the C128, Plus/4 and VIC-20 chips (only bases checked); no
  x16emu or xmega65 binary is installed, so nothing ran.
- Music dock (`music_dock.go`, `music_chips.go`) and the SID player
  keyboard shortcuts beyond the piano keys.
- `-race` runs of the dock code.
