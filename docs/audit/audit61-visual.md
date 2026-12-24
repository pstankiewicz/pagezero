# Audit 61: visual pass over the areas 60A/B/C did not cover

Scope: hex view, Frame X-ray, Flow view, VIC lines, HVSC browser, the main
views in the light themes (PageZero Light, Solarized Light), and the 60B
leftovers (snippet titles, the `irq` completion entry, P10, P12, P13).
Method: headless screenshots (`PZ_SHOTS`), read by eye; names below are the
files the shot tests write (not committed). Rules are sections of
`docs/ux-principles.md`.

## Fixed in this branch

### V61-B1 (medium) Built-in snippet titles are English in the Polish UI
- Screen: completion popup, Edit > Insert Snippet in the Polish UI (V60B-P11).
- Rule: 8.1 (UI strings go through i18n).
- Fix: the three built-in snippets get titles per language (`snip_b_loop`,
  `snip_b_irq`, `snip_b_for` in en.toml and pl.toml); user and project
  snippets keep the name written in their file. Commit "Built-in snippet
  titles follow the UI language".

### V61-P1 (low) Git history and Local history diff panes use the UI font
- Screens: `git-history`, Local history diff (V60B-P12).
- The proportional UI font draws `--git` and `-0,0` with long dashes; the
  editor's diff tab uses the monospace font.
- Rule: 5.1.
- Fix: both diff columns draw with the monospace font.

## Checked, not a bug

### V61-N1 `irq` appears twice in the completion popup (V60B-P11)
Not a duplicate entry. One is the project's own label `irq` (from the
assembler's symbols), the other is the built-in snippet `irq`; both are real
and different (the snippet inserts a whole interrupt set-up). They look alike
because entries have no kind icon (see V61-R1). `snippet.Set.For` returns the
prefix once.

### V61-N2 Hyphens look long (V60B-P13)
The UI font is Go Regular, whose hyphen is wide; the source text is ASCII
`-`. Changing it needs another font or a glyph override, which is out of
scope here. The diff panes (V61-P1) are the place it hurt, and they are fixed.

### V61-N3 Hex view
`hex-pagezero-light-*`, `hex-solarized-light-*`: columns align, 16 ASCII
characters per row, selection readable in both light themes, Polish header
fits at 900 px. No bug found.

## Open

### V61-P2 (low) HVSC tab looks like a different program
- Screen: `sid-3-hvsc`. The HVSC panel is built from flat, mono-font
  controls (tab strip, Copy path, Add to project, Choose folder) unlike the
  buttons used everywhere else (kit buttons with icons). The transport row
  (play, stop, song) shows on the HVSC tab although no tune plays.
- Rule: 1.5, 5.1. Files are in the SID area owned by the 60C fix; left to it.

### V61-P3 (low) Memory map panel header is bare
- Screen: `solarized-light-en-1280-memmap`. Header "Memory map" has no icon and
  no close or zoom buttons, unlike the Frame X-ray and Flow headers. The empty
  text says "Build the project to see its memory map." while the status bar
  says "Build failed" (say why it is empty).
- Rule: 1.5, 5.1, 5.4.

### V61-P4 (low) VIC lines buttons are flat text
- Screen: `vic-solarized-light-pl`. "Nagraj ramkę", "Anuluj", "Wyczyść",
  "Tylko zapisy", "Kopiuj" are bordered mono-font boxes with no icons; the
  other debugger tabs use kit buttons. 60C file (dock_*), left to it.

### V61-P5 (low) Problems "Tests only" checkbox is drawn as text `[ ]`
- Screen: `solarized-light-en-1280-problems`. Rule 5.1 (use the checkbox
  control).

### V61-R1 Completion entries have no kind icon
Label, constant, snippet and word look alike (see V61-N1). Add a Lucide kind
icon per entry.

### V61-R2 Find match highlight is faint in Solarized Light
`solarized-light-en-1280-find`: the match box is a 38 percent yellow wash that
reads as grey on cream. Raise the alpha for light themes or add an outline.

### V61-R3 Flow view: the line-timeline header
`v15-*-flow-*`: "PAL, 312 lines" and "PAL/NTSC" sit side by side with no
spacing; the second looks like a toggle but has no pressed state.

### V61-R4 Hex view has no column header
No offsets (00 to 0F) above the byte columns.

## Light themes
Contrast is covered by `internal/theme` TestContrast (AA for all tokens);
the screenshots of the main editor, Tools dialog, dock, Problems, Find, Frame
X-ray and Flow in both light themes show no unreadable text, lost borders
or invisible icons. Items above are the only findings.
