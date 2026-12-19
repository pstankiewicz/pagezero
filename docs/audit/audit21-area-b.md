# Audit 21, area B: re-check of audit 20 B, Linux password, outside-change toasts (f27-int)

Status: complete (see Not checked).

Method: branch f37-audit-b from f27-int (8bc235fa). Throwaway probes (deleted before the commit) with a fake keychain, a temp settings folder and a closed local port (127.0.0.1:1) as the Ultimate. Shots at 600x760, 600x700 and 420x700, EN and PL, light and dark, and looked at. Toast clicks were real pointer clicks through the harness at the semantic button bounds.

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 4.

1. Audit 20 B: B20-B1, B20-P1, B20-P2, B20-N1 FIXED; B20-N3 unchanged by design. Regressed: none.
2. B21-P1: on Linux the Ultimate password cannot be set from the UI, and the text does not name the key or the "Settings file" row.
3. B21-P2: at 600 px a toast covers the right half of the Examples dialog buttons.
4. B21-P3: keyboard Focus Notifications on the "changed outside" toast starts on "Reload (lose my edits)"; Enter discards the edits.

## Re-check of audit 20

- B20-B1 toast button dead under a dialog: FIXED. Settings or Examples open, failed test: a real click on "Test connection" (PL "Testuj połączenie") started a new test (status "Asking the Ultimate for its version…"), in all four theme/language runs. The toast is drawn above the dialog and whole. Keyboard side and a covered dialog button: B21-P2 and B21-N3.
- B20-P1 raw Go errors: FIXED. Refused (shot, EN and PL): "Ultimate failed: nothing accepted the connection at this address. Check that the device is switched on and that the address and port in Settings, under Real hardware, are right" (PL "Ultimate: błąd: nic nie przyjęło połączenia…"). Bad port, bad address and not-local run through the Settings row, EN and PL: plain sentences, no "ultimate:" prefix, field stays open. Host not found and timeout were read from the locale files and the code mapping only (a real DNS miss and a black-holed address were not run). Open point: B21-N1, B21-N2.
- B20-P2 Git over the Problems panel at 600x700: FIXED. The Git panel no longer draws; it closes with "Not enough room for Git: make the window taller or close another panel." and nothing overlaps. Closing a panel the user just opened is acceptable here because the status line says why and what to do, and a second Git toggle after making room opens it. The status bar cuts the sentence at 600 px ("…taller or…"); the reason is visible, the second half is in the tooltip. No regression.
- B20-N1 Settings hint at 420: FIXED. EN and PL wrap to two lines under the rows, dark, no cut.
- B20-N2 MEGA65 double full stop: not looked at again.
- B20-N3 password mask length: NOT CHANGED by design (one bullet per character, at most 32, comment says "as in any password field"). Still a PROPOSAL, not repeated.
- Regressed: none.

## New items

### B21-P1 PROBLEM (M) Linux: the Ultimate password cannot be set from the UI
`internal/secret/other.go` has no store on Linux (`osStore = unsupported`). The row reads "not set (no keyring on Linux)", the edit hint (`settings_hw_ult_edit_pw_hint_linux`) says Enter will not save, and after typing and Enter the note says "write the password in the settings file by hand; it stays there as plain text (manual, section 17)". The text is honest and wraps whole at 600 px (shot, EN and PL; the Linux strings were put in the note by hand because the probe ran on macOS). The user still has no way to finish in the UI: the note names neither the key (`[ultimate] password`) nor the "Settings file" row of Settings, which opens settings.toml. A 401 toast ("Open Settings" opens this very row) leads Linux users to a field that cannot take the value. "Clear Ultimate password" says "no password to remove" while a password sits in the file (row "in the settings file"), so removal is also by hand. ux-principles 1.1, 2.5 (name the next step), 6.1. Fix: either let Enter write the password to the file after one clear consent (plain text, said in the dialog; ux 4.3 spirit), or make the note name `[ultimate] password` and give an "Open settings file" action; make Clear remove a file password.

### B21-P2 PROBLEM (S) A toast covers the buttons of the open dialog at 600 px
Examples open, any toast (the first-run hint "Write some code in the editor…", or the Ultimate error): the toast stack sits over the lower right of the dialog and hides the right half of "Open as…" ("Open as" cut at the toast edge; PL "Otwórz ja…"). The text pane is covered too. A real click on the visible left half works, the X of the toast works, but the user has to know to dismiss the toast first. With Settings the toast stays below the Close button at 600x760 (checked). ux-principles 5.3 (layouts from 600 dp), 3.3. Fix: stack the toasts clear of the dialog box (above or below it), or shift the dialog up while toasts show.

### B21-P3 PROBLEM (S) Keyboard on the "changed outside" toast starts on the destructive button
A tab with unsaved edits and a file changed outside: the toast has "Reload (lose my edits)" and "Keep mine" (primary). Focus Notifications puts the focus on the first button (`fsel = 0`), the reload one; Enter at once reloads and drops the edits (status "Reloaded …; your edits are in local history."). The edits are kept in local history, so it is not data loss, but the default keyboard path is the destructive one and not the primary. ux-principles 4.1, 6.1. Fix: start the focus on the primary button of the toast (or order the buttons Keep first).

### B21-N1 PROPOSAL The refused/network Ultimate toast offers only "Test connection"
The text says "check the address and port in Settings, under Real hardware", yet the only button re-runs the test that just failed. The timeout case offers "Open Settings" first; refused, no host and network failures should too (as ErrNoAddress and ErrUnauth already do).

### B21-N2 PROPOSAL Toast text is cut at three lines and loses the next step
At 600 px the Ultimate refused toast ends "…in Settings, under R…" and the PL "deleted or renamed" toast ends "…zanim zapis…" (the file name is long). The sentence that names the next step is the part cut. The status bar does not repeat it while the toast shows. Shorten these texts or allow four lines.

### B21-N3 PROPOSAL Toasts are out of reach of the keyboard while a dialog is open
Focus Notifications is refused silently with Settings open (no status, nothing moves); the toast buttons work only with the mouse. Closing the dialog first (Escape) then Focus Notifications works, so nothing is lost. Say why the command is refused ("Close the open dialog first.", the same status the toast action uses).

## Checked, no issue

- Outside-change toasts and "(deleted)" tab title at 600x700 and 420x700, EN and PL, light and dark: the dirty toast (both buttons), the gone toast and the tab title "very_long_module_name_for_music.asm (deleted)" / "(usunięty)" show whole; buttons are inside the window and not covered; no cut except B21-N2.
- Keyboard through the dirty toast with no dialog open: Focus Notifications focuses it, Tab moves to "Keep mine", Enter keeps ("Kept your version of …", toast closes, focus returns). Escape with a dialog open closes the dialog first.
- Toast above dialogs by a real pointer click: works (re-check).
- Settings address errors, EN and PL: plain text, field open, nothing written.
- Password edit: bullets while typed (EN and PL), "not set (no keychain on this system)" at 600 ends in an ellipsis, no cut of the note.

## Not checked

- A real Ultimate, a real DNS miss ("host not found") and a black-holed address (timeout) end to end; a real Linux session (the Linux strings were shown by forcing them into the note, GOOS was darwin); a real system keychain.
- Tab order inside the Settings rows with real key events (only the Focus Notifications path was driven); light and dark of every Settings row; 200 % scale; Windows rendering; screen readers.
- The "Save: file changed on disk / file is gone" questions (modals) were not looked at in shots.
