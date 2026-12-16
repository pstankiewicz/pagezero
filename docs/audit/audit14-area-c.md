# Audit 14, area C (documentation and whole-app consistency; re-check of audit 13 area C)

Worktree, branch f30-audit-c at 5bd73127 (f27-int). Read-only. Binary built from this tree (`go build ./cmd/pagezero`), run with temp HOMEs (own settings.toml with `[ui] language = "pl"` or `"en"`), never the real config.

## Re-check of audit 13 (area C, 8 items + extra checks)

- PROBLEM-1 (manual contents incomplete): FIXED. Script (headings `##`-`####` after the contents against the contents anchors): 0 headings missing. `TestManualContents` (tools/release/manual_test.go:201) now checks anchors, order, numbering and count.
- PROBLEM-2 (section 25 lacks 1.5): FIXED. docs/manual.md:7163 has a "Version 1.5 additions" block with a bullet for CLI, MCP, LSP, DAP, packers, Spindle, game routines, real hardware, Frame X-ray/Flow, Git diff, allocator, Record Animation, bookmarks/history/macros, snippets and the other panels. See new PROBLEM-4 for one misplaced sentence.
- PROBLEM-3 (manual says 1.1.0): FIXED. Line 3 says `Version 1.5.0`; `TestManualVersionNotOlder` (manual_test.go:278) compares it with `baseVersion`.
- PROBLEM-4 (10.1a and Problems: Tests Only after section 25): FIXED. `### 10.1a` at line 4466, `### 10.3 Problems: Tests Only` at 4521; nothing after section 25 but the 1.5 block.
- PROBLEM-5 (specs out of step): FIXED for structure. docs/spec-pl.md and spec-en.md both 417 lines, 17 headings, the diff of f29-fix-c adds the same 19 lines in each (snippets, bookmarks, sticky scroll, macros, local history, scratchpad, hardware, inline values, Record Animation, Flow, X-ray, packers, allocator, Spindle, Git visual diff, game routines, CLI language). Polish read: see new items.
- PROPOSAL-1 (CLI language): FIXED. Temp HOME with `language = "pl"`: `main: zbudowano build/main.prg, 8 bajtów (zpasm, profil debug, ładowany od $0801).`; `Testy 6502: zaliczone 1, niezaliczone 1, wymagające ROM-ów 0.`; `pagezero build nonexist` gives `error: Folder "nonexist" nie istnieje. Podaj folder, w którym jest pagezero.toml.` exit 2. With `en`: `error: The folder "nonexist" does not exist. ...`. Spec (pl/en) and CHANGELOG say so.
- PROPOSAL-2 (`prj_drive_code_many`): FIXED. en.toml:1112 and pl.toml:1112 have it; internal/ui/prjmsg.go:114 uses it.
- PROPOSAL-3 (CHANGELOG blank lines): FIXED in Added (blank lines only at the section breaks). New problems with the CHANGELOG: see new items.
- Extras: version 1.5.0 in the manual (yes); `baseVersion` is still `1.4.0` (tools/release/util.go:21), README Status still 1.4.0 (README.md:180): that is the release step (see D below), not a regression. Manual menu paths: 228 `A > B` paths in backticks compared with en.toml labels (script, whitespace-normalised): all match except `Build > Clear 6502 Test Results` (label is `Clear Test Results`, en.toml:3507; manual.md:4405) and `Settings > Apps` (a Windows system menu, correct). Section moves: Fixed (above).
