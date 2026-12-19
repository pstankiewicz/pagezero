# Audit 38, area C (texts and docs: locales, manual, CHANGELOG, README, release; re-check of audit 37 area C)

Branch f54-audit-c from f27-int (2c940bb6). Read-only except this file. No GUI run, no CLI probe. Method: key, placeholder and plural-group parity of `en.toml` and `pl.toml` by script (5296 keys each, no key on one side only, placeholders equal except the `_one` keys, no "(s)" in either locale, "caret" only in key names; every inline `[[Key:...]]` group has 2 forms in English and 3 in Polish; the 15 keys where only one side has a group are Polish texts that name the count in another form on purpose, e.g. "w plikach: {{.Count}}", and read well); the texts new since audit 37 (`git_stash_clash_apply/pop`, `git_err_stash_files_*`, `git_discard_nocopy`, `git_mod_ask_message`, `ext_gone_toast`) traced to `gitpanel.go` 585-615 and `gitpanel2.go` 205-250; the manual against `palmodes.go`, `gitpanel*.go`, `localhist` (`MaxFileBytes` = 2 MB) and `ide/keymap.go`; the CHANGELOG Unreleased section (153 lines, 122 bullets) read top to bottom, every line measured in characters by script (longest 396, none over 400; the intro 391); new-in-1.5 decided with `git show v1.4.0:<path>` and `git grep v1.4.0`; README anchors resolved by script (none broken). `go test ./tools/release/... ./internal/i18n/... ./internal/helpref/...` passes. README, `docs/release.md`, `PAGEZERO.md`, `THIRD_PARTY_NOTICES.md` and `docs/ux-principles.md` are unchanged since audit 37 (no diff against d638e9d0).

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 4.

- Audit 37 area C: 4 PROBLEM and 3 PROPOSAL; all 7 Fixed, none Not fixed, none Regressed (details below).
- Locales: parity, placeholders and plural syntax are clean. The new texts are correct against the code, and the Polish reads well (the "Pop" spelling is now the same in all texts).
- PROBLEM-1: the manual names a button `Stash` that is labelled "Stash now" (and "Odłóż od razu" in Polish).
- PROPOSAL-1: the manual says a whole word of a File or Edit command "ranks like a title start"; the code puts it right behind the first row.
- PROPOSAL-2: `ext_gone_toast` now says "outside PageZero", its sibling texts say "outside the editor".
- PROPOSAL-3: the Added Git bullet on Apply and Pop holds two topics.
- PROPOSAL-4: the manual lines edited since audit 37 are no longer wrapped like the text around them.
- CHANGELOG: every bullet is in the right section, none is over 400 characters, no duplicate or contradiction found. README, `docs/release.md`, `PAGEZERO.md`, `THIRD_PARTY_NOTICES.md`, `docs/ux-principles.md`: accurate, no change needed.

## Re-check of audit 37 (area C)

- PROBLEM-1 (manual: Git Discard missing from the binary copies): FIXED. Manual 9.4 now lists "before a Git discard (`Discard` in the Changes tab, also of an untracked file, which is deleted)" and the zero-byte sentence points to "see below".
- PROBLEM-2 (two contrast bullets): FIXED. One Fixed bullet (CHANGELOG 132) lists all places; the test sentence is gone.
- PROBLEM-3 (two bullets in the wrong section): FIXED. The Rewind click moved to the click rule in Changed (96, "the Rewind tab (a click restored in 1.4)"); the palette menu bullet moved to Added (86).
- PROBLEM-4 (Added Git bullet overlapped Changed): FIXED. Changed (97, 98) holds only the double click rule and the submodule question; Added holds the stash question once (82). Remaining nit: PROPOSAL-3 below.
- PROPOSAL-1 (submodule question in Fixed): FIXED. It is in Changed (98) with "updated at once in 1.4".
- PROPOSAL-2 (manual: menu named by first letters): FIXED. Manual 3110 "or its first three or more letters", matches `menuBonus`.
- PROPOSAL-3 (Polish nits): FIXED. `git_err_stash_files_pop` says "Pop"; `ext_gone_toast` has the same wording in both locales (but see PROPOSAL-2 below).
- Known and not reported: Fixed sub-headings, baseVersion, README Status, HANDOVER, the missing dated 1.5.0 section.

## New items

