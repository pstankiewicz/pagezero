# Audit 23, area B: re-check of audit 22 B, keyboard walk of every dialog (f27-int)

Status: complete (see Not checked).

Method: branch f39-audit-b from f27-int. Throwaway probes (deleted before the commit) in the test harness with real key events (Return, Escape, Tab, Shift+Tab, arrows), a temp settings folder, EN and PL, dark and light, 600x700 and 900x600 to 900x700. Shots looked at.

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 1.

1. Audit 22 B: B22-B1 FIXED for Settings, Tools, Examples, New Project, Routines, a tool dialog and the REL form; B22-N1, N2, N3 FIXED. Regressed: none. Not fixed for the Find in Files bar (and, by code, the Git commit panel and Encyclopedia): B23-P1.
2. B23-P1 PROBLEM: after a question closes over the Find in Files bar, keys go to the editor.
3. B23-P2 PROBLEM: Examples: Show source, Open as Project and Run cannot be reached from the keyboard.
4. B23-P3 PROBLEM: Tools and Emulators: Tab never leaves the filter; Install, Locate, Open Homepage, Check Again and the path box are mouse only.

## Re-check of audit 22

- B22-B1 (keyboard goes to the editor after a question closes over Settings): FIXED for Settings, Tools, Examples, New Project, Routines, a tool dialog (Table Generator) and the REL form. Question opened over each, answered Yes (Enter), No (Tab, Enter) and Escape: the question closes, typed text does not reach the file, Escape then closes the dialog. The REL form keeps its fields and the typed text lands in the name field. Not fixed for three places, see B23-P1 (Find in Files bar, Git commit panel, Encyclopedia).
- B22-N1 (consent text lacks "plain text"): FIXED. EN "…as plain text (not encrypted), readable by your user account"; PL "…jako zwykły tekst (bez szyfrowania), który może odczytać Twoje konto użytkownika". Looked at in the shot (PL, light, 600x700): wraps whole.
- B22-N2 (Clear removes at once): FIXED. A question "Remove the saved Ultimate password?" (PL "Usunąć zapisane hasło Ultimate?") with "Remove" (danger, red) and "Keep" (PL "Zostaw"; default, focused ring, and the cancel button). Escape = Keep: the question closes, Settings stays open, the password is kept. Shot PL light and EN dark, 600x700.
- B22-N3 (Tab does nothing in Settings): FIXED. Shift+Tab from the first row reaches "Close" (focus ring visible on it, PL light shot); Enter on Close closes Settings. Tab from Close returns to the first row.
- Empty-list keys (the audit-22 fix commit c1ecae30): no panic and a sensible state in Examples, Routines, New Project, the palette, Encyclopedia, Tools and Settings, EN and PL, 600x700. Typed a query with no match, then Down, Up, PageDown, PageUp, Home, End, Tab, Return, Enter, each also with Shift. The list shows its empty text ("Żaden przykład nie pasuje.", "No routine matches.", "Brak wyników", "Nothing found."), Routines says "No routine is selected." with Add and Insert dimmed, Escape closes. Regressed: none.

## New items

### B23-P1 PROBLEM (S) Question closing over the Find in Files bar sends keys to the editor
Find in Files with Replace: search, "Replace in files" (the question "Replace N matches in M files?"), then No, Escape or Yes. `refocusUnder` (modal.go) has cases for Tools, REL, Settings, Examples, Routines, New Project and a tool dialog, but none for the find bar (`fb.open`, `focusFind`), so it falls to `s.refocus()` (the editor). Driven with real keys: after Escape the bar stays open with its text, but typing "ZZ" went into the open file ("rts" became "ZZrts"), at the editor selection, so a typed pattern or replacement is written into the source. Undo works; the file is visible. ux-principles 6.2 (focus returns where it was). Same code path by reading, not driven: the Git commit panel (the "Save N files before commit?" question has no refocus of the commit message field, `commitFocus`) and Encyclopedia (docked panel, `enc.focus`), where a question can come from Cmd+W with unsaved edits. Fix: add the find bar (`fb.focusFind`), the commit field and Encyclopedia to `refocusUnder`.

### B23-P2 PROBLEM (M) Examples: the three action buttons have no key
Open Examples, pick a row with Down: Return, Cmd+Return, Alt+Return and Shift+Return do nothing (no question, no new tab, no status); Tab does not move off the search field. Show source, Open as Project and Run (and Close, besides Escape) are reachable only by the pointer. The hint line says nothing about keys. Routines, New Project and the palette act on Enter. ux-principles 6.1 (everything a mouse can do, the keyboard can do; Enter confirms). Fix: Enter runs the default (Open as Project, the primary button), and Tab reaches the buttons.

### B23-P3 PROBLEM (M) Tools and Emulators: Tab never reaches the buttons
Open Tools: Tab and Shift+Tab (8 presses each) keep the focus on the filter box; the path box ("Path to the program or file", "Use this path") and the row of buttons (Install with Homebrew, Locate, Open Homepage, Check Again) get no focus. Escape in the path box is handled, so the box was meant to be reached, but no key gets there. A keyboard-only user cannot install or locate VICE, the first-run task. ux-principles 6.1. Fix: Tab walks filter, list, path box, buttons, with a visible ring; Enter acts.

### B23-N1 PROPOSAL Encyclopedia keeps the old entry after "Nothing found"
With a query that matches nothing, the left list says "Nothing found." while the right pane still shows the last entry ("Fast screen clear"). It reads as a result for the query. An empty-state line in the right pane would say that nothing is selected.

## Checked, no issue

- Keyboard walk, EN, 900x700: Tools, New Project, Routines, Examples, Encyclopedia, Find in Files (bar), Settings, the palette and Table Generator, each 40 Tab and 40 Shift+Tab presses: no dialog closes, no key reaches the file, one Escape closes the dialog, and after the close the next typed key goes into the editor (focus returned). Tab does not move in Examples and Tools (B23-P2, P3); the other dialogs move or keep a single focus without a leak.
- Escape closes only the topmost thing: a question over Settings, Tools, Examples, New Project, Routines, a tool dialog and the REL form closes alone (the dialog stays open and takes the next Escape); a Settings clear question with Escape keeps the password.
- Focus ring: Settings Close (PL light), the Clear "Keep" and consent default buttons, the Tools filter, the New Project name field, the Examples search field all show a ring at 600x700 (light and dark where shot).
- Question wording and buttons, EN and PL, 600x700: no clipping.

## Not checked

- Git commit panel and Encyclopedia with a question over them (code reading only, see B23-P1); the Find in Files result list by keyboard; the REL form walk with Tab (only the question over it was driven).
- New Project and Routines buttons by Tab (Routines has Tab between search and the zero page field only; "Show code" and "Syntax" have Ctrl keys, not driven).
- Windows and Linux key names; screen readers; 200 % scale; 420 px width.
