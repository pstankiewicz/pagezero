# Audit 70: release gate for 1.10.1 (regression only)

Branch `f195-audit70`, from `f28-int` at `934df345` (Merge f194-mcpfb39).
Scope: `git diff v1.10.0..HEAD`:

- `Controller.SetWarp` runs inside `WithHalted` under the debugger
  (`internal/ide/livemem.go`);
- `run`'s `settleRun` and the RUN hook cleanup (`internal/mcp/ti.go`,
  `debug.go`);
- the stopped-emulator answers of `wait_for_screen` and `type`;
- file lookup for spans and breakpoints (`internal/basiccost/locate.go`,
  `internal/mcp/srcfile.go`);
- span `from_source`/`to_source`, and the `from_sub`/`to_sub`/`sub` spans.

This is a regression-only check against 1.10.0, not a fresh sweep.

Totals: 3 bugs (B), 2 problems (P), 4 remarks (R).

How the probes worked: temporary tests, all deleted afterwards.

- MCP: the `newRig`/`liveRig` fake (`idetest.Session`), and real VICE
  (`PAGEZERO_VICE_TESTS=1`, `-sounddev dummy`).
- The same probe files were run on HEAD and on `v1.10.0`, in a scratch
  worktree that has since been removed.
- Spans: MCP `profile` on the built-in emulator, with the ROMs of the local
  VICE install.

No PageZero GUI was started. Every VICE process the tests started has ended
(checked with `pgrep`).

## Bugs

### R70-B1: `run` with `ti` continues twice, so a user breakpoint hit right after RUN is let go

`internal/mcp/ti.go:116` (`applyTI` calls `d.Continue()`), then
`internal/mcp/debug.go:290`, then `internal/mcp/ti.go:141-143` (`settleRun`
calls `d.Continue()` again).

`ide.Debug.Continue` is asynchronous. It starts a goroutine (`Debug.do` /
`doRun`) and returns before the session has resumed. `settleRun` then reads
`d.Status()`. That status still shows the RUN hook stop (`PC == $A871`,
same `Seq`) that `applyTI` has just continued. So `settleRun` sends a second
`Continue`.

That second `Continue` also waits in `doRun` for the breakpoint sync that
`tiHook()` started (it removes the hook from VICE), so it reaches the
session later still. If the program reaches a user breakpoint in that
window, the second `Continue` resumes it. If the session is still running,
the second `Continue` is a silent `ErrNotStopped`.

Reproduction:

- Fake: `run {ti: 5}`. The fake stops at `$A871`. After the first
  `Continue`, the fake stops at a user breakpoint at `$0810`.
  - HEAD: there were 2 `Continue` calls in every run (20 of 20). The user
    stop was resumed in 10 of 20 runs.
  - v1.10.0: there was 1 `Continue` and the user stop was kept, 20 of 20.
- Real VICE: the program is `10 a=ti` / `20 print a` / `30 goto 30`, with
  `set_breakpoint {file: "src/a.bas", line: 2}` and then `run {ti: 1000}`.
  `wait_stop {timeout_seconds: 15}` comes next.
  - HEAD: in 3 of 11 runs, `run` answered `session.state: "stopped"` at
    the breakpoint, but `wait_stop` then timed out, because the program ran
    on past the breakpoint.
  - v1.10.0: the breakpoint held in 8 of 8 runs.
- The READY stop (`stop_at_ready` with `ti`, with and without warp) held in
  11 of 11 runs, but it is exposed to the same race.

Why it is a regression: 1.10.0 continued once. The CHANGELOG entry for this
release says "A user breakpoint still stops it". Also, `run`'s answer can
report a stop that no longer exists.

Fix: `settleRun` must not act on a stop that `run` has already continued.
Either `applyTI` waits until the state leaves its stop (a new `Seq` or
running) before it returns, or `settleRun` takes the `Seq` that `applyTI`
continued and skips that stop. A conditional continue in the session
("continue if the current stop is still seq N") closes the window
completely.

### R70-B2: `wait_for_screen` refuses while stopped, even when the text is already on the screen

`internal/mcp/screen.go:688` (`stoppedRefusal` before the first read) and
`internal/mcp/debug.go:113`.

