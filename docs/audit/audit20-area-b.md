# Audit 20, area B: re-check of audit 19 B and the dock panels in dark (f27-int)

Status: complete (see Not checked).

Method: branch f36-audit-b from f27-int (d9c97810). Built throwaway probes (deleted before the commit) with a fake keychain, a temp settings folder and a closed local port (127.0.0.1:1) as the Ultimate. Shots were taken at 600x760 and 1280x760, EN and PL, light and dark, and looked at (Settings > Real hardware at each step, the toast with Examples/Tools/Settings open, the 62-row picker with wheel). Dock tabs, Problems, Bookmarks and Git were run in dark at 600 and 420 with `textClipSpy`. The toast click was a real pointer click through the harness (semantic button bounds). Only docs/audit/audit20-area-b.md is added.

## Key findings (read first)

Totals: BUG 1, PROBLEM 2, PROPOSAL 3.

1. Audit 19 B: P1 (Ultimate rows), P3 (Tools text), N1, N2 (text only), N3 FIXED. B19-P2 (toast action with an open dialog) NOT FIXED for a real click. Regressed: none.
2. B20-B1: a toast button is dead while any dialog is open, so "Test connection" after a failed test in Settings cannot be clicked.
3. B20-P1: a failed Ultimate test shows the Go network error ("dial tcp 127.0.0.1:1: connect: connection refused"); address errors show raw Go text too.
4. B20-P2: at 600x700 the Git panel text is struck through by the Problems panel edge.
5. 420 px: usable (menus collapse to "..."; palette and Settings work, with ellipses). No hang in Test connection.

## Re-check of audit 19

- B19-P1 Ultimate rows: FIXED. Rows Ultimate address, password, Clear, timeout, Test connection are in Settings > Real hardware (EN, PL, light, dark, 600, 1280). The password shows bullets while typed, "stored in keychain" after (PL "nie ustawiono" after Clear, note "Hasło usunięto z pęku kluczy."), and Clear says "no password to remove" when empty. Timeout steps 5 s. Address notes appear under the row, the field stays open, nothing is written. Test connection against the closed port returned in about 1 ms on the UI thread, status "Asking the Ultimate for its version…", then the result; the UI never waited. Open points: B20-P1 and B20-N1.
- B19-P2 toast action with an open dialog: NOT FIXED in the real click path (B20-B1). Calling the action directly closes the dialog and opens Settings (the f35 test). A real click on the toast button did nothing with Examples, Tools or Settings open; the same click with no dialog opened Settings at the row (works). Cause: `ui.go:838-847` draws the toasts before the dialogs, so the dialog scrim sits over them and takes the click. With Examples open the toast is also half hidden under the dialog (button cut at the dialog edge).
- B19-P3 Tools MEGA65 text: FIXED. 600 px shot: the full text wraps, says a real ROM is needed, no raw key. One cosmetic double full stop ("yourself..", see B20-N2).
- B19-N1 timeout message: FIXED. en.toml:980 says "Check the network and the address in Settings, under Real hardware, or raise the timeout there"; the toast opens the timeout row.
- B19-N2 Music hint: FIXED by text (en.toml:1692 "Free from page $08: R relocates (sidreloc)." is short); not looked at in a shot.
- B19-N3 pickers: FIXED. 62 rows: scroll bar, count "8-19 z 62 (strzałki przewijają)" (PL shot, dark), wheel scroll moved top 0 to 7 with the selection following (all four language and theme shots), 20 Down presses scroll (existing test). The count shows only on lists without a hint row.
- Security: the password never reached settings.toml (checked after typing and Clear, all 8 runs), the semantic labels, the status line, the toasts or the error text. `Status` holds only a state enum and a warning flag; no Printf, log or error path in settings_ultimate.go, ide/ultimate_password.go or the controller formats it. The bullet row shows the length of the password (B20-N3).
- Regressed: none.

## New items

### B20-B1 BUG (S) A toast button cannot be clicked while a dialog is open
A failed "Test Ultimate connection" started from Settings shows a toast with "Test connection" under the dialog area. A click on it does nothing, and Escape/Tab cannot reach it (commands are refused while a dialog is open). Same for "Open Settings" and "Open Tools" with Examples, Tools or Settings open. The toast looks active. ux-principles 3.3, 6.1. Fix: draw the toasts after the dialogs (above the scrim), then the f35 close-the-dialog-first logic applies for a real click; or draw no action buttons while a dialog is open.

### B20-P1 PROBLEM (S) Raw Go errors in the Ultimate messages
Test connection with nothing listening: status and toast read "Ultimate failed: ultimate: dial tcp 127.0.0.1:1: connect: connection refused" (PL "Ultimate: błąd: ultimate: dial tcp ...", the English tail stays in PL). Address validation shows "That address is not valid: ultimate: bad port "99999"" and "...is not on the local network" (PL: "Ten adres jest nieprawidłowy: ultimate: bad port ..."). ux-principles 2.5 and 2.6: no raw Go errors; say it in the user's language ("nothing answers at this address; check it and that the device is on"). The refused, timeout and unauthorised cases should map to plain sentences like `ultimate_err_timeout` does; also the address errors.

### B20-P2 PROBLEM (S) Git panel text struck through by the Problems panel at 600x700
Debug dock + Problems + Git open at 600x700 (dark; 420 px the same): the Git warning "A repository can name programs in its own configuration..." is drawn under the top edge of the Problems panel, a line runs through it and the last word is cut. `textClipSpy` reports only the status message, so the overlap is not a text clip. The status bar said "Not enough room for Git: closed Bookmarks", yet the remaining panels still overlap. ux-principles 5.3. Fix: clip and size the Git panel to its slot, or close another panel until its content fits.

### B20-N1 PROPOSAL Settings hint line is cut at 420 px
"Enter, Space or a double click changes the value; Left an…" loses the instruction; rows also end with ellipses ("Wrap long lines: plain text and Markd…"). Wrap the hint like the other prose.

### B20-N2 PROPOSAL Tools MEGA65 text ends with two full stops
"…which you must locate yourself.." in the en text (shot, 600 px).

### B20-N3 PROPOSAL The password mask shows its length
Nine typed characters show nine bullets. Harmless on a screen, but a fixed-width mask hides it.

## Checked, no issue

- Dock tabs 0 to the last in dark at 600 and 420 (stack, disassembly, memory, I/O, screen, variables, points, history, profile, timeline, SID, snapshots, watch, locals, heat, gfx, coverage, VIC, rewind, registers), EN and PL: `textClipSpy` reported nothing except the status message ("Not enough room for Git...", allowed, a tooltip shows it) and, at 420, the project path in the title.
- Problems and Bookmarks panels at 600 and 420, EN and PL, dark: no clipped text.
- 420 px: the menu bar collapses to "..." and the toolbar stays; the palette and Settings open and scroll; Settings rows and hint end with ellipses (B20-N1). No crash, no hang. The window does not say it needs more room; it needs none.
- Test connection with a closed port does not hang the UI (about 1 ms on the UI thread, result delivered).

## Not checked

- A real Ultimate (success path, wrong password answer 401, a timeout against a black-holed address), a real system keychain (a fake store was used).
- Dark shots of every dock tab (they ran by `textClipSpy`, only two were looked at); 200 % scale; Windows and Linux rendering; screen readers; real Tab traversal in the new Settings rows (only the code path through the harness).
- The Music relocate hint in a shot; the snippet and macro pickers with real user data (a synthetic 62-row list was used).
