# Audit 74: release gate for 1.10.4 (regression only)

Branch `f28-int` at `63cbacea` (Version 1.10.4), main checkout, read only.
Scope: `git diff v1.10.3..f28-int` (77 files, about 3000 lines), the merges
of `git log --first-parent v1.10.3..f28-int`:

- f221 `preload` (MCP `run` argument, target key, VICE plain/debug, built-in
  emulator, game tests, `basic_cost`/`profile`), BASIC chain match
  (`basicchain.go`);
- f222 constant AND/OR folding in structured BASIC `if` (`sbasic/fold.go`);
- f225 PTRGET variable lookup profiling (`c64emu/lineprof.go`,
  `mcp/basicvars.go`, `basic_heap` `variables.table`);
- f229 target `needs` (`project/needs.go`, `build/needs.go`);
- f230 loop back-jump info (`sbasic/number.go`) and `basic_cost` back-jumps
  (`basic/jumpscan.go`, `basiccost/static.go`);
- f231 `ram[...]` in asm tests (`asmtest`);
- the version bump.

This is a regression-only check against 1.10.3, not a fresh sweep. Findings
not reproduced are marked PLAUSIBLE.

Verdict: **not ready**. Two bugs (both small fixes), five problems, nine
remarks. The hand-resolved merges are correct (see "Merge checks"). Targeted
tests pass.

How the probes worked: an exported copy of `f28-int` (`git archive`) in a
scratch folder, with temporary tests there; nothing in the repository was
changed except this file. The BASIC and KERNAL ROM bytes were read from VICE's
own `basic-901226-01.bin` (Homebrew VICE 3.10, not copied anywhere). No GUI,
no VICE, no x64sc was started.

Tests run (scratch copy, `-count=1`): `internal/lang/sbasic`,
`internal/lang/basic`, `internal/basiccost`, `internal/asmtest`,
`internal/project`, `internal/build`, `internal/preload`, `internal/i18n`,
`internal/c64emu`, `internal/emu`, `internal/ide`, `internal/mcp`: all ok.

## Merge checks

- `internal/mcp/debug.go` `run`: `video`, `profile` and `preload` are all in
  the schema, decoded into the args struct and passed in the same `ide.Job`
  (`Video: video, Profile: a.Profile`, then `job.Preload = specs`). OK.
- `internal/basiccost/static.go` `FromSBAS`: `prg` from `Tokenize` feeds
  `lineBody`; `bodies` is appended right after `st.Lines` (same `continue`
  paths, so it stays parallel) and passed to `finish`; `SourceName:
  res.SourceName` is set and used by `varsReport`. `FromBAS` likewise. OK.
- `CHANGELOG.md`: `## [Unreleased]` is empty, `## [1.10.4] - 2026-12-26`
  carries Added/Changed for all six merges. `tools/release/util.go`
  `baseVersion = "1.10.4"`, README and progress updated. OK.
- AND/OR folding semantics: precedence matches the BASIC V2 operator table
  (comparison $64 > NOT $5A > AND $50 > OR $46); operands are whole numbers in
  -32768..32767 (`word16`), bitwise on int16; a non-zero constant OR operand
  and a zero AND operand decide the result; the rest must pass
  `sideEffectFree` (no `rnd`, `peek`, `fn`, `usr`, `fre`, user functions).
  Probed: `0 and abs(x)`, `0 and a(1)`, `(0 and x) or (y and 0)`, `x or 1`,
  `x or 0.5`, forward-declared `function` calls, all correct or
  conservatively kept. No wrong value found for a valid program (see R1, R2).
- FNDLIN: `GOTO` at `$A8A6-$A8BC` compares CURLIN with the target and
  searches from `TXTTAB` when the target is at or below the running line;
  `THEN n`, `GOSUB`, `ON` go through `GOTO`. The model in `jumpscan.go` is
  right; for the 60-cycle figure see R3.
