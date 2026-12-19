# Audit 43, area C (texts and docs: locales, manual, CHANGELOG, README, release, Gio notes; re-check of audit 42 area C)

Branch f59-audit-c from f27-int (0d7bab03). Read-only except this file. No GUI run, no CLI probe. Method: key and placeholder parity of `en.toml` and `pl.toml` by script (5342 keys each, none on one side only; the only placeholder differences are the six `*_one` keys where English writes a literal "1" and Polish keeps `{{.N}}`, by design); plural groups checked against `pluralWith` (`_one`, `_few`, `_many`) and against `find_replaced_*`; the diff since audit 42 (ffa539e0..HEAD: CHANGELOG, README, manual, locales, `backupnote.go`, `modal.go`, `files.go`, `symrename.go`, `lsp.go`) read against the code; the manual and README anchors resolved by script (every `#anchor` link exists, none broken); every CHANGELOG Unreleased line measured in characters (python; none over 400); new-in-1.5 against `git show v1.4.0:<path>` and `git grep` on `v1.4.0`; `third_party/gioui.org` checked by copying pristine `gioui.org@v0.10.3` from the module cache, applying the eight patches in the order of `PAGEZERO.md` and running `diff -r` (no difference). `go test ./tools/release/... ./internal/i18n/... ./internal/helpref/...` passes.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 4.

- Audit 42 area C: 2 PROBLEM and 5 PROPOSAL; 7 Fixed, 0 Not fixed, 0 Regressed.
- Locales: parity, placeholders and the new `backup_more_one/few/many` are clean; the Polish forms ("Jeszcze 1 kopia jest", "2 kopie są", "5 kopii jest") read right.
- Manual: every line added since audit 42 is wrapped at 80; the new texts (section 3 minimum window, 7.9 Tools in a low window, Settings paragraph, Confirmations tall question, Saving list, 15.8 Effects undo) match the code.
- CHANGELOG: no Unreleased line over 400 characters; sections right (checked against v1.4.0); no contradiction.
- Gio: patch set complete, applies cleanly to v0.10.3, no change.
- PROPOSAL-1 to 4 are wording gaps of one or two lines each: a stale code comment in `modal.go`, the CHANGELOG tall-question bullet, the backup bullet, the manual Replace in Files paragraph.

## Re-check of audit 42 (area C)

- PROBLEM-1 (backup toast "1 more are"): FIXED. `en.toml` 4198-4200 `backup_more_one/few/many` with `{{.N}}`; `backupnote.go` 22 calls `s.plural("backup_more", n)`; Polish has the three forms. `go test ./internal/i18n/...` passes (the `.toml.z` files are in sync).
- PROBLEM-2 (Tools "stays inside a low window" sentence): FIXED. `docs/manual.md` 1848-1850 "In a low window the Tools window shrinks to fit: the log shortens first, then the list, then the body scrolls ...". It sits after the x16emu paragraph of 7.9, not at the start of the Tools paragraph, but it now names its subject.
- PROPOSAL-1 (107-character manual line): FIXED. 1136-1142 rewrapped at 80, "in the smallest window (see section 3)".
- PROPOSAL-2 (minimum window not in user documents): FIXED. Manual 193-194 "cannot be made smaller than 640 by 480 dp. Every dialog fits it, and the command palette shows fewer rows in a low window"; README Requirements line "A screen of at least 640x480; the window cannot be made smaller." (`ui.go` 146-147 has 640 and 480.)
- PROPOSAL-3 (Up and Down scroll a tall question): FIXED in the manual (3246-3249 "With choice rows only the wheel, PageUp and PageDown scroll it (Up and Down move the choice)"; matches `modal.go` 322-331). The CHANGELOG and a code comment still have the old wording, see PROPOSAL-1 and 2 below.
- PROPOSAL-4 (three CHANGELOG bullets on the dialog-fit topic): FIXED. Changed (minimum size) plus one Fixed bullet (line 115) for the 1.4 dialogs; the Tools box Shift+Tab bullet stays separate.
- PROPOSAL-5 (manual gaps: backup toast, Effects undo): FIXED for (a) and (c): Saving list 4603-4609 now says a project folder with such a file shows the toast, that it names the first backup and counts the rest, and that Delete asks first (true: `noteFolderBackups` is called from `commands.go` 156); 15.8 (6931-6932) names Edit > Undo and Redo. (b), the "see Fixed" pointer, was handled by rewording the Added bullet (line 19), see PROPOSAL-3.
- Known and not reported: baseVersion 1.4.0, README Status 1.4.0, HANDOVER 1.4 state, missing dated 1.5.0 section, Fixed sub-headings.

