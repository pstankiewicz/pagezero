# Audit 23, area C (documentation and whole-app consistency; re-check of audit 22 area C)

Branch f39-audit-c from f27-int. Read-only except this file. No GUI run. The `pagezero` binary was built from this tree and every command-line subcommand was run with an open pipe on standard input (Python `subprocess`, 15 s timeout, none timed out), in English (`LANG=en_US.UTF-8`) and Polish (`LANG=pl_PL.UTF-8`, clean `HOME`).

## Re-check of audit 22 (area C)

- PROBLEM-1 (manual 9.6: `Keep mine` and the next save): FIXED. 9.6 now says the next save overwrites the disk version without a question, the disk version stays in local history, and a new change on disk asks again. Matches `extdisk.go` and the test.
- PROBLEM-2 (manual 9.6 and CHANGELOG: `Follow` after a move): FIXED. Manual says "renamed inside the same folder", history on, at most 1 MB, and that a move to another folder gives only the plain notice. The CHANGELOG bullet no longer promises a rename follow. Matches `extFindMoved` (one folder, 500 entries, `extHashMax`). One gap, see PROPOSAL-3.
- PROPOSAL-1 (EN `ext_follow`): FIXED. EN is `Follow the file to {{.Name}}`, the manual quotes the same text, PL `Śledź plik {{.Name}}` is unchanged.
- PROPOSAL-2 (Replace in Files exception): FIXED. The manual says it twice (toast rules and Confirmations), and it matches `modalBtn.enter`.
- PROPOSAL-3 (touch of a dirty tab needs local history): NOT FIXED as a statement. 9.6 still says "A file that is touched or rewritten with the same content gives no notice" without the condition for a tab with unsaved edits. The code (`extSameText`) uses the hash on coarse-timestamp file systems and `hDisk` otherwise. Low impact.
- PROPOSAL-4 (CHANGELOG screen reader wording): FIXED in substance; the new text reads in user language but has a stutter, see PROPOSAL-5.
- Keep mine, Follow conditions, line endings kept, refused writes, flows continuing: all five statements in 9.6 match the code.
- CLI help, English and Polish, every subcommand (`build test run mcp lsp dap help`):
  - `<sub> -h`, `<sub> --help` and `help <sub>` print the same text on standard output and exit 0, for all six; no waiting for input, including `mcp`, `lsp` and `dap` with an open pipe. FIXED.
  - `help`, `help -h`, `help --help`, `-h`, `--help` exit 0. A bad flag (`build -bogus`, `mcp -bogus`, `lsp -bogus`, `dap -bogus`) and `help nosuch` exit 2 with the usage on standard error. FIXED.
  - `mcp`, `lsp`, `dap` help is Polish under `pl_PL`, English otherwise. The new `cli_usage_*` strings read well; section numbers 3.5, 3.6 and 3.7 are the right headings.
  - Manual 3.4 describes the exit codes, the identical three help forms and "answered before a server starts" correctly. Two statements are wrong or unclear, see PROBLEM-1 and PROPOSAL-1.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 6.

- The audit-22 fixes hold; the new problems are in the manual: one false sentence about the language of the help, one relative link that is dead in the packaged copy.
- EN and PL strings added since fc053f4d are fine (see Checked).

## New items

