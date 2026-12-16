# Audit 15, area C (documentation and whole-app consistency; re-check of audit 14 area C)

Worktree, branch f31-audit-c from f27-int (b5b56816). Read-only except this file. Binary built from this tree, run with a temp HOME (own settings.toml with `[trust]` for the smoke projects), a template project (asm-irq) in a temp folder, VICE through a wrapper that adds `-sounddev dummy`. All processes I started are gone (checked with ps; other x64sc processes belong to other sessions).

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 3.

- All 11 audit-14 area C items are Fixed, none regressed (the CHANGELOG one with two small leftovers, PROPOSAL-3).
- CLI, MCP, LSP and DAP work end to end on a fresh binary; VICE was gone after the DAP disconnect and after ending `pagezero run`.
- 20 CHANGELOG claims checked against the code: all true.
- Two real errors in 1.5 Polish strings (PROBLEM-1, PROBLEM-2), found in the part of the new pl.toml lines that audit 14 skipped.

## Re-check of audit 14 (area C, 11 items)

- PROBLEM-1 (README names no 1.5 feature): FIXED. README.md:80 "New in 1.5" (linked from the contents, line 21) has 8 bullets; all 16 manual anchors it links exist (script over the manual headings).
- PROBLEM-2 (CHANGELOG is a work log): MOSTLY FIXED. Unreleased now opens with a summary paragraph, Added is grouped (Editor, Debugging and analysis, Tools and builds, Hardware, Other editors and AI agents, Other), no "audit" or "roadmap" words, the CLI/MCP duplicates are merged. Left over: see new PROPOSAL-1 and PROPOSAL-2.
- PROBLEM-3 (release.md step 1 incomplete, 1.4.0 hard-coded): FIXED. docs/release.md:175-180 lists baseVersion, manual version, README Status and HANDOVER; no `1.4.0` left in release.md. README.md:193 and docs/HANDOVER.md:28 still say 1.4.0, correct until the release step.
- PROBLEM-4 (manual 25, process-group sentence under Record Animation): FIXED. docs/manual.md:7282 is its own bullet "Emulator process groups".
- PROPOSAL-1 (Polish terms): FIXED. `rutyn`, `duszk`, `bad lin` do not occur in pl.toml; `why_hw_kind_*` say "cel"; badline is "Badline" (pl.toml:756, 3669). `TestPolishTermChoices` (internal/i18n/polish_test.go:271) guards the three terms and "Sticky Scroll"; `go test ./internal/i18n` passes.
- PROPOSAL-2 (spec-pl "duszki"): FIXED. No "duszk" in docs/spec-pl.md; "sprite'y" stays, as in pl.toml ("Sprite'y").
- PROPOSAL-3 (Sticky Scroll spelling): FIXED. pl.toml:4543 and 4546 both "Sticky scroll".
- PROPOSAL-4 (manual `Clear 6502 Test Results`): FIXED. docs/manual.md:4405 says `Build > Clear Test Results`, as en.toml:3516.
- PROPOSAL-5 (zpasm assumed dialect): FIXED in code and strings (en.toml:1229, pl.toml:1230, prjmsg.go:266). Live output in the smoke below. Polish wording: new PROPOSAL-4.
- PROPOSAL-6 (DAP exitCode): FIXED. internal/dapserver/session.go:213-217 takes a code; dap_test.go:467 checks 1 after a failed build and :936 checks 0 after a normal end; tests pass. Live check below.
- PROPOSAL-7 (dense spec bullets): FIXED. No line of the 1.5 bullets in spec-pl.md or spec-en.md is over 900 characters (the Frame X-ray bullet at spec-pl.md:312 is now split); both specs have 459 lines.

None regressed.

## New items

