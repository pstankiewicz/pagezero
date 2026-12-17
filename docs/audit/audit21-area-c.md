# Audit 21, area C (documentation and whole-app consistency; re-check of audit 20 area C)

Branch f37-audit-c from f27-int. Read-only except this file. No GUI run: strings, tests and docs were read; `go test ./internal/ui -run TestToolsTextComposition` passes.

## Re-check of audit 20 (area C)

- PROBLEM-1 (Tools MEGA65 ROM sentence): FIXED. `TestToolsTextComposition` checks en and pl: the paragraph is its own line, never pasted into another sentence, no doubled period, one final period.
- PROBLEM-2 (manual section 17 Ultimate rows): FIXED. Section 17 names the five Settings rows, Enter and Escape, the keychain, `Clear Ultimate password`, and says the file is a fallback. Linux keychain text matches the new `_linux` strings.
- PROBLEM-3 (CHANGELOG Ultimate rows and scrollable lists): FIXED. One Added bullet (Hardware) and one Fixed bullet ("1-8 of 62"), both under 400 characters.
- PROPOSAL-1 (Linux keychain hint): FIXED. `settings_hw_ult_pw_nostore_linux`, `_err_linux` and `edit_pw_hint_linux` exist in EN and PL and say what to do.
- PROPOSAL-2 (PL "sek." vs "s"): FIXED. `settings_hw_ult_seconds` is "{{.Seconds}} s" in PL.
- PROPOSAL-3 (manual "target(s)"): FIXED. No "(s)" left in the manual.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 3.

- The new strings are plain and carry a next step; terms (zakładka, plik) are consistent and no plural problem was found.
- The documentation did not follow the last merges: neither the manual nor the CHANGELOG mentions outside-change detection, which changes what the user sees on focus and on Save.
- THIRD_PARTY_NOTICES: `git diff v1.4.0 -- go.mod go.sum` is empty, so no new dependency.

## New items

- PROBLEM-1 The manual does not describe outside-change detection (commit 36ec8ba8, `ext_*` strings). Nothing in section 9 (editor, local history 9.4) or the explorer text says that PageZero reloads an open, unedited file that changed on disk (status line), that a tab with unsaved edits gets a toast with "Reload (lose my edits)" or "Keep mine", that a deleted or renamed file keeps its tab marked "(deleted)", and that Save then asks "Save as new file" or "Overwrite" (local history keeps the other version, history action "Changed outside"). Only unrelated hits for "changed on disk" exist (line 4360). Principle 1.6. Fix: one short subsection or paragraph in section 9 listing what is seen and the choices. Size S.
- PROBLEM-2 CHANGELOG Unreleased has no line for four merged user-visible changes: detection of changes to open files made outside the editor (reload, keep, save-as questions), toasts drawn above an open dialog (so the buttons stay clickable), Ultimate errors in plain words with the next step (refused, unknown host, not local, bad port, status code), and panels that keep room or say "Not enough room for X: make the window taller or close another panel." Principle 1.6. Fix: one Added bullet for outside changes and one Fixed bullet for the other three, each under 400 characters. Size S.
- PROPOSAL-1 `ultimate_err_not_local` ("it is not on your local network ...") and `ultimate_err_bad_port` start with a pronoun or a bare rule after "Ultimate failed:". Read in the toast: "Ultimate failed: it is not on your local network". "it" has no referent. Start with "the address".  Polish has the same form ("nie jest w Twojej sieci lokalnej").
- PROPOSAL-2 `file_gone_rel` says "use Undo Delete in the explorer". The command is `cmd_edit_undoDelete` in the Edit menu (and the toast); say "Edit > Undo Delete". EN names the file bare ("{{.Name}} was deleted") while PL says "Plik {{.Name}}"; use one form.
- PROPOSAL-3 `ext_tab_deleted` is " (usunięty)" in PL, masculine; it fits "plik" but a tab for a folder-less rename shows the same text. Fine today; "(brak pliku)" would not depend on gender. Not worth a change alone.

## Checked, no issue

- `git diff d9c97810` of en.toml and pl.toml: `ext_*`, `lh_action_outside`, `ultimate_err_*`, `status_panel_no_room`, Linux keychain texts. Each says what happened and the next step; Polish reads naturally; no "(s)"; no count-dependent text without a plural form.
- CHANGELOG Unreleased: no entry over 400 characters, no duplicate line, user language.
- `go.mod` and `go.sum`: no change since v1.4.0, so `THIRD_PARTY_NOTICES.md` needs nothing new.
- `TestToolsTextComposition` passes.

## Not checked

- The running app: no dialog, toast or Settings row was opened; outside-change flows were read from strings only.
- Whether the new texts fit a 600 px window (area B).
- README claims, the full test suite, `tools/verify`, bench, release build.
