# Audit 69: release gate for 1.10.0 (regression only)

Branch `f188-audit69`, from `f28-int` at `377d2cf3` (Merge f185-fix68m).
Scope: `git diff 06c974fa..HEAD`, which is everything merged after audit 68:

- the structured BASIC fixes for R68-B1 to B4, P1, R1 to R3 and R6;
- run-order DIM warnings, keyword-name errors, the FOR info `for-once` and
  `var const` (with editor highlighting, hover and completion);
- the BASIC line cost in the gutter and the BASIC line profile (built-in
  emulator `lineprof.go`, sampled on VICE), the BASIC Profile panel, MCP
  `basic_cost` and `profile`, and ROM routine names;
- the MCP changes: the start gate, `until_ready`, build info, the warnings
  summary, `warp`, `ti`, `answer_keys`, `type` `wait`, the autostart check,
  and `wait_for_screen` up to 600 s with `stable_ms`.

This is a regression-only check, not a fresh sweep. It also re-checks that
the audit 68 findings are fixed.

Totals: 3 bugs (B), 4 problems (P), 6 remarks (R).

How the probes worked: temporary tests, all deleted afterwards.

- Structured BASIC: the same sources were compiled by v1.9.0, by `06c974fa`
  (the audit 68 state) and by HEAD, in scratch worktrees that have since been
  removed. Each listing was tokenized and run for 600 frames on the built-in
  emulator (`internal/c64emu`) with the real KERNAL and BASIC ROMs of the
  local VICE install. That makes 73 programs in three sets.
- MCP: probes used the `liveRig` fake and real VICE (`PAGEZERO_VICE_TESTS=1`,
  `-sounddev dummy`).

No PageZero GUI was started.

## Bugs

### R69-B1: DATA right after THEN in a constant one-line IF is now found by READ

`internal/lang/sbasic/compile.go:612` (`keepData`), called at `:596` (a
false `constIf`) and `:665` (`deadLine`). The true path is at `:605`
(`c.stmts(rest)`).

On the C64, READ looks for DATA only at the start of a statement: at the
start of a line or after a colon. A DATA token right after THEN is part of
the IF statement, so READ never sees it. The fix for R68-B3 keeps every DATA
token of dropped code and emits it as a statement of its own. Each case below
was run on the ROM:

- `const d = 0` / `if d then data 7` / `data 3` / `read a` / `print "r";a`:
  - 1.9.0: `10 if 0 then data 7`, prints `R 3`;
  - HEAD: `10 data 7:data 3:...`, prints `R 7`.
- A one-line `if x then data 5` inside a dropped block (`if d then` / `if x
  then data 5` / `end if`): 1.9.0 prints `R 3`, HEAD prints `R 5`.
- `if d then if x then data 5` (nested on one line): the same, `R 3` against
  `R 5`.
- The constant-true path does the same: with `const d = 1`, `if d then data
  7` gives `R 3` in 1.9.0 and `R 7` in HEAD. HEAD emits the tokens after THEN
  as statements, so the DATA moves to the start of a statement. This was
  already so at `06c974fa`, so audit 68 missed it. It is still a change of
  output against 1.9.0.

`if d then print: data 7` (DATA after a colon) is right in all three
versions (`R 7`).

Why it is a regression: READ gets other values than in 1.9.0, and nothing
warns about it.

Fix: in `keepData`, keep a DATA only when it starts a statement, that is,
when the token before it is a colon. In `deadLine`, the first token of the
line also counts. On the true path, a DATA right after THEN must stay
unreachable. Emit `if 1 then data ...` as written, or drop that DATA (READ
never sees it).

### R69-B2: `run` waits up to 120 s and reports "not started" when a breakpoint stops the boot

`internal/mcp/debug.go:265` (the call of `waitAutostart`) and
`internal/mcp/screen.go:739` (`waitAutostart`; `bootWait` at `:733`).

The new autostart check polls the start gate while the program is stopped.
A program stopped at a breakpoint never opens the gate.

