# Audit 73: release gate for 1.10.3 (regression only)

Branch `f223-audit73`, from `f28-int` at `f8b18b62` (Merge f220-hls19).
Scope: `git diff 3dfc0810..f8b18b62` (67 files, about 3600 lines), the merges
of `git log --first-parent 3dfc0810..f8b18b62`:

- `answer_keys`: `until_text` checked before each feed, settle only on the
  next input wait, take-back of unread keys, `buffer_left`, hook removal
  before the final Continue (`internal/mcp/answer.go`,
  `internal/ide/syncgate.go`);
- `basic_heap` stack object, `mark` and low-water (`stackcheck.go`,
  `basicheap.go`);
- assembler lint: `*+n` targets, jump tables, IRQ/NMI handlers and
  `ExternalConsts`/`ExternalStores` across files, `@fallthrough`
  (`internal/lang/mcassist`, `internal/build/machinescope.go`);
- `asm_info` positions, warning kinds with hex, the segment name message;
- game tests: per-file target, `ne`/`ge`/`le`/`between`, labels, `size`,
  `[[poke]]`, `[[read]]`, screen from the VIC bank (`internal/gametest`,
  `internal/mcp/gametests.go`, `internal/ui/gametests.go`);
- `set_breakpoint` mapping of lines without code (`internal/mcp/bpmap.go`,
  `internal/ide/breakpoints.go`);
- the emulator-gone report (`gone.go`), `{stop}` through the KERNAL STOP
  routine (`stopkey.go`);
- the PAL `DisplayTop` crop (`binmon`, `animcap`), `run` `video`, `profile`
  for build/test/run/game_test (`ide.Job.Video/Profile`, `cli`, `gutter`);
- the `vars.toml` duplicate message, the asmtest under-ROM check, the
  `lastout_test.go` race fix.

This is a regression-only check against 1.10.2, not a fresh sweep. The
audit was cut short by the turn limit; findings that were not reproduced are
marked PLAUSIBLE.

Totals: 2 bugs (B), 4 problems (P), 10 remarks (R).

How the probes worked: temporary tests, all deleted afterwards.

- Fake: the MCP `newRig`/`liveRig` (`internal/ide/idetest` session).
- Real VICE 3.10 (Homebrew): `PAGEZERO_VICE_TESTS=1`, the MCP `realRig`
  (`-sounddev dummy`).
- Old behaviour: a scratch worktree at `3dfc0810`, since removed.
- KERNAL code was read from VICE's own `kernal-901227-03.bin` (not copied
  anywhere).

No PageZero GUI was started. The owner's `pagezero mcp` process and its
VICE were not touched. Every test binary and VICE this audit started has
ended (checked with `ps`).

## Bugs

### R73-B1: `set_breakpoint` refuses valid lines in files the last build did not contain, and moves lines by a stale build

`internal/mcp/bpmap.go:56-69` (`mapLineBP`) with
`internal/ide/breakpoints.go:692-699` (`LineCode`).

`LineCode` says "known" whenever any build's line table exists. A file that
is not in that build (another target, a new file), or one edited since, has
no addresses for any line, so every line counts as "no code".

Reproduction (fake MCP rig, `subsFiles()` project with targets `main`,
`bas`, `asm`, `subs`):

- `run {target: "subs"}`, then `set_breakpoint {file: "src/main.asm",
  line: 2}` (`sta $d020`, a code line of target `asm`): error "Line 2 of
  src/main.asm has no code and no line after it in the same SUB has, so a
  breakpoint there would never stop".
- The same for `src/game.bas` line 1 (target `bas`).
- Edit after the build: insert three statements at the top of
  `src/subs.sbas`, then `set_breakpoint` on line 13 (now `y = y + 1`):
  refused. Line 10 (now `for k`) is accepted only because the old build had
  code on line 10. A line that had no code in the old layout but has some
  in the new one is moved to the next old code line, with a warning that
  names the wrong line.
- 3dfc0810: all of these were set (`set: true`) and resolved at the next
  run.

Why it is a regression: multi-target projects and the edit-then-break
workflow lose line breakpoints; the agent cannot set them until it runs the
right target, which is too late for a breakpoint at the start. The mapping
also applies to assembler and BASIC files, while the feature and its tests
are about `.sbas` SUB lines, and its scan stops only at `sub`/`proc`/
`function`, so in assembler it can move a breakpoint up to 500 lines into
another routine.

Fix: treat the line as unknown (keep it as given, no refusal) when the file
has no lines at all in the last build's table, or when the file changed
since that build (size/mtime or hash of the built source). Consider
limiting the move to `.sbas`, and never refuse; warn instead.

### R73-B2: `answer_keys` can still leave the program stopped at its hook (real VICE)

`internal/mcp/answer.go:295-308`.

The real-VICE test that this diff added for exactly this promise fails:

