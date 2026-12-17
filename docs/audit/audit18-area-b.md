# Audit 18, area B: re-check of audit 17 and the 600 px sweep with real data (f27-int)

Status: complete (see Not checked).

Method: branch f34-audit-b from f27-int (8e1815a3). Built throwaway probes (deleted before the commit) that, at 600x760, EN and PL, light and dark, opened each panel or dialog in the showcase project with real data (build errors, bookmarks, Find in Files results, local history versions, a profile and a raster timeline in a stopped debug session, sprite, charset, bitmap, tile/map, AFLI, IFLI, NUFLI and text screen editors with pixels), with `textClipSpy` armed, and took shots, which were looked at. The audit 17 items were re-checked with shots and the existing git tests. Only docs/audit/audit18-area-b.md is added.

## Key findings (read first)

Totals: BUG 0, PROBLEM 5, PROPOSAL 4.

1. Audit 17 B: eight items FIXED, two PARTLY fixed (B18-P1 tooltip clip, B18-P5 raw keys left in messages). Regressed: none.
2. B18-P1: the new tooltip for a cut status message is itself hard-cut at the window edge at 600 px.
3. B18-P2 and B18-P3: the Examples window at 600 px: the Topic dropdown leaves the dialog, and the example text and the Run note are cut with an ellipsis instead of wrapping.
4. B18-P4: the text screen editor's side panel hint is hard-cut in Polish.
5. All debug dock panels with data, Problems, Search results, Bookmarks, Local history, Settings below the first screen, the dark theme: no overlap or wrong state.

## Re-check of audit 17

- A17-P1 FLI "Show" switches cut in Polish: FIXED. AFLI shot PL 600: "Widok edytora 197-199" and "Kolumny błędu" are two whole switches, one under the other.
- A17-P2 Git "not trusted" notice cut: FIXED. PL shot 600: the notice, the full folder path and the explanation wrap; `textClipSpy` reports nothing.
- Branches tab "No branches." before the read: FIXED. Shot right after `setTab`: "Wczytywanie gałęzi…" (EN "Loading branches…"), the list after `refresh`.
- A17-P3 plain messages with a next step: PARTLY fixed. `status_no_ultimate`, `status_no_mega65_rom` and `status_no_dialect` now name the window to open and no config key. Still open: three strings keep a raw key (B18-P5), and none has an "Open Settings"/"Open Tools" button like the TeensyROM toast.
- A17-N1 tile/map editor map width: FIXED. At 600 px the map canvas, tile and char previews get about 300 px beside the left tool strip (shot PL `tiles`).
- A17-N2 tooltips for cut status text and settings rows: PARTLY. The status tooltip exists, but a long message is hard-cut at the window edge (B18-P1). Settings: the cut row "Address and cycles in the gutter" now has a shorter label that fits at 600 (PL shot); the row tooltip is code-tested, hover not seen in a shot.
- A17-N3 empty macro list: FIXED ("No macros yet. Edit > Macros > Record Macro makes one.").
- A17-N4 Tools licence and key on one line: FIXED (separate lines, EN and PL).
- A17-N5 Fit in FLI, NUFLI, text screen: FIXED. The 320 px picture fits the 320 px canvas at "Fit 1" in AFLI, text and NUFLI shots.
- A17-N6 music hint row: not re-checked by shot (see Not checked); the commit says the row is dropped when cut.
- Regressed: none.

## New items

### B18-P1 PROBLEM (S) Tooltip of a cut status message is cut at the window edge
At 600 px the status bar message "Bookmark added at src/main.asm:1. The list is in View > Panels > Bookmarks, and it keeps every bookmark of the project." (EN, same in PL) gets a tooltip, but the tooltip is one line wider than the window: it ends "...every bookmark of" at the right edge, and `textClipSpy` reports the tooltip text. Real Polish messages of about 90 characters ("Za mało miejsca na panel Historia lokalna: zamknięto Zakładki w kodzie, aby zrobić miejsce.") are near the limit. ux-principles 5.3 (text wraps by measured width). Fix: wrap the tooltip at the window width.

### B18-P2 PROBLEM (S) Examples: the Topic dropdown leaves the dialog at 600 px
The filter row (Search, Machine, Language, Topic) is one row. At 600 px the third dropdown starts inside the dialog and ends past its right edge and, in Polish, past the window ("T..." visible only). ux-principles 5.3 (button rows wrap instead of overflowing). Fix: wrap the dropdowns to a second row or shorten their text when narrow.

