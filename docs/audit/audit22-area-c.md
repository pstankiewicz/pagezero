# Audit 22, area C (documentation and whole-app consistency; re-check of audit 21 area C)

Branch f38-audit-c from f27-int. Read-only except this file. No GUI run: strings, code, tests and docs were read; `go test ./internal/ui -run Ext` passes.

## Re-check of audit 21 (area C)

- PROBLEM-1 (manual lacks outside-change detection): FIXED. Section 9.6 exists and is linked from the contents and from the Undo Delete text. Checked against `internal/ui/extdisk.go`: the check on focus (`onFocus` calls `extCheckAll`), the save-time check, "equal content gives no notice" (`extSameText`), 2-second timestamps (`coarseSig`, hash compare), the quit or tab close that carries on (`extResume`, test `extdisk2_test.go`), the `(deleted)` title, `Cancel` as default, and the history action `Changed outside` all match. Two statements are wrong, see New items PROBLEM-1 and PROBLEM-2.
- PROBLEM-2 (CHANGELOG lacks the four changes): FIXED. One Added bullet (Changes made outside the editor) and one Fixed bullet (toasts, Ultimate errors, "Not enough room"). Both are under 400 characters; no bullet in Unreleased is over 400.
- PROPOSAL-1 (`ultimate_err_not_local` pronoun): FIXED. EN starts "the address is not on your local network ..."; `ultimate_err_bad_port` is now "the port must be ...". PL reads naturally ("ten adres nie jest w Twojej sieci lokalnej").
- PROPOSAL-2 (`file_gone_rel`): FIXED. EN "use Edit > Undo Delete" and PL "Edycja > Cofnij usunięcie" match `menu_edit` and `cmd_edit_undoDelete`; both start "File X" / "Plik X".
- PROPOSAL-3 (PL "(usunięty)"): FIXED. `ext_tab_deleted` is " (usunięto z dysku)", no gender. It is long for a narrow tab, but tabs ellipsize.
- PL `ext_follow`: FIXED. "Śledź plik {{.Name}}" and `ext_followed` "Zakładka śledzi teraz plik ..." agree.
- Manual section 17 Linux password flow: FIXED and matches the code. Consent dialog text and buttons (`askPasswordInFile`, Escape is `Don't save`), file mode 0600 (`SetUltimatePasswordFile`, `enforcePasswordMode`), row text `in the settings file`, `Clear Ultimate password` removing the line and the failure message, 401 toast with `Open Settings` on the password row (`KindUltimateFailed`, `openSettingsAct(setUltPassword)`) all exist as described.
- Manual toast and dialog rules (Focus Notifications with a dialog open, toasts above dialogs, wrapping): FIXED, `focusToasts` and `status_close_dialog_first` match. One over-broad sentence, see PROPOSAL-2.

Regressed: nothing.

## Key findings

Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 4.

- No EN or PL string changed after fc053f4d (`git diff fc053f4d -- internal/i18n/locales/en.toml pl.toml` is empty); only the CHANGELOG and manual changed. The strings added since audit 20 were reviewed again as a native reader; see "Checked".
- The manual describes two behaviours of 9.6 that the code does not have.

## New items

- PROBLEM-1 Manual 9.6 says that after `Keep mine` "your next save then asks the question below". It does not. `Keep mine` stores the current stat as the one the text is in step with (`extdisk.go`, the `ext_dirty_keep` action sets `od.ext.sig = r.now`), so `extBlocksSave` finds nothing newer and Save writes at once. The test `TestExtDirtyTabAsksAndKeepMineSaves` asserts exactly that ("Keep mine, then Save, writes without a question"). The code is the sensible behaviour; the manual misleads a user who relies on a second question. Principle 1.6. Fix: say that `Keep mine` means the next save overwrites the disk version without a question (the version found on disk stays in local history), and that a later change on disk asks again. Size S.
- PROBLEM-2 Manual 9.6 and the CHANGELOG say that a file "renamed or moved" to a file with the same content offers `Follow to <name>`. `extFindMoved` looks only in the folder of the vanished file (at most 500 entries, at most 1 MB) and needs the old text (local history on, or a coarse-timestamp file system). A move to another folder, a file over 1 MB, or a rename with local history off gives only the plain "deleted or renamed" toast. Principle 1.6. Fix: "renamed inside the same folder" in the manual; in the CHANGELOG "a rename in the same folder". Size S.
- PROPOSAL-1 EN `ext_follow` "Follow to {{.Name}}" is not English; "Follow {{.Name}}" or "Open as {{.Name}}" reads right (PL "Śledź plik" is fine). The manual and CHANGELOG quote `Follow to <name>`, so change all three together.
- PROPOSAL-2 Manual toast rules: "the keyboard focus of a dialog never starts on a destructive button". `modalBtn.enter` keeps Replace in Files (`findfiles.go`) on its danger button by design (it has Undo). Add "except Replace in Files, which can be undone".
- PROPOSAL-3 Manual 9.6 "A file that is touched or rewritten with the same content gives no notice" holds for a clean tab. For a tab with unsaved edits it needs the copy of the disk text that local history keeps (`hDisk`); with local history off, or a file over `localhist.MaxFileBytes`, a plain touch of the file shows the "changed outside the editor" toast with `Reload (lose my edits)`. Say so in 9.6, or compare to the last read content without history.
- PROPOSAL-4 CHANGELOG Fixed: "the accessibility tree has one root again, and text labels report the size of the line" is developer language for a release note. Suggest "Screen readers read the window as one whole again and get the size of each text line." The "process group" bullet is borderline but understandable.

## Checked, no issue

- Strings changed since audit 20, EN and PL (`ext_*`, `ultimate_err_*`, `settings_hw_ult_pw_*`, `status_panel_no_room`, `lh_action_outside`, `file_gone_rel`): each says what happened and the next step; Polish reads naturally; "Settings, under Real hardware" matches `settings_cat_hardware` (EN "Real hardware", PL "Prawdziwy sprzęt"); no "(s)"; `ultimate_err_*` read correctly after "Ultimate failed:" and "Ultimate: błąd:".
- CHANGELOG Unreleased read in full as the 1.5.0 release note: grouped sensibly (Added by area, Changed, Fixed), no bullet over 400 characters, no duplicate, no internal names except those in PROPOSAL-4. The Ultimate Hardware bullet matches the Linux consent flow. Manual section links resolve to existing headings (3.4 to 3.7, 7.8c, 8.5, 8.13, 8.14, 9.3 to 9.6, 10.2, 11.2, 12.2, 12.3, 17.1).
- README: "New in 1.5" is accurate and every anchor exists; it leaves out outside-change detection and the Settings Ultimate rows, which is a choice, not an error. Status says "Version 1.4.0" and the 1.4 summary, which is true until the release bump; it must be changed in the 1.5.0 release commit.
- Bookmark key (Alt+Shift+H, Cmd+Alt+Shift+H) matches manual 9.3 and the key table.

## Not checked

- The running app: no dialog, toast or Settings row was opened; the Linux flow was read from code and tests, not run on Linux.
- Whether the new texts fit a 600 px window (area B).
- The full test suite, `tools/verify`, bench, release build.
