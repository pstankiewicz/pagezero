# Audit 17, area B: Git panel re-check and the 600 px sweep (f27-int)

Status: complete (see Not checked).

Method: branch f33-audit-b from f27-int (facf2bce). Ran `TestGitPanelNarrowNoOverlapNoCut` and `TestGitPanelNarrowScreenshots` (PZ_SHOTS, scratch dir outside the repo) and looked at the shots. Built throwaway probes (deleted before the commit, git status clean) that, at 600 px wide, EN and PL, light theme: (a) ran every command of `ide.AllCommands` in a fresh window with `textClipSpy` armed and took a shot; (b) opened every debug dock panel (`ide.PanelCommands`) in a stopped debug session; (c) opened the sprite, charset (hires and multicolour), bitmap, text screen, tile/map, charset project, FLI and NUFLI editors. Looked at the shots (EN and PL side by side) for the panels and dialogs listed below. Only docs/audit/audit17-area-b.md is added.

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 6.

1. B16-P1 and its follow-up are FIXED, no regression (Git panel, 600 and 1280, EN and PL, light and dark, all six tabs, operation, diverged and long-branch cases).
2. A17-P1: the FLI editor's "Show" buttons are hard-cut in Polish at 600 px.
3. A17-P2: the Git "not trusted" notice is cut with an ellipsis at 600 px instead of wrapping; the warning sentence is lost.
4. A17-P3: three status messages still tell the user to edit a raw config key in a file (Ultimate address, MEGA65 ROM, cartridge image).

## Re-check of audit 16

- B16-P1 Git panel overlaps and clips at 600 px: FIXED. Shots `git-{en,pl}-{600,1280}-pagezero-{dark,light}-{0..5}`: the tab row wraps above the toolbar; the toolbar buttons (Fetch, Pull, Push, Refresh) sit right-aligned on the branch line; "Amend: off" / "Amend: wył." is whole in the commit row, which wraps to two rows. Nothing overlaps or leaves the window on any of the six tabs.
- Follow-up (operation banner, diverged banner, long branch): FIXED. A probe shot with `Operation = rebase`, an upstream that is 1 ahead and 2 behind, and a 60-character branch (600 px, EN and PL, light and dark): the rebase banner wraps to two lines and its Continue and Abort buttons wrap below it; the long branch ends with an ellipsis before the toolbar and does not touch it (the tooltip is covered by the code test; hover not tried in a shot). `TestGitPanelNarrowNoOverlapNoCut` (en and pl, 600 and 1280, plain, operation, diverged, longbranch, six tabs) passes.
- Regressed: none.

## New items

### A17-P1 PROBLEM (S) FLI editor "Show" segments are hard-cut in Polish at 600 px
In the FLI editor side panel at 600 px (PL shot, AFLI), the segmented control under "Pokaż" draws "Widok edytora 197-19" and "Kolumny błędu" cut at the segment edges, without an ellipsis; in English "Editor view 197-199" and "Bug columns" fit with no spare room. At 1280 px the panel is wider and PL fits. ux-principles 5.3 (button rows wrap instead of overflowing, no hard clip). Key `gfx_fli_editor_view` (pl.toml:3655) and the neighbouring "bug columns" key. Fix: stack the two toggles one under the other (or wrap) when the panel is narrow.

### A17-P2 PROBLEM (S) Git "not trusted" notice is cut instead of wrapping at 600 px
With the Git panel opened in an untrusted folder (`git.toggle`, 600 px, EN and PL), the second line (`git_state_untrusted`: folder path and "is not trusted") and the explanation under the buttons ("A repository can name programs in its own configuration; trust the folder only if you know where it came from.") are each drawn on one line and end with an ellipsis ("...is not..." and "...came fro..."), although the panel has plenty of free height. `textClipSpy` reports both. The explanation is the reason for the safety question (ux-principles 4.3) and is not readable. ux-principles 5.3 (text wraps by measured width). Fix: draw both with the wrapping helper; the path may keep an ellipsis in the middle.

### A17-P3 PROBLEM (S) Missing-setting messages name a raw config key and a file, with no action
`status_no_ultimate` ("The Ultimate address is not set. Set ultimate.host in /path/settings.toml"), `status_no_mega65_rom` and `status_no_dialect` (en.toml:977, 64, 66; commands.go:504-520, key from `st.SettingsKey`) show a raw key and the settings path in the status bar only, with no "Open Settings" action. At 600 px the bar also cuts it ("Set ultimate.host in /var/f..."). ux-principles 2.5 says exactly this form must not be used ("Never 'Set tools.vice in the settings'"); the VICE, x16emu and xmega65 messages and the TeensyROM toast ("No TeensyROM port is set. Open Settings and choose the port." with an "Open Settings" button) already follow the rule. Fix: same wording and a toast with the button that opens Settings > Real hardware (Ultimate) or Tools (ROM, images).

