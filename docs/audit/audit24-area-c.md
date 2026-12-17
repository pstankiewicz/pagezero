# Audit 24, area C (CLI, strings, CHANGELOG and manual; re-check of audit 23 area C)

Branch f40-audit-c from f27-int. Read-only except this file. No GUI run. `pagezero` was built from this tree. Every subcommand (`build test run mcp lsp dap help`) and the window mode were run with `-h`, `--help`, `help <sub>`, `help help`, a bad flag and a bad flag value, with an open pipe on standard input (Python `subprocess`, `os.pipe`, 15 s timeout), in English and Polish. Polish was run twice: with `LANG=pl_PL.UTF-8` and with `[ui] language = "pl"` in a `settings.toml` under a temporary `HOME` (`LANG` English). One language per run.

## Re-check of audit 23 (area C)

- PROBLEM-1 (manual 3.4: help of `mcp`, `lsp`, `dap` is English): FIXED in the text. `build`, `test`, `run`, `help` and the window `-h` are now translated (`cli_usage_*`, `cli_flag_*`, `cli_err_*`, `cli_wflag_*`). Under PL, `-h`, `--help`, `help <sub>`, `help help`, `help`, `-bogus`, `-json=zz`, `-target` with no value, two folders, `help a b` print Polish only. No English leak in any of them. The manual says "one language per run, never a mix"; that is false for three cases, see PROBLEM-1 below.
- PROBLEM-2 (manual 10.1a relative link to `game-tests.md`): FIXED. No `](...md)` link in `docs/manual.md` that is not an `https://` URL.
- PROPOSAL-1 (usage errors English): FIXED for `build`, `test`, `run`, `help` and window mode. NOT FIXED for `mcp`, `lsp`, `dap`, see PROBLEM-1.
- PROPOSAL-2 (`katalog-projektu`): FIXED, now `folder-projektu`. The `lsp` text still says "Folder projektu podaje edytor; folder-projektu działa, gdy ..." (two spellings in one sentence; hyphen form is the placeholder). Cosmetic, not reported again.
- PROPOSAL-3 (9.6 "local history is on" for Follow): FIXED. 9.6 now says the content is known by the tab text (at most 1 MB, no local history needed) or by the hash on 2-second file systems. Matches `extFindMoved` and `extHashMax`.
- PROPOSAL-4 (`help help` exits 2): FIXED, exit 0 with the general help (EN and PL).
- PROPOSAL-5 (CHANGELOG stutter, overlapping bullets): FIXED. "Screen readers see the window as one app again ..." reads well. The duplicated breakpoint bullet is gone. No duplicate bullet in Unreleased (script), and none repeated from 1.4.0.
- PROPOSAL-6 (HANDOVER stale): not rechecked, belongs to release step 1.

Exit codes: all `-h`, `--help`, `help`, `help <sub>`, `help help` exit 0; every bad flag, bad value, `help nosuch`, `help a b` exits 2. No run waited for input, including `mcp`, `lsp`, `dap` with an open pipe. Manual 3.4 matches the help text, exit codes and section numbers 3.5 to 3.7.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 4.

- The audit-23 fixes hold, except that the `mcp`, `lsp` and `dap` error line is still English.
- The new save questions are clear and have verb buttons; one promise ("kept in local history") is false when local history is off.

## New items

