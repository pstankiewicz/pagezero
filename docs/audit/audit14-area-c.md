# Audit 14, area C (documentation and whole-app consistency; re-check of audit 13 area C)

Worktree, branch f30-audit-c at 5bd73127 (f27-int). Read-only. Binary built from this tree (`go build ./cmd/pagezero`), run with temp HOMEs (own settings.toml with `[ui] language = "pl"` or `"en"`, a `[trust]` list for the smoke project), never the real config. VICE ran through a wrapper script that adds `-sounddev dummy`. All processes I started are gone (checked with ps).

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 4, PROPOSAL 7. PARTIAL: see "Not checked".

- All 8 audit-13 area C items and the extra checks are Fixed, none regressed.
- CLI, MCP, LSP and DAP work end to end on a fresh binary (smoke below); VICE was gone after the DAP disconnect.
- The release step must change five places, and docs/release.md names only two (list in D).
- The 1.5.0 CHANGELOG still reads like a work log in places (audit 12/13 entries, "roadmap item 19", Fixed entries for features that are new in 1.5).
- The README (table and Features) names none of the 1.5 features except the command line.

## Re-check of audit 13 (area C, 8 items + extra checks)

- PROBLEM-1 (manual contents incomplete): FIXED. Script (headings `##`-`####` after the contents against the contents anchors): 0 headings missing. `TestManualContents` (tools/release/manual_test.go:201) now checks anchors, order, numbering and count.
- PROBLEM-2 (section 25 lacks 1.5): FIXED. docs/manual.md:7163 has a "Version 1.5 additions" block with a bullet for CLI, MCP, LSP, DAP, packers, Spindle, game routines, real hardware, Frame X-ray/Flow, Git diff, allocator, Record Animation, bookmarks/history/macros, snippets and the other panels. See new PROBLEM-4 for one misplaced sentence.
- PROBLEM-3 (manual says 1.1.0): FIXED. Line 3 says `Version 1.5.0`; `TestManualVersionNotOlder` (manual_test.go:278) compares it with `baseVersion`.
- PROBLEM-4 (10.1a and Problems: Tests Only after section 25): FIXED. `### 10.1a` at line 4466, `### 10.3 Problems: Tests Only` at 4521; nothing after section 25 but the 1.5 block.
- PROBLEM-5 (specs out of step): FIXED for structure. docs/spec-pl.md and spec-en.md both 417 lines, 17 headings, the diff of f29-fix-c adds the same 19 lines in each (snippets, bookmarks, sticky scroll, macros, local history, scratchpad, hardware, inline values, Record Animation, Flow, X-ray, packers, allocator, Spindle, Git visual diff, game routines, CLI language). Polish read: see new items.
- PROPOSAL-1 (CLI language): FIXED. Temp HOME with `language = "pl"`: `main: zbudowano build/main.prg, 8 bajtów (zpasm, profil debug, ładowany od $0801).`; `Testy 6502: zaliczone 1, niezaliczone 1, wymagające ROM-ów 0.`; `pagezero build nonexist` gives `error: Folder "nonexist" nie istnieje. Podaj folder, w którym jest pagezero.toml.` exit 2. With `en`: `error: The folder "nonexist" does not exist. ...`. Spec (pl/en) and CHANGELOG say so.
- PROPOSAL-2 (`prj_drive_code_many`): FIXED. en.toml:1112 and pl.toml:1112 have it; internal/ui/prjmsg.go:114 uses it.
- PROPOSAL-3 (CHANGELOG blank lines): FIXED in Added (blank lines only at the section breaks). Problems with the CHANGELOG content: see new items.
- Extras: version 1.5.0 in the manual (yes); `baseVersion` is still `1.4.0` (tools/release/util.go:21), README Status still 1.4.0 (README.md:180): that is the release step (see D below), not a regression. Manual menu paths: 228 `A > B` paths in backticks compared with en.toml labels (script, whitespace-normalised): all match except `Build > Clear 6502 Test Results` (label is `Clear Test Results`, en.toml:3507; manual.md:4405) and `Settings > Apps` (a Windows system menu, correct). Section moves: Fixed (above).

## New items

