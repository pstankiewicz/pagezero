# Audit 39, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f55-audit-b from f27-int (ea288f5e). Read-only audit; probes were temporary tests with headless rigs, deleted by exact name.

## Key findings (read first)

Totals: BUG 1, PROBLEM 4, PROPOSAL 1.

1. B39-B1 BUG: HVSC list in the SID panel cannot be used with the mouse. One click on any row plays the OLD selection and never selects the clicked row.
2. B39-P1 PROBLEM: Edit > Undo goes to the Effects editor while a hex (or picture/disk) tab is shown and the Effects panel is up.
3. B39-P2 PROBLEM: Raster timeline opens a routine's source by mouse only; no key path, no frame step by key.
4. B39-P3 PROBLEM: memory editor Undo/Redo message stays in the debug dock status line until the next edit or click, hiding the measure text.
5. B39-P4 PROBLEM (doc, XS): ux-principles 6.3 lists the Frame X-ray among single-click-jump tables; it does not jump on one click.
6. B39-R1 PROPOSAL: memory Undo steps survive Continue/Step; Undo then overwrites bytes the program changed since, silently.
7. Audit 38 B re-check: palette items Fixed; toast Fixed; Edit Undo by focus Fixed for code vs Effects, but see P1.

## Audit 38 B re-check

- B38-P2 (run/debug main command): Fixed. Probe with project: ">run" Build and Run first, then Run Tests; ">debug" Start Debugging / Continue first, Debug to Cursor second. PL same ("Uruchom debugowanie / Kontynuuj" first).
- B38-P3 (search/szukaj): Fixed. ">search" Find, Find Next, Find Previous, Find in Files; PL ">szukaj" Znajdz first.
- B38-P4 (PL ">w"): Fixed. Wytnij, Wklej first.
- B38-R1 (English title start in PL): Fixed. ">spr" Sprawdz wydajnosc 6502 first; ">pas", ">i" pinned in TestPaletteMainCommandsGolden.
- Judge: while debugging, ">debug" lists "Debug Panel: ..." rows after Start Debugging and Debug to Cursor (and above Continue in PL). EN Continue has no "debug" in its title, so it is not in this list at all. Acceptable: the main command is first, the panel rows are the next honest matches. (In my rig with dbgStatus.Active only, the panel rows showed disabled; in a real session they follow the same order.)
- Existing sweep tests (TestPaletteTopRowGolden, TestPaletteMainCommandsGolden, TestPaletteTitleStartsNotBelowLooseRows, toast, audit38 fix tests): pass. Exceptions in the sweep (CmdRun, CmdDebug and "core" lifts such as Find Next before Next Step) are consistent with the documented rule; judged fine.
- B38-R2 toast above Tools box: Fixed. TestToastClearOfSettingsAndToolsAt400 passes at 400 and 440 px high (action, warning, error, Settings and Tools). Not tried: below 400, PL.
- B38-P1 Edit Undo by focus: Fixed for code vs Effects (undoOwner via focus). Residue is P1 below.

## Items

### B39-B1 BUG (XS) HVSC list: mouse click selects nothing, plays the old tune
Repro: SID panel, HVSC tab, index ready (4 tunes), click row 3. Evidence (probe with real pointer events, deleted): ctls row2 (8,83)-(620,101), list (8,47)-(620,299); after one click sel stays 0 and a session plays the tune of row 0. Cause: sid_hvsc.go appends the "list" control (act = hvscPlay) AFTER the row controls and sidUI.ctlAt searches from the end, so "list" always wins over the rows; the row act (select, double click plays) is never reached. Present since the first commit (102014b8). Effect: click on a row plays the previously selected tune; a click on empty list space too; double click cannot choose a tune. ux-principles 6.3 (click selects, double click or Enter acts) is broken for this list; keyboard works. Fix: append the "list" control before the rows (or give it no act); add a pointer test that clicks a row. Size XS.

### B39-P1 PROBLEM (S) Undo stays on Effects when a non-text tab is shown
Repro: Music > Effects, change an effect (owner = Effects), open any file in hex view (or picture/disk tab), edit a byte, Edit > Undo. Evidence (probe): after openBin, undoOwner=2 (effects), undoTarget=effects, canStep true although the hex doc has its own undo. trackUndoFocus only sets undoCode when a text editor has focus (t.ed), and nothing resets the owner on tab switch. Fix: set undoCode when another tab kind takes the keyboard or when a tab is activated. Size S.

### B39-P2 PROBLEM (S) Raster timeline: mouse only
The chart and the routine rows use plain dockPainter.zone; Timeline is not a listTab, so Enter/arrows do nothing, and the frame prev/next/merged buttons have no key or command. The single click jump itself is a documented exception (6.3, manual 12). ux-principles 6.1 (mouse can do, keyboard can do) is not met. Fix: make the routine rows a list tab (listRow) and add a frame step key. Size S.

### B39-P3 PROBLEM (XS) Memory Undo/Redo message never clears
dbgMessage returns me.msg after note and Err; me.msg is cleared only in memPut and memClick (dock_memedit.go lines 67 and 161). After Undo, "$0802 is back to $EA." stays on the dock status line across Continue, Step and new stops, hiding the measure text. Not probed live; from code reading plus the existing test. Fix: clear msg when the stop changes (freshStop) or after a few seconds. Size XS.

### B39-P4 PROBLEM (XS, doc) X-ray is not a one-click-jump table
ux-principles 6.3 names the Frame X-ray table among the viewer tables that jump on one click. Code and manual 12.3 say: a click selects the cell, Enter or double click opens the source. The behaviour is the general rule and is better; fix the principles text. Size XS.

### B39-R1 PROPOSAL (S) Memory Undo after the program ran
Undo steps (64 max, 256 bytes) stay after Continue or Step. Undo writes the old bytes even if the program changed that address since. Suggest dropping the stack on resume, or saying so in the message.

## Fresh sweep results (no defect)

- SID HVSC keyboard: Enter plays, A adds, C copies path, arrows move. Only the mouse is broken (B1).
- Frame X-ray: click selects, double click or Enter jumps, Enter on a cell without source says so; keys documented. Consistent with the general rule.
- Raster timeline: single click jumps, as documented (manual 12). Keyboard see P2.
- Memory editor PETSCII drawing: probe of all 256 PETSCII and screen code glyphs at scales 1.0, 1.25, 1.5, 2.0 (cw 7, 9, 11, 14): 0 truncated, 0 wider than the cell. Existing memedit tests pass. Undo message wording fine ("$0802 is back to $EA.").
- Abort question: message is a fixed sentence plus a count ("N files ... will be reset; their copies are kept in the local history", cap note over 500). No file list, so nothing to bound. Buttons and default via modalDefault (danger never default), Escape cancels. Stash dirty and too-large questions: Cancel is the default, cancel button set. Stash clash lists are bounded to 8 names (joinShown).

## Not checked

- Whether the stash conflict/refusal note in the Git window is cut off: gitNote text is one line per "\n", drawn with drawText at panel width, 2 rows max. The conflict text (up to 8 file names plus "Resolve them in the Conflicts group ...") has no newline, so it may be ellipsised and lose the next step on a narrow panel. Suspected, NOT probed.
- Modal box height is not capped to the window (long stash names in the dirty question); not probed.
- Toast clearance below 400 px and in PL; pixels; Windows/Linux key labels.
