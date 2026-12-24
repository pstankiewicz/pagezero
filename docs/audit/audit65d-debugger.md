# Audit 65D: the debugger in depth

Broad audit of the debugger areas that audits 65B and 65C listed as not
covered, on `f28-int` after "Merge f159-fix65a". It was read-only: other
agents changed the editor's undo and marker code at the same time. One
probe test was written, run and deleted again. Only this report is
committed. No VICE was started (the probe uses the fake binary monitor of
`internal/debugger/fake_test.go`). The audit had a fixed turn budget, so
some areas are only partly covered. They are listed at the end.

Classes: B = bug (wrong behaviour, crash, leak, security), P = rule break
that users see (UX principles, i18n), R = robustness, polish or docs.

Totals: 1 B, 2 P, 5 R.

## Method

- `internal/vice/reap.go`, `reap_ps.go`: the orphan rules (parent 1, the
  `-netplayserver pz-<16 hex>` nonce, the program's base name; the xmega65
  socket marker), `parsePS` caps, `reapWith` (a second list before the
  kill, so a reused pid is not hit), `ReapOrphans` called once from
  `vice.Launch` off the UI thread. No finding.
- `internal/debugger/run.go` `StepInto`, `StepOver`, `StepOut`, `RunTo`,
  `RunToLine`, `RunToRaster`, `runWithTemp`; `stop.go` `onStopped` (all
  three phases), `classifyTags`, `cleanupTemps`. Traced: Step Over of a
  `JSR` (checkpoint at the return with `SP ==`), Step Out with a `JSR`
  return address on top of the stack, the native fallback
  (`ExecuteUntilReturn`) and its "again" loop, interrupt stops that are
  skipped, logpoints and ignored hits during a step.
- `internal/ide/vicecomfort.go` `Restart`, `rebuildDebug`, `restartDebug`;
  `hotreload.go` `reloaded`; `coverage.go` (start, stop, clear);
  `inspect.go` `fetchIO`, `fetchScreen`, `fetchVars`, `fetchSymbols`;
  `debugread.go` `ReadMemory`; `debug.go` `WriteMemory`, `SetRegister`.
- `internal/ui/debug.go` `pollDebug` (new session, retained dock, stale
  snapshots by generation), `dock_panels.go` (`tabAvailable` gates the
  Screen, SID, Graphics and VIC tabs by machine, `refreshDebug`,
  `editRegister`), `dock_varscope.go`, `dock_locals.go`, `dock_panels2.go`
  (Globals, C variables, symbols around PC), `dock_watch.go`,
  `dock_memedit.go` (commit, queued writes, undo and redo),
  `dock_rewind.go` (selection kept by id, click and Enter), `coverage.go`
  (`coverageSync`, stale marking), `profile.go` (timeline hover and click),
  `dock.go` `dockPainter.text` and `cols`.
- `internal/xmega65/session.go`: `StepInto`, `StepOver`, `RunTo`,
  `RunToLine`, `SetRegister`, `bankBase`, `ReadMemory`, `ReadLinear`,
  `readCPUDirect`, `readRaw`, `AddBreakpoint` refusals; the manual's MEGA65
  section against them.
- `internal/ui/gfx_import.go` open, scan, load and result flow (generation
  check of late results); `internal/music/tracker.go` and
  `internal/project/music.go` (song extensions, case-insensitive).
- BASIC variables: `internal/c64/basicvars` pointers and the
  `C64OnlyBasicDebug` gate (BASIC debugging is refused on other machines,
  so the C64 layout is never applied to BASIC 3.5 or 7.0).

## Findings

### R65D-B1: native Step Out stops inside the routine after a skipped stop

- Where: `internal/debugger/stop.go:363-368` (`classifyTags`, case
  `opOutNative`) and the "again" branch at `stop.go:276-281`.
- What: when the top of the stack is not a `JSR` return address (the
  routine has pushed something, `PHA`), Step Out falls back to VICE's
  `ExecuteUntilReturn` and remembers `sp0`. Any stop that is not published
  on the way (an ignored breakpoint hit, a logpoint, an interrupt that the
  "stop on" settings skip) is decided by `regs.SP > op.sp0`. After the
  routine's `PLA` the stack pointer is already one above `sp0` while the
  `RTS` is still ahead, so the step ends there with reason "step", in the
  middle of the routine.
