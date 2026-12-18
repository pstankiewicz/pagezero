# Audit 32, area B: UI and interaction (f27-int)

Status: in progress (draft committed early; see Not checked at the end). Branch f48-audit-b from f27-int (de8abdf8).

Method: throwaway tests in the ui headless harness (deleted before the final commit), code reading.

## Key findings (read first)

Totals: BUG 2, PROBLEM 0, PROPOSAL 0 (draft; updated below as the audit goes).

1. B32-B1 BUG: Ctrl+. with the keyboard in the Problems panel offers the fixes of the caret line, not of the selected row.
2. B32-B2 BUG: after the quick fix menu closes (applied or Escape), the keyboard is in the editor, not in the panel. Enter or Down then act on the document (Enter inserts a newline).

## Items

### B32-B1 BUG (S) Quick fix from the Problems panel fixes the wrong problem
Repro: `10 poke 1024,300` / `20 print` / `30 poke 1025,400`. Open Problems (two rows). Focus the panel, Down, Down (row 2, line 3, value 400 selected; the caret stays on line 1). Press Ctrl+. The menu says "Use 44 (the low byte)" and "Explain: POKE value 300 ...", i.e. the fix of line 1. Evidence: probe test; panel.go `filters()` takes `.` with the shortcut modifier but `update` has no case for it; the key falls through to the global `quickFix` (assist.go `quickFix`), which reads the caret line. `fixReq` is declared and read in `afterPanel` but nothing sets it, and `portFixSelected` only knows portability issues. Arrow keys in the panel never move the caret (only Enter or a click does). Applying the item changes a line the user did not select. Fix: in the panel handler, on Ctrl+. jump to the selected problem first (as Enter does, without stealing focus) or open the quick fix for the selected row's file and line; keep the portability fix path. Test: two problems, select row 2, Ctrl+. offers the fix for line 3.

### B32-B2 BUG (S) Focus does not return to the Problems panel after the quick fix menu
Repro: same rig. Panel focused, Ctrl+. (menu opens), Escape or pick an item. `Source().Focused(&panel)` is false afterwards; focus is in the editor. Press Enter: the document gets a newline (text "10 poke 1024,300\n\n20 print..."), Down moves the editor caret. Evidence: `closeMenus` calls `refocus`, which goes to the editor. ux-principles 6.2 (focus returns where it was). Fix: remember the focused tag when a context menu opens and restore it on close (the same for the popup menus opened from other panels). Test: panel focused, Ctrl+., Escape, panel still focused.

## Not checked

(updated at the end)
