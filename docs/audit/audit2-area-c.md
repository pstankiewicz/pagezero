# Area C audit: graphics, SID/music, disk/tape, Git, tools, Lua (PageZero 1.3.0)

Method: manual sections 9.1, 14, 14b, 14c, 15, 16; code under internal/ui (gfx*.go, gfxed/, sid_*.go, music*.go, disk*.go, gitpanel*.go, tooldlg.go, scripts.go, filedrop.go, menu.go), internal/ide/keymap.go; screenshots in audit2/shots. Nothing was run interactively. "unverified" marks what only reading the code could not settle.

Counting rule: a "step" is one click, one key chord, one typed field plus Enter, or one OS dialog. Dialog = modal, strip (the one-line `ask` bar above the status bar) or OS file chooser.

Cross-cutting facts used below (all verified in code):
- The Tools menu has no "New sprite / charset / bitmap / screen". Its graphics items are Edit Data at Caret, Import Picture, Open Graphics File, New Tile/Map, New FLI/NUFLI, Convert FLI (internal/ui/menu.go:404).
- Only `git.toggle`, `gfx.editAtCaret` (F4) and `gfx.import` (Shift+F4) have default keys (internal/ide/keymap.go:105-106, 162, 180). Git commit/push/pull, SID, music, calculator, graphics export have none; they are menu/palette only (manual section 19: "commands without a key ... are in the menus and the palette").
- The graphics editors handle only Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y, Ctrl+S, Ctrl+C, Ctrl+V, Delete, Esc, and (Vim option) h/j/k/l; tiles add `[ ] , .` and arrows (internal/ui/gfxed/layout.go:52-70). No tool keys, no colour keys, no zoom/grid keys. The manual says "rest the pointer on a tool for its name and key", but tool tooltips carry a name only (gfxed/bars.go:371-374).
- Every path/name question in the graphics area is a typed strip (`s.ask`, internal/ui/gfx.go:468): Open Graphics File, Save As, Export PNG/PRG/C/bins, pointers, import picture path. There is no browse button; the OS chooser is used only in disk Import/Export and HVSC "Choose folder" (diskcmd.go:385, sid_hvsc.go:322).
- Relative typed paths resolve against the project root (gfx.go:206-221), but export prompts prefill only a bare file name (gfx_export.go:19-22, gfx.go:340-343), so exports land in the project root unless the user types a folder.
- The onboarding toast "Start here: New Project..., or open a folder..." is drawn bottom-right over the work area in nearly all screenshots, even with a project open (gfx-new-tiles.png, disk-1-tab-and-explorer.png shows a different hint over the BAM).

---

## A. Graphics

### 1. Make a new blank sprite / charset / bitmap / text screen
- Current path: there is no command. Options: (a) explorer New File `hero.spd` -> creates a 0-byte file (ide.CreateFile, internal/ide/files.go:129) -> it opens and fails or asks (unverified message; a 0-byte `.bin` gives `Choices(0)` = none, gfxed/files.go:118); (b) type 64 `!byte 0` bytes (or a data block) in code, caret on it, F4 (gfx_src.go:307); (c) import some PNG and overwrite it (task 3); (d) a project template that ships `src/sprite.bin` (the first tutorial). Only tiles (`askNewTiles`, gfx_export.go:155) and FLI/NUFLI (`askNewFLI`, :190) can be created blank.
- Count: 6-10 steps for (a)/(b), 1 strip, 0 panels switched, plus guessing that no "New" exists.
- Friction: the most basic graphics action is missing; users of the other graphics editors expect File > New. Menu name "Open Graphics File" does not hint at it. Manual 14 lists editors but not how to start one.
- Proposal: `Tools > New Graphics...` strip like New Tile/Map: buttons `Sprite`, `Sprites x N`, `Charset`, `Charset MC`, `Bitmap`, `Bitmap MC`, `Text screen`, `Tiles`, `FLI`; text field prefilled `assets/sprites.spd` (folder + extension per kind); Enter creates, saves and opens it.
- New count: 3 (menu or palette, kind button, Enter).
- Effort: M (gfxed constructors exist: gfx.NewSpriteSet, NewBitmap, NewCharset; wiring = one strip).
- Evidence: internal/ui/menu.go:404; gfx_export.go:155-215; gfxed/newpic.go.

### 2. Draw a sprite and see it in the running program (sprite in a `!binary` file)
- Current path (fastest, from the tutorial flow, manual 7.8): build + Run once (Ctrl+F5, 1 key); caret on the `!binary "sprite.bin"` line (1 click); F4 (1 key; a 64-byte file has one choice so no question, gfxed/files.go:131); the editor opens as a tab named `sprite.bin <-> main.asm`; click a colour slot then a colour (2 clicks per colour); draw with the mouse; toggle `Live editing` in the properties panel (1 click); the address field is filled from the label of the last build (gfx_src.go:341-345 LabelAddr); each stroke is pushed to VICE memory (gfx.go:187 pushMemory) and written to the file at once (gfx_src.go:455-460 `tab.bin.sync`). Switch to the VICE window to look.
- Count: about 7 steps plus drawing; 1 tab switch into the editor, 1 OS window switch to VICE; 0 dialogs when the label is known.
- Friction:
  - Live is off by default and per editor, so every F4 session needs the toggle again (state not remembered).
  - Live needs a session started first; if the user presses F4 before Run, there is no address (label unknown) and no hint says "build first" (unverified message).
  - Sprite pointers (`$07F8`) and sprite enable registers are not touched: the program must already do it, nothing reports that sprite 0 is not enabled.
  - The editor opens in a tab over the code; the VICE window is separate, so the user flips windows after each stroke.
  - Colour change = click slot, click colour (2 clicks); no keys (1-8 etc.).