- Scenario: stop after a `PHA` in a routine, Step Out (Shift+F11); a
  logpoint (or a breakpoint with an ignore count) sits after the `PLA`.
  The program stops at the logpoint as if Step Out had finished. The same
  happens with "Stop on BRK" on and an IRQ after the `PLA`: the IRQ
  checkpoint is skipped, `ExecuteUntilReturn` is issued again inside the
  handler, VICE ends it at the handler's `RTI`, and SP is then `sp0+1`.
- Reproduced: probe on the fake monitor: `SP=$F8`, top bytes `$55 $66`
  (no `JSR` there), Step Out, breakpoint at `$0840` with ignore 5, hit
  with `SP=$F9`. Result: `Stopped` at `$0840`, reason `step`.
- Fix: in `classifyTags`, for `opOutNative` decide by SP only when the
  stop is VICE's own end of the return (no hits, no interrupt tag); a stop
  with hits (ignored, logpoint) always goes `again`. For a skipped
  interrupt during `opOutNative`, do not re-issue `ExecuteUntilReturn`
  inside the handler: set a temporary checkpoint at the interrupted PC
  (`interruptFrame` gives it) with `SP == <interrupted SP>`, resume, and
  issue `ExecuteUntilReturn` again when that checkpoint is reached.
  Regression test: the probe above, plus one with an IRQ tag hit after
  the `PLA`.

### R65D-P1: C variable names are cut hard, BASIC array labels overlap

- Where: `internal/ui/dock_locals.go:35` (`fmt.Sprintf("%-14.14s",
  v.Name)`, used by Locals and by the C variables of Globals through
  `drawCVarRow`) and `internal/ui/dock_panels2.go:160`
  (`fmt.Sprintf("%-12s", v.Label())`).
