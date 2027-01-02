# Changelog

All notable changes to PageZero are listed here, newest first. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project uses [Semantic Versioning](https://semver.org/).

Releasing: `go run ./tools/release -changelog` prints a draft of the commits
since the last tag; edit it into the matching section below. The section of
the released version becomes the GitHub release notes. See `docs/release.md`.

## [Unreleased]

## [1.10.9] - 2027-01-02

### Added

- Disk targets: `interleave` sets the sector interleave of the files of a `.d64`, `.d71` or `.d81` (default: the DOS one), and `interleave` on a `programs` or `files` entry overrides it for that entry, for games whose own loader expects another sector spacing. Manual 16.1.

### Fixed

- A game test with many failing assertions no longer loses the rest silently. The replay counts all failed assertions and lists the first 256 (was 16); MCP `game_test` gives `failed_asserts` and `failures_truncated` per file, and Problems shows a line "...and N more failures" when the list was cut.

## [1.10.8] - 2027-01-01

### Added

- MCP `drive` (`drive8: "off"` or `"on"`) and the game test step `drive8 = "off"` at a frame: drive 8 of the running VICE goes off while the program runs, so a LOAD fails with DEVICE NOT PRESENT; on, it answers again with the same disk. Refused with no drive 8, with no run, or on the built-in emulator. Manual 3.5.

### Fixed

- A run of a cartridge no longer rewrites the built `.crt`. VICE saved an EasyFlash image back when it ended (smaller, with the name `EasyFlash`). Every VICE run (MCP, game tests, IDE Run and Debug) now attaches a private temporary copy, removed when VICE ends, and passes the cartridge write-back off options (`+easyflashcrtwrite` and the others).

## [1.10.7] - 2026-12-29

### Added

- Cartridge `chips` entries take `offset` and `length` (a piece of the file; a PRG's load address is not counted) and `spread = true`, which fills the ROML (or `chip`) of consecutive banks from `bank` on, 8K each. Errors past the last bank or onto another entry. A `path` that is another target's `output` is built first, so the cartridge never takes an old copy. Manual 16.2.
- MCP `run` and `game_test` `disk8` (a disk target or a project path to a .d64/.d71/.d81/.g64) and `drive8: "none"`, and the same target keys in `pagezero.toml`: a disk in drive 8 beside a PRG, disk or cartridge program, or no drive 8. Conflicts with a disk program are refused.
- MCP `game_test` and the game test replay accept a cartridge target (`.crt`): frames count from the reset; a test disk is a fresh copy per file.

### Fixed

- MCP `type` with `{stop}` and `answer_keys` could miss a stop at their hook: the baseline stop was read after the hook went in, so a stop right then looked old ("did not call the KERNAL's STOP check"). It is read first now, once the status is the session's own.
- MCP `read_memory` and `registers` on a running program (after `run` or `resume`) said "no emulator is running. Call run to start the program again", as if VICE had crashed. They now say "the program is running: call pause first".
- MCP `run` of a disk target no longer takes host keys: VICE starts with an empty keymap and no keyboard joystick (Escape from another program was RUN/STOP and broke the load), also for `type_in_check` and `game_test`; `host_keys: true` brings the keyboard back. `run` is an error (`autostart: "break"`) when the screen shows BREAK during the start. Manual 3.5.

## [1.10.6] - 2026-12-28

### Added

- MCP `screen` `border: true` (with `png`): the picture shows the border VICE's window shows, 384x272 on PAL, 384x247 on NTSC, so a raster write to `$D020` can be found; default stays 320x200. MCP `run` and `game_test` `vicii_model` (6569, 6569r1, 8565, 6572, 6567, 8562, 6567r56a, from a fixed list) and setting `[emulator] vicii_model`; an NTSC chip sets NTSC timing. Manual 3.5.

## [1.10.5] - 2026-12-27

### Added

- MCP `build`, `run`, `listing` and `export_listing` argument `defines` (`{"debug": 0}`), and `profile` on `listing` and `export_listing`: a release build in one call. In structured BASIC a define replaces the numeric `const` of that name, in any case (unknown name or string const: error); in assembler and C it is a `-D` symbol; other languages are refused. Checked, EN and PL. Manual 3.5, 8.1.
- MCP `export_listing`: writes the BASIC listing of a BASIC or structured BASIC target to a project file with the same text as Build > Export PRG BASIC Listing as Source (shared code), `case` `list` or `upper` (for print), optional variable table, `dialect`, `path` inside the project, `overwrite`; returns the path and counts, not the text. Manual 3.5.
- MCP `listing`: `parts` (`lines`, `source_lines`, `variables`), `from_line` and `to_line`, and `path` (writes the JSON to a project file and returns a summary) keep a big program's answer small; the default result adds `total_lines` and `profile`; `path` ends in `.json`; `stale` needs `source_lines` or `variables`. Manual 3.5.
- MCP `run` arguments `boot` (`"autostart"` or `"attach"`) and `type_after_boot`: `attach` puts a disk image target in drive 8 and boots the C64 to READY. with nothing started; `type_after_boot` then types a start line such as `LOAD"GAME",8` (`type` key syntax, 1024 bytes, 512 keys). VICE on the C64, no debugger; `preload` is refused, and no READY. in 30 seconds is an error. Manual 3.5.
- A preload item that is only data: `{address = 0xCF2D, bytes = "46 32"}` in the target `preload` key (beside target names) and in MCP `run` `preload` (beside `{target}` and `{file}`). MCP address is a number or "$CF2D"; bytes as in `write_memory`. Not past $FFFF, into $D000-$DFFF, $0000-$0001, $2B-$2E, $C6 or $0277-$0280; checked like other blocks, EN and PL. Manual 3.5, 8.2.
- MCP `type_in_check`: types a BASIC listing (own, from the PRG bytes with shifts, or a `file`) into a fresh C64 in VICE and compares each line with the build: `mismatches`, `missing`, `too_long` (80 characters or more), `untypeable`, `not_in_build`, `duplicate`, `extra`, `ok`. BASIC V2 only; `stop` ends it. Manual 3.5.
- MCP `read_memory` argument `path` (with `overwrite`): writes the raw bytes to a `.bin` file in the project's `build` folder, as `screen` does with `png`, and returns the path, the length and a 16 byte hex preview instead of the hex and the dump. Same write checks as `write_file`. Manual 3.5.

### Changed

- Structured BASIC: the `defines` of a project profile (`[profiles.release.defines]`) now replace the numeric `const` of the same name, so `profile: "release"` with `debug = 0` builds the release program. Defines that are no const are ignored; names ignore case (`DEBUG = 0` replaces `const debug`). Manual 8.1.
- Structured BASIC: a profile or MCP `defines` entry without `const` acts as a numeric const, so `defines = { debug = 0 }` folds `if debug`. A name the program binds (variable, array, parameter, DEF FN, label) is never replaced: a profile define is skipped with one warning, an MCP one is an error (`sb_define_clash`). LSP, editor and assistant use the default profile's defines. Manual 3.5, 8.1.

### Fixed

- MCP `answer_keys` and the key wait of `keys` no longer take a stop that was already there for a new one (it ended at once with "stopped"): they wait until the debug status has caught up with the session before they read it.
- Game tests: `joy1`/`joy2` input no longer changes the RAM under `$DC00-$DC03` when the program has banked the I/O area out (`$01 = $34`). The joystick state is now written to the CIA through the monitor's "io" bank instead of the CPU view.
- MCP `basic_cost`, the cost gutter and the structured BASIC preview now compile with the profile's defines, so they describe the program the build writes, not the debug variant.
- MCP `listing` `path` must end in `.json`; it can no longer replace a source file. `export_listing` counts the last line without a newline and its size message no longer suggests `from_line`/`to_line`.
- Apply Changes builds with the profile of the MCP run, not only its defines.
- The machine code assistant says once per build, as an information message, when the undefined-name check is off because an include was not found, a file could not be read or the target has more than 256 files.
- The machine code assistant no longer reports "is not defined in this file" for names defined in files an assembler target includes when the target has more than 64 files (it read 64 and then judged a file by its own text); the limit is 256 files, and a target that still exceeds it, or has an include that cannot be found, is not judged for undefined names.
- Structured BASIC defines no longer replace SUB parameters, DEF FN names and parameters, undimensioned array reads or INPUT#/GET# targets.
- `read_memory` is no longer marked read only (it writes with `path`).
- A preload address beyond int32 in `pagezero.toml` gets a range error, and data blocks are named by address in Polish messages.

## [1.10.4] - 2026-12-27

### Added

- MCP `run` argument `preload` (`{target}` or `{file}` items) and the target key `preload = ["mapdraw"]` in `pagezero.toml`: PRGs are put into RAM at their load addresses after the reset and before the program starts, on VICE (also a restart under the debugger) and the built-in emulator. Game tests, `basic_cost` and `profile` with the built-in emulator use the key, so a BASIC game whose machine code another part loads runs on its own. Errors for an unknown target, itself, overlap with the program or another block, I/O range and size caps. Manual 3.5, 8.2.
- MCP stops (`pause`, `step`, ...) of a disk run or a loader that chains to another BASIC program name the target whose last build output is the BASIC text in memory (`basic_target`) and give `basic_line`, `file` and `line` from its line table. Breakpoints by file and line for the chained program are not covered. Manual 3.5.
- MCP `profile` on the built-in emulator counts BASIC's variable lookups (PTRGET) per variable: `variables` (lookups, search cycles, percent, table position, `.sbas` name) and `suggested_order` (variables by lookups, estimated saving in cycles, statements that create them in that order; TI, TI$, ST and names only read are listed but never put in the order, and interrupt handlers are not counted in the search cycles). `basic_heap` lists the variable table as `variables.table`. Manual 3.5.
- `needs = ["drive"]` on a `[[targets]]`: building the target first builds the targets it needs, transitively, each once, in dependency order (IDE, `pagezero build`, `test`, MCP `build`/`run`/`test`/`game_test`). An unknown name or a cycle is an error that names it; a failing needed target stops the build and is named. Manual 8.2.
- Structured BASIC: an information message on a `DO ... LOOP`, `WHILE ... WEND` or `REPEAT ... UNTIL` that starts 200 or more BASIC lines into the program. Its jump back is a GOTO to a lower line, which BASIC V2 finds by searching from the first line (about 55 cycles per line, every turn); the message gives lines and cycles and suggests `FOR ... NEXT`, or, when most lines in front of the loop are SUB bodies, writing the SUBs after the main loop. EN and PL. Manual 7.
- MCP `basic_cost` and the cost gutter's tooltip: every BASIC line with a jump back (GOTO, GOSUB or THEN to a line at or below it) carries `back_jump` (`to_line`, `lines_scanned`, `cycles`), and `back_jumps` lists the dearest ones with their source lines. Manual 3.5.
- Unit tests (`; @test`): `ram[address]=bytes` sets or checks the RAM underneath whatever `$01` banks in (under BASIC, KERNAL, character ROM or I/O), in every form of `mem[...]`, which reads as the CPU does, through `$01`. A failed `mem[...]` check whose RAM would have matched says "reads the ROM; use ram[...] for the RAM underneath". Manual 10.1.
- Game tests: `max_frames = N` at the top of a file raises its frame limit (default 60000) up to 216000, one hour of NTSC; a 30 minute soak is 90225 frames PAL, 107687 NTSC. A file's `max_frames` is used as given, whatever the settings say; without it the limit is the settings value `[gametest] max_frames` (default 60000, at most 216000), which can lower or raise it. The error of a test beyond its limit names the key. MCP `game_test` allows 5 ms more for each frame past 60000, at most one hour.
- Game tests: `[[screenshot]]` steps (`frame`, optional `path` below `build/`, default `build/gametest/NAME-fFRAME.png`, NAME being the test file's path in the project, so files in different folders do not clash) save a PNG of the 320x200 display window (no border) of VICE at a frame. Two steps that write one file are refused before the replay. MCP `game_test` returns `screenshots` per file; the IDE adds an information row per picture to Problems (EN and PL). Manual 10.1, `docs/game-tests.md`.

### Changed

- Game tests: the most `max_frames` is 216000, in a file and in the settings (it was 1000000). A settings file with a larger value still loads and is lowered to 216000; a test file with `max_frames` above 216000 is now a format error. The settings value no longer lowers a test that has its own `max_frames` (below 60000 it used to), and a test without the key may now run past 60000 frames when the settings value is higher. The messages for a negative `max_frames` or screenshot frame say what is wrong.
- Structured BASIC: an `if` whose condition has a constant that settles it drops its block (or keeps only the `then` part): `if debug and key$ = "!" then` with `const debug = 0` leaves no code in a release build, `x or debug` with `const debug = 1` loses its test. Only when the whole condition cannot raise an error or change anything: the operands of AND, OR and NOT are comparisons or 16-bit constants (a bare variable or a string may stop the C64 with an error), and there are no arrays, arithmetic, `sqr`, string functions, `rnd`, `peek`, `fn` or `function` calls; `abs`, `int` and `sgn` are fine. The result does not depend on the order of the operands. Manual 7.

### Fixed

- MCP tools that refuse because no emulator runs (`read_memory`, `registers`, `step`, `type`, `basic_heap`, ...) now say why it ended, if it ran earlier in the session: exit code, signal (SIGKILL: macOS kills under memory pressure), lost monitor connection, or stopped by PageZero; a start that failed after VICE began names the start error, not a kill. Told in full once, then briefly until the next `run` or any other emulator launch, and never added to `run`'s own refusal.
- MCP `screen` with `png` on a paused program is now VICE's own last frame cut to the visible 320x200 area, as for a running program (it was drawn from the VIC registers of the stop: 384x272 with border, and a multicolour bitmap above a raster split came out black). The answer carries `source` and a `note` that lines around the raster line of the stop can be from the previous frame; only when VICE's frame cannot be read does it fall back to a picture from memory (`source` "memory", note that raster splits do not show), also 320x200.
- Several MCP servers at once (slow monitor answers): a monitor call that started after its deadline no longer closes the monitor connection, which made PageZero close VICE ("no emulator is running" after `pause`). `pause` waits for a `resume` or step still on its way, and `pause`/`resume` wait up to 15 s for VICE (`pause` returns at once when the session ends).

## [1.10.3] - 2026-12-26

### Added

- MCP `basic_heap` has a `stack` object for a paused C64: SP, bytes used and free, the BASIC FOR and GOSUB frames with their lines and loop variables, and a note when under 16 bytes are free (a `?OUT OF MEMORY` then comes from the CPU stack, not the heap). `mark: true` fills the unused stack with a pattern, and a later call reports the lowest stack pointer reached (an estimate). Manual 3.5.
- BASIC builds (C64, V2 and structured) estimate the memory left: program, 7 bytes per variable, arrays from `DIM` (non-constant sizes named unknown) against 38911 or the top of constant `POKE 55/56`. In the status line and as `basic_memory` in `build -json` and MCP `build`/`run`. Warns under 2048 free, errors when surely over. Strings not counted. Manual 7, 3.5.
- MCP: `run` keeps VICE's normal sound like the IDE; `sound: false` starts it with `-sounddev dummy` (no audio device, but the SID stops, so SID random at $D41B returns constants). New tool `vice_log` gives VICE's last 200 lines (32 KiB). Setting `[emulator] sound_device = "none"` (Settings > VICE) does the same for the IDE. Manual 3.5.
- MCP: the VICE the server started is closed when the client disconnects and after 30 minutes without a call (`pagezero mcp -idle-timeout MINUTES`, 0 = off). VICE you started yourself is never touched. Manual 3.5.
- Game tests: `mem` takes a label of the build (`mem = "rendered_frames"`), assertions compare with `ne`, `ge`, `le` or `between = [low, high]` besides `eq`, `size = 1`, `2` or `4` reads a little-endian number, and a `[[poke]]` step with `frame`, `mem` and `bytes` writes memory before the frame's assertions. Errors name file, line and key; an unknown label gets the closest name. A `[[read]]` step (`frame`, `mem`, `length`) returns bytes in the MCP `game_test` result as `reads`: hex, plus the little-endian `word` for 2 bytes. Manual 10.1a, 3.5.
- MCP `type`: `{stop}` presses RUN/STOP (the KERNAL's STOP flag, set while the program is at its STOP check) so BASIC breaks into direct mode; it combines as `{stop}{return}`, and `stop_pressed` says how many were taken. Manual 3.5.
- MCP `run` has `video` (`pal` or `ntsc`): VICE starts in that standard (a running VICE with the other one is replaced) and the answer says the standard used. `build`, `test`, `run` and `game_test` have `profile` (`debug` or `release`, validated against the project's profiles). Manual 3.5.
- MCP `screen` with `png` says where the picture came from: `source` (`vice` or `memory`) and, for a picture of a stopped program drawn from memory, a `note` that raster splits are not shown. Manual 3.5.

### Fixed

- The assembler check of `*+n` / `*-n` branches took time quadratic in the file (40000 lines 463 ms); it is linear now.
- Game tests: `type` turns lower-case letters into the plain letter keys like MCP `type` (`type = "s"` gave `$73` in the keyboard buffer and the key was ignored; now `$53`, as for `"S"`). The `screen` assertion (and the recorder) reads `$DD00`/`$D018` from the I/O bank and the screen from RAM, so a program with I/O off (`$01` = `$34`) no longer looks in the wrong place. `size = 4` no longer overflows on a 32-bit int. Manual 10.1a.
- MCP `game_test`: `duration_ms` is the real time per file (it was always 0) and in total; when a later target does not build, the rows of the files already run are kept and the failed build is a row. Manual 3.5.
- MCP `basic_heap` with `mark: true` is refused for a machine code program (it would overwrite the low stack page, where loaders and tables may live); BASIC programs are marked as before. Manual 3.5.
- `vars.toml`: the error for a name used twice says that names are global over all groups, also exclusive ones (one symbol per name in the include file), and the manual says so. Manual 8.13.
- Assembler check "called with JSR but runs on into ...": a comment with `@fallthrough`, `falls through`, `fall through` or `fallthrough` on the routine's last code line (or the comment lines below it) marks the run-on as intended and silences it. Manual 7.
- Unit tests: a routine in RAM under a ROM that is switched on (`$A000` and above, `$01` = `$37`) fails at once and names the ROM and the fix (`mem[$01]=$35` as start value), instead of "an endless loop?". Manual 10.1.
- Game tests: `target` in a test file works in MCP `game_test` (each file is built and run on its own target; a call that names another target gives an error row), and the IDE refuses a test whose target is not the one last built. The `screen` assertion reads the text screen where `$DD00` and `$D018` put it, not always `$0400`. Manual 10.1a, 3.5.
- MCP `set_breakpoint` on a `.sbas` `sub` line (or any line without code) never stopped yet said `set: true`. After a build of that file it moves a `.sbas` line to the next line with code in the same SUB (`line`, `requested_line`, `warning`); other lines are set as given, with a `warning` when the build shows no code there. It never refuses, and a file the last build did not contain or that changed since is not checked. `run` lists breakpoints without code as `unresolved_breakpoints`. Manual 3.5.
- MCP: the first call that finds the emulator gone says why: exit status or signal, who closed it (idle timeout, `stop`), VICE's last output and the last known pc. `type` with `wait: "read"` waits for its hooks to leave VICE before it lets the program go. Manual 3.5.
- MCP `screen` with `png` of a running PAL program was cut one raster line too low (row 0 was line 52, row 199 the border): VICE 3.10 reports the display window one line late on PAL. Also fixes the animated capture. NTSC was right. Manual 3.5.
- MCP `answer_keys` checks `until_text` before it feeds each answer: when the text is already on the screen at the next GET or INPUT, it stops with the program waiting and that key not given (it used to answer one wait too many). Manual 3.5.
- MCP `answer_keys` no longer returns while the program is still handling the last key: after the last answer it waits for the program to wait for input again (up to 3 s) instead of trusting a screen quiet for 0.4 s, which a BASIC program computing without printing passed, so the next call found one more turn done. Keys of the last answer that the program has not read are taken out of the buffer at return (not while the KERNAL is taking a key from it, which could overwrite memory: they stay then), `answers` counts only answers read in full, the result has `buffer_left`, and the program is no longer left stopped at a hook breakpoint after the call: the tool returns once it runs again, as `type` with `wait: "read"` or `{stop}` does. Manual 3.5.
- Structured BASIC: a variable that shares its name with a SUB (`title$` and `sub title`) was left unshortened in the listing, and BASIC read `title$` as `TI$`. It is shortened now. A final check makes a written variable name over 2 characters, a reserved one (TI, TI$, ST) or one with a keyword inside an error.
- Structured BASIC: `DS` and `DS$` are reserved only on BASIC 3.5, 7.0 and 65, so a C64 program with `ds` or `dist` builds again. Reserved-name message no longer lists the wrong names. Manual 7.
- BASIC memory: arrays after a `CLR`, behind an `IF`/`GOTO`, or a second `POKE 56` give a warning, never the build error. The status line says "over by N". MCP `vice_log` shows the VICE started last, also after a failed start; the sound device row says it applies at the next VICE start.
- Assembler check "nothing can run it": a `bne *+5` / `jmp *-n` that reaches the line, and consecutive `jmp` lines (a jump table), no longer give the info. Manual 7.
- MCP `asm_info` gives the line and column of an error, and a hint for a local label starting with a digit (`@1`; use `@a1`, `@_1`, or `_name` in 64tass). Manual 3.5.
- Assembler: a handler that is a lone `rti` gets no "CIA interrupt not acknowledged" warning, and NMI handlers (vectors $0318 and $FFFA) are not checked as IRQ handlers. The check also knows constants (`CIA1_ICR = $dc0d`) and stores to the CIA interrupt register made in other files of the target, and a handler that acknowledges the VIC ($D019) is never asked for $DC0D.
- MCP `build` with `warnings: "summary"`: hex addresses in a kind stay whole (`$DC0D`, not `$DCND`).
- The error for an invalid segment name now lists the allowed characters. Manual 8.2.

### Changed

- MCP `type`: `{stop}` without the debugger or on the VIC-20 is refused; up to 1.10.2 it put a PETSCII 3 into the keyboard buffer, which programs do not read as RUN/STOP. The message says to run with `debug: true`, and `{$03}` still types the PETSCII 3. Manual 3.5.
- The BASIC check "LIST shows N characters" (a line over the 80 the C64 screen editor takes) is a warning, not an info, in the problems and over MCP (`warning_counts.warning`). Manual 3.5.

## [1.10.2] - 2026-12-26

### Fixed

- VICE `profile` no longer fails with "unexpected text from the monitor: a line of 714 bytes": lines that are not table rows are skipped, and an unreadable answer names its command (`prof flat`, `prof disass`). MCP `answer_keys` waits after the last answer until the program waits for input again or the screen is quiet, else says the screen may be from before the last key. Manual 3.5.
- MCP: `answer_keys` reports a stop after the last key (`stopped`, `state`) or an interrupt, not "kept changing"; VICE `profile` uses the target `run` started; `basic_line` only for BASIC; `rom_routine` once, not for cartridges; stop reads time out after 1 s; `wait_for_screen` ends on a stop; `write_memory` bytes are whole-byte groups. Manual 3.5.

### Added

- MCP `basic_heap` checks a stopped C64's BASIC pointers, variable and array tables and string descriptors, with counts, free memory and the first problems. Stop reports in a ROM routine name it (`rom_routine`) and give the BASIC line (`basic_line`). Manual 3.5.
- MCP tool `write_memory`, the counterpart of `read_memory`: `address` and `bytes` (hex, spaces allowed, 1 to 4096) are written into the CPU's view of memory of a VICE or built-in session, running (halted for the write, then it goes on) or stopped, and the bytes read back are returned. Manual 3.5.

### Changed

- MCP calls that need BASIC (`listing`, `basic_cost`, `profile` with a span or `basic_lines`) default to the first BASIC target, not the first target. Errors name the targets or the BASIC targets (`pass target "main"`). `run` without `target` still starts the first target and now lists `other_targets`. Manual 3.5.

## [1.10.1] - 2026-12-25

### Fixed

- MCP `run` with `ti` and `warp` no longer leaves VICE stopped at reset (`$FD75`, `ti_applied: "late"`): warp is sent while the debugger holds the CPU, and `run` continues once at its own RUN checkpoint, then lets go only of that checkpoint's stop or one it did not ask for (also a stop typed in VICE's monitor meanwhile). A breakpoint of yours, also at `$A871`, keeps the program stopped.
- MCP `wait_for_screen` on a stopped emulator reads the screen once: found as when it runs, else an error at once ("use resume"). `type` on a stopped program that has started puts up to ten keys in the buffer, as before; only `wait: "read"` and an unstarted program are refused.

### Added

- MCP `file:line` arguments (span `from`/`to`, `set_breakpoint`/`clear_breakpoint` `file`) take a path from the target's source folder or a file name only one file has. An ambiguous name lists the candidates; no match says the path is from the project root and lists the target's files. Manual 3.5.
- MCP spans list the source lines (`from_source`, `to_source`: file, line, first characters) of the two BASIC lines. New `from_sub`, `to_sub` (entry of a SUB, PROC or FUNCTION) and `sub` (its entry to its last BASIC line) for `profile` and `basic_cost`; the entry is a GOSUB to the first line, so a SUB that begins with a loop is timed per call.

## [1.10.0] - 2026-12-25

### Added

- MCP `wait_for_screen` allows up to 600 s and has `warp`. `type` waits until the program has started and refuses otherwise; `run` waits up to 20 s after the BASIC prompt and reports `autostart: "not started"` as an error only when sure (else `"unconfirmed"` with a warning). It returns at once when a breakpoint stops the boot.
- MCP `type` has `wait: "read"`: returns when the keys are taken and the program waits for a key again (C64, debugger; shares the detection of `answer_keys`). `wait_for_screen` has `stable_ms`: the screen must stay unchanged that long, the blinking cursor excepted (text optional).
- MCP `run` has `ti` (a number or `"random"`): sets the jiffy clock before the program starts (at BASIC's RUN under the debugger), so `rnd(-ti)` seeds differ. Default unchanged, runs repeat.
- `pagezero -version` and MCP `project_info` (and the `serverInfo` title) show the commit and its date, `modified` for a changed tree, read from the Go build information when `-ldflags` set only the version.
- MCP `run` has `warp` (VICE speed limit off through the monitor). New `answer_keys`: answers each BASIC GET/INPUT wait (KERNAL GETIN `$F142`, input wait `$E5D4`, buffer empty) with keys from a list until a screen text, N answers or a timeout; output is bounded. Tested on real VICE.
- Game tests (the IDE and MCP `game_test`) start a pure BASIC program: with no SYS line, or `entry = "basic"`, the PRG is loaded as LOAD does (BASIC pointers $2B-$32 set) and RUN is typed; frame 0 is the stop with RUN in the keyboard buffer. See docs/game-tests.md.
- BASIC line cost in the gutter of BASIC, dialect and structured BASIC files, with no build: the address of each BASIC line, its LIST length (warning colour past 80 characters) and its bytes. Shared structured BASIC lines show what each source line adds (`+7`); the tooltip has tokens and the program total. Toggle in View > Editor and Settings; manual 7.4, 10.
- BASIC line profile (Debug > Profiler > Profile BASIC Lines): exact on the built-in emulator (every cycle counted for the line in CURLIN, ROM routines included, line starts counted), sampled under the VICE debugger. Heat in the gutter, a tooltip and a sortable BASIC Profile panel; asm lines of a .sbas file keep the routine heat. Manual 12.4.
- MCP `basic_cost`: the static cost of every BASIC line (bytes, LIST length, tokens, address, the .sbas parts) and an optional profile: exact on the built-in emulator for seconds, frames or until READY, or sampled on a running VICE (`approximate: true`). Bounded output (max_lines, top). Manual 3.5.
- BASIC profile per SUB, PROC and FUNCTION (the time of its own lines, calls not included; MCP `subs`, the panel's By SUB), and span timing in MCP `profile` and `basic_cost`: `from`/`to` as BASIC or .sbas lines give the passes and the min/avg/max cycles and TI jiffies between them on the built-in emulator, without changing the program. Manual 3.5, 12.4.
- MCP `profile`: a flat list of routines with cycles, percent and calls, ROM code named after its routine (PTRGET $B08B, CHRGET $0073), plus the time per BASIC line mapped to the .sbas line. Built-in emulator (exact) or VICE's profiler with measure, start and stop. Top-N bounded. Manual 3.5.
- Structured BASIC: an `if` whose condition folds to a constant (`const debug = 0`; whole numbers, strings, consts, + - * /, comparisons, and/or/not) emits no test. False drops the block and keeps the `else`; true keeps the block; the one-line form too. DATA that READ would find is kept; a dropped one-line IF is still checked for errors. Manual 7.4.
- Structured BASIC: `const` takes constant expressions (`const cursor = screen_base + 40 + 6 * 40 + 5`) of numbers, strings and earlier consts with + - * /, parentheses, comparisons and AND/OR/NOT; whole-number steps only. The error points at the part that is not constant and names why (a variable, `^`, a fraction, inexact division).
- Structured BASIC: constant arithmetic in expressions is folded (`peek(data_line + 1)` gives `peek(64)`, `map_a + 20 + o` gives `49172+o`). Only constant starts and products after + or - are folded, so evaluation order and results stay those of BASIC V2. `list 10-20` and other line-range statements are left alone.
- Structured BASIC: `var const NAME = value` declares a constant that stays a variable, assigned once at the start of the program, so uses skip the slow re-parsing of a literal (a plain `const` is a literal). Manual 7.4 explains the cost. The editor knows it: `var const` is coloured as keywords, hover shows its value, and completion offers it.
- Structured BASIC: an information message at the end value of a `for` that is not a constant (a V2 body runs once even when the end value is below the start); a name that is a BASIC keyword (`log$`, `step = 1`) gets "LOG is a BASIC keyword and cannot be a variable name".
- MCP `screen` and `wait_for_screen` show PETSCII graphics as Unicode look-alikes (box drawing, suits, blocks, `╱╲╳`, `π`, `●○`) in both character sets; `graphics: "shade"` gives the 1.9.0 `▒` text (a saved wait for `▒▒` needs it). Manual 3.5.

### Changed

- MCP `build` and `run` return warnings as counts by kind (`warning_summary`) instead of every one; `warnings` is `summary`, `all` or `none`, `severity` filters `all`. Errors are always listed, also when the list is cut at 1000 (errors first).
- Structured BASIC: no jump-over `goto` line before a sub, proc or function after `end`, `goto`, `return` or `run`; chains of jump-overs collapse, and a jump to the end of the program becomes `end`. Saves lines in type-in listings.
- Structured BASIC: shorter code. `if c then exit do` and other jumps compile to `if c then 120` (no `goto`), and a loop condition that is one comparison gets the opposite comparison (`if ke$="" then 70`, not `if(ke$<>"")=0 then 70`). AND, OR and NOT keep the `(c)=0` form.

### Fixed

- MCP `screen` `png` of a stopped program is drawn from current memory (screen, colour RAM, registers, character set), so it matches the text; a running program still gets VICE's last frame.
- MCP `wait_for_screen` right after `run` no longer matches the boot screen (uninitialised RAM, the BASIC banner): it matches once the program has loaded and RUN has run (C64, loads at $0801; also a machine code program that uses $2D/$2E), and says `started: false` otherwise.
- MCP `wait_stop` `until_ready` returns at once when BASIC is already at READY (the program ended before the stop was armed; `already_ready`), and removes a stop at READY it armed itself, on timeout (`ready_stop_disarmed`) or when another stop ends the wait (one from `run` `stop_at_ready` stays), so it no longer fires on a later END. `already_ready` is a guess: see manual 3.5.
- Structured BASIC: the "DIM after its use" warning follows run order: a use inside a `sub`, `proc` or `function` body no longer counts as before a DIM in the main code.
- Structured BASIC: no false "used before it gets a value" warning for a global that a `sub`, `proc` or `function` body reads when the program assigns it somewhere. The check follows the text, not the calls. Locals, parameters and globals never assigned still warn.

### Documentation

- `docs/game-tests.md` describes the MCP `game_test` tool and the BASIC mode; manual 3.5 says to restart the MCP client after an upgrade (some clients keep the old tool schemas) and that a build deletes the previous output first.

## [1.9.0] - 2026-12-24

### Added

- MCP: `listing` returns the numbered BASIC listing read back from the built PRG with each line's LIST length, and for structured BASIC the map from `.sbas` lines to BASIC lines and the long-name to two-letter variable table. See manual 3.5.
- MCP: `type` types keys into the running program through the KERNAL keyboard buffer (C64, VIC-20; petcat key names such as {return}, {up}, {f1}; long texts are fed as the program reads them). `game_test` replays `tests/*.gametest.toml` in VICE with the IDE's results. See manual 3.5.
- MCP: `screen` returns the text screen (C64: from the VIC bank and screen base, not always $0400; VIC-20 too), reverse cells, optional colour RAM, screen codes and a PNG in the build folder. `wait_for_screen` waits for a text. `run` `stop_at_ready` and `wait_stop` `until_ready` stop a BASIC program at READY. See manual 3.5.
- Manual: a short version history (section 3.8) says which version brought the command line (`pagezero build`, `test`, `run`: 1.5.0), the MCP server (1.5.0), game tests and the built-in emulator.
- Structured BASIC: `#pack off` gives every source line below it a numbered line of its own (one DATA per line for type-in listings), `#pack on` packs again. The manual now describes the packing rules (80 characters, what starts a new line, DATA). See manual section 7.4.
- Move Line Up and Down (Ctrl+Shift+Up/Down, Option+Up/Down on a Mac) and Duplicate Line Down and Up (Ctrl+Shift+D and K, Option+Shift+Down/Up), in the Selection menu and the palette. They work on every line a cursor touches, the selections follow, bookmarks, breakpoints and folds go with moved lines, one undo step.
- The IDE window opens at the size and the place it had when it was closed, maximised or full screen again if it was. Kept in `session.json`. A place no longer mostly on a screen (monitor gone, resolution changed) is left to the system; the title bar always stays on screen. Wayland restores the size and the mode only.
- Git panel: Rename for a local branch (the current one too), New Branch from Here for a branch or a tag (Enter switches to it, a button only creates it) and Check Out for a tag (detached HEAD, asked first). In the right-click menus.
- Built-in emulator: a symbolic keyboard mapping (Settings, Keyboard mapping; `[emulator] keyboard = "symbolic"`). The character a key types is the character the C64 gets, so Polish and German layouts work: `"` is SHIFT+2, characters with no C64 key are ignored. Fast typing is queued, nothing is lost. Return, cursor keys, F-keys and Esc stay positional. Positional is still the default.
- Git panel: right-click menus (and Shift+F10) on the rows of the Branches, Tags and Stash tabs: switch, merge, rebase, history, delete and copy name for a branch; show commit, delete and copy name for a tag; show patch, apply, pop and drop for a stash. They run the same actions as the buttons, ask the same questions before deleting, and a greyed item says why when clicked.
- Debug in Built-in Emulator (`Build > Built-in Emulator`, palette `debug.builtin`): the same dock and debug bar as VICE, driving the built-in C64 directly. Breakpoints with VICE-style conditions, ignore counts and logpoints, load/store/exec watchpoints, all steps, Run to Cursor and to a raster line, registers, memory banks, call stack and cycle counts.
- With the run target set to the built-in emulator, Debug uses it too and falls back to VICE (saying why) for BASIC, extensions, tapes and cartridges. Rewind, snapshots, the profiler, coverage, the timeline, the VIC capture, history and drive debugging stay VICE only and say so.
- Built-in emulator: a project that builds a D64, D71 or D81 now runs and debugs there. The image becomes drive 8 and its first PRG starts as LOAD"name",8,1 and RUN or SYS do; stop at program start and breakpoints work. Disk images no longer send Debug to VICE; cartridges, tapes and loader disks still do.
- Built-in emulator: choose the SID chip, 6581 (default) or 8580, in `Settings > Emulator > SID chip` (`[emulator] sid_model`). The running machine switches at once and keeps its registers.
- Built-in emulator: an NTSC C64 (6567R8: 65 cycles, 263 lines, 59.826 Hz, TOD at 60 Hz, SID at 1022727 Hz, 384x232 picture) beside PAL, chosen by the video standard setting VICE uses (`[emulator] video`, now under Settings, Run). A running machine takes a change at its next reset or Run. Run to Raster Line takes lines 0-262 there.

### Changed

- Editor: the hover on an instruction marks the row of the addressing mode its operand uses (zero page or absolute from the gutter's size or the value), with the opcode, bytes and cycles of that row.
- Debug > Panels without a debug session: the empty dock it opens now closes by itself when the keyboard leaves it or on Escape, and the keyboard goes back to the editor; a session dock and kept profiler results are not closed.

### Fixed

- Counts in about 60 messages use the right plural form in English and Polish (1 plik, 2 pliki, 5 plików; "1 hint", not "1 hints"); a locale test flags any new count without a plural group.
- The status text for a disabled command (palette and menus) comes from one translatable template instead of joined pieces.
- The session (open tabs, layout, bookmarks, breakpoints) is saved as compact JSON and never larger than the program reads back: the oldest projects' entries go first. A session file that cannot be read is kept as `session-damaged.json` (up to five numbered copies; the oldest is replaced) and the window says so.
- Encyclopedia: closing it, or running the next step, no longer deletes the temporary folder of a step that is still building or starting VICE; the folder is removed once that run has ended, and at exit.
- After a crash, the next start says that PageZero closed unexpectedly, with Open crash.log. Each running copy has its own crash file, merged into `crash.log` at the next start, so a clean exit of one copy no longer deletes the crash output of another.
- An internal error in a background task (settings, local history, tests, music tools and others) no longer says "The project package job failed.": the message names the task, its stack goes to `crash.log` with an Open crash.log action, and the Settings dialog no longer stays "loading".
- Settings, Settings file: the file is checked off the UI thread, and an empty file is created only when there is none, never when the check fails for another reason.
- A `settings.toml` that does not load is now said at start, in a notification that names the line and opens the file. The Settings dialog says so too, instead of showing the defaults and "Saved.", and no change made there is written into the broken file.
- Go to File and the breadcrumbs file picker list the files of the folder that is open now, not of the first project opened, and see files created, renamed or deleted since the list was built.
- Settings: a toggle or a path set in the window can no longer make `settings.toml` unreadable. Edits find tables and keys with a UTF-8 BOM, spaces or quotes, edit dotted and one-line inline tables in place, keep CRLF, and an edit whose result would not load is refused with a message naming the line.
- Debugger: steps, Continue and Step Out from a breakpoint a step arrived at move on (computer and drive), not counting the repeated hit. Run Back skips drive breakpoints and refuses drive code lines. A drive breakpoint on a tight loop no longer blocks the monitor; Reset, Restart and Load Snapshot from a drive stop keep drive breakpoints on. The target switch reaches drive 9 without drive 8.
- MCP `listing`: a RETURN byte inside a BASIC line (in a string) is listed as `{return}` (`{$0d}` outside quotes) and no longer splits the line into a made-up one; `stale` compares the tokenised bytes, so `{white}` and `{CLR}` no longer raise a false warning.
- MCP `screen`: `png` is refused on the VIC-20 (its colours are not the C64's), the VIC-20's reversed ROM character sets are named right, and `build/` is matched with the file system's case rule.
- MCP: the stop at READY is per run (`stop` or a plain `run` removes it, your own breakpoint at $A84B is never changed) and C64 only, as BASIC debugging is. `game_test` stops after 10 minutes with the rows so far.
- Git: a cancelled or failed Clone removes the folder it made, Clone trims the pasted address, and renaming a branch to its own name says so.
- Editor: Undo puts back the bookmarks (with names), breakpoints (condition, counts, log, enabled state) and folds of the lines an edit deleted, also after a multi-place edit, a reload from disk and Vim `dd`; Redo takes them away again.
- Vim `:m` moves the lines as one undo step and their bookmarks, breakpoints and folds go with them; Undo moves them back.
- Debugger: native Step Out (a routine that pushed something) no longer ends inside the routine after an ignored breakpoint, a logpoint or a skipped IRQ; after a skipped interrupt it waits at the interrupted instruction. Restart inside a debug session drops the memory Undo and Redo history.
- Debug dock: long C variable names and BASIC array labels end in an ellipsis with a tooltip, symbols around PC scroll and mark the current one also on a label, the memory Undo message in the I/O area is one translated string and knows the machine's I/O chips. The picture import list says it is looking until the scan ends. Manual: Xemu lacks Step Out, not Step Over.
- Built-in emulator: the virtual drive never follows a symbolic link to a file in the project folder. Links are not listed, LOAD answers FILE NOT FOUND, SAVE (also `@0:`) never writes through one, and a file swapped for a link after the listing is not read.
- Built-in debugger: the emulator panel's Reset now moves the debugger's stop to the reset vector (registers and views follow), the panel's Run/Pause are the debugger's Continue/Pause, the toolbar says "Stopped in the debugger", and Build and Run in Built-in waits until debugging stops instead of hanging the start.
- Built-in debugger: a breakpoint on a trapped KERNAL entry (LOAD at $F4A5, SAVE, serial bus) stops before the trap, Step Into over it stops at the return address, a load watchpoint on the byte after a multi-byte instruction stops, store watchpoints see LOAD's bytes, and Run to Raster Line no longer skips a frame.
- Built-in emulator: C64 keys and joystick directions released while Cmd, Ctrl or Alt is held no longer stay down, and leaving the window releases them. Reset drops typed keys still queued. Program and disk files are read without stalling the window.
- Built-in emulator: after an autostart $BA is 8 and the name and end address are set as LOAD"name",8,1 leaves them, so multi-part programs load their next file. Folder LOAD finds names SAVE had to escape ("HI/LO", "CON"), re-checks the folder was not swapped for a link, and answers FILE TOO LARGE for oversized files.
- Built-in emulator: on Windows and Linux the C64's C= key is Alt, as the manual says (Ctrl was C= on every OS, so Ctrl+S and the other IDE Ctrl shortcuts typed C=+key into the C64). Ctrl is the IDE's there; Tab is CTRL everywhere. AltGr (Ctrl+Alt on Windows) is never C=, so characters typed with it still reach the C64 in the symbolic mapping.
- macOS: shortcuts with Shift on a punctuation key did nothing, because the key arrived as its Shift character (`}` instead of `]`). Cmd+Alt+Shift+] and [ (next and previous bookmark), Cmd+Alt+Shift+. (Restart Program), Cmd+Shift+[ and ] (Fold, Unfold) and Cmd+Shift+\ (Split Down) now work; such keys are named by the physical key while Cmd or Ctrl is held, and typing is unchanged.
- Linux: shortcuts with Shift on a digit or punctuation key (Ctrl+Shift+[ ] \, Alt+Shift+1 to 0, Alt+Shift+, ; - [ ]) never fired, because the key arrived as its Shift character. While Ctrl, Alt or Super is held the key is now named by its unshifted symbol; typed text is unchanged (a patch to the bundled Gio, written without a Linux build).
- Dead keys on shortcuts: documented that a key with no ASCII character (the German dead acute, the French circumflex) is named by the US table on macOS, so Cmd+acute fires Cmd+=; Linux leaves such a key alone.
- macOS: an Option chord in a text field (Git commit message, find fields, palette, scratchpad, tree name, ask strip, debug prompt) typed its character and also ran the command bound to it (Option+Shift+F typed "Ï" and ran Format). The field now owns Option chords without Cmd or Ctrl: the character is typed and no command runs.
- The idle debug dock closed when its own splitter got the keyboard (Tab to the splitter to resize it with the arrows); the splitter now counts as part of the dock.
- A bottom panel that a shrinking window collapsed while it had the keyboard left the keyboard nowhere. It now moves to the panel's strip (Enter expands it), and a panel closed for lack of room gives the keyboard to the editor.
- Git panel: Switch, Merge, Rebase, Pull, Stash, tag checkout, Discard, Abort, Continue, cherry-pick and revert now reload the open tabs and the explorer when they end, also when they stop on conflicts (the markers show). A clean tab takes the new text; a tab with unsaved edits keeps them and asks, as for any outside change.
- Git panel: a branch with the same name as a tag is listed as itself (not `heads/x`) and Switch, Rename, Delete, Merge, Rebase and History reach the branch, not the tag. The History tab no longer loses the files of a commit when the selection moves while the previous one is read.
- Git panel: menu items act on the row they were opened for; Show, Apply, Pop and Drop check that the stash entry is still the one listed (else "The stash list changed"), and the questions name it by index and message. The selection stays on its branch, tag or stash after a refresh.
- Git panel: with a detached HEAD, Merge and Rebase say that no branch is checked out; New branch and New tag trim the typed name; Delete branch is greyed while the panel is not ready.
- Graphics editors: a failed live write to VICE shows a sentence in the UI language (no raw `ide:` or `binmon:` text). Tools install errors (hash mismatch, unsafe archive, a folder PageZero did not make, no curl) are translated, and the install question names the tool, not a settings key.
- Text monitor: a drive memory dump whose ASCII column ends in text like `(C:$1234)` is no longer taken as the prompt. A multi-response call of the VICE monitor is capped at 64 MiB in total. Profiler CSV export also guards a field that starts with a tab or CR.
- Code coverage: `build/coverage.info` is no longer written through a link that leads out of the project, and a write error is shown in words.
- Music: a sidreloc or tracker export that ends after another project was opened only shows a note. Both can be cancelled (Cancel button, Escape in the panel) and stop with the project. Their failure reasons are translated.
- Hardware: a timeout, a wrong device on the TeensyROM port, an unknown storage and a port that is not serial show translated messages. TeensyROM names that differ (case, spaces, accents) no longer share a card path; such names get a short hash.
- A reused emulator that ends during a Run shows Exited, not Running. The Insert Include toast of a graphics export goes only into its own document. The MEGA65 network warning is documented as once per IDE run.
- Editor: deleting whole lines (Vim `dd`, a selected full line and Delete) moved their bookmark, breakpoint and fold onto the next line and dropped that line's own (a breakpoint's condition and log too). The marks of the deleted lines now go with them and the next line keeps its own. Undo puts them back (see the Undo entry above).
- Editor: Rename Symbol, a reload after an outside change (git checkout, a formatter) and a local history restore replaced everything from the first to the last change as one edit, dropping the bookmarks, breakpoints and folds on the unchanged lines between. Each changed run of lines is now its own edit in one undo step.
- Find and Replace in Files read only the saved files: unsaved text in an open tab was not found or replaced, the counts were the disk's, and a click on a hit in an edited tab landed on the wrong line. Open files with unsaved changes are now searched and replaced in the editor's text.
- Replace in Files no longer looks up every open tab's file on disk for each result file on the window's thread, which could freeze it for seconds with many tabs on a slow or network disk.
- Linux: Ctrl or Alt chords on an AltGr symbol (French `\`, Nordic `\`, German `]`) keep their name; only Shift-level keys are renamed to the unshifted symbol.
- Settings: word wrap, video standard and SID chip change only once the file was written. Settings edits keep a trailing comment.
- macOS: Quit reads the window position and cleans up like closing the window. Crash files get a unique name per run and old empty ones are removed. Clone removes only a folder it made.
- Renaming or moving an open file to another extension in the explorer (`notes.txt` to `notes.asm`) now switches its tab's language at once: highlighting, completion, hover and diagnostics follow, as after Save As. Before, the tab kept the old language until it was closed and opened again.
- Explorer: when only some dragged entries could be moved, the error was overwritten at once by "Moved N items". The toast and the status line now say how many failed, the first of them and why.
- Renaming a folder on macOS or Windows could cut the paths kept for files inside it (tabs, bookmarks, breakpoints) one byte off when a stored path spelled the folder in another case with a letter like İ. The paths are now cut by their elements.

## [1.8.0] - 2026-12-24

### Changed

- Bottom panels: when Scratchpad, Git and the result tabs are stacked and the editor would drop under about eight lines, the lower panel collapses to a strip (name, chevron, close button) instead of the oldest panel being closed; a click, Enter or Space on the strip, or the command that opens the panel, expands it and collapses the other if needed.
- Editor: hovering an instruction (lda, sta, jsr) in an assembly file shows its name, the flags it changes and a table of modes with opcode, bytes and cycles; the prose stays on F1.
- F1 on nothing: a toast says "No help for what is at the cursor." with a Help button that opens the help panel, besides the status bar line.
- Git panel: the status of a file (Changes, Untracked, History files) is an icon in the letter's colour instead of a bare letter M or ?, and its tooltip names it ("Modified", "Untracked").
- Game Routines: the help preview has space between paragraphs, bold headings, entry point names on a code chip and their In/Out/Changes lines indented under them.
- Music panel: the Tunes and Effects tabs look like the result tabs, the effect steppers are framed with minus and plus buttons like in the graphics editors, labels use the UI font (data stays monospaced), and the song line is no longer cut before the Locate tracker button.
- Problems panel: when it is empty it says how to fill it: "No problems. Build with Shift+Cmd+B to check the code." (the key follows your keymap).
- Explorer: the folder icon of hidden and build folders keeps enough contrast in the light and Solarized themes.
- Editor tabs show the file's type icon like the Explorer; TOML and similar files have an "=" icon and Markdown an "M", apart from plain text.
- Tools and Emulators: when the check is done the title line shows how many tools were found ("13 of 46 found").
- New Project: the recommended template is the first row, and a template that needs another program says so on its row ("needs cc65", "wymaga: oscar64") instead of only in the text below.
- New Project: a filter field above the template list keeps the templates whose name, machine or language holds the typed words. Escape clears it first; an empty result offers "Clear filter". Enter moves to the name when it is empty, and creates the project from the selected template (same checks as Create) once a name is typed.
- Settings: a row of category buttons under the search field jumps to Appearance, Editor, Run, VICE and the rest (the current one is lit); PageUp and PageDown move between categories from the keyboard. The row hides while a search is typed.
- Watch tab: the empty state explains what to type (a variable, an address, b($d020) for a byte, w(ptr) for a word). SID debug tab: the player's Measure action is a real button with a tooltip.
- Import dialog: the two previews have the captions "Original" and "Result", and the path field is called "Image file:" ("Plik obrazu:").
- Charset and sprite editors: the Multicolour switch shows a check mark while it is on, besides the pressed colour.
- Profiler, Raster timeline, VIC lines, Coverage and Heat map tabs: the buttons are the shell's buttons with icons, and the tooltips give the command's name and key or the reason a button is off. Exact writes is a real toggle, its range a button, and Help an icon button; the hint names "Show so far".
- Find bar: the replace option "Keep case" is named "Preserve case", like its command.
- Hex view: a header line numbers the byte columns 00 to 0F and names the text column.
- Flow view: the PAL/NTSC button of the line timeline shows a pressed state while NTSC is on and keeps a gap from the timing title.
- Debugger: the Computer and Drive 8 buttons have tooltips ("Debug the computer's CPU", "Debug the disk drive's own CPU"), and the Memory tab's Type bytes button says "Type hex bytes at the cursor address".
- Tile/map editor: the "Map size" and "Tile size" fields have tooltips on their names that say what to type (width x height, for example 40x25) and that Enter applies it.
- Find bar under the result tabs: the tab's X is a stop of the Tab ring, so the keyboard reaches a close action (Enter closes the bar); the focus frame shows on the X.
- SID player: when the length is unknown and no HVSC folder is set, the Playback card has a "Set HVSC folder" button that opens the HVSC tab (the Songlengths database comes with that folder; nothing is downloaded).
- SID player, HVSC tab: the search field and the tune list are rounded boxes of the shared look (the field has the accent border while typing), like the cards and buttons of the Player tab.
- Find in Files: the result list uses the height it has, so in a short window it shows fewer rows (like References and Bookmarks) instead of being cut off at the bottom.
- Find in Files, References, Bookmarks and Local History share one bottom area with a tab per open panel (each with a close X) instead of stacking and squeezing the editor; opening another adds or shows its tab, the Next/Previous Tab keys switch them while the keyboard is in the area, and Escape closes the shown one.
- SID player: one transport row instead of two, the cards stack and the Player tab scrolls when the panel is narrow (nothing is clipped), and register lines never break. Music Tunes and Effects panels use real buttons with icons and key tooltips, `-`/`+` steppers on effect fields and hover on rows; the key legend is a short hint.
- Disk view: the toolbar has icons, collapses to icons with tooltips when narrow, and the block map has a colour key; the type legend says what `<` and `del` mean. Tile/map editor: controls are named unambiguously ("Map width", "Zoom", "CTM version") and have tooltips, including Optimise and "Turn chars too".
- Variables tab, All scope: the Watch values refresh live while the program runs (with the live preview on), like the Watch tab.
- Problems panel: a close button (X) at the top right, a real check box for "Tests only", an icon for each severity, and the header counts Info too. The Encyclopedia's Close is an X button like the other panels.
- Completion popup: a small icon marks symbols and snippets; the word "snippet:" is gone from the detail.
- Debugger values after a line are set further from the line's comment.
- Built-in emulator panel: the toolbar has icons with labels like the debug bar (Run/Pause, Reset, Warp, Joystick, Disk image, Project folder), the ROM and drive notes wrap under it with an Open Settings button, and the toolbar shows a short "Keyboard: C64" badge while the long sentence stays in the status bar.
- Settings has a Rewind switch under Debugger; the Rewind tab and the Step Back tooltip say how to turn rewind on, with an Open Settings button, instead of showing a config key.
- Graphics editors: the zoom button reads "Zoom 17x", the palette button "Palette: Pepto", and counters read "Sprite 0, 3 in all" and "Frame 1 of 4". The import dialog rates the colour error in words and explains why the Text targets are off. The empty Breakpoints tab offers Add breakpoint at cursor.
- Settings: the Emulator category is split into Run, VICE and Built-in emulator; the list uses the height of the window, the search is a real field with an icon, and the line on how to change a value appears once at the foot. Polish run labels read naturally ("Cel uruchamiania").
- Help menu: shorter titles without the "Help:" prefix, "Show Next Step", and "Customize Keyboard Shortcuts…" for the keymap file. Build and File menus have more separators. All dialog titles are bold and in Title Case.
- Debugger dock: one "Variables" tab with a Locals / Globals / All switch replaces the three overlapping variable tabs, and the separate Registers tab shows only in a dock too narrow for the registers column. The old commands still work.
- Variables tab: the All scope lists Locals, Globals and Watch again, with Add and Delete for the watch rows; the Watch tab stays.
- Open Folder on a Mac is Cmd+Shift+K (it was Cmd+Shift+Alt+D); Windows and Linux keep Alt+Shift+O.
- Problems panel: the severity column fits "ostrzeżenie". Emulator panel: Back to editor and Close are icon buttons. Hover card: more room on the right and a visible border in light themes. The Run on menu shows the current machine on its Machine row. Bookmarks empty state: macOS key symbols are spaced.
- Polish wording: an editor, graphics, hex or debugger tab is a "karta" now, and a code bookmark is a "zakładka" (no more "w kodzie"), so the Go menu rows differ.
- Graphics editors: a wrapped hint in the side panel (the NUFLI note) keeps normal line spacing instead of a control-high gap.
- Debugger Graphics tab: the setting buttons (Mode, Address, Cells, colours) have tooltips that say whether a click cycles the value or asks for one.
- View menu: Language is a submenu (English, Polski) and the focus commands (Focus Debugger Dock, Focus Editor, Focus Notifications, Dismiss Notifications, Focus Editor Group) are in a Focus submenu; no key changes and the command palette keeps every command.
- Debug menu: Panels and Options stay enabled without a debug session; a panel opened then shows its "needs a debug session" state with a button that starts one.
- Debug toolbar: Apply Changes has a lightning bolt icon so it no longer looks like Restart, and the button at the right end that shows or hides the panels has a tooltip with what it does and its key.

### Fixed

- Closing a document releases what the assistant (BASIC and assembly checks) kept for it, so a long session with many opened and closed files no longer holds their texts.
- Notifications: a toast waits while the editor shows a hover card or the completion list, so it no longer covers the last rows of the popup; it returns when the popup closes.
- Hint toasts ("Build it with...") wait while a dialog or the Git panel is open and come back after; they no longer sit over the Routines or Settings dialogs.
- Tutorial chooser: the first row no longer has a focus frame when the panel opens; the frame appears after the first key (Tab, arrows).
- F1 on a memory address: the help page no longer repeats the title in its first line; it shows the decimal address and the chip.
- A tab in a source line no longer draws as a missing-glyph box in Find in Files, Bookmarks, Local History, the debugger tables and the hover and completion popups; it shows as spaces.
- Memory map panel: a close button (X) with a tooltip at the top right, like the other panels. The find match highlight is stronger in the light themes.
- Tutorial chooser: a long tutorial title ends with an ellipsis and no longer runs into the "Choose folder..." link, which now sits on the line under the title; the footer note wraps instead of being cut. The button that leaves a tutorial is named "All tutorials".
- A failed build underlines its errors and warnings in the open files (as the hint promises) until you edit the file or build again.
- Find in Files says "1 match in 1 file" (and "1 trafienie w 1 pliku" in Polish) instead of "1 files".
- The hover card no longer cuts the end of its bold first line, such as the binary value of a register.
- Sprite multiplexer list: rows over the limit are marked with a stripe and keep readable text in every theme.
- Debugging: once the program is stopped, the status bar shows the stop reason, not the long "no start address" advice (which is now shorter).
- Import and conversion messages in the graphics editors go away when you switch to another tab; the Memory map says when the last build failed; "1 song" is no longer "1 songs"; the charset editor names the character once.
- The toolbar chip shows "Built-in" when Run goes to the built-in emulator, and its menu can switch between VICE, Ultimate and the built-in emulator.
- Examples window: the README is drawn as formatted text (headings, code, lists) and the title appears once.
- Hovering the address and cycle columns of a line without code now explains the columns.
- Built-in snippet titles (loop, irq, for) follow the UI language in the completion list and Insert Snippet.
- The diff in Git history and Local history uses the monospace font, so `--` and `-0,0` read correctly.
- Disk block map: the legend swatches have an outline, so the white "selected file" swatch shows on a light panel.
- Problems panel: the title, counts, Tests only check box and X sit on one centre line.
- Memory map: the empty-state message wraps over two lines instead of ending in an ellipsis in a narrow panel.
- Tutorial: the buttons wrap onto a second row in a narrow panel (no more clipped "Wszystkie samouczki"); a goal ends with a full stop before "Zakończ wiersz klawiszem Enter".
- Examples in Polish: the README section captions are Polish ("Czego uczy", "Do wypróbowania") and a line says the README text is in English.
- Flow view: a node's info reads "Linia 50, Bajty 18, cykle 28" (comma between the line and the size).
- Raster timeline: the empty hint names the button as it is labelled ("Press Capture frame", "Naciśnij Nagraj ramkę"). The buttons are already the shell's kit buttons.
- Variables tab, All scope: when empty it explains where locals and globals come from and offers Add expression.
- Emulator panel: the ROM notes are one short line ("Not a known ROM image: character, BASIC, KERNAL"); the checksums moved to the tooltip of the Settings button.

## [1.7.0] - 2026-12-22

### Added

- Built-in C64 emulator beside VICE: a panel with the C64 screen (whole-number scale), sound, keyboard mapped by position, joystick on the cursor keys, Run/Pause, Reset, Warp and drive 8 from a disk image or the project folder. Build and Run in Built-in Emulator (Alt+Shift+-, Cmd+Alt+- on a Mac), or set Run to use it in Settings.
- The built-in emulator uses the ROMs of your VICE installation or ROM files you choose in Settings; PageZero ships no ROMs. It has no true 1541 (no fast loaders), and no cartridges, tapes or REU yet.

### Fixed

- Hex view on Windows and Linux: Ctrl+PageUp and Ctrl+PageDown switch tabs, as in the code editor (the window took them anyway, so the hex view page move never ran).

- Built-in emulator: SAVE to a disk image is written to the image file (it was lost), SAVE never follows a link out of the folder, a failed SAVE shows a BASIC error and a message (read-only, gone, other); a good one says "Saved to <image>", `OPEN15,8,15:INPUT#15` no longer freezes, Reset also resets the sound chip, and a KERNAL file in the BASIC slot is refused.
- Tutorials: the chooser scrolls with the wheel, has a scroll bar, and Tab brings the focused tutorial into view; the last tutorials were out of reach in a small window, and the footer line was drawn over them.
- The wheel also scrolls over the links of an Encyclopedia entry. Scroll bars in lists (Examples, Routines, Encyclopedia, command palette, Settings, tutorials, tool windows) can be dragged or clicked in a wider area than the thin bar shows.
- Settings search is a real text field: Left, Right, Home, End, select all and paste work in it and no longer change the selected setting. Down or Tab moves to the list, where Left and Right change a setting.
- Right click on a row selects it and opens a menu: Bookmarks (Go to, Rename, Remove), References (Go to), Git changes (Stage or Unstage, Open diff, Open file, Discard) and local history versions (Compare, Restore, Copy, Save As). Problems, Bookmarks and local history rows show hover like the Git panel.
- The bars between the Explorer, the editor groups and the SID panel can be focused and moved with the arrow keys (Shift for bigger steps) and have names for screen readers; Escape (or a cancelled pointer) during a drag of any bar, the debug dock's too, puts the size back.
- The completion list ends a long label with an ellipsis instead of cutting it, and keeps the detail column readable in a narrow editor.
- Polish: inlay hints have one name in the menu and in Settings.
- The mouse wheel and trackpad scroll a list when the pointer is over one of its rows, not only over gaps: the New Project template list, the Encyclopedia entry list, Examples and Routines did not scroll over their rows (Examples and Routines did not scroll at all).
- New Project: the template list is a framed box now, and its machine headers (C64, VIC-20, ...) are bold capitals on a band with a line under them, so they no longer look like rows you can click.
- macOS: a Cmd key combination the input method did not pass on (such as Cmd+Alt+- for Build and Run in Built-in Emulator) was lost; it is delivered now. `PAGEZERO_KEYLOG=1` prints what the system sends for each key to stderr (typed characters are not logged).
- Built-in emulator: F12 (and Shift+F12) on the focused C64 screen now gives the keyboard back to the editor; the window's Go to Definition took the key before. The panel also has a Back to editor button.
- Git panel: staging, unstaging or discarding only some lines of a new file, and staging some lines of a deleted file, now works instead of failing with "does not fit the file any more". Restoring only part of a deleted file says to restore it as a whole.
- Built-in emulator keys: while the C64 screen has the keyboard, F1 to F8 reach the C64 and no IDE command runs (F5 no longer starts Debug). C= is Alt on Windows and Linux (Ctrl stays the IDE key) and Ctrl on a Mac. The status line says F12 gives the keyboard back.
- Built-in emulator: a ROM change in Settings applies at the next start without restarting PageZero; the panel shows no sound, unknown ROMs, drive 8 off and what drive 8 serves, no longer says "jammed" after Run, and a closed project's folder is taken out of drive 8.
- Windows and Linux: tapping Alt no longer moves the keyboard to the menu bar while a dialog, the command palette or the built-in emulator's screen has it (Alt is the C= key there); Enter could run a menu item hidden behind the dialog.
- Hex editor: F3 finds the next hit, Ctrl+F (Cmd+F on a Mac) asks for the bytes to find and Ctrl+G (Cmd+G) asks for an address while the hex view has the keyboard; the editor's Find, Find Next and Go to Line took these keys before and nothing happened.
- JetBrains keymap: F2 now renames in the file tree, a disk image's directory, the Bookmarks panel and the Snapshots tab, and Shift+F2 edits a snapshot's note; the window's Next Problem took the key before. A list or view that uses a key of its own now always gets it while it has the keyboard.

### Changed

- Colours: code keeps its usual colours in every theme and reads at 3:1 or better on the selection and the stopped-line fill (the fills are weakened where needed, so Nord and Solarized stop lines are paler); disabled text and the current line's number reach 3:1, and borders on hovered rows and the Solarized selections are easier to see; the theme test checks these pairs.

## [1.6.0] - 2026-12-22

### Added

- VICE start-up errors that had no sentence of their own now read as a translated message with the first line of the error quoted in it, like the other start-up failures (timeout, quit while starting, port taken).
- Music panel: tabs, action buttons, tune rows, effect parameter rows and effect names have roles, labels and a selected state for screen readers. The focused panel has a visible ring. Closing the panel with Escape while the Effects bank is unsaved says so in the status line (the edits are kept).
- Local history: a version recovered from its file after the index was lost keeps its Binary mark and is labelled "Recovered". An index that is only unreadable for a moment (too many open files) is retried and no longer set aside as damaged.
- The missing-VICE bar has a screen reader label. When there is no settings folder, a Run that finds no VICE says that settings cannot be saved.
- Themes: Accent, Error, Warning, OK, Info, Changed and the other semantic colours keep AA contrast (4.5) on the hover and pressed fills in every theme.
- Settings: every row has a one-line description, shown under the rows for the chosen row and as a tooltip. VICE options say they apply when VICE starts next (or after a restart). A key that cannot save says why (file still loading, no settings folder) instead of doing nothing.
- Tools path box and Locate accept a macOS .app bundle (the program inside it is saved); a leading ~ is expanded, %NAME% and $HOME get their own message, and every path refusal says what to do next. New Project: a missing folder is named, with how to go on.
- Tools window: the "Problem:" line is a translated sentence with the next step (for example "Choose the program itself, not its folder"). The raw error or program output is in a tooltip, shortened.
- A settings file that cannot be read now says so, with its path, instead of "Cannot build". The heat map Reset button is off during a coverage run and says why.
- Local history: the key of a file ignores case on macOS and Windows, so `Foo.asm` and `foo.asm` share one history. Histories kept under the old keys are merged into the new one the first time a file is used (nothing is lost). A rename that changes only the case keeps the history and updates its name.
- The foreign import report (IMPORT.md) and its notes are translated (English and Polish, with Polish plurals). The warning toast of an import names the first warning, and "1 warning" is no longer "1 warnings".
- New command Restart C Language Server (`lsp.restart`, Tools menu and palette). When clangd fails for good, the message and the "clangd: stopped" status bar item offer Restart.
- The debug dock is usable from the keyboard on every tab: Breakpoints, Watch, I/O, Disassembly, Variables, Locals, Vars and the VIC lines table are lists with Up and Down, Page Up and Page Down, Home and End and Enter. Enter or Space toggles a breakpoint or an I/O register, Delete removes a breakpoint or a watch.
- Disassembly: M marks the selected row, Down and Up at the edge scroll the listing, Home follows PC again. Registers panel: arrow keys move over the registers and flags, Enter edits one or flips a flag. SID and Gfx tabs scroll with Up, Down, Page Up and Page Down.
- Every Debug > Panels command (groups and panels) moves the keyboard into the debug dock. Escape or Tab gives it back to the editor from any dock tab.
- New commands Focus Debugger Dock and Focus Editor, in the View menu and the palette. They have no default key.
- The Snapshots tab works from the keyboard: Up and Down select, Enter restores, F2 renames, Shift+F2 edits the note, Delete asks and deletes. Rename, Edit Note and Delete Selected Snapshot are also commands in the palette.
- The Snapshots panel, opened by a command, takes the keyboard like Tutorials; Escape gives it back to the editor. F1 help keeps the keyboard in the editor because it follows the caret.
- The Tutorials panel works from the keyboard: opening it from the menu or palette moves the keyboard into it, Tab and the arrows reach the tutorials, "Choose folder...", the step buttons and Close, Enter presses, Page Up and Down scroll a step, and Escape closes it and gives the keyboard back to the editor.
- The five graphics editors give screen readers names and roles: tool buttons use their tooltip name, colour swatches read "Colour 6, blue" with the selected state, the canvas and sheets have one name each (for example "Sprite canvas, 24 by 21"), and the text fields are labelled.
- The address field of the Memory tab has an accessible name ("Memory address").
- Problems panel: T turns the Tests only filter on and off (shown in the toggle's tooltip).
- Gfx tab: Home goes to address $0000 and End to the last page (they did nothing).
- Disassembly: the program counter row has its own tint in every theme (checked for contrast), a bar on its left and a screen reader label, so it no longer looks like the keyboard selection.
- Graphics editors take Undo, Redo, Save, Copy and Paste from keymap.toml instead of fixed Ctrl/Cmd+Z, Y, S, C and V, and their tooltips show the real binding (none when the command is unbound).
- The `keymap.toml` template lists every command id.
- Assembler: a warning for `jmp ($xxFF)` on the NMOS 6502, whose indirect jump reads the high byte from the start of the same page.
- The close buttons of the Git panel and the Help panel have a tooltip and a screen reader name, and the Help panel's close button is a stop of the Tab ring.
- Git panel: a path in Changes, a branch name or its info, a tag name or message, a stash message, a submodule path or description and a commit file path that are cut with an ellipsis show the whole text in a tooltip and for screen readers, as commit subjects do. Open Recent and References rows do the same.
- The editor undo history of a document is capped at 64 MiB of text; the oldest steps are dropped and the status line says so once.
- Graphics editors: the undo history of every picture kind is capped at 32 MB, and the status line says once when the oldest steps were dropped. Errors of the graphics file readers are translated, without the `gfxfile:` prefix.
- Debugger messages: errors at the bottom of the debug dock and of snapshot, rewind, profiler, coverage, raster timeline, VIC lines and panel reads are sentences in your language with a next step ("The emulator did not answer. Wait a moment and try again, or restart it with Build and Run."). The emulator's own text is in the tooltip.
- Graphics editor messages for a failed live write, a bad address, no graphics data at the cursor and a failed import say what to do next, and show the technical error only after that.
- The clangd restart and failure messages give a short translated reason; the raw text and the end of its standard error go to the Problems panel as info rows.
- When a new emulator (after a reattach or an Apply Changes restart) refuses the exact write count of the heat map, the layer says so and tells you to turn Exact writes off and on. The counts so far stay.
- The bench prints the key frame split into layout, drawing and the rest (not budgeted), and the key-to-frame line says it includes the GPU wait. No existing measurement changed.

### Security

- MCP write_file checks a `pagezero.toml` in any folder (any letter case) like the root one, and also refuses scripts, shortcuts, build files and editor, CI and hook configs (.py, .js, .lnk, .url, .hta, Makefile, .vscode, .github and the like). It also follows symbolic links: a link that leads into `.git` or to a program file, or a dangling link, is refused. On Windows `GIT~1` counts as `.git`.
- MCP results are capped as a whole: a structured copy over 512 KiB is left out and the text says so. `set_breakpoint` refuses more than 1024 breakpoints with a clear message.
- Command line messages lose C1 and bidirectional control characters; problem file and tool names are cleaned too. Diagnostic codes from a language server and the last line of a failed build tool are cut on a character boundary and lose invalid UTF-8 and control characters.
- The automatic, read-only git calls (status, diff, log, show and the editor gutter) switch off every filter driver the repository's configuration names (`filter.<name>.clean`, `.smudge`, `.process`), so a `.git/config` from a downloaded archive cannot run a program through `.gitattributes`. Commands you start (stage, commit, pull, checkout) keep the filters.
- A repository naming more than 64 filters, or a filter whose name contains `=`, gets an error from those automatic git calls instead of an unfiltered call.
- The editor's git gutter uses the same cleaned environment as the git panel (`GIT_DIR` and friends are dropped). Every read-only git call of the IDE runs with `core.fsmonitor=false`, no hooks, `--no-ext-diff` and `--no-textconv`. Commit, pull and the other commands you start keep normal git behaviour.
- Tool archives: entry names with a colon (NTFS streams), Windows device names (CON, NUL, COM1 and so on, with any extension) and names that end in a dot or a space are refused. Project paths also refuse `CONIN$`, `CONOUT$` and the superscript `COM¹ ² ³` and `LPT¹ ² ³`.
- A `prog8c` jar named by a target in `pagezero.toml` is Java code of the project, so it now runs only in a trusted folder (like KickAssembler); the message says how to trust the folder. A jar set in the Tools window is not gated. No other project field names a program or a jar.
- Comparing packers no longer writes a predictable `<out>.in` file: the packer works in a private folder, so a link planted at that name is not written through.
- Importing a C64 Studio or CBM prg Studio project no longer copies files behind a folder link that points outside the project folder; the file is skipped and the report names it. Importing also refuses Windows device names (CON, NUL, COM1 and so on) as file names, and Open .prg as Project no longer lets a line break in the file name add lines to the imported src/main.asm or README.
- Renaming or moving a file updates `vars.toml` and game tests only inside the project: a folder link out of the project is not followed.
- Special files: a FIFO (named pipe) or other non-regular file in a project is refused, not opened, so it can no longer hang the IDE, a build, the include scan, the MCP server, the language server or a debug-info load. This covers documents, projects, settings, keymap, disk images, PRG files, music, pictures, graphics, effects and memory map files.
- MCP: `write_file` reads at most 64 KiB of the old file, `pagezero mcp` returns after a cancel even when a call is stuck, and a last input line one byte over the limit is refused.
- Run on an example no longer leaves its temporary project behind: it is removed on the next run, and leftovers older than a day are swept from the temp folder at start.

### Fixed

- Debugger Breakpoints tab: a long file name with Polish letters is shortened without breaking the letters. Long conditions, log texts and watch expressions end in an ellipsis inside their own column, with the full text in a tooltip.
- Debugger VIC tab: while the program runs it no longer draws the "Running" message and Pause button over the VIC panel.
- Debugger Registers: Enter and Space on a register or flag are refused while the program runs, with the reason. Two quick flag toggles now flip the flag twice, and register writes reach VICE in order.
- Git: staging, unstaging or discarding a hunk or selected lines keeps the file exactly as it is: Windows line endings (CRLF) and non-ASCII bytes are no longer stripped or turned into "?", and lines next to a last line without a final newline are no longer joined.
- Git: Select All and Stage/Unstage/Discard on a big diff makes one change at once instead of freezing the window for tens of seconds.
- Git: a failed git command shows a translated sentence (English and Polish) with git's own text quoted in it; a hunk that no longer fits says to refresh the diff.
- Pascal, BASIC and Structured BASIC files with thousands of unclosed procedure headers or dead GOTO targets no longer take seconds to check, and Pascal completion no longer freezes the window on a huge file.
- C headers with an `extern "C"` guard, or with a brace split by `#ifdef`/`#else`, keep all their functions and types in project symbols, go to definition and completion. A string or `//` comment that ends in a backslash no longer shifts the line numbers or hides code from colouring, and a `#define` after a comment on the same line is coloured as a directive.
- clangd: a child process it leaves behind no longer keeps the server marked as running, and stopping clangd also ends the compilers it started. Each project has its own compile database, so two PageZero windows no longer overwrite each other's flags.
- Problems panel: the column of a problem counts characters, not bytes, so a Polish letter before the error is one column (jumping to the problem still lands on the right byte). The selection stays on its problem when the language server moves it to another line.
- Explorer: a folder listing asked for while another listing of the same folder runs is no longer dropped; it runs once more afterwards, so a folder never misses a file written meanwhile.
- Disk images and tapes: an empty or too long file or disk name is refused in the interface language (it showed the English text from the disk code in some dialogs).
- xmega65 and x16emu now close with PageZero on Windows even when PageZero crashes or is killed, like VICE. On macOS the next PageZero start closes an xmega65 left by a MEGA65 debug session; a plain MEGA65 run and x16emu cannot be told from your own emulators there and are left alone.
- Quitting PageZero while VICE is still starting no longer leaves VICE running: the start is cancelled and the emulator closed before PageZero ends.
- When the connection to VICE's monitor breaks while VICE runs on, PageZero closes VICE and says so, instead of showing "Running" while every debugger action fails. Stop no longer waits seconds for a VICE it cannot reach.
- Run right after Stop of a VICE that hangs waits for the old VICE to close instead of failing with "an emulator session is already running".
- VICE start-up failures read as sentences in your language: no answer in time (no longer reported as a crash), VICE quit while starting (with its last line), the program could not be run, no free monitor port, or the previous emulator still closing. The full text stays in Problems.
- Sound effects export: a `music/sfx_player.*` file of yours larger than 1 MiB is no longer overwritten without asking; a file too big to check is treated as yours, like any file that does not start with the PageZero marker.
- Debugging: a message in the status bar (for example "There is no snapshot yet." after Alt+F7) is no longer replaced by a late state event that only repeats "Debugging: running.".
- Tests (pagezero test, MCP, IDE): cancelling now acts within a second, also between tests, and a whole run has a budget of 2 billion cycles; tests after it are reported as not run.
- Language server: many changes in one didChange no longer re-index the whole document for each change (400 changes on 2 MB took 2.5 s).
- Game tests: a mem assertion that goes past $FFFF is refused when the file is read.
- Run in x16emu: a comma in the program path no longer breaks `-prg` (x16emu reads text after a comma as a load address). The path is made relative to the project folder; when that is not enough, the status says what to change.
- SD card copy and TeensyROM: Polish and other Latin letters in a program name become ASCII (zolw.prg, not w.prg). A name that was cut or lost letters gets a short ~hash, so two programs never share one file. The replace question names the source file.
- Disk editor: renaming a file or making a REL file refuses names with , * ? or : (LOAD cannot use them), with a message that says why.
- Assembler: a run of a million `-` or `+` signs in an expression no longer takes minutes; expressions nested deeper than 5000 levels get an error.
- Assembler: an unterminated string gives one error, not two; no misleading "did not settle" error after an undefined symbol; `stz` and other 65C02 mnemonics on the 6502 say they need the 65C02; diagnostics are sorted by position.
- Find next and previous with a regular expression in a very long line (a minified file) no longer use hundreds of megabytes per press.
- Graphics editor: a raw `.bin` of 63-byte sprites is saved with 63-byte blocks (it grew by one byte per sprite). Saving a `.petmate` project keeps the fields the editor does not model (custom fonts, border width, zoom, version).
- Editor: after the undo history was trimmed to its size cap, a save no longer asks "undo past a reload?" when nothing was undone past the reload from disk.
- Undo and Redo of a big paste no longer grow the editor's memory by the paste size each time.
- keymap.toml: an unknown top-level key or table (a typo such as `[key]`) is reported in the warnings, and the warning list stops at 50 entries followed by "and N more".
- A UTF-8 byte order mark at the start of a file no longer breaks the colours of the first line in any language. Pascal and Forth: a block or parenthesis comment that closes after byte 4000 of its line no longer leaves the following lines coloured as comment.
- Text fields: the text and the caret sat in the top part of a single-line field. All single-line fields now centre the line vertically at every scale. The scratchpad and the commit message box have the same padding at the top as at the sides.
- MEGA65: right after Xemu starts, the monitor port must answer the register command like Xemu; otherwise the launch fails with a clear message.
- Debugger: a Pause whose register read fails lets the program run again, so the state no longer says Running over a frozen CPU.
- Profiler: a sampling profiler that failed goes back to idle (keeping what it sampled), so Start works again. While a coverage run is under way, the Profiler tab's Stop and Reset and the heat map's Reset leave the shared profiler alone and say why.
- Snapshots of a project in a deep folder (a path over 255 bytes, common on Windows) work.
- Apply Changes that stops part way says how many writes are in, and the next Apply Changes writes the rest instead of refusing the bytes it wrote. A failed jump after Apply Changes says the changes were applied, and a running program runs on.
- A program that cannot be started no longer says "Cannot build"; Debug of a language that runs inside the emulator says to use Run.
- A Forth, Logo, COMAL or Pascal target (it writes a `.d64`) is refused as a program of a disk, tape or cartridge target, with a message, instead of failing later with a size error.
- A failed disk, tape or cartridge build keeps the last good image instead of deleting it, and packing one file (packer comparison) keeps the old output when the packer fails.
- A T64 refuses a 64 KB program at `$0000` (its end address cannot be stored), instead of losing a byte on the next rebuild.
- The C64 keyboard message says Option instead of Alt on macOS.
- The diagnostics of a language server that is restarting, failed or gone are dropped, so old underlines and Problems rows do not stay on wrong lines.
- The "directory is full" build message names the real limit of the image: 144 entries on a D64 or D71, 296 on a D81 (it said 144 for every type).
- MCP `stop` and `pause` no longer wait behind a long `wait_stop` or `run`: they run at once and end that wait early (`wait_stop` then reports `interrupted`). All other tools stay one at a time.
- Coverage report: a debug info with many large ranges is fast. LCOV `SF:` paths with a control character (a line break) are written with `?` in its place.
- The debugger no longer loses a stop or resume of VICE when a flood of checkpoint reports (a drive catching up) or a hot logpoint fills the event queue: the last state always arrives.
- A failed reattach to a restarted VICE no longer hides the end of the old connection, so the session still turns Exited when it ends. A reattach that cannot halt the new VICE marks every point not installed, and the error says the points are not set.
- Rewind snapshot folders left by a crash are swept from the temp folder at the first rewind use when older than a day; links are never followed.
- The DAP adapter no longer races on a second `initialize` with breakpoint events, and a panic in its monitor no longer kills it: the client sees the error on its console and the program ends. A closed debug session stops its event loop.
- A source line step that must set many checkpoints (a long loop, or a step interrupted by a breakpoint edit) gives each checkpoint its own time limit. If a checkpoint still fails, the step ends as a pause where the program is, instead of showing Running with a halted CPU.
- The exact write count of the heat map no longer goes down after a byte is written more than 4,294,967,295 times (about 4.7 hours of a hot loop).
- Long debugger messages and logpoint lines are cut on a character boundary and end with an ellipsis, so a non-ASCII path in a long error is not broken.
- Memory writes to the emulator (Memory panel edits, live edit of the graphics editors) are bounded while the emulator is busy: waiting writes to the same bytes are merged so the last value wins, and when 256 writes or 1 MB wait, a new edit is refused with a message that says to wait and try again.
- Debug, checkpoint and text monitor reads use less memory and time: checkpoint lists no longer allocate a large buffer each, and the stopwatch read scans each byte once.
- Local history: a damaged index no longer makes the next save delete the older versions: the index is rebuilt from the saved versions, the damaged one is kept as `index.json.bad`, and a toast says so once. A missing index with saved versions left is rebuilt the same way, without a toast. Discarding a file or aborting a merge in the Git panel no longer races with the window.
- A single Replace (Mod+Enter on one match) and Rename Symbol leave a read-only file unchanged and say so, like Replace All.
- A set of files written together now ends whole, either all old or all new: when putting one file in place fails, the files already replaced get their old text back. The TRSE project file and `trse.ini` of a TRSE build are written the same safe way.
- Portability quick fix and Fix All: a hard link keeps its other name, the file is synced, and no odd temp file is left. They refuse a file with unsaved edits in a tab, keep the old text of every rewritten file in the local history, reload clean tabs, and offer Undo in the toast.
- When a file is renamed or moved, a read-only or failing side file (`vars.toml`, game tests) is named in the status line and left alone, and the old text of each rewritten file goes to the local history.
- The label of a disabled button keeps a contrast of at least 3:1 against its fill in every theme, so a disabled Danger or Primary button can still be read.
- A failed project import removes the files and folders it made, instead of leaving a half-written project.
- Test runs no longer fill the temp folder with leftover home folders.
- `go run ./tools/release -publish-only` refuses a release folder that lacks a package, AppImages included, and names what is missing. `go run ./tools/verify` on a cross vet that skips the Gio packages for want of cgo now vets the other packages and reports how many.

## [1.5.0] - 2026-12-19

PageZero 1.5 opens the IDE to other tools and adds new ways to look at your code. It can be driven from a terminal, from other editors and from AI agents. It adds bookmarks, snippets, macros and local history to the editor, Frame X-ray, Flow and Record Animation for debugging, more packers, Spindle trackmo builds and a zero page allocator for builds, and sending programs to real hardware.

### Added

#### Editor

- A hidden `.name.pagezero-bak-*` file left by a save written in place (a file with a second hard link, or an owner PageZero cannot set) that was interrupted is named when you open the file or its folder: a toast offers Open Backup and Delete Backup (Delete asks first). Only the file's own backup name is looked for, and a folder scan reads at most 4096 entries.
- Sticky scroll and breadcrumbs: the header lines of the enclosing scopes stay pinned at the top of the editor (at most three; a click jumps to one), and a bar above the text shows the file path and the scope chain at the cursor. A click on a segment lists its neighbours. Both are on by default. See manual section 9.
- Bookmarks: Edit > Toggle Bookmark (Alt+Shift+H, Cmd+Alt+Shift+H on a Mac), Go > Next Bookmark and Previous Bookmark, and View > Panels > Bookmarks. A gutter icon and a minimap bar mark the lines, and bookmarks follow edits, renames and moves of the file and are kept per project. See manual section 9.3.
- Snippets with tab stops: your own files in PageZero's folder or in `.pagezero/snippets/` of a project, plus a few built in. They appear in the completion list and in Edit > Insert Snippet. Edit > Edit Snippets opens or makes your file, and mistakes in it show in the Problems panel. The list scrolls when it holds more entries than fit, and a line under it counts them ("1-8 of 62").
- Keyboard macros outside the Vim mode: Edit > Macros records, plays, saves and manages macros. Every play is one undo step, and a macro only runs editor steps, never a program or a script. See manual section 9.5. The macro list scrolls and counts its entries the same way.
- Local history: every save keeps the previous text of the file in PageZero's own cache folder, never in the project. File > Local History lists the versions, shows a diff and restores one as a single undoable edit. The history follows a rename or move of the file. It can be turned off or capped in Settings. Versions that are not text can be saved or restored. See manual section 9.4.
- Don't Save in the unsaved question keeps the discarded text in the local history, and the question says so only when it will be kept (history on, the file has a path, not too big or binary).
- Changes made outside the editor: on focus, a changed open file or tab (text, picture, hex, disk image) is reloaded, or with unsaved edits a toast offers `Keep mine` or `Reload`. A deleted file keeps its tab marked `(deleted)`. Save asks before it overwrites a newer file; the outside version stays in the local history. Build, Run, Save All, `:wq`, quit and tab close carry on after the answer.
- A text tab with unsaved edits whose file turns binary on disk says so. `Keep mine` still asks before a save, which offers Save As and keeps the binary bytes in the local history (marked, never shown as text). A file that another program replaces with binary content is kept there the same way. A picture tab that cannot read the changed file keeps its picture and says so.
- Every write over a file that is binary on disk (Save As, `:w! name`, `:saveas!`, Replace in Files) first keeps a binary copy in the local history. Binary copies use at most a fifth of the store, oldest first; the newest binary copy of each file stays, even over that share or over the limit, until a newer one of that file replaces it.
- `:e!` keeps the edits it discards in the local history.
- `:qa!` quits at once and keeps the dropped text of files in the local history.
- `:wq!` and `:x!` skip the read-only question like `:w!`.
- Closing a `!binary` range tab with a write that waits for an answer asks first.
- `:w` to the tab's own file through a link or another spelling of its path is a plain save, not a copy.
- File > Reload from Disk takes the file of the shown tab from disk by choice (text, hex, picture and disk image tabs). A tab with unsaved changes asks first, and discarded text goes to the local history. It is off, with the reason, for a tab with no file. See manual section 9.6.
- Reload from Disk and `:e!` say the file was reloaded from disk; a changed picture, hex or disk tab says its edits were dropped.
- Saving a file with mixed line endings says in the status that they were unified.
- A file that is not text (a zero (NUL) byte anywhere, or a UTF-16 or UTF-32 byte order mark; an empty file is text) opens read-only with a notice and an Open as hex button. Save and Save As are off with the reason, `:w name` refuses, and no save rewrites its bytes. A file that turns binary outside reloads the same way, and one that turns back to text is editable again.

#### Debugging and analysis

- Frame X-ray: Debug > Frame Capture > Frame X-ray draws one frame of an assembly program cycle by cycle (PAL or NTSC). It shows the CPU, the cycles held by bad lines and sprite DMA, raster interrupts and VIC register writes; a click on a cycle opens the source line. It is a model of the VIC-II, not VICE, and says so. See manual section 12.3.
- Raster timeline keys: Up and Down select a routine, Enter opens its source, Left and Right step the frame (the tooltips of the frame buttons name them). Enter with no row selected selects the first row. Any frame change, a new capture or Clear drops the selected row. A single click still jumps.
- Flow: View > Panels > Flow draws the call graph of an assembly program, with the interrupt vectors marked and a strip of the raster handlers of the frame. It is built in the background. See manual section 12.2.
- Inline values while debugging: at a stop, the lines near the stop show the registers and the memory they use at their end, and values that changed are coloured. On by default; Debug > Options > Inline Values at Stop turns it off.
- Memory editor: Undo and Redo (Cmd+Z or Ctrl+Z, Edit > Undo and Redo) take back and repeat the memory edits of the session, up to 64 steps of up to 4096 bytes (a larger write asks first), while the memory cursor has the keyboard. The steps go when the program runs, steps or is rewound. Undo in the I/O area says a register may not read back. The message of Undo goes after a few seconds.
- The Memory tab says it edits the CPU view: a write in a ROM area patches the ROM, and the RAM under it is not shown. A short hint fits a 600 px dock; its tooltip has the whole text.
- Debug > Record Animation records the running program for 1 to 30 seconds as an animated GIF or a PNG sequence in `build/captures/`. It shows progress and can be cancelled or ended early to keep the frames. The real rate is lower than asked and is reported. See manual section 11.2.
- 6502 scratchpad: View > Panels > Toggle Scratchpad is a bottom panel where you type 6502 instructions and run them at once on the built-in core, without VICE. Registers and memory stay between entries until Reset, and each run shows what it changed. See manual section 10.2.
- The rows of the debug dock lists (call stack, history, profile, coverage) keep a selection: a new stop clears it, and Enter scrolls a selected row that is out of view into view before it acts.

#### Tools and builds

- Zero page and memory allocator: declare variables in `vars.toml` and PageZero assigns the addresses, avoiding the cells the KERNAL and BASIC use. Include files for ACME, 64tass, KickAssembler, ca65, DASM and C are written before every build. View > Panels > Variables Map shows the zero page as a grid, and problems show in the Problems panel. See manual section 8.13.
- More packers: `pack = "tscrunch"` and `pack = "dali"` make self-extracting programs next to exomizer. TSCrunch, dali and ZX0 are listed in the Tools window. See manual section 8.5.
- Build > Compare Packers builds the target once, packs it with every installed packer and lists size and unpack time; one click uses the best one for the target.
- IRQ loaders and trackmo builds: a disk target with `loader = "spindle"` and `parts = [...]` builds a multi-part disk with Spindle, which you install in the Tools window. The New Project dialog has a Trackmo template. See manual section 8.14.
- Run and Debug start a C64 machine code `.prg` that has no BASIC SYS line (for example at `$c000`, like the help examples) by typing SYS at its load address. The status says where it started. A load under ROM, I/O or the system area is refused at once with the reason, and a load not seen in 10 s keeps the Debug session. The wait ends at once if the emulator exits.
- Game routines: Help > Game Routines is a library of ten ready routines (joystick, mouse, keyboard, sprites and collisions, raster IRQ, scroll, HUD text, random numbers, BCD score), each with a help page and a unit test. Insert one at the cursor or add it to the project in the dialect of the target. See manual section 7.8c.

#### Hardware

- Build > Real Hardware sends the program to a TeensyROM, copies it to an SD card folder (Kung Fu Flash, SD2IEC, Pi1541) or writes the `.d64` to a real 1541 with OpenCBM tools. Disabled commands say why, and a cancelled disk write warns that the disk may be half written. Kung Fu Flash's USB transfer is not supported. See manual section 17.1.
- Settings > Real hardware has rows for the Ultimate: address, password (kept in the system keychain, or in the settings file after you agree where there is none; Clear asks first and removes it; the consent says plain text), timeout and Test Ultimate connection. Editing `settings.toml` by hand is only a fallback now. See manual section 17.

#### Other editors and AI agents

- `pagezero build`, `pagezero test` and `pagezero run` work without a window, for Makefiles, scripts and local CI. Problems print as `file:line:col: severity: message`, or as JSON with `-json`. Exit codes are 0 ok, 1 failed, 2 usage error. They follow the language of the app: `[ui] language` in the settings, else the system language. See manual section 3.4.
- `pagezero -h` prints the help, with the commands, on the standard output. A word that looks like a misspelt command (`pagezero bild`) and is no file or folder prints `"bild" is not a command. Did you mean "build"? Opening it as a file.` and still opens the window. See manual section 3.4.
- `pagezero mcp` is a server for AI agents that can read and write project files, build, run the 6502 tests, look up memory documentation and run the program in VICE under the debugger. The folder must be trusted. See manual section 3.5.
- `pagezero lsp` serves assembly and BASIC to VS Code, Neovim, Zed, Helix and other editors: hover, go to definition, references, rename, completion and live diagnostics. See manual section 3.6.
- `pagezero dap` lets those editors debug a project in VICE with breakpoints, stepping, call stack, registers and memory. See manual section 3.7.

#### Other

- The Effects editor has undo and redo (Cmd/Ctrl+Z, Cmd/Ctrl+Shift+Z). `N`, `D`, `X`, a changed value, a rename and a click are each one step; 200 steps are kept. Edit > Undo and Redo apply while it has the keyboard. See manual section 15.8.
- New Tile/Map Project has presets 4x2 and 2x4; the buttons wrap onto a second row in a narrow window.
- Graphics editors, keyboard drawing: the canvas has a pixel cursor (arrows, Shift+arrows by a cell or 8 characters, Home, End, PageUp, PageDown). Space draws with the tool (a second Space on the same colour clears it); held while moving, it draws a line as one undo step. Delete clears a pixel. Escape ends a stroke (mouse or Space): a shape is dropped, a pencil stroke is kept. See manual 14.7.
- Graphics editors, Tab ring: Tab moves between groups of controls (top bar, tools, colours, swatches, options, a stepper) and the arrows move inside a group, which remembers its place. Enter or Space presses a control; the arrows change a stepper. Tab on the last group leaves the editor. The ring keeps its control when the list changes.
- Graphics palette commands: Graphics: Shift Left, Right, Up and Down, Next and Previous Colour, and Toggle Multicolour (a character set, or the shown sprite between hires and multicolour).
- Tile/map projects: the map is a stop of the Tab ring and has a cursor. Arrows move it, Shift+arrows a screen, Home and End go to the first and last cell. Space places with the map tool (hold it and move to paint a stroke, one undo step), Delete clears the cell or the selection, `[` `]` pick the tile, `,` `.` the character, Escape ends a stroke. The status bar shows the cell.
- The Import Picture page can be used from the keyboard: Tab moves between the rows of choices (a handful of presses) and the arrows inside a row. Enter applies the import, or presses the button that has the ring; Escape closes the page. In the picture list, Down in the path field moves to the list, the arrows choose and Enter opens.
- Sprite multiplexer panel: the placement list and the raster graph are stops of the Tab ring. Up, Down, Home and End choose a placement (Enter selects its line), Left, Right, Home and End choose a raster line, and the views scroll to the choice.
- Tile/map projects: the steppers share groups with their buttons (character, tile, map size, zoom, tile fields). Up and Down move between controls, Left and Right change a stepper. Leaving the editor takes 16 Tab presses at most. Their tooltips name the keys.
- Git panel: the message box and the Amend toggle are stops of the Tab ring (list, message box, Amend; Shift+Tab goes back). Escape in the box returns to the list and keeps the text; Space or Enter toggles Amend. On the other tabs Tab and Shift+Tab leave the list for the editor (History walks its files first).
- Git panel: a stash shows its patch, untracked files included, and a tag shows the tagged commit, on double click or Enter.
- Git panel: Apply and Pop of a stash read the status again and ask first on a changed tree, and the question says when the stash holds untracked files. A stash with more untracked files than can be checked (5000 names, or a 256 KB read) asks first too, with Cancel as the default.
- Git panel: Apply and Pop of a stash start nothing when an untracked file of the stash exists in the tree already, or a file stands where the stash needs a folder, and name the files. A refusal by git names the files in the way and the next step, and says the tracked part may be applied already.
- Git panel: Discard keeps a copy of the file in the local history also when it is binary (a sprite file, a disk image), also for an untracked file that is deleted. The question says when the file is over 2 MB and no copy can be kept.
- Git panel: Abort of a merge, rebase, cherry-pick or revert keeps a local history copy of the first 500 files that differ from HEAD (binary files too), unless the history is off or the file is over 2 MB; the question says so, says how many files it resets and, for a rebase, how many commits already replayed it drops (their conflict resolutions stay only in the reflog).
- `Toggle Amend Last Commit` is a command (Git menu, palette).
- The command palette finds commands by keywords ("quit" and "preferences" find Exit and Settings; `d64` finds New Disk Image and Write Disk to 1541; `crt` finds Build and Run on Ultimate and Send to TeensyROM), in English too when the interface is Polish. A keyword hit ranks below a title hit, and a loose match never beats a much better greyed one.
- A palette query that names a menu (`git`, `file`, `edit`; Polish `plik`), or its first three or more letters, lists the commands of that menu right after the titles that start with it. A whole word of a File or Edit command ranks right behind the first title start, so `rec` finds Open Recent and `next` finds Find Next in the first rows.
- Palette ranking: `run` and `debug` list Build and Run and Start Debugging first, `search` and `szukaj` find the Find commands, a title start never ranks below a row that does not start with it, a query under three letters lifts no File or Edit word (Polish `w` lists Wytnij first), and the Polish title ranks above its English one.
- Tile/map projects: the bars above the map scroll in a low window, so the map keeps its height.
- Problems panel: a right click opens Go to, Quick Fix (when there is one), Copy Message and Copy All; Ctrl+C or Cmd+C copies the selected message.
- Visual Git diff of graphics and music files: a sprite, charset, bitmap, CharPad or Petmate file shows old, new and a marked Changes picture side by side, and a `.sid` file shows its header fields. When a file cannot be shown this way, the text diff opens with the reason. See manual section 9.1.

### Changed

- The Git commands `Continue Merge or Rebase` and `Abort Merge or Rebase` are now `Continue Git Operation` and `Abort Git Operation`, as they also act on a cherry-pick and a revert. The palette finds them by merge, rebase, cherry-pick, revert, abort and continue.
- Settings never wait for the disk: the Settings dialog, the menus and the machine selector keep their values in memory and write `settings.toml` in the background. A failed write is undone and shown in the status line, closing the window waits briefly for a write still in progress, and on Windows a file held open by another program is retried.
- The English UI, manual and tutorials say "cursor" instead of "caret". Command ids and key settings are unchanged.
- Renaming or moving a file or folder in the explorer updates the paths in `pagezero.toml`, `vars.toml` and the game tests, as well as bookmarks, breakpoints, local history and the debug information. A file that could not be updated is named in the status line with what to do (save or close its tab, fix a path by hand, rename `vars.toml` or `tests/` back). See manual section 9.
- A click on a row selects it and a double click or Enter acts, as in other lists: Problems (a click opened the file in 1.4), References, the Rewind tab (a click restored in 1.4) and the debug dock lists (call stack, history, profile, coverage). The explorer, Find in Files and the code maps of the debug dock (Variables, Raster timeline, Disassembly, Memory) keep single click.
- Git panel rows act on double click as Enter does (open the diff, switch to the branch, show the commit). A double click on a group header does nothing.
- Enter or a double click on a Submodules row asks before it updates the submodules (updated at once in 1.4; it may clone over the network). The question names how many, warns that git refuses a dirty submodule and that local commits on a detached HEAD stay only in its reflog, and the default is Cancel.
- Memory editor: a write while Rewind stands at an older point asks first ("This write discards the N later Rewind points", Cancel is the default); at the newest point it does not ask.
- The window has a minimum size of 640x480 dp, and every dialog, question and popup fits inside it in English and Polish, with or without a toast. Larger windows are unchanged.

### Fixed

- Git panel, History: a commit line cut with an ellipsis in a narrow window shows the whole line in a tooltip and for a screen reader.
- The bar that says VICE was not found wraps its text to more lines (and grows) in a narrow window instead of cutting it.
- A file with a very long name (over about 200 bytes) can be saved: the temporary and backup names use a shortened name, so they stay within the 255 bytes a file system allows. A name that is still refused says that the file name is too long, not that the folder is the problem.
- Two quick writes in the Memory editor reach the machine in the order made. In 1.4 they could land reversed and leave the older value in the machine.
- Tools box: Shift+Tab or Tab onto "Use this path" scrolls it into view, so the focused button is never clipped.
- Dialogs of 1.4 stay inside a low window: the calculator buttons wrap, the disk record editor shortens its hex dump (the field holds every byte) and leaves room for toasts, the command palette shows fewer rows, and the Tools and Settings windows shrink (the Tools log, then the list, then the body scrolls) with their buttons in the box.
- A file closed after the Vim mode was on is freed at once. Before, its text and undo history could stay in memory until a later frame (the input router kept the closed editor in arrays it reuses).
- Picture editors (charset, sprites, bitmap, tile map and the rest): Save, Undo and then a new edit now leaves the tab marked as changed, so closing, Save All and Build no longer skip it.
- Edit > Undo and Redo follow the shown tab and the keyboard: off for a text tab with nothing to undo, on in hex, picture and disk tabs that can undo; the code editor undoes the code when another tab is shown or a hex or disk tab has the keyboard.
- The find bar (replace field, filter, Replace in Files) is reachable by Tab.
- Build and Run save every changed tab that has a file, including pictures, hex, disk images and sound effects. A failed save stops the build and says why.
- File > Save As works in picture, hex and disk image tabs; the tab follows the new file. For a picture that is part of code it is disabled with the reason.
- Saving through a symbolic link writes the linked file and keeps the link, in text, picture, hex, disk image, binary, SFX and routine saves. A link that leaves the project asks first (text, picture, hex and disk image tabs) or is refused (binary, SFX and routine exports).
- Saving a file that has a second hard link, or an owner PageZero cannot set on a new file, writes the file in place (the old text is kept until the write succeeds), so the other names show the new text and the owner stays. Extended attributes stay only in this case.
- A read-only file asks once before it is written, in every save path; `:w!` saves it without asking.
- Save All, Build, Run, Apply and `:wqall` ask the same questions as Save; several at once make one question.
- Quit, close project, switch project and Close All ask about unsaved sound effects and hex or binary tab edits, not only documents; `Save all` in that question saves them too.
- File > Save All, and `Save all` in the quit question, ask Save As for each new Untitled tab in turn. Cancel stops. A question stops the flow it belongs to and the answer carries it on; the status line lists only what was saved, a new tab under the name you gave it.
- Closing a new Untitled tab with Save, or `:wq` on it, asks for a name and then closes the tab; Cancel keeps it.
- The unsaved question tells same-named files apart (`main.asm (src)`, `main.asm (lib)`).
- Save all at quit with a failing Effects save says why in the status line and a toast, and the quit stops.
- The Effects tab never replaces a `music/effects.sfx` it could not read without asking (Save, Save All, Build, quit); the old file goes to the local history. Its save asks about a read-only file and a file changed outside as other saves do, and keeps the file's own line ending.
- A picture edited in a `!binary` range asks once before it writes a read-only file and keeps a copy of the file in the local history before the first write, also a file with a zero byte (marked binary).
- A hex or picture file opened through a link or another spelling of its path opens in the tab that already shows it.
- A program with no start address gives one Problems entry at its first instruction, an error always in the language of the interface (with or without the editor having looked at the file), where the built-in assembler gave one error per line and "Symbol not defined" for labels that were defined.
- For a program with no start address the machine code assistant offers the quick fix "Add `*= $c000` at the top".
- A `[debug] drive_code` list with too many files shows its own message instead of an English fallback.
- A breakpoint whose condition, hit count or log message was refused stays unverified with the reason, and a corrected setting is accepted in the same session.
- Ultimate errors say in plain words what is wrong and what to do (refused, unknown host, not a local address, bad port, status code).
- Run time errors are reported on every run when Run reuses the open emulator (the default). Before, the second and later runs of a BASIC or machine code program showed none, because the watch of the previous run kept taking VICE's stop events. A watch that cannot let go starts a fresh emulator.
- After a machine code run that hit a run time error (a JAM, a stack overflow and the like), Run starts a fresh emulator instead of reusing the broken one, whose program could otherwise trip the next run's checks before it starts.
- Restart Program saves the open files first, like Run and Apply Changes, so an unsaved edit is built.
- A slow Stop no longer replaces the status of a run started right after it with Stopped.
- MEGA65 (xemu) and Commander X16 emulators no longer outlive a failed session: Stop ends the whole process group.
- After a question closes, the keyboard returns to the field that had it.
- Popup menus (quick fix, context menus), the menu bar and the notification stack give the keyboard back to the panel, list or editor that had it.
- Quick Fix (Ctrl+. or Cmd+.) with the keyboard in the Problems panel offers the fixes of the selected row, not of the cursor line.
- Coloured text on a selected row or cell (Problems severity, git status letters, menu shortcuts, dock rows, the disassembly PC row, explorer, Find in Files, palette, disk and example lists, 6502 Preview, Settings, Memory editor, Extra tools, SID list, piano keys) had less than AA contrast in some themes; it now keeps it in all themes.
- Toasts no longer cover the buttons of a tool dialog or the Tools window: at a small window height a toast with an action, a warning or an error shrinks to one line below the dialog and Focus Notifications reaches its action, a hint toast waits until the dialog closes, and toasts are drawn above an open dialog and wrap in full. The Table dialog keeps its preview.
- The PETSCII and screen code columns of the Memory editor draw each glyph in its own cell, so clicks and the cursor hit the glyph at every scale, and no longer end in an ellipsis next to the cursor cell.
- The question of Abort names the operation (merge, rebase, cherry-pick or revert) in the interface language.
- The HVSC list of the SID panel selects the row you click (it played the old selection), a double click or Enter plays.
- A long note of the Git panel (a stash that clashes with many files) wraps instead of ending in an ellipsis, lists fewer and shorter file names and keeps its next step visible even at 600 px.
- A question taller than the window scrolls inside a box that stays in the window (wheel, PageUp, PageDown, and Up and Down when there are no choice rows); a line says when more text is below.
- A stash Apply or Pop that merges with conflicts says it was applied with conflicts, names the files and says to resolve them in the Conflicts group (the stash is kept), instead of "Git refused ... move or delete".
- A key with the Super modifier shows as `Win+` on Windows and `Super+` on Linux (was `Meta+`).
- Settings: Space typed in the search box no longer flips the selected setting; while a search is typed, Space is text only.
- Labels that are too long for their column wrap onto more lines instead of ending with an ellipsis, in English and Polish: Settings rows and the tool dialogs (Gradient colours, Multiplexer new file).
- Tab and Shift+Tab reach every button in dialogs: New Project (Create, Cancel), Routines, the REL form, the tool dialogs, the Encyclopedia step buttons, and Examples, Tools and Emulators, where Enter or Space presses the button. Enter in Examples opens the example as a project.
- Screen readers see the window as one app again and get the size of each text line.
- Messages use real plurals instead of "(s)": "Replaced 1 match", "Replaced 3 matches in 2 files", rename and import warnings, and the README of an imported program. Polish uses the right forms (1 trafienie, 2 trafienia, 5 trafień).
- In Polish an editor tab is always "zakładka".
- Every greyed command now says why.
- Polish commands no longer share a title.
- The info columns (address, cycles, bytes) are no longer drawn over the line numbers in a narrow window.
- Tooltips wrap inside the window, and Examples and the editors fit a window 600 px wide.
- A message about a missing tool or setting offers Open Settings or Open Tools, and a second dialog can no longer open on top of one that is showing.
- The command palette scrolls when it holds more entries than fit, and a line under it counts the entries ("1-8 of 62").
- The command palette ranks a whole word or a word start (`vic`, `ram`, `rom`) above letters taken from several words, and lists nothing for letters scattered inside words (`lsp`, Polish `dap`). A letters-only query still finds a command by the first letters of its words. In Polish, English words match only at a word start ("build" lists Zbuduj first).
- A palette command whose title is, or starts with, what you typed ranks first (`build`, `stop`, `rebuild`; Polish `zbuduj`).
- The command palette ignores Polish diacritics ("przelacz" finds "przełącz").
- The Git panel fits a narrow window: the tabs, the header operations and the buttons wrap, and the branch line has a tooltip.
- The question box wraps its choices, so the Polish "30 sek." button is no longer cut off.
- The Tools window wraps the "where to get it" text.
- A dialog never starts on a destructive button.
- A panel that has no room says `Not enough room for X: make the window taller or close another panel.`
- Buttons that act on a selected item are off when a list is empty.
- An Encyclopedia search with no result clears the entry.
- The examples of the opcode and directive pages of the help (F1, Insert example) start with a start address line in the syntax of the assembler, so an example builds in an empty file.
- Insert example leaves the start address line out when the file has one above the cursor, says so, and scrolls to the example.
- The Insert example and Encyclopedia buttons of the help are reached with Tab and pressed with Enter or Space.
- The INC help example shows its counter in the border colour, and its text says what a run leaves (`lo` is 1, the border white).
- Manual: the contents lists every section and subsection, and the debugger subsections are numbered 11.1 to 11.3.
- Replace in Files and Rename Symbol on files that are not open now write like Save: a file with another hard link stays linked (both names show the new text), the owner is kept, a symlink is followed and kept, and long file names work. A leftover from a crash is a `.name.pagezero-*` temp file, as with Save.
- The hidden `.name.pagezero-*` temp and backup files that a crashed save can leave are skipped by Find and Replace in Files, the explorer, Quick Open, the symbol index and the MCP file list, so Replace no longer rewrites a backup. New projects ignore them in `.gitignore` (`.*.pagezero-*`; the manual says how to add it to an old project).
- Replace in Files leaves read-only files alone and counts them in the "left alone" toast; before it overwrote them.
- The binary range editor, edits of `pagezero.toml` made by dialogs (music, drive code), the path rename after a file move, and the MCP `write_file` tool now write like Save: a hard link stays linked, a symlink is kept, the owner is kept and the file is flushed before it is renamed. In 1.4 they replaced a link by a file and broke hard links.
- Tile and map set exports write every file to a temporary name first, so a failure while writing leaves the old set whole (a rename that fails at the very end can still leave a mix of old and new files). `macros.toml.bak` is also written atomically.
- The completion list in a low editor pane (for example with a bottom panel open) shows only as many rows as fit on the larger side of the cursor line, so no row is cut off. The selection stays in the rows you see, and Enter never takes an item you cannot see.
- The completion list closes when scrolling takes the cursor out of view, so it no longer takes keys you cannot see. Its rows can be clicked to insert, and the mouse wheel over the list scrolls the list, not the text.
- The hover help box fits the editor pane: it opens on the side with more room, shows fewer rows when it must, and scrolls by wheel when it is longer than the pane.
- Frame X-ray no longer restarts its first run on every frame while it is still running, and a project switch clears the old frame.
- A text question (rename, go to address) keeps room for its field when the question text is long: the text wraps above the field.

## [1.4.0] - 2026-12-15

PageZero 1.4.0 is a polish and usability release. It adds Rename Symbol for assembly, C and BASIC variables, a command palette with prefixes, a References panel, Replace in Files with undo, and a split Git History view. Debugging gets editable memory, a dock splitter, a Debug to Here command, Frame Capture and a Restart that rebuilds first. The start screen, New Project, Settings, the Tools window and the Explorer (drag and drop, in-place names, Undo Delete) are reworked, and Ctrl+Tab shows a list of recent tabs. Keys that Linux and macOS window managers take have new defaults, many texts are translated or reworded in English and Polish, and the audit rounds fixed a long list of smaller problems. The Windows Recycle Bin undo (including `subst` drives), the volume trash on a second drive (macOS and Linux), the Linux Ctrl+Alt keys and the Ctrl+Tab switcher on Windows and Linux were not tried on real systems.

### Added

- Explorer delete of a multi-selection: one question for all items ("Delete N items"), one grouped Undo, and a question every time for two or more items. A partial or total failure shows its own toast. The disk tab menus say "Delete N items" too.
- Files on another drive go to that volume's own trash (`.Trashes/<uid>` on macOS, `.Trash-<uid>` on Linux), so Undo Delete works there; folders that are symlinks or not owned by you are refused.
- Undo Delete reopens picture, disk and hex tabs, not only text tabs.
- The Encyclopedia list scrolls with the wheel and has a scroll bar.
- A narrow explorer: the explorer collapses when the window is under 720 dp wide, so the editor keeps room.
- Disabled dock buttons (Coverage, VIC lines, Timeline, Profiler) give a reason in the tooltip, to screen readers and in the status line.
- Git Fetch and Pull have global keys: Alt+Shift+, and Alt+Shift+; (Cmd+Alt+, and Cmd+Alt+; on a Mac), in both presets.
- Edit > Undo Delete brings back the last of the ten most recent deletes to the trash (its title names the item), so a second delete no longer loses the first Undo. The disk tab shows a line with its keys under the header.
- Rename Symbol works on BASIC variables (BASIC V2, Simons' BASIC, TSB, BASIC 3.5 and 7.0, Commander X16 BASIC and MEGA65 BASIC 65): variables are told apart the way the ROM does (first two letters, type suffix, array or not), keywords inside unspaced text are respected, and all BASIC files of the project change in one undo step. New names that hold a keyword or collide with another variable are refused with a reason; spellings that share an identity (`SC` and `SCARE`) change together after a confirmation. On the X16 and in BASIC 65 `$FF` and `%1010` are numbers, not variables, and names next to `&` or `@` are never changed; BASIC 65 refuses when two names agree on their first two letters but differ after them, because it is not certain whether the ROM tells them apart.
- Ctrl+Tab shows a small list of the recent tabs while Ctrl is held; the walk goes on however slowly you press Tab, letting go of Ctrl keeps the tab, Enter keeps it too and Escape goes back to where you started.
- Next Tab and Previous Tab (Ctrl+PageDown and Ctrl+PageUp; Cmd+Alt+] and Cmd+Alt+[ on a Mac) step through the tabs in strip order; Ctrl+Tab still walks by recent use.
- Fold All Comments has a key: Ctrl+K then Ctrl+8 (Cmd+K then Cmd+8 on a Mac) in both presets, shown in the View menu.
- Problems panel: a "Tests only" toggle lists only the 6502 and game test results.
- Keys: Sound toggle (Alt+Shift+E, Cmd+Alt+Shift+M), and Pause and Step Frame in the JetBrains preset on Windows and Linux (Alt+Shift+D, Alt+Shift+L). Record Game Test is Cmd+Alt+Shift+C on a Mac (Cmd+Alt+W is the system's Close All).
- Heat map, Changes layer: follows the live preview setting like Watch (no RAM reads while running when it is off), with the same hint and button.
- Keys: Toggle Debug Dock (Alt+Shift+J), Run on Ultimate, Record Game Test, Live Preview, Run to Raster; Cmd+Alt+Shift keys for Toggle Breakpoint and Run to Cursor on a Mac.
- The registers column collapses per panel.
- Build menu: one Machine row (the machine command is its first row).
- The Encyclopedia window and the entry it shows are kept in the session: it opens again on the same entry at the next start.
- View > Editor > Fold All Comments folds every run of two or more comment lines (`;` or `//`). A collapsed fold shows how many lines it hides (`… 12`).
- Ctrl+Tab switches to the previously shown tab; quick presses walk further back through the recent tabs and Ctrl+Shift+Tab walks forward. The commands are now "Next Recent Tab" and "Previous Recent Tab".
- Mac keys without Fn: Pause (Cmd+Alt+Shift+P), Apply Changes (Cmd+Alt+Shift+A), Save and Restore Snapshot (Cmd+Alt+Shift+S, Cmd+Alt+Shift+L), Step Frame (Cmd+Alt+Shift+G). Restart Program has keys: Cmd+Alt+Shift+. on a Mac, Ctrl+Shift+F5 (VS Code keymap) or Ctrl+F5 (JetBrains) elsewhere.
- Default keys for Next and Previous Merge Conflict (Alt+Shift+8 and 7), Next and Previous Reference (Alt+Shift+0 and 9) and the new `Build > Machine and Target Menu` command (Alt+Shift+6), all with Cmd+Alt on a Mac and free in both presets.
- `Export Text Screen as Assembly` has a toast action that inserts the include line of the project's assembler dialect.
- FLI editor: Preview (frame buttons) and Show (editor view, bug columns) are framed groups with headings; a button that is on is filled.
- The Git Merge and Rebase banner also shows when the header says the branch is both ahead and behind, not only after a refused pull.
- Open Folder is Alt+Shift+O (Cmd+Shift+Alt+D on a Mac) in both keymaps: Ctrl+Shift+O is Go to Symbol in File in VS Code, and Cmd+Alt+W is AppKit's Close All. Settings has Ctrl+, (Cmd+, on a Mac) in both keymaps.
- Settings dialog: a scroll bar shows when rows overflow; Tab and Shift+Tab move through the rows and reach Close.
- New Project starts on the assembly demo (marked recommended); the tutorial list shows "Start here" and a time for each tutorial.
- Typing on the start screen shows a hint.
- Go to File: Mod+Enter opens the file to the side. Explorer Delete offers "Move to Trash, Don't Ask Again". The View menu groups panels, split and editor toggles in submenus.
- Default keys for Undo Last Step (Alt+Shift+F11, Cmd+Alt+Shift+U) and Debug to Cursor (Ctrl+Shift+F9, Cmd+Alt+T), free in both keymap presets.
- Breakpoint condition and log message errors from the checkers are shown in the UI's language for the common forms (wrong character, unbalanced parentheses, unknown field and so on).
- Debugging C: while the program is stopped, the pointer on a local variable or parameter in the source shows its place and value, where the debug information says where it is at this stop (nothing otherwise).
- Debug dock: keys for the five groups (Alt+Shift+1 to 5, Cmd+Alt+1 to 5 on a Mac) and an `All variables` panel that lists Locals, Variables and Watch in one list.
- Game tests: while a test is recorded the toolbar shows `Stop Recording` and `Add assertion` buttons.
- 6502 tests: a run triangle in the gutter of every `@test` line runs that one test; the icon turns green after a pass and red after a failure.
- Git History: the diff column scrolls sideways (Shift with the wheel).
- Sprite multiplexer template: the X high bit per sprite (`spr_xh` to `$D010`) and raster lines of 256 or more are handled.
- Music: `Locate tracker...` (on the Music panel song line and on the "not set up" message) picks the tracker program, saves it and starts the tracker; the panel shows it only while no program is set.
- Merge conflicts in the editor: chips `Accept Current`, `Accept Incoming` and `Accept Both` on the `<<<<<<<` line of each conflict block, next and previous conflict commands, accept commands for the block at the caret, and a conflict count in the status bar.
- Examples window: the filter drop-down keys are Ctrl+M, Ctrl+L and Ctrl+T on a Mac (Option with a letter typed a character there); Alt on other systems.
- Theme preview: in `View > Appearance` the highlighted theme row shows the theme live; closing the menu or leaving the rows restores the chosen one.
- Folding in assembly files by structure: a global label folds its whole routine up to the next global label (local labels stay inside), besides the existing `.proc`, `.scope`, `.block`, macro, `!zone` and brace blocks.
- Explorer: drag files and folders onto a folder to move them (inside the project only, never over an existing name), with `Move back` in the toast.
- The help panel (F1) remembers in the session whether it was open. On a Mac Cmd+/ is Help on the Word at the Caret, so no Fn is needed.
- `Go > Next Reference` and `Previous Reference` step through the uses of the References panel from the editor (no key: F4 belongs to the graphics editors; they are in the menu and the palette).
- Rename Symbol renames local labels (`.x`, `@x`, `_x`) within their routine and labels inside `.proc`, `.scope`, `.block`, macros and braces within that block. Rewritten closed files are put back by the same one-step undo as Replace in Files. On a Mac Rename Symbol is Cmd+Alt+R (Cmd+Alt+V in the JetBrains keymap), no Fn needed.
- Replace in Files: `Replace` and `Skip` buttons on the selected match of the results list (`Mod+Enter` replaces it), `Replace file` on a file row, and an undo for the files rewritten on disk: `Undo` in the toast and the bar, and the command `Undo Last Replace or Rename in Files`. The same step puts back the open buffers.
- Creating a REL file is one form (name, record length, records) instead of three prompts in a row; mistakes show in the form and the record editor opens on the new file.
- Git panel, History tab: a split view with the commits, the files of the selected commit and the diff of the selected file (coloured, scrolled with the wheel), `Open file diff` and `O` for a tab.
- Disk build targets: the Raster IRQ template has a `disk` target; a disk tab of an image that a build target writes says `Built by target` and warns that edits are replaced; the explorer menu has `Add to build target` for a file of the project (a minimal edit of `pagezero.toml`).
- SID panel: a mini player (play or pause, stop, song, time) in the header of every tab.
- `Capture frame` (button on the Raster timeline and VIC lines tabs, `Debug > Frame Capture`, palette) records the raster timeline and the VIC-II register writes of a frame in one go; both views stay. The status bar says the capture is under way.
- Heat map: a segmented control picks the layer, the explanation moved behind a `Help` button, and the tab has no registers column any more.
- Drive code without editing `pagezero.toml`: `Mark File as Drive Code (1541)` in the file tab's menu and in `Debug > Drive 8 (1541)`, with `Switch Debug Target` beside it.
- A BASIC debug session opens on the Variables panel and hides the registers column until the strip brings it back.
- Explorer: header icon buttons (New File, New Folder, Collapse All, Refresh) with tooltips, names typed in place in the tree (Enter, Esc), and Duplicate in the context menu.
- Find References opens a References panel under the editor, grouped by file, instead of a pick list: a click or Enter jumps to a use and the list stays.
- The F1 help panel follows the caret while it is open, and F1 toggles it.
- The Encyclopedia is a panel under the editor instead of a modal window: the editor stays usable, Insert keeps the panel open, and the last entry is kept.
- The Settings dialog groups its rows into Appearance, Editor, Emulator, Debugger and More, with titles the selection skips. New rows: Vim mode, inlay hints, minimap, address and cycles in the gutter, Git markers, pixel font, PETSCII glyphs, automatic BASIC line numbers, VICE sound, reuse of the running VICE, remember the VICE window and VICE asks before it quits, and Settings file, which opens `settings.toml` in the editor. The dialog fits a 640 px window and scrolls with the wheel and the keys.
- The Tools window has a filter box, a "Required by this project" group at the top (what the targets of the open project need), and a path box next to Locate: a typed path is checked (it must exist and be an executable, jar, file or folder as the tool needs) before it is saved.
- A build or run that failed for want of any tool (assembler, compiler, Java, exomizer, an image, not only VICE) starts again once the tool is installed or located. The VICE bar's button reads `Install VICE` and starts the Homebrew or winget install (after the confirmation) when the package manager is there.
- Memory tab: an address field in the header (type, Enter; takes $hex, decimal and labels) replaces the address prompt, and Page Up, Page Down, Home and End move the view (or the editing cursor).
- Debug > Options: Live Preview of Memory and Screen and Apply Changes on Save are commands now (palette too), and an Auto-apply chip in the status bar shows when saving applies changes to the running program.
- Undo Last Step goes back to the stop before the current one, however far the last step went. Without rewind the toolbar keeps a greyed Step Back whose tooltip explains why and how to turn rewind on.
- Saving a snapshot asks for a name in a field that is filled in ("Snapshot 3 - main.asm:42"). The Snapshots list ends long names and notes in an ellipsis and shows the whole text in a tooltip.
- FLI/NUFLI: F8 / Shift+F8 and Next conflict / Previous conflict buttons jump through the cells a conversion could not keep; long panel texts wrap instead of being cut at the right edge.
- Sprite Pointers is a tool dialog with fields (address, output form, screen, first sprite, name, syntax) and Insert / Copy at the caret of the code file; new Sprite Animation Table (frames, delays, loop) and Sprite Multiplexer Skeleton (a documented template, inserted or written to a new file).
- SID keyboard: Rec and To SFX make an effect of the sound and the recorded notes in the project's effects file.
- Text to PETSCII starts with the selected text and picks the character set from its case.
- Open .prg as Project asks for the assembler, the machine and the VICE trace in one dialog (it remembers the last choices) instead of three questions.
- File > Import groups the project package, C64 Studio / CBM prg Studio and Open .prg as Project. The C64 Studio import suggests a folder next to the original and ends with a notice whose Open report button shows IMPORT.md.
- The Examples window filters are drop-downs (Alt+M, Alt+L, Alt+T), the filters and the selected example are remembered, and a line says that Run uses a temporary copy.
- In a window narrower than 600 px the explorer collapses by itself; the More button of the menu bar is now a visible chip.
- Breakpoints from the gutter: the context menu has Ignore Count... and Log Message... next to Edit Condition...; the condition prompt shows its syntax with an example and the condition (and a log message) is checked before it is set. A logpoint has its own gutter mark, a triangle.
- Debug to Here (editor and gutter menu, and the palette as Debug to Cursor) starts a debug session that stops at that line, from a cold start; the one-shot breakpoint is removed when it is hit.
- Memory tab: right-click on a byte for Add to Watch and Break When Changed. The Watch tab now follows a running program (5 reads a second, or the live preview rate); nothing is read when it is not shown, or without a session.
- Import Picture remembers its choices for the session. `Apply` of a new sprite or bitmap opens the Save strip with `assets/<picture>.spd`, `.koa` or `.art`, and the toast after the save offers `Insert !binary at caret`. New targets `Sprite sheet` and `Sprite sheet MC` cut a picture into 24x21 cells (with offset and gap) and make a set of sprites. A saved bitmap offers `Show in VICE`: import, save and look in six steps instead of nine.
- A text screen (PETSCII) can be exported as an assembly include: `Tools > Export Text Screen as Assembly Include` and the palette write the mode and colours as constants and the screen codes and colour RAM as rows of bytes under labels, in the dialect of the project's assembler.
- The messages of the music trackers, their exporters and the packers name the `[trackers.<id>]` or `[packers.<id>]` section of the Settings file (settings.toml) instead of "the settings".
- New Project: Tab moves the keyboard to the RAM expansion drop-down and to Browse... instead of opening the folder chooser, the expansion is a drop-down, the whole path of the new folder is shown, and templates that need no other program carry a "built-in" badge.
- The tab menu has Close to the Right, Close Saved, Copy Path and Reveal in File Manager.
- Greyed commands in the palette give their own reason ("no folder open", "nothing unsaved", "only one editor group"...) and sit below the commands that can run; a click on a greyed menu item puts the reason in the status line. A prefix character at the start of a file name (`$boot.asm`) no longer hijacks the palette when its mode finds nothing.
- The start screen has an Open File button, and its buttons show the keys of their commands.
- File > Open Recent... (and "Open Recent" in the palette) lists the recent folders and files in the palette box. Opening a folder whose project needs trust (KickAssembler, TRSE, C, Prog8) asks "Trust this folder?" in a toast.
- Hint toasts have a button for their step (New Project, Build, Run, Start Debugging, Show Problems), and Help > Next Step shows the next step with its button at any time.
- The first time the Vim mode is turned on, a notice says which IDE keys moved and offers "Show shortcuts".
- The find options `Aa`, `W`, `.*` and Keep case are remembered in `session.json`, with a history of the last 20 search texts: Up and Down in the find field walk through it.
- Settings has a "Wrap long lines" row (plain text and Markdown only, every file, no file) that writes `[editor] word_wrap`.
- The status bar shows "N carets" when the editor has several; a click on it goes back to a single caret.
- Close Editor Group has a key: Alt+Shift+X (Cmd+Alt+X on a Mac) in both keymap presets.
- Debug toolbar has a Build button. PageZero comes to the front when the program stops at a breakpoint, a watchpoint or an error (`[debug] raise_on_stop`, on by default, a row in Settings; best effort, nothing happens where the window system refuses). The Profiler tab has one `Profile` toggle and the menu item reads "Start Profiler (Resets the Counts)"; the Coverage tab has one `Record` toggle. A failed build opens the Problems panel and the next clean build closes it again if it was opened that way. The memory editor leaves edit mode when it loses focus. Hovering an address in drive code with the Computer as the target says so instead of showing computer memory. Break When Changed while the program runs says that the program goes on. Toasts stay above the debug dock.
- Graphics and tools, wave 5: `Charset project` is now `Charset with colours`; `Tools > Charset $D018 Value...` works out the `$D018` value for a charset and screen address; a file answered "hex" gets a `Change type` button on its hex tab; Open Graphics File has `Browse...`; exporting an unsaved tile project asks Save As first and `Include` follows the project's assembler; the relocate and tracker messages offer `Open Tools` and the tracker row `[Locate tracker...]`; the disk view explains the `<` and `del` marks; New Disk Image can make a T64; the Git stash panel has a one-click `Stash` (`WIP`); the table, gradient, text and scroller tools remember their fields; `Tools > Scripts > New Script...` writes the manual's example; Live editing in the graphics editors is remembered for the session and its chip shows the address and a running VICE; the calculator has the key `Alt+Shift+Y` (`Cmd+Alt+Y`) and Insert uses the chosen base; the HVSC browser has `Copy path` (`C`); in Vim mode `Y` flips horizontally and `N` picks Line.
- Restart and Apply Changes buttons next to Stop in the toolbar while a program runs (Restart is also in the debug toolbar). The Debug menu starts with Stop, Restart Program and Apply Changes; submenus with nothing to pick are greyed. A failed Ultimate send shows a toast with "Test connection"; the Ultimate commands are in a Build submenu and the Run button names the Ultimate when it is the target. Add to Watch and Break When Changed say what they did in the status line and show their panel. The dock splitter shows a grip on hover.
- The Memory panel edits bytes in place: click a byte or a PETSCII character while the program is stopped, type hex digits (two per byte, the cursor moves on), use the arrows and Tab, Escape drops a half typed byte. While the program runs the bytes are read only and the panel says so. A failed write names the address in the status line. The `Type bytes` action keeps the one-line prompt. Watch expressions are underlined and light up under the pointer so that it is clear they can be edited.
- The toolbar machine selector changes the machine (C64, VIC-20, Plus/4, C128, X16, MEGA65), a VIC-20's RAM expansion and the video standard (PAL or NTSC). Machine and expansion are written into `pagezero.toml` with a minimal edit that keeps comments, order and CRLF, and are refused with a message pointing to the file when a safe edit is not possible; the next Run rebuilds. The selector's tooltip also says which target Run builds.
- Graphics editors have keys without modifiers: `B L R O F S` pick the tools (`Shift+R` and `Shift+O` the filled shapes), `H` and `V` flip, `X` swaps the colours, `1` to `8` select a colour slot, `G` and `Shift+G` the grids, `+`, `-` and `0` zoom, `[` and `]` the previous and next sprite or character. The tooltips show the keys.
- Rename Symbol (F2 in the editor, Shift+F6 in the JetBrains keymap; also in the context menu, the Edit menu and the palette) renames a label, constant, macro or function of assembly and C files across the whole program, skipping comments and strings. It asks for the name in the strip below the editor, refuses an invalid or already used name, shows how many uses in how many files change, and applies open files as one undo step each. Local labels, names in inner scopes and names defined more than once are refused with a reason.
- One palette with prefixes replaces the separate boxes. Nothing: files; `>` commands; `@` symbols; `:` go to line; `$` go to address. The old keys (Go to File, Command Palette, Go to Symbol, Go to Line, Go to Address) open it with the prefix typed, typing a prefix switches the mode, and Backspace on the bare prefix returns to files. The last 20 commands and files come first in an empty box and are remembered with the session. Commands that cannot run stay listed, greyed, with the reason ("needs a running program", "no project open"...). A line under the list shows the prefixes.
- The debug dock has a splitter: drag it to change the dock's height, double-click for the default, or focus it and use Up and Down. The panels use the rows they get. The height is remembered with the session.
- The registers column of the dock collapses to a strip and comes back with a click; the choice is remembered.
- The mouse wheel scrolls the Settings dialog.
- Git: with nothing staged, `Commit` becomes `Commit All` and stages the changes of the tracked files first. Unsaved open files of the repository are saved before a commit, after one question (`Save and Commit` is the default). `Git > Commit...`, `Stage All Changes` and `Push` have keys (Alt+Shift+C, A, P; Cmd+Alt+C, A, P on a Mac).
- Git: when a pull is refused because the branches diverged, the panel and the toast offer `Merge` and `Rebase` (`git pull --no-rebase` and `--rebase`); a stop on conflicts says so and points to `Continue` and `Abort`.
- `File > New Disk Image...` makes an empty formatted `.d64`, `.d71` or `.d81` (name and ID asked) in the project and opens it in the Disk tab.
- The Disk tab has `Run` (the selected PRG in VICE) and `Run disk` (autostart the whole image), also in the entry context menu.
- SID player and HVSC browser: `Add to project` copies the tune into `music/`, lists it and inserts the include and the player code at the caret in one step.
- `Tools > New Graphics...` creates an empty sprite set, sprite, charset, bitmap or text screen file and opens it in its editor.
- After a graphics export the toast offers `Run in VICE` (program export) and `Insert !binary at caret` (binary export, also `Tools > Insert !binary Line of the Last Export at Caret`), written for the assembler of the shown source.
- The theme can follow the system: Settings > Theme and View > Appearance have "Follow system" (PageZero Light or Dark by the system's look; macOS, Windows and Linux/GNOME), and it is the default. A theme you chose stays.
- The New Project dialog remembers the last template and folder.
- A start screen replaces the empty editor when nothing is open: New Project, Open Folder, Try an Example, Tutorial and the recent folders (keyboard: Up, Down, Enter).
- A missing VICE is found at start: a bar offers Install or Locate, and a Run that waited for VICE starts again once it is set up.
- Build and Run in a folder without `pagezero.toml` offer to create it (one target for the main source file) instead of "Nothing to build".
- Debugging from the editor: the context menu of the editor and of the breakpoint column have Run to Here and Edit Condition (which creates the breakpoint when there is none); the editor menu also has Add to Watch and Break When Changed (a write watchpoint on the symbol at the caret).
- While the program is stopped, the hover of a symbol, label or address shows its byte and word value, read once per stop and address; the registers of the stop are shown dimmed at the end of the stopped line.
- Build > Machine and the command palette have commands for the machine, a VIC-20's RAM expansion and the video standard, decided by the same code as the toolbar selector (the same rows are greyed, with the same reason: no project, a build or debug session at work, not a VIC-20, not a VICE machine). The selector's `none` and `+8k` labels are translated, a busy project says so at the top of the submenu, and the video standard message says it applies at the next start of the emulator.
- Every graphics export and Save (program, sprite pointers, C source, tiles with the `.ctm` dialog, `.spd` and `.koa` Save and Save As) remembers the file for `Insert !binary at caret` and offers it in the toast (Save As; a plain Save only remembers it). The export and Save strips start with `assets/` or `build/` and the name of the asset, and the folder is made when missing. After Insert !binary and after SID Add to Project the source that got the text is shown.
- The Disk toolbar is in groups (the selected entry, files, order, disk, Run) with a line between them. A tape image does not show the buttons that only a disk image can use (New, Separator, Type, Lock, ID).
- SID play or pause and stop have keys: Alt+Shift+M and Alt+Shift+S (Cmd+Alt+M and Cmd+Alt+S on a Mac), in both presets. `A` in the HVSC list adds the selected tune to the project. The command palette groups the Settings command under "Settings" and the machine commands under "Machine".
- After a commit that leaves the branch ahead of its upstream a toast offers `Push`; the header's ahead and behind follow the commit and the push.

### Changed

- Explorer, Import on a disk image uses the same project path question as the disk tab. Git: Delete Tag and Drop Stash have their own button labels. The sprite multiplexer command is off (with the C64 reason) in other machines' projects. A typed absolute path outside the open project is refused when writing a file (graphics exports and Save As), with a translated reason.
- Disk tab: Enter runs the selected PRG, `R` Run disk, `I` Import, `E` Export, Mod+Y redo; buttons that are off say why in a tooltip, and the others show their key. Import asks for a path of the project first (Browse... opens the system chooser, which cannot take a start folder).
- Git: `Commit and Push` button and Ctrl/Cmd+Shift+Enter in the message box.
- One style for numbered free names (`name-2`), also for disk exports (before: `name (2)`). Command titles end in the real ellipsis everywhere; the Git list commands are `Show Branches`, `Show History`, `Show Tags`, `Show Stashes`, `Show Submodules`; Polish uses `Zamień` for replace.
- Debug menu: the Panels submenu names panels as the tabs do (no "Debug Panel:" prefix; the palette keeps it), Continue is not listed twice (the row `Start Debugging / Continue` is it; a separate row only where Continue has its own key), and the profiler and coverage commands use the tabs' words: `Profile (Resets the Counts)`, `Stop Profiling and Show Result`, `Record Code Coverage`, `Stop Recording Code Coverage`.
- Snapshots: `delete` asks first; `restore` warns when the snapshot was taken with an older build and offers `Restore anyway`.
- 6502 tests: `Run 6502 Tests` works from any file of the project; result icons go back to the run triangle after the file is edited.
- The debug step buttons are in the order Step Over, Step Into, Step Out. F5 while a program runs says "Already running" with the Pause key. "Debug: Switch Target (Computer / Drive)" is "Switch Debug Target". The MEGA65 network warning on Windows is shown once per run of the IDE. The stopwatch line "no count at this stop" and the "Stopped" next to "Ready" in the status bar are gone.
- The settings dialog works from the keyboard: Up and Down choose a row, Enter or Space change it (or open the Tools window), Left and Right step through the values. The dead text field and the Save button are gone, the label column is wide enough for "Fast boot of Logo, COMAL, Forth and Pascal", and a click only selects a row (a click on the selected row changes it).
- The start screen is quiet: no command-line tip in the status bar, no hint toast over it or during a tutorial, and typing no longer turns it into an Untitled editor. The empty explorer offers Open Folder and New Project.
- New Project is Ctrl+Shift+N and Open Folder Ctrl+Shift+O (Cmd+Shift on a Mac). In the JetBrains keymap, where those are taken, they are Alt+Shift+N and O (Cmd+Alt+N and Cmd+Alt+W on a Mac). In Vim mode New File and Open File move to Alt+N and Alt+O. Language is back at the top level of the View menu.
- Tutorials reuse one folder, `PageZero Projects/Tutorials/<id>`. Starting a tutorial again asks, and Start over empties that folder and begins again.
- Messages about a missing program (VICE, git, Java, prog8c, cc65, exomizer, sidreloc, TRSE and more) point to the Tools window (Tools > Tools and Emulators) instead of naming a settings key, and their error toast offers Open Tools. The VICE line no longer leads with the key.
- Tutorials show a `Choose folder...` link next to each title; it picks the project folder with the folder window. Starting by a click on the row still goes to `PageZero Projects` with no question.
- Rename Symbol lists the uses before it applies (file, line and the text with the name marked, scrollable, the first 200 and "and K more").
- A push the remote refuses because the branch is behind says so and offers `Merge` and `Rebase` (panel and toast); then push again. Never forced.
- Run on a PRG in the Disk tab autostarts the disk image with that file chosen (the file number of VICE's monitor autostart, counted from 1), so the program can load the other files of the disk. Only a 1581 partition or a tape image still runs the extracted PRG alone.
- cl65 has its row in the Tools window (Detect, Locate, install), so the Settings dialog no longer has a program row: only the Tools and emulators entry is left.
- The command palette shows the category of each command in front of its title, dimmed (`View: Split Right`), and the category takes part in the search. A title that starts with its category already (`SID: Stop`) is not doubled. Menu texts do not change.
- The reason a greyed command gives in the palette comes from the same decision that greys it in the menus, so the two cannot drift apart.
- Settings no longer lists the external programs a second time: one row opens the Tools window.
- View > Appearance groups the theme, the language and the C64-style fonts.
- New projects go into `PageZero Projects` in the home folder by default (made when the first one is created).
- Starting a tutorial no longer asks for a folder: it works in a new subfolder of `PageZero Projects`.
- The New Project dialog no longer covers the menu bar.
- A failed build puts the caret on the first error at once (the file opens), and no notification repeats what the open Problems panel says.
- A debug stop says it once: the left of the status bar has "Stopped at $0803", the message in the middle gives the reason and the source line.
- Profiler: "Start or Restart" is now "Reset" where it resets the counts, the tab draws a cold-to-hot colour scale for the editor's heat map, and the Coverage tab warns that Start resets the profiler.
- The answer to "What is this data?" for a raw `.bin` file is remembered per file in the project's saved state. Tools > Open Graphics File asks again, to change it.
- The Debug menu has about 20 entries: the rarer commands (more stepping, reverse, stop on, snapshots, stopwatch, profiler, timeline, VIC-II frame, coverage) are in submenus. Shortcuts and palette entries are unchanged.

### Fixed

- The address and cycles info columns of the editor hide when the text area is under 60 characters; the Settings row says so.
- Picture import errors are translated.
- An error in `pagezero.toml` opens the file at the offending key, also inside `[[arrays]]`.
- Polish texts: pause wording, plural forms, one term per Git concept (Wypchnij, Ściągnij, Pobierz) and a single ellipsis character in UI strings.
- The Problems panel header is readable when the dock is short.
- Profiler, coverage, timeline and VIC hints and buttons wrap by measured width in a narrow dock; the tile editor usage line is not cut at 900 px.
- The multi-select toggle in the explorer moves the selection, and the selection is sensible after a permanent delete.
- Audit 8, area B: the Problems header shows the test badge ("Tests: N passed, M failed") in a narrow panel (the counts start after the title, use a short form when the long one does not fit, and end with an ellipsis if still too long); a full question queue refuses the new question with a status text instead of wiping the waiting ones; questions with the same label but other buttons are not taken for one; Escape is ignored for 300 ms on a question that just came from the queue, like Enter; the debug state says "Paused at $xxxx" (Polish "Wstrzymano pod") instead of "Stopped", and the Polish Pause is "Wstrzymaj" in the toolbar, the dock and the hints; disabled Profiler buttons show why in a tooltip; Debug to Here removes its one-shot breakpoint at the first stop of any kind, not only on its own line; the manual says the Linux Ctrl+Alt keys are the exception to the Ctrl+Alt rule and lists the Linux Step Back key.
- Audit 8, area C: deleting a file with unsaved changes in a picture, disk image or hex tab now warns (it closed the tab without a word); the question says those changes cannot be restored by Undo; a delete for good says "deleted permanently"; the picture import dialog and the music export no longer show the raw OS error text; the tile editor "In use" line starts with the byte count and is cut at its panel at 900 px; on Windows the Undo lookup for a `subst` drive reads only fixed drives; the toast "Open pagezero.toml" is offered only for mistakes in the file; the Polish "unsaved files" text no longer has a count next to a plural noun.
- Audit 8, area A: the Tools window title no longer grows a "(checking…)" suffix; a small note shows at its right end only when a scan runs longer than 400 ms. Its detail line says "Key in the settings file". Encyclopedia list titles that do not fit end in an ellipsis, and in a low window (under about 650 dp) the panel takes 60% of the height so the article has room. On the start screen the key hint on the accent button uses the on-accent colour.
- Undo Delete puts back the unsaved text of a tab that the delete closed (the tab returns still modified); `Edit > Undo Delete of...` lists the last ten deletes; a project that fails to load shows an `Open pagezero.toml` toast at the mistake; on Windows the trash undo finds the bin entry of a path on a `subst` drive (untested on Windows); a manual Windows checklist is in `docs/windows-trash-checklist.md`.
- Audit 7, area C: on Windows, answering No to the system's "delete permanently?" warning cancels quietly instead of asking a second time (new `ErrCancelled`); Undo Delete keeps its entry when the restore fails because the name is taken again or access is denied, so it can be retried; deleting a file with unsaved edits in an open tab says so in the confirm text and always asks, even after "don't ask again"; an unknown shell code of the trash move is a translated message; the game-test recorder no longer shows the raw OS text of a write error.
- Git button labels use sentence case ("Delete tag...", "Drop stash...", "Commit and push"); the Git panel Push, Pull and Fetch buttons show their keys in a tooltip.
- Disk import accepts a quoted path with a comma (`"a,b.prg"`); the question says so.
- Audit 7, area B: on Linux the keys the window managers take (Apply Changes, Snapshot Save and Restore, Step Back, Run to Cursor, Focus Menu Bar, JetBrains Go to References) also have Ctrl+Alt letters (U, H, R, I, C, M, F) instead of Alt+Shift letters, which many setups use to switch the keyboard layout; the question strip does not ask the same question twice, shows "(+N waiting)" and ignores Enter for 300 ms after a queued question appears; the VIC lines Copy icon stays on the row in Polish; Run to Cursor without a saved file has its own status text; an unnamed segment in the refusal reason reads "in a segment the program writes to".
- Audit 7, area A: the Polish UI no longer says "sprajt" and counts of sprites are worded so they read right for every number ("Sprite'y w linii: 3"); the Tools window shows the word "checking" once in its title instead of on every row; its detail line says "Settings key"; the Reduce motion row says on/off like the other rows; the manual says Undo Delete is lost on restart (the item stays in the OS trash). The Ctrl+Tab list is centred in the window. When more tabs exist than the list shows, it scrolls with the selection and says "+N more".
- Audit 6, area B: a question strip with long text (a refused Apply Changes) wraps its text and puts the buttons on rows below, so they are always visible; "Problems: Tests Only" is a command (palette, View menu) and an empty filtered list says "No test results"; a failed build turns the filter off; on Linux Apply Changes, Snapshot Save and Restore and Step Back (JetBrains: Run to Cursor) also have Alt+Shift+U, H, R, I (T), because the window managers of GNOME, KDE and Xfce take Alt+F5 to Alt+F11; Windows keeps the F-keys.
- Audit 6, area B, more: the VIC lines hover line wraps in a narrow dock; the Problems header shows "Tests: N passed, M failed"; a second question waits for the first instead of replacing it; the Watch tab does not show Add expression twice; the Snapshots tab keeps a right margin; the keymap template names the debug commands. Linux keys use Alt+Shift+U, H, R, I (T) so they do not meet the Vim mode alternates.
- Audit 6, area B fixes: the Polish UI says "snapshot" everywhere and the profiler button is "Pokaż dotychczasowy"; Run 6502 Tests is "Run Tests"; the Run, Debug and Build toolbar buttons work in a folder without pagezero.toml; Run to Cursor says why it did nothing; game test error rows and the debug stop status follow the UI language; shorter Apply refusal and VIC lines texts.
- A refused Rename Symbol (BASIC reasons included) is a toast, with a Replace in Files button where that is the way out; when the typed new name is refused, the New-name strip stays open with the name and the reason under it.
- File errors in the status line of Go to File, file drop, opening from the start screen and tabs, the Encyclopedia, Examples and "settings not saved" are in the UI language, without the English operating system text.
- The Tools window names the C64 ROMs row in the UI language, and keeps the last result of every row while a new check runs instead of showing "checking" everywhere.
- Polish texts say "sprite" (as the Encyclopedia and the menus do) instead of "duszek" in the tutorials, BASIC and memory help and the examples.
- Windows: deleting to the Recycle Bin never deletes for good without asking any more. The shell now warns when an item is too big for the bin or its drive has none, and the existing "delete permanently?" question appears. A file locked by another program says it is in use instead of offering a permanent delete. When the item cannot be found in the bin there is no Undo button. The bin search reads only your own bin folder and only the entries of the last seconds. The Undo toast after a delete restores that exact item from the Recycle Bin to its path (also for a path on a `subst` drive), refuses when something already has that name, and says so when the item is gone from the bin. Not tried on a real Windows machine.
- Undo after a delete reopens the tabs the delete closed. Reloading a file that something else changed on disk (an export, the machine or drive code edit) no longer leaves the old text on the undo stack.
- Messages that showed the English text of the system or a library inside a translated sentence (open, settings, SFX, graphics import, pack and port, tools) now say the reason in the UI language. A broken `pagezero.toml` says "line L, column C" in the UI language instead of the library text.
- A refused edit of `pagezero.toml` (machine, drive code) has an "Open pagezero.toml" button that opens the file at the mistake.
- Git: the panel buttons that open a question end in "…" like the rest; the quick Stash button reads "Stash now"; a refused push of an amended commit says that a force push is needed (and that PageZero does not do it). Run disk on a project for another machine says why. Disk Import takes several comma separated project paths. A full or write-protected disk on Windows is named in save errors.
- A TOML mistake in `pagezero.toml` that blocks a toolbar edit (machine, drive code, settings) now names its line and column instead of a generic message.
- Explorer: when a new or renamed name is refused, the reason shows on a line under the field (not only in the status bar) and goes away when you type.
- BASIC: the Replace in Files shortcut that Rename Symbol offers turns on Whole word (and ignores case), so renaming `I` no longer previews matches inside keywords.
- Go to File: the footer names the key that opens the file to the side (Ctrl+Enter, Cmd+Enter on macOS).
- Recent folders: a folder on a drive or network share that is not connected stays in the list and the message says it is not available; only a folder that is gone while its parent exists is dropped, with a "does not exist" message.
- Start screen: Space no longer runs the selected action while you are typing (an arrow key or Enter ends the typing); Open File, Try an Example and Tutorial have their own icons (file, layers, book).
- Settings: a hint line says that Enter, Space or a double click changes a value; typing searches the settings (Esc or Backspace clears it); the first Enter, Space, Left or Right after opening only arms the dialog, so a stray key no longer flips the pre-selected Language row.
- Explorer: errors of a drag move and of Reveal in the file manager (explorer, tab menu, toasts) show a translated reason, not the system's English text.
- Polish first tutorial: menu paths are in Polish (Budowanie > Zbuduj ...).
- Explorer: "Move to Trash, Don't Ask Again" can be undone. Settings has the row "Ask before moving to Trash", and a move to the Trash shows a toast with Undo (macOS, Linux and Windows) and, after "don't ask", "Ask again".
- Tile, charset and bins exports: the replace question covers every file of the set (`_chars`, `_attribs`, `_tiles`, `_map`, ... and the include file), and `Use <name>-2` numbers the stem (`hero-2_chars.bin`) in the file names and in `pagezero.toml`; before, it gave `hero_chars-2.bin_chars.bin`.
- An export or replace onto a file that is open in a tab refuses when the tab has unsaved changes and reloads a clean tab, so a later Save cannot write the old text back. The machine selector and Drive Code follow the same policy as the other writers of `pagezero.toml` (reload a clean tab; before: "close the tab").
- Save and export failures show a translated reason, not the system's English text.
- `Insert !binary` works in DASM projects (`incbin`).
- Disk Run and Run disk work for an image opened with no project.
- Debug dock, Watch: the tab no longer reads memory about 5 times a second while the program runs when the live preview is off; it then says that live values are off and offers a button to turn the live preview on. Turning the setting on or off takes effect at once.
- Debug dock, Snapshots: the time column shows the whole time (hour and minute were cut); columns are sized from their text.
- Breakpoint prompts (condition, log message, ignore count): the syntax hint wraps on lines under the field, so it shows in a narrow window too; Edit Condition with an empty value on a line without a breakpoint no longer creates one.
- Errors of changing the machine, the drive code list or the video setting show a translated reason, not the system's text.
- Run, Debug, Build and Restart are off, with a reason, while a game test records.
- Debug to Here on a line without code says so, and the message is no longer overwritten by the next status.
- 6502 test icons: a single-test run no longer brings back the old results of another, edited file.
- Snapshot build stamp identifies the build the emulator runs (taken at launch or Apply Changes), so a Build during a session gives no false warning and no false "same build".
- Apply Changes refused: the text and the question strip name the right fix for each reason (BASIC, packed, image, load address, size, segments, layout); Enter on the strip restarts.
- Memory and Screen tabs explain that live values are off while running and offer the eye button, like Watch; the button no longer uses the Play icon.
- Every start of an emulator (graphics program, encoder step, Restart) is blocked while a game test records.
- Profiler and coverage total lines read "..., from the last debug session"; the heat legend keeps a margin; the VIC lines hint wraps in a narrow dock.
- Raw English error text no longer enters translated lines (drive target, game tests, live reads). "Snapshots: N".
- Save As and every graphics export no longer replace an existing file without asking: `Replace` (not the default), a free numbered name, or `Cancel`. The sprite pointers tool inserts its code before it writes the file and picks a free name; the multiplexer file is created exclusively; `Show in VICE` writes `build/<name>-view.prg`.
- Commands that edit `pagezero.toml` on disk (`Add to build target`, tile export, adding music, relocated tune, SID chips) refuse while its tab has unsaved changes and reload a saved tab, so a later Save cannot undo the edit.
- The disk toolbar wraps to more rows instead of dropping buttons that do not fit; `Run` and `Run disk` are the first group.
- F8 in an FLI editor with marked cells no longer also runs Next Problem or Step Over.
- Close Folder and Open Folder drop the record of the last Replace in Files or Rename (and its undo).
- Explorer create, rename, duplicate and move errors are translated.
- The File menu has one Open Recent (the palette list is its last row).
- The remaining "in the settings" texts name the Tools window or the exact settings.toml section.
- Dragging the dock splitter no longer runs ahead of the pointer when several drag events arrive in one frame.
- Restart Program builds the sources first (nothing is rebuilt when none changed), also under the debugger. Before, it started the previous build, so the "Restart Program" button of a refused Apply Changes ran the program without your edit. A failed build keeps the running program.
- `Tools > New Graphics...`, `Insert !binary` and `SID > Add to Project` are greyed out (with the reason in the palette) when no project is open. New Graphics used to write `assets/new.spd` into the folder PageZero was started from.
- Git Commit with only unsaved editor changes no longer stops at "Nothing is staged": the Save and Commit question comes first, and the commit then stages the saved tracked files. `Delete...` on the Branches tab is greyed out for the current branch and for remote branches.
- On macOS and the BSDs a VICE started by PageZero no longer stays running for hours after the IDE or a test run was killed hard. The next start of PageZero (and of a test run that starts VICE) ends such leftovers: only VICE programs whose parent is gone and whose command line carries a PageZero launch nonce, so another PageZero's VICE is never touched.
- The start screen no longer shows the empty Untitled tab strip; typing still writes into that document and brings the strip back.
- The missing-VICE bar buttons work from the keyboard (Tab, Enter or Space, with the focus ring), and a Run waiting for VICE is cancelled, with a status message, when the Tools window closes without VICE found.
- A refresh of the same debugger stop (a register or memory edit) no longer moves the editor or takes the keyboard; only a new stop does.
- The Coverage tab warns that Start discards the result and resets the profiler also when a result is shown (a note in the header row and the Start button's tooltip).
- Editing `pagezero.toml` from the IDE (machine selector, adding music) keeps the file's permissions instead of resetting them to owner-only; the other atomic writes of project files (builtin and zpasm outputs, packed PRGs, SFX banks, exported projects) do the same through one shared helper.
- The PRG that Run in the Disk tab extracts is removed when the last disk tab closes and when the app quits, not only on the next Run.
- Restart Program during a debug session no longer drops the session into a plain run: it starts the program again in the same debug session, with its breakpoints and watches.
- Replace in Files: `Replace All...` no longer asks to search again after the replacement text changed. A changed pattern, option or file filter runs the search again by itself after a quarter of a second.
- Programmer's Calculator: Enter copies the result and no longer inserts it into the source and closes the window. It starts with the number selected or under the caret, and has Copy hex, Copy dec and Copy bin buttons next to an explicit Insert at caret.

## [1.3.0] - 2026-12-12

### Added

- Motion: short transitions (at most 120 ms, slowing at the end) for the
  fill of buttons under the pointer and pressed, the mark of the shown tab
  (editor tabs, the debugger's groups and panels), menus and drop-downs
  opening, and notifications sliding in and fading out. An idle window still
  draws no frames.
- Settings > Reduce motion (`[ui] reduce_motion`: like the system, yes, no)
  turns the transitions off; "like the system" follows macOS, Windows and
  Linux (GNOME, GTK).
- The graphics editors' buttons, tools, segmented controls, colour slots and
  swatches fade on hover too (off with Reduce motion; no frames when idle).
- Debugger dock rows in the monospaced font end in an ellipsis at the panel
  edge instead of being cut off.
- The SID panel's buttons and tabs use the shared button.

- Notifications (toasts) at the bottom right: results of long actions (a
  build with errors with Show Problems, exports with Open Folder or Open
  File, a recorded game test, Git fetch, pull, push and clone) and failures of
  outside tools (Show Log), with icons by kind, up to two actions, a close
  button, auto-dismiss for information and success (paused under the
  pointer), and View > Focus Notifications and Dismiss Notifications. The
  hint of the next step is a notification with "Don't show again".
- Progress: Git network jobs, tool installs and the HVSC index show in the
  status bar (with the percentage of a download); work longer than two
  seconds gets a notification with a progress bar and Cancel.

- A main toolbar under the menu bar (`View > Show Toolbar`): Run, Debug,
  Build, and Stop while something runs; during a debug session the debug
  buttons take their place, so the separate debug toolbar above the dock is
  gone. At the right a machine selector shows the project's machine and
  emulator with a status dot and lets you choose the build target of a
  project with several targets and, for a C64, Run in VICE or on the
  Ultimate; otherwise it opens Tools and Emulators.
- A status bar in three parts: the build or session state with an icon (a
  spinner that turns only while work runs, the build time, the debugger's
  state) and the problem counts (a click opens Problems); the latest
  message; the line and column, line endings, language, the memory the last
  build fills (`$0801–$08A0 · 160 B`) and the Git branch (a click opens the
  Git panel). It is tinted in a debug session (a new theme token,
  `StatusDebug`, with AA contrast in every theme).
- Colour themes: PageZero Dark (the default), PageZero Light, Solarized
  Dark, Solarized Light, Gruvbox Dark, Nord and C64, in `View > Theme`, the
  command palette and the settings dialog. A theme covers the window, the
  editor's syntax colours and the panels; it applies at once and is saved as
  `[ui] theme`. Body text meets WCAG AA in every theme (a test checks it).
- Icons from Lucide (only the ones used, drawn at any size): the debug
  toolbar, close buttons, menu check marks.
- Tooltips on buttons with the command's key from the active keymap.
- Debugging MEGA65 programs in Xemu's xmega65 through its serial monitor
  (`-uartmon`): registers with Z, B and the 16-bit SP, 45GS02 disassembly,
  memory (CPU view and 28-bit), source lines, Step Into, Step Over,
  Continue, Pause, Run to Cursor and one breakpoint (Xemu has one; a second
  one, conditions and logpoints are refused with a message). Stops are
  exact: a `BRA` is put on the breakpoint's first byte while the program
  runs, only where memory holds the program's byte, and taken out at every
  stop and at the end. On macOS and Linux the monitor is a UNIX socket in a
  private folder; on Windows Xemu can only open it as a TCP port on every
  network interface, so every Debug start warns about it and asks first
  (owner-approved exception). A fresh Xemu waiting in the MEGA65's
  onboarding utility gets a hint in the status bar; a lost monitor closes
  Xemu. Design: `docs/mega65-debug.md`.

- MEGA65 runs without a ROM file: when `images.mega65_rom` is empty,
  PageZero runs Xemu's built-in init ROM (`-useinitrom`), the free
  Open-ROMs ("Open-ROMs 210824"), in a Xemu profile of its own
  (`pagezero/xemu-openroms` in the user's cache folder, `XEMU_PREF_DIR`)
  with a virtual SD card and the MEGA65's onboarding skipped by PageZero's
  own replacement utility (`-extonboard`), so Run and Debug need no setup
  and the user's Xemu settings and SD card are never touched. Deleting the
  folder resets it. Open-ROMs run C64 mode only: a BASIC 65 program (or any
  program at `$2001`) is refused with a message that the real MEGA65 ROM
  is needed; programs at `$0801` run. `images.mega65_rom` is locate only,
  for the real ROM, which keeps the user's own Xemu profile.

- Debugging drive code: `[debug] drive_code = ["src/drive.asm"]` in
  `pagezero.toml` marks sources assembled for the 1541's CPU (`!pseudopc`,
  `.logical`); breakpoints on their lines are drive 8 breakpoints (squares in
  the gutter, `[8]` in the Breakpoints panel, saved with the unit).
  `debug.switchTarget` (palette, Debug menu, the Registers panel's button)
  switches between Computer, Drive 8 and Drive 9; the drive's registers,
  disassembly with source lines, memory, steps and Continue go to the drive
  through VICE's text monitor. Hover and F1 explain the drive's memory with
  new 1541 documentation (VIAs with every bit, job codes, DOS zero page,
  buffers; EN and PL). Needs true drive emulation, which PageZero offers to
  turn on for the session. ACME's report is now read at the logical
  addresses of `!pseudopc` blocks.

- Recorded-input game tests: `Build > Record Game Test` records a play session
  (joystick and typed keys, frame by frame) in VICE into
  `tests/*.gametest.toml`; Run 6502 Tests replays these files
  deterministically and checks memory, screen text, registers and the PC at
  given frames, with the frame and the difference of a failure in the Problems
  panel. Joystick input is written through CIA 1 (VICE has no monitor command
  for it). Caps in `[gametest]` of the settings. See `docs/game-tests.md`.

- Import from C64 Studio and CBM prg Studio: command `file.importProject`
  (File menu and palette) reads a C64 Studio solution (`.s64`) or project
  (`.c64`) or a CBM prg Studio project (`.cbmprj`) and writes a PageZero
  project into a new folder: `pagezero.toml` (target, assembler, sources,
  configurations as debug and release profiles with their defines), the
  sources, BASIC files with the `{CLR}`, `{RVS ON}`, `{3 DOWN}` macros turned
  into PageZero escapes, C64 Studio charset and sprite projects as raw
  `.bin` files, and `IMPORT.md` listing what was mapped, converted, copied
  as it is, skipped and warned about. The originals are not changed and
  paths that leave the project folder are refused.

- Example library: `Help > Examples...` opens a window with 27 small,
  commented, runnable projects (C64 assembly techniques such as a raster bar,
  stable raster, sprite multiplexer, smooth scroller, bitmap plotting, SID
  effects and a music player; BASIC V2, structured BASIC, C with cc65, and X16,
  Plus/4, VIC-20, Turbo Rascal, durexForth, COMAL and Logo). Search, filters by
  machine, language and topic, a README and source preview, "Open as Project"
  (into a new subfolder when the chosen one is not empty) and "Run" (from a
  temporary folder). English and Polish titles. Embedded deflated: about 38 KB
  in the binary (24.44 MB to 24.52 MB with the window).

- **Encyclopedia** (Help > Encyclopedia, palette, F1): a built-in C64
  encyclopedia in English and Polish with search (words, tags, addresses,
  mnemonics; Polish letters without diacritics), a tag filter, links and
  Back. Every code block is a runnable step project: Insert at cursor, Open
  step as project, Run step (temporary folder, VICE; the open project stays).
  Screenshots from the steps running in VICE; evolution tables with cycle
  counts checked against the code by the tests. First nine entries: fast
  screen clear, 8-bit multiplication, 16-bit division, random numbers, zero
  page and self-modifying code, raster interrupts, sprites, character sets,
  illegal opcodes; then stable raster (double interrupt), raster bars and a
  sprite multiplexer with a sorting evolution, smooth scrolling with double
  buffering, bitmap plotting, SID basics, KERNAL load and save (from a disk
  image the step builds), opening the top and bottom border and the side
  borders, joystick and keyboard matrix, split screen, multicolour bitmap
  with colour assignment per cell, FLI, a music player in the interrupt,
  decrunching (RLE, then LZ with a window), a sine scroller, how fast
  loaders work (the KERNAL's load timed by the CIA clock, then a two-bit
  fast loader with its own drive code, debuggable as drive code).
  Evolution rows can give a rate measured in VICE (`bps=`), and `@code`
  can show any file of a step. F1 on a memory cell or mnemonic lists related entries.
  `tools/encshots` makes the screenshots; format in `docs/encyclopedia.md`.
- The binary and package size budget is 40 MB (was 25 MB).

- VIC lines: a dock tab and command `debug.captureVICFrame` (Debug menu and
  palette) that run a VICE C64 or C128 session for one frame and show, per
  raster line, the VIC-II registers, bad lines, interrupt lines and every
  register write with its cycle and the source line that made it. Strip view,
  click to open the code, hover, only-writes filter, copy as text. Capped at
  2000 writes and 20 s.

- File > Open .prg as Project: turns a program file into an editable project
  that builds back to the same bytes (built-in assembler, ACME or 64tass; a
  pure BASIC program becomes a `.bas` project). The code is found from the
  SYS targets and the interrupt vectors the code installs, labels and the
  names of the memory documentation (`CHROUT`, `EXTCOL`) are added, the rest
  is data, and the project is built and compared with the original. An
  optional trace in VICE (profiler) marks the instructions that ran as
  code. The machine is guessed (C64, VIC-20, Plus/4, C128, X16) or chosen.

- Reverse debugging in VICE debug sessions: Step Back (one instruction, or
  one BASIC line), Step Back Over (over a subroutine or interrupt that just
  returned), Run Back to Cursor or Breakpoint, and the Rewind tab with the
  recorded points. A VICE snapshot is recorded at every stop and every
  second of running (files in a private temporary folder, `[debug]
  rewind_memory_mb`, default 64); points in between are reached by a
  deterministic replay, checked against the recorded registers and cycle.
  Run Back finds breakpoints in the CPU history of a replay that does not
  stop (it stops at every hit only for load and store watchpoints,
  conditions and BASIC line breakpoints).
  `[debug] rewind = false` turns it off. See `docs/reverse-debugging.md`.
- MEGA65 projects (`machine = "mega65"`), run in Xemu's xmega65 (`[vice]
  mega65`; the Tools window installs the pinned Xemu build 20261205130457
  for Windows and macOS). The MEGA65 ROM is the user's own
  (`images.mega65_rom`, locate only; Run is refused without it). BASIC 65
  tokenizer (checked against petcat -w65) and F1 pages for its main words;
  the 45GS02 in the built-in assembler (every opcode, also `[zp],Z` and the
  32-bit quad instructions, compared with ACME 0.97), ACME `--cpu m65` and
  64tass `--m45gs02`, cycles, hover, disassembly and F1 pages; templates;
  memory documentation (VIC-IV, four SIDs, DMAgic, math unit) in English
  and Polish. Run only: PageZero's debugger, C and ca65 are refused for the
  MEGA65.

- Fast boot of guest languages (Logo, COMAL 80, durexForth, Oxford Pascal):
  VICE runs at a 10000 percent speed limit while the interpreter boots and
  reads your program, and the limit goes back to 100 percent before the
  program starts (for Logo: before the `start` line); the boot is muted and
  the sound comes back with the speed unless `sound` is off. Setting
  `[emulator] fast_guest_boot` (default on; also in the settings dialog).
  Measured with real disks: Logo banner after 1 min 45 s without it, 11 s
  with it; COMAL 80 4.0 s against 2.0 s.
- Pascal for the C64 (`.pas`; target `language = "pascal"`, `dialect =
  "oxford"` (default) or `"pascal64"`; C64 only). Oxford Pascal (Limbic
  Systems, 1984) runs inside the emulator as a guest language: the disk you
  own (`images.oxford_pascal`, read only on unit 8) is started with
  `LOAD"*",8` and `RUN`, and the source is typed into its line editor (first
  line numbered, blank line, `r`); one source file, at most 80 characters per
  line, no `{ } | ~` characters. Pascal 64 (Data Becker / Abacus) is editor
  only because its compiler is driven by questions and disk swaps; Build
  reports the checks and that there is nothing to run. Editor: colouring
  (`{ }` and `(* *)` comments over lines, `$` hex, line numbers), folding,
  outline, completion, hover, F1 pages (English and Polish) for standard
  Pascal and both dialects, light checks (unclosed `BEGIN`, `CASE`, `RECORD`,
  `REPEAT`, `END`/`UNTIL` without opener, comments and strings never closed,
  no `PROGRAM` line as an Info), the template "Pascal hello". Unverified
  against a real Oxford Pascal disk (none can be downloaded): the sign-on
  text matched, the case swap of the typed letters and the editor's line
  limit are from the manual and reasoning; the test `TestRealVICEPascal`
  (`PAGEZERO_VICE_TESTS=1`, `PAGEZERO_PASCAL`) checks them with your disk.
- Commodore 64 Logo as a guest language (`.lgo`, `.logo`; target
  `language = "logo"`, optional `start`; C64 only). The interpreter is the
  Language Disk you own (`images.logo`, read only on unit 8). The build writes
  your sources as the PRG files `NAME.LOGO` that Logo's own SAVE writes
  (`$00 $20`, PETSCII capitals, `$0D` per line); Run types `LOAD"LOGO",8` and
  `RUN`, waits for "WELCOME TO LOGO!", then `SETDISK 9`, `READ "NAME` and the
  start line, so a `STARTUP` variable runs too. Editor: colouring, folding of
  `TO ... END`, outline, completion, hover, F1 pages (English and Polish),
  light checks, the template "Logo square and spiral". The guest pattern
  gained multi-step typing, a per-spec timeout and a read-only interpreter
  disk on unit 8 with a workspace disk on unit 9. Verified with a real
  Language Disk; `PAGEZERO_LOGO` enables the real-VICE test.
- durexForth, the first language whose interpreter runs inside the emulator
  (`.fs`, `.fth`, `.4th`; target `language = "forth"`, optional `start`
  word; C64 only). The build writes a `.d64` with the sources as PRG files
  in the PETSCII text durexForth reads; Run starts VICE with the durexForth
  cartridge of `images.durexforth` (or the "Install or Locate…" message),
  attaches the disk and types `include` into the keyboard buffer once the
  banner shows. Editor: colouring, folding, outline, completion, hover, F1
  pages (English and Polish), light checks (unbalanced `: ;`, `if`,
  `do`, `begin`, `case`, unclosed comments and strings, undefined words as
  warnings), the template "durexForth hello". Errors printed by durexForth
  are not parsed. The pattern (`internal/guest`) is meant for COMAL 80,
  Logo and Pascal.
- COMAL 80, the second language that runs inside the emulator (`.cml`;
  target `language = "comal"`; C64 only; the cartridge is commercial and is
  located with `images.comal80`). Sources are written without line numbers
  and the build numbers them (10, 20, ...) for the interpreter's `ENTER`,
  keeping a map back to the source lines; numbered sources are accepted.
  Run types `enter "MAIN"` and `run`. Editor: colouring, folding of all block
  pairs, outline of `PROC` and `FUNC`, completion, hover, F1 pages (English
  and Polish), light checks (unbalanced blocks, stray `ELSE`/`WHEN`, `EXIT`
  and `RETURN` placement, unclosed strings, line numbers), the template
  "COMAL hello". COMAL 0.14 (disk, copyrighted) is not supported.
- Commander X16 projects use the 65C02 opcode data everywhere, not only in
  the assembler: gutter and tip cycle counts, hover tables, completion
  (`stz`, `bra`, `phx`, ... in an X16 project only), Tools > Check 6502
  Performance, the disassembly of binary files and PRGs (with the CPU line in
  the exported source), and F1 pages for `STZ`, `BRA`, `PHX`, `PHY`, `PLX`,
  `PLY`, `TRB` and `TSB` in English and Polish.
- `x16emu` in the Tools and Emulators window (settings key `vice.x16`,
  BSD-2-Clause): version read with `-version`, a pinned download of release
  r49 for Windows, and "emulator not found" in an X16 project offers
  Install or Locate.

- Turbo Rascal (`.ras` programs and `.tru` units, the language of TRSE) as
  an editor language: colouring, folding, symbol list and go to symbol,
  completion of keywords, `@directives` and C64 built-in methods, F1 pages
  (English and Polish), and a light syntax check on save (unclosed strings and
  comments, `begin`/`case`/`record` without `end`, a missing `;`, unknown
  directives; checked on the 1044 example files of the TRSE repository with
  no findings). `language = "trse"` builds with the TRSE command line
  (`tools.trse` or PATH; trusted folders only, since TRSE can run programs a
  source names), maps its errors to Problems, runs the `.prg` in VICE and
  reads the `.sym` labels. The Tools window lists TRSE (locate only), and
  New Project has a Turbo Rascal hello template. PageZero has no Rascal
  compiler of its own.
- Tools and Emulators window (`Tools > Tools and Emulators…`, also in the
  palette, English and Polish): every external program and data file
  PageZero supports, with its state (found with version and path, missing,
  too old, not working), licence and homepage. Free tools install with
  Homebrew or winget after a confirmation that shows the exact command (the
  output streams into the window), apt, dnf and Scoop commands are shown and
  copied, and DASM, durexForth, the Prog8 and MOSpeed jars, oscar64 and VICE
  for Windows can be downloaded (with the system curl) from their official
  https release, checked against a pinned SHA-256 before they are unpacked into PageZero's own tools
  folder. Commercial software (Simons' BASIC, TSB, COMAL 80, C64 Logo, Oxford
  Pascal, Pascal 64) is located, never installed. Locate writes the path to
  the settings file. On macOS downloads are marked as quarantined and
  PageZero asks before removing the mark. A "not found" message for VICE, an
  assembler, a compiler, Java, prog8c, MOSpeed, exomizer or a BASIC extension
  image gets an Install or Locate… button. New settings table `[images]` for
  the images of languages planned later.

- Commander X16 projects (`machine = "x16"`), run in x16emu (`[vice] x16`
  in the settings, `x16emu (Commander X16)` in `File > Settings`): X16 BASIC
  (V2 plus the X16 ROM's `$CE` words) with colouring, completion and help in
  English and Polish; the 65C02 in the built-in assembler (opcodes, cycles,
  disassembly, `!cpu 65c02` / `.cpu "65c02"` for any machine) and the CPU
  options of ACME, 64tass and ca65 (`cx16` target); C with cc65's `cx16`
  target; BASIC and VERA machine code templates; memory documentation, the
  memory map and the I/O panel with the X16's banked RAM and ROM, VIAs,
  VERA and YM2151. x16emu has no remote interface: `Debug` starts its own
  debugger at the first breakpoint, and PageZero's debugger stays off. What
  only a C64 does is refused, as on the VIC-20.
- Code coverage (`Debug > Start Code Coverage`, `Stop Code Coverage`, `Clear
  Code Coverage`, the Coverage dock tab, `View > Show Code Coverage`): VICE's
  profiler counts every executed instruction, so the set of lines that ran is
  exact (VICE 3.8 or later). The gutter gets a green bar for lines that ran
  and a red one for code that never ran; the tab lists the percentage per file
  and in total, and a stop writes `build/coverage.info` (LCOV) for CI. Works
  for every toolchain with debug information and on all four machines. BASIC
  lines are not followed (the interpreter runs, not the program).
- Apply Changes to Running Program (Build menu, Alt+F5, palette):
  rebuild and write only the changed bytes into the program running in VICE,
  without a reset, in a plain run and while debugging (stopped or running).
  The CPU is held once for the check and the write; close ranges are merged;
  breakpoints follow their lines. It refuses with a reason and offers Restart
  Program when the build is not a plain unpacked PRG, the layout or a label
  moved, the PC is in the changed code or in a changed interrupt handler, or
  the change is in data the program writes to (that one can be forced). The
  status bar and the Problems panel say what was written. Apply Changes and
  Jump continues at an address or label. Optional `[run] hot_reload_on_save`.

- Writing tapes. A `.t64` is edited in the disk tab like a disk (import PRG
  files, rename, move, delete, undo, save, drag and drop in the explorer). A
  disk target whose output ends in `.t64` or `.tap` builds a tape from
  `programs` and `files`; a `.tap` is the standard KERNAL tape format (header
  and data blocks recorded twice, PAL or `tape_ntsc`), which the reader
  decodes byte for byte and a real x64sc loads and runs. Run attaches the
  tape and autostarts it. Turbo tape formats are not written.
- The Plus/4 and the C128 (C128 mode) are real targets (`machine = "plus4"`,
  `machine = "c128"`): projects build BASIC 3.5 at `$1001` or BASIC 7.0 at
  `$1C01` by default and run in VICE's `xplus4` or `x128` (`+go64`) with the
  debugger; four new templates (BASIC and machine code for each); memory
  documentation of every cell in English and Polish (zero page, memory map,
  ROM jump tables, TED, VIC-IIe extras, MMU, VDC ports, SID, CIAs) for F1,
  hover, the I/O panel and register completion; settings `vice_plus4` and
  `vice_c128`. What only a C64 has is off in these projects, as on the
  VIC-20.
- Seven new tutorials (ten in all, listed from the easiest): Every memory
  cell explained, Cycles and the raster budget, Characters and a screen, 6502
  unit tests, Ship it (disk image, `.prg` inspector, package), Debugger
  detective and Profiler and raster timeline. They teach the IDE (memory
  cell help, live gutter, 6502 panel, memory map, debugger tabs, heat map,
  profiler, disk and `.prg` viewers), in English and Polish, and need only
  VICE. New step goals: a view shown, the help panel on a memory cell, a
  6502 test run that passes or fails, a profiler result, a raster timeline;
  the dock tabs Watch, Heat map, Graphics and others can be waited for.
  `docs/competition.md` compares PageZero with other C64 tools.
- Structured BASIC (`.sbas`) procedures and functions: `proc name(a, b$)` …
  `end proc` and `function name(x)` … `return value` … `end function`, with
  parameters and `local` variables that get their own two-letter BASIC names,
  calls as `name(…)` or `call name(…)`, functions inside expressions (calls
  run before the statement, left to right) and recursion (the caller's
  locals are saved on a software stack only for calls that can come back).
  New blocks `repeat` … `until`, `select case` / `case a, b` / `case 1 to 5`
  / `case is > 9` / `case else` / `end select`, `end while`, `exit repeat`,
  `exit proc`, `exit function`. An `include` outside the project folder is a
  clear error. Hover, inlay hints, completion, formatter, folding, go to
  symbol and F1 pages (EN, PL) know the new words; the structured BASIC
  template has an example `src/procs.sbas`. Every 1.x program compiles to the
  same listing.
- VICE comfort: closing the VICE window no longer asks for confirmation
  (`[emulator] confirm_on_exit`); Run reuses a running VICE with the same
  options instead of starting another (`reuse`); the VICE window position and
  size are remembered in `vice-window.json` (`remember_window`); commands
  Toggle VICE Sound (`[emulator] sound`) and Restart Program (reset and run
  the last built program again without a build), in the Build menu and the
  palette, with no default keys.
- Automatic BASIC line numbers: Enter at the end of a numbered BASIC line
  starts the next line with the next number (step 10 by default), takes a
  number that stands alone away, and picks a number inside the gap when the
  next line is close. Works in Vim insert mode, `o` and `O` too. Settings
  `[editor] auto_number` (on by default) and `auto_number_step` (1 to 1000);
  command `edit.autoNumber` (Edit > Auto Line Numbers (BASIC), palette).
- `File > Close Folder` (`file.closeFolder`, also in the command palette and in
  the context menu of the explorer root): closes the open folder and the
  session no longer reopens it on the next start. The folder stays in Open
  Recent and nothing is deleted on disk.

### Changed

- UX polish: the SID panel's register card wraps its lines in a narrow
  window instead of cutting them; the sprite editor's toggles keep two to a
  row at 900 px (also in Polish); the programmer's tools show their choices
  with chevrons instead of `< 16 >` and drop the menu's "…" from their
  title; the raster timeline's frame buttons and the editor tab strip's
  scroll arrows are icons with names; the 6502 preview's `[Refresh]`-style
  labels are buttons; the palette, New Project, Examples, the encyclopedia,
  Tools and Emulators and the other floating windows use the rounded card.
- Contrast: every colour pair the window draws text and icons with is
  checked in every theme (text 4.5:1; icons, focus rings and marks 3:1).
  Pressed buttons, the focus ring on hovered and pressed fills, the dock's
  count badges and the changed register values were adjusted where they
  fell short (Solarized, Gruvbox, Nord and C64 most).
- The documentation images show the new interface.

- Graphics editors: a tool palette with Lucide icons at the left of the
  canvas (drawing tools, flip, rotate, shift; the map tools of a tile/map
  project), a compact bar on top (undo, redo, clipboard, grids, zoom,
  palette) and a properties panel at the right with clearly named colour
  slots (swatch, name and colour), the 16 C64 colours as swatches, the
  options of the kind, the character sheet or sprite list and preview, and
  Live in VICE as its own section. Tooltips name each tool and show its key.
  Steppers (minus, value, plus) for the animation speed, the tile editor's
  characters, tiles, map size, zooms, tag and material; segmented controls
  for modes and views. The animation bar has previous and next frame.
  Every former button is still there; the chrome follows the theme, the C64
  colours never do, and laying the controls out allocates nothing per frame.
- Import dialog: labelled rows (Convert to, Palette, Dither, Fit,
  Background) that wrap in a narrow window, exact C64 swatches, and only the
  file's name in the title.
- SID panel: Tune info, Playback, Voices and Registers in cards; clock, SID
  model and panning as segmented controls; play and pause, stop and the song
  buttons as icons with tooltips; "Length unknown" says why.

- The tutorial and help panels, encyclopedia articles and example
  descriptions use the window's proportional font with comfortable line
  height and wrap by their measured width; code, tables and inline code spans
  stay monospaced, inline code on a subtle background.
- Confirmation dialogs share one look: destructive buttons (Don't Save,
  Delete, Discard) are red and never the default, so Enter takes the safe
  choice. The exception is Replace in Files: its red Replace button is the
  default, so Enter replaces and Esc cancels.

- The buttons of the New Project wizard, Tools and Emulators, the tool
  windows, the record editor of disk images, the tutorial panel, the picture
  import and the Help panel use the shared button component: the main action
  of a dialog is the blue primary button, the others are secondary.
- Messages that name a key (the debug-session hints, "Run on Ultimate does not
  stop", snapshots, Quick Fix, F1 help, the hex view's Export) show the key of
  the keymap in use on this OS instead of a fixed "F5" or "Ctrl+.". A test
  keeps literal key names out of the EN and PL texts.
- The toolbar's pinned build target and the Run on VICE or Ultimate choice are
  remembered per project and come back when it is reopened.
- A menu bar wider than the window (600 px in Polish) moves the titles that do
  not fit into a "More menus" button (`...`) at its right end instead of
  cutting them off.
- The debug dock groups its panels: CPU (with Breakpoints), Memory, Chips,
  Profiling and Time travel, with Lucide icons and count badges (breakpoints
  and watchpoints, watch expressions, snapshots). The selected group's panels and
  the shown panel's actions are the second row; what does not fit goes into
  a "more" menu instead of scroll arrows. A group remembers its last panel
  across sessions. New commands `Debug Panel: <name>` (Debug > Panels, the
  palette) show any panel.
- The registers are cards: hex and decimal, flags as cells, the raster
  position in its own card, values changed since the last stop tinted with
  the theme's Changed colour. In a narrow dock they are the CPU group's
  Registers panel.
- Dock actions are buttons, not bracketed text (`[Go to]`, `[PC]`,
  `[Reset counts]`, `[+ Watch expression]` and so on), and empty panels say
  what to do with the real keys of the keymap (the Snapshots panel named
  Alt+F6 and Alt+F7 whatever the keymap).

- Status bar messages no longer spell out keys ("Shift+F5 stops it",
  "… continues, … steps over"): the toolbar's tooltips and the menus show the keys of
  the keymap in use, also on a Mac.
- The cold-start budget is 400 ms (was 300 ms): the IDE has grown since 1.0
  and cold starts on the reference Mac now measure 320-350 ms.
- Help > Examples shows a screenshot of the running example at the top of the
  right side (made from the examples' own code with
  `go run ./tools/encshots -examples`, 23 small palettized PNGs, 10.5 KB
  embedded). An example without one shows a placeholder with the machine name
  and "no preview" instead of an empty slot.

- TRSE builds no longer need TRSE to have been started as a window: PageZero
  passes its own minimal `trse.ini` (`settings=`, OrgAsm assembler). Checked
  against the real TRSE nightly: errors are no longer shown twice or with the
  "Parse time" text, and an error inside a `.tru` unit points to the unit.
  The real X16 templates were checked in x16emu r49.

- One button look everywhere (find bar, debug toolbar, dock, SID panel, Git
  panel, settings, dialogs, examples, encyclopedia, graphics editors):
  rounded, with hover, pressed, focused and disabled states. Dialogs and
  menus are rounded cards.
- Menu check marks are a check in a column of their own, so titles do not
  move; close buttons are an x icon that lights up under the pointer; the
  dock's and the tutorial's `[x]` boxes are real check boxes.
- Secondary text and comments are brighter in the dark theme, for contrast.
- Debug toolbar: while a debug session is active a row between the editor
  and the dock has Continue/Pause, Stop, Step Into, Step Over, Step Out, Run
  to Cursor, the reverse group (Step Back, Step Back Over, Run Back) when
  rewind is on, the target (Computer / Drive 8) when drive debugging is
  possible, the state and a button for the dock. Tooltips name each command
  with its key; buttons that cannot act are dimmed; a narrow window shows
  only the icons.
- Drive debugging follows the program: a stop in drive code opens the drive
  line, the registers are titled "Drive 8 — 1541 CPU", and the editor marks
  both positions (the drive's line in teal, the computer's with a hollow
  arrow). The target buttons moved from the Registers panel to the toolbar,
  and a switch moves the source highlight at once.
- The dock's buttons (profiler, timeline, coverage, VIC lines) are boxes in
  the style of the other buttons instead of `[bracketed]` text.

- Hot Reload is replaced by Apply Changes to Running Program, on the same
  key (Alt+F5); Hot Reload and Jump is now Apply Changes and Jump, in the
  Build menu. An unsafe change is no longer restarted by itself: it is
  refused with the reason and Restart Program is offered. The old command IDs
  (`debug.hotReload`, `debug.hotReloadJump`) still work in `keymap.toml`, the
  Vim configuration and tutorials. A packed PRG is no longer patched (the
  bytes in memory are the unpacked program).

- Help > Tutorials: a step that asks for typed code waits for all of the
  solution and for Enter at the end of its last line, instead of passing on
  its first words. The goal line says so.
- Help > Tutorials: the folder for the tutorial project is picked in the
  native folder window instead of typed. An empty folder is used as it is; a
  folder with files gets the subfolder `pagezero-tutorial-<id>`. Without a
  native window the text prompt stays.

- Every GitHub release's notes now end with an "Installing" section: how to
  start the unsigned macOS app (Open Anyway, `xattr`), the Windows SmartScreen
  steps, Linux `.deb` and `.tar.gz` commands and how to check `SHA256SUMS`.
  The macOS text is shared with the README in the disk image. New release
  tool flag `-update-notes` rewrites the notes of a published release.

### Fixed

- Reduce motion "like the system" now follows the Linux setting too: GNOME's
  `enable-animations` (asked once, in the background, never delaying the
  start) or `gtk-enable-animations` in GTK's `settings.ini`.
- SID panel: text that does not fit its cell or the panel ends in an
  ellipsis instead of being cut off.
- Game tests: `Build > Record Game Test` on a project that had not been built
  did nothing visible; it now builds the project first, as Run does, and
  starts recording when the build succeeded (a failed build, a project that
  is not a C64 one or one without a PRG output say so in the status bar). A
  running emulator of the IDE is stopped for the recording.
- Game tests: the VICE window of a recording stayed black for about ten
  seconds and the game then ran at about 13 frames a second. VICE ran with
  the sound on, and every monitor stop (one or two a frame) suspended and
  resumed the sound device, about 38 ms each on macOS. Game tests now always
  run VICE without sound; the boot runs in warp and the recording is paced to
  the machine's real speed (50 Hz PAL, 60 Hz NTSC).
- The "Random numbers from the SID" example showed one dot under VICE with
  the dummy sound device: VICE calculates the SID only when it plays its
  sound, so `$d41b` stayed at one value. The example now mixes the noise with
  CIA 1's timer A (`eor $dc04`), which works there and on real hardware; the
  README says why. It has a screenshot again.
- COMAL 80: lower-case names were garbled by the cartridge (`count` arrived
  as `runnt` and the next use was an ILLEGAL CHARACTER). The build now writes
  the source as the cartridge keeps it: names and keywords in capitals, the
  letters of strings and comments swapped to PETSCII case, so a string shows
  as it was written. The "COMAL 80: multiplication tables" example works with
  the real cartridge (it clears the screen and prints with `;`).
- The buttons of the VIC lines tab (Capture, Cancel, Clear, Only writes,
  Copy) no longer run into each other: the dock's buttons are drawn as boxes
  as wide as their labels really are (the monospaced glyphs are not a whole
  number of pixels wide, so placing them by character columns drifted), and
  in a narrow dock the row wraps.
- The status bar of a stop in drive code showed the computer's PC next to
  the drive's source line; it now names the drive and shows its PC.
- MEGA65: programs at `$0801` did not start in a fresh Xemu with the
  Open-ROMs: the MEGA65's onboarding utility waited for a key. They now
  start in about 1 s (see Added). The Open-ROMs had always reached READY;
  the earlier hang at `$5670` was their editor waiting for a key.
- MEGA65 debugger: a breakpoint set before the program was loaded counted
  any code at the program's start address (the onboarding utility runs at
  `$080D`) as the program, and then stopped one instruction late without
  its patch; it now waits until memory holds the program. A breakpoint on
  the instruction right after the start was skipped on the first pass; it
  now stops there, before the instruction runs.

- zpasm: `top = $10` and a `top:` label gave "syntax error" because a column-0
  mnemonic was always an instruction. Any mnemonic can now be assigned
  (`top = $10`, `and = 1`), and one with no operand-less form (`top`, `lda`)
  alone on a line is a label. Mnemonics that need no operand (`rts`, `inx`)
  in column 0 stay instructions. In 64tass mode `pi`, `true` and `false` are
  built-in constants, and defining them now says "'X' is a reserved word and
  cannot be a symbol name" instead of being silently ignored.
- Help > Tutorials: pressing Next on the last step closed the app (a nil
  pointer in the button row of the panel). The panel now finishes normally.
- A crash leaves its Go stack in `crash.log` in the PageZero folder (it is
  removed at a normal exit when empty), since an app started from the Finder
  has no stderr.
- VIC-20 projects: F1, the hover and the context menu "Memory cell" now use
  the VIC-20's own documentation (zero page, page 2 and 3, the VIC, both
  VIAs, the colour RAM, the KERNAL jump table; English and Polish) instead of
  the C64's, and the BASIC scan knows the VIC-20's program area.
- The hover of a number names the colour in the palette of the project's
  machine: the VIC-20's 16 colours (8 usable for characters), the Plus/4's
  TED hue and luminance, the C64's names for the C64 and the C128, in
  English and Polish.
- The settings dialog showed `vice_vic20`, `vice_plus4` and `vice_c128`; the
  rows now read "VICE (VIC-20)" and so on.
- The manual's project example lists every machine and its section.

## [1.2.0] - 2026-12-08

Second update after 1.0.0. It adds tile/map projects (live edit in VICE,
exports for six assemblers and C, picture import), VIC-20 projects, 6502 unit
tests without VICE, soft word wrap, user scripts in Lua, more Git panel
actions, more cartridge types, Ultimate checks and accessibility semantics.

Install: the same packages and first-start steps as 1.1.0 (see below and
`MANUAL.md`).

### Added

- Tile/map projects: live edit in VICE (the characters go to a chosen
  address, default the `<out>_chars` label of the `[[tiles]]` entry or
  $2000, changed bytes only; the colour of each character goes to colour
  RAM plus the character number only if switched on; the map is not sent);
  picture import (the import dialog has `Tiles` and `Tiles MC`: the picture
  is converted, cut into characters and tiles of the project's size with
  duplicates kept once, one undo step, counts shown, warning over 256
  characters); a `Tile size` field that regroups the tiles (2x2 to 1x1 by
  splitting, 1x1 to 2x2 by grouping, refused when the map does not divide,
  asks first, one undo step).
- Tile exports: `[[tiles]]` entries in `pagezero.toml` (`file`, `out`, `map`
  rows or columns, `tiles` interleaved or planar, `include`) export a CharPad
  project to raw parts (now also `_tilecolours.bin` and `_tiletags.bin`) and to
  a generated include file with labels and constants for ACME/zpasm, 64tass,
  KickAssembler, ca65 or DASM, or a C header for cc65 and oscar64. The tile
  editor's export dialog sets the options and writes the entry; a build writes
  the files again, in-process and atomically, when the `.ctm` is newer; F4 on a
  `!binary` of a generated part opens its `.ctm`.
- Tile/map editor: the New Tile/Map Project question has preset buttons
  (1x1, 2x1, 1x2, 2x2, 4x4, custom size) and a Charset project preset (no
  tiles, multicolour, colour per character) for editing a charset with hires
  or multicolour per character. A scrollable tile sheet with click and
  Shift+click range selection; copy, paste, duplicate, flip and rotate of tiles
  (each one undo step; an option also turns the characters, reusing identical
  ones and respecting the character limit); map keys (arrows or hjkl, Shift
  for a screen, Home/End, `[` `]` tiles, `,` `.` characters), a 40x25 or 38x24
  screen frame, and a typed map size.
- Tile/map editor: use counts (unused characters and tiles are dimmed, the
  info lines say "used Nx", a summary line shows chars and tiles in use and
  the size of the `.bin` exports) and **Optimise**: it removes unused
  characters and tiles and merges duplicates (same image, and the same
  attribute under the colour per character; same cells, and the same colour
  per tile or per cell colour, and the same tag), renumbers the map, tells
  "N chars, M tiles removed, X bytes saved" and warns when more than 256
  characters (64 in ECM) remain. The first press asks what would change, the
  second does it as one undo step.
- Tile/map editor: the undo history keeps only the parts that changed (adding
  a character no longer copies the map) and is capped at 32 MB, dropping the
  oldest steps, so a huge map cannot grow memory without bound. Painting the
  map repaints only the changed cells, and the character sheet, tile and tile
  sheet are drawn again only when their data changed (one cell on a 1920x1080
  view takes about 5 microseconds).
- A raw charset `.bin` of N x 8 bytes (1 to 256 characters) opens in the
  charset editor and is saved with the same size.
- Vim mode on Windows and Linux: Find, Toggle Explorer, Go to File, Go to
  Line (and Undo) had no key there, because Ctrl+Shift+letter runs another
  command. They now have Alt+letter (Alt+F, Alt+B, Alt+P, Alt+G), or
  Alt+Shift+letter when Alt+letter is another command's (Undo is on
  Alt+Shift+Z, because Alt+Z is Word Wrap), shown in the menus. macOS is
  unchanged.
- `ide_keys` in `vim.toml` (`ide_keys = ["ctrl+p", "ctrl+f"]`) hands Ctrl keys
  to the IDE instead of Vim, in every mode. Bad entries are reported in the
  status bar.
- 6502 unit tests without VICE (`Build > Run 6502 Tests`, Ctrl+Shift+T, Cmd+U
  on a Mac). Write a test as a comment next to a routine, for example
  `; @test "adds" call add16 a=$10 mem[$fb]=$01,$02 expect a=$30 c=0 cycles<=40`;
  the IDE assembles the program, runs the routine on its own 6502 core and
  lists each test in the Problems panel with the expected and actual values
  and the cycles. Endless loops stop at a cycle limit; BRK, JAM and jumps into
  empty memory are reported. With VICE set up, tests may call the KERNAL and
  BASIC ROMs; without it such a test is marked "needs the ROMs". Works for
  every assembler: projects the built-in assembler cannot read are tested on
  their last build. See section 10.1 of the manual.
- Soft word wrap in the editor: `View > Word Wrap` (Alt+Z, Cmd+Alt+Z on a
  Mac), per tab and kept in the session. Text and Markdown files wrap by
  default, code scrolls sideways as before (`[editor] word_wrap`). Arrows,
  Home and End, the mouse, selections, multiple carets, folds, the gutter,
  find, diagnostics and the Vim mode (`gj`, `gk`) follow the screen rows.
- Heat map: an opt-in exact write count for a range you choose (at most 64
  bytes). VICE counts every store to the range with non-stopping watchpoints,
  one per byte, instead of the sampled CPU history. It slows the emulation, so
  the watchpoints exist only while the layer is on and the tab is shown, and
  are removed when you switch it off, leave the tab, stop the session or the
  emulator ends. Sampling stays the default and is unchanged.
- Ultimate: the password is kept in the macOS Keychain or the Windows
  Credential Manager instead of the settings file; a password written in
  `ultimate.password` is moved there once and removed from the file. Linux has
  no keychain support and keeps it in the file (the status line says so).
- Ultimate: `Build > Check Ultimate (Reset and Run)` (`ultimate.check`) resets
  the machine, runs a tiny test program and confirms through the API that it
  ran. Tested against a fake server only, not on a real device.
- VIC-20 projects: `machine = "vic20"` builds for the VIC-20 and runs and
  debugs in VICE's `xvic` (setting `vice.vic20`, found like `x64sc`). The new
  project key `expansion` (`none`, `3k`, `8k`, `16k`, `24k`, `32k`) selects
  the RAM expansion; PageZero passes it to `xvic -memory` and knows where
  BASIC, the screen and the colour RAM are for each one.
- The memory map, the I/O panel, the hover and the heat map know the VIC-20:
  its ROM, I/O and empty areas per expansion, the VIC (6560/6561) and the two
  6522 VIAs with their registers and bits, and its PAL and NTSC timing.
- A `VIC-20 machine code (hello)` template; the New project dialog asks for
  the RAM expansion and writes the load address, the `SYS` line and the
  screen addresses for it.
- In a VIC-20 project, what only a C64 has is off: the SID panel, the
  graphics editors (also from the explorer or a drop) and the picture
  import, tile exports, the Ultimate (Run and Check), the debugger's screen,
  SID and graphics tabs, C, Prog8, MOSpeed, ca65, packing, cartridges, BASIC
  extensions and tunes; 6502 tests run without the C64 ROMs. BASIC debugging
  and run time watches stay C64 only for now.
- Git panel: cherry-pick and revert of a commit chosen in the History tab
  (the Branches tab can show the history of another branch), with conflicts
  handled by the existing continue and abort.
- Git panel: add a submodule (https, ssh, `git@host:path` or `file:///`
  address, folder inside the project) and remove one (deinit, `git rm` and
  the `.git/modules` entry), both after a confirmation.
- Cartridge targets: the types `dinamic` (128K), `funplay` (128K) and `gmod2`
  (512K), byte for byte as `cartconv` writes them.
- EasyFlash: `eapi = "path"` places your own EasyFlash API image at `$B800` of
  bank 0 after checking its size and `eapi` signature. PageZero still does not
  ship it.
- Accessibility semantics (audit item X19): roles, names, selected and
  enabled state for menus and menu items, tabs, the project tree, the find
  bar, dialogs (buttons, fields), the dock tabs, the panels, the status bar
  and the editor. Names are translated (English and Polish). Gio hands them
  to the OS only on Android, so no desktop screen reader reads them yet; see
  the manual, section 20.1. Nothing changes on screen.
- User scripts in Lua (gopher-lua, Lua 5.1): `.lua` files in the `scripts`
  folder of your config folder and of the project add commands to the command
  palette and to `Tools > Scripts`. A script can read and replace the text and
  the selection, insert text, show a status message, read project files and
  list the symbols of a file. Scripts run in a sandbox with no `os`, `io` or
  module loading, so they cannot start programs or write files; project
  scripts load only from a trusted folder. A run has a time and memory limit,
  never blocks the window, and its change is one undo step. Errors and `print`
  output go to the Problems panel with the file and line. See manual section
  14c.

### Changed

- Windows and Linux keys the desktop takes: Add Caret Above and Below are
  Alt+Up and Alt+Down (Ctrl+Alt+Up and Down switch workspaces on GNOME and
  KDE), and Format in the JetBrains keymap is Alt+Shift+F, as in the VS Code
  keymap (Ctrl+Alt+L locks the screen on Ubuntu and Xfce and is AltGr+L on
  Windows). macOS is unchanged.
- Import as NUFLI chooses the layers of the mode line by line, like the other
  FLI modes: the ink and paper of each 8x2 cell, the colour of each underlay
  sprite for every pair of lines and the colours of the sprites over the bug
  cells, then each sprite and bitmap bit. It no longer converts as a hires
  bitmap first; the preview and the error are those of the picture as it
  renders.
- Sample harness: `PAGEZERO_GFX_SAMPLES` now also reads CharPad `.ctm` files
  (versions 1-7 must write back byte for byte; versions 8 and 9 are logged).
  CharPad Pro versions 8 and 9 are still refused: no layout is documented.
- With both the assembler columns of the gutter and the 6502 panel on, an
  edit of an assembler file is assembled once instead of twice: the second
  of them takes the result of the first when it would read exactly the same
  sources with the same options. What both show is unchanged.

### Fixed

- macOS: entering and leaving full screen shows the window at its new size
  right away. Before, the stretched picture of the old size stayed for more
  than a second: the frame drawn at the start of the transition took the
  second of the two Metal drawables, and the frame at the new size waited one
  second for a free one (vendored Gio, `pagezero-macos-fullscreen.patch`).
- The 6502 panel assembles with the defines of the project's default profile,
  as the gutter columns and the build do. Before, a symbol defined only there
  was reported as not defined in the panel.

## [1.1.0] - 2026-12-08

First update after 1.0.0. It adds a tutorial that walks you through a whole
first project (a sprite, a tune and the debugger), a native macOS menu bar with
Cmd keys, questions about unsaved files when you close the window or quit,
drag and drop of more than tunes, key repeat on a Mac, a guard against
indexing the home folder, Polish menus and a documentation review.

Install: macOS has a universal `.dmg`; Windows has a zip and a per-user
`setup.exe` for amd64 and arm64; Linux has a `tar.gz`, a `.deb` and an AppImage
for amd64 and arm64. VICE is installed separately (PageZero never ships ROMs).
The macOS build is ad-hoc signed and not notarized, so allow the first start by
hand: try to open the app once, then open System Settings > Privacy & Security
and click `Open Anyway`; or run
`xattr -dr com.apple.quarantine /Applications/PageZero.app`. The Windows files
are not signed, so SmartScreen may ask: click `More info`, then `Run anyway`.
The full steps are in `MANUAL.md` (in every package) and `docs/manual.md`.

### Added

- Tutorial "Your first project: a sprite, a tune and the debugger" (Help >
  Tutorials, first in the list, English and Polish). It builds a whole small
  project with the built-in assembler, so only VICE is needed: draw a sprite
  in the graphics editor (F4 on a `!binary` line), include it at an aligned
  address and set the sprite pointer, play an original tune from a raster
  interrupt (the player ships in the project; a note on using your own `.sid`
  with Insert Player Code), run in VICE, debug with a breakpoint in the
  interrupt, look at the sprite registers in the I/O tab, step, change a pixel
  live in VICE and export the project as a `.pzproj` package.
- New tutorial goals, all checked by the IDE: a text in a named project file,
  a project file with drawn (non-zero) bytes, a breakpoint set, a step taken,
  a debug dock tab shown, a package exported, and a byte of the running
  machine that changes. A tutorial can add its own files to the project.
- The scaffold comments of the tutorial projects follow the language of the
  interface.
- Tutorial key names come from the active keymap and the operating system
  (`{key:command}` placeholders), so a Mac reader sees Cmd keys.
- `tools/smoke`: a Linux window smoke harness (and the `-smoke-report` flag)
  for checking a build on a real display, with a Windows script and a
  checklist.

### Changed

- On macOS the menus are in the system menu bar at the top of the screen,
  with the keys drawn as ⌘, ⌥, ⇧ and ⌃; the window no longer has a menu bar
  of its own. About PageZero, Settings… (Cmd+,) and Quit PageZero (Cmd+Q) are
  in the PageZero menu with Services, Hide, Hide Others and Show All; a
  Window menu has Minimize, Zoom, Full Screen and Bring All to Front; the
  Help menu has the macOS search field. Keys work as before: the window's
  keymap handles them, so the Vim and PETSCII keyboard modes and the
  editor's own keys are unchanged. Windows and Linux are unchanged.
- Dropping onto the window from Finder, Explorer or a Linux file manager
  opens more than `.sid` tunes: a text or source file opens in a tab (as
  File > Open, also from outside the project), a folder opens as the project
  (after the question about unsaved files), and a PNG, JPEG or GIF opens the
  picture import with it. Several files open one by one; one folder and one
  picture per drop, the status bar names the rest.
- Closing the window (the close button, Alt+F4) asks about unsaved files
  like File > Exit and Cmd+Q; Cancel keeps the window open. Before, the
  window closed without asking and unsaved changes were lost.
- The Polish interface translates the Build and Debug menus, the Git buttons
  and leftover English strings; accepted loanwords (sprite, rebase, stash,
  ADSR and so on) stay in English.
- VICE starts with `-raminitrandomchance 0`, so the run time watch snapshot
  stays valid.
- Tests run with isolated user folders (HOME, XDG, APPDATA), so the real
  settings never leak in; the soak tests run ten cycles under `-race`.
- The no-project RAM budget is 75 MB (the native macOS menu bar costs about
  5 MB).

### Fixed

- On Windows and Linux in the Vim mode the menus, the palette and the tutorial
  messages showed Ctrl+letter keys that Vim takes (Ctrl+F for Find, Ctrl+G for
  Go to Line). They now show the key that works (Ctrl+Shift+letter) or no key
  when the command has none there. The menu key test now plays Windows and
  Linux on a Mac too.
- The question about several unsaved files said "1 files have unsaved
  changes" for a single file; one file now has its own wording (English and
  Polish).

- Cmd+Q on a Mac quit at once: unsaved files were lost without a question
  and VICE was not stopped. Quitting (Cmd+Q, Quit in the Dock, logout,
  restart) now asks about unsaved files like File > Exit and ends through the
  normal exit; Cancel keeps PageZero open.
- Dropping files from the Finder onto the window could hang PageZero on a
  Mac (the drop woke the window on AppKit's main thread, where Gio's
  wakeup takes a lock it already holds). The wakeup now runs on its own
  goroutine on every system.
- Opening a single file from your home folder (`pagezero ~/file.asm`) no
  longer walks the whole home folder on the first keystroke, which made macOS
  ask for access to Photos, Music and other folders. Go to File, Go to Symbol,
  Find in Files and the picture list of the graphics import now refuse a home
  folder, a folder above it and a disk or drive root, and show "This folder is
  too large to index: open a project folder". They also never enter the macOS
  privacy-protected folders (Library, Music, Pictures, Movies, Desktop,
  Documents, Downloads, Applications, iCloud Drive, /Volumes) from outside, and
  stop at 10,000 folders or 16 levels deep, saying "Index truncated" when a
  limit cut the list.
- macOS: a held letter did not repeat, so holding `h`, `j`, `k` or `l` in Vim
  mode moved the cursor once. The press-and-hold input method swallowed the
  repeats; PageZero now types them itself (a patch of the bundled Gio, see
  `third_party/gioui.org/PAGEZERO.md`). The accent popup of a held letter is
  no longer shown: type accented letters with the Option keys or dead keys.
- The assembler tutorial's raster interrupt did not fire in VICE: the program
  never wrote `$D011`, so raster line bit 8 could stay set and line 100 never
  came (the first interrupt only ran because of a pending flag). The set-up
  now writes `$1b` to `$D011` (English and Polish text), the first handler
  counts frames in `$C000`, and the real-VICE test fails when the interrupt
  fires only once.
- Menus follow the pointer on the next frame. A frame used to paint a row
  before it handled the pointer entering a later row, and then waited for
  the next input, so moving down a menu left several rows highlighted. Leaving
  a row (onto a separator, a greyed out row or out of the menu) now clears it,
  and the arrow keys and the pointer share one highlight. The menu bar shows
  the arrow keys' title in the same frame.
- Moving the pointer along the menu bar with a menu open switches menus at
  once, also when the open menu (View, Debug, Git) is taller than the window:
  such a menu used to be moved up over the bar and swallowed the pointer
  there. Long menus now stay below the bar and scroll.
- Build and Run had no working key on a Mac: the menu showed Ctrl+F5, which
  macOS takes for itself ("Move focus to the window toolbar"), with or without
  the Vim mode. On macOS the keymaps now use Cmd and no Control key except
  Ctrl+Tab: Build and Run is Cmd+R, Start Debugging Cmd+Shift+R (F5 still
  works), Stop Cmd+Alt+. (Shift+F5 still works), Run to Cursor Cmd+F10, Go to
  Line Cmd+L, Go to Address Cmd+Alt+G, Go to BASIC Line Cmd+Alt+J, the Git
  panel Cmd+9, Add Caret Above and Below Cmd+Alt+Up and Down, and Find Next and
  Previous show Cmd+G and Cmd+Shift+G. The JetBrains keymap follows IntelliJ's
  macOS keymap (Cmd+F9 build, Cmd+F2 stop, Cmd+F8 breakpoint, Cmd+W close tab,
  Cmd+Shift+F10 context menu, Cmd+D add next occurrence). Windows and Linux are
  unchanged. The messages that name the run keys take them from the keymap.
- Stepping and navigation on a Mac no longer depend on F-keys, which need Fn on
  a laptop and which macOS may take (F11 is Show Desktop; upgraded Macs can
  keep F10 and F12 for Expose and Dashboard). Both keymaps show Step Over
  Cmd+Alt+O, Step Into Cmd+Alt+I, Step Out Cmd+Alt+U, Find References
  Cmd+Alt+E and Show Context Menu Cmd+Alt+K; the VS Code keymap has Go to
  Definition on Cmd+Alt+B. The F-keys still work as second keys. In the
  JetBrains keymap on a Mac, Build and Run is Cmd+R and Start Debugging
  Cmd+Shift+R as in the VS Code one, Resume is Cmd+Alt+R (IntelliJ's), Stop
  Cmd+Alt+., Replace Cmd+Alt+F, Replace in Files Cmd+Alt+Shift+F, and the menu
  bar Option+F10. The debugger's status line names the keys of the keymap.
- An Option shortcut on a Mac (Option+Shift+F, Format) no longer also types
  its character ("Ï") into the editor.
- The manual said Alt or F10 focuses the menu bar; it is a tap of Alt or
  Alt+F10 on Windows and Linux (F10 in the JetBrains keymap) and Option+F10 on
  a Mac.

## [1.0.0] - 2026-12-07

First stable release: a standalone IDE for the Commodore 64 in one native
program for macOS, Windows and Linux. It builds on 0.3.0 (foundation,
debugger and graphics) with the language, SID and hardware work of phases F3
and F4. A user manual (`docs/manual.md`, `MANUAL.md` in every package) is new.

Install: macOS has a universal `.dmg`; Windows has a zip and a per-user
`setup.exe` for amd64 and arm64; Linux has a `tar.gz`, a `.deb` and an AppImage
for amd64 and arm64. VICE is installed separately (PageZero never ships ROMs).
The macOS build is ad-hoc signed and not notarized, so allow the first start by
hand: try to open the app once, then open System Settings > Privacy & Security
and click `Open Anyway`; or run
`xattr -dr com.apple.quarantine /Applications/PageZero.app`. The Windows files
are not signed, so SmartScreen may ask: click `More info`, then `Run anyway`.
The full steps are in `MANUAL.md` (in every package) and `docs/manual.md`.

### Added

- The code editor scrolls sideways: trackpad swipe and Shift+wheel, and a
  drag-selection past the left or right edge keeps scrolling. The caret is kept
  in view with a margin, the gutter stays fixed, and every split view has its
  own offset. A drag past the top or bottom edge scrolls too.
- The session remembers the first visible line and column of each text tab.
- Only the visible columns of a long line are shaped, so a 1 MB single-line
  file draws as fast as any other.
- Graphics, disk image and hex tabs follow a rename or move of their file
  or parent folder in the explorer (they used to keep the old path).
- The tab strip of an editor group scrolls when the tabs do not fit: mouse
  wheel or sideways swipe, arrows at both ends, and the shown tab is kept in
  view (switch, open, Ctrl+Tab).
- Setting `[debug] error_help` and a row "Help on run errors" in `File >
  Settings`: whether the help panel opens when a program stops with a run
  time error (on by default).
- Vim mode: the filter `!` and `:{range}!cmd` (with a time limit, capped and
  checked output, one undo step, `.` repeat), `gq` and `gw` (format to
  `textwidth`, comment leaders), `zf`, `zF`, `zd`, `zE` and `:fold` (folds
  made by hand), and the option `textwidth`.
- Project package: `File > Export Project Package` / `Import Project Package`
  (`.pzproj`, a zip with a manifest of sizes and SHA-256; validated import).
- Portability check with quick fixes in the Problems panel (Ctrl+. or Cmd+.),
  run before an export and on demand.
- `File > Settings` dialog: tool paths with Detect, VICE options, language.
- Files dropped from the file manager onto the window (macOS NSView, Windows
  `WM_DROPFILES`, X11 XDND, Wayland data device); a `.sid` is added to the project. Idle, the drop targets sleep in poll and cause no wakeups.
- Disk tab: create and delete 1581 partitions (and edit inside them), create
  REL files, record editor.
- Gio is vendored (`third_party/gioui.org`, v0.10.3) with a fix that keeps drag
  offers on Wayland, so drags are no longer cancelled by wlroots compositors.
- The packer uses the `tools.exomizer` key of the settings dialog.
- `.d81` partitions can be created, written and deleted, and REL files created,
  read and written, in the disk library (`internal/disk`).
- F1 opens a reference page for BASIC V2 keywords (token, abbreviation,
  example, common errors), every 6502 opcode including undocumented ones
  (modes, bytes, cycles, flags, pitfalls), the directives of ACME, 64tass,
  KickAssembler, ca65 and DASM, and the basics of oscar64 and Prog8, in English
  and Polish. **Insert example** pastes the example at the caret in the dialect
  of the file.
- A hint strip under the editor with the next step (project, code, build, run,
  debug) and hints after the first build error, a run time error, a raster
  interrupt without acknowledge and a slow loop; each can be hidden or hidden
  for good, and `[guide] enabled` (Help > Show Hints) turns it off.
- Interactive tutorials in a side panel (BASIC: hello, colours, loops, sprite;
  assembler: border flash, raster bar, sprite, debugger). Goals are checked
  automatically, including a memory value read from the running VICE; the
  project is made in a new or empty folder.
- Help pages for the words of Simons' BASIC and TSB (also `$`, `%` and `@`);
  F1 on `* =` opens the origin page; hovering a directive shows its page.
- DASM directives in completion.
- Opt-in tests against the real tools (`PAGEZERO_REAL_TOOLS=1`: every help
  example is assembled or compiled) and against a real VICE
  (`PAGEZERO_VICE_TESTS=1`: BASIC abbreviations, both tutorials end to end,
  reads during the boot).
- Budget bench: RAM with a 50-file project open (budget 120 MB, new
  `-bench-project` app mode, `-project-runs`) and the size of each release
  package against 25 MB (`-packages`; formats not built are skipped).

**Disk images (F5)**

- `.d71` and `.d81` images next to `.d64`: creation, in-place editing of the
  directory (rename, delete, reorder, separators), file import and export, BAM
  with block owners, `.d81` partitions listed and read, optional error bytes.
- `.t64` and `.tap` read-only readers (broken `.t64` headers tolerated; KERNAL
  files of a `.tap` decoded, other blocks listed as unknown).
- Disk targets write `.d71` and `.d81` by the extension of `output`; new key
  `error_info`.
- Disk tab for `.d64`, `.d71`, `.d81`, `.t64` and `.tap`: directory editor
  (PETSCII names with `{$xx}`, type, lock, reorder, separators, delete,
  import, export, disk name and ID), BAM view, undo and redo, atomic Save,
  read-only tapes and partitions; part of the session and of the unsaved
  prompts.
- The explorer shows an image as a folder with its entries; export, import,
  rename and delete from the context menu and by dragging between images and
  project folders.
- Import takes several files (one undo step); the explorer selects several
  rows and drags them as a batch; a split shows an image in both groups.
- The extension loader (`ReadLoader`) reads `.d71` and `.d81` as well.
- Damaged images (loops, bad links, cross-links) are reported, never hang;
  fuzz targets and opt-in comparisons with `c1541`.

**BASIC 3.5 and 7.0 as dialects**

- `#dialect basic35` (C16/Plus/4) and `#dialect basic7` (C128): own token
  tables with the two byte `$CE` and `$FE` tokens of 7.0, abbreviations in ROM
  order (in 7.0 `pO` is POT), tokenizer and detokenizer, the load addresses
  `$1001` and `$1C01`, colours, hover, completion and F1 pages in English and
  Polish. Checked against xplus4 and x128 and against petcat. They are syntax
  for porting: a build writes the program, Run says a C64 does not run it.
  The target key `basic_start` (`0x4001` for a 7.0 program saved after GRAPHIC)
  sets the first line address; structured BASIC refuses these dialects. In a
  plain V2 program the lint names the machine of such a word and hints at the
  V2 way (SCNCLR has a quick fix).

**BASIC assistant**

- Checks BASIC, the dialects and structured BASIC while typing: name
  collisions, keywords in names, FOR/NEXT, GOSUB/RETURN and program flow,
  DIM and arrays, DEF FN, jump targets, values out of range, READ against
  DATA, type mismatch. Each finding has a reason and, where it can, a quick
  fix (Mod+. or the gutter lightbulb, one undo step).
- Builds list the same findings as warnings or info, once with the live
  ones, grouped in the Problems panel; choosing one explains it with the
  keyword help and the memory cell's documentation.
- Run time errors of every BASIC run are caught through the VICE monitor
  and shown at the source line with the reason, the variables and a fix
  that can run the program again. `[debug] basic_error_stop` keeps VICE
  stopped at the error.

**Machine code assistant**

- Checks assembler (ACME, KickAssembler, ca65, DASM, 64tass) and C while
  typing: branches out of range, zero page and absolute mistakes, 16-bit
  immediates, missing `#`, writes to read-only registers and ROM,
  subroutines without `rts`, stack imbalance, duplicate and undefined labels,
  unreachable code, interrupt handlers without save, acknowledge or `rti`,
  self-modifying code, segments over BASIC, I/O and the KERNAL, undocumented
  opcodes; and in C pointers to I/O without `volatile`, large locals and
  `int` loop counters. Quick fixes where the fix is clear; grouped in the
  Problems panel.
- Run time errors of every plain assembler or C run are caught through the
  VICE monitor: JAM, BRK, stack overflow and underflow, jumps and returns
  into unloaded memory, and execution in I/O space. They are shown at the
  source line with the registers and the stack, and a fix that can run the
  program again. Stack errors show the instruction that caused them and jumps
  into nowhere the instruction that jumped (VICE CPU history).
- Assembler targets are checked as a whole (names and CPU directives of all
  files); builds list the findings too.
**Graphics editors (F5)**

- Tile/map editor for CharPad `.ctm` projects (versions 1-7): character
  pixels, tiles, map, colours by the colouring method, map resize, version
  choice with the reason a version cannot hold the project, `.bin` exports.
- FLI, AFLI, IFLI and NUFLI in the editor: all editor file formats (also
  packed), new pictures, frame A and B, blend and flicker preview, the bug
  columns shown, the editor view or machine view of lines 197-199.
- Tile editor: tile names, tags and materials, rectangle fill, flood fill,
  copy and paste of map areas, zoom of sheet, tile and map.
- Convert FLI/NUFLI Mode: a picture opens in AFLI, FLI, IFLI or NUFLI in a new
  tab; cells that do not fit are left empty and marked. Import as AFLI,
  FLI or IFLI picks the colours of every line within the mode's limits (the
  best colour RAM colour per cell, the best two screen colours per line, the
  background by search; IFLI chooses both frames so that the blend matches);
  NUFLI import still converts as a hires bitmap first. FLI Designer 2 and
  Hires FLI (`.hfc`, `.hfd`) files open and save.
- FLI and NUFLI drawing goes through the model's Paint: the fewest changes,
  one undo step, a hover preview and the rule that refused a pixel.
- Edit Data in Source opens `.ctm`, FLI and NUFLI files as their own pictures;
  unsaved new pictures are asked about on close and exit.
- Runnable `.prg` export for every graphics kind (bitmaps, charsets, text
  screens including ECM, sprites, tile maps, FLI, NUFLI) and text screens as C
  source.
- Sprite multiplexer panel: sprites per raster line, lines over 8 and CPU
  cycles left per line (PAL and NTSC), click a line to highlight its sprites.
- The same graphics asset (or file) can be open in two groups of the split view,
  each with its own view state and input over one shared model; drag a tab onto
  another group.

**Navigation**

- Go to Address (`$c000`, any notation of the memory documentation, a label)
  jumps to the source line that produced the address; Go to BASIC Line. The
  debugger and memory view address prompts share the same resolver (they now
  read `%` binary numbers, `&H` and expressions too).
- Go to Symbol in Project (Ctrl+T): labels, constants, macros, functions, BASIC
  line numbers, C functions and Prog8 blocks and subs, built lazily in the
  background and updated on save.
- Go to definition, find references and completion across the project for
  assembler, structured BASIC, C and Prog8, following includes inside the
  project folder.
- Inlay hints (label addresses, constant values, data sizes, BASIC short names,
  POKE colours), toggled in the View menu.
- Gutter address columns for KickAssembler, ca65 and DASM targets and for C and
  Prog8 files, from the address map of the last build; a DASM listing and symbol
  loader.

**Languages (F3)**

- Built-in 6502 assembler zpasm (ACME and 64tass syntax): `.prg` and `.bin`
  output, VICE labels, a debug file, illegal opcodes.
- C with cc65, oscar64 and llvm-mos, and Prog8 with prog8c; KickAssembler and
  prog8c checked with the real tools. Breakpoints and stepping by source line,
  C globals in the Variables tab.
- clangd for C completion, hover and live diagnostics, a cc65 check on save,
  and an index of the cc65 headers.
- Trusted folders (`[trust] folders`, File > Trust Project Folder): compilers
  that run project code start without asking only there.
- 6502 panel for assembler, BASIC, structured BASIC, C and Prog8: cycles, bytes,
  raster budget, compiler comparison, optimisation level, cc65 runtime help.
- Git change markers in the gutter and Compare with HEAD.
- Git panel (Git menu, Ctrl+Shift+G, also on a Mac): status with ahead/behind, staged,
  unstaged, untracked and conflicted files, stage, unstage and discard, diffs,
  commit and amend, pull (fast-forward only by default, `[git] pull` for
  rebase or merge), push with set-upstream, fetch with cancel, branches
  (create, switch, delete, merge, rebase onto a branch), history with the diff
  of a commit, tags, stash, submodules (list, init and update, recursive),
  staging, unstaging and discarding of single hunks and selected lines from a
  diff, Ctrl/Cmd+Enter to commit, merge and rebase continue and abort, a hint
  for ssh host key failures, initialise and clone. It uses the installed git
  and its own credentials, never asks for a password, and runs only in a
  trusted folder. Every project template has a default `.gitignore`.
- IDE shell: explorer, menu bar, tabs, 2 by 2 split, command palette, quick
  open, session restore, VS Code and JetBrains keymaps, multiple carets,
  column selection, folding and a minimap.
- Parity with the C64 Studio plugin: its ported tests pass.

**Debugger inspection (F5)**

- Watch tab: editable watch expressions (symbols, address arithmetic, `b()`,
  `w()`, signed `sb()`/`sw()`, pointer dereference `p()`/`pw()`, registers, and
  C64 formats such as `bin`, `bcd`, `flags`, `scr40`, `pet16`, `bytes8`,
  `float`) evaluated at every stop, changed values highlighted, saved with the
  project's session.
- BASIC variable watchpoint (`var A$`, `N%(2)`, or a bare name in a BASIC
  program): the storage is found in the BASIC variable table at run time and
  followed when BASIC moves it; the program stops at the end of the statement
  that changed the value, with the BASIC line.
- Disassembly: mark ranges as data, words, PETSCII or screen-code text, or code;
  saved in the session and used by the Disassembly tab, which can also start at
  any address.
- Heat map tab: reads, writes and executes per address, counted from the CPU
  history by replaying it on the 6502 core; reset or fade. Two whole-run layers,
  each labelled: exact executes from VICE's profiler and the changes seen
  between snapshots of RAM polled while the program runs (about 4% emulation
  cost); the history gives the sampled reads and writes. VICE's profiler now
  starts with every debug session (no measurable cost) and is shared: the
  Profiler tab's Restart and the Heat map's Reset counts are one action.
- Graphics tab: memory shown as characters, sprites or bitmaps, hires or
  multicolour, at any address, updated at every stop. The heat view and the
  picture settings are saved with the workspace; the dock's tab strip scrolls
  when the tabs do not fit.
- Locals tab: the locals and parameters of the current C function; cc65 stack
  locals are found (the frame comes from running the function on a copy of
  memory, following both ways of each branch; the register argument, the
  highest stack argument and `-Or` register variables included), and so are
  oscar64 stack locals (recursion, large frames), next to llvm-mos locals.

**Completeness (F4)**

- SID: reSIDfp emulation (6581, 8580) of PSID and RSID files with several
  chips, BASIC tunes, MUS files and stereo; a player panel with subtunes,
  seek, loop, PAL and NTSC, per-voice scope and decoded registers; an HVSC
  browser (search, STIL, Songlengths); a SID keyboard.
- Music in the project: `[[music]]` tunes, include lines and raster player
  code for ACME, 64tass, KickAssembler, ca65, cc65 and Prog8, relocation with
  sidreloc, external trackers (GoatTracker, SID-Wizard, CheeseCutter), a sound
  effects editor with exports for assembler, C and BASIC, and `sid_chips` for
  extra SID chips in VICE.
- Profiler (VICE `prof`, with a sampling fallback), heat map in the gutter,
  raster timeline and the music player's time in raster lines.
- Documentation of every memory cell: context menu, F1, hover and a help
  panel, in English and Polish.
- Simons' BASIC, TSB and TSBneo, and the MOSpeed BASIC compiler.
- Ultimate 64 and 1541 Ultimate II+ as a run target.
- Built-in `.crt` writer and reader (8K, 16K, Ultimax, Magic Desk, EasyFlash,
  Ocean).

**Build**

- Packers: `pack = "exomizer"` (sfx with `pack_start`, a few safe
  `pack_options`) or the ID of a packer set up in the user's settings
  (`[packers.<id>]`, `tools.exomizer`); the project never names a program. The
  status bar shows the size before and after, the packer's output is capped
  and parsed defensively, and a failing packer leaves the unpacked program.
- `.prg` inspector: opening a `.prg` shows load address, size and end, the
  BASIC stub and its SYS target, the BASIC listing in every dialect, the
  disassembly from the entry point and a hex dump; the listing and the
  disassembly can be exported as source.
- Incremental build: a dependency graph of includes, binary data and headers
  with content hashes, tool and packer fingerprints; unchanged targets are
  skipped and dependents rebuild. `Build > Rebuild Target` and `Build > Rebuild All` force. The cache is
  `.pagezero/build-cache.json` (the folder ignores itself in git).

**Editor: font, PETSCII and formatting**

- A built-in C64-style pixel font (`View > Use C64-Style Font`), drawn from
  glyphs of our own, never from the Commodore ROM; loaded only when used.
- PETSCII in strings: `{clr}`, `{red}`, `{cbm-a}` and similar escapes (and, in
  the upper case set, the letters) of BASIC, structured BASIC and 64tass
  strings are shown as C64 characters; the cursor treats an escape as one
  character. A C64 keyboard mode (Ctrl+1..8 colours, Alt and Alt+Shift
  graphics) and a palette of every PETSCII code type them in the form each
  language reads.
- `Edit > Format Document` (Alt+Shift+F): assembler column alignment with
  configurable columns, an indenting structured BASIC formatter and a
  minimal BASIC V2 tidy. All are idempotent and never change meaning.

**Programmer's tools**

- Table generator (sine, cosine, expression, linear tables; 8 and 16 bit,
  signed or not, `_lo`/`_hi` split), raster bar and colour gradient designer,
  text to PETSCII and screen code converter with scroller options, and a
  programmer's calculator (8/16 bit, signed view, VIC bank, `$D018`, CIA
  timer, SID note registers), and a scroller text tool with a scrolling preview
  in a ROM or charset-tab font. Results go into the code at the caret in the
  syntax of the file (ACME, 64tass, KickAssembler, ca65, DASM, C, BASIC).
- Hex editor tab for any file (load address of `.prg` shown, undo, go to
  address, find, a picture view of the bytes as characters, sprites or bitmap,
  files over 8 MB read-only) and a `.prg` disassembly view with
  code/data marks, exported as source that assembles to the same bytes.
- 6502 performance lint in the Problems panel: page crossing in branches and
  indexed loads in loops and raster code, slow addressing modes, `JSR`+`RTS`
  and routines worth inlining, with cycle counts, and unused labels; projects of
  KickAssembler, ca65 and DASM are checked from the last build.

**Find and replace**

- Find bar in the editor (Mod+F): match case, whole word, regular expression
  (Go RE2, linear time), in selection, match count ("3 of 17"), highlight of
  all matches on screen and in the minimap, next and previous (Enter, F3),
  select all matches as carets, replace and replace all (one undo step) with
  `$1` groups, preserve-case replace, and whole word checked with Unicode
  letters for plain text and regular expressions alike. The find keys work from
  the find bar and the results list and close open popups first.
- Find in files (Mod+Shift+F) with a results list grouped by file, a file name
  filter (`*.asm, !build/**`), and replace in files with a preview and a
  confirmation. It stays inside the project
  folder, skips binary and large files and links, and keeps CRLF.

**VICE: hot reload, snapshots, live preview**

- Hot reload (Alt+F5): rebuild and write only the changed bytes into the
  running VICE without a reset, with an optional jump to an address or label;
  breakpoints are kept; an unsafe change (load address, size or segments, BASIC,
  disks, cartridges) restarts the program and says why.
- VICE snapshots (Alt+F6 save, Alt+F7 restore the newest): kept under
  `.pagezero/snapshots/` of the project (git-ignored by a file of its own) with
  a name, a note and a time; a Snapshots tab lists, renames, restores and
  deletes them.
- Live memory and screen preview while the program runs, behind
  `debug.live_preview`; the read cost was measured (about 12 ms per read, under
  5 % of the emulation at 64 KB x 25 reads/s) and is recorded in the spec.
- Fixed: after a command of the binary monitor in a plain run (Ctrl+F5), such as
  a live edit from a graphics editor, VICE stayed stopped; it is resumed now.
  Restoring a snapshot under the debugger no longer leaves the session stuck.

**Vim mode (F5)**

- An optional Vim mode, PageZero's own implementation without a Neovim
  process. Turn it on with `[editor] vim`, `Edit > Vim Mode` or `:set vim`.
  It costs no start-up time while it is off.
- Supported Vim features:
  - normal, insert, replace, visual (character, line, block), command-line and
    operator-pending modes, shown in the status bar and by the caret shape;
  - motions, operators, counts, text objects and dot repeat;
  - registers, with `"+` and `"*` as the clipboard;
  - marks, the jump and change lists, macros, and undo in the editor's
    history.
- Search and substitute:
  - `/ ? n N * #`, `:s` and `:%s` with `g c i` and more, `:g` and `:v`;
  - Vim patterns run on the RE2 engine in linear time, and a message names
    what RE2 cannot do.
  - `:g`, `:s`, `:normal`, macros and dot repeat scale linearly with the
    file.
- Ex commands of the IDE: `:w :q :e :sp :vs :bn :ls`, `:build`, `:run`,
  `:debug`, `:renumber`, `:dis $c000`, and every palette command as `:name`.
- C64 items:
  - `il`/`al` (a BASIC line);
  - `ib`/`ab` (a data block);
  - `]l`/`[l` (labels);
  - `gd` and `K`;
  - `Ctrl-A`/`Ctrl-X` on `$hex` and `%bin` numbers.
- On Windows and Linux, Vim takes Ctrl+letter, and Ctrl+Shift+letter runs the
  IDE command of Ctrl+letter (Ctrl+Shift+C copy, Ctrl+Shift+V paste,
  Ctrl+Shift+W close tab ...). This works in both keymaps. A Ctrl+Shift key
  that is bound already keeps its command, and keymap.toml always wins.
- Relative line numbers next to the cycles column, and `hjkl` in the graphics
  editors and the memory view.
- Works with multiple carets, folding, split groups, the find bar and the
  completion popup.
- Configuration:
  - `vim.toml` (next to `settings.toml`, or `~/.config/pagezero/vim.toml`)
    with `set`, the map commands and a leader;
  - an optional `.vimrc` subset (options and mappings only);
  - its problems are reported in English or Polish.
- Hundreds of key-to-buffer test cases, and fuzz tests of the key and ex
  parsers.

**Debugging, editing and graphics fixes**

- Breakpoints are saved in the session with their conditions, ignore counts
  and log messages, and come back when the project is opened again.
- Debug menu: Step One Frame (F7), Run to Raster Line..., and Stop on BRK, IRQ
  and NMI.
- A click on the address of a row in the 6502 panel sets the breakpoint on that
  instruction address, not on the source line.
- Tools menu: Export Sprite Pointers writes the pointer table of a sprite set
  (`.bin`, a C array or assembler lines).
- Syntax colouring for C (`.c`, `.h`): keywords with the cc65, oscar64 and
  llvm-mos extensions, preprocessor lines, strings and characters with escapes,
  numbers and comments.
- Messages of the BASIC and structured BASIC builds, address and watchpoint
  errors, graphics rules and the opcode titles of the hover are translated
  (Polish added); the Prog8 file chip uses `.p8`.

**Earlier work now in this release**

- Built-in `.d64` disk images (no c1541): a `pagezero.toml` target with
  `output = "build/game.d64"` lists the targets and data files to put on the
  disk (35 or 40 tracks, disk name and ID, PRG/SEQ/USR/DEL files).
- New Project dialog with templates (BASIC game, structured BASIC with
  machine code, assembly raster IRQ, C with cc65, oscar64 or llvm-mos, Prog8,
  intro with music and a logo).
- 6502 panel (View menu): the machine code, bytes and cycles of an assembler,
  BASIC or `.sbas` file, with selection sums and the PAL/NTSC raster budget.
- Memory map panel (View menu): segments, collisions, ROM banking and VIC
  banks, with zoom, click to jump and drag to move.
- C completion and diagnostics from clangd (optional, `[tools] clangd`,
  `[lsp]`).
- Assembler gutter: address, 6502 cycles (`4`, `4+`) and byte count of each
  line, updated while typing from the unsaved buffers, with no build. View
  menu: "Show Assembler Info in Gutter" (`[editor] asm_info`, on by default).

### Changed

- One machine profile (`internal/machine`) owns the per-machine facts: the
  BASIC text area, dialect and screen line, the VICE program and `-model`,
  the video timing, the memory model, the I/O registers, the hover memory map
  and the Graphics tab modes. The Plus/4 (BASIC 3.5) and the C128 (BASIC 7.0)
  have syntax profiles: `machine = "plus4"` or `"c128"` in a project gets its
  own message (use a `dialect` instead), and nothing is run for them. The C64
  behaves as before.

### Fixed

- Windows and Linux: the C64 keyboard mode (Ctrl+1..8 colours) works again;
  the window shortcuts (Ctrl+1..4 editor groups, Alt+Shift+F Format) took
  the keys first; in the mode its keys now win. The VS Code keymap
  no longer binds F3 and Shift+F3 twice.
- In a BASIC 3.5 or 7.0 program an address such as `53280` is no longer
  described as a C64 register in the hover and the memory cell menu.
- Vim mode: the `!` filter runs in the background, so a slow command no longer
  freezes the window. The status bar shows it is running, `Esc` or `Ctrl-C`
  stops it, and the result is applied as one undo step only if the text did
  not change meanwhile.
- VICE start-up: a monitor port taken by another process between the free-port
  probe and VICE binding it (several VICE instances starting at once) is
  detected (VICE's bind error, an early exit, or a connection that does not
  answer) and the launch is repeated on fresh ports, up to 3 times, with a
  clear error after that. Applies to the text monitor port too. The monitor
  is also checked to be the one of the VICE that was started (a nonce passed
  at start is read back before any other command), so another VICE that took
  the port is never driven.
- A debug session and a plain run that is watched for run time errors start
  a `.prg` by injecting it into RAM, as a plain run always did, instead of
  loading it from the emulated drive at real speed (an 8 KB program took about
  20 s to start). Disk images and programs behind a BASIC extension loader
  still use the drive.

## [0.3.0] - unreleased

First packaged release: an IDE for C64 development with an editor, a
project and build system, BASIC V2 and structured BASIC, external
assemblers, VICE integration, a debugger and graphics editors.

### Added

**Foundation (F0)**

- Gio-based window and code editor: piece-table buffer with undo, large-file
  handling, line-ending preservation, incremental syntax highlighting for
  BASIC V2 and 6502 assembly, open and save.
- Projects and builds: project files with several targets, a machine
  profile, user settings, and a Problems panel fed from tool output.
- BASIC V2 support: a tokenizer and detokenizer that match `petcat`,
  control-code table, line renumbering and diagnostics.
- Structured BASIC (`.sbas`): a compiler from a labelled, line-number-free
  dialect to BASIC V2.
- External assemblers: ACME, 64tass, ld65 and KickAssembler, run as
  configured tools with their output mapped to source locations.
- VICE launch: build and run in VICE from the IDE, video standard and warp
  options, VICE stopped when the IDE exits.
- Performance budgets: a harness that checks startup, memory, idle CPU, 1 MB
  open time and key-to-frame latency.
- English and Polish interface texts.

**Debugger (F1)**

- Debug session on VICE's binary monitor: breakpoints, stepping, run to
  cursor, registers, memory and BASIC variables.
- Breakpoint gutter and a stop-line marker in the editor, and a debug dock
  with a C64 screen view, memory map and I/O register descriptions
  (VIC-II, SID, CIA, processor port).
- Execution history read from VICE's text monitor, a cycle stopwatch and
  cycle measurement of a function between its entry and its RTS, with
  conversion to raster lines and frames.
- One debug-information format with loaders for ACME, 64tass, ld65,
  KickAssembler, VICE labels and BASIC line tables.
- 6502 opcode table and disassembler, PETSCII and screen-code tables.

**Graphics (F2)**

- Graphics editors for characters, sprites and bitmaps, opened as tabs,
  with drawing tools, clipboard, transforms and undo, and VIC-II colour
  limits for each mode.
- File formats: raw, 64c, Koala, Art Studio, OCP, Petmate, SpritePad, PNG
  export.
- Picture import: conversion to hires and multicolour bitmaps, sprites,
  and text modes with Lab colour matching.
- Edit in source: find byte directives, C arrays and BASIC DATA at the
  caret, edit them graphically and write them back with minimal changes,
  including binary references.
- Live edit: changes reach a running program in VICE; character ROM lookup.
- VICE default and Colodore palettes.

**Packaging and logo**

- PageZero logo, monochrome and wordmark variants, and a generated icon set.
- `pagezero -version`.
- `tools/release`: builds a universal macOS DMG, Windows zips and NSIS
  installers, Linux tarballs and `.deb` packages (and AppImages), with
  third-party licence notices and `SHA256SUMS`, all on a local machine.
- `tools/release -changelog` and `-publish` for GitHub releases without CI.

### Changed

- The window title and size are set together, and title changes apply only
  while the window is focused.

### Fixed

- BASIC tokenizer: an abbreviation takes the first keyword of the ROM
  table, so `pO` is POKE (it was POS) and `pR` is PRINT#, and `?` is stored
  as PRINT. Checked against a real VICE for every abbreviation.
- Reading a byte of a program that only runs (no debugger) left the emulated
  CPU stopped; a read during the start kept the program from starting. The
  read now resumes the machine.
- The hint strip and the tutorial and help panels wrapped text one character
  too wide (the width of a character was rounded down); the strip now
  wraps to a second line instead of cutting the text.
- Colodore palette now matches VICE 3.10.
- A caret set before the first layout scrolls into view.
- The emulator slot is freed before the process is reported as exited.
- Paths without a drive letter are rejected in tool output mapping on
  Windows.
- Debugger: robust text-monitor reads, clock errors are reported, and a
  short VICE display image is tolerated.
