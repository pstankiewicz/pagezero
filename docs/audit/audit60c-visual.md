# Audit 60c: visual UX of debugger, graphics, SID, disk, emulator

Method: headless screenshots (PZ_SHOTS) of the debug, graphics, SID, music,
disk, profiler and snapshot shot tests, plus a throwaway probe of the built-in
emulator panel (synthetic ROMs; probe deleted). Dark and light-purple ("c64")
themes, English and Polish, 1280, 900, 600 and 420 px wide. Screenshots live in
the scratchpad (`/private/tmp/claude-501/s/080986328533/scratchpad/shots60c/`)
and are not committed.

Not covered (no shot test, not rendered): hex view, Frame X-ray, Flow, VIC
lines view, SID/CIA chip tabs beyond I/O and SID, HVSC browser, light theme
of every screen. A follow-up pass should render them.

Rule numbers refer to `docs/ux-principles.md`.

## Broken or wrong (B)

### V60C-B1 (high): raw config key in the Rewind tab and in the Step Back tooltip
Screenshot `c64-en-time-rewind.png`. The tab shows only grey text: "Rewind is
off: it needs a VICE debug session of machine code or BASIC and [debug] rewind
= true." Where: `internal/i18n/locales/en.toml:4258` (`status_rewind_off`, pl
same), used in `ui/dock_rewind.go:34,88,115` and `ui/debugbar.go:119`.
Rule 2.5 (no raw config keys; name the thing and the next step with an action),
3.5 (empty panels offer the command). Fix: say "Rewind is off. Turn it on in
Settings (Debugger > Rewind) and start a VICE debug session", with an "Open
Settings" button in the tab; keep the key name only in the manual.

### V60C-B2 (high): sprite multiplexer list is unreadable
Screenshot `gfx-mux.png`. Rows 3 to 10 ("3: sprite 2 at Y 80") are light text on
a light orange fill: contrast far below the minimum. Where: the multiplexer
row painter in `ui/tool_sprites.go` (hard-coded orange for rows over the limit).
Rule 5.1 (no hard-coded colours), 5.2 (contrast in every theme). Fix: use a
theme warning token for the fill and the matching on-colour for the text, or
draw a warning stripe instead of filling the row.

