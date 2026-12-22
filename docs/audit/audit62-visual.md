# Audit 62: visual regression pass over the 2026-12-22 evening changes

Method: headless screenshots (`PZ_SHOTS`) from the existing shot tests
(`TestUXAudit`, `TestUXBarShots`, `TestUXDockShots`, `TestUXMsgShots`,
`TestUXGfxShots`, `TestUXRestShots`, showcase/disk/music/emu tests) plus
throwaway probes (deleted) for the Variables switch, Find in Files, Bookmarks,
hex view, hover card and completion. Themes: PageZero Dark, PageZero Light,
Solarized Light (some views); English and Polish; 900 and 1440 px (some views
1280/800/600 from the existing tests). Files are under
`/private/tmp/claude-501/s/080986328533/scratchpad/shots62/` (not committed).
Rules are sections of `docs/ux-principles.md` (5.1 consistency, 5.4 empty
states, 8.1 i18n). Severity: B = bug, P = polish, R = recommendation.

## Bugs

### V62-B1 Disk legend: "selected file" swatch invisible in light themes
- Screen: `a/pagezero-light-en-1440-disk.png` (block-map legend).
- The swatch for "selected file" is white on a near-white panel, so only the
  words show; also no gap between "files" and "selected file" entries.
- Where: `internal/ui/diskview.go` (legend drawn near line 562, `legendH`).
- Rule: 5.1, contrast. Fix: draw the swatch with an outline or use the
  theme's selection colour.

### V62-B2 Problems panel header is misaligned
- Screens: `a/pagezero-light-pl-900-problems.png`, `a/pagezero-dark-en-1440-problems.png`.
- The "Tests only" checkbox sits about 4 px lower than its label and the
  close X sits lower than the "Problems / Errors: 2" text; the X is a bare
  glyph, not a kit button like Memory map and Flow headers.
- Where: Problems header drawing (string `problems_tests_only`).
- Rule: 5.1. Fix: vertically centre checkbox, label and X on one baseline;
  use the shared close button.

### V62-B3 Memory map empty-state text is cut off at 900 px
- Screen: `a/pagezero-light-pl-900-memmap.png`.
- "...żeby zobaczyć mapę p…" ends in an ellipsis; the message
  (`memmap_build_failed`) is the one that explains why the map is empty.
- Where: `internal/ui/memmap_panel.go:306`.
- Rule: 5.4. Fix: wrap the message over lines.

### V62-B4 Tutorial buttons clipped at 800 px
- Screen: `d/solarized-light-pl-tutorial-800.png`.
- Bottom row "Dalej / Wstaw rozwiązanie / Wszystkie sa…" runs off the panel.
- Where: `internal/ui/tutorial.go` (button row).
- Rule: 5.1. Fix: wrap the button row or shorten labels.

### V62-B5 Polish tutorial goal reads "JMP Zakończ wiersz klawiszem Enter"
- Screen: same as B4.
- `tut_enter` ("Zakończ wiersz klawiszem Enter.") is appended with a space to
  a goal that has no final full stop.
- Where: `internal/ui/tutorial.go:681`, `internal/i18n/locales/pl.toml:3671`.
- Rule: 8.1. Fix: end the goal with a full stop before appending, or join
  with ". ".

### V62-B6 Examples: description body is English in the Polish UI
- Screen: `a/pagezero-light-pl-900-examples.png`.
- Title and one-line summary are Polish, but "What it teaches" / "Things to
  try" bodies are English.
- Rule: 8.1. Fix: translate the bodies or state that they are English-only.

### V62-B7 Flow node info is missing a separator in Polish
- Screen: `d/v15-pagezero-light-pl-flow-1280.png`.
- Node text "Linia 50 Bajty 18, cykle 28": `flow_node_line` is joined to
  `flow_node_size` with a space only; also the irq1 node is clipped by the
  timeline column.
- Where: `internal/ui/flow_panel.go:693`.
- Rule: 8.1, 5.1. Fix: join with ", " and let the node text wrap.

## Polish