- `ram[...]`: setup writes `m.ram` directly (also under I/O), checks read
  `m.ram`; `mem[...]` still goes through `Read`/`Write`; the `romAt` banking
  (BASIC needs LORAM and HIRAM, KERNAL HIRAM, CHAR/IO by CHAREN when LORAM or
  HIRAM) is right; the 3-to-4 argument change of `t65_fail` has one producer
  (`job.go`) and one consumer (`text.go`), both updated. OK.
- `needs` cycles: `NeedsOrder` marks nodes active/done, so a cycle (also a
  self-need) is reported and recursion depth is at most the number of
  targets. OK (cost: see P3).

## Bugs

### R74-B1: `profile` suggested order tells the agent to create TI, ST and TI$, which is ?SYNTAX ERROR

`internal/c64emu/lineprof.go:245-283` (`varTick`) and
`internal/mcp/basicvars.go:100-124` (`init_statements`, `how_to_apply`).

BASIC V2 reads TI, TI$ and ST through `ISVAR` (`$AF28`), which first calls
PTRGET; PTRGET searches the whole table, finds nothing and, called from ISVAR
(return address `$AF2A`, checked at `$B11D`: `PLA/PHA/CMP #$2A`), returns a
pointer to a zero constant without creating anything. The profiler books each
such search as a variable with `Created: true`.

Probe (real ROMs, built-in emulator, `10 a=1:t=ti:s=st:b$=ti$:print q:end`):
`res.Vars` holds `A`, `T`, `S`, `TI` (Pos 2), `B$`, `ST` (Pos 3), `Q`,
`TI$` (Pos 4); TI, ST, TI$ and Q share positions with real entries.
`varsReport` then lists them in `order` and writes `TI = 0`, `ST = 0`,
`TI$ = ""` into `init_statements`, and `how_to_apply` says to put those at
line 10. The ROM refuses to create a variable named TI or ST
(`$B12C-$B141`: `CMP #'T' / CPY #'I' / JMP $AF08`, ?SYNTAX ERROR, the same
for `S`/`T`); TI$ is never made either (`CPY #$C9 / BEQ $B123` returns the
zero constant), and `TI$ = ""` sets the clock, which wants six digits
(?ILLEGAL QUANTITY, from the BASIC listing, not run). So the advised program
stops in line 10. Almost every game reads TI (timing) or ST (disk), so this hits most
programs the feature is for.

Fix: in `varsReport` leave out the names TI, TI$ and ST from `order` and
`init_statements` (keep the rows, with a note that each read searches the
whole table, so read them less often). Better also: in `varTick` at
`ptrgetNew` look at the return address on the stack as the ROM does
(`$0101+SP+1` = `$2A`, `$0102+SP+1` = `$AF`) and record "read, not created"
instead of `Created`, with no table position (a variable read before it is
ever assigned is not in the table either). Add a test with `t=ti:s=st`.

### R74-B2: Run of a disk or PRG from the Disk tab or a graphics editor fails when the current target has a `preload` key

`internal/ide/controller.go:884-889` with `:983-1004`.

`job.Program` replaces `buildFn` by a function that returns the chosen
program for every target name. The preload block resolution that follows
calls that same `buildFn` for each target of the run target's `preload` key,
so every preload target "builds" to the chosen program:

- a `.d64` from the Disk tab: "preload lib: only .prg files can be
  preloaded, not .d64";
- a `.prg` (graphics editor "run", Disk tab PRG): the block is the program
  itself, so `CheckPreload` fails with "preload lib ... overlaps the program
  main".

`runProgramEntry` (`internal/ui/gfx_new.go:237-259`) passes the current
build target, so in a project whose main target uses `preload`, these Run
actions, which worked in 1.10.3, now always fail. Code-certain, not run.

Fix: resolve the preload only when `job.Program == ""` (the chosen program
is not the target), or resolve it before `buildFn` is replaced. Add a
controller test with a `preload` target and `Job.Program`.

## Problems

### R74-P1: the plain-run preload can write too early when `$2D/$2E` already differ from `$0803` (PLAUSIBLE)

`internal/ide/preload.go:146-160` (`startPreloaded`).