- `PAGEZERO_VICE_TESTS=1 go test -run TestRealDriveAnswerKeysNoLeftover
  ./internal/mcp/` at `f8b18b62`: `call 0: the program was left stopped:
  map[pc:$F142 reason:breakpoint ...]` (1 of 1 run; the other real
  answer_keys tests passed in the same run).
- CHANGELOG and manual 3.5 say "the program is no longer left stopped at a
  hook breakpoint after the call" / "never left stopped at one of them".

Cause: PLAUSIBLE, not traced. The final check reads `d.Status()` once after
the hooks are removed and synced. A hook stop that VICE took just before the
delete reached it (the program polls GET, so a stop at $F142 follows each
Continue within microseconds) can be published after that check; the
`Continue` is then never sent, and nothing removes a stop at a breakpoint
that no longer exists.

Fix: after `WaitBreakpointsSynced`, wait briefly (for example up to 200 ms
or one round trip) and continue any stop at `hookGetin`/`hookInput` whose
`Seq` is newer than the last one handled, in a loop until the program runs
or stops elsewhere. The same pattern is in `waitForKeyWait`
(`answer.go:537-545`) and `pressStop` (`stopkey.go:96-103`). Then run the
real test several times.

## Problems

### R73-P1: `TestAnswerKeysQuietScreenIsNotDone` is flaky, so `verify` fails at random

`internal/mcp/answer_test.go:285-296`.

- `go test -count=20 -run TestAnswerKeysQuietScreenIsNotDone
  ./internal/mcp/`: 1 to 5 failures in 20 ("the program was let go before
  the hooks were out"). It also failed once in the first plain `go test` of
  the package.
- The test reads `r.dbg.Calls()` as soon as the tool returns, but
  `Debug.Continue` is asynchronous (`ide/debug.go:401`, `doRun`). A copy
  that waits up to 1 s for the third `Continue` before the check passed
  20 of 20. Instrumentation showed the final `Continue` is always issued in
  the fake.

So the fake case is a test race, not a product bug (but see R73-B2 for the
real one). Fix: poll for a `Continue` after the last `RemovePoint` (with a
deadline) before asserting.

### R73-P2: the key take-back can corrupt $0277-$0376 when it halts the program inside the KERNAL buffer read (PLAUSIBLE)

`internal/mcp/answer.go:250-265` (`takeBack`) and `takeBackKeys`
(`answer.go:339-369`).

On `timeout`, `until_text` (the 250 ms check), `stopped` and cancel, the
take-back halts a running program at any instruction and rewrites `$C6`.
The KERNAL's buffer read (`$E5B4`, bytes from VICE's ROM: `LDY $0277 / LDX
#0 / loop: LDA $0278,X / STA $0277,X / INX / CPX $C6 / BNE loop / DEC
$C6`) re-reads `$C6` each pass. If the halt lands after `LDY $0277` (or at
`SEI/JMP $E5B4` in GETIN) with the whole fed tail still in the buffer,
`unreadFed` matches all of it and `$C6` becomes 0. On resume `X` reaches 1,
`CPX $C6` never matches until `X` wraps: 255 bytes from `$0278` are copied
down by one, over the vectors at `$0300-$0333` (IRQ `$0314`), and `$C6`
ends as `$FF`. The machine crashes at the next IRQ.

The window is a few dozen cycles per key read, so it is rare. The real-VICE
probe (a user breakpoint at `$E5B7`) stopped during the autostart's `RUN`
instead and did not reach the case, so this is from the code and the ROM
bytes only.

Fix: take back only when the program is stopped at a hook, or check the PC
in `WithHalted` and skip (or step out) when it is in `$E5B4-$E5C9` or
`$F146-$F14A`.

### R73-P3: the game test `screen` assertion reads `$DD00`/`$D018` in the CPU view (PLAUSIBLE)

`internal/gametest/play.go:242-253` (`screenBase`), used by `eval` and by
the recorder (`record.go:195`).

