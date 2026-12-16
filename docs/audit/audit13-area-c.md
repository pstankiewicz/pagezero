# Audit 13, area C (documentation and whole-app consistency; re-check of audit 12 area C)

Worktree, branch f29-audit-c at 0ff5a874 (f27-int). Read-only. Binary built from this tree (`go build ./cmd/pagezero`), run with a temp HOME (own settings.toml with `[ui] language = "pl"` or `"en"`), never the real config.
Projects: a small zpasm project with 4 `; @test` lines, the trackmo and prog8 template files (placeholder `@NAME@` replaced), a KickAssembler project, and a project in a deeply nested folder. No VICE or pagezero process was left running.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 5, PROPOSAL 3. PARTIAL: see "Not checked".

- All 9 audit-12 area C items are Fixed, none regressed.
- Every command id named in the manual and CHANGELOG exists in the code (136 ids checked); the bookmark keys in manual section 19 match internal/ide/keymap.go:312-314. No manual or README link `(#anchor)` is broken, no heading anchor is duplicated.
- i18n: en.toml and pl.toml have the same 4982 keys; no direct `T("...")` call uses a missing key; unused keys are only the dynamic families (basic_kw_, basic_v2_, opcode_, xt_, bas_, guide_).
- The weak spot is the manual's navigation and section 25, not the code.

## Re-check of audit 12 (area C, 9 items)

All 9 items re-checked with the fresh binary.

- PROBLEM-1 (6502 test errors show internal codes): FIXED. `pagezero test proj` with Polish settings: stdout `Testy 6502: zaliczone 1, niezaliczone 2, wymagające ROM-ów 0.`; stderr
  `src/main.asm:8:3: error: Test 6502: nieznany element cal; użyj a=, x=, ...`, `Test "slow check" niezaliczony (cykle: 12): cykle = 12, oczekiwano <= 2`, `Test "nolabel": etykiety nope nie ma w programie.`. No codes left, fully Polish.
- PROBLEM-2 (missing tool names a config key): FIXED. `pagezero build` on trackmo: `error: Spindle (spin) was not found: locate it in the Tools window (Tools > Tools and Emulators) or put spin in PATH`; prog8: `error: prog8c not found: locate it in the Tools window (...) or put prog8c in PATH`. No raw key. (The text stays English with Polish settings, see new item PROBLEM-1.)
- PROPOSAL-1 (errors on stdout): FIXED. `pagezero build nonexist`: stdout empty, stderr has the error; the KickAssembler trust refusal also goes to stderr, exit 2; `-json` stays on stdout (183 bytes stdout, 0 stderr).
- PROPOSAL-2 (`>` escaped in JSON): FIXED. `build -json` of the untrusted folder prints `File > Trust Project Folder`; `grep -c '\\u003e'` gives 0. `SetEscapeHTML(false)` in internal/cli/output.go:98 and internal/mcp/tools.go:171.
- PROPOSAL-3 (help inconsistent): FIXED. `pagezero help` exit 0, text on stdout; `pagezero --help` exit 0 (stdout); `pagezero help --help` exit 0 (global usage, was exit 2); `pagezero mcp --help` prints on stdout, exit 0 (0 lines on stderr, same for `lsp -h`, `dap --help`, `help mcp`, `help lsp`; checked with output redirected to files);
  `help mcp` and `help lsp` show `[-h]` and `[--stdio]`.
- PROPOSAL-4 (MCP Go error): FIXED. `read_file` with `"path":5`: `Bad arguments: "path" must be a string (got a number). See the inputSchema of the tool.`
- PROPOSAL-5 (missing folder text for mcp/dap): FIXED. `pagezero mcp nonexist`: `pagezero mcp: The folder "nonexist" does not exist. Give the folder that holds pagezero.toml.` exit 2; same for `dap /nonexist`.
- PROPOSAL-6 (untrusted lookups, cut path): FIXED. In an untrusted folder `memory_doc {"address":"$d020"}` returns the register doc and `asm_info {"code":"lda #1"}` returns the bytes; the refusal for `build` names the full 190-character folder path (not cut) and says `Only project_info, memory_doc and asm_info work without trust.`
- PROPOSAL-7 (LSP duplicate error): FIXED. didOpen of `lda #$zz` gives one diagnostic: `'$' must be followed by hexadecimal digits` (line 1, character 7).

No regressions seen.

## New items

- PROBLEM-1 The manual's table of contents (docs/manual.md:21-102) leaves out most 1.5 sections and older ones: 7.8a, 7.8b, 7.8c (Game routines, line 1648), 7.10-7.12, 8.11-8.14 (variables allocator line 2812, IRQ loaders line 2900), 9.2 Snippets (4076), 9.3 Bookmarks (4133), 9.4 Local history (4174),
  9.5 Keyboard macros (4217), 11.x/11.y/11.z (Record Animation, 5070), 12.0-12.3 (Flow view 5232, Frame X-ray 5315), 17.1 TeensyROM (6688), 20.1, 10.1a. The README links only to numbered top sections, so a reader cannot find these from the contents.
  Found by comparing every `##`-`####` heading with the anchors in the contents (script outside the repo). Fix: add the missing entries to the contents. Size S.
