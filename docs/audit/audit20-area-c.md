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
