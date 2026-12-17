# Audit 20, area C (documentation and whole-app consistency; re-check of audit 19 area C)

Worktree, branch f36-audit-c from f27-int (d9c97810). Read-only except this file. No GUI run: strings, tests and docs were read; `go test ./internal/i18n ./internal/prgimport ./internal/zpasm` passes.

## Re-check of audit 19 (area C)

- PROBLEM-1 (Polish "karta" for a tab): FIXED. `toml_open_dirty`, `off_other_running_tl`, `off_other_running_vic` now say "zakładce/zakładka". `hasKartWord` tests "kart" and "karc" and keeps "kartridż" and the SD card keys exempt. The only "karta" left is "karty SD" in `xt_where_mega65_rom`.
- PROBLEM-2 ("(s)" outside en.toml): FIXED. `internal/plural/nosuffix_test.go` bans "(s)" and "(es)" in Go string literals; prgimport README, zpasm macro errors, sprite export comments, foreignproj notes and mcassist use real plurals. No "(s)" in templates, examples, the encyclopedia data or generated files. Left: the manual says "the `SYS` target(s)" (manual line 6719, see PROPOSAL-3). The "unresolved external(s)" text in toolchain testdata is the linker's own output.
- PROBLEM-3 (manual and CHANGELOG on rename follow-through): FIXED. The manual (explorer text, around line 3196) names `pagezero.toml`, `vars.toml`, game tests, and what a failed update looks like; CHANGELOG Changed has one bullet (under 400 characters). `docs/release.md` has the draft and Rosetta notes (lines 74, 90, 185-194).
- PROPOSAL-1 (`rename_done_skipped`, `rename_confirm`): FIXED. EN uses `[[Skipped:file was|files were]]` and a matching reason; PL has three forms for the count, the file and the reason; `rename_confirm` drops the "other 0 files" clause with `{{if .Closed}}`.
- PROPOSAL-2 (no test for the plural syntax): FIXED. `TestPluralGroupsConsistent` checks keys and form counts; `TestInlinePlurals` and `TestExpandPluralsEdgeCases` exist and pass.
- PROPOSAL-3 (plurals rewrote values): FIXED. Plurals are expanded before substitution; `TestTFValueWithPluralSyntaxIsKept` keeps a user value with "[[" as it is; an unbalanced "[[" stays text.
- Template cache: bounded (`maxPluralTemplates` = 1024, reset when full); `TestTFPluralTemplateCached` uses `AllocsPerRun`; a benchmark exists. FIXED.
- PROPOSAL-4 (CHANGELOG lines for audit 18): FIXED. Tooltip wrap, 600 px, Open Settings/Tools actions, one dialog at a time, real plurals and "zakładka" are in Fixed.
- PROPOSAL-5 (release dry run): `docs/release.md` now says the x86_64 slice runs only with `PZ_RELEASE_ROSETTA=1` and that `-changelog` is a draft to prune. `baseVersion` and the 1.5.0 section stay a release step. Not re-run.
- Known leftover (Polish double period after "samodzielnie" in the Tools window): NOT FIXED, and worse than a stray period, see New items PROBLEM-1.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 3.

- The audit 19 items are fixed; the plural expander, its cache and its tests are sound.
- Strings changed since 7d75becc read well in EN and PL; the new Ultimate rows and toasts are correct and Polish plural forms for 1, 2, 5 are right.
- Two gaps remain in the docs: nothing tells the user about the new Ultimate rows in Settings (manual, CHANGELOG), and a Tools window sentence is broken for MEGA65 ROM.

## New items

- PROBLEM-1 The Tools window builds a broken sentence for the MEGA65 ROM (the only tool with `Access: LocateOnly` and a `WhereKey`, `internal/extools/table.go:184`). `xtToolLines` (`internal/ui/xtools.go:415`) puts the whole `xt_where_mega65_rom` paragraph into `xt_locate_only` ("Commercial software: PageZero cannot install it. Locate {{.Where}}."). English reads "Commercial software: PageZero cannot install it. Locate MEGA65.ROM is copyrighted: copy it from ... which you must locate yourself." (it also calls a ROM "commercial software"); Polish ends in a double period ("samodzielnie.."), the known leftover. Ux-principles 2.1 and 3 (message says what to do). Fix: for a tool with a `WhereKey` show only the key text, or word `xt_where_mega65_rom` as a noun phrase and drop the final period. Size S.
- PROBLEM-2 The new Settings rows for the Ultimate (Settings > Real hardware: address, password with keychain, timeout, Test Ultimate connection, Clear Ultimate password) are not in the manual. Section 17 still says to write `host`, `password` and `timeout_seconds` in the settings file ("Write it in `password` once"), and section 17.1 describes the rows of TeensyROM, SD and 1541 only. The toasts `status_no_ultimate`, `ultimate_err_password`, `ultimate_err_timeout` now send the user to "Settings, Real hardware" and the first one to "manual, section 17", where no such rows exist. Principle 1.6. Fix: two sentences in section 17 naming the rows, Enter to save and Escape to cancel, the keychain note and the "no keychain" message. Size S.
- PROBLEM-3 CHANGELOG Unreleased has no line for the Ultimate settings rows (4ea3d7fc), for scrollable palette, snippet and macro lists with a count line ("1-8 of 62"), or for the toast actions that now respect an open dialog (partly covered by "a second dialog can no longer open"). Those are merged since audit 18. Principle 1.6. Fix: one Added bullet for the Ultimate rows and one Fixed bullet for the lists, each under 400 characters. Size S.
- PROPOSAL-1 `settings_hw_ult_edit_pw_hint` and `settings_hw_ult_pw_saved` say "keychain" also where `settings_hw_ult_pw_file` means plain text (Linux); the row shows the state, so only the hint is slightly off on Linux. Not worth a key unless the wording is revisited.
- PROPOSAL-2 `settings_hw_ult_seconds` is "{{.Seconds}} s" in EN and "{{.Seconds}} sek." in PL, while `settings_hw_ult_default` uses "s" in both languages: the Polish default row reads "domyślnie (10 s)" and the set row "10 sek.". Use one form.
- PROPOSAL-3 The manual still writes "the `SYS` target(s)" (line 6719); use "targets".

## Checked, no issue

- `git diff 7d75becc` of en.toml and pl.toml (about 48 PL lines): Ultimate rows and toasts, `findfiles_done_skipped_*` (one/few/many, PL "plik/pliki/plików"), `rename_*`, `music_free`, `palette_count`, `status_close_dialog_first`, `xt_key` (names the Locate button and the path box, which exist in EN and PL). All say what happened and what to do.
- CHANGELOG Unreleased (65 lines): no entry over 400 characters, no duplicate line; the rename follow-through is under Changed, not repeated. Every entry I checked against the code or the manual is true.
- README comparison table row for the Ultimate and the "New in 1.5" list: no wrong claim found (the Ultimate settings rows are not claimed there).
- Manual: palette and list scroll bars are described (around line 1658); explorer rename follow-through matches the `side_follow_*` messages.
- `go test ./internal/i18n ./internal/prgimport ./internal/zpasm`: pass.

## Not checked

- The running app: I did not open Settings, the Tools window or any dialog; the Ultimate rows were read from strings and the manual only.
- Whether the Polish and English toasts fit a 600 px window (area B).
- README Features and comparison claims against competitor documentation; the count "six assemblers" and the 1.5 feature list were not re-counted.
- The full test suite, `go run ./tools/verify`, the bench and a release build.