- PROBLEM-1 README.md names no 1.5 feature in the comparison table (lines 29-54) or in Features (lines 62-76), except the command line (1 hit) and macros (1 hit, Vim). grep -ci gives 0 for mcp, lsp, dap, Language Server, snippet, bookmark, local history, X-ray, TeensyROM, Spindle, scratchpad, Record Animation, game routines, sticky. The README is the front page of the release. Fix: add rows or Features text for CLI/CI mode, LSP/DAP/MCP, snippets and bookmarks, local history, Flow and Frame X-ray, Spindle trackmo builds, TeensyROM/SD. Do not add table cells for other tools without a source (the table says columns come from their pages). Size S to M.
- PROBLEM-2 CHANGELOG [Unreleased] is not yet release notes for 1.5.0. (1) Internal jargon: line 16 "More real hardware (roadmap 1.5 item 19)", line 62 "Audit 12 fixes for the 1.5 views and tools", line 69 "Audit 13 fixes for the menus and the 1.5 panels"; a user does not know these. (2) The Fixed list repairs features that are new in 1.5 (Record Animation cancel, Flow, X-ray, Variables Map, Scratchpad, Sticky scroll, bookmarks, CLI language): for a reader of 1.5.0 they never were broken, so these belong in the Added entry of each feature or can go. (3) Two near-identical entries for `pagezero test` and the MCP `test` tool (lines 53 and 57; the second adds "summary included"), and the line "A missing tool is reported with the next step" repeats the CLI entry. (4) 1.4.0 opens with a summary paragraph (line 73); Unreleased has none, and docs/release.md step 2 turns it into the GitHub notes. (5) Added has about 25 entries in no order (newest first by merge, so the tile preset sits between CLI and scratchpad); group as Added: tools for other editors (CLI, MCP, LSP, DAP), editing (snippets, bookmarks, macros, sticky scroll, history), build (packers, Spindle, allocator, hardware), debugging and analysis (inline values, Record Animation, Flow, X-ray, game routines, scratchpad), Git. Fix: edit once at release time into the `[1.5.0]` section with a two-line summary. Size M.
- PROBLEM-3 docs/release.md step 1 (line 56-58 of the "Publishing a release" list) says to set `baseVersion` and the manual version; it does not say README.md:180 (`Version **1.4.0** (2026-12-15)` and the 1.4 summary paragraph, lines 180-189) must change, and nothing tests it. Same for docs/HANDOVER.md:28-30 ("1.4.0 is prepared"). Also docs/release.md lines 19, 22, 23 hard-code `1.4.0` (dev version example, base, deb version). Exact list in D below. Fix: add README Status and HANDOVER to step 1, and write `X.Y.Z` in the Version section. Size S.
- PROBLEM-4 docs/manual.md:7277 (section 25, Record Animation bullet) holds the sentence "The process groups that end a MEGA65 or X16 emulator on Linux and Windows were compiled only." It is about emulator launch, not Record Animation, and is also not stated in the Windows/Linux item at the top. Fix: move it to its own bullet. Size S.
- PROPOSAL-1 Polish terms differ inside the 1.5 strings: Flow says "rutyna/rutyny" (pl.toml:4969 and 11 more) while the spec, Game Routines ("Procedury do gier") and 36 other strings say "procedura"; the X-ray strings say "badline'y" (pl.toml:5105) and the spec says "bad linie" (spec-pl.md, Frame X-ray bullet) while gfx_mux_badlines (pl.toml:3660) says "Bad liny"; `why_hw_kind_prg/card/d64` and `hw_wrong_kind` (pl.toml:5026-5053) say "target" where the rest of the UI says "cel" (older strings such as disk_built_by:2104 also say "target"). Fix: one word each ("procedura", "badline", "cel"). Size S.
- PROPOSAL-2 docs/spec-pl.md uses "duszki/duszków" (6 times, also in the new X-ray and game-routine bullets) and "sprite'y/sprite'ów" (9 times, new in the Git diff bullet), while pl.toml uses "sprite" (74) and never "duszek" (owner rule: keep loanwords such as sprite). Fix: use "sprite" in the spec. Size S.
- PROPOSAL-3 pl.toml:4534 `cmd_view_stickyScroll = "Sticky Scroll"` but pl.toml:4537 `settings_sticky = "Sticky scroll"`; the spec writes "Sticky scroll". One spelling: "Sticky scroll". Size S.
- PROPOSAL-4 docs/manual.md:4405 says `Build > Clear 6502 Test Results`; the menu label is `Clear Test Results` (en.toml:3507). Fix the manual. Size S.
- PROPOSAL-5 Source with no dialect sign is read as ACME by zpasm, so a 64tass directive gives only `src/main.asm:2:9: error: syntax error: unexpected '.byte'` (seen with `pagezero build`, also in the DAP output). The manual explains the rule (7.1, line 1205) but the message does not. Fix: when a 64tass-only directive fails in ACME mode, add "(read as ACME syntax; add `.cpu` or set assembler = \"64tass\")". Size S to M. I did not check the Polish text of the new message.
- PROPOSAL-6 DAP: after a failed build the adapter sends `exited` with `exitCode: 0` (internal/dapserver/session.go:215, one fixed value for every end) and then `terminated`. Seen with `pagezero dap` on a project with a syntax error. An editor shows "exited with code 0" after a failed build. Fix: pass 1 when the session ends because the build failed. Size S.
- PROPOSAL-7 The Polish and English specs agree in structure, numbers and code spans (script over the 417 lines of each: 22 lines differ only by translated placeholders or decimal comma, no missing item), but the Polish prose of the 1.5 bullets is dense: single paragraphs of 600 to 1000 characters (Frame X-ray, allocator, Spindle). Natural Polish otherwise; no grammar errors found in the diff of f29-fix-c. Optional: split them into sub-bullets. Size S.

