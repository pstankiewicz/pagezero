# Audit 75: release gate for 1.10.4 (regression only)

Branch `f28-int` at `fb743550`, main checkout, read only.
Scope: `git diff d2300891..fb743550` (35 files, about 1750 lines). Audit 74
covered everything up to `d2300891`. The merges of
`git log --first-parent d2300891..fb743550`:

- f235-gtlong: game test `max_frames` up to 216000, `[[screenshot]]` steps,
  MCP `game_test` deadline scaling (`internal/gametest`,
  `internal/mcp/gametests.go`, `internal/ui/gametests.go`);
- f236-gonewhy: emulator end reasons (`internal/mcp/gone.go`), `explainGone`
  in `runTool` (`internal/mcp/protocol.go`), `Controller.EmulatorEnd`
  (`internal/ide/controller.go`), `readFailed`;
- f237-pausedscreen: paused `screen` png from VICE's last frame, `cropMemory`
  fallback (`internal/mcp/screen.go`);
- f238-multiserver: binmon `write` keeps the connection on an expired
  deadline (`internal/vice/binmon/client.go`), `Debug.Pause` waits for run
  commands on their way, `RunPending`/`Current`, MCP `pause`/`resume` wait up
  to 15 s (`internal/ide/syncgate.go`, `debug.go`, `internal/mcp/debug.go`);
- CHANGELOG, README, manual, HANDOVER, progress.

This is a regression-only check, not a fresh sweep. Findings not reproduced
are marked PLAUSIBLE.

Verdict: **ready after two small fixes (P1, P2)**. No blockers. One should-fix
bug, reproduced (P1: a start that fails at attach is reported as a SIGKILL
"macOS memory pressure" kill), two documentation problems, eight remarks.
Targeted tests pass.

How the probes worked: an exported copy of `fb743550` (`git archive`) in a
scratch folder, with a temporary test there (removed afterwards); nothing in
the repository was changed except this file. No GUI, no VICE, no x64sc was
started.

Tests run (`-count=1 -race`, main checkout): `internal/vice/binmon`,
`internal/gametest`, `internal/ide -run 'Pause|Sync|Gate|Current|Emulator|Monitor'`,
`internal/debugger -run 'Late|Pause'`,
`internal/mcp -run 'Gone|Screen|GameTest|Pause|Resume|Explain|ReadFailed'`:
all ok. `GOOS=windows go vet` of `internal/mcp`, `internal/gametest`,
`internal/vice/binmon`: clean (the `syscall.SIG*` names and
`WaitStatus.Signaled` exist on Windows).

## Checks that passed

- binmon stream after a timed-out write: `write` checks `ctx.Err()` under
  `wmu` before anything is sent, and keeps the connection only for
  `n == 0 && os.ErrDeadlineExceeded`; a partly written frame still closes it.
  Go returns the bytes really accepted by the kernel (also on Windows, where a
  cancelled overlapped send reports `qty`), so `n == 0` means nothing went
  out. Request ids come from a counter that skips 0 and `EventID` and only
  wraps after 2^32 calls; every failed or timed-out call `forget`s its id, and
  `deliver` drops a response whose id has no waiter. A late answer to an
  earlier request therefore can never be taken as the answer to a later one.
  `Call` always has a deadline (`DefaultCallTimeout`), so the "no deadline"
  branch that clears the write deadline is only reached through `CallMulti`
  callers with their own deadline; fine.
- `debugger.resumeWith`: a resume whose write now fails with a deadline error
  (instead of closing) puts the session back to Stopped with the same stop
  (same `Seq`), so `Debug.Current` is still satisfied. `hold` with an expired
  context fails before the halting Ping is written, so VICE is not left
  halted (`TestLateReadKeepsTheSession`).