- Proposal: (1) remember "Live editing" on for the run session (auto-on when a session is running and an address is known). (2) Statusline chip in the gfx tab: "VICE: running, sprite at $2000 (label sprite)". (3) Number keys 1-4 select the pen colour slot; `P L R F S` for tools (tooltips already have a spot for keys).
- New count: 3 (F4, draw, look) when a session is running.
- Effort: S (auto-live, chip) + M (key set).
- Evidence: gfx_src.go:402-470, 307-340; gfxed/bars.go:371-374; sprites.png (Live in VICE section: "Live editing" "off", Address placeholder "$2000 or label").

### 3. Import a PNG as a sprite
- Current path: Shift+F4 (1 key) -> the dialog replaces the editor area (gfx_import.go:134, strip "Picture:" at the bottom) -> click a picture of the project list (scanPictures, 40 items max) or type/paste a path (1-2) -> click target `Sprite hires` or `Sprite MC` (1; default follows the open editor, else the first target `Bitmap hires`, gfx_import.go:136-170) -> optionally Palette / Dither / Fit (0-3 clicks; defaults Pepto, No dither, Fit inside) -> `Apply` (1). A new tab `<picname>` opens with no file (bullet "modified"). To keep it: Ctrl+S -> strip "Save as:" empty -> type `assets/ship.spd` + Enter (2); a name with an unknown extension is refused (gfx.go:316). Then wire into code: type `!binary "assets/ship.spd"` yourself (no helper), set the sprite pointer by hand. Note: the import yields exactly one sprite (gfx.NewSpriteSet(1), gfx_import.go:580); a sprite sheet is not cut into several.
- Count: 7-10 steps, 1 dialog (full-area), 2 strips, 0 panels.
- Friction: no sprite-sheet cutting (24x21 cells, grid, N sprites); import settings are not remembered (palette/dither/fit start from defaults each time: new `importDlg`); Save As gives no hint about extensions (.spd keeps colours/animation, .bin is raw 64-byte blocks; no explanation which one `!binary` can read); the "applied, error 16.7" figure is in the status bar only; the asset lives only in memory until Save; no `Insert !binary line at caret` for graphics (music has it).
- Proposal: (1) Import target `Sprites (sheet)` with cell grid fields `24x21`, count, auto-detect; (2) remember last palette/dither/fit in the session; (3) Apply opens the Save strip prefilled `assets/<picname>.spd`; (4) after save, toast "Insert !binary line at caret" (dialect-aware, like Music > Insert Tune Include).
- New count: 5 (Shift+F4, pick picture, target, Apply, Enter) + 1 optional toast click.
- Effort: M (sheet cut) / S (prefill, remember, toast).
- Evidence: gfx_import.go:50-63, 134-198, 428-470, 573-583; gfx.go:299-335; gfx-import.png.

### 4. Import a PNG as a bitmap and display it on the C64
- Current path: Shift+F4 -> pick picture -> target `Bitmap MC` (default is hires; the dialog does not suggest by image) -> tune dither (1-2 clicks) -> Apply -> tab opens (unsaved) -> Tools > Export Graphics as Program (.prg) (menu 2 clicks) -> strip with empty prefill (no file yet, gfx_export.go:19-22) -> type `build/pic.prg` + Enter -> toast says only "Open folder" (toast_route.go:62-70). To see it: start the PRG in VICE yourself (manual 14.5: "Start it with RUN"; there is no run action) or Save as `.koa` and write a program that includes it, using offsets you must know.
- Count: 9-11 steps + an out-of-IDE step; 1 dialog, 2 strips, 1 external launch.
- Friction: after "Export as program" the next obvious action (run it) is missing; two ways to a picture in a program (displayer PRG vs include of `.koa`) are not explained in the UI; no `Save` default folder; unsaved imported asset is lost silently on close (a refusal is asked once, `closeAsked`).
- Proposal: toast after PRG export gets `Run in VICE` (existing machine-run path, ide/machinerun.go) as primary action. Add `Export for my code...` which writes the `.koa`/bins and inserts the right `!binary file,,2` line at the caret.
- New count: 7 (Shift+F4, picture, target, Apply, menu command, Enter, toast Run).
- Effort: M.
- Evidence: gfx_export.go:24-45; toast_route.go:58-71; manual 14.5.

### 5. Drag a PNG into the window
- Current path: drop (1) -> the import dialog opens with that path filled (filedrop.go:166-180), conversion runs automatically; then target / Apply as in 3.
- Count: 3-4 steps. Good path.
- Friction: one picture per drop; dropped PNG when a gfx tab is open sets target from the open editor (OK); dropping a PNG with no project open works but Save As then has no root (resolveUserPath uses the document dir or "." , gfx.go:206-221).
- Proposal: none for the flow; only unify with Shift+F4 default (same remembered settings). 
- Effort: S.
- Evidence: filedrop.go:95-180.

### 6. Edit a character set (hires or multicolour) and use it in code
- Current path: no "new charset" (task 1). Open an existing `.64c`/`.bin` (explorer double click; a `.bin` of 2048 bytes is also 32 sprites, so a strip asks "What is this data?" with Charset / Charset MC / Sprites every time you open it, gfxed/files.go:119-137; the choice is not remembered, gfx.go:242-275). Edit chars (click char on the sheet in the right panel, click colour slot, draw). `Multicolour` toggle in the properties. Save (Ctrl+S) writes in place. In code: `!binary "font.64c",,2` by hand; set `$D018` by hand (calculator tool task 33 can decode `$D018`).
- Count: 3 steps to open (+1 question), drawing, 1 to save; wiring by hand.
- Friction: the question repeats at every open of an ambiguous `.bin`; charset colours per char exist only in the tile project variant ("Charset project" button, hidden inside New Tile/Map strip: gfx_export.go:178-186), which is where users would not look; no `$D018`/bank helper next to the asset.
- Proposal: remember the answer per path (session or project `.pzstate`); rename the `Charset project` button to `New charset with colours` and add it to New Graphics (task 1); show in the charset properties panel the `$D018` value for a chosen address/bank (calculator logic exists, tools.Calc).
- New count: open 1 (no question).
- Effort: S + S.
- Evidence: gfxed/files.go:118-137; gfx.go:242-275; gfx_export.go:155-188.

