# Audit 16, area C (documentation and whole-app consistency; re-check of audit 15 area C)

Worktree, branch f32-audit-c from f27-int (e28ede00). Read-only except this file.

## Re-check of audit 15 (area C, 5 items)

- PROBLEM-1 (`av_why_too_big`, "starej wersja"): FIXED. pl.toml:4902 now reads "plik {{.Name}} jest za duży w {{.Side}} wersji" ("w starej wersji", "w nowej wersji"), correct with the genitive/locative values of `av_side_old` and `av_side_new`.
- PROBLEM-2 (`xt_purpose_d64copy`, "Build > Prawdziwy sprzęt"): FIXED. pl.toml:4595 says "Budowanie > Prawdziwy sprzęt > Zapisz dysk na 1541"; `menu_build_hardware` and `cmd_hw_disk1541` exist with those texts. A guard now exists: `TestMenuPathsNameRealMenus` (internal/i18n/menupath_test.go) checks every "Menu > Item" path in both locales against the top-level menu titles. `go test ./internal/i18n` passes.
- PROPOSAL-1 ("w celu"): FIXED. The five strings now say "w ustawieniach celu" (pl.toml:1230, 1235, 3539, 4567, 4579); no "w celu" left.
- PROPOSAL-2 (zpasm message only for an indented directive): FIXED. Live, `pagezero build` on a source with no dialect sign: `.byte 1,2`, `.text "a"` and `.word start` at column 1, `  .byte 1,2` indented, and `label .byte 1,2` all give "... is a 64tass directive, but this source has no dialect sign, so it was read as ACME syntax. Add a .cpu line ... or set assembler = "64tass" on the target." (the column of the column-1 case points at the operand, 3:7, not at the directive; cosmetic, not reported).
- PROPOSAL-3 (CHANGELOG developer detail, repeated items): FIXED. `awk` over the Unreleased section (lines 11-72): no entry over 400 characters; no command ids, package names or test gates; the Settings change is once (Changed); the Fixed list has only things that exist in 1.4.0 (acceptance of "Replaced N matches" strings, screen-reader tree, drive_code message, info columns, question box, manual contents) plus the emulator process group, which affects 1.4.0 too. The "Stacked bottom panels" and Variables Map repeats are gone.

None regressed.

## New items

(Written after the fresh look below.)