- `Debug.Pause` / `doRun`: `runs.begin` on the caller's goroutine,
  `defer runs.end()` inside the job, so `end` runs on an error return and on a
  panic (the defer unwinds before `do`'s recover). `Pause` waits in its own
  goroutine (`Debug.do`), holding no lock: no deadlock with `opMu`, `d.mu` or
  the breakpoint `gate`. Every run command of every session type (VICE,
  built-in `emu.Debugger`, Xemu, drive) returns once the resume is sent; none
  waits for the next stop, so `Pause` cannot wait for the stop it is meant to
  cause. The worst case is `runs.wait` using up the job's 15 s and then a new
  15 s for `sess.Pause`, i.e. 30 s on a hung VICE, in the background.
- `Debug.Current` compares `Seq`; every session type keeps `Seq` on copies of
  the last stop (JAM upgrade, stopwatch reset, register edits, Xemu register
  writes) and pushes the event after setting `last`, so `Current` cannot stay
  false while the program is stopped and quiet.
- `explainGone`: only error results; skipped when the text already has a
  note; `goneNote` is empty while `Status.Running || Status.Busy`, so a note is
  never added while a new emulator runs or builds. `game_test` returns
  `okResult` (also on failures), so its emulator's errors are not touched.
- Screenshot paths: `Shot.check` and `ShotFile` use `project.CheckRelPath`
  (no `..`, backslashes after the `\` to `/` swap, colons, drive letters, UNC,
  device names), the `build/` prefix (case-folded on macOS and Windows), the
  `.png` suffix, and `project.Inside`, which resolves symbolic links of the
  existing prefix (`TestShotEscapes` covers a link under `build/`). `Lstat`
  refuses a non-regular target; `WriteAtomic` renames over a link instead of
  following it. Picture: `animcap.Picture` checks the frame against
  `len(Pixels)` and masks every index to 0-15; `pictureOf` caps 1024x1024;
  binmon bounds the body (`MaxDisplayBytes`).
- `max_frames`: `Validate` refuses negative values and values over 216000;
  `gameTestDeadline` adds 5 ms per frame over 60000, capped at one hour.
- CLAUDE.md: no regex added, no listener, no ROM bytes; the new UI string
  `gt_shot` is in `en.toml` and `pl.toml` (and the `.z` files changed with
  them); the real-VICE tests run with `sound: false` (`-sounddev dummy`).

## Blockers

None.

## Should fix

### R75-P1: a run that fails after VICE started is reported as "killed by SIGKILL ... macOS kills processes under memory pressure"

`internal/ide/controller.go:1297-1300` (`c.lastLive = nil` at launch),
`:1459-1467` (attach failure: `l.byUs.Store(true)`, `sess.Stop()`), `:1482-1483`
(`c.lastLive = l` only on success), `:1702-1729` (`EmulatorEnd`), and
`internal/mcp/gone.go:93-115` (`endReason`: `end.Err` is checked before
`st.Kind == KindCrashed`).

Scenario: `run` launches VICE, then the attach (or `StartEntry`, `startProg`,
a loader, a cancel while starting) fails. The controller stops VICE itself;
`vice.Session.Stop` asks it to quit over the monitor and kills it when that
does not work (which is likely exactly when the monitor is the problem, for
example on the loaded multi-server machine of f238). The `live` that carries
`byUs` was never stored in `c.lastLive`, so `EmulatorEnd` sees `l == nil`,
`ByUs == false`, and returns the kill as `Err`. `endReason` then says the
emulator was killed by SIGKILL and suggests macOS memory pressure, and the
real cause (the attach error in `st.Err`) is never shown. Through
`explainGone` this is appended to `run`'s own refusal (its text contains
"the emulator has exited" when the attach saw VICE go) and to every later
refusal.

Reproduced (scratch copy, MCP rig with `Attach` failing and the fake session
ending with the `ExitError` of a `kill -9`ed shell): `registers` answers
"There is no debug session. ... The emulator has ended: it was killed by
signal SIGKILL with no exit code (macOS kills processes under memory pressure
this way, and so can another program or the user). VICE printed nothing."

Fix: store `c.lastLive = l` as soon as `l` is made (before `startDebug`), or
record on the controller that a start failure stopped the emulator (every
`_ = sess.Stop()` after launch in `run`) and report `ByUs` for it; and in
`endReason` prefer `st.Kind == KindCrashed && st.Err != nil` over `end.Err`
when `end.ByUs`. Add the rig test above (attach fails, exit by signal; the
note must name the attach error and not SIGKILL).

### R75-P2: manual section 3.5 still says a paused `screen` png is drawn from memory

`docs/manual.md:722-735`.

The `screen` entry says the picture of a stopped program "is drawn from the
memory the VIC reads now ... so it always matches the text", that `source` is
`memory` for it and that the `note` says raster splits are not shown. Since
f237 a paused picture is VICE's last frame (`source` `vice`, 320x200, with the
"previous frame" note), and `memory` is only the fallback. The tool
description and the CHANGELOG were updated, the manual was not
(ux-principles 1.6).

Fix: rewrite the paragraph: both running and stopped pictures are VICE's last
frame, 320x200 (row 0 is raster line 51); stopped pictures carry a note that
lines around the raster line of the stop can be from the previous frame;
`source` `memory` (with its note) only when VICE's frame cannot be read.

### R75-P3: game test screenshots are documented "with the border", but they are the 320x200 window

`internal/gametest/shot.go:29-30`, `docs/game-tests.md:79` and `:108`.

`Driver.Screenshot` uses `animcap.Picture(disp, true, nil)`, which cuts the
inner area (`InnerWidth` x `InnerHeight`, 320x200 on VICE 3.10), the same
crop the MCP `screen` png now documents as "320x200, no border". The comment
and both places in `docs/game-tests.md` say "the visible area with the
border". A user who checks the border colour in a screenshot does not find
it. `TestRealScreenshot` only checks at least 320x200.

Fix: say "the 320x200 display window, no border" in the comment and the
docs (or, if the border is wanted, pass `crop = false` and cut the visible
384x272/384x232 area instead, then update the MCP description to match).

## Remarks

- R75-R1: the duplicate-file check of `[[screenshot]]` runs at parse time,
  before the caller sets `ShotName`, so default paths are compared as
  `build/gametest/shot-fN.png` (`internal/gametest/format.go:337-350`). An
  explicit `path = "build/gametest/lives-f5.png"` next to a default step at
  frame 5 in `lives.gametest.toml` passes and both write the same file (the
  later wins; the result lists the path twice). Two test files with the same
  base name in different folders also share default names. Fix: compare the
  default paths with the file's base name (pass it to `ParseMax`, or check in
  `Play` before the replay), or put the default under the test's folder.
- R75-R2: settings cap semantics are uneven (`internal/gametest/play.go:79-82`).
  A cap below 60000 lowers every test, also one with its own `max_frames`; a
  cap of 60000 or more never applies to a test that sets `max_frames`, and
  never raises a test without it. Settings still accept up to 1000000
  (`settings.MaxGameTestFrames`) while a test may not go past 216000.
  Lowering `HardMaxFrames` from 1000000 to 216000 also makes a file with
  `max_frames` in 216001..1000000 a parse error; in 1.10.3 such a file ran
  when the settings cap was raised. CHANGELOG lists this only under Added.
  `docs/game-tests.md:116-117` says the cap "lowers the limit of a test
  without its own `max_frames`", which leaves out the below-60000 case. Fix:
  document the rule as it is (or make the cap a plain ceiling for all tests),
  cap the setting at 216000, and add a Changed line for the lower maximum.
- R75-R3: MCP `pause` waits the full 15 s (was 5 s) when the session ends
  during the call: `Current` is true for a closed or exited session but
  `Stopped` is false (`internal/mcp/debug.go:475-477`). Fix: end the wait also
  on `!st.Active || st.State == debugger.Exited`.
- R75-R4: `syncGate.wait` waits until no run command is outstanding, not only
  for those asked for before the `Pause` (`internal/ide/syncgate.go:43-54`). A
  step or continue asked for right after `Pause`, before the pause goroutine
  reaches `runs.wait`, is then sent first. With the program running, those
  commands fail with "not stopped", so the result is the same; the comment of
  `Pause` should not promise more. A step held on autorepeat can delay a
  `Pause` until the run commands stop overlapping (at most the job's 15 s).
- R75-R5: `lastOut`/`lastLive` are only set by VICE runs. After a run on the
  built-in emulator, x16 or Xemu, a refusal that matches a marker gets the
  note of the previous VICE (its end reason and its last output). The same
  happens after a `run` whose build failed: the note describes the emulator
  before. `goneNote` worked like that before, but `explainGone` now adds it to
  many more refusals. Fix: clear `lastOut`/`lastLive` (or set them) on every
  run that starts or fails to start an emulator.
- R75-R6: `readFailed` says "Pause the program first." for a read that ran
  out of time while the program is paused (the loaded-machine case f238 is
  about) (`internal/mcp/gone.go:179-185`). Fix: for
  `context.DeadlineExceeded`, say that VICE answered too slowly and to try
  again.
- R75-R7: with the binmon change a VICE that stops reading (its socket buffer
  full) no longer loses the connection at the first write timeout; each later
  call waits its own deadline. Response timeouts behaved like this already,
  so the IDE's hang handling does not get worse, but nothing now ends a
  session whose monitor never answers again except the user's Stop.
  Acceptable; worth a line in the manual's "What was and was not verified".
- R75-R8: `Validate` messages: "max_frames -1 must be between 1 and 216000"
  (0 is allowed and means the default) and a negative screenshot frame is
  reported as "out of order" (`internal/gametest/format.go:263-264`, `:340-342`).
  Wording only.

## Order of work

1. R75-P1 (store `lastLive` early or mark start-failure stops; prefer the
   crash reason), with the rig test.
2. R75-P2 and R75-P3 (documentation).
3. Remarks when convenient; R75-R1 and R75-R2 first.
