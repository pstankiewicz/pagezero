# Audit 22, area B: re-check of audit 21 B (password file, toasts clear of dialogs), keyboard walk, 200 % scale (f27-int)

Status: complete (see Not checked).

Method: branch f38-audit-b from f27-int (fc053f4d). Throwaway probes (deleted before the commit) with a store that reports "no keychain" (`secret.Unsupported()`), a temp settings folder and the real key and pointer events of the test harness. Shots at 600x700, 1280x720 and 1200x1400 (200 % scale), EN and PL, and looked at. Toast and dialog geometry was also measured (toast rectangle against the dialog box, frame by frame).

## Key findings (read first)

Totals: BUG 1, PROBLEM 0, PROPOSAL 3.

1. Audit 21 B: B21-P1 (password without a keychain) FIXED; B21-P2 (toast over dialog buttons) FIXED for the eight dialogs probed; B21-P3 (destructive default focus) FIXED. Regressed: none.
2. B22-B1 BUG: after the "Save the password in the settings file?" question closes (Yes, No or Escape), the keyboard goes to the editor behind Settings. Typed text lands in the open source file, and Down, Enter and Escape do nothing in Settings.

## Re-check of audit 21

- B21-P1 password without a keychain: FIXED.
  - Enter on the password row opens the question "Save the password in the settings file?" (PL "Zapisać hasło w pliku ustawień?"). Buttons "Save in settings file" (default, focused) and "Don't save" (cancel, Escape); PL "Zapisz w pliku ustawień" and "Nie zapisuj". Nothing is written before the answer (checked: file has no password while the question is open).
  - No: note "The password was not saved." and nothing in the file. Yes: note "The password is saved in the settings file."; the row reads "in the settings file" (PL "w pliku ustawień"); the Clear row reads "remove" (PL "usuń").
  - File mode after the write: 0600. After later background writes (host change, Reduce motion toggle), still 0600 (the writer goes through a 0600 temp file; the dropline writer keeps the mode). After an editor save of settings.toml with the password in it, still 0600. A file that did not exist or was 0644 before ends 0600.
  - Clear removes the line; the file keeps its other content; note "The password is removed from the settings file."; the row goes back to "not set (no keychain on this system)".
  - 401 toast "Open Settings" opens Settings on the Ultimate password row (shot, EN).
  - The password is not in the status line, the note, the row values, the toasts or the semantic tree (checked after typing, after Yes and after Clear). No logging call in settings, ultimate or secret writes it.
  - Windows: `os.Chmod` only toggles the read-only bit there, so mode 0600 means nothing; the file keeps the ACL of the user profile folder. Not run on Windows (see Not checked).
- B21-P2 toast covers dialog buttons: FIXED. Measured and shot at 600x700 and 1280x720 with a short toast and a long one (about 400 bytes, 12 lines) over Settings, Examples, Tools, New Project, Routines, a tool dialog (Table Generator) and a modal question: no overlap with the dialog box in any case, no toast leaves the window, dialog buttons stay whole. The long toast is cut at the 400-byte cap with an ellipsis, not pushed off screen. The REL form was not reached (see Not checked).
- One-frame lag when a toast first appears: the dialog box moves by 30 to 100 px on the second frame (the first frame still uses the old box; at 600 px Examples overlaps for that one frame). A follow-up frame is requested in the same frame, with and without Reduce motion (checked with the wake-up time), so the jump lasts one frame (about 16 ms). A click cannot land on a moved button in that time. Not a finding.
- B21-P3 danger default focus: FIXED. "Changed outside" toast with unsaved edits: Focus Notifications starts on "Keep mine" (PL "Zostaw moje"; button 2 of 3, the close button being the third), Enter keeps ("Kept your version of inc.asm."; the edits stay in the tab). The modal questions with danger buttons start on Cancel (code and tests; "file is gone" starts on the save button, which is not destructive).
- Open Settings on Ultimate failure: FIXED (refused, no address, timeout, 401 all lead to Settings first; read in code and by the 401 click in a shot).
- Focus Notifications gate with a dialog open: not re-driven; the status text "Close the open dialog first." exists in EN (PL not looked at).
- Regressed: none.