In 1.10.0 the screen was read while stopped (the description says "works
while the program runs or is stopped"), so text that was already on the
screen matched at once. HEAD refuses before it reads anything.

Reproduction:

- Real VICE: the program is `10 print "hello"`. Call `run {stop_at_ready:
  true}`, then `wait_stop` (it answers "BASIC ready", stopped at `$A480`),
  then `wait_for_screen {text: "hello"}`.
  - HEAD: `isError`, "The emulator is stopped ... Call resume".
  - v1.10.0: `found: true` at once.
- Fake (`liveRig`, stopped at a breakpoint with READY. on the screen):
  - `wait_for_screen {text: "ready"}`: HEAD refuses, v1.10.0 gives
    `found: true`.
  - `wait_for_screen {stable_ms: 300}`: the same.

Why it is a regression: "run with `stop_at_ready`, then check the output" is
the main way to test a BASIC program that ends. A stop at a breakpoint after
the output has been printed is the same case. To work around it, the agent
must resume, which runs the program past the stop it asked for. The new test
`TestStoppedEmulatorRefusesWaiting` locks the refusal in.

Fix: read the screen once. If the text (or `stable_ms`, which a stopped
screen meets at once) matches, answer `found: true` as before. Answer the new
stopped message only when it does not match, as an ok result with `found:
false` and the state, so that the timeout is not waited out.

### R70-B3: `type` refuses while stopped, although 1.10.0 typed into the buffer on purpose

`internal/mcp/keys.go:182` (the new refusal). The stopped-program handling
that it makes dead code is at `:220-224` and `:243-246`.

In 1.10.0, `type` on a stopped program fed up to ten keys into the KERNAL
buffer. When the text was longer, it said "The program is stopped, so the
buffer does not empty: call resume and type the rest". This is a common
debugging flow: stop before an INPUT, type the answer, then resume or step.

Reproduction:

- Real VICE: stopped at READY as in R70-B2, then `type {text:
  "list\n"}`. HEAD refuses. v1.10.0 gave `typed: 5`.
- Fake (`liveRig`, stopped at a breakpoint): `type {text: "abc"}`. HEAD
  refuses. v1.10.0 gave `typed: 3, left: 0`.

Why it is a regression: a working flow that 1.10.0 supported on purpose now
fails.

Fix: refuse only what cannot work while stopped: `wait: "read"`, or keys
beyond what the buffer has room for. Plain `type` keeps the 1.10.0
behaviour.

## Problems

### R70-P1: `settleRun` lets go of any stop at `$A871`, including a breakpoint of the user's own

`internal/mcp/ti.go:141`
(`st.Stop.PC == hookRun || st.Stop.Reason == debugger.ReasonOther`).

The PC test does not check whether `run` armed the hook. `armRunHook`
refuses `ti` when the user has a breakpoint at `$A871`. Without `ti`,
though, a user breakpoint there (the entry of BASIC's RUN, a natural place
to stop "when the program starts") is let go by every `run`.

Fake probe: `set_breakpoint {address: "$A871"}`, then `run`, and the stop
comes at `$A871`. HEAD sends 1 `Continue` and the program runs. v1.10.0
sends 0 and the program stays stopped (`reason: breakpoint`, `pc: $A871`).

The manual says "(at its own RUN checkpoint) is let go; only a breakpoint of
yours keeps it stopped".

Fix: let go of a `$A871` stop only when `run` armed the hook in this call
(`useTI && debug`), or only when the stop's point is the hook's point.

### R70-P2: `sub` (and `from_sub`) on a SUB that starts with a loop times only the last pass of the loop

`internal/basiccost/locate.go:174` (`SubEntry` takes the first BASIC line
with code). The span restarts at every start of the `from` line
(`internal/c64emu/lineprof.go:96`).

When the first body line of a SUB is the head of a `repeat`, `while` or
`do` loop, that BASIC line is also the target of the loop's jump back. Each
pass then restarts the span.

Probe on the built-in emulator: the program is `for i = 1 to 3: call
work(): next`, with `sub work()` / `repeat` / `k = k + 1` / `until k = 5` /
`k = 0` / `end sub`.

- `profile {sub: "work"}` gave `count: 3`, 5,449 to 5,880 cycles.
- The same SUB with `j = 1` before `repeat` gave 33,061 to 33,541
  cycles a call.

So the first figure is about one pass of the loop, not the SUB. Nothing in
the answer warns about this.

Why it is a problem: the option is new, so no old behaviour regresses. But
it gives wrong numbers in a common SUB shape, while it says "from its entry
to its exit, calls it makes included". Recursive calls of the same SUB also
restart the span (it times the innermost call).

Fix: for `sub`/`from_sub`, start the span on the GOSUB entry, not on every
start of the line. For example, count a start only when the previous line
was not inside the SUB, or use the GOSUB stack depth. Or refuse the span
(or warn) when the entry line is the target of a jump from inside the SUB.

## Remarks

### R70-R1: a stop typed in VICE's own monitor during `run` is now let go

`internal/mcp/ti.go:141` (`ReasonOther`). This is by design: it is how the
halt-at-reset stop is cleared. But it also resumes a stop that the user
made in VICE's monitor window (or through the text monitor) while `run`
was settling. Fake probe: HEAD resumes it, v1.10.0 keeps it. Worth one
sentence in the manual. The R70-B1 fix (act only on stops that came after
`run`'s own continue) narrows this too.

### R70-R2: the first target's source folder wins silently for breakpoint files

`internal/mcp/srcfile.go:39-47`. `findProjectFile` tries `<dir of
Sources[0]>/<file>` for each target in `pagezero.toml` order and takes the
first one that exists. It does not report a conflict. `src/a/main.asm` and
`src/b/main.asm` (two targets) both fit `main.asm`. The suffix search would
call that ambiguous, but the folder step returns the first target's file,
which may be the wrong target. Spans use only the current target's folder
(`costSrcDir`), so they are not affected.

Related: past `srcSearchMax` (20,000 entries) the walk stops. A second
match after the cap is not seen, so a name can be taken as unique when it is
not.

### R70-R3: a breakpoint kept "as given" can become impossible to clear by the same argument

`internal/mcp/debug.go:502-508`. `set_breakpoint {file: "util.sbas"}` with
no match keeps `util.sbas:N`. If a file whose path ends in `util.sbas`
appears later (it is created, or the agent writes it), `clear_breakpoint`
with the same argument now maps to that file. The kept `util.sbas:N` then
cannot be cleared by name. A fix: try the argument as given against the
existing breakpoints before mapping it.

### R70-R4: manual and CHANGELOG wording

- CHANGELOG `### Fixed`, first bullet: "A user breakpoint still stops
  it". This is not true while R70-B1 and R70-P1 stand.
- manual 3.5: "one that fits none says the path is from the project root
  and lists the target's files with code". That holds for spans. For
  `set_breakpoint`/`clear_breakpoint`, no match is a `warning` and the
  breakpoint is kept, with no file list.

## Checked and found fine

- `Controller.SetWarp` under the debugger:
  - `Session.hold` returns a no-op release when the session is already
    stopped (`session.go:460-465`, `:500-502`), so a breakpoint stop or a
    pause is never released by `SetWarp`. Fake probe: stopped at a
    breakpoint, `SetWarp(true)` gave 0 `Continue` calls and the state stayed
    stopped.
  - `releaseFunc` does not resume when a public stop came during the hold.
  - The Ping-induced stop is not published while `wantHold` is set.
  - No deadlock: `SetWarp` takes `opMu` once. The `set` callback does not
    take `opMu`. `wait_for_screen`'s deferred `SetWarp(false)` runs after
    its reads, not inside one.
  - A debugger aimed at a drive (`TargetUnit() != 0`) keeps the 1.10.0
    path.
- Warp from the IDE UI: no UI path calls `Controller.SetWarp`. The emulator
  panel's warp is the built-in `emu.Session.SetWarp`. VICE warp in the GUI is
  the start option (`WarpUntilStart`) and the guest-boot `endGuestBoot`
  (`deps.SetWarp`). Both are unchanged since 1.10.0.
- `settleRun` keeps stops of every other reason: breakpoint (so the R69-B2
  boot breakpoint stays), BASIC error, the READY stop of `stop_at_ready`,
  pause, step and program start. The RUN hook is removed on every path
  (the deferred `tiHook`). `TestRunTILateLeavesRunning` passes.
  `TestRealDriveTIWarp` passes on real VICE.
- `applyTI`'s `atStart` only adds a stop at `$A871` that is already present.
  `armRunHook` refuses when the user has a breakpoint there, so with `ti`
  that stop is the hook's.
- `wait_for_screen` and `type` right after `run` while the machine boots: the
  debugger state is running, so there is no refusal. The boot-gate tests pass.
  MCP `run` never uses the built-in emulator, and `profile` on the built-in
  emulator does not use these tools.
- Breakpoint paths:
  - `project.CheckRelPath` still runs on the argument before the lookup, so
    absolute paths, `..`, drive letters (`:`) and backslashes are refused
    exactly as in 1.10.0. The backslash replacement in `findProjectFile` is
    never reached from `setBreakpoint`.
  - Every result of the lookup lies inside the project: from `p.Resolve`, or
    from `WalkDir` under `p.Root` (symlinked folders are not followed).
  - A path that exists from the root is used unchanged, so existing callers
    behave as before. A name that matches nothing is kept as before (now
    with a `warning`).
  - `GOOS=windows go vet` passes.
- Span lookup:
  - `ResolveLine` now delegates to `Locate` with no folder, and it has no
    callers outside tests. An exact project path and a BASIC line number
    resolve as before (`fileKey` folds case and backslashes, as before).
  - The suffix match needs a `/` boundary, so `s.sbas` does not match
    `subs.sbas`.
  - `Locate` only matches files of the build, so a path cannot escape.
    `srcLinesOf` reads only build-listed files through `p.Resolve`, capped by
    `ReadCapped`, with at most 8 lines of 60 characters.
- `SubExit`/`SubEntry` index bounds: `l >= s.Line >= 1`, `min(s.End,
  len(cs))`. A SUB that fits one BASIC line is refused. Calling the same
  SUB twice gives `count` equal to the number of calls.
- Tests: `go test ./internal/mcp ./internal/basiccost ./internal/ide` and
  `go test -race ./internal/basiccost` pass. `go test -race` of the
  run/ti/span/breakpoint tests in `internal/mcp` passes.
  `PAGEZERO_VICE_TESTS=1 go test -run '^TestReal' ./internal/mcp` passes
  (69.6 s).