### V60C-B3 (high): stale, unrelated status-bar message while debugging
Screenshots `dbg-en-stopped.png`, `dbg-en-drive-split.png`. Paused at $0803 the
status bar still reads "Running in VICE, but no start address was found: if
nothing happens, add a BASIC SYS line, set the start address (the origin
directive of your assembler, for example `*= $c0..." (clipped, with a raw
backtick, and it pushes out the useful "Reason: ..." text that every other stop
shows). Where: `ui/commands.go:923` (`status_no_start`), set at Run and never
cleared when the program stops. Rules 3.1, 5.3 (ellipsis ok, but the message is
wrong for this state), 2.5. Fix: clear transient run messages on stop; move the
long advice to a toast with an "Open manual" action and shorten the status
text.

### V60C-B4 (medium): stale "Converted to NUFLI" status in unrelated editors
Screenshots `gfx-mux.png`, `gfx-nufli.png`. The status bar keeps "Converted to
NUFLI, 3600 cells marked as conflicts" after switching tabs to a sprite
multiplexer editor. Rule 3.1 (feedback tied to the action). Fix: scope status
messages to the tab that produced them, or expire them on tab switch.

### V60C-B5 (medium): Memory map empty text is wrong after a failed build
Screenshot `pagezero-dark-en-1280-memmap.png`. Status bar says "Build failed"
while the panel says "Build the project to see its memory map." with no button.
Where: `ui/memmap_panel.go:292` (`memmap_no_build`). Rules 3.5, 2.5. Fix: two
messages ("Build the project..." with a Build button; "The last build failed.
Fix the problems to see the map." with a Show problems button), and a close
button or icon in the panel header.

### V60C-B6 (medium): "1 songs"
Screenshot `music-tunes.png` ("5 pages, 1280 bytes, 1 songs, 1 SID") and the
SID player ("3 songs"). Where: `i18n/locales/en.toml:1775,2053,2103` (templates
without plural handling). Rule 2.2. Fix: use the plural helper in English too
("1 song"), check Polish forms (1 piosenka, 2-4 piosenki, 5+ piosenek).

### V60C-B7 (low): lone state text duplicates between toolbar and status bar
Emulator panel, `emu-en-2-running.png`: the same sentence "The C64 has the
keyboard, F1 to F8 included. F12 or Back to editor gives it back..." is shown
in the panel toolbar (cut off at "gives it...") and again in the status bar. The
toolbar copy is clipped, so the useful part ("F12 gives it back") is only in
the status bar. Where: `ui/emu_panel.go` `emuStateText` / `layoutEmu`,
`ui/statusbar.go:327`. Rule 5.3, 3.1. Fix: toolbar shows a short badge
("Keyboard: C64", "Paused", "Warp") and the long sentence only in the status bar
or a tooltip.

## Confusing or inconsistent (P)

### V60C-P1 (high): emulator info line is clipped and far from the toolbar
Screenshots `emu-en-2-running.png`, `emu-en-5-narrow.png`, `emu-pl-4-paused.png`.
The ROM and drive notes ("This KERNAL has LOAD and SAVE code PageZero does not
know, so drive 8 is off. Choose another KERNAL in Settings. . The character
ROM is no...") sit alone at the bottom edge on one line and are cut off; at 600
px the key advice is lost. There is no action button although it says "Choose
another KERNAL in Settings". Where: `ui/emu_panel.go` `layoutEmu` (info line
`p.text(... u.info ...)`), `emuRefreshInfo`. Rules 2.5 (message plus action),
5.3 (wrap by measured width), 3.5. Fix: wrap to as many lines as needed, put
it under the toolbar, add an "Open Settings" button (focus on the KERNAL row).

### V60C-P2 (high): emulator toolbar uses unlabeled dim icons and a mono text button
Screenshots `emu-en-3-keys.png`, `emu-en-5-narrow.png`. Reset, warp, disk and
folder are small dim icons with no label; the joystick control is a mono
"Joystick: off" box of a different style; only Pause is lit. The folder icon
(mount project folder) and the drive icon (mount disk image) look alike and the
meaning needs a tooltip. Where: `ui/emu_panel.go` `layoutEmu` toolbar. Rules
5.1 (shared button kit), 5.5 (tooltips exist but no accessible hint visible),
6.4. Fix: use the shared icon+label toolbar button used by the debug bar
(Pause, Reset, Warp), group "Disk" actions (image, folder) behind one Disk
menu, show the joystick as a toggle button with icon and current port.

### V60C-P3 (high): the Registers pane is repeated on every CPU, Memory and Chips tab
Screenshots `c64-en-cpu-disasm.png`, `c64-en-memory.png`, `c64-en-chips-io.png`.
A 240 px left pane (Registers, flags, raster, "breakpoint") appears in every sub
tab, while the CPU tab also has a "Registers" sub-tab that shows the same pane
again and the default CPU sub-tab is "Call stack". Memory is also nested as
Memory > Memory. Where: `ui/dock*.go` (dock layout). Rules 5.4 (one term per
thing), 3.5. Fix: drop the redundant "Registers" sub-tab (or make it the
full-size view with extra info), rename inner Memory to "Hex", default to
Disassembly or Call stack consistently, and let the pane collapse state persist.

### V60C-P4 (high): three overlapping variable tabs
Screenshots `c64-en-cpu-watch-empty.png`, `locals-tab.png`. "All variables",
"Locals" and "Variables" sit next to each other plus "Watch"; a user cannot tell
which to open. Rule 5.4. Fix: one "Variables" tab with a scope switch (Locals /
Globals / All) and a search field; keep "Watch" separate.

### V60C-P5 (medium): Breakpoints tab empty state offers the wrong action
Screenshot `c64-en-points.png`. Text: "No breakpoints. Click the gutter or press
shift-opt-cmd-B on a line." The only button is "Add watchpoint" (and again in
the header) while the stop reason shown in the status bar is "breakpoint
src/main.asm:12". There is no "Add breakpoint at cursor". Where:
`ui/dock_empty.go:150`. Rules 3.5 (offer the command that fills the panel), 1.1.
Fix: primary button "Add breakpoint at cursor"; watchpoint as the second one.

### V60C-P6 (medium): Profiling and Raster timeline buttons look like a different app
Screenshots `c64-en-profiling.png`, `pagezero-dark-en-1280-timeline.png`,
`heat-tab.png`. Small mono text buttons ("Profile", "Reset", "Show so far",
"Clear", "Copy CSV", "Capture frame", "Cancel", "Help"), disabled ones barely
visible, no icons, no reason why Clear/Copy CSV/Cancel are disabled. The help
text mentions "Profile (on)" and "Snapshot" and "Heat map" that are not on
screen. State pills ("Exact writes (watchpoints): off", "Exact range: not set")
look like labels but are toggles. Where: profiler and heat-map painters
(`ui/dock_*` for profile and heat). Rules 5.1, 1.5 (disabled says why), 5.5.
Fix: use the shared button kit with icons (Play/Square/Camera), tooltips for the
disabled reason, a real toggle for the exact-writes pills, and rewrite the text
to match the visible buttons.

### V60C-P7 (medium): SID player duplicates its transport controls and clips at the bottom
Screenshots `c64-en-1280-sid-playing.png`, `pagezero-dark-en-900-dock-3.png`,
`pagezero-dark-en-1280-timeline.png`. Pause/Stop/Prev/Next/"Song 1/3" appear in
the header strip and again in the "Playback" card. The Voices card (Pan row) and
"Add to project" are cut by the panel bottom at 720 px with no scroll hint; at
900 px register lines wrap mid-row ("PW" / "$800 50%"). "Length unknown: no
Songlengths database" has no action. Where: SID player panel (`ui/sid_*.go`).
Rules 5.3 (long mono rows end with ellipsis, never break columns), 3.5. Fix:
remove one transport, make the panel scroll, keep register rows on one line
(narrow: drop columns), add "Download Songlengths" to that note.

### V60C-P8 (medium): Music Tunes/Effects panels use a terminal look
Screenshots `music-tunes.png`, `music-sfx.png`. Letter-key chips ("A Add", "I
Include", "R Relocate" ...), a footer key legend and a `[Locate tracker...]`
bracket link, no icons, no mouse affordance on field rows ("voice", "note",
"attack"; changed only with Left/Right). Looks unlike the rest of the IDE.
Rules 5.1 (shared kit), 6.3 (mouse friendly), 1.1. Fix: render with the shared
button/list/field kit, show the key as a hint on the button, steppers (- value
+) for the effect fields.

### V60C-P9 (medium): Disk view toolbar is a wall of text buttons
Screenshot `disk-3-polish.png`. Twelve solid-blue buttons with no icons or
grouping beyond thin separators, two rows in Polish; "ID...", "Typ", "Blokada"
and "Uruchom" vs "Uruchom dysk" are ambiguous; the right legend "< zablokowany,
del separator" is unexplained; the block map (track numbers, coloured blocks)
has no legend or title. Disabled "Ponow" has no reason. Where: disk tab
painter (`ui/disk_*.go`). Rules 5.1, 5.4, 1.5. Fix: group (Run | Import/Export |
Edit | Order | Disk), icons plus tooltips, add a map legend (free, used,
selected file, directory), explain markers in a tooltip.

### V60C-P10 (medium): tile/map editor control panel is dense and ambiguous
Screenshot `c64-en-1280-tiles.png`. One row holds "Char -/0/84 +, Tile
-/0/77 +, Width, Height, Sheet, Tile, Map" so "Tile" appears twice with
different meanings; "CTM v 7", "Turn chars too", "Optimise", the 40x25/38x24
toggles and the "Map size 20x12 / Tile size 2x2" read-only fields have no
tooltips or headings. Char editor canvas is black with a large unused area.
Rules 5.3, 5.4, 1.1, 5.5. Fix: group into labelled sections (Chars, Tiles, Map,
Sheet), rename the second "Tile" to "Tile size"/"Tile index", add tooltips and an
empty-state line for a black canvas.

### V60C-P11 (medium): zoom "Fit 25", "Fit 1", "Pepto" are cryptic
Screenshots `c64-en-1280-sprites-mc.png`, `c64-en-900-bitmap.png`. The "Fit N"
button shows the current zoom factor only after the word Fit, so it reads like
a command; "Pepto" is a palette name with a palette icon, with no label that
this switches the colour palette. Where: shared graphics toolbar
(`ui/tool_gfxbar.go` or similar). Rules 5.4, 5.5. Fix: "Zoom 25x" with a Fit
action in the menu/tooltip; "Palette: Pepto".

### V60C-P12 (medium): sprite counters read like fractions
Screenshots `c64-en-1280-sprites-mc.png`, `gfx-mux.png`. "Sprite 0/4" next to
the add and delete icons while the list shows sprites 0 to 3: it is an index
over a count but looks like "0 of 4". Rule 5.4. Fix: "Sprite 1 of 4" (or "#0,
4 total"), same for animation "fly 1/1" and "Frame 1/4".

### V60C-P13 (medium): charset sheet unreadable and duplicated labels
Screenshot `c64-pl-900-charset.png`. "Znak $21" is shown twice (next to the
Multicolour toggle and under the sheet), the 256-char sheet is a 100 px noise
block with a 1 px selection mark, and "Wielokolorowy" is a toggle whose on/off
state is not visible. Rule 5.1, 1.5. Fix: show the sheet at a readable scale
(32 px per row, scrollable), print the character once, make the toggle show
state.

### V60C-P14 (medium): import dialog hides why options are disabled and what the images are
Screenshot `c64-en-1280-import.png`. "Text" and "Text MC" are dimmed without
a reason; source and preview images have no captions; "Error (mean colour
distance): 17.2" has no scale or good/bad meaning; the "Picture:" field at the
bottom of the window is unrelated to the dialog. Rules 1.5, 8.1, 5.3. Fix:
tooltip "Needs 320x200 text-mode source" (or the real reason), captions
"Original / Result", an error rating ("17.2 of 255: good/poor"), remove or
explain the field.

### V60C-P15 (low): emulator Settings rows hide behind VICE rows
Screenshot `emu-en-6-settings.png`. The "Emulator" section is full of VICE
options (warp, sound, window, quit) and the built-in emulator ROM rows (KERNAL
ROM file ...) sit at the bottom under the same heading, with no mention that
they are for the built-in emulator. The hint text is good. Rule 5.4. Fix:
separate headings "VICE" and "Built-in emulator".

### V60C-P16 (low): two docks stacked leave the editor 5 lines high
Screenshots `pagezero-dark-en-900-dock-3.png`, `pagezero-dark-en-1280-timeline.png`.
Debug dock plus SID player at 630 px height leaves about 5 editor lines and the
debug-line row is clipped under the dock edge. Rule 5.3. Fix: give the editor a
minimum height (collapse the lower dock to a tab strip when the window is too
short).

### V60C-P17 (low): inline value annotations collide with line numbers and text
Screenshots `debug-sid.png`, `c64-en-running.png`. The "A=$00 X=$00 ... nv-bdizc"
annotation is drawn on the BASIC line 10 over the line number glyph ("10 print
1"), and duplicated annotations appear on one line ("lda #1  A=$00  A=$00 X=$00
..." in `dbg-en-stopped.png`). Rule 5.3. Fix: draw annotations after the line
end with a gap, de-duplicate (the register annotation and the per-operand one).

### V60C-P18 (low): NUFLI help text wraps with a huge line gap
Screenshot `gfx-nufli.png`. "NUFLI: edits flip bitmap and sprite bits, colours
/ stay" breaks after "colours" with a double-height gap. Rule 5.3. Fix: use the
shared wrapped-text component.

## Improvements (R)

- V60C-R1 (medium): Memory view "Type bytes" and Heat map "Help" buttons: add
  icons and a tooltip stating the mode ("Type hex bytes at the cursor", rule 1.1).
- V60C-R2 (medium): Watch empty state "Try counter, b($d020), w(ptr) or $0400"
  is cryptic for beginners; add one line explaining the b()/w() forms or a
  "What can I watch?" link (rule 3.5).
- V60C-R3 (low): "Player: play $1003 - click to measure" (debug SID tab) is a
  button drawn as text; give it the button look (rule 5.1).
- V60C-R4 (low): the Graphics debug tab shows its settings as bordered pills
  ("Mode: characters", "Address: $2000") that look like buttons; if they cycle
  on click say so in a tooltip, otherwise draw them as plain text (rule 5.1).
- V60C-R5 (low): Debug bar order: Continue, Stop, Restart | Step Over/Into/Out,
  Run to Cursor | Apply Changes, Build | Step Back is sound; consider moving
  Step Back next to the step buttons so all stepping lives together.
- V60C-R6 (low): the Computer / Drive 8 switch has no label; a user may not
  know "Drive 8" shows the 1541 CPU. Add a tooltip "Debug the disk drive CPU".
- V60C-R7 (low): emulator empty state (before the ROMs are read) shows only a
  starting note; add a progress indicator or "Starting..." label (rule 3.1).
- V60C-R8 (low): bitmap and charset editors leave 40 percent of the canvas
  unused at Fit 1; add a "Fit window" that respects the aspect ratio (rule 5.3).

## Top of the list

1. V60C-B1 raw `[debug] rewind = true` in the UI.
2. V60C-B2 multiplexer rows unreadable (contrast).
3. V60C-B3 stale "no start address" text hides the stop reason.
4. V60C-P1 emulator info line clipped, no action.
5. V60C-P3 and V60C-P4 duplicated registers pane and three variable tabs.
6. V60C-P2 emulator toolbar inconsistent with the debug bar.
7. V60C-P7 SID player duplicate transport and clipping.
8. V60C-P8 Music panels have a terminal look.
9. V60C-P9 Disk toolbar.
10. V60C-P10 Tile/map control panel.