- What: `dockPainter.cols` (`dock.go:331`) sizes the cell to the string,
  so it never ellipsizes. A C local named `buffer_index_total` shows as
  `buffer_index_t` with no mark that it was cut (UX 5.3: "long monospaced
  rows end with an ellipsis, never a hard clip"). A BASIC array label
  longer than 12 characters (`AB%(1000,100)`) is not cut at all and is
  drawn over the Kind column at column 13.
- Fix: draw the name with `pp.text(0, y, 14*d.cw, v.Name, ...)` (the cell
  ellipsizes) and give a cut name a tooltip and an accessible name, as the
  Watch rows do (`dock_watch.go` `drawWatchRow`); the same with a 12
  column cell for the BASIC label.

### R65D-P2: memory Undo builds its message from two translated pieces

- Where: `internal/ui/dock_memedit.go:302-306`.
- What: `msg += s.tr.T("dbg_mem_io_note")` appends a second translated
  sentence (with its own leading space) to `dbg_mem_undone` or
  `dbg_mem_redone`. UX 2.1: no string is built by concatenating translated
  pieces.
- Fix: two more templates, `dbg_mem_undone_io` and `dbg_mem_redone_io`,
  in English and Polish, chosen when the range touches the I/O area; drop
  `dbg_mem_io_note`.

### R65D-R1: the I/O note of memory Undo knows only the C64 map

- Where: `internal/ui/dock_memedit.go:302` (`st.addr <= 0xDFFF &&
  int(st.addr)+len(data) > 0xD000`).
- What: the note "in the I/O area this is the value that was read" is
  tied to `$D000-$DFFF`. On the VIC-20 (I/O at `$9000-$9FFF`) and the
  Plus/4 (TED and ports at `$FD00-$FF3F`) an undo of a register write
  gets no note, and on the VIC-20 an undo in RAM at `$D000` gets a wrong
  one.
- Fix: test the range against the chips of `s.machineProfile().IO`
  (`Base` to `Last`, the processor port excluded), as `fetchIO` already
  reads them.

### R65D-R2: the manual says Xemu has no Step Over

- Where: `docs/manual.md:8053-8054` ("Xemu's monitor has one breakpoint
  and no step over").
- What: the same manual (`docs/manual.md:3035-3052`) and the code
  (`internal/xmega65/session.go:762`) offer Step Over on the MEGA65; what
  is missing is Step Out (`session.go:787`), which the bullet lists.
- Fix: "Xemu's monitor has one breakpoint and no step out". Check
  `docs/spec-pl.md` and `docs/spec-en.md` for the same sentence.

### R65D-R3: the picture scan of the import dialog has no "scanning" state

- Where: `internal/ui/gfx_import.go:319-320`.
- What: `if scanned != nil || d.scanning { d.files, d.scanning = scanned,
  false }` clears `scanning` on the first frame, before the scan
  goroutine (`startImport`, `:216`) has finished. The flag is used nowhere
  else, so while the walk runs (up to 5000 entries) the list is empty
  with no sign that it is still being filled (UX 3.1, 3.5), and an empty
  result looks the same as a scan in progress.
- Fix: let the goroutine set a `scanDone` flag under `d.mu`; take the
  files and clear `scanning` only then, and show a short "Looking for
  pictures..." line in the list while `scanning` is set.

### R65D-R4: the symbols around PC cannot be scrolled to

- Where: `internal/ui/dock_panels2.go:139-155` (machine code branch of
  `layoutVars`); the list comes from `internal/ide/inspect.go:485-489`
  (up to 12 symbols).
- What: the loop draws only `d.rows()` rows with no `top` offset, while
  `d.clampSel(tabVars, len(snap.Syms))` lets the arrow keys select up to
  12 rows. In a short dock the selection moves to rows that are not drawn
  and the list cannot be scrolled. Also, the symbol PC is in is coloured
  only when its offset is above 0 (`sym.Offset > 0`), so a stop exactly
  on a label shows no current symbol.
- Fix: keep a `d.top[tabVars]` window as the other branches do, and mark
  the current symbol with a flag from `fetchSymbols` instead of
  `Offset > 0`.

### R65D-R5: memory Undo survives Restart under the debugger

- Where: `internal/ui/debug.go:239-243` (the dock is replaced only when
  `Active` goes from false to true) with `internal/ide/vicecomfort.go:155`
  (`Restart` keeps the same debug session, so `Active` stays true).
- What: after Restart the dock is the same, and with it the memory edit
  steps (`d.me.undo`, `d.me.redo`). Undo in the Memory panel then writes
  the bytes from before an edit of the previous run into the restarted
  program. Traced, not run.
- Fix: clear `d.me.undo`, `d.me.redo` and `d.me.pend` when the debug
  status reports a restart (a restart counter in `DebugStatus`, bumped by
  `restartDebug`), or say in the manual that memory Undo spans a restart.

## Checked, no finding

- Orphan reaping (`reap.go`, `reap_ps.go`): the rules, the caps and the
  second list before SIGKILL hold; only emulators with a dead parent and
  PageZero's markers are ended.
- Step Over: `JSR` only, checkpoint at the return conditioned on SP, other
  opcodes advance one instruction; recursion does not end it early. A
  `JSR` whose routine moves its return address (inline data after the
  `JSR`) never reaches the checkpoint, so the step runs on like Continue;
  this is the plugin's behaviour too.
- Step Out with a `JSR` return address: checkpoint at `w+1` with
  `SP == SP+2`; the guard `SP <= $FD` keeps the stack read inside page 1.
- Coverage after Restart or Apply Changes is marked stale when the code
  moves (`coverage.go` `covStale`); a cleared result is forgotten.
- The Screen, SID and Graphics tabs are offered on the C64 only and the
  VIC tab on machines with a VIC-II, so `fetchScreen`'s C64 addresses are
  never read on the VIC-20 or Plus/4; the MEGA65 gets its own error.
- Memory writes and their undo use the CPU bank on both sides, so the old
  bytes and the write agree.
- Rewind tab: click selects, double click or Enter restores (UX 6.3); the
  selection follows the point by id when the list changes.
- MEGA65: memory ranges are checked before every read, `readCPUDirect`
  clamps at `$FFFF`, a second breakpoint, conditions and logpoints are
  refused as the manual says.
- Tracker song extensions are matched case-insensitively.

## Not covered (budget)

- Drive debugging (1541 CPU): `drive.go` `DriveStep`, `SetTarget` with a
  Restart, `drivemon.go`; whether computer steps are refused while the
  target is a drive.
- The BASIC debugger's stepping (`basic.go`, `basicwatch.go` beyond the
  gate), reverse step and Rewind restore (`rewind*.go`).
- Profiler and Timeline panels beyond the hover and click code; the SID,
  VIC, CIA and Graphics tabs; the Breakpoints list and Call Stack panels;
  the Registers panel layout. Their narrow layouts (UX 5.3) were not
  measured.
- Memory maps and symbols of C128, Plus/4, VIC-20 and X16 (data tables
  against the hardware documentation); the x16emu flow.
- `internal/xmega65/session.go` beyond stepping, memory and registers
  (`loop`, `onHit`, `afterHold`, `reached`, `arm`, `release`, the BRA
  patching and its restore).
- Races: no `-race` runs of the dock code; VICE crash during a step was
  not tried with real VICE.
- `gfx_import_tiles.go` and the import result apply path; music dock and
  SID player keyboard.
