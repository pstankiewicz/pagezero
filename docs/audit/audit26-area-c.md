# Audit 26, area C (CLI, strings, CHANGELOG, manual and README; re-check of audit 25 area C)

Branch f42-audit-c from f27-int. Read-only except this file. No GUI run. `pagezero` was built from this tree and run with `-h`, `--help`, `help`, `help <sub>`, `help help`, `<sub> -h` for `build test run mcp lsp dap`, `help nosuch`, a bad flag and `lsp a b`, standard input from `/dev/null`, output split into standard output and standard error, in English (`LANG=en_US.UTF-8`) and Polish (`LANG=pl_PL.UTF-8`), with a temporary `HOME`. The README anchors were resolved by script against `docs/manual.md`.

## Re-check of audit 25 (area C)

- PROBLEM-1 (CHANGELOG bullet over 400 characters): FIXED. The longest Unreleased bullet is 396 characters (Changes made outside the editor); the find bar, empty-list buttons and focus-after-question fixes are three short bullets. `go test ./tools/release` (changelog and manual tests) passes.
- PROPOSAL-1 (`histKeeps` used the tab size for the save questions): FIXED. `histKeepsFile` stats the file on disk (size cap, regular file, `localhist.Skip` on the first 8 KB) and is used by `savechecks.go` and the save part of `extdisk.go`; the reload message keeps `histKeeps`. Tests in `savechecks_test.go` cover on, off, over 2 MB and binary.
- PROPOSAL-2 (typo hint not in the manual): FIXED. Manual 3.4 and the CHANGELOG both give the text and say the window still opens.
- PROPOSAL-3 (Tab bullets split): FIXED. One Tab bullet; the symbolic-link sentence is in the saving bullet.
- PROPOSAL-4 (`pagezero -h` on standard error): FIXED. `-h`, `--help`, `help`, `help help`, `help <sub>` and `<sub> -h` all print on standard output and exit 0 (all six commands, both languages); `help nosuch`, bad flags and `lsp a b` print on standard error and exit 2. Manual 3.4 says the same.
- PROPOSAL-5 (Polish word order of "local history"): FIXED. Every Polish text says "historia lokalna" (menu, `_off` texts, `ext_*`, `save_undo_msg`, `lh_*`); `polish_test.go` now rejects "lokalna histori" and its cases.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 1.

- All six audit-25 items hold. The CLI is one language per run and splits output and errors by stream as the manual says.
- CHANGELOG Unreleased, README "New in 1.5" and `docs/release.md` agree with each other and with the code. The only stale text is in `docs/HANDOVER.md`, outside what the release step updates.

## New items

- PROPOSAL-1 `docs/HANDOVER.md` is still a 1.4 document in four places that `docs/release.md` step 1 does not cover (it names only the "Current state" list): (a) the first line, "State of PageZero as of 2026-12-15 (branch `f24-release`)"; (b) the History table has no 1.5 row (`f27-int` and its `f2x-*` branches, `docs/roadmap-1-5.md`); (c) the code map (section 4) never mentions `internal/cli`-style commands `mcp`, `lsp`, `dap`, `internal/lspserver`, `internal/dapserver`, `internal/localhist` or `internal/varalloc` (a grep for mcp, lsp, dap finds nothing); (d) the Budgets section reports the binary size and RAM of 1.1 and 1.2 ("measure again on release-1.2"). A person who continues from HANDOVER will not find the 1.5 servers or local history. Add the row, the header date and the packages when the release step edits the file, and add "History table and code map" to `docs/release.md` step 1. Size S.

Not reported, covered by the release step as written: `baseVersion` is still `1.4.0`, README "Status" still says 1.4.0 (2026-12-15), the HANDOVER "Current state" list has no 1.5 entry, and the CHANGELOG has no `[1.5.0]` section yet. The manual already says 1.5.0.

## Checked, no issue

- CHANGELOG Unreleased as the 1.5.0 note: the intro matches the content; Added, Changed, Fixed groups are sensible; one topic per bullet, all at most 400 characters; no duplicate; the "Changes made outside the editor" bullet and the Fixed save bullets cover different things; cursor wording, tile presets 4x2 and 2x4 (manual 7, line about `4x2`, `2x4`), process group, breakpoint refused setting, Ultimate password text match code and manual.
- README "New in 1.5": every `docs/manual.md#...` anchor resolves; every bullet has a CHANGELOG counterpart; section numbers (3.4 to 3.7, 7.8c, 8.5, 8.13, 8.14, 9.3 to 9.5, 10.2, 11.2, 12.2, 12.3, 17.1) match the headings.
- Manual 3.4: exit codes, standard output and standard error, typo hint and 1000-character cap agree with the binary. Key bindings for bookmarks (Alt+Shift+H, Cmd+Alt+Shift+H) agree between CHANGELOG, manual section 9.3 and the shortcut table.
- `docs/release.md`: the 1.5 flow (version, manual version, README Status, HANDOVER, changelog section, `-publish`) is consistent with `tools/release`; the 400-character rule is stated.

## Not checked

- The running app (no dialog, toast or Settings row opened); Windows `cmd` or PowerShell run of the CLI.
- Whether new texts fit a 600 px window (area B).
- `tools/verify`, bench, release build.
- Claims in manual 9.6 about 2-second file systems (read against code, not run).