- PROBLEM-2 Manual section 25 (line 7088) names no 1.5 item, though ux-principles 8.4 says what was not tried on a real system is written there. Missing, all known from progress.md and the sections themselves: no real editor tried with LSP/DAP (nvim LSP and one real VICE DAP session only; VS Code, Zed, Helix, nvim-dap not run; manual line 612 and 690 say so but section 25 does not),
  no real AI agent with MCP (scripted clients only), TSCrunch/dali/ZX0 never run for real and the packer comparison on a model without ROM and IRQ, Spindle 3.1 tested for real on macOS only (and not in the "real tools" list), game routines: mouse and real key wiring unverified (9 of 10 run in VICE),
  bookmark keys Cmd+Alt+Shift on macOS untried, Local History after a Git discard untested, Record Animation measured only on macOS (about 46 fps for 50 asked), Windows serial and Linux process-group code compiled only. Fix: add a bullet each. Size S.
- PROBLEM-3 The manual says `Version 1.1.0` in its second line (docs/manual.md:3) while the program is 1.4.0 (README Status) and 1.5 is coming. Fix: say the version at release time, or drop the line. Size S.
- PROBLEM-4 The heading `### 10.1a Game tests (recorded input)` (line 7159) and `## Problems: Tests Only` (line 7175, an unnumbered H2) sit after section 25 and show up as part of "What was and was not verified"; the content of both belongs to section 10 (6502 tests, Problems panel) and the second one is not in the contents.
  Fix: move both blocks into section 10 (10.1a after 10.1). Size S.
- PROBLEM-5 docs/spec-en.md and docs/spec-pl.md have the same structure (400 lines each, 17 headings each) and both name `pagezero build|mcp|lsp|dap` and keyboard macros, but neither mentions most other 1.5 items (counted by grep, same in both): snippets,
  local history, Frame X-ray, Spindle and trackmo builds, TeensyROM and SD card, the zero page allocator, TSCrunch/dali, the 6502 scratchpad. Also out of step: `flow` is in the English spec twice and not in the Polish one, and "animat" appears 6 times in en and 0 in pl; the Polish one has the game routines (10 matches), the English none;
  a bookmark line in pl (line 115) has no English match. CLAUDE.md says to keep spec-en in sync with spec-pl. Fix: add the 1.5 items to both and align the mismatches above. Size M.
- PROPOSAL-1 The command line speaks English for everything except `test` when the settings say Polish: `pagezero build` prints `main: built build/main.prg, 8 bytes (zpasm, ...)`, `main: build failed, 1 error, 0 warnings.` and the tool-missing text in English (seen with `[ui] language = "pl"`). The CHANGELOG says the test output follows the settings; build and run do not.
  Principle 2.1 asks for Polish locales for UI strings; for a terminal this is a choice. Decide and write it down (manual 3.4), or translate the summary lines. Size S to M.
- PROPOSAL-2 internal/project/debug.go:45 uses the key `prj_drive_code_many`, which is in neither locale (the `[debug] drive_code` list longer than the limit). I did not check what the UI shows for an unknown key (the English `Message` is probably the fallback), so the effect is unverified. Add the key to en.toml and pl.toml. Size S.
- PROPOSAL-3 CHANGELOG Unreleased, Added: blank lines split the list in two places (before the "6502 scratchpad" entry and before the "Sticky scroll" entry), so the Markdown renders them as separate lists; the tile-preset entry is placed between older items. Remove the blank lines. Size S.

## Checked, no issue

- CHANGELOG Unreleased has an Added entry for each of the 20 roadmap items (CLI, inline values, snippets, bookmarks, sticky scroll, scratchpad, packers and Compare Packers, Record Animation, local history, macros, MCP, game routines, visual Git diff, zero page allocator, LSP, DAP, Flow, Spindle loaders, TeensyROM and SD card, Frame X-ray). No duplicate entry found by reading; the Fixed lines match the audit-12 fixes seen in the re-check.
- Manual: each of those features has a section or paragraph (grep counts of the names are all at least 1); all `(#...)` links and the contents' anchors resolve; section numbers 1-25 have no gap and no duplicate (14b and 14c are lettered by design).
- README: contents links resolve; the feature list and the table rows I could match to commands (profiler, coverage, game tests, FLI/NUFLI, Ultimate, Git panel, Vim mode, encyclopedia, tutorials, project import) have a command in the code or a manual section. Not every cell was proved (see below).

## Not checked (ran out of turns)

- THIRD_PARTY_NOTICES.md: only looked that a Lucide section exists (line 251) and that Spindle, TSCrunch, dali and ZX0 are not named (they are downloaded tools, not vendored, as far as I know; not verified); whether every 1.5 icon is listed was not checked.
- Spec sync: only keyword counts, no full read.
- Polish loanwords: seen only that pl.toml says `snippet`/`snippetów` and `Trackmo (demo wieloczęściowe)`; Sticky scroll and breakpoint not looked at.
- README comparison table, row by row, against the code; menu paths named in the manual (`Build > Real Hardware`, `Edit > Macros`, ...) against the menu code; whether every disabled menu item has a reason.
- Windows behaviour (reading only, none verified).
