# Audit 21, area B: re-check of audit 20 B, Linux password, outside-change toasts (f27-int)

Status: in progress (re-check written; fresh items follow).

Method: branch f37-audit-b from f27-int (8bc235fa). Throwaway probes (deleted before the commit) with a fake keychain, a temp settings folder and a closed local port (127.0.0.1:1) as the Ultimate. Shots at 600x760, 600x700 and 420x700, EN and PL, light and dark, and looked at. Toast clicks were real pointer clicks through the harness at the semantic button bounds.

## Re-check of audit 20

- B20-B1 toast button dead under a dialog: FIXED. Settings or Examples open, failed test: a real click on "Test connection" (PL "Testuj połączenie") started a new test (status "Asking the Ultimate for its version…"), in all four theme/language runs. The toast is drawn above the dialog and whole. Keyboard side and a covered dialog button: B21-P2 and B21-N3.
- B20-P1 raw Go errors: FIXED. Refused (shot, EN and PL): "Ultimate failed: nothing accepted the connection at this address. Check that the device is switched on and that the address and port in Settings, under Real hardware, are right" (PL "Ultimate: błąd: nic nie przyjęło połączenia…"). Bad port, bad address and not-local run through the Settings row, EN and PL: plain sentences, no "ultimate:" prefix, field stays open. Host not found and timeout were read from the locale files and the code mapping only (a real DNS miss and a black-holed address were not run). Open point: B21-N1, B21-N2.
- B20-P2 Git over the Problems panel at 600x700: FIXED. The Git panel no longer draws; it closes with "Not enough room for Git: make the window taller or close another panel." and nothing overlaps. Closing a panel the user just opened is acceptable here because the status line says why and what to do, and a second Git toggle after making room opens it. The status bar cuts the sentence at 600 px ("…taller or…"); the reason is visible, the second half is in the tooltip. No regression.
- B20-N1 Settings hint at 420: FIXED. EN and PL wrap to two lines under the rows, dark, no cut.
- B20-N2 MEGA65 double full stop: not looked at again.
- B20-N3 password mask length: NOT CHANGED by design (one bullet per character, at most 32, comment says "as in any password field"). Still a PROPOSAL, not repeated.
- Regressed: none.