### 7. Make a tile map, export it into the build, use it from code
- Current path: Tools > New Tile/Map Project (2 clicks) -> strip prefilled `4x4 40x25` + preset buttons (1 click or Enter) -> tab `Tile/Map project` (unsaved). Draw characters (left), place them in tiles (middle), paint the map (right). Save: Ctrl+S -> "Save as" typed path with `.ctm` (2). Tools > Export Tiles as .bin Files (menu 2) -> strip with base name prefilled `gfx/level` and cycle buttons `Map: rows`, `Tiles: interleaved`, `Include: acme`, `Export` (1-4 clicks) -> writes files and a `[[tiles]]` entry; later builds regenerate them when the `.ctm` is newer (manual 14.3). In code: type `!source "gfx/level.inc"` and use the labels. F4 on a `!binary "level_map.bin"` line opens the `.ctm`.
- Count: about 12 steps without drawing, 4 strips, 0 modals. Good: build integration exists.
- Friction: (a) the export is only offered with the entry when the `.ctm` is inside the project folder and already saved; an unsaved new project gets the plain "base name" strip with no `[[tiles]]` entry and no include file (gfx_export.go:72-105); (b) `Include:` defaults to `acme` regardless of the project's assembler (gfx_tiles_export.go:132-135); (c) the include line is not inserted into the source; (d) the colour/mode/colouring-method controls (Hires/Multicolour/ECM, One/Per tile/Per char, `CTM v7`) are 4 dense rows (tilemap.png).
- Proposal: (1) Export on an unsaved project first asks Save As (prefill `gfx/level.ctm`) then continues; (2) default `Include` = project dialect; (3) `Export` ends with toast `Insert !source line at caret`; (4) automatic: first Save of a `.ctm` inside the project offers "Add to build" (creates `[[tiles]]`).
- New count: about 8.
- Effort: S + S + S + M.
- Evidence: gfx_export.go:72-105; gfx_tiles_export.go:28-121; tilemap.png, gfx-new-tiles.png.

### 8. Import a picture as tiles / charset screen
- Current path: Shift+F4 -> picture -> `Tiles` or `Tiles MC` (chosen for you when a tile project is open, gfx_import.go:136-170) -> Apply replaces chars/tiles/map in one undo step. Result line "N chars, M tiles, map WxH, error X".
- Count: 4. Good.
- Friction: warning over 256 chars is only in the dialog; nothing offers `Optimise` right after (separate button in the editor); tile size fixed to the project's (a 2x2 default for a new one).
- Proposal: after Apply, if chars > 256 show status with `Optimise` hint; keep as is otherwise. Effort S.
- Evidence: manual 14.3 "Picture import"; gfx_import_tiles.go.

### 9. Edit a PETSCII screen (Petmate) or a text screen and use it
- Current path: open a `.petmate` (explorer; screen 0 is shown; other screens of the project: unverified how to switch), draw with char picker, `Export Text Screen as C Source` (strip, typed `.c` path) or `Export as Program` (strip). To use in assembly: `!binary` of a `.bin` screen (a 1000/2000 byte `.bin` asks the kind: Screen/Screen MC/Screen ECM, every time). No new blank text screen (task 1).
- Count: 6-8 steps, strips.
- Friction: text screens with a ROM font need VICE's ROM ("Character ROM not available", en.toml:117); export of an assembler `!byte` text screen does not exist (only C and PRG; no `.s` include); the manual lists the C exporter only.
- Proposal: add `Export Text Screen as Assembly Include` (screen + colour RAM labels, uses the same emitter as Tools tables, dialect of the project). Effort M.
- Evidence: gfx_export.go:47-70; manual 14.5.

### 10. New FLI / NUFLI picture, edit, export a displayer
- Current path: Tools > New FLI or NUFLI Picture (2) -> strip with mode buttons AFLI/FLI/IFLI/NUFLI (1) -> NUFLI asks three colours (unverified UI) -> draw with the usual tools; refusals say which rule forbids (status bar) -> Save As typed path with an FLI extension (2) -> Tools > Export Graphics as Program (2) -> typed `.prg` (2). Run by hand.
- Count: ~10 steps.
- Friction: the model "fewest bit changes" produces refusals with long explanations in the status bar only (one line, gfx-convert.png status "3600 cells marked as conflicts"); in the properties panel the NUFLI explanation text is clipped at the right edge (gfx-convert.png "colours stay" cut); toggle buttons `Frame A | Frame B | Blend | Flicker` and `Editor view 197-199`, `Bug columns` look the same on/off (gfx-ifli.png).
- Proposal: wrap the property-panel text; mark segmented groups clearly (group border); show the refusal reason as an overlay near the cursor. Effort S.
- Evidence: gfx_export.go:190-215; gfx-ifli.png, gfx-convert.png.

### 11. Convert a picture to another FLI mode
- Current path: Tools > Convert FLI/NUFLI Mode (2) -> choose mode (1) -> new tab, original unchanged; red cells mark what does not fit.
- Count: 3. OK.
- Friction: "3600 cells marked as conflicts" gives no list/navigation; no "next conflict" key.
- Proposal: `F8` / button "next conflict". Effort S.
- Evidence: gfx-convert.png.

