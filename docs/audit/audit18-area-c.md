# Audit 18, area C (documentation and whole-app consistency; re-check of audit 17 area C)

Worktree, branch f34-audit-c from f27-int (8e1815a3). Read-only except this file.

## Re-check of audit 17 (area C)

- BUG-1 (a refused condition could not be repaired in the same session): FIXED for the first refusal. Live against real VICE (x64sc with `-sounddev dummy`, temp HOME, `pagezero dap`): condition `BOGUS == 1` (refused by VICE: "VICE did not accept the condition ...", `breakpoint` event after the build), then `setBreakpoints` with `X == 5` on the same line answers `verified: true` and the program stops there (`stopped`, reason breakpoint, frame `loop+4`). Hit condition `often` ("is not a count ...") then `3`: verified, stops. Log message `x={` ("logpoint template has a { without }") then `x={X}`: verified, and `output` events `x=$01`, `x=$02`, ... follow. Window path: `go test ./internal/ide -run 'Refused|Breakpoint'` passes (`TestRefusedBreakpointSettingsCanBeCorrected`: refusal, corrected condition clears `Err`, `AddBreakpoint ... cond="A == 2"` reaches the debugger); `./internal/dapserver` and `./internal/i18n` pass. The repair works the other way round only partly, see PROBLEM-1.
- PROBLEM-1 (bookmark and tab both "zakładka"): FIXED. Bookmark strings now say "zakładka w kodzie" in the Edit and Go menus, the View menu, the panel title, `bm_*` (count, close, remove, rename, prompt, empty text), `status_bm_*` and `toast_bm_removed`. Tab strings are unchanged ("Zamknij zakładkę", "Następna zakładka", gfx tabs). No leftover short bookmark form in pl.toml.
- PROBLEM-2 (`flow_lane_title` "263 linii"): FIXED. `flow_lane_lines_one/few/many` ("1 linia", "263 linie", "312 linii") feed the title; EN has the same three keys (all "lines").
- PROPOSAL-1 (snippet "punkt zatrzymania"): FIXED. `snip_body_*` say "numer pola", "za dużo pól do wypełnienia", "pole wewnątrz wartości domyślnej". No "punkt zatrzymania" left in snippet strings.
- PROPOSAL-2 (terms): FIXED for the listed ones. "zero page" is gone from pl.toml ("Baza strony zerowej", "Nie używa strony zerowej.", "Strona zerowa"). "stacja" is used for the 1541 and the drive code everywhere; "napęd" has no hit. "instrukcja" is used everywhere (Flow, X-ray, scratchpad, mc_*, var_bad_name); "rozkaz" has no hit.
- PROPOSAL-3 (manual 3.4 Output summary text): FIXED. The manual now prints `main: build failed, errors: 2, warnings: 0.` and says the summary of a failed build goes to standard error. One leftover: "Test messages are in English unless the language in the settings says otherwise" contradicts the new Language paragraph (system language counts too), see PROPOSAL-1 below.
- PROPOSAL-4 (CHANGELOG): FIXED. CLI bullet says "language of the app: `[ui] language` ..., else the system language"; bookmarks and local history bullets mention renames and moves; a bullet for the Git panel at narrow widths exists; a bullet for breakpoints following renames and for repairable settings exists.
- PROPOSAL-5 (manual 9.3, 9.4 rename sentence): FIXED. 9.3 "its bookmarks go with it"; 9.4 "Renames and moves ... moves with it, in the background ... If the history cannot be moved, a message says so".
- Manual 3.7 "until the setting is fixed": true for the first refusal, not true when a good setting is edited into a refused one (PROBLEM-1).

Regressed: nothing. Not fixed: nothing from the list; one gap in the new behaviour (PROBLEM-1).

## Key findings

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 5.

- Everything from audit 17 area C is fixed and nothing regressed. The first-refusal repair works against real VICE for condition, hit condition and log message.
- The reverse case is open: a live, working breakpoint edited to a setting that VICE refuses keeps the old setting and reports nothing.
- Polish still has two words for the editor tab ("zakładka" and "karta").

## New items