`Driver.Read` uses bank 0 (the CPU's view). A program that has I/O switched
off at the frame boundary (`$01` = `$34`/`$30`) reads RAM at `$DD00` and
`$D018`, so the screen is looked for at a wrong bank and offset. In 1.10.2
the fixed `$0400` was right for such a program with its screen at `$0400`;
now the assertion fails. A screen under the KERNAL ROM (`$E000+` in bank 3)
also reads the ROM. The probe for this was written but not run.

Fix: read `$DD00`/`$D018` from the `io` bank and the 1000 screen bytes from
the `ram` bank (`BanksAvailable`), as the MCP `screen` tool does.

### R73-P4: the `*+n` reachability scan is quadratic

`internal/lang/mcassist/asm_flow.go:270-295` (`starTargets`).

For each `*+n`/`*-n` branch it scans the lines from 0. Measured (`Asm` on a
file of `bne *+2` lines): 5000 lines 13 ms, 10000 33 ms, 20000 122 ms,
40000 463 ms; the same count of label branches 8/13/27/57 ms. CLAUDE.md
asks for linear work. Fix: `u.pre` is monotonic, so use `sort.Search` (or
start at line `i` and walk the right way).

## Remarks

- R73-R1: game test parsing is stricter for one old form. A `screen` or
  `pc` assertion with a stray `eq` parsed in 1.10.2 and is now refused ("a
  comparison is only for mem and reg"); checked on a scratch file against
  3dfc0810. The 12 game test files found in the owner's projects all still
  parse. A bare hex `mem = "D020"` is now read as a label (an "unknown
  label" error instead of "number out of range").
- R73-R2: MCP `game_test` builds each file's target on demand; when a later
  target fails to build, the call returns only `built: false` and drops the
  rows of the files already run (`gametests.go:200-203`). A row error would
  keep them.
- R73-R3: `goneNote` is added to every refusal until the next `run`, not
  only to the first call, as CHANGELOG and manual 3.5 say.
- R73-R4: `type` with `{stop}` is now refused without the debugger or on
  the VIC-20; it used to type PETSCII 3, which a program reading GET could
  see. Documented, but a change for existing clients.
- R73-R5: `DisplayTop` hard-codes VICE 3.10's PAL off-by-one (no version
  check). Real-VICE 3.10 test `TestRealRunningPictureRows` passes for PAL
  and NTSC; another VICE version may be one line off the other way.
- R73-R6: `basic_heap mark: true` also writes `$0110..SP-8` for a machine
  code program (no `st.Basic` check). Programs that keep code or tables in
  the low stack page (loaders, multiplexers) are damaged. It is opt-in and
  documented; a refusal or a note for non-BASIC would be safer.
- R73-R7: `checkNumbers(1<<(8*width) - 1)` for `size = 4` overflows on a
  32-bit `int` (every value out of range). Only if a 32-bit build is ever
  shipped.
- R73-R8: a direct-vector (`$FFFE`) handler that writes `$D019` is no longer
  asked to acknowledge `$DC0D`, also when the CIA timer interrupt stays on.
  `markedFallThrough` also matches "falls through" in any comment line just
  below the routine (for example a header of the next routine). Both are
  intended relaxations; noted for the record.
- R73-R9: warning kinds now keep `$xxxx` whole, so kinds that differ only
  by an address are no longer grouped in the `summary` (more rows).
- R73-R10: the manual's version history line for 1.10.3
  (`docs/manual.md`, "1.10.3 (2026-12-26): ...") lists only the earlier
  items (SUB names, memory estimate, LIST warning, vice_log, sound, idle);
  none of this diff's features.

## Checked and fine

- Test runs at `f8b18b62`:
  - `go test` of `internal/mcp`, `gametest`, `lang/mcassist`, `ide`,
    `vice/binmon`, `animcap`, `asmtest`, `cli`, `build`, `varalloc`,
    `project`, `gutter`, `i18n`: all pass except the flaky test of R73-P1.
  - Real VICE: `TestRealDriveAnswerKeysGet`, `...StopAfterLastKey`,
    `...Input`, `TestRealDriveTypeStopKey`, `TestRealBasicReadyScreenAndType`,
    `TestRealGameTestTargetLabelsPoke`, `...MovedScreen`, `...PureBasic`,
    `TestRealBasicHeapStack`, `TestRealRunningPictureRows` (pal, ntsc) pass;
    `TestRealDriveAnswerKeysNoLeftover` fails (R73-B2).
  - `go test -race` and `tools/verify` were not run (turn limit).
- The IDE's own VICE launch: `Job.Video` and `Job.Profile` are empty from
  the IDE, so the settings and the debug profile apply as before. `video`
  `"pal"` and an empty setting give the same VICE config, so the reuse
  signature does not change for PAL users. Only `pal`/`ntsc` are valid
  settings.
- `profile`: validated against the project's profiles; the workspace is
  opened per call, so a profile does not leak into later calls; the
  incremental build keys on the profile.
- PAL crop: only `animcap.Picture` (MCP `screen` png and the animated
  capture) uses it; NTSC (263 lines) and non-200-line frames are unchanged;
  `Picture` still checks the bounds.
- `{stop}`: the hook at `$F6ED` matches the ROM (`LDA $91 / CMP #$7F`);
  the hook is removed and synced before the Continue.
- `takeBackKeys` caps `$C6` at 10 and reads at most that; `stackReport`
  reads 256 bytes; FOR variable names are read with a 1 s timeout, at most
  16.
- i18n: `gt_target`, `t65_under_rom` and the changed `prj_segment_name`,
  `var_dup_name` exist in EN and PL; the `.toml.z` files were regenerated
  (the i18n tests pass).
- Windows: `scanBound` and `info.go` handle CRLF; game test line scanning
  trims `\r`; no new path joins outside `projectPath`/`snapshotPath`.
- `tools/release/util.go` says 1.10.3, matching CHANGELOG and the manual.
