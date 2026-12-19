# Audit 19, area C (documentation and whole-app consistency; re-check of audit 18 area C)

Worktree, branch f35-audit-c from f27-int (7d75becc). Read-only except this file.

## Re-check of audit 18 (area C)

- BUG/PROBLEM-1 (a working breakpoint edited to a refused setting stayed live): FIXED. Live against real VICE (x64sc with `-sounddev dummy` through a wrapper, temp HOME, `pagezero dap`): a point with `X == 5` stops; edited to `BOGUS == 1` the response says `verified: true` (VICE has not been asked yet), then a `breakpoint` event follows with "VICE did not accept the condition ...", `verified: false`. After `continue` the program no longer stops there (waited 5 s), so the old point is gone from VICE. A corrected condition `X == 9` answers verified, sends a `breakpoint` event and stops. A hit condition `often` and a log message `x={` give unverified answers and events at once. One race: a stop of the old point can still arrive between the response and the refusal event (seen once, harmless).
- PROBLEM-2 (tab word in Polish): PARTLY FIXED. The decision went the other way from the audit's proposal: a tab is "zakładka" everywhere in menus, commands, `tab_close_right`, `why_one_tab`, `toml_follow_dirty`, `a11y_tabs_*`. NOT FIXED in three strings, and the guard test has a hole, see New items PROBLEM-1.
- PROPOSAL-3 ("(s)"): FIXED in en.toml (no "(s)" left). NOT FIXED in the generated README of a .prg import (`internal/prgimport/readme.go`: "jump(s) or branch(es)", "place(s)", "indirect jump(s)", "instruction(s)", "line(s)") and elsewhere, see New items PROBLEM-2.
- Real plurals: read every `[[Key:...]]` string and every `_one/_few/_many` family for 1, 2, 5, 12, 22 in EN and PL (throwaway test, removed). All forms are right (bajt/bajty/bajtów, użycie/użycia/użyć, 12 and 22 correct). One EN gap: `rename_done_skipped` "1 file skipped because they changed" (see PROPOSAL-1).
- PROPOSAL-4 (build messages and config keys): FIXED as far as the audit asked: `bld_source_file`, `bld_zpasm_assumed_acme`, `bld_pack_no_start`, `pc_no_entry`, `pc_row_nostart` now say what to do in words first ("in the target") and name the key in backticks after it. `lh_move_failed` now says why and the next step ("Rename a file back to see them").
- PROPOSAL-5 (release help, README): FIXED. `go run ./tools/release -h` prints one `-prerelease` entry and says a final release such as 1.5.0 is not a pre-release; README Features row lists DASM.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 5.

- The edited-to-refused breakpoint is fixed and works against real VICE.
- The "karta" ban is incomplete: the guard test only looks for words starting with "kart", so "karcie" slips through (3 strings).
- "(s)" is gone from the locale files but not from the generated README of a .prg import, assembler error text and a few other user-visible strings.
- The rename follow-through of audit 17-18 (pagezero.toml paths, vars.toml, game tests, debug info) is in neither the manual nor the CHANGELOG.
- The inline plural expander is robust: no panic in any probe.

## New items