- PROBLEM-1 The manual names a button that does not exist under that name. Evidence: manual 4140 "`Stash` puts the changes of the tracked files away at once under the message `WIP`." The panel button is `git_btn_stash_quick` = "Stash now" (Polish "Odłóż od razu"; `gitpanel_view.go` 1264), and the other button is "Stash…". This is the same in v1.4.0 (the manual line is older than this audit cycle), but the Stash paragraph was rewritten twice since and a reader looks for a button "Stash" next to "Stash...". Fix: write "`Stash now`" at 4140 and "`Stash...`" stays. Size S.
- PROPOSAL-1 The manual palette paragraph is less exact than the code. Evidence: manual 3109-3114 says a title that is or starts with what you typed "ranks first" and, two sentences later, that "a whole word of a File or Edit command ranks like a title start (`rec` finds Open Recent, `next` finds Find Next)". Read together, Open Recent could be first. `palmodes.go` (`palCoreWord`, `liftCoreRows`) puts it right behind the best row, so a title that starts with the pattern is always first, and the lift is off when the pattern names a menu. The CHANGELOG (86) has it right ("right behind the first title start"). Fix: "ranks right behind the first title start". Size S.
- PROPOSAL-2 `ext_gone_toast` breaks the wording of its family. Evidence: en.toml 4760 "deleted or renamed outside PageZero", Polish 4760 "poza PageZero"; the neighbours say "outside the editor" / "poza edytorem" (`ext_save_gone_msg` 4765, which is the follow-up of the same event: "deleted or renamed outside the editor. Save as a new file here?", and `ext_dirty_toast`, `ext_status_reloaded`). Audit 37 asked for one wording in both locales; both locales now agree, but one of them differs from the family. Fix: use "outside the editor" and "poza edytorem" in `ext_gone_toast` too (or change the family, which is larger). Size S.
- PROPOSAL-3 CHANGELOG 82 (Added) still holds two topics in 352 characters: the question before Apply and Pop (read the status, ask on a changed tree, say when the stash holds untracked files) and the refusals (nothing is started when an untracked file exists, a refusal by git names the files and says the tracked part may be applied). Audit 37 asked for the split into viewing and asking; the asking bullet now carries the second pair. Fix: split after "holds untracked files" and start the second bullet with "Apply and Pop of a stash that holds an untracked file that exists in the tree already start nothing and name the files; ...". Each stays under 400. Size S.
- PROPOSAL-4 Manual lines edited in the audit 37 fix are one long line each, while the text around is wrapped at about 80 characters: 9.4 ("KB (a binary file gets a safety copy, see below) or a file over 2 MB. This is not the same test as the read-only one in", "changes a file to binary content. The same size cap applies (2 MB) and nothing is kept when") and the palette paragraph (3110-3111). Only the source reads worse; the rendered manual is the same. Fix: rewrap the four paragraphs. Size S.

## Checked, no issue

- New texts against the code: `git_stash_clash_apply/pop` are shown by `gitStashOp` before the clean-tree test (so also on a clean tree), name at most `maxStashFilesShown` files with ", ..." after them, and start nothing, as the text says. `git_err_stash_files_*` says the tracked part may be applied already and the stash is kept; the manual 4138-4140 says the same. `git_discard_nocopy` is appended for a regular file over `localhist.MaxFileBytes` (2 MB); the manual 9.4 and 4118 say "2 MB or smaller" and "the question says when it is not". `git_mod_ask_message` and the manual 4146 name the dirty-submodule refusal and the reflog; the default is Cancel in both. `git_stash_dirty_untracked` starts with a space and is appended to the question.
- Plurals: Polish forms checked for 1, 2, 5, 12, 22 files (plik, pliki, plików) and for submodules (podmoduł, podmoduły, podmodułów); English 2 forms. The 15 keys with a group on one side only are intended (the count is named in the Polish text).
- Terms: "stash", "Pop", "podmoduły", "katalog roboczy", "Zmiany" (the tab) are used the same way in the new texts; the English UI keeps "cursor" (the 4 "caret" hits in en.toml are key names or the BASIC up arrow).
- Manual vs code: Rewind (5374-5376: "A click selects a point; a double click or Enter goes there exactly"), the dock table, the stash clash pre-check (4135-4140), Discard 2 MB (4118, 9.4), the submodule question, the palette menu browsing (first three letters, right after the title starts). The manual lists no modifier names (no `Win+`, `Super+`, `Meta+` in it), so the key label change needs no text; the CHANGELOG (135, "was `Meta+`") matches v1.4.0 `keymap.go` 988.
- docs/ux-principles.md 6.3: unchanged; the Rewind sentence matches the manual and the code.
- CHANGELOG, read as a release note: intro 391 chars, names only Added things; Added/Changed/Fixed placement checked with `git grep v1.4.0` (Toggle Amend, Discard copy, menu browsing, stash question, Rewind click, submodule question, Win+/Super+, PETSCII ellipsis); no bullet repeats another (the dock selection bullet 45 and the click rule 96 are different topics); palette bullets 85, 86 (Added) and 148-150 (Fixed) do not contradict each other.
- README: "New in 1.5" bullets exist in the manual, all anchors resolve, the comparison table keeps its caveat. `docs/release.md`, `PAGEZERO.md`, `THIRD_PARTY_NOTICES.md`: no change, nothing new that needs a notice.

## Not checked

- The running app and the CLI (by instruction); Windows runs; the installer text; whether Polish texts fit their widgets (area A).
- Not run: `tools/verify` (by instruction); only `go test ./tools/release/... ./internal/i18n/... ./internal/helpref/...` (pass).