### V62-P1 Profiler / Raster timeline buttons are smaller than other kit buttons
- Screens: `b/pagezero-dark-en-profiling.png`, `a/pagezero-light-pl-900-timeline.png`.
- Row buttons ("Profile", "Reset", "Show so far", "Nagraj ramkę") are about
  16 px tall in a monospace font, against 22 px sans buttons in the debug
  toolbar. The hint "Naciśnij Nagraj:" names a button called "Nagraj ramkę"
  (`tl_none`, `internal/ui/profile.go:552`).
- Rule: 5.1.

### V62-P2 Watch tab/Variables All show no hint when empty
- Screen: `p/pagezero-light-pl-1280-all.png`.
- "Nie ma nic do pokazania." with no hint about adding an expression, while
  the Watch empty state has one. Rule: 5.4.

### V62-P3 Examples/Tools/Emulator panel buttons mix styles
- Screens: `d/emu-wide.png`, `d/emu-narrow.png`.
- "Back to editor" and "Close" are bordered mono boxes while "Pause", "Reset"
  are icon buttons; the three "ROM is not a known image" notes form a wall of
  mono text, truncated with "…" at 600 px. Rule: 5.1, 5.4.

### V62-P4 Tile/map editor: read-only values look like inputs
- Screens: `c/pagezero-light-en-1440-tiles.png`, `c/pagezero-dark-pl-900-tiles.png`.
- "Map size 20x12" and "Tile size 2x2" are drawn as text boxes but are
  read-only; at 900 px the PL info line is truncated ("kaf. 7…") and uses
  abbreviations ("zn.", "kaf."). Rule: 5.1.

### V62-P5 Music Tunes/Effects use another tab and font style
- Screens: `d/music-tunes.png`, `d/music-sfx.png`.
- Flat mono tabs, mono "—" steppers and unlabeled icon buttons, unlike the
  result tabs (Find, Bookmarks). The "Song music/title.sng in GoatTracke…"
  line is cut before the Locate button. Rule: 5.1.

### V62-P6 Hover card: last column touches the right border
- Screen: `r/pagezero-light-pl-hover.png`.
- "4+1 strona" has no right padding; the card border is faint in the light
  theme. Rule: 5.1.

### V62-P7 Completion popup: no kind icons for symbols and constants
- Screen: `r/pagezero-dark-en-complete.png`.
- Only the `irq` snippet has an icon; labels and constants have none, and
  the detail text is clipped at the window edge. Rule: 5.1.

### V62-P8 Run-on menu does not show the current machine
- Screen: `b/solarized-light-pl-selector.png`.
- "Maszyna ▸" gives no current value; "Uruchamiaj na" header followed by
  items that include a check only for VICE. Rule: 5.1.

### V62-P9 Key glyphs are cramped
- Screen: `q/pagezero-dark-en-1440-bookmarks.png`.
- "⌥⇧⌘H" in the empty state is drawn tiny and tight. Rule: 5.1.

### V62-P10 Flow "PAL/NTSC" toggle names both states
- Screen: `d/v15-pagezero-light-pl-flow-1280.png`.
- The button text does not show which standard is active. Rule: 5.1.

### V62-P11 Wide gap in the editor gutter at 1440 px
- Screen: `a/pagezero-dark-en-1440-main.png`.
- Address and cycle columns are empty for most lines, leaving about 150 px
  of blank space between line numbers and code. Rule: 5.1.

## Recommendations

### V62-R1 Debug inline values shown on a constant line
- Screens: `b/*-time-rewind.png`. Stop at a line that is a constant
  definition draws `A=$FF X=...` after `RASTER = $d012`. Probably the fake
  session in the test; confirm with a real stop.

## Checked, no bug
- Settings jump row and footer hint (wraps cleanly in PL at 900), Help and
  View menus, New Project list with tool badges, Tools summary, Import
  dialog, SID player at 900/1280 EN and PL, Disk toolbar (icons, labels),
  Variables switch (Locals, Globals, All at 1280/900/600), Rewind-off text,
  Find in Files and Bookmarks tabs, hex header alignment, editor tab icons,
  Polish karta/zakładka wording.

## Not checked
HVSC tab, heat-map and timeline buttons in all themes, sprite/charset/bitmap
editor bars, Music in the light theme, completion in Polish with symbols,
dialog titles beyond Settings/Examples/New Project/Tools, Solarized Light for
most views.
