# Audit 17, area C (documentation and whole-app consistency; re-check of audit 16 area C)

Worktree, branch f33-audit-c from f27-int (facf2bce). Read-only except this file.

## Re-check of audit 16 (area C, 1 item and its follow-up)

- PROPOSAL-1 (a refused condition lost its message after the build): FIXED for the first set. Live against real VICE (x64sc with `-sounddev dummy`, temp HOME): conditions `A === (`, `A == (1` and `@@` (refused by PageZero's check) and `BOGUS == 1` and `A == $zz` (refused by VICE itself, "VICE refused command 0x22") answer `verified: false` with the reason in `setBreakpoints` and again in the `breakpoint` event after the build. A hit condition `often` ("is not a count (use 5, == 5, >= 5 or > 5)") and a log message `x={` ("logpoint template has a { without }") do the same. The program runs and does not stop at those lines. A good condition (`A > 5 && X`) next to them verifies. The refused-settings breakpoint is kept and disabled, as the manual says. BUT the same-session repair does not work, see BUG-1.
- CLI follows the system language when `[ui] language` is unset: FIXED. Temp HOME, `env -i`: `LANG=pl_PL.UTF-8` gives "budowanie nie powiodło się, błędy: 2, ostrzeżenia: 0" and Polish test lines; `LANG=en_US.UTF-8`, `LC_ALL=C` and `LC_ALL=en_US.UTF-8 LANG=pl_PL.UTF-8` give English; `[ui] language = "en"` beats `LANG=pl_PL`; a `language = "en"` line outside `[ui]` is ignored. Manual 3.4 "Language" paragraph matches all of it. (Assembler messages such as "'$' must be followed by hexadecimal digits" stay English; the app does the same.)
- Manual 3.7: the sentence "the breakpoint stays unverified, is not set, and every `breakpoint` event repeats the reason, until the setting is fixed" is true up to the last four words, see BUG-1.
- `TestMessagesUsed` skips nested modules: FIXED (`usedIDs` skips a folder with its own go.mod); `go test ./internal/i18n ./internal/cli ./internal/dapserver` pass.

None regressed. One new bug in the new behaviour.

## Key findings

Totals of this audit: BUG 1, PROBLEM 2, PROPOSAL 5.

- The refusal handling works from the first `setBreakpoints`; what is missing is the repair: a breakpoint whose condition VICE refused stays dead for the whole session even after the client sends a good condition.
- Polish: two real errors (bookmarks and tabs share one word, a wrong plural in the Flow header); no other grammar error in the 834 strings added since v1.4.0.
- CHANGELOG Unreleased is clean (no entry over 400 characters, no duplicates, no developer detail) but silent on the rename behaviour and the Git panel fix.

## New items

- BUG-1 DAP: a breakpoint whose condition VICE refused cannot be repaired in the same session. Live: `setBreakpoints` line 40 (the IRQ handler, runs every frame) with `BOGUS == 1`; after the build the event says unverified, "VICE did not accept the condition". Then `setBreakpoints` line 40 with `A == 2`: the response still says `verified: false` with the old BOGUS message, no `breakpoint` event follows (waited 8 s), and the program never stops there. Sending an empty list and then `A == 2` again works at once (verified, `stopped` with reason breakpoint). Cause: `Debug.syncLocked` (internal/ide/debug.go:592) skips a point that is not applied while `b.Err != ""`, and `Err` is cleared only by the next build (`Breakpoints.Resolve`, internal/ide/breakpoints.go:434); editing the condition does not clear it. A DAP client edits a condition in place all the time, so this is the normal way to fix it. The window shares the code path (a condition that only VICE refuses, such as an unknown symbol); not tried there. Manual 3.7 ("until the setting is fixed") is wrong for it. Fix: clear `Err` when the condition, hit count or log message of the breakpoint changes (or retry a not-applied point whose settings changed), and give the DAP response the new state. Size S.
- PROBLEM-1 Polish: a bookmark and an editor tab are both "zakładka". Tabs: "Zamknij zakładkę", "Następna zakładka", "Poprzednia zakładka" (pl.toml:353, 468-469). Bookmarks: "Przełącz zakładkę", "Nazwij zakładkę…", "Wyczyść zakładki" (Edit menu, pl.toml:4453-4455), panel "Zakładki", bm_close "Zamknij zakładki", and about 30 messages. Only Go > Next/Previous say "zakładka w kodzie" (4457-4458). In the Edit menu "Przełącz zakładkę" reads as "switch tab", and the Go and Edit menus now use two words for one thing. Fix: use "zakładka w kodzie" (or "zakładka kodu") in the menu items and panel title, keep the short form only where the context is the bookmark list. Size S.
- PROBLEM-2 Polish: `flow_lane_title` (pl.toml:682) is "{{.Timing}}, {{.Lines}} linii" for every count. NTSC has 263 lines (flow_panel.go:757), which is "263 linie"; only 312 (PAL) is "312 linii". `xray_timing_tip` already writes "263 linie" and "312 linii". Fix: plural keys (`_few`, `_many`) or "linie: {{.Lines}}". Size S.
- PROPOSAL-1 Polish: the snippet messages call a tab stop "punkt zatrzymania" (pl.toml:115-122: "numer punktu zatrzymania ponad 999", "za dużo punktów zatrzymania", ...). That is the word for a breakpoint (the app writes "breakpoint" everywhere else), and the message shows in the Problems panel for a snippet file. Use "punkt tabulacji" or "pozycja kursora"; the English says "tab stop".
- PROPOSAL-2 Polish: new strings write "zero page" (routines_zp_label "Baza zero page", routines_zp_none, routines_h_zp "Strona zerowa (zero page)") while the variables map and the 1.4.0 strings write "strona zerowa". One term would read better; "rozkaz" (var_bad_name) and "instrukcja" (scratchpad, Flow, X-ray) are also mixed in the new strings, and "stacja" and "napęd" for the 1541 (hw_interrupted_disk1541). Not errors.
- PROPOSAL-3 Manual 3.4 "Output": the example summary `main: build failed, 2 errors, 0 warnings.` is not what the program prints. English prints `main: build failed, errors: 2, warnings: 0.`; the built and test lines match (`main: built build/main.prg, 123 bytes (zpasm, debug profile, loads at $0801).`, `6502 tests: 1 passed, 1 failed, 0 need ROMs.`). A script that matches the documented text fails. The failed-build summary goes to standard error with the error lines (nothing on standard output), which the manual's "Results go to the standard output" does not mention.
- PROPOSAL-4 CHANGELOG Unreleased: (1) the CLI bullet says "They follow the language of the settings"; since audit 16 they follow `[ui] language`, else the system language, like the app (manual 3.4 says so). (2) No entry says that breakpoints, bookmarks and local history follow a rename or move of a file (the breakpoints part is a change from 1.4.0, where a renamed file lost them; bookmarks and history are 1.5 features, so one clause in their bullets would do). (3) No Fixed entry for the Git panel at narrow widths (tabs, header operations and buttons wrap, the branch line has a tooltip; 1.4.0 clipped them at 600 px), unlike the other narrow-window fixes that are listed. The DAP refusal behaviour and the history flush need no entry.
- PROPOSAL-5 Manual 9.3 and 9.4 do not say that bookmarks and the local history of a file follow it when it is renamed or moved in the explorer (both do since audit 16; history moves in the background, and `lh_move_failed` says what happens when it cannot). One sentence each.

## Fresh look

Setup: binary built from this tree, temp HOME with `settings.toml` (`[trust]`, `[vice]` pointing to a wrapper that runs `x64sc -sounddev dummy`), template asm-irq in a temp folder. Every process I started (`pz dap`, their x64sc, `pz run`) ended; `pgrep` shows none.

- (a) CHANGELOG Unreleased: read top to bottom against `git log e28ede00..HEAD`. All entries are in user language; the awk length check finds no entry over 400 characters in Unreleased (the only long line is the 1.4.0 summary paragraph); no duplicate bullet; the Settings change is once. Gaps: PROPOSAL-4.
- (b) Manual claims run, 12 of them: `pagezero build` says "up to date" and `-rebuild` builds again; `-json` fields (`up_to_date`, `size`, `load_address` 2049, `errors`); exit 2 for a missing folder, an unknown target, a bad flag and an untrusted KickAssembler folder (message names File > Trust Project Folder), exit 1 for a failed build and a failed test; `test -run ONE` is case-insensitive; "No tests found" and exit 0; MCP in an untrusted folder refuses `build` with the instruction and lets `memory_doc` and `project_info` through (`project_info` has `how_to_trust`); DAP `launch` in an untrusted folder is refused with the instruction; `pack = "tscrunch"` without the tool says where to install it; vars.toml allocation (`cnt` at $02, `p` at $FD, a `$FF` word refused for straddling, `exclusive` groups share $C000, a hand-written `vars.inc` is never overwritten and the build stops with the documented problem, names `a` and `lda` refused); DAP conditions, hit conditions and logpoints as above. Wrong: the build-failed summary text (PROPOSAL-3), "until the setting is fixed" (BUG-1).
- (c) Polish: read all 834 lines of `git diff v1.4.0 -- pl.toml` (added lines). Plural families (bm_, cap_frames_, macro_steps_, macro_times_, lh_count_, av_sum_, flow_, xray_stat_, cycles_, bytes_) are correct; "123 bajty" is right; case after prepositions and the "w ustawieniach celu" phrases are right; terms "procedura" (game routines, Flow), "cel" (build target) and "breakpoint" are consistent except where reported. The old "target/targecie" and "Bad liny" strings are gone. Live Polish `pagezero build` and `test` output reads well. Errors: PROBLEM-1, PROBLEM-2, PROPOSAL-1.

## Checked, no issue

- `go test ./internal/i18n ./internal/cli ./internal/dapserver` pass (menu path guard, Polish terms, language, refused settings).
- `pagezero build` Polish success line: "main: zbudowano build/main.prg, 123 bajty (zpasm, profil debug, ładowany od $0801)."
- DAP `disconnect` ends VICE and the adapter, rc 0, in every run.

## Not checked

- The window: whether BUG-1 shows in the IDE's own breakpoint dialog; the GUI sections of the 1.5 manual (sticky scroll, scratchpad, Frame X-ray, Flow, Record Animation, Variables Map, Snippets, Macros) were not run, only read against the code.
- LSP against a real editor, Windows behaviour, `stepOut` out of a called routine.
- Real hardware (TeensyROM, 1541), real packers and Spindle (not installed).
- README and manual tables cell by cell; the full test suite.