The program is taken as loaded once `$2D/$2E` is not `$0803` and the high
byte is at least `$08`. Nothing makes sure the value seen is from after the
autostart's reset: `sysArm` (`sysstart.go:121-127`) writes a check byte first
for exactly this reason ("an earlier run of the same program would look like
this one"). The check passes at once when the first poll reaches VICE before
the reset has run (a reused emulator, `Reuse` is on by default, still holds
the last program's `$2D`), when the reset is soft, or when the VICE RAM init
pattern is not the default (`$FF` gives `$FFFF`). The blocks then go in
before the reset/load and `RUN` is typed before the program is there: the
program does not start, or starts without the preload.
`TestRealPreloadAtRun` starts a fresh VICE for each case, so the reused path
is not covered.

Fix: before `Autostart`, write `$00 $00` to `$2D/$2E` (as `sysArm` does), and
wait until `$2D/$2E` equals the end of the PRG (`outputRange`) instead of
"not `$0803`". Add a real-VICE test that runs twice in one rig with
`debug: false` (reuse).

### R74-P2: the IDE's game tests ignore the `preload` key

`internal/ide/gametest.go:37` (`GameTestEnv`) and
`internal/ui/gametests.go:208`.

Only the MCP `game_test` sets `gametest.Env.Preload`
(`internal/mcp/gametests.go:186-297`). The Game tests panel and its
recorder build an `Env` without it, so a test of a target that has
`preload` passes through MCP and fails in the IDE. Manual 8.2 (the
`preload` row) says the key applies to "a game test".

Fix: resolve the blocks for the target in the UI's game test run (the same
`ide.ResolvePreload` + `CheckPreload` as `targetPreload`) and set
`env.Preload`; or say in manual 8.2 that only MCP `game_test` uses it.

### R74-P3: the `needs` check is cubic in the number of targets and runs before the 64-target limit refuses the file

`internal/project/needs.go:89-108` (`checkNeeds`) with
`internal/project/project.go:576-578` and `:813`, and `Project.target`
(`project.go:1029`, a linear scan).

`checkNeeds` runs `NeedsOrder` for every target with needs, each a DFS whose
lookups are linear scans. Measured on a chain `t0 needs t1 needs t2 ...`:
500 targets 0.21 s, 1000 1.16 s, 2000 9.5 s (128 KB file), without `needs`
2000 targets 0.18 s. The file is refused anyway ("too many targets (limit
64)"), but only after this. `MaxFileSize` is 1 MiB, about 16000 such
targets: well over an hour at project open (IDE, MCP, CLI). CLAUDE.md asks
for linear work.

Fix: skip `checkNeeds` when `len(p.Targets) > 64` (already an error), and
make it one DFS over all targets with a name-to-index map, so each target is
visited once.

### R74-P4: preload errors are English only in the IDE

`internal/ide/preload.go:54-130`, `internal/ide/controller.go:983-1012`.

Every preload error ("preload target %q does not exist", "only .prg files
can be preloaded", "overlaps the program", "touches the I/O area", "preload
on VICE needs a program that starts with BASIC's RUN", "preload runs on the
C64 ...") is an `fmt.Errorf` wrapped in `RunError` and shown in the status
line through `status_run_error`, so a Polish UI shows English text. These
are PageZero's own messages, not a tool's, so ux-principles 2.5/2.6 and the
CLAUDE.md i18n rule apply (`needs` got `prj_needs_*` keys in EN and PL).

Fix: a keyed error (as `project.NeedsProblem` / `toolchain.NewKeyed`) with EN
and PL entries; MCP can keep the English text.

### R74-P5: variable lookup cycles include interrupt handlers, contrary to the documentation

`internal/c64emu/lineprof.go:281-283` (`varTick`) and `:207-209`.

`lineTick` passes `pc = -1` only for the interrupt sequence itself; the
instructions of the IRQ handler (KERNAL `$EA31` or the game's raster IRQ)
have `pc >= 0`, so when an IRQ lands inside a search, its whole handler is
added to that variable's `Cycles`. `VarStat.Cycles` says "the search loop
only, interrupts left out". With a raster-IRQ game the per-variable cycles
and `percent` can be inflated a lot and unevenly (from the code; not
measured).

Fix: add cycles only while `pc` is inside the search loop
(`ptrgetSearch <= pc < ptrgetNew`, the loop is `$B0E7-$B113`), or remember
the stack pointer at `ptrgetSearch` and skip steps with a lower SP.

## Remarks

- R74-R1: folding drops some runtime errors and is order-dependent.
  `x or 1 or 40000` folds to true (the C64 says ?ILLEGAL QUANTITY),
  `x and 0 and 40000` folds to false while `x and 40000 and 0` is kept (the
  test `TestConstIfPartialOperandRange` keeps the latter on purpose),
  `x$ or 1` folds to true (the C64 says ?TYPE MISMATCH). A dropped operand
  also no longer creates its variables at first use, which changes the table
  order that R74-B1's feature measures. No wrong value for a valid program.
  `internal/lang/sbasic/fold.go:104-156`. Fix: in `foldPartial`/`foldTerm`
  refuse when any constant operand is out of 16-bit range or a string,
  wherever it stands.
- R74-R2: `pureKw` lists `"abs("`, `"int("`, `"len("` etc., but the lexer
  emits `abs` (keyword) and `(` (operator), so these never match and any
  pure function in the condition blocks the fold (probe: `0 and abs(x)`,
  `0 and len(a$)` kept). Conservative, but CHANGELOG and manual 7 suggest
  only `rnd`/`peek`/`fn`/function calls block it.
  `internal/lang/sbasic/fold.go:56-59`. Fix: drop the `(` from the keys.
- R74-R3: the FNDLIN step is 55 cycles when the line's high byte differs
  from the target's (the usual case for lines before the target) and 65
  when equal (counted from the ROM bytes at `$A617-$A63E`); 60 is about 8 %
  high for typical programs. "About" covers it; the comment could say 55-65.
  `internal/lang/basic/jumpscan.go:10-18`.
- R74-R4: PL `sb_loop_jump` (`pl.toml:2849`) puts the raw count before
  "linii": 202-204, 222-224 ... need "linie" (ux-principles 2.2, use the
  plural helper). EN `bc_tip_back` (`en.toml:6094`) has two colons in one
  sentence ("...from the start of the program: N lines, on every jump,
  about ..."); PL the same.
- R74-R5: `pause` is a control tool (runs beside the tool in the slot) and
  now calls `basicChain` through `stateJSON`: it reads `s.ranTarget` without
  `cmu` while `run` writes it (`debug.go:312`; same pattern as the older
  `cartRun`), and it may run `w.Build` of a target (`basicchain.go:127`)
  while another tool is building. Fix: read `ranTarget` under `cmu` and skip
  the build (no match) in control tools.
- R74-R6: a restart under the debugger loads the blocks the first run
  resolved (`l.preload`, `controller.go:1456`, `builtinrun.go:108`): edits
  to the preloaded target are not rebuilt until a new run. On VICE each
  restart sets a new RUN checkpoint (`debugger/run.go:440-451`), the
  previous one stays when it was not hit. Document or rebuild on restart.
- R74-R7: the loop info fires for the main loop of most larger structured
  BASIC programs, because the compiler puts the SUBs before the main code
  (`10 goto 60`); "move the loop earlier in the program" is not something
  the user can do there. Consider wording it "use FOR ... NEXT" only, or
  naming the SUB lines in front of it.
- R74-R8: `basicChain` reads up to 40000 bytes at every stop without a
  source line for any program with `$2B = $0801` (machine code with a SYS
  stub too), for example each `step` in ROM; the cache misses whenever the
  program changed its own memory. Fix: compare the first page first, or only
  for disk/loader runs.
- R74-R9: `how_to_apply` says "DEF FN functions and arrays are not in this
  table", but FN entries are in the simple variable table in BASIC V2 and
  `varsReport` lists them in `order` (only `init_statements` leaves them
  out). `internal/mcp/basicvars.go:123`.

## Order of work

1. R74-B1, R74-B2 (small, needed for the release).
2. R74-P1 (arm `$2D/$2E`, wait for the PRG end) and a reuse test on VICE.
3. R74-P3, R74-P4, R74-P2, R74-P5.
4. Remarks when convenient.