### 12. Export as PNG (to share a picture)
- Current path: Tools > Export Graphics as PNG (2) -> strip prefilled `name.png` (only if the asset has a file) -> Enter (1) -> toast `Open folder` only.
- Count: 4. File goes to project root (relative resolve) unless a folder is typed.
- Friction: no folder in the prefill; asset without file gives an empty strip.
- Proposal: prefill `<assetfolder>/<name>.png` or `docs/`. Effort S.
- Evidence: gfx.go:337-360.

### 13. Export sprite pointers for the code
- Current path: Tools > Export Sprite Pointers (2) -> strip `"$2000 hero_pointers.s"`: address and file in one text field separated by a space (gfx.go:362-395; usage error `gfx_pointers_usage` when not exactly two words) -> Enter. Misaligned or bank-crossing address is refused with a reason.
- Count: 4. Friction: two inputs in one free-text field; the generated file is not included in code automatically; the address cannot be chosen from the program's labels except by typing one (ParseAddr accepts labels: OK).
- Proposal: two fields or a small panel in the sprite editor properties ("Place at [ $2000 ], bank 0, pointers [ x ]"), plus `Insert pointer setup code at caret` (writes `lda #$80 / sta $07f8` in the dialect). Effort M.
- Evidence: gfx.go:362-395; manual 14 (pointers).

### 14. Animate a sprite (frames, speed) and export
- Current path: sprite editor: `+` next to "Animation" creates an animation (1), add frames (1 each), Play (1), speed stepper; Ping-pong (1). Info line "No animation yet: the + next to Animation makes one from the selected sprite." Export: only the sprite data and pointers; no animation table export (unverified; manual lists no animation export).
- Count: 4-6.
- Friction: animation data (frame order, speed) is stored in `.spd` only and no export emits a frame table for the code. Speed field empty in sprites.png before an animation exists.
- Proposal: `Export animation table` (frame pointer list + delay) in the pointers strip. Effort M.
- Evidence: sprites.png; manual 14 "animation bar".

### 15. Use the sprite multiplexer panel
- Current path: sprite editor > `Multiplexer` toggle (1) replaces the animation timeline; Add (1), -10/-1/+1/+10 (many clicks) to position, click a line to inspect; YSCROLL.
- Count: 5+ per entry.
- Friction: Y position moves only by buttons (no typing, no drag); no export of the placements except through "Export Graphics as Program" (first 8). 
- Proposal: drag the sprite markers vertically / type Y. Effort M.
- Evidence: manual 14.4; gfxed/mux.go.

### 16. Open a graphics file by path
- Current path: Tools > Open Graphics File (2) -> strip "Open graphics file:" empty -> type the whole path (autocomplete: none) -> Enter. Or File > Open (OS chooser) or explorer double click (1).
- Count: 4+ (typed). 
- Friction: three entry points, the typed one is the worst; no filename completion; the same pattern for Save As / exports.
- Proposal: make `Open Graphics File` use the OS chooser (like HVSC "Choose folder") filtered to graphics extensions; typed paths keep working in the strip via a `Browse...` button. Effort S.
- Evidence: gfx.go:224-226; sid_hvsc.go:322 (precedent).

---

## B. SID, HVSC, music, SFX

### 17. Listen to a `.sid` file
- Current path: `File > Open` (OS chooser) or double click in explorer, or drag (1-3 steps) -> SID panel opens at the bottom with Player tab (sid_panel.go:215 sidOpen) -> plays at once. Controls: play/pause, stop, song prev/next, seek bar, Auto-next, loop A/B, clock, model, voice toggles V1-V3, pan.
- Count: 2-3 steps.
- Friction: no default key for `sid.playPause` / `sid.stop` / `sid.toggle` (manual says the tooltips show the keys of those commands: none by default). Failed open leaves the old tune displayed while the red error appears only in the tab strip (sid-6-error.png).
- Proposal: default keys (e.g. `Cmd+Alt+P` play/pause) and clear the info card on a failed open. Effort S.
- Evidence: sid_panel.go:213-258; sid-1-player.png, sid-6-error.png.

### 17b. Browse HVSC and play a tune
- Current path: View > SID > HVSC Browser (3 clicks; or palette) -> first time `Choose folder` (OS chooser, 1 + 1 confirm), index builds ~6 s ("Indexing... N tunes") -> type words in Search (focus is set, sid_hvsc.go:114-117) -> Up/Down -> Enter or double click plays. Detail pane shows song lengths and STIL.
- Count: 4-5 first time (+chooser), 3 next time.
- Friction: with no path the help sentence says to edit `[sid] hvsc_path in settings.toml` and shows no path to that file (sid-4-hvsc-no-path.png); the result list has no column header, length, or songs; after Enter the panel stays on the HVSC tab so you do not see playback state except the register view of the Player tab (switch tab to check time/loop).
- Proposal: show the mini player (title, time, play/pause) in the panel header on every tab; show the settings path or a button `Open settings`. Effort S.
- Evidence: sid_hvsc.go:104-123, 308-320; sid-3-hvsc.png, sid-4-hvsc-no-path.png.

