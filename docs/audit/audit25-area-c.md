# Audit 25, area C (CLI, strings, CHANGELOG, manual and README; re-check of audit 24 area C)

Branch f41-audit-c from f27-int. Read-only except this file. No GUI run. `pagezero` was built from this tree. Every subcommand (`build test run mcp lsp dap help`) and the window mode were run with `-h`, `--help`, `help <sub>`, `help help`, a bad flag, a bad flag value, a missing flag value and extra folders, with an open pipe on standard input (Python `subprocess`, `os.pipe`, 15 s timeout), in English and Polish. Polish was run twice: `LANG=pl_PL.UTF-8` with a temporary `HOME`, and `[ui] language = "pl"` in `settings.toml` (`LANG` English). One language per run.

## Re-check of audit 24 (area C)

- PROBLEM-1 (mcp/lsp/dap usage errors mix two languages): FIXED. `mcp -bogus`, `lsp a b`, `dap a b`, `mcp /nonexistent` print one language in EN and PL, in both ways of setting Polish.
- PROBLEM-2 (promise of "kept in local history" when it is off): FIXED. `save_undo_msg_off`, `ext_save_newer_msg_off`, `ext_reloaded_lost_off` and `save_multi_undo_off` exist, EN and PL, and `histKeeps` picks the text; the manual says "when local history is on and the file is at most 2 MB". See PROPOSAL-1 below for an edge.
- PROPOSAL-1 (usage on flag errors): FIXED. `build`, `test`, `run` print the error line and the usage, exit 2. Window mode prints the error and a hint, and manual 3.4 now says exactly that.
- PROPOSAL-2 (broken link, no Save As): FIXED. `saveAsks` calls `saveAsToast` with the `Save As` action; the text carries the link target.
- PROPOSAL-3 (`save_undo_title`): FIXED ("Overwrite the outside version?" / "Nadpisać wersję z zewnątrz?").
- PROPOSAL-4 (typo hint): FIXED. `pagezero bild`, `biuld`, `tset`, `hlep`, `mpc` print `"bild" is not a command. Did you mean "build"? Opening it as a file.` (Polish when the language is Polish); with a file `bild` present, or a folder `build`, no hint. The window still opens.

Exit codes: every `-h`, `--help`, `help`, `help <sub>`, `help help` exits 0; every bad flag, bad value, missing value, extra folder, `help nosuch`, `help a b` exits 2. `mcp`, `lsp`, `dap` with a bad flag or help never wait for input. `lsp help` and `lsp bild` wait for the editor on standard input, as a server does (the folder is only a fallback).

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 5.

- The audit-24 fixes all hold; the CLI is one language per run in every case tried.
- Strings, manual and README agree with the code. One CHANGELOG bullet is over the 400-character rule.

## New items

- PROBLEM-1 CHANGELOG Unreleased, Fixed: the bullet "The find bar (replace field, filter, Replace in Files) is reachable by Tab. Buttons that act on a selected item are off ..." is 425 characters (limit 400) and holds four unrelated fixes (find bar, empty-list buttons, focus after a question, Tab in Examples and Tools). Split it, or cut it to the user-visible part. Size S.
- PROPOSAL-1 `histKeeps` decides the "kept in local history" promise from the size of the tab text, but the version that save and `Overwrite` keep is the file on disk (`histBeforeSave`, `histKeepFileBG`). When the outside version is over 2 MB (or has a NUL byte, `localhist.Skip`) and the tab text is small, the question still says the version is kept. Rare. Use the size of the file on disk (`os.Stat`) for the save questions; keep the buffer size for the reload message. Principle 4.5.
- PROPOSAL-2 The typo hint (`Did you mean ...? Opening it as a file.`) is in neither manual 3.4 nor the CHANGELOG. Principle 1.6. One sentence in 3.4 is enough.
- PROPOSAL-3 CHANGELOG grouping: two Fixed bullets are about Tab in dialogs (first bullet: New Project, Routines, REL form; last bullet: Examples, Tools, Emulators), and the first one also carries an unrelated sentence on symbolic links in exports. Merge the Tab bullets; move the link sentence to the saving bullet.
- PROPOSAL-4 Window mode `pagezero -h` and `--help` print the usage on standard error (exit 0), while `pagezero help` and `pagezero <command> -h` print on standard output. `pagezero -h | less` shows nothing. Manual 3.4 says the command help goes to standard output but is silent on this one. Print on standard output for `-h`, or say it in the manual.
- PROPOSAL-5 Polish names local history in two orders: "w lokalnej historii", "lokalna historia ją zachowa" (`ext_reloaded_lost`, `ext_save_newer_msg`, `save_undo_msg`: "historii lokalnej") against the menu "Historia lokalna" and the new `_off` texts. Principle 5.4. Use "historia lokalna" everywhere.

## Checked, no issue

- Strings added since 89a3724e (EN and PL) read as a native reviewer: `save_multi_*`, the `_off` variants, `err_link_missing`, `err_file_too_large`, `cli_err_more_folders_server`, `cli_err_lsp_transport`, `cli_err_no_root`, `cli_err_no_toml`, `cli_typo_hint`, `save_undo_title`. Each says what happens and the next step; no concatenation; the Polish is grammatical. Run in the real binary: `mcp`/`dap` in an empty folder, `lsp --stdio`, `lsp --port=1`, both languages.
- CHANGELOG Unreleased as the 1.5.0 note: Added, Changed, Fixed with sensible groups; intro matches the content; no duplicate bullet; no contradiction between the "Changes made outside the editor" Added bullet and the Fixed save bullets (they cover different things); cursor, tile preset, process group, Ultimate password (consent says plain text, `Clear` asks first) match code and manual. All bullets are 400 characters or less except PROBLEM-1.
- Manual: every section touched since fc053f4d (3.4, Examples and Tools Tab, Encyclopedia, toasts and dialogs, 9.6 outside changes and Saving, 10.1a link, Ultimate 17) matches the code: 1 MB (`extHashMax`) and 2 MB (`localhist.MaxFileBytes`), `Follow the file to <name>`, the consent texts and buttons. Contents list: every numbered heading is in it, and every anchor resolves (script).
- README "New in 1.5": every manual anchor resolves, and the bullets agree with the CHANGELOG.

## Not checked

- The running app: no dialog, toast or Settings row was opened; new questions judged from code and strings.
- Real Windows `cmd` or PowerShell run of the CLI.
- Whether new texts fit a 600 px window (area B).
- `tools/verify`, bench, release build; `docs/HANDOVER.md`.
- Claims in manual 9.6 about 2-second file systems were read against the code, not run on such a file system.