## New items

### B22-B1 BUG (M) Keyboard goes to the editor behind Settings after the password question closes
Settings > Real hardware > Ultimate password, no keychain: Enter, type, Enter, then answer the question (Yes, No or Escape). The modal closes through `cancelModal` or `answerModal`, which end in `s.refocus()`; that sets the editor's focus request, not the Settings dialog's (`setd.focus`). Result, in the harness with real key events: Down never moves the selection (4 presses, selection stays), Escape does not close Settings, and typing "ZZ" changes the open source file behind the dialog ("rts" became "ZZ\nrts"). The control run without a question moves normally. Until the user clicks in the dialog, every key edits the hidden file. Unsaved work is not lost (it is typed in, and undo works), but it silently changes a file the user cannot see. ux-principles 6.2 (focus returns where it was), 6.1, 4.5 spirit. Fix: when a modal closes and a dialog under it is open (Settings, Tools, Examples, New Project, Routines, tool dialog, REL form), request that dialog's focus and not the editor's. Other dialogs that open a question (not checked) may share the bug.

### B22-N1 PROPOSAL The consent text does not say "plain text"
"The password will be saved in the settings file, readable by your user account. Save it?" (PL "…który może odczytać Twoje konto użytkownika"). It is true (mode 0600) but does not say the password is stored unencrypted, and not that a backup or sync of the settings file carries it. Add "as plain text". ux-principles 4.3 spirit.

### B22-N2 PROPOSAL Clear on a file password removes at once
No question and no undo; the user retypes the password to get it back. Acceptable (the keychain Clear does the same); a one-line note already says it was removed. Not repeated.

### B22-N3 PROPOSAL Tab does nothing in Settings
Tab on the list keeps the selection on the same row and does not reach "Close"; arrows, Enter and Escape cover everything, so the keyboard is complete (Escape closes). Only the "Tab moves in reading order" rule of ux-principles 6.1 is not met. Low impact.

## Checked, no issue

- Keyboard walk through Settings > Real hardware rows with real key events, EN and PL: Down visits TeensyROM port, storage, test, SD folder, drive number, drive test, Ultimate address, Ultimate password in order, with the right values ("not set" / "nie ustawiono", "(no keychain on this system)" / "(ten system nie ma pęku kluczy)"). Enter on the address opens the field; Escape leaves it and keeps Settings open; Escape in the password field cancels without a question; Clear with no password says "no password to remove" (PL equivalent); Escape closes Settings. The one failure is B22-B1, after the question.
- 200 % scale (shots, PL; EN dirty toast was driven the same way): Settings (rows, hint, Close button) and the "changed outside" toast (text wraps, both buttons whole, nothing cut) and the first-run toast. Nothing overlaps; Settings fills the window under the 600 dp rule without a cut.
- Outside-change toast (dirty), EN and PL: both buttons and the sentence whole at 600x700.
- Password consent question at 600x700, EN and PL: wraps whole, buttons visible, the default button has the focus ring.

## Not checked

- A real system keychain and a real Linux or Windows session (the no-store path was forced on macOS); the 0600 mode on Windows (ACL of the profile folder not inspected).
- The REL form with a toast (the probe did not open it); other dialogs that open questions over themselves, for the B22-B1 pattern.
- The two "Save: file changed on disk / file is gone" questions as shots; PL Focus Notifications refusal text; light theme and the 420 px width (only dark, 600 px and 1280 px were shot).
- The Table Generator dialog shows a line of asterisks under its fields in the shot (a mask or a preview placeholder); not traced.
- The menu bar in the PL shots stayed English because the probe swapped the translator after the first frame; this is a probe effect, not looked at as a finding.