### A17-N1 PROPOSAL Tile/map editor leaves little room for the map at 600x760
At 600 px the tile/map editor stacks its property block (mode, colours, sizes, buttons, name, live-in-VICE, hint) above the editing area; it uses about 520 px of 760, so the map canvas and its tools get about 100 px (shot `tiles`, EN and PL; the "Start here" guide toast also covers part of it, that one is transient). The usage line already has shortened wordings for narrow windows, so the layout was thought of. Not counted as a PROBLEM because it needs a design choice (collapsible or scrolling property block). ux-principles 5.3.

### A17-N2 PROPOSAL Status bar message has no tooltip when it is cut
At 600 px a long status message ends with an ellipsis ("Bookmark added at src/main.asm:1. The list is in View >..."), and the part that says where the bookmark went is lost (ux-principles 3.4). The message part of the bar (statusbar.go:461) has no tooltip or other way to read the rest. The same applies to the snippet-picker preview rows and to "Address and cycles in the gutter (hidden when the w..." in Settings (the part that matters is the end). Idea: tooltip with the full text for any ellipsised status or settings row.

### A17-N3 PROPOSAL Macro list says "No matches" when there are no macros
`edit.macroManage` ("Choose a macro to rename or delete") with no macros shows only "No matches" / "Brak wyników". ux-principles 3.5 (an empty list explains what fills it and offers the command): say "No macros yet. Record one with Edit > Macros > Record Macro."

### A17-N4 PROPOSAL Tools dialog runs licence and settings key together
In Tools and Emulators the detail line reads "Licence: GPL-2.0-or-later Key in the settings file: vice.c64" with no separator (EN and PL, 600 px). The raw key is shown on purpose here, but the two facts read as one; put the key on its own line.

### A17-N5 PROPOSAL Picture larger than the canvas at "Fit 1"
In the FLI, NUFLI and text screen editors at 600 px the canvas is 313 px wide and the 320 px picture (plus the 24 px bug strip) starts at the left edge and is cut at the right while the zoom label says "Fit 1" (shots `fli`, `text`). Not tried whether the view pans. A fit that cannot go below 1x could say so or pan.

### A17-N6 PROPOSAL Music key strip repeats the buttons and is cut
The music panel at 600 px shows a button row (A Add ... V SID chips) and, below it, a text hint row with the same keys that ends "V SI..." (EN) and "E ekspo..." (PL). The ellipsis is allowed (5.3), but the second row adds nothing the buttons do not show at this width.

## Checked, no issue

At 600 px, EN and PL (shots by command or probe), no overlap and no hard clip beyond the items above:
- Command palette (`view.palette`), About, Settings (list, search, Close), Packers comparison dialog, Tools and Emulators (list, buttons wrap, PL too), Table Generator (`tools.table`), Find in Files, Local history panel (empty state text wraps), Variables Map panel (header buttons, text wraps), Manage macros picker, Hardware toast (TeensyROM) with its "Open Settings" button, graphics "new file" strip (buttons wrap in PL), Music panel (tabs, buttons wrap), Memory dock tab (hex dump, ASCII column and tabs in PL), Chips > VIC lines (text wraps), the stopped debug toolbar and status bar ("Wstrzymano pod $085E  Powód: ..." ends with an ellipsis).
- Sprite, charset, bitmap, text screen, NUFLI and tile/map editors: toolbar, side panels, segmented controls and buttons fit in EN and PL (sprite's "Wielokolorowy", "Nakładka", "Multiplekser" fit; NUFLI description wraps).
- All 20 debug dock panels (`ide.PanelCommands`) in a stopped session at 600x760, EN and PL: `textClipSpy` reports nothing.
- All 349 commands run once at 600x760, EN and PL (fake deps): no panic; `textClipSpy` reports only status-bar messages and the items above. The remaining reported strings are status messages with ellipsis (bookmark, PETSCII keys, machine set, macro record, drive code, lint, scripts not found) and list rows with ellipsis (Examples, Insert Snippet, Open Recent paths); allowed by 5.3, see A17-N2.
- Light theme only for part 2; the Git panel was looked at in dark and light.

## Not checked

- Dark theme of the part 2 sweep (only light shots were read); 420 px and 200 % scale.
- The dock panels with real data (the fake session has registers and memory only: profile, timeline, coverage, heat map, rewind and snapshots were empty states); X-ray, Flow, Routines, Encyclopedia and Examples with content (existing tests cover Flow and X-ray at 600); Outline, Problems and Search with results; the Bookmarks panel with entries; Local history with versions; Macros list with entries; Snippets with a long list.
- Settings pages below the first screen (only the first rows were seen at 600 px); the Real hardware rows (checked in audit 16).
- Sprite, charset and bitmap editors with real pixel data and the animation strip (the first-run guide toast covered the strip in the shots); the Git "No branches." text in the Branches tab shot, taken right after `setTab` (likely an async load, not a defect, not confirmed).
- Hover tooltips in shots (only code-tested for the Git branch line); real Tab traversal, screen readers, Windows and Linux rendering.