### B18-P3 PROBLEM (S) Examples: example text and the Run note are cut instead of wrapped at 600 px
The preview draws the example's README line by line with an ellipsis ("A coloured bar that bounces up and down the screen, dr...", "- how to ask the VIC-II for an interrupt at a raster line (..."); the part that teaches is lost. The note next to the buttons ("Run uses a temporary copy. Open as Project keeps your changes.") ends "Run uses a temporary co..." although it explains why there are two buttons (ux-principles 4.3). `textClipSpy` reports all of them, EN and PL, light and dark. ux-principles 5.3: prose wraps. Fix: wrap the preview lines by measured width and put the note on its own line when narrow.

### B18-P4 PROBLEM (S) Text screen editor: side panel hint hard-cut in Polish at 600 px
Under "Znaki" the hint "Brak zestawu znaków: wybierz czcio..." runs to the edge of the window and is cut with no ellipsis and no wrapping (shot `pl-g2-text`; `textClipSpy` does not see it, so it is drawn by another path). The tail is the instruction. ux-principles 5.3. Fix: wrap it in the panel width. English not seen in a shot.

### B18-P5 PROBLEM (S) Three messages still show a raw config key
`status_mega65_openroms` (en.toml:65: "when images.mega65_rom is empty", "set images.mega65_rom to it"), `ultimate_err_password` (:978, "(ultimate.password)") and `ultimate_err_no_address` (:985, "(ultimate.host)") name settings keys, in PL too. ux-principles 2.5 (no raw config keys in the UI). The first is the Open-ROMs notice for a BASIC 65 program and should say "locate your MEGA65.ROM in Tools > Tools and Emulators". Fix: same wording as `status_no_mega65_rom`; for the Ultimate errors point to Settings.

### B18-N1 PROPOSAL Local history: the version list column is narrow at 600 px
The list column ends "Save 2.6..." (the size of a version is cut) while the diff column has much free room. A wider list or the size first would keep it.

### B18-N2 PROPOSAL Tile/map editor captions are cut
"Znak $0000 z 84, użyty 98..." and "Kafelek 0 z 77, użyty 40x..." under the previews end with an ellipsis at 600 px; the counts are the point of the line. Wrap them.

### B18-N3 PROPOSAL Profile table: a long routine name is cut without an ellipsis
In the Profile tab a name wider than the column ("main_loop_with_a_rather_l") is hard-cut. Long names are rare but exist in C code (cc65). An ellipsis would show that it is cut.

### B18-N4 PROPOSAL Missing-setting messages have no action button
See A17-P3: the Ultimate, MEGA65 ROM and cartridge messages are now plain text, but the TeensyROM toast pattern (message plus "Open Settings"/"Open Tools" button) would match ux-principles 2.5 and 3.3 better.

## Checked, no issue

At 600x760, EN and PL, light and dark unless noted, `textClipSpy` and shots:
- Problems panel with 2 errors and 1 warning; Bookmarks panel with 3 entries; Find in Files with 18 results (PL dark); Insert Snippet picker (rows end with an ellipsis, allowed); Manage macros empty; Encyclopedia open and searched (list rows end with an ellipsis, allowed; text wraps); Game Routines (wraps); Local history with 3 versions (EN light); Tools and Emulators (vice; PL dark).
- Settings: Editor, Debugger, Real hardware and More sections read by scrolling (EN light, PL dark); every row and the Close button fit.
- Debug docks in a stopped session with real data: Profiler and Raster timeline (EN dark, PL light), Coverage, Heat, Rewind, Snapshots, Points, Watch: `textClipSpy` reports nothing.
- Graphics editors with pixel data: hires and multicolour sprites with the animation strip (the strip fits, PL), charset, bitmap, tile/map (PL), AFLI (PL), IFLI, NUFLI (EN dark), text screen.
- Two dialogs open at once: `runCommand` of Settings while Routines or Examples is open opens both, but keys and the native menu are gated while a dialog is open, and the palette closes dialogs, so it is not reachable by the user; not reported.
- Editor tab names end with an ellipsis when nine editors are open (allowed).

## Not checked

- Music panel hint row (A17-N6) by shot; X-ray and Flow with content (existing tests cover them at 600); Outline (no panel found; symbols are in the palette); Snippets list beyond the 2 built-in entries; Macros list with entries (the picker, not shot); the settings row tooltip by hover shot.
- Dark theme for every shot (only a subset was looked at in dark: Find in Files, Profiler, timeline, coverage, NUFLI, text, Settings, Tools).
- 420 px and 200 % scale; hover tooltips other than the status one; real Tab traversal, screen readers, Windows and Linux rendering.