- PROBLEM-1 internal/i18n/locales/pl.toml:4902 `av_why_too_big` says "{{.Side}} wersja pliku": `{{.Side}}` is "starej" or "nowej" (pl.toml:4897-4898, genitive, right for lines 4901 and 4904), so the message reads "starej wersja pliku X jest za duża". The code passes one value for all three messages (internal/ui/assetdiff_ui.go:212-233). Why: the Polish text of a visible reason is wrong. Fix: add `av_side_old_nom`/`av_side_new_nom` ("stara", "nowa") for this one message, or reword it so the genitive fits ("jest za duży rozmiar {{.Side}} wersji pliku"). Size S.
- PROBLEM-2 pl.toml:4595 `xt_purpose_d64copy` says "(Build > Prawdziwy sprzęt > Zapisz dysk na 1541)"; the Polish menu is "Budowanie" (the same file uses "Budowanie > Porównaj pakery", pl.toml:4592, and "Budowanie > Uruchom testy 6502"). It is the text in the Tools window, so a user looks for a menu that does not exist. Fix: "Budowanie". Size S.
- PROPOSAL-1 The Polish word "w celu" (5 strings: bld_zpasm_assumed_acme pl.toml:1230, cli_err_assembler, disk_target_dup, pc_no_entry, pc_row_nostart) is the locative of "cel" (build target) but reads as the idiom "w celu" = "in order to": "ustaw assembler = "64tass" w celu." ends in the air. Fix: "w celu budowania" or "w tym celu budowania", or name the file ("w pagezero.toml"). Size S.
- PROPOSAL-2 The assumed-dialect message of zpasm (the audit-14 fix) is shown only for a directive that is not in column 1. Live test (`pagezero build`, language en and pl): `  .byte 1,2` gives "src/main.asm:2:3: error: .byte is a 64tass directive, but this source has no dialect sign, so it was read as ACME syntax. Add a .cpu line ..."; `.byte 1,2` at column 1 gives only "syntax error: unexpected number 1" (ACME reads `.byte` as a local label), `.word 1` and `.text "a"` the same. 64tass users write directives in column 1 as often as indented. Fix: when a column-1 label named like a 64tass directive is followed by an operand, give the same message. Size S to M.
- PROPOSAL-3 CHANGELOG [Unreleased] (lines 11-80) still has three things a reader of the 1.5.0 notes meets: (1) the same Settings change twice: Changed, first bullet ("the UI thread no longer reads or writes settings.toml") and Fixed, first bullet (the Settings dialog, same sentence); (2) the Fixed list repairs things that are new in 1.5: "Stacked bottom panels (Scratchpad, Bookmarks, Local History ...)", and the Variables Map sentence is repeated inside the allocator entry ("... has a colour legend" after the description); (3) developer detail in user notes: command ids (`xray.refresh`, `flow.refresh`, `scratchpad.symbols`), package names (`internal/vicii`), test gates (`PAGEZERO_VICE_TESTS=1`, `PAGEZERO_TEST_SPIN`), "semantic tree", "debounced", "Positions are UTF-16", and entries of 1000 to 1700 characters (Frame X-ray, allocator, Spindle). Fix: merge the Settings pair, move the Fixed 1.5-feature items into the feature entry, move the test/gate sentences to docs, and cut each entry to what a user does and sees. Size M. The grouping, the summary paragraph and the absence of "audit" and "roadmap" are fine.

## Smoke test of CLI, MCP, LSP and DAP (fresh binary, asm-irq template in a temp folder, temp HOME)

- CLI: `pagezero build .` builds (123 bytes, zpasm); `pagezero test .` prints the "No tests found" text, exit 0; `build -json` gives one JSON document; a source error gives `file:line:col: error: ...`, exit 1, in English and (language = "pl") Polish; `pagezero run .` started x64sc (with `-sounddev dummy`), printed "main is running in VICE", and on SIGTERM to the pagezero PID printed "Stopped." and the x64sc child was gone too.
- MCP: `initialize`, `tools/list` (18 tools), `memory_doc {"address":"$d020"}` (EXTCOL text); in an untrusted HOME `build` and `test` are refused with the File > Trust Project Folder text; with the folder trusted `build` and `test` return ok; stdin close gives exit 0.
- LSP: `initialize`, `didOpen`, hover on `$d020` returns the memory documentation, `shutdown`/`exit` rc 0.
- DAP: `initialize`, `launch`, `setBreakpoints` (line 20), `configurationDone`, `breakpoint` event verified, `stopped` reason breakpoint, `stackTrace` frame `start` line 20, `disconnect`, process exit 0; no x64sc of mine left. A project with a syntax error: `output` events with the problem, then `exited` with `exitCode: 1` and `terminated` (the audit-14 fix works live).