- PROBLEM-1 DAP and window: editing a working breakpoint into a refused setting is silent and the old setting stays live. Live (x64sc, `-sounddev dummy`, temp HOME): `setBreakpoints` line 7 with `X == 5`, run, stop (fine); continue; `setBreakpoints` the same line with `BOGUS == 1` answers `verified: true`, no `breakpoint` event follows (waited 8 s), and the program stops again at once because VICE still holds `X == 5`. The same with a log message: a point with a hit count `3` edited to the bad log `x={` is answered unverified, but the program stops there as a plain breakpoint (the old point was left in VICE, the ignore count was cleared). In `syncLocked` (internal/ide/debug.go, the `b.Condition != a.cond` and `b.Log != a.log` branches) a refusal sets `Err` but leaves the applied point as it was. This contradicts manual 3.7 ("is not applied: the breakpoint stays unverified, is not set") and the window shows an error on a breakpoint that still fires. Fix: on a refused change remove the applied point (or disable it) so the state matches "unverified, not set", and have the DAP answer and `breakpoint` event say so. Size S. The window shares the path (tested only in the harness for the repair direction, not for this one).
- PROBLEM-2 Polish: an editor tab is "zakładka" in the commands ("Zamknij zakładkę", "Następna zakładka", "Poprzednia zakładka", graphics tab commands, pl.toml:353, 468-469, 491-492) but "karta" in `tab_close_right` ("Zamknij karty po prawej"), `why_one_tab`, `palette_why_gfx`, `replace_open_gfx`, `why_git_no_hunk`, `why_needs_prg`, `a11y_tabs_*` and the new `toml_follow_dirty` ("w swojej karcie ... Zapisz kartę"). Two words for one thing (ux-principles 5.4), and "zakładka" is now the bookmark word, so a user reading "Zamknij zakładkę" next to "Zamknij zakładki w kodzie" has to guess. Fix: one word for tabs, "karta" (the commands "Zamknij kartę", "Następna karta", "Poprzednia karta"), now that bookmarks own "zakładka w kodzie". Size S (about 7 strings and tests that name them).
- PROPOSAL-1 Manual 3.4 Output: "Test messages are in English unless the language in the settings says otherwise" no longer matches the Language paragraph (system language counts too, and messages follow the app). Say "Messages follow the language described above".
- PROPOSAL-2 CHANGELOG Unreleased: the CLI bullet is 412 characters (limit 400). Drop "On Windows use `start /wait` to wait for the result" (it is in manual 3.4) or shorten the summary.
- PROPOSAL-3 Strings with "(s)": EN `prgp_warn_overlap` "{{.N}} jump(s) lead into ...", `prgp_warn_bad_opcode` "{{.N}} place(s) ...", `toml_follow_done` "Updated {{.Count}} path(s) ..."; the Polish versions dodge the plural with "Skoki w liczbie 1 prowadzą", "Miejsc w liczbie 1 ... nie jest", "Zmieniono ścieżki ... (liczba: N)" and "{{.From}} to teraz {{.To}}" reads as a definition. ux-principles 2.2 says not to write "element(y)"; use the plural helper (one/few/many) as `flow_lane_lines_*` does.
- PROPOSAL-4 Messages that name a raw config key or give no next step (principle 2.5): `bld_source_file` ("fix sources in pagezero.toml"), `bld_zpasm_assumed_acme` (`assembler = "64tass"`), `bld_pack_no_start` / `pc_no_entry` / `pc_row_nostart` ("pack_start"); these are keys the user does edit in the file, so it is not a violation of "never set tools.vice" but an Open pagezero.toml action would help. `lh_move_failed` ("Local history of some renamed files stays under the old names.") says what happened but not what to do or where the old versions are.
- PROPOSAL-5 Release help and README. `go run ./tools/release -h` prints "(default true)" twice for `-prerelease` and the text reads as if 1.5.0 would be a pre-release; the code makes it false for 1.x (docs/release.md says so at line 219, the flag text does not). README "Features" row "Languages and assemblers" lists four assemblers plus zpasm but the comparison table says "Six assemblers" (DASM missing from the row).

## Fresh look

- (a) Strings of audits 15-17 (`git diff 9cbdbedb -- en.toml pl.toml`, 104 + 164 lines changed): read EN and PL. Messages that failed now name the next step: MEGA65 ROM, dialect image, Ultimate address ("Open Settings, choose Settings file ..."; the Polish "Plik ustawień" is the real label), `bld_source_file`, `toml_follow_dirty` and `toml_follow_failed` ("Fix the paths in it by hand"), `cli_err_assembler`. Grammar is right in the new Polish (stacja/instrukcja/strona zerowa, "Wskaż go ponownie", `av_why_too_big` with inflected side "starej/nowej", `dbg_tde_message`, `mc_*`). Items: PROBLEM-2, PROPOSAL-3, PROPOSAL-4. `status_no_ultimate` points to manual section 17, which is the Ultimate chapter: true.
- (b) CHANGELOG Unreleased read top to bottom: user language, no duplicate bullet, no developer detail, no entry in Fixed that is a 1.5-only feature (the refused-settings bullet is 1.4.0 behaviour: v1.4.0 already set `Err` on a refusal; drive code, "Replaced 1 match" and the narrow-window items exist in v1.4.0). One entry over 400 characters (PROPOSAL-2). The sentence "a corrected setting is accepted in the same session" is true for the first refusal only (PROBLEM-1).
- (c) README "New in 1.5": all 8 bullets match the CHANGELOG and every manual anchor exists (checked each `docs/manual.md#...` link). Comparison table claims about PageZero match the code and CHANGELOG (1541 drive code debugging, scratchpad-free rows); the other tools' columns were not re-verified. Status still says 1.4.0, which is right until release (release.md step 1 lists it).
- (d) docs/release.md "Publishing a release": the steps are clear (baseVersion, manual Version line, README Status, HANDOVER, CHANGELOG section, clean tree, `-publish`). State today: `baseVersion` is 1.4.0, manual says 1.5.0, README Status says 1.4.0, so the 1.5.0 bumps are still to do: `baseVersion`, README Status, HANDOVER, dated `## [1.5.0]` section in CHANGELOG. Gaps: PROPOSAL-5 only. The doc does not say that the README heading "New in 1.5" and the CHANGELOG summary paragraph stay as they are; harmless.

## Checked, no issue

- Polish plural families for bookmarks and Flow lines (1 linia, 2-4 linie, 5+ and 12-14 linii, 263 linie).
- Polish "zakładka w kodzie" in every menu, panel title, status and toast for bookmarks; no short form left.
- Terms stacja, instrukcja, strona zerowa consistent (no "zero page", "rozkaz", "napęd").
- Manual 9.3 and 9.4 rename sentences; manual 3.4 summary text and stream (stdout/stderr).
- `go test ./internal/i18n ./internal/dapserver` and `./internal/ide -run 'Refused|Breakpoint'` pass.
- All processes I started ended (`pz dap`, x64sc); `pgrep` shows none.

## Not checked

- The window's own breakpoint dialog for PROBLEM-1 (only the shared code path and the harness test were read and run).
- Whether Polish "karta" or "zakładka" is the owner's preference for tabs (see PROBLEM-2; the owner decides).
- The other tools' columns in the README table; the full test suite and bench; the actual 1.5.0 build, signing and publishing; Windows and Linux behaviour.
