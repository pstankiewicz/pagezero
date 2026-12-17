# Audit 16, area C (documentation and whole-app consistency; re-check of audit 15 area C)

Worktree, branch f32-audit-c from f27-int (e28ede00). Read-only except this file.

## Re-check of audit 15 (area C, 5 items)

- PROBLEM-1 (`av_why_too_big`, "starej wersja"): FIXED. pl.toml:4902 now reads "plik {{.Name}} jest za duży w {{.Side}} wersji" ("w starej wersji", "w nowej wersji"), correct with the genitive/locative values of `av_side_old` and `av_side_new`.
- PROBLEM-2 (`xt_purpose_d64copy`, "Build > Prawdziwy sprzęt"): FIXED. pl.toml:4595 says "Budowanie > Prawdziwy sprzęt > Zapisz dysk na 1541"; `menu_build_hardware` and `cmd_hw_disk1541` exist with those texts. A guard now exists: `TestMenuPathsNameRealMenus` (internal/i18n/menupath_test.go) checks every "Menu > Item" path in both locales against the top-level menu titles. `go test ./internal/i18n` passes.
- PROPOSAL-1 ("w celu"): FIXED. The five strings now say "w ustawieniach celu" (pl.toml:1230, 1235, 3539, 4567, 4579); no "w celu" left.
- PROPOSAL-2 (zpasm message only for an indented directive): FIXED. Live, `pagezero build` on a source with no dialect sign: `.byte 1,2`, `.text "a"` and `.word start` at column 1, `  .byte 1,2` indented, and `label .byte 1,2` all give "... is a 64tass directive, but this source has no dialect sign, so it was read as ACME syntax. Add a .cpu line ... or set assembler = "64tass" on the target." (the column of the column-1 case points at the operand, 3:7, not at the directive; cosmetic, not reported).
- PROPOSAL-3 (CHANGELOG developer detail, repeated items): FIXED. `awk` over the Unreleased section (lines 11-72): no entry over 400 characters; no command ids, package names or test gates; the Settings change is once (Changed); the Fixed list has only things that exist in 1.4.0 (acceptance of "Replaced N matches" strings, screen-reader tree, drive_code message, info columns, question box, manual contents) plus the emulator process group, which affects 1.4.0 too. The "Stacked bottom panels" and Variables Map repeats are gone.

None regressed.

## Key findings

Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 1.

- All 5 audit-15 area C items are Fixed, none regressed.
- MCP run and debug tools and DAP stepping, conditions, hit conditions and logpoints work against a real VICE.
- CHANGELOG Unreleased covers all 20 roadmap items; README "New in 1.5" anchors all resolve; THIRD_PARTY_NOTICES needs nothing for 1.5.

## New items

- PROPOSAL-1 DAP `setBreakpoints` with a condition VICE cannot take (live: `A === (`): the response says unverified with "the condition cannot be used: binmon: invalid condition: unbalanced parentheses", but PageZero keeps the breakpoint without the condition (internal/dapserver/breakpoints.go:129-132), and after the build the `breakpoint` event reports it `verified: true` with no message. The program then stops on every hit (seen live at line 40, the IRQ handler). A client that shows only the latest state loses the warning, and the manual (section 3.7) does not say what happens. Fix: keep the message in the later event, or leave the breakpoint unverified; or say in the manual that a refused condition drops. Size S.

## Fresh look

Setup: binary built from this tree, temp HOME with its own settings.toml (`[trust]`, `[vice]` pointing to a wrapper that runs `x64sc -sounddev dummy`), template asm-irq in a temp folder. Every process I started (`pz mcp`, `pz dap`, their x64sc) ended; ps shows none.

- (a) CHANGELOG Unreleased read top to bottom: the summary paragraph, groups and every entry are accurate and plain; entries 1 to 20 of docs/roadmap-1-5.md are all present (CLI, inline values, snippets, bookmarks, sticky scroll, scratchpad, packers and comparison, Record Animation, local history, macros, MCP, game routines, visual diff, allocator, LSP, DAP, Flow, Spindle, hardware, Frame X-ray). Item 18 names Krill and Sparkle in the roadmap but only Spindle is built; the CHANGELOG says Spindle only and manual.md:2987 and 7260 say the others are not integrated, so nothing misleads. The DAP bullet does not name conditions and logpoints (works, see below); not reported.
- (b) README top and "New in 1.5": reads well for a first visitor; 8 bullets, all 16 manual anchors resolve (script over the manual headings, none missing). The lead paragraph and the Features table do not mention the CLI/MCP/LSP/DAP or the new editor features; "New in 1.5" does, and it is linked from the contents. Not reported.
- (c) MCP, live: `set_breakpoint` by file and line before `run` (kept, applied at start), `run` (debug, builds and starts, session running), `wait_stop` (stopped at src/main.asm:20, pc $080D, reason breakpoint), `registers`, `read_memory $d020 4`, `step into` (line 21) and `over` (line 22), `clear_breakpoint`, `resume`, `pause` (stopped in the main loop), a second `run` refused with "Call stop first", `stop` (stopped true; VICE gone), a second `stop` ("Nothing was running."), `run debug=false` (started, no session), `registers` then refused with a clear message, `stop`, stdin close exit 0.
- (c) DAP, live: launch, setBreakpoints, configurationDone, `breakpoint` event verified, stop at line 20; `next` and `stepIn` walk lines 21, 22, 23, 24 with `instructionPointerReference` and names `start+N`; `stepOut` from the main frame runs on (the program never returns to BASIC; the following `stackTrace` correctly says to pause first), `pause` stops, `disconnect` rc 0. Condition `A == 2` at line 40 (IRQ handler) stops with A=$02; `A == 77` never stops; hit condition `>= 3` stops; logpoint `band A={A:d} border={$d020}` prints "band A=2 border=$f0" to the console without stopping.
- (d) THIRD_PARTY_NOTICES: no change since v1.4.0 and none needed. go.mod and go.sum did not change since v1.4.0; the new Lucide icon (bookmark) is in the vendored set the Lucide section covers; TSCrunch (Apache-2.0), dali (BSD-3-Clause), Spindle (MIT), OpenCBM (GPL-2.0-only) are separate programs the user installs and are listed with licences in internal/extools/table.go, not bundled; the TeensyROM client is written from the MIT-licensed protocol document and says so in its package comment (no code copied); the ten game routines, snippets, VIC-II model and trackmo template carry no outside text.

## Checked, no issue

- `go test ./internal/i18n` passes (menu path guard, Polish terms).
- Tags and counts: Fixed items that claim to repair 1.4.0 behaviour exist in v1.4.0 ("Replaced {{.N}} matches" in en.toml of v1.4.0).

## Not checked

- LSP against a real editor, and LSP build on save; Windows behaviour (reading only).
- The Polish live output of `pagezero build` (the `language` key in my temp settings did not switch the CLI; I read the Polish strings instead).
- `stepOut` out of a called routine and `stepIn` into a `jsr` (the template has no subroutine call).
- README comparison table cell by cell; the release tool (`go run ./tools/release -changelog`); the full test suite.
- docs/HANDOVER.md and README Status still say 1.4.0; the release step in docs/release.md covers them.