- PROBLEM-1 Polish: "karta" for a tab is still in `toml_open_dirty` ("pagezero.toml ma niezapisane zmiany w swojej karcie: zapisz ją lub zamknij"), `off_other_running_tl` ("anuluj go na karcie Oś rastra") and `off_other_running_vic` ("na karcie Linie VIC"). The guard `TestPolishTermChoices` (internal/i18n/polish_test.go, `hasKartWord`) tests the prefix "kart", but the case forms of "karta" are "karcie", "karty", "kart", "kartę"; "karcie" starts with "karc", so the test passes while the strings break the one-word rule (ux-principles 5.4). Fix: say "zakładce" in the three strings and test the stem "karc" too (keep the SD card keys exempt). Size S.
- PROBLEM-2 "(s)" is still written for the user outside en.toml. The generated README.md of a .prg import (`internal/prgimport/readme.go`, lines 15, 17, 21, 29, 59: "jump(s) or branch(es)", "place(s)", "indirect jump(s)", "instruction(s)", "line(s)"; the same file already has a `count` helper that does it right for other lines); assembler errors "macro X takes N argument(s), M given" (`internal/zpasm/dir_acme.go:561`, `dir_tass.go:550`); the sprite export comments "Sprite pointers of N sprite(s)" (`internal/tools/sprites.go:103,113`, written into the user's source); import notes "N assembler file(s)", "N project(s)" (`internal/foreignproj/cbmprg.go:126`, `c64studio.go:385`); the fallback text in `internal/lang/mcassist/mcassist.go:110` ("byte(s)"). Principle 2.2 forbids "element(y)". Fix: use `count(n, "x", "xs")` or one/other wording. Size S.
- PROBLEM-3 Manual and CHANGELOG do not say that renaming or moving a file in the explorer updates the paths in pagezero.toml (a `toml_follow_*` feature that v1.4.0 does not have), in `vars.toml` and the game test, and in the debug info and address map, nor what the user sees when a path could not be updated (tab with unsaved changes, `tests/` or `vars.toml` renamed, the message `side_follow_*` and `lh_move_failed`). The manual's explorer text (section 6, "Right-click: ... rename ...") and 9.3/9.4 only cover bookmarks and local history; the CHANGELOG has one line for breakpoints. Principle 1.6 asks for both. Fix: one CHANGELOG bullet under Added or Changed and two sentences in the explorer section. Size S.
- PROPOSAL-1 EN/PL wording. `rename_done_skipped` EN reads "1 file skipped because they changed" for one file (the verb is fixed to the plural); Polish `rename_done_skipped` still uses the label style ("użycia 2 w plikach: 3; pominięto pliki: 1") while its siblings `rename_done` and `rename_confirm` now have real forms ("2 użycia w 3 plikach"); `rename_confirm` with no files left says "the other 0 files are written to disk and cannot be undone". Use `[[Skipped:file was|files were]]` and a plural form for the Polish text.
- PROPOSAL-2 No test guards the inline plural syntax. A translator typo ("[[Cuont:x|y]]", a missing or extra form) is silent: an unknown key or a non-number counts as 0 and gives the last form. I checked all 57 uses with a script: every key is a placeholder of the same message, EN has two forms and PL three, none is wrong today. A test that does the same check keeps it so.
- PROPOSAL-3 `expandPlurals` (internal/i18n/i18n.go) runs after the template, so a value that holds the syntax is rewritten: `TF("explorer_moved", Name: "[[Count:a|b]]")` prints "Moved 2 items to b" (a file called like that is unlikely but possible). An unbalanced or non-plural "[[" such as a `[[tiles]]` entry stops the scan, so a plural after it in the same message would stay raw (no message has both today). Probes: 12 templates (missing key, text value, float, nil, negative, nested `[[N:[[N:x|y]]|z]]`, unclosed, empty, four forms, a colon inside a form) x 8 data shapes, EN and PL: no panic, output is the last or the matching form.
- PROPOSAL-4 CHANGELOG Unreleased has no line for these audit 18 changes: tooltips wrap inside the window, Examples and the editors fit 600 px, missing tool or setting messages offer Open Settings or Open Tools, a second dialog cannot open on top of one, import warnings and the rename messages use real plurals, the Polish tab word is "zakładka". Two or three "Fixed" bullets (each under 400 characters) are enough. All 34 existing bullets are at most 400 characters and in user language.
- PROPOSAL-5 Release dry run gaps. `go run ./tools/release -os macos -version 1.5.0 -linux-tests=false -mac-bench=false` (no publish, no tag, no push) built a universal app in 53 s: `lipo` x86_64 + arm64, ad-hoc `codesign --verify` valid, bundle binary reports "pagezero 1.5.0", DMG `hdiutil verify` valid, SHA256SUMS written, nothing outside the ignored dist/ changed (I deleted dist/release/1.5.0 after). Gaps: `baseVersion` is still 1.4.0 and CHANGELOG has no `## [1.5.0]` section (publish would stop at its checks; known step of docs/release.md); the amd64 slice is not run unless `PZ_RELEASE_ROSETTA=1`; `-changelog` prints 349 lines with internal commits ("Allow loanword panel names in Polish", "Rules: ...") that docs/release.md tells you to drop. The universal binary is 62 MB, against a 40 MB budget that I read as per architecture (not measured per slice).

## Checked, no issue

- Polish plural families for 1, 2, 5, 12, 22 (bajt, komórka, użycie, instrukcja, skok, miejsce, plik, krok, wersja, połączenie, badline...), all `[[Key:...]]` strings in EN and PL, `_one/_few/_many` families in EN and PL (610 rendered lines read).
- Strings changed since 8e1815a3 (98 EN, 100 PL lines): next steps present (`ultimate_err_*`, `status_mega65_openroms`, `status_stop_file_gone`, `side_follow_*`, `lh_move_failed`); Polish grammar of the new strings is right apart from PROBLEM-1 and PROPOSAL-1.
- `pagezero --version` prints the version; `go run ./tools/release -h` text for `-prerelease`; README Features row has DASM.
- `go test ./internal/i18n` passes (with my throwaway test removed).
- Processes: `pagezero dap` and x64sc ended each run (`pgrep` shows none of mine).

## Not checked

- The window's own breakpoint dialog for the refused edit (DAP and the shared `syncLocked` only; the IDE harness test exists).
- A Windows or Linux release build, the Linux test container, the macOS bench in the bundle, signing with a real identity, `-publish` and `-publish-only`.
- Whether a hit condition refused by VICE itself (not by the DAP parser) can happen: DAP validates the count first, so the `Ignore` branch of `syncLocked` was only read.
- The full test suite, `go run ./tools/verify` and the bench.
