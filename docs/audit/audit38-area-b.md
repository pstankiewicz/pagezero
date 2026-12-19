# Audit 38, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f54-audit-b from f27-int (2c940bb6). Read-only audit; probes were temporary tests with headless rigs, deleted by exact name.

Method: shaper probe of PETSCII pieces on a scale grid; palette dump of about 1440 queries (every 3-letter prefix and word of all titles, EN and PL, with and without a project) on HEAD and on 617ef42e; pointer probes on the Variables panel; key and menu probes of Undo with the Effects tab up; toast probes with Settings and Extra tools.

## Key findings (read first)

Totals: BUG 0, PROBLEM 4, PROPOSAL 2.

1. B38-P1 PROBLEM: with the Effects tab up, Edit > Undo (menu, palette) acts on the Effects editor even when the code editor has focus; it is greyed when Effects has no history although the code has.
2. B38-P2 PROBLEM: ">run" and ">debug" do not list the main command first: "Build and Run" is row 6, behind four disabled "Run ..." rows; "Start Debugging / Continue" is outside the top 10. The golden test pins "Run Tests" and "Debug to Cursor".
3. B38-P3 PROBLEM: ">search" (EN) and ">szukaj" (PL) return 0 rows; the Find commands have no such keyword.
4. B38-P4 PROBLEM: PL ">w" lists 11 rows whose word "w" (the preposition) is lifted (Szukanie: w zaznaczeniu ...) before Wytnij and Wklej, which start with w.
5. B38-R1 PROPOSAL: in PL an English title start counts like a Polish one (">spr", ">pas", ">i").
6. B38-R2 PROPOSAL: Extra tools at 420x400 px: the toast covers the bottom 33 px of the dialog. 480 px high is clean.
7. Audit 37 B re-check: PETSCII cell FIXED (from scale 0.8 up); palette title-start-first FIXED with documented exceptions; Win+/Super+ labels FIXED; guard test improved.

## Audit 37 B re-check

- B37-B1 PETSCII cursor cell: FIXED. petPieceW gives (n+1)*cw. Probe: scales 0.70 to 3.70 step 0.05, sp 12/13/14/16, n 1..16: no truncator from 0.80 up. Residue at 0.70 and 0.75 (sp 12/13, n 13..16): not a normal scale (OS scales start at 1.0), not counted. The shipped test covers 1.0 to 2.5 and cursor 0..15.
- B37-P1 palette: FIXED. Query set: top row is never a title start/exact while an ENABLED title start exists, except documented lifts. Remaining cases are all one of three kinds: (a) the title start is disabled and an enabled row of the same band goes first (EN all/next/previous, local, c64: "Select All" before "Allocate Variables", "Find Next" before "Next Step", "Find Previous" before "Previous Tab", "Clear Local History" before "Local History", "Import from C64 Studio" before "C64 Keyboard"): by design; (b) PL where an English title start ranks as a title start (R1); (c) PL ">w" (P4). With a project open the list of such cases shrinks (all/next/previous only in EN). Compared with 617ef42e: 66 cases (no project) fell to 13, 68 to 11 (with project).
- Golden table review: entries are consistent with the rule. Questionable: "run" -> Run Tests, "debug" -> Debug to Cursor (see P2), "edit" -> "Edit Data at Cursor in Graphics Editor" (a user wanting the Edit menu gets a graphics command; second and third rows are Edit Snippets, Cut, so acceptable), "help" -> "Help: Examples...", "theme" -> "Theme: C64" (alphabetical accident, harmless), "con" -> Continue (disabled outside a debug session, pinned on purpose).
- PL verbs: ">buduj" top is "Eksportuj utwor trackera i zbuduj" (enabled) above "Zbuduj" (disabled with no project, score 69 vs 66; known). With a project open "Zbuduj" is first. ">zapisz" Zapisz, ">otworz" Otworz plik, ">uruchom" Uruchom testy (with a project: Uruchom testy, Uruchom program ponownie, then disabled rows; "Zbuduj i uruchom" row 7), ">zamknij" Zamknij zakladke, ">zamien" Zamien: fine. ">szukaj": 0 rows (P3).
- Guard test: now follows `c := st.Selection` variables and needs the lift at or after the fill. Test passes. Not re-reviewed: the roughly 45 fill sites without allowlist entry (they pass by containing a lift; the scan cannot tell which text sits on which fill; limits are written in its comment).
- Win+/Super+ labels: FIXED. FormatKey uses superLabel(runtime.GOOS): "Win+" on Windows, "Super+" elsewhere; the key parser still accepts super, meta and win, so a label round-trips. Side note: FormatKey takes a `mac` flag but reads runtime.GOOS for the label, so a test with mac false on darwin gives "Super+" (harmless).