- PROBLEM-1 The usage errors of `mcp`, `lsp` and `dap` mix two languages under Polish: `pagezero lsp: unknown flag "-bogus"` (English) followed by the Polish usage; `pagezero mcp: more than one project folder given` is English only (also `dap`). Manual 3.4 says "the usage errors (an unknown command or flag): one language per run, never a mix". Principles 1.6 and 2.1. Fix: put these two messages through i18n (`cli_err_unknown_flag` and `cli_err_more_folders` exist already and take the same fields), or narrow the manual sentence. Size S.
- PROBLEM-2 `save_undo_msg` says the outside version is "(kept in local history)" and manual "Saving" says "That version is kept in the local history". `histBeforeSave` and `histKeep` do nothing when local history is turned off in Settings (`s.lh.off`), and the version is also not in history if the reload happened without a kept copy. The user then overwrites the only copy after reading that it is safe. Principle 4.1 and 4.5. The same condition applies to the sentences in 9.6 "Keep mine ... the version found on disk stays in the local history" and "your edits go to the local history first". Fix: show the sentence only when local history is on (second text: "This overwrites the version changed outside the editor."), and add "when local history is on" in the manual. Size S.
- PROPOSAL-1 Manual 3.4: "A flag the command does not know prints the usage on the standard error and exits with 2." For `build`, `test`, `run` and the window mode only one line and the hint `Run "pagezero help" ...` is printed, no usage (`mcp`, `lsp`, `dap` do print the usage). Say "prints the error and a hint", or print the usage.
- PROPOSAL-2 `save_broken_link` ("Cannot save X: it is a link to a missing file. Use Save As to pick another place.") only sets the status line, with no toast and no `Save As` button, while the other failed-save messages (`error_save_folder`, `error_save_file`) come as a toast with a `Save As` action. The text names a command with no button next to it. Use `saveFailed`'s toast with the action. Principle 3.1 and 2.5.
- PROPOSAL-3 `save_undo_title` "Overwrite outside change" reads as if the outside change is being kept or written. The dialog replaces the outside version with the tab text; "Overwrite the outside version" says it. Same in PL ("Nadpisanie zmiany z zewnątrz" to "Nadpisanie wersji z zewnątrz").
- PROPOSAL-4 `pagezero bild` (a mistyped command) opens the window with "bild" as a file to open, by design (manual 3.4: a folder called `build` opens as `./build`). A user in a terminal who mistypes a command gets a window and no hint. Not a bug; consider printing a hint when the word is within one edit of a command and no such path exists.

## Checked, no issue

- Strings added since fc053f4d (`git diff fc053f4d -- internal/i18n/locales/en.toml pl.toml`), EN and PL, read as a native reviewer: `save_broken_link`, `save_link_*` ("Save"/"Zapisz", Cancel is the default), `save_ro_*` ("Save anyway"/"Zapisz mimo to"), `save_undo_*` (verb "Overwrite"/"Nadpisz"; see PROBLEM-2), `error_save_folder`, `error_save_file` ("zabezpieczony przed zapisem"), `save_as_action`, `save_mixed_eol` ("Mieszane końce linii zapisano jako CRLF."; value is LF, CRLF or CR), `write_link_outside` ("Not written."), the Ultimate password consent (plain text, not encrypted) and Clear dialog (`Remove`/`Keep`, `Usuń`/`Zostaw`), all `cli_*`. Each says what happens and the next step; no concatenation; Polish forms and loanwords (Neovima, VICE, breakpoint) fine; "zakładka" is used for editor tab.
- Save questions against `savechecks.go`: link outside project asks once per target, read-only asks once per tab, the answer saves by itself and continues the flow (quit, close, Build, Save All, `:wq`); a failed save names the folder or file (`TempError.Dir`) and offers `Save As`; mixed-EOL notice once per tab. Manual "Saving" (four bullets) matches the code.
- CHANGELOG Unreleased as the 1.5.0 note: Added, Changed, Fixed; no bullet over 400 characters (script); no duplicate bullet; user language; the cursor, rename, Ultimate password, command-line, outside-change, save and tile-preset bullets match code and manual (4x2/2x4 at manual 5878, Ultimate plain text at 6902, process groups at 7436).
- Manual: no relative `.md` link; 9.6 (Follow conditions, 1 MB, hash on 2-second file systems, Overwrite flows) matches `extdisk.go`.

## Not checked

- The running app: no dialog, toast or Settings row was opened or screenshotted; the new questions were judged from code and strings, not seen.
- Real Windows `cmd` or PowerShell run of the CLI.
- Whether the new texts fit a 600 px window (area B).
- `tools/verify`, bench, release build; `docs/HANDOVER.md` and README status (release step 1).
- Whether a read-only file really writes after `Save anyway` on every OS (not run).