## CHANGELOG claims checked against the code (20, all true)

Sticky scroll "at most three" (internal/editor/view/sticky.go:30 `stickyMax = 3`); Toggle Bookmark Alt+Shift+H (internal/ui/bookmarks_test.go:161); local history skips files over 2 MB (internal/localhist/localhist.go:62); Record Animation 1 to 30 seconds (internal/ui/animcapture.go:31, internal/animcap/animcap.go:50); Frame X-ray 63 by 312 PAL and 65 by 263 NTSC (internal/vicii/chip.go:21-63); Flow vectors `$0314`, `$0316`, `$0318`, `$FFFA/$FFFE` (internal/flow/flow.go:173-175); ten game routines (internal/routines/data, ten `.txt` files, the ten named in the entry); `pack = "tscrunch"`/`"dali"`/zx0 data only (internal/build/pack.go:33-37); Spindle `tracks = 40` (internal/project/loader.go:68-72); allocator `keep_kernal` true and `keep_basic` false by default (internal/varalloc/gen.go:236-237); Inline Values on by default (internal/settings/settings.go:528); sticky and breadcrumbs on by default (same line); History on by default (same); Tile presets 1x1 to 4x4 with 4x2 and 2x4 (internal/ui/gfx_export.go:245); CLI exit codes 0, 1, 2 (internal/cli/cli.go:33, and seen live); CLI language follows settings (seen live); MCP "memory_doc works in a folder that is not trusted" (seen live); "VICE ends when the server ends" for `run` (seen live for the CLI); the 26 menu labels named in the entries exist in en.toml (Toggle Bookmark, Name Bookmark, Insert Snippet, Edit Snippets, Record/Play/Save/Manage Macros, Local History, Clear Local History, Frame X-ray, Record Animation, Stop Recording Animation, Inline Values at Stop, Toggle Scratchpad, Game Routines, Compare Packers, Send to TeensyROM, Copy to SD Card, Write Disk to 1541, Focus Breadcrumbs, Variables Map, Real Hardware, Mark File as Drive Code); the 16 manual anchors in README "New in 1.5".

## Polish strings read (part c)

The 832 new pl.toml lines since v1.4.0: I read the 555 that audit 14 did not (all lines except every third): snippets, bookmarks, scratchpad, sticky and breadcrumbs, packers and Spindle (prj_loader_*), local history, Record Animation, macros, allocator (var_*), game routines, visual diff, Flow, real hardware, Frame X-ray, CLI messages. Plural sets (one/few/many) for bookmarks, frames, steps, times, cycles, files, versions are complete and correct. Errors: PROBLEM-1, PROBLEM-2, PROPOSAL-1. Small notes, no item: "nowym buildem"/"starszego buildu" (hw_replace_msg, flow_meas_stale) use "build" as a Polish noun, as 19 other strings do; "miejsc {{.N}}" in flow_edge_call/jump reads stiffly ("miejsc: 3" would be clearer).

## Checked, no issue

- README "New in 1.5": 8 bullets, 16 anchors resolve; contents link present.
- docs/release.md: no version number hard-coded; step 1 names baseVersion, manual, README Status and HANDOVER.
- docs/manual.md:7282 own bullet; manual.md:4405 label; spec-pl/spec-en 459 lines each, no 1.5 bullet over 900 characters.
- `go test ./internal/i18n ./internal/dapserver ./tools/release` pass.

## Not checked

- The 277 pl.toml lines at every third position: read in audit 14, not again.
- README comparison table cell by cell; THIRD_PARTY_NOTICES; Windows behaviour (reading only).
- MCP `run` and debug tools against a real VICE; LSP build on save; DAP stepping, conditions and logpoints against a real VICE.
- The release tool was not run (`go run ./tools/release -changelog`); the manual text was not re-read beyond the items in the re-check.