## Items

### B38-P1 PROBLEM (S) Edit > Undo follows the Effects tab, not the focus
Repro: open a project, Music > Effects, press Shift+N (new effect), click into the code, type, then Edit > Undo (or palette Undo). Evidence (probe): Ctrl+Z with the editor focused reverts the typing (good), but Edit > Undo then removes the effect (effects 2 -> 1) and leaves the code. With no Effects history, canStep(false) is false (menu item greyed) while the editor has 1 undo step. Cause: canStep and editStep in shell.go test `m.visible && m.tab == musicTabSFX` before looking at the tab. Fix: route by focus (music panel tag focused -> Effects; else the shown tab); size S. UX principle 1.5 and feedback 3.1: the item must act on what the user is working in.

### B38-P2 PROBLEM (S) ">run" and ">debug" bury the main command
Repro: project open, palette ">run". Rows: Run Tests, Run to Cursor (disabled), Run to Raster Line (disabled), Run Scratchpad Entry (disabled), Run Back to Cursor (disabled), Build and Run (6th). ">debug": Debug to Cursor, then Debug Panel: ... rows; "Start Debugging / Continue" is not in the top 10 (PL same). Cause: a word inside a title scores below title starts; disabled title starts outrank an enabled word match in the same band. Fix: a keyword or a "primary command" lift for Build and Run and Start Debugging; update the golden table on purpose. Size S.

### B38-P3 PROBLEM (XS) ">search" finds nothing
EN ">search" and PL ">szukaj": 0 rows, although Find, Find in Files and Find Next are the answer. Fix: add keywords (search, szukaj) to the Find commands. Size XS.

### B38-P4 PROBLEM (XS) One-letter PL query lifts the preposition
PL ">w": rows 1 to 11 are Edit rows with the word "w" (Zawijaj wiersze via the English Word Wrap, Zaznacz wszystko, Szukanie: w zaznaczeniu, ...); Wytnij and Wklej are rows 12 and 13. Fix: no core-word lift for patterns under 2 letters (or for stop words w, i, z, do, na). Size XS.

### B38-R1 PROPOSAL (S) English title start equals a Polish title start in PL
rankCommands gives the English title no penalty when it starts with the pattern, so PL ">spr" lists "Szkielet multipleksera sprite'ow" (English "Sprite Multiplexer...") before "Sprawdz wydajnosc 6502"; ">pas" Wklej (Paste) before Paski rastra; ">i" Wstaw snippet (Insert) before Idz do pliku. Intended for ">build" finding Zbuduj. Fix: a small penalty (a few points) when only the English title starts with the pattern and a Polish title start exists.

### B38-R2 PROPOSAL (XS) Extra tools toast overlap below 480 px
At 420x400 the toast (action, warning, error) covers the lower 33 px of the Extra tools dialog (toast (28,346)-(408,374), dialog (20,0)-(400,379)). 480 px high: no overlap in Settings or Extra tools, EN and PL, widths 420, 600, 800, 1100, all four kinds; plain notes wait hidden by design. I did not find a minimum window size, so 400 px high may be reachable.

## Fresh sweep results

- Variables grid by pointer: no defect. Probe with real pointer events (panel offset found by hover): click on a cell with a user selects its row; second click opens vars.toml (double click works); click on an empty cell keeps the selection; click on a row selects; click below the rows selects nothing; wheel clamps. Existing tests only call varsClick directly. Observation: right click only takes focus, no menu (not counted).
- Ctrl+Z routing: see P1.
- Toasts beside Settings and Extra tools at 480 px: clean (R2 for 400 px).

## Not checked

- Raster timeline, Frame X-ray and SID HVSC double click (turn limit).
- Pixels; every palette result is from ranked rows, not drawn rows.
- The roughly 45 unlisted Selection fill sites of the guard.
- Windows and Linux real key labels (only code and tests read).