### 18. Use an HVSC tune in my program (add, include, play)
- Current path: the tune plays from the HVSC folder. Nothing in the SID panel or the HVSC tab adds it to the project (verified: no project/music references in sid_hvsc.go, sid_player.go, sid_panel.go). Ways: (a) find the file in Finder (the Player card shows only `003/Synthetic.sid`, a path relative to the HVSC root) and drag it in -> `.sid` drop adds it (filedrop.go:119-128); (b) Music > Add Tune to Project with the explorer selecting a `.sid` or typing a full path into the music prompt (music.go:255-271). Then in the code file: put the caret where the include goes -> Music > Insert Tune Include at Caret (2 menu clicks, music.go:414) -> caret at the IRQ -> Music > Insert Player Code at Caret (2 clicks) -> Build/Run. Collision with code is shown in red in the Tunes tab (music-tunes.png) with "press R to relocate with sidreloc", which needs the external `sidreloc` and its setting.
- Count: 9-13 steps, 2 panels (SID, Music), 1 OS window (Finder), 2 inserts.
- Friction: the biggest gap in the area. The user just found a tune and cannot say "use this". The path of the playing file is not copyable. Two separate menu commands for include and player. Result of insert is only a one-line note in the Music panel.
- Proposal: a primary button `Add to project` in the Player tune card and in the HVSC detail pane (and key `A` in the HVSC list): copies to `music/`, adds `[[music]]`, opens the Music tab with the entry selected and a single `Insert include + player` choice. Also a `Copy path` link on the file row.
- New count: 4 (select, Add to project, Insert include+player at caret, Build).
- Effort: M (all the functions exist: musicAddPath, musicInsert).
- Evidence: music.go:255-370, 414-452; filedrop.go:119-128; sid_player.go:86-140.