## New items

- PROPOSAL-1 A code comment contradicts the behaviour. Evidence: `internal/ui/modal.go` 406 "With choice rows Up and Down move the rows; only PageDown scrolls." The keys code (327-330) lets PageUp scroll too; only the cue text (`modal_more_opts`, "Press PageDown.") names PageDown alone. The manual (3246-3249) says PageUp scrolls. Fix: "With choice rows Up and Down move the rows; the wheel, PageUp and PageDown scroll, and the cue names PageDown." Size XS.
- PROPOSAL-2 The CHANGELOG bullet for the tall question lists keys that do not all work. Evidence: CHANGELOG 153 "A question taller than the window scrolls inside a box that stays in the window (wheel, Up, Down, PageUp, PageDown)"; with choice rows (the Open .prg as Project dialog) Up and Down move the choice (`modal.go` 313-326), as the manual now says. Fix: "(wheel, PageUp, PageDown, and Up and Down when there are no choice rows)". Size XS.
- PROPOSAL-3 The Added backup bullet is narrower than the real condition. Evidence: CHANGELOG 19 "a save written in place (a hard-linked file)"; the in-place write is also used when PageZero cannot set the owner on a new file (CHANGELOG Fixed 111 and manual 4602-4604 say so). A user whose file has one link and another owner may not recognise the case. Fix: "a save written in place (a file with a second hard link, or an owner PageZero cannot set)". Size XS.
- PROPOSAL-4 The manual does not say how Replace in Files and Rename Symbol write. Evidence: CHANGELOG Fixed 183 says both now write like Save (hard link, owner and symlink kept); manual 3704-3712 only says "the other files are rewritten on disk with their own line endings", and the Saving list (4599-4604) speaks of Save only. Nothing contradicts, but the 1.4 behaviour (temp file and rename, which broke a hard link; `git show v1.4.0:internal/search/files.go` 504-517) is changed and the user text is silent. Fix: add one sentence after "rewritten on disk with their own line endings" in 3710: "a hard link, the owner and a symbolic link are kept, as in Save". Size XS.

## Checked, no issue

- Locales: 5342 keys on both sides; plural groups complete (English `_few` and `_many` are the same text, as in `find_replaced_*`); no "(s)"; terms consistent (backup/kopia); "Dół" for Down matches other Polish key hints.
- CHANGELOG as a release note: replacement of audit 42 text read top to bottom; Added/Changed/Fixed are right: Replace in Files and Rename (Fixed; v1.4.0 wrote a temp file and renamed it), completion popup in a low pane (Fixed; completion exists in 1.4), minimum window (Changed), backup toast (Added); one topic per bullet; no duplicate; the intro (391 characters) names only Added things.
- README: Requirements, New in 1.5, comparison table with its caveat, Contents anchors; all `docs/manual.md#...` anchors resolve.
- `docs/release.md`, `PAGEZERO.md`, `THIRD_PARTY_NOTICES.md`, `third_party/gioui.org`: unchanged since audit 42 and still right; `diff -r` against pristine v0.10.3 plus the eight patches shows no difference.
- Code comments in the files changed since audit 41 (`palette.go`, `tooldlg.go`, `ui.go`, `dock_memedit.go`, `disk_rel_ui.go`, `files.go`, `symrename.go`, `lsp.go`, `document.go`): only the `modal.go` comment contradicts.

## Not checked

- The running app and the CLI (by instruction); Windows runs; whether the Polish texts fit at 640 px (area A and B).
- Whether "Run and Debug start a machine code .prg with no SYS line" (CHANGELOG Added) was already so in 1.4: `git grep` on v1.4.0 found no text about it, but I did not read the 1.4 run code.
- `tools/verify` (by instruction); only `go test ./tools/release/... ./internal/i18n/... ./internal/helpref/...` (pass).