## D. docs/release.md against tools/release: what the 1.5.0 release step must change

Read of docs/release.md "Publishing a release" and tools/release (util.go, publish.go). The tool fails when the CHANGELOG section is missing or empty, the worktree is dirty, or the tag exists; it checks the manual version only through `TestManualVersionNotOlder`.

1. tools/release/util.go:21 `const baseVersion = "1.4.0"` to `"1.5.0"` (tools/release/release_test.go uses the constant, no other edit).
2. docs/manual.md:3 already says `Version 1.5.0` (nothing to do).
3. CHANGELOG.md: turn `## [Unreleased]` (line 11) into `## [1.5.0] - <date>` with a summary paragraph, keep an empty `## [Unreleased]` above, and fix the content as in PROBLEM-2.
4. README.md:180-189 Status: version, date and the summary (see PROBLEM-3), plus README features (PROBLEM-1). Not in release.md.
5. docs/HANDOVER.md:28-30 ("1.4.0 is prepared, not tagged"). Not in release.md.
6. docs/release.md lines 19, 22, 23 (`1.4.0-dev`, `The 1.4.0 base`, `1.4.0~dev`): text only.
Then commit, `go run ./tools/verify -all`, `go run ./tools/release -version 1.5.0 -publish` (draft by default; push and merge are the owner's).

## Smoke test of CLI, MCP, LSP and DAP (fresh binary, small project, trusted in a temp HOME)

- Build: `pagezero build proj` builds (acme dialect for `!byte`); `pagezero test` shows 1 passed, 1 failed (an intended failing test), exit 1; Polish and English runs give the text of the settings language (see re-check).
- `pagezero run` was started once with `language = "pl"`; it starts VICE (x64sc through my wrapper was not in PATH for that one run, so it used the real audio device and no `-sounddev dummy`: my mistake in setup) and waits until VICE ends; I ended it by PID. The run command did not return, which is by design (waits for the emulator). Not repeated.
- MCP: `initialize` ok, `tools/list` gives 18 tools (project_info ... wait_stop), `memory_doc {"address":"$d020"}` returns the register text, `build` in an untrusted folder is refused with the File > Trust Project Folder text, in a trusted folder it runs (ok:false with errors for my first wrong source, the right text).
- LSP: `initialize`, `didOpen`, hover on `$d020` returns the memory documentation, `shutdown`/`exit` rc 0.
- DAP: `initialize`, `launch`, `setBreakpoints` (line 6), `configurationDone`, a `breakpoint` event (verified), `stopped` reason breakpoint, `stackTrace` gives `start+5` at line 6, `disconnect` response, process exit rc 0; no x64sc of mine was left (ps checked; other x64sc processes belong to other sessions).

## Checked, no issue

- Manual contents, links, version, section moves, section 25 coverage (re-check above); 228 menu paths in the manual against en.toml labels (2 exceptions, see PROPOSAL-4 and a Windows system path).
- Spec PL/EN: same 417 lines and 17 headings; code spans and numbers agree except translated placeholders.
- Menu names in the Polish spec (Edycja > Makra, Plik > Historia lokalna, Budowanie > Prawdziwy sprzęt, Debugowanie > Nagraj animację, Widok > Panele > Przepływ, Pomoc > Procedury do gier, Porównaj pakery, Mapa zmiennych, Przełącz scratchpad, Wstaw snippet, Prześwietlenie klatki and others) exist in pl.toml.
- Loanwords in the 1.5 strings (812 new lines since v1.4.0): snippet (15+), sprite (9), trackmo (3), breakpoint (existing) are consistent; no English sentences left in the new values (grep of common English words found only key names such as `target`, `file`, `body`).

## Not checked

- The Polish text of all 812 new pl.toml lines: read about a third (every third line) plus greps, not all.
- README comparison table cell by cell; THIRD_PARTY_NOTICES (Lucide icons of 1.5); disabled-reason coverage; Windows behaviour (reading only).
- `pagezero run` end to end with `-sounddev dummy` (one run with the wrong setup, see smoke); MCP `run`/debug tools against a real VICE; LSP build on save; DAP with a conditional breakpoint or stepping.
- Whether `go run ./tools/release -changelog` output matches what I propose; the release tool was only read, not run.