Probe on real VICE:

1. `set_breakpoint $EA31` (the KERNAL IRQ, a common breakpoint when
   debugging a raster routine), then `run`.
2. VICE stops at the breakpoint during the boot, as it should.
3. `run` blocked for 2 min 2 s. Then it answered `isError: true`,
   `"started": false`, `"autostart": "not started"` and "Call stop and run
   again".

The session was in fact stopped at the agent's breakpoint. The BASIC banner
was never drawn, so the wait ran for the full `bootWait`. In 1.9.0 (and at
`06c974fa`), `run` returned `started: true` at once, with the session state
`stopped`.

Why it is a regression: every breakpoint that fires before RUN (in the
KERNAL, BASIC or IRQ code) now turns a working start into an error. An MCP
client with a 60 s tool timeout gives up first, and the message tells the
agent to restart.

Fix: end the wait (as started, or with a separate `stopped` answer) as soon
as the debugger is stopped (`ctl.Debug().Status().Stopped()`). Count the
autostart time only while the CPU runs.

### R69-B3: `wait_for_screen` `stable_ms` never matches while a cursor blinks (INPUT, READY)

`internal/mcp/screen.go:683` (the raw screen codes are compared).

The codes that are compared include bit 7, the reverse flag. The KERNAL
blinks the cursor by flipping that bit every 20 jiffies (about 333 ms). So a
screen with a cursor changes at least three times a second.

Probe on real VICE: the program is `10 print "hello"` / `20 input a$`.

- `wait_for_screen {text: "hello", stable_ms: 1000, timeout_seconds: 8}`
  gave `found: false`, `stable: false` after 8 s.
- `stable_ms: 300` gave the same.

A program that waits at INPUT, or that has ended at READY, is the most common
case of "wait for the screen to settle". The `liveRig` test passes only
because the fake has no cursor.

Why it is a bug: this is a new option, so no old behaviour regresses, but it
does not work in its main use.

Fix: leave the cursor cell out of the comparison (mask bit 7 at the cursor
position from $D1/$D3, or skip that cell while $CC is 0). Another option is
to compare `codes & 0x7F` and document that a change of reverse alone does
not count.

## Problems

### R69-P1: the R68-P3 fix takes "armed" for "armed by run": a wait's own stop at READY can stay armed

`internal/mcp/debug.go:563` (`runArmed := s.readyAt.end != 0`).

`readyAt` is set by every `armReady`, whether `run` or `wait_stop` called
it. A `wait_stop` `until_ready` that ends because of another stop leaves its
own stop armed. The next `until_ready` wait then takes it for the run's stop.

Probe (`liveRig`, `run` without `stop_at_ready`):

1. `wait_stop {until_ready: true}` returns on a breakpoint at $0810.
2. `resume`.
3. `wait_stop {until_ready: true, timeout_seconds: 1}` times out. The
   answer has `ready_stop_disarmed: false` and the message "The stop at READY
   that run armed (stop_at_ready) stays armed". Run armed nothing. The
   breakpoint at $A84B stays.