### 19. Fix a tune that collides with my code (relocate)
- Current path: Music panel shows "Collides with code at $1000-$11FF" in red and "A free place starts at page $08: press R to relocate with sidreloc" (music-tunes.png) -> R (or Music > Relocate Tune with sidreloc) -> needs `tools.sidreloc` set; without it note `music_reloc_not_set` -> a new file is written and the user is asked whether the project should use it; old file is kept.
- Count: 2-4 if sidreloc is installed; stuck otherwise.
- Friction: the external tool is not offered or downloaded (cannot be, by policy), the message says to set a setting but no button opens settings at that line; in-IDE relocation is not available.
- Proposal: message with an `Open settings` action that jumps to `tools.sidreloc`; offer the alternative "move my code" (show first free range in the tune's gap). Effort S.
- Evidence: music.go:454-516; music-tunes.png.

### 20. Play notes on the SID keyboard and turn them into a sound effect
- Current path: View > SID > Keyboard (3) -> play with Z S X D...; set wave, ADSR, filter by mouse. To keep the sound: Music > Toggle Sound Effects Editor (2) -> the Effects tab edits `music/effects.sfx` by keys only (Up/Down field, Left/Right change, Shift x10, Space play, S save, G export, N new). Export: Music > Export Sound Effects Player writes `sfx_player.asm` (2); then include and call it in code by hand.
- Count: 8-12 steps; two separate panels with different looks.
- Friction: the keyboard patch and the SFX editor are not connected (no "send this patch to a new effect"); the SFX editor is keyboard-only list + bar graphs (music-sfx.png), no mouse on fields (music.go:1076 handles clicks on the Tunes list only; unverified for SFX fields); the effect to code route is manual; saving `S` and exporting `G` are separate.
- Proposal: `Save as effect` button on the SID keyboard card (creates an effect from the current waveform/ADSR/filter); click support on SFX fields; export triggers on save when a player file exists. Effort M.
- Evidence: manual 15.3, 15.8; music_sfx.go; music-sfx.png.

### 21. Round-trip with a tracker
- Current path: Music > Open Song in Tracker (2) -> external tracker; on return the window activation notices a saved song and rebuilds; in a trusted folder it runs the exporter by itself (manual 15.6).
- Count: 3 steps. Good, as designed. Friction: trackers must be configured by hand in settings (TOML); SID-Wizard has no exporter. 
- Proposal: `Locate tracker...` button in the Music panel when `trackers.*` is unset. Effort S.
- Evidence: music.go:565-624.

---

## C. Disk, tape, REL

### 22. Put my program and a second file on a .d64
- Current path (target-based): edit `pagezero.toml` by hand: add `[[targets]] output="build/game.d64"` with `programs = [{target="main", name="game"}]` and `files = [{path="data/level1.bin", name="level1", type="seq"}]` (manual 16.1; there is no UI for it and no template with a disk target: internal/templates/templates.go:62-90). Build (1 key). Result opens in the explorer as an expandable node. Run attaches it.
- Current path (manual image): no "New disk image" command exists (verified: nothing in menus; the Disk tab `New...` makes only partitions and REL files, disk_rel_ui.go:29-40). So a blank `.d64` cannot be made without writing the target.
- Count: 6-10 steps, including hand-written TOML, 0 dialogs.
- Friction: the toml schema is the only way; the project-file editor has no completion for it (unverified); Import into a built image is overwritten by the next build (unverified; the build rewrites `output`), and the two are not distinguishable in the UI.
- Proposal: `File > New Disk Image...` strip (format D64/D71/D81/T64, name, ID), and in the Disk tab a header `Built by target "game" - edits are replaced on Build` when a target owns it; `Add to build target` on a project file's context menu.
- New count: 4.
- Effort: M.
- Evidence: disk_rel_ui.go:29-40; templates.go:62-90; manual 16.1.

### 23. Add or replace files in an existing disk image
- Current path: open `.d64` (explorer double click, 1) -> `Import...` (1) -> OS chooser, multi-select (1-2) -> files appear (name/type from the file name) -> Move up/down, Rename (F2, 1 + typed name + Enter) -> Save (Ctrl+S, 1). Or drag project files onto the image in the explorer (1 drag; undoable; opens the disk tab).
- Count: 5-6 (chooser) or 2 (drag).
- Friction: Import dialog is an OS chooser starting in an unknown folder (build/ is where the PRG is: unverified start dir); no `Run this disk` / attach to VICE from the disk tab (verified: no run/attach in disktab/diskview/diskcmd); toolbar of 11 look-alike blue buttons (disk-1-tab-and-explorer.png).
- Proposal: `Run` button in the Disk tab (attach + autostart selected program); Import chooser starts in `build/`; group buttons (File: Import/Export/Rename/Type/Lock/Delete; Order: Up/Down/Separator; Disk: Name/ID) with icons. Effort S (run), S (grouping).
- Evidence: diskcmd.go:385-392, 449-473; disk-1-tab-and-explorer.png.

### 24. Reorder the directory and add a separator
- Current path: select, Move up/Alt+Up (1) ... ; Separator (1) -> strip choose `Dashes / Line / Own name...` (1) -> done; Save.
- Count: 4. Good. Friction: the lock marker `prg<` and `del` rows are unexplained (no legend: disk-2-after-move.png).
- Proposal: tooltip/legend row: `<` = locked, del = separator. Effort S.
- Evidence: disk-2-after-move.png.

### 25. Edit a `.t64` tape
- Current path: open `.t64` -> same tab; Import (PRG only), Export, Rename, Move, Delete, Name, Undo/Redo, Save work; New/Type/Lock/Separator/ID are disabled or do not apply (manual 16.1). A `.tap` is read only (export files only).
- Count: same as disk. Friction: disabled controls remain in the toolbar with no reason text (unverified tooltips); `.tap` read-only message is a status string.
- Proposal: hide non-applicable buttons for tapes; show a banner line "Read only (tape)" (`disk_ro_tape` exists). Effort S.
- Evidence: disktab.go; en.toml disk_ro_tape.

### 26. Create a REL file and write records
- Current path: select disk entry or none -> `New...` (1) -> strip "Create:" with `Relative file` (1; on `.d81` root also `Partition`) -> name strip + Enter (2) -> record length strip prefilled `64` + Enter (1-2) -> record count strip prefilled `100` + Enter (1-2) -> entry appears selected -> `Records...` (1) -> a record editor modal: type hex or `"text`, Enter, Down for next (per record 2) -> Save (1).
- Count: 9-11 steps, 4 strips in a row, 1 modal.
- Friction: three consecutive strips for a single decision; each loses context; errors (disk_err_rel_full) come late; no list of existing records view.
- Proposal: one small form (name, record length, records) in one strip or dialog; open the record editor right after create. Effort M.
- Evidence: disk_rel_ui.go:29-110.

---

## D. Git

### 27. Commit my changes
- Current path: Ctrl+Shift+G (Windows/Linux) or Cmd+9 (Mac) opens the panel at the bottom (1 key; it is trusted folders only, else `Trust folder...` first) -> on the Changes tab click `Stage all` of a group (1 per group: Changes and Untracked are separate groups, so 2) or the box of each file -> click in the message area (1) -> type -> Ctrl/Cmd+Enter (1). If nothing is staged: "Nothing is staged. Stage files first." (gitpanel.go:628-631, en.toml git_commit_nothing). Menu `Git > Commit` (no default key) focuses the message field.
- Count: 5-6 steps + message; 1 panel opened (switches focus from editor).
- Friction: (a) no "commit all" (stage all + commit); `Git > Stage All Changes` is 2 menu clicks (no key); (b) the staged-only rule forces group-by-group clicks; (c) unsaved editor buffers are not saved or warned about before commit (no save in the commit path: gitpanel.go:624-645; unverified in practice); (d) after Commit the panel does not say "Push now" and the header still reads "ahead 2, behind 1"; (e) discard exists only on Delete key with a confirmation, invisible in the UI (git-changes.png has no discard control).
- Proposal: when nothing is staged, the Commit button reads `Commit all (3 files)` and stages tracked changes automatically (a setting for untracked); save all dirty buffers first (ask once); after commit show `Push` as a toast action when ahead > 0. Add keys for `git.commit` (Cmd+K style) and `git.stageAll`.
- New count: 3 (Cmd+9, type message, Ctrl+Enter).
- Effort: M.
- Evidence: gitpanel.go:624-655, 505-522; git-changes.png.

### 28. Push and pull (including a diverged branch)
- Current path: panel header buttons `Fetch | Pull | Push | Refresh` (1 click each; also Git menu, no keys). Pull is `--ff-only`; when the branch is ahead and behind (header "ahead 2, behind 1": git-changes.png) Pull fails with git's own message (gitErrText returns ge.Msg verbatim, gitpanel.go:381-426; no hint about `[git] pull` in the UI; unverified exact text); Push of a branch that is behind fails the same way. Errors raise a toast with `Open Git panel`. A diverged state needs the user to know the setting `[git] pull = "rebase"|"merge"` in settings.toml (manual 9.1), or Merge/Rebase on the Branches tab.
- Count: success: 1-2 clicks; diverged: stuck without docs, 6+ steps (select origin/main on Branches, `Merge...` -> confirm modal).
- Friction: no actionable guidance on divergence; no "Pull with merge/rebase" choice at the moment of failure.
- Proposal: on a diverged pull show a toast with two actions: `Merge origin/main` and `Rebase onto origin/main` (each confirmed). Add `Sync` (pull then push) when only ahead. Effort M.
- Evidence: gitpanel.go:657-682; gitpanel_view.go header; git-changes.png.

### 29. Create a branch and switch
- Current path: Git panel Branches tab (1) -> `New branch...` (1) -> strip "New branch name:" + Enter (2) (creates and switches, gitpanel.go:719-730) ; to switch back: select row (1) + `Switch` (1) or Enter. Delete: `Delete...` + modal confirm (2), second modal if unmerged.
- Count: 4 to create; 2-3 to switch.
- Friction: no branch name/status in the editor chrome; status bar bottom-right shows branch (`main`), fine. Creating from a different base is impossible (always from HEAD). `Delete...` looks enabled while the current branch is selected, then refuses with a message (git-branches.png).
- Proposal: grey out invalid buttons (Delete on current/remote); `Create branch from...` is out of scope. Effort S.
- Evidence: gitpanel.go:719-777; git-branches.png.

### 30. Stash my work to try something
- Current path: Stash tab (1) -> `Stash...` (1) -> choose `Tracked files` / `With untracked files` (1) -> message strip + Enter (2) -> later `Apply` or `Pop` (1).
- Count: 5. Friction: three prompts for a quick stash; no default message.
- Proposal: prefilled message (`WIP <branch> <time>`), `Stash` button stashes tracked at once; untracked via a checkbox. Effort S.
- Evidence: git-stash.png; manual 9.1.

### 31. See the history and a commit's diff
- Current path: History tab (1) -> select row -> `Show commit` or Enter (1) -> read-only tab with message + diff. Compare file with HEAD: `Git > Compare with HEAD` or `O` in the Changes list.
- Count: 2-3. OK. Friction: the history rows are tiny and show hash/date/author/subject only; no file list per commit in the panel; diff opens in an editor tab (context switch away from the panel).
- Proposal: split the History tab: left commits, right changed files; click a file for its diff. Effort M.
- Evidence: git-history.png.

### 32. Resolve a merge conflict
- Current path: pull/merge fails with conflicts -> panel lists Conflicts group -> edit files in editor (the markers `<<<<<<<` are in text) -> Space to stage each -> Git > Continue Merge or Rebase (2 menu clicks; the panel shows `Continue` in the header? `git_btn_continue` exists) .
- Count: 5+ steps. Friction: no conflict-marker navigation or "accept ours/theirs" buttons; hunk commands exist for diffs but not conflicts.
- Proposal: `Accept current / incoming / both` code lens over conflict blocks. Effort L.
- Evidence: manual 9.1 "Merge and rebase in progress".

---

## E. Programmer's tools and scripts

### 33. Convert a number between hex, decimal and binary
- Current path: Tools > Programmer's Calculator (2 clicks; no key; or palette) -> modal over the editor with fields Expression (prefilled `$d018 + 1`), Bits 8/16, Clock -> clear the prefill and type `53265` (caret position after prefill: unverified; probably select-all needed: 1-2 keys) -> read hex/dec/signed/bin/char/VIC bank lines. Esc closes.
- Count: 4-5 steps, 1 modal.
- Friction: (a) Enter in the calculator calls `toolInsert` which writes `$XXXX` on its own line into the code and closes (tooldlg.go:402-412, 441-446) - a calculation can edit the source by mistake; (b) the Copy button copies only the hex (`td.text = r.Hex()`, tooldlg.go:346); no copy of decimal or binary; (c) the text selected in the editor is not prefilled; (d) the dialog is modal, the code is hidden behind a scrim; (e) Insert places the value on a separate line, wrong for an operand.
- Proposal: calculator prefilled with the editor selection; Enter does not insert (inserting only with the button); separate Copy buttons per base; inline insert (no new line) for the calculator; and a hover chip on numbers in the editor (`$D018 = 53272 = %11010000`). Not a modal: a docked mini-panel.
- New count: 2 (select number, Cmd+Alt+K).
- Effort: S (prefill, Enter, copy) + M (hover).
- Evidence: tooldlg.go:155-230 (fields), 336-372, 402-418, 456-520.

### 34. Generate a sine table (or raster colour table)
- Current path: Tools > Table Generator (2) -> defaults: sine, 256, amp 127.5, offset 127.5, periods 1, unsigned byte, name `sine`, syntax = current file -> optionally tweak (Tab between 10 fields; choices by Space/Left/Right) -> Enter or `Insert at caret` (1). The dialog closes; fields are not remembered for the next table.
- Count: 3 for the default; 6-10 with edits.
- Friction: reopening resets all ten fields; the dialog is modal over the code; the preview is a text chart; nothing says Enter inserts.
- Proposal: remember last values per tool; a first line hint "Enter inserts at caret, Ctrl+C copies" (button labels exist). Effort S.
- Evidence: tooldlg.go:155-170, 456-520.

### 35. Text to PETSCII / screen codes, scroller text
- Current path: Tools > Text to PETSCII (2) -> type text (with `{red}`) -> mode choice -> Insert. Scroller tool needs a font: ROM from VICE or an open charset tab.
- Count: 4. Friction: same modal/reset points as 34; without VICE the scroller preview is empty (note exists).
- Proposal: same as 34. Effort S.
- Evidence: tooldlg.go:178-210.

### 36. Look at bytes in the hex editor / disassemble a PRG
- Current path: Tools > Open in Hex Editor (2) -> typed path strip (no chooser) -> hex tab; Tab switches to disassembly of a `.prg`. F2 cycles picture views of the bytes.
- Count: 4. Friction: typed path again.
- Proposal: use OS chooser or explorer context menu `Open in Hex Editor`. Effort S.
- Evidence: tooldlg.go:113-114 (askHexOpen).

### 37. Add a Lua script command
- Current path: no UI to create one. Make the `scripts` folder in the project or in the config dir (path is only in the "No scripts found" message, en.toml:3422; per OS, manual 14c) by hand -> write a `.lua` (copy from manual) -> save (scripts reload on saving a `.lua` in those folders) -> project scripts need the folder trusted (File > Trust Folder) -> run from the palette `Script: <title>` or Tools > Scripts > <title> (no keys for script commands: AllCommands excludes them, ide/commands_scripts.go:22-30). Errors go to the Problems panel with file:line.
- Count: 8-10 steps, outside the app for the folder creation.
- Friction: no "New script" scaffold, no example shipped in the UI, no way to bind a key to a script command (unverified: keymap file may accept `script:` ids; not documented), the manual says a project script is skipped until trusted, status bar tells the count.
- Proposal: `Tools > Scripts > New Script...` creates `scripts/<name>.lua` with the manual's template and opens it; `Scripts: Open Scripts Folder`. Effort S.
- Evidence: scripts.go:512-521; commands_scripts.go; en.toml 3421-3439.

---

## Visual

- tilemap.png, gfx-new-tiles.png, gfx-tiles-tools.png: four rows of about 40 controls above the work area (mode, colouring method, palette row, Char/Tile/Width/Height/Sheet/Tile/Map steppers, tile operations icons, name/tag/material/map size/tile size, Live in VICE row, a long explanation sentence). The three steppers `Sheet 1`, `Tile 16`, `Map 2` are zoom levels but read like counts; icon-only buttons (copy/paste, layers, flip, rotate, undo-arrow) have no labels; the info sentence "Chars go to the address. Colours (if on)..." is one long grey line. Density high; hierarchy flat.
- gfx-new-tiles.png, gfx-ifli.png, gfx-convert.png, git-*.png, sid-1-player.png, disk-*.png: the onboarding toast ("Start here: New Project...") covers bottom-right content (map, BAM tracks 32-35, Git panel). With a project open it is the wrong tip.
- gfx-new-tiles.png: the strip at the bottom mixes a label, a text field and 7 blue buttons (`1x1 ... Charset project`) in one row with no separation; `Charset project` is cryptic.
- sprites.png: colour slot order is Multicolour 1, Sprite colour, Multicolour 2, Background; the sprite's own colour sits between the two multicolours. `Fit 31` as a zoom label confuses (fit mode plus the factor). The huge canvas leaves no grid by default; the animation row at the bottom shows `Speed` with an empty field and a dim sentence.
- gfx-ifli.png: `Fit 2` leaves a large empty area; `Frame A | Frame B | Blend | Flicker` and the two toggles below share one visual style, so group vs toggle is unclear; "Editor view 197-199" is jargon with no tooltip visible.
- gfx-convert.png: the NUFLI note in the properties panel is clipped by the panel edge ("colours stay"); a solid red column of conflicts (3600 cells) hides detail.
- gfx-import.png: Apply/Cancel and the error figure sit above the previews; the two previews have no captions (before/after); the "Picture:" strip is far from the dialog top; the large empty area below the previews; only one picture name shown in a heading, no list thumbnail.
- sid-1-player.png, sid-3-hvsc.png, sid-4, sid-5, sid-6, sid-7: the whole SID panel is monospace text with tiny bracketed buttons; different style from the rest of the app (proportional UI, rounded buttons); register dump hex lines in dim grey, low contrast; `Filter $000 res 0 - - - -` cryptic.
- sid-6-error.png: error red text in the tab strip beside the tabs, and the old tune's card still visible below, so state is contradictory.
- sid-7-narrow.png: tooltip `Loop` overlaps the "Length unknown: no Songlengths database" line; the register view wraps mid-value (`PW` / `$800 50%` on the next line) and the `Scope` button sits on the Registers header.
- sid-4-hvsc-no-path.png: `Choose folder` button is far below the text; the settings.toml hint has no link.
- music-tunes.png: the key-hint footer repeats the button row directly above it (`A Add I Include ...` twice); red collision text is good but the action is a key, the button label `R Relocate` is the only affordance.
- music-sfx.png: bar graphs have no axes or values; the "frequency" label is partly covered by the blue bars.
- disk-1-tab-and-explorer.png, disk-2-after-move.png: eleven same-weight blue toolbar buttons with no icons or grouping; the directory list has no column headers; right-aligned block counts and a left-aligned type column with `prg<`; BAM colours have no legend (the red/orange/purple for files vs white for the directory track); Undo/Redo/Save greyed correctly but Save becomes blue only after a change (good).
- git-changes.png, git-branches.png, git-history.png, git-stash.png: clean and compact; the row of action buttons is pinned at the bottom with a large empty gap above it; the commit message box is large while `Commit` and `Amend: off` are small at its bottom-left; `Delete...` looks active for the current branch; no per-file diff/discard control visible.

---

## Top 10 by impact

1. Use a tune from HVSC/Player in the project: add `Add to project` (plus include and player in one step) to the SID Player and HVSC tabs (task 18). Today 9-13 steps over two panels and Finder. Effort M.
2. `New Graphics...` command: blank sprite/charset/bitmap/screen (task 1). Missing entry point for every graphics workflow. Effort M.
3. Graphics editor keys: tool keys, colour keys (1-4), grid, zoom; tooltips show them (tasks 2, 6). Mouse-only drawing is slow. Effort M.
4. After an export or save, offer the next step as a toast action: `Run in VICE`, `Insert !binary/!source line at caret` (tasks 3, 4, 7, 13). Effort M.
5. Import: sprite-sheet cutting, remembered settings, Save prefilled `assets/<name>.<ext>` (task 3). Effort M.
6. Git commit flow: `Commit all` when nothing is staged, save dirty buffers first, push offer after commit, keys for commit/stage all/push (tasks 27, 28). Effort M.
7. Git diverged pull: actionable toast with Merge / Rebase (task 28). Effort M.
8. Disk: `File > New Disk Image...`, `Run` in the Disk tab, banner when a build target owns the image, grouped toolbar (tasks 22, 23). Effort M.
9. Programmer's calculator: no Enter-to-insert, prefill from selection, copy per base, non-modal (task 33). Effort S-M.
10. Typed-path strips replaced by OS chooser/browse for Open Graphics File, hex editor, Save As prefill (tasks 16, 36, 3). Plus remember the "What is this data?" answer per file (task 6). Effort S.