- PROBLEM-1 Manual 3.4 (Language, about line 441) says "The help text of the commands stays English". That is true only for `build`, `test`, `run` and `help`. The help of `mcp`, `lsp` and `dap` is now translated (`cli_usage_*`) and is Polish under a Polish setting. A Polish reader gets Polish help for three commands and English for four. Principle 1.6 (the manual is true) and 5.4. Fix: either say "the help of build, test and run stays English; the help of mcp, lsp and dap follows the language", or translate the other help texts too (better, but a larger change). Size S for the wording.
- PROBLEM-2 Manual 10.1a (line 4572) links `[game-tests.md](game-tests.md)`. The opening of the manual says links to other documents point to the GitHub repository so that they work from the copy inside a package; `tools/release` copies `docs/manual.md` unchanged as `MANUAL.md` (DMG, zip), where `game-tests.md` does not exist. It is the only relative file link (14 others use the GitHub URL). Principle 1.6. Fix: use `https://github.com/pstankiewicz/pagezero/blob/main/docs/game-tests.md`. Size S.
- PROPOSAL-1 Usage errors (`pagezero: unknown command "x"`, `pagezero: build: unknown flag "-bogus"`, `Run "pagezero help" ...`) and the help of `build`, `test` and `run` are English only, also under a Polish setting; for `mcp -bogus` the first line is English and the usage below it Polish. The manual says messages follow the language, which the usage errors do not. Put them through i18n together with PROBLEM-1, or say so in the manual.
- PROPOSAL-2 PL `cli_usage_*` uses `katalog-projektu` while the rest of the Polish UI says "folder projektu" (122 uses of folder; `cli_open_no_cwd`), and the same string says "Folder projektu podaje edytor" and then "katalog-projektu". One term: `folder-projektu`. Principle 5.4.
- PROPOSAL-3 Manual 9.6 says `Follow` needs "local history is on". The code also follows a rename on a file system with 2-second timestamps without local history (`od.ext.hashed`). Say "or the content hash is known". Harmless understatement.
- PROPOSAL-4 `pagezero help help` exits 2 with `unknown command "help"`. `help` is in the command list of `help` itself. Exit 0 with the general help would be kinder.
- PROPOSAL-5 CHANGELOG Fixed: "Screen readers: screen readers see the window as one app again ..." repeats the words. "Screen readers see the window as one app again and get the size of each text line." The Changed bullet on renames and the Fixed bullet "Breakpoints keep their place when a file is renamed or moved" overlap (the first already lists breakpoints); drop the Fixed one or its first sentence.
- PROPOSAL-6 `docs/HANDOVER.md` "Current state" still says "1.4.0 is prepared, not tagged or published" and "`main` is 1.3.0", while `v1.4.0` exists. Release step 1 already says to update this list for 1.5.0; do it then. `docs/release.md` "Last full run ... `f4-sid-core`" is old too. `-h` of the window mode (`pagezero -h`) prints to standard error with exit 0; harmless.

## Checked, no issue

- Strings changed since fc053f4d (`git diff fc053f4d -- internal/i18n/locales/*.toml`), EN and PL: `ext_follow`, `settings_hw_ult_pw_consent_msg` (plain text and not encrypted; the PL "który" refers to the file, readable), the Clear dialog (`settings_hw_ult_pw_clear_*`: title, text, `Remove`/`Keep`, Keep is the default and Escape, matches the manual), `cli_usage_*`. Each says what happens and the next step; no concatenation; the Polish reads naturally.
- CHANGELOG Unreleased as the 1.5.0 release note: Added, Changed, Fixed; no bullet over 400 characters (checked by script); user language; the Ultimate and outside-change bullets match the code and manual. The Unreleased block is separate from the 1.4.0 block.
- Manual table of contents: 107 entries, all 104 numbered headings (levels 2 and 3) are listed with the same number and text, plus three unnumbered sub-entries (Commodore 64 Logo, Compare Packers, Debugging on the MEGA65) that exist as headings. Section order 1 to 25 is continuous. Every `](#...)` anchor resolves (script). The "Version 1.5.0" line is ahead of `baseVersion` 1.4.0, which the release test allows.
- `docs/release.md` against `tools/release/main.go` and `publish.go`: every flag it names exists with the same default (`-os`, `-version`, `-mac-identity`, `-win-cert`, `-win-timestamp`, `-mac-bench`, `-linux-tests`, `-changelog`, `-publish`, `-publish-only`, `-update-notes`, `-draft` true, `-prerelease` default by version, `-yes`); `tools/verify` steps and flags match (gofmt, vet host, windows, linux, `test -count=1 -p 1`, gioui, race, bench). Steps 1 to 5 still fit: README Status says 1.4.0 and HANDOVER is old, both are named in step 1.

## Not checked

- The running app: no dialog, toast or Settings row was opened; no real Windows `cmd` or PowerShell run of the CLI.
- Whether the new texts fit a 600 px window (area B).
- A real Settings `[ui] language = "pl"` file (only the `LANG` route was run); `tools/verify`, bench and the release build were not run.