This is the case that the CHANGELOG says no longer happens ("removes a stop
at READY it armed itself, so it no longer fires on a later END").

Fix: keep a flag `readyByRun`, set by `run` `stop_at_ready` and cleared by
`disarmReady`, and test that flag instead of `readyAt.end`.

### R69-P2: CHANGELOG [Unreleased] has duplicate bullets and repeated headings

`CHANGELOG.md:11-61`. The section becomes the GitHub release notes:

- `### Fixed` (`:34` and `:53`) and `### Documentation` (`:40` and `:60`)
  each appear twice. The last `### Documentation` is empty.
- The PETSCII Unicode bullet is there twice under Added (`:26` and `:32`).
- The constant IF, const expression and folding bullets are under Added
  (`:27-29`) and again under Documentation (`:43-45`, older wording).
  Audit 68's R68-R2 asked to move them out of Documentation, but they were
  copied instead.
- The `wait_for_screen` gate and `wait_stop` `until_ready` bullets are under
  Fixed (`:37-38`) and again in their old wording in the second Fixed
  (`:56-57`). The old `:57` contradicts `:38` about what is disarmed.

Every bullet is within 400 characters (the longest is 379).

Fix: one heading of each kind, drop the older copy of each duplicate, and
drop the empty heading.

### R69-P3: BASIC Profile panel: the mouse wheel cannot scroll the list

`internal/ui/bcpanel.go:331` (the wheel changes `p.top`) and `:381` (every
layout calls `p.reveal()`).

The wheel moves `top` by 3 rows. In the same frame, `reveal()` moves `top`
back so that the selected row is visible. With the selection on row 0 (the
default after every result), a wheel step down sets `top` to 3, and
`reveal` puts it back to 0. The list only moves with the keys, or by
clicking rows at the edge.

This is a new panel, so nothing old breaks. It breaks
`docs/ux-principles.md` 6 ("keyboard first, mouse friendly"). Other result
panels call `reveal` only after a key move.

Fix: call `reveal()` from `move` and after a sort or rebuild, not on every
layout.

### R69-P4: the start gate for $0801 machine code (R68-P2) still depends on catching a short window

`internal/mcp/screen.go:257-270` (`startedNow`).

Since this diff, the gate also decides `run`'s "autostart not started" error
and whether `type` refuses. Before, it only decided whether
`wait_for_screen` matched.

The new check is: the head bytes are at $0801, and BASIC runs a line or the
PC is in the program. That covers a program that keeps its SYS stub. It
misses one that clears the zero page and also overwrites its stub (an
unpacker that decrunches over $0801). For such a program the gate opens only
if a poll falls between RUN leaving the keyboard buffer and the program's
first write.

`liveRig` probe: RUN in the buffer at the start, then $2D/$2E and $3A set
to 0, $C6 set to 0 and $0801-$0808 changed. `run` answered `isError`,
`autostart: "not started"`, and `type` refused.

On real VICE the same program (it clears $02-$FF and writes $EA over
$0801-$0808) opened the gate in 13 of 13 runs, because the 20 ms polls catch
the moment when RUN has been read. So this is a risk, not a confirmed
failure.

Fix: once the BASIC prompt was seen and RUN has left the buffer, accept any
change of VARTAB or of $0801-$0808 as the start too. Or let the "not
started" error say that the check is a guess (as for `already_ready`), and
do not refuse `type` on a closed gate when VARTAB was valid once.

## Remarks

### R69-R1: the R68-R6 fix covers STOP but not END

`internal/lang/sbasic/compile.go:935` (`endsInStop`).

CONT also continues after END. Probe: `print "a"` / `end` / `lbl:` / `sub
bar` / ... HEAD gives `10 print"a":end` / `20 print"b":return`, so CONT runs
into the body and stops with ?RETURN WITHOUT GOSUB. With STOP, the jump-over
line is kept (checked).

### R69-R2: a constant-false one-line IF drops the text after THEN without checking it

`internal/lang/sbasic/compile.go:596`.

`const d = 0` / `if d then goto nowhere` was the error "there is no label
nowhere" in 1.9.0. Now it compiles silently. `if "Ab" < "aB" then print "r1"
else print "r0"` was an ELSE error in 1.9.0. Now the line is dropped with no
error.

This was already so at `06c974fa`. R68-B4 was fixed only for line numbers.
The manual says dropped code is not compiled, so this is a remark.

### R69-R3: `var const` values are lost after CLR

`clr` erases the variables that the program start assigned. Probe: `var
const v = 4` / `clr` / `print v` prints `R 0` on the ROM. The manual's `var
const` paragraph (manual.md:1947) does not say so. A program can also assign
to a `var const` with no warning.

### R69-R4: a BASIC line profile hides the routine profiler's heat on asm blocks in .sbas files

`internal/ui/profile.go:90`.

While a BASIC line profile is kept, `heatAt` returns the BASIC heat for
every line of a BASIC or .sbas document. So the asm block lines of a .sbas
file (template `sbasic-asm`) lose the heat of the routine profiler. Clear
the BASIC profile to get it back.

### R69-R5: the gutter keeps closed documents in `bc.snaps` until the map outgrows `docs`

`internal/ui/basiccost.go`, `basicCostFrame` (the cleanup runs only when
`len(u.snaps) > len(s.docs)`).

If a BASIC file is closed and another opened, the old `*openDoc` and its
static cost stay in the map. This is bounded by the number of open
documents, so it is not a leak that grows. It does hold the buffer of a
closed file. Clean up on close, or whenever an entry is not in `docs`.

### R69-R6: the Polish column heading "Uruchomienia" is wider than its 80 dp column

`internal/ui/bcpanel.go` (`cW = 80 dp`; `bc_col_starts` in pl.toml). With the
sort arrow, it needs about 100 dp at 12 sp. This was not seen on screen,
because the GUI was not started. Check it on a Polish screenshot, or use
"Starty" or "Wejścia".

## Audit 68 findings, re-checked

- R68-B1 (string order in PETSCII): fixed. Compared with v1.9.0 on the ROM,
  block form: `a$ < "B"`, `"{red}" < "a"`, `"\" = "|"`, `"Ab" < "aB"`, `"a"
  = "A"`, `"abc" > "ab"`, `"" < "a"`, `"x" + "y" = "xy"`, `"£" < "a"`. All
  print the same. Strings with `{…}` fold only when the two texts are the
  same.
- R68-B2 (fractions and AND/OR/NOT): fixed. `foldCond` is strict now, and
  `word16` floors. These print the same as 1.9.0 on the ROM: `0.1+0.2 =
  0.3`, `not -1.5`, `half and 1`, `1e10+1 = 1e10`, `-32768 and -1`, `not 0 =
  -1`, `7 / 2 = 3.5`, `-7 / 7 = -1`, `not 1.5`, `5 > 4 > 0`, `(1 = 1) = -1`,
  `2 - 3 and 1`, `not (2 > 1) or 4`, `100000 * 100000 = 1e10` and
  `2147483647 + 1 > 0`. In all, 24 conditions print the same in both
  versions.
- R68-B3 (DATA in dropped blocks): fixed for DATA at the start of a
  statement. These print the same as 1.9.0: block IF/ELSE, ELSEIF chains
  (`1 2 3` in order), a true IF with DATA in ELSE, and DATA after a colon on
  one line. DATA right after THEN is broken, see R69-B1.
- R68-B4 (`if 1 then 100`): fixed. It is the `sb_no_numbers` error again on
  both paths.
- R68-P1 (RESTORE before a sub): fixed. The jump-over line stays, and the ROM
  prints `R 5` as in 1.9.0.
- R68-P2: see R69-P4.
- R68-P3: fixed for the run's stop (the test passes). The ownership is still
  wrong, see R69-P1.
- R68-R1 (`list 10-20`): fixed. The listing and the ROM output are the same
  as in 1.9.0.
- R68-R2 (CHANGELOG order): not fixed, see R69-P2.
- R68-R3 (`sb_const_expr` text): fixed. There are now specific messages (var,
  pow, frac, div, range), and the general one no longer says "this part does
  not".
- R68-R6 (STOP before a routine): fixed for STOP, not for END (R69-R1).

## Checked and found fine

- Structured BASIC against 1.9.0 on the ROM, with the same output: FOR with
  a const end and STEP, DEF FN, GET/INPUT/READ, OPEN/PRINT#/CLOSE, LET, `ti`
  and `st` in expressions, TAN, long names (`score`), a jump-over before a
  sub after STOP, and `goto` to a label before a sub.
- New compile errors on valid programs: none. The 15 `.sbas` files in
  `internal/lang/sbasic/testdata` and `internal/templates` give the same
  diagnostics in v1.9.0 and HEAD, except the improved const message. The
  listings differ only by audit 68's planned changes.
- `keywordNames`: `step = 1` was a ?SYNTAX ERROR at run time in 1.9.0 and is
  now a compile error, which is an improvement. `ti`, `ti$` and `st` are
  exempt. Dialects skip the `=` and statement checks.
- `var const`:
  - it is emitted at the start, before the jump-over `goto` of a leading sub
    (`10 v=9:goto 30`);
  - under `#pack off` too;
  - a label before it lands after the assignment;
  - DIM with a `var const` size works;
  - a string or number type mismatch is an error;
  - it gets a short name like any other name;
  - checked on the ROM (`R 1 R 2 R 3`, `HI 7`, `R 9`).
- Run-order DIM warning: `AssistChecksRoutines` changes only lines made
  entirely of routine bodies. The rest is the same as `AssistChecks`.
- `basic.Tokenize`: it only adds `ListLen` and `Tokens` (a counting hook).
  The PRG bytes are unchanged (`go test ./internal/lang/basic` passes).
- Line profile hook when off: there is one nil check and two assignments per
  instruction. `BenchmarkRunFrame` and `BenchmarkRunFrameBusy`, HEAD against
  `06c974fa`, interleaved three times: 607-625 against 608-639 µs/frame and
  527-534 against 537-544 µs/frame. That is within noise on a loaded machine
  (a foreign verify was running), and there are 0 allocations. A KERNAL trap
  `continue`s, so its cycles are not counted twice.
- Gutter: the BASIC cells use the existing info column width (14
  characters). The LIST length (3 digits, up to 4 at most) and `+255` fit.
  The columns hide below 60 characters of text (`infoFits`), as for
  assembler. The text caches are bounded (1000 numbers, 4096 addresses). The
  worker runs only after a 150 ms quiet time, and not at all while the text
  does not change, so there is no idle work.
- BASIC Profile panel:
  - keys: arrows, PgUp/PgDn, Home/End, Enter opens the source line, Esc
    closes, S sorts, P switches lines and SUBs;
  - empty, measuring, no-lines and no-SUBs states with the Start button;
  - disabled reasons for Start, Stop and Clear, in the tooltip and the menu;
  - screen reader names for rows and the panel;
  - EN and PL keys (`go test ./internal/i18n` passes, and the Polish plurals
    are right).
- MCP, on real VICE: `run` with `warp: true` gives about 680 jiffies a
  second, a later plain `run` gives 60, and `wait_for_screen` `warp` goes
  back to 60 afterwards. This is the same with `warp_until_start` on and
  off. `run` `debug: false` with `ti` gives "after the start" and the
  program saw TI. `type` right after `run` lands after the autostart's RUN
  (4 of 4). At the moment `run` returns, RUN has been read and the program
  is about to run (the gate state was checked with `pause`).
- `PAGEZERO_VICE_TESTS=1 go test ./internal/mcp -run '^TestReal'` and
  `PAGEZERO_VICE_TESTS=1 go test ./internal/gametest -run TestReal` pass, as
  do `go test ./internal/mcp` and `go test ./internal/ui -run Basic`.
- `warnings` summary: errors are always in `problems`. `capProblems` keeps
  errors first. `build` and `run` validate `warnings` and `severity`.
- Races: `go test -race` passes for `internal/basiccost`, `c64emu`, `emu`,
  `buildinfo`, `profiler`, `lang/basic`, `lang/sbasic`, `cli`,
  `editor/view` and `langedit`. `go test ./internal/mcp` passes.
- Profiler: ROM names apply only where the source implements `ROMNamer`
  with ROM names set, and only MCP `profile` sets them. So the GUI
  profiler's routine names are unchanged.
- `profile` on VICE: the sampler goroutine ends when the session ends
  (`PeekBasicLine` gives `ErrNoSession`). `shutdownRun` and every new start
  drop the old one.
