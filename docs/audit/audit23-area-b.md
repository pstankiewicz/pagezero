# Audit 23, area B: re-check of audit 22 B, keyboard walk of every dialog (f27-int)

Status: in progress (re-check written; fresh walk follows).

Method: branch f39-audit-b from f27-int. Throwaway probes (deleted before the commit) in the test harness with real key events (Return, Escape, Tab, Shift+Tab, arrows), a temp settings folder, EN and PL, dark and light, 600x700 and 900x600 to 900x700. Shots looked at.

## Re-check of audit 22

- B22-B1 (keyboard goes to the editor after a question closes over Settings): FIXED for Settings, Tools, Examples, New Project, Routines, a tool dialog (Table Generator) and the REL form. Question opened over each, answered Yes (Enter), No (Tab, Enter) and Escape: the question closes, typed text does not reach the file, Escape then closes the dialog. The REL form keeps its fields and the typed text lands in the name field. Not fixed for three places, see B23-P1 (Find in Files bar, Git commit panel, Encyclopedia).
- B22-N1 (consent text lacks "plain text"): FIXED. EN "…as plain text (not encrypted), readable by your user account"; PL "…jako zwykły tekst (bez szyfrowania), który może odczytać Twoje konto użytkownika". Looked at in the shot (PL, light, 600x700): wraps whole.
- B22-N2 (Clear removes at once): FIXED. A question "Remove the saved Ultimate password?" (PL "Usunąć zapisane hasło Ultimate?") with "Remove" (danger, red) and "Keep" (PL "Zostaw"; default, focused ring, and the cancel button). Escape = Keep: the question closes, Settings stays open, the password is kept. Shot PL light and EN dark, 600x700.
- B22-N3 (Tab does nothing in Settings): FIXED. Shift+Tab from the first row reaches "Close" (focus ring visible on it, PL light shot); Enter on Close closes Settings. Tab from Close returns to the first row.
- Empty-list keys (the audit-22 fix commit c1ecae30): no panic and a sensible state in Examples, Routines, New Project, the palette, Encyclopedia, Tools and Settings, EN and PL, 600x700. Typed a query with no match, then Down, Up, PageDown, PageUp, Home, End, Tab, Return, Enter, each also with Shift. The list shows its empty text ("Żaden przykład nie pasuje.", "No routine matches.", "Brak wyników", "Nothing found."), Routines says "No routine is selected." with Add and Insert dimmed, Escape closes. Regressed: none.
