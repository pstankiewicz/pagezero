# PageZero 1.3.0 UX audit, area A: onboarding, projects, settings, tools, explorer/tabs, editing, help, themes/language

Method: manual (sections 4, 5, 6, 7.8-7.9, 8.12, 9, 16.4, 19, 20) plus code in internal/ui and internal/ide. Paths are relative to the repository root. "Unverified" = not confirmed by reading code or running it. Counts use: C = mouse clicks, K = shortcuts/keystroke chords (typing text counted separately as T), D = dialogs/modals/native dialogs, S = screen or panel switches. Keys quoted for Windows/Linux (Mac in brackets where different).

Screenshots referenced live in `.../audit2/shots/` (given set) and `.../audit2/shots-a/` (made for this audit with `PZ_SHOTS=... PZ_SHOTS_THEMES=pagezero-dark PZ_SHOTS_LANGS=en go test ./internal/ui -run TestUXRestShots`).

---

## Key global findings (read first)

- There is no welcome screen. A first start shows an empty explorer ("No folder is open." + one button "Open Folder", `internal/ui/explorer.go:685-690`), an empty Untitled tab, a status-bar line "No file open. Start PageZero with a file name: pagezero game.bas" (`internal/i18n/locales/en.toml:4`, set at `internal/ui/ui.go:514`; this is a command-line tip shown to a GUI user) and a hint toast "Start here: New Project..., or open a folder with a pagezero.toml. The Help menu has tutorials." (`en.toml:3050`) that has no button, only "Don't show again" (shots/menu_file.png).
- The fastest path to a running program is hidden: Help > Examples > Run (4 actions, no folder dialog, no project needed; `docs/manual.md:1071+`). New Project needs 8+ actions plus a native folder dialog.
- Two overlapping places configure tools: File > Settings (types a path, has Detect, no Browse, no per-row status, 12 of 29 rows visible, no wheel scroll) and Tools > Tools and Emulators (state per tool, Install, Locate, Check Again). They disagree on capabilities.
- No Rename Symbol exists (grep of internal/: no rename for code symbols; only explorer/disk/music renames). Replace in Files is the only way and needs a manual re-search before "Replace All...".
- A folder opened without `pagezero.toml` is a dead end for Run/Build: "Nothing to build. Open a project folder, or a .bas, .sbas, .asm or .c file." (`en.toml:14`, `internal/ui/commands.go:241-245`; `ide.Discover` returns a zero Workspace for a folder without the file, `internal/ide/workspace.go:52-55`). There is no "Create pagezero.toml here" action.
- Many state items are not remembered between sessions: New Project template and parent folder (`np.last` is in memory only, `newproject.go:53-55`), find options (Aa / W / .*), Examples filters, Tools window selection.

---

## 1. First launch to a running Hello World (New Project route)

**Current path** (the route the manual gives, section 4; VICE assumed installed):
1. App starts: empty explorer, Untitled tab, toast "Start here: New Project..." (`ui.go:387-390` reopens last folder if any; on a true first start none).
2. File menu (C1) > New Project... (C2) (no shortcut; `menu.go:328`). Native Mac menu or in-window menu.
3. Dialog opens (`newproject.go:65`): template list with the first row (BASIC game) pre-selected, name field focused (shots-a/pagezero-dark-en-newproject.png). Type name (T). Optionally pick a template (C1; the manual recommends "Assembly demo with a raster interrupt" which is row 3 of 17+ C64 rows).
4. "Create in" defaults to the user's home (`newproject.go:77-83`); change with Browse... (C1 + native folder dialog D1, ~2-3 more actions) or Tab (K1, opens the same native dialog, `newproject.go:324`).
5. Enter in the name field or Create (K1/C1) (`createProject`, `newproject.go:118`). Project opens, `main.asm` shown.
6. Run: toolbar Run (C1) or Ctrl+F5 [Cmd+R] (K1). Saves all, builds, starts VICE.
7. If VICE is not found: see task 2.

**Count:** best case with defaults: C2 (File, New Project) + T(name) + K1 (Enter) + C1 (Run) = 4 clicks/keys, 1 dialog, 1 screen change (editor to VICE window). Realistic (pick folder + template): C6-7, T1, D2 (new project dialog + native folder), 1 extra screen.

**Friction:**
- The empty explorer offers only "Open Folder"; the common first action (New Project) is not offered where the eye is (`explorer.go:690`). The hint toast that names "New Project..." is not clickable.
- "Create in" defaults to the home folder: the project folder lands directly in `~` (clutter). Remembered only until quit.
- Default template is BASIC game; the manual's recommended first template is the asm demo. A first-timer sees 17 C64 templates, several needing external tools (cc65, oscar64, llvm-mos, Prog8, Turbo Rascal) with no marker of "works out of the box" in the list; the description line appears only for the selected row.
- The dialog list is 12 rows; section headers ("C128") are cut at the bottom edge (shots-a newproject.png). Dialog top overlaps the menu bar.
- No shortcut for New Project (New File has Cmd/Ctrl+N).
- After Create the user must still find Run; the toast then says "Build it with Shift+Cmd+B" (not Run), taking 2 more reads (hint ladder at `en.toml:3050-3054`: project, code, build, run).

**Proposal:**
- Empty-explorer and empty-editor state: a real start card with three buttons: "New Project...", "Open Folder...", "Try an example (runs now)" and a link "Tutorial: Your first project". Make the hint toast carry the same action button (New Project...).
- Default parent folder `~/PageZero Projects` (created on demand) and remember the last template and parent in session.json.
- Mark templates that need no external tool with a "built-in" badge; put them first and default to the asm demo.
- Bind New Project to Mod+Shift+N (not taken in the keymap table).
- After Create, auto-run the Build&Run hint as the next toast, with a Run button.

**New count:** start card "New Project" (C1), type name (T), Enter (K1), Run (C1) = 3 clicks/keys, 1 dialog, 0 native dialogs.
**Effort:** M (start card + defaults), S for the shortcut and badge.
**Evidence:** shots/menu_file.png, shots-a/pagezero-dark-en-newproject.png, newproject.go:65-83,118,324; explorer.go:685-690; en.toml:3050.

---

## 2. First Run when VICE is not installed

**Current path:**
1. Run (C1). `startJobNet` -> ctl.Start returns a "no VICE" status (`commands.go:237+`; `en.toml:32`). Status bar says "The VICE emulator is not set. Set vice.c64 in <full settings.toml path>"; a notification offers "Install or Locate..." (`xtools_missing.go`, `en.toml:3490`).
2. Click "Install or Locate..." (C2): Tools window opens on VICE x64sc with "Install with Homebrew" primary button (shots-a/pagezero-dark-en-tools.png; mac). Note: window first shows "checking..." for all rows.
3. Install with Homebrew (C3). Confirmation box shows the command and licence (D1). Install (C4). Output streams to a log pane; no progress percentage for brew.
4. When done, "VICE installed." toast. Close window (Esc, K1), Run again (C5).

**Count:** C5-6, D2 (Tools window + confirm box), S2 (Tools window and back). Plus waiting on brew; Windows winget may add an OS admin prompt (manual 7.9).

**Friction:**
- The problem is discovered only when pressing Run. Nothing at first start says "no emulator yet". The toolbar dot is red but unexplained (a 6-px dot).
- The status-bar sentence tells the user to edit a TOML key by hand ("Set vice.c64 in /Users/.../settings.toml") although a better action exists; the toast button is the real fix. The sentence should not lead with the config key.
- After the install completes nothing offers "Run now". The user must close the window and repeat Run.
- On Linux (apt) there is a copy-command box and a ROM caveat; fine, but nothing re-checks automatically (the user must press Check Again).
- "checking..." for every row each time the window opens (all 50-odd tools probed, up to 5-10 s timeouts).

**Proposal:**
- On first start, and on every project open, check VICE silently (stat only, cheap). If missing, show a persistent but dismissible banner in the toolbar zone: "No C64 emulator found. [Install VICE] [Locate...]" and make the red dot a button.
- Status text: "VICE (the C64 emulator) is not set up. [Install or Locate...]" with the config key demoted into the tooltip.
- After a successful install of the tool that blocked the last job, offer a toast "VICE installed. [Run again]" and re-run the pending job.
- Open the Tools window with only "needed for this project" rows expanded; probe lazily.

**New count:** banner Install (C1), Install confirm (C2), toast Run again (C3) = 3 clicks, 1 dialog, no screen change.
**Effort:** M (banner + pending-job replay), S for wording.
**Evidence:** shots-a tools.png, xtools_missing.go:1-40, commands.go:237-245, en.toml:32,3483,3490; manual 7.9.

---

## 3. Quickest first run: Help > Examples > Run

**Current path:** Help menu (C1) > Examples... (C2) > list opens with search and three cycling filter buttons; first example selected (verify in `exwin.go:69-85`; selection 0) > Run (C3). Window copies the example to a temp folder, opens it, builds and runs (manual 7.8a). If VICE is missing: same as task 2.

**Count:** C3, D1 (Examples window), no native dialog. Best path in the app.

**Friction:**
- Hidden: nothing on the first-start screen points here; the hint toast says "The Help menu has tutorials" (not examples).
- Run leaves a temp project; the user cannot tell it is temporary (status line only). Editing it and closing loses the work unless they know "Open as Project...".
- Filters (machine, language, topic) are cycle buttons: each click goes to the next value, so reaching the 5th value takes 4 clicks and shows no list of values (`exwin.go:335-360`).
- Filters are in-memory; reopen keeps them within a run, lost on restart.

**Proposal:** surface on the start card; make the filter buttons drop-downs (or chips); after Run of a temp example show a toast "Temporary copy: [Save as Project...]".
**New count:** start card "Try an example" (C1) > Run (C2). **Effort:** S (card button) + M (drop-down filters).
**Evidence:** exwin.go:69-85,335-360; manual 7.8a.

---

## 4. First tutorial ("Your first project")

**Current path:** Help (C1) > Tutorials (C2) -> side panel with 10 tutorials (shots/tutorial-en.png layout, list). Pick one (C3). A native folder dialog opens at once (`tutorial.go:99-103`) (D1; choose or create folder, ~3 actions). Project scaffolds, panel switches to step 1 of 19 (shots/tutorial-first-1-en.png). Each step: do thing, check mark auto-sets; Next / Insert solution / Tutorials buttons.

**Count:** C3 + native dialog (3 actions) = ~6 before step 1; 2 screen contexts (list, step). 19 steps for the first tutorial, about half an hour.

**Friction:**
- The first thing a learner sees after choosing a tutorial is a folder chooser asking "where should this go?" before any value is shown. The code already has a temp-folder default (`tutorial.go:107-112`) but only for platforms without a native dialog.
- The tutorial panel is 360 dp wide on the right and squeezes the editor: in shots/tutorial-first-1-en.png the first `!byte` line is clipped behind the panel at 1280 px.
- The hint toast "Build it with Shift+Cmd+B..." appears at the same time as tutorial step 1, which already says that (both screenshots), so the learner reads the same instruction twice from two sources.
- The first-project tutorial is not ranked above others; ten items with the same visual weight.
- Step 1 says "src/main.asm is open" and shows a long BASIC-stub `!byte` line to a beginner; fine, but scrolling is horizontal.

**Proposal:** default to `~/PageZero Tutorials/<id>` (or a temp folder) without a dialog and say where it is in the status line; add "Choose another folder..." as a secondary button. Suppress the generic hint while a tutorial is active. Mark "Your first project" as recommended and put it first with a duration. Let the panel be dragged wider or collapse the explorer automatically.
**New count:** Help > Tutorials > first-project = C3 and no native dialog. **Effort:** S for the default folder and hint suppression, M for recommended card.
**Evidence:** tutorial.go:84-111; shots/tutorial-first-1-en.png, shots/tutorial-en.png.

---

## 5. Create a project with a non-default template or location

**Current path:** File > New Project (C2). Choose a template: mouse (C1) or Up/Down/PageUp/PageDown/Home/End keys while the name field has focus (`newproject.go:300-325`). Type name. Browse (C1 or Tab) opens native folder dialog (D1). Create. Errors (name chars, exists, reserved) show under the fields and keep the dialog open (`newProjectError`, `newproject.go:94-113`).

**Count:** C2 + C1 (template) + T + C1 + native dialog (~3) + K1 = about 8-9 actions, D2.

**Friction:** the folder name equals the project name (no separate display name; unverified how `name` in `pagezero.toml` is set, likely the same). Expansion button cycles values (VIC-20 RAM) by repeated clicks (`expBtn`, no list). Tab does not move between fields (it opens the folder dialog), which breaks the universal expectation that Tab moves focus (`newproject.go:324`). The "Create in" path is shown truncated in the middle with no tooltip (screenshot shows `<tmp>`).
**Proposal:** Tab moves to the next field; Browse becomes a normal button reachable with Tab then Space/Enter. Show a "will create: <full path>" line under the fields. Remember template and parent across restarts. Expansion becomes a small dropdown.
**New count:** C2 + C1 + T + Enter = 4, D1 (no native dialog unless the user wants another folder). **Effort:** S-M.
**Evidence:** newproject.go:300-325; shots-a newproject.png, newproject-small.png.

---

## 6. Open an existing project folder

**Current path:** File > Open Folder... (C2) [or empty-explorer button C1, or drag the folder onto the window, or File > Open Recent (C3)] -> native folder dialog (D1, ~3 actions) -> if there are unsaved files, an "unsaved changes" modal first (`openFolderThen` -> `askUnsaved`, `shell.go:683`) -> workspace loads in the background (`discover`), explorer fills, session of that folder (tabs, folds, breakpoints, split) is restored.
On later starts the last folder reopens by itself (`ui.go:387-390`).

**Count:** C2 + native dialog (3) = ~5 actions; D1 (D2 with unsaved files). Recent: C3, no dialog.

**Friction:**
- No keyboard shortcut for Open Folder (File > Open File has Cmd/Ctrl+O; the folder one has none).
- No Quick Open for recent projects (Ctrl+R in VS Code); recents are only in the File menu submenu.
- Opening a project asks no trust question; trust is a separate command, File > Trust Project Folder... (`menu.go:331`), so features such as Kick Assembler or the 6502 panel for C silently do nothing/fail until the user finds the command (manual section 18). The reason shown when blocked is per-feature, not a global "Trust this folder?" prompt (unverified for each feature).

**Proposal:** add Mod+Shift+O for Open Folder; add "Open Recent Project..." to the palette as a filterable list (it is currently a submenu); when a project is opened whose toml uses a trust-requiring feature (kickass, c, prog8, `scripts/`), show one non-modal toast "This project uses Kick Assembler (runs Java). [Trust folder] [Not now]".
**New count:** Mod+Shift+O (K1) + dialog, or Mod+Shift+P "recent" (K2 + Enter). **Effort:** S (shortcut, palette) / M (trust toast).
**Evidence:** shell.go:683-707; ui.go:387-390; menu.go:328-334,424-442; manual section 18.

---

## 7. Open a plain folder of sources (no `pagezero.toml`) and build

**Current path:** Open Folder (see 6). The explorer shows the files. Open `main.asm` (C1 or double-click). Press Run/Build: status bar shows "Nothing to build. Open a project folder, or a .bas, .sbas, .asm or .c file." (`commands.go:241-245`). The toolbar Run/Build are dimmed ("dimmed without a project", manual section 9). The user must hand-write `pagezero.toml` (create file via explorer, name, type the `[[targets]]` block from manual 8.2) or use New Project somewhere else and copy.

**Count:** impossible by UI; hand-written toml is about C3 + T(~6 lines) + Save.

**Friction:** dead end; the message contradicts the situation ("open a .asm file" - the file is open); the only recovery is documentation. The Implicit one-file project exists only when a file is the command-line argument or `File > Open File` (`workspace.go:70-74`; unverified whether File > Open File of a file in a folder without toml gives an implicit project: the manual says yes).
**Proposal:** when a folder without `pagezero.toml` is opened or the user presses Run in one, show a banner/dialog "This folder has no project file. [Create pagezero.toml from main.asm] [Build this file only]" with a template made by scanning for `*.asm`/`*.bas`. Also make Run work on the active file by implicit project as `File > Open File` does.
**New count:** open folder + Run (C1) + banner button (C2) = 2 extra clicks. **Effort:** M.
**Evidence:** commands.go:237-245; workspace.go:40-75; en.toml:14.

---

## 8. Open a single source file

**Current path:** File > Open File... (C2) or Ctrl/Cmd+O (K1) -> native file dialog (D1) -> opens in a tab; a `.bas/.asm/.c/.p8` file with no project is built as a one-file project writing `build/<name>.prg` (manual section 4). Drag-and-drop works too (manual section 9).
**Count:** K1 + native dialog (~3) = 4 actions. D1.
**Friction:** the status bar after start shows the CLI line (see key findings). The file's folder does not become the explorer root (explorer root = `workspaceRoot` of implicit project, which is the file's folder; fine).
**Proposal:** none beyond the start card; ensure the first Run of a one-file project tells where the output went ("build/hello.prg"). **Effort:** S.
**Evidence:** shell.go:604-635 (`workspaceRoot`), manual section 4.

---

## 9. Open .prg as Project

**Current path** (`prgproject.go:51-66`, manual 16.4): File > Open .prg as Project... (C2) -> native file dialog (D1) -> native folder dialog (D2) -> in-window modal 1 "Pick assembler": Built-in / ACME / 64tass (D3, C1) -> modal 2 "Pick machine": Auto / C64 / VIC-20 / Plus/4 / C128 / X16 (D4, C1) -> modal 3 "Trace in VICE": Off / 10 s / 30 s (D5, C1; only shown when VICE is set up, `prgproject.go:86-90`) -> background import, project opens.

**Count:** C2 + 3 button choices + 2 native dialogs (about 6 actions) = ~11 actions, D5.

**Friction:** five sequential dialogs, three of them one-choice button modals with no default highlighted for the common case; the user cannot go back; "Auto" machine is listed after the asm choice, which does not need to come first; the trace question is the most valuable and the least explained (what does 10 s do?). No summary of choices before the work starts.
**Proposal:** one options dialog after the two native pickers (or even before: file + folder fields on the same dialog), with defaults: Built-in assembler, Auto machine, Trace 10 s (when VICE exists), and a single "Import" button. Remember last choices.
**New count:** C2 + native file + native folder + Import = ~8 actions, D3 (file, folder, options). Effort M.
**Evidence:** prgproject.go:51-104; manual 16.4.

---

## 10. Import a C64 Studio / CBM prg Studio project

**Current path** (`import_foreign.go:13-19`): File > Import from C64 Studio / CBM prg Studio... (C2) -> native file dialog for the `.s64/.c64/.cbmprj` (D1) -> native folder dialog for the destination (D2) -> status "Importing..." -> project opens; `IMPORT.md` in it lists what happened; status line shows "Imported X, N warnings" only briefly.

**Count:** C2 + 2 native dialogs (~6 actions) = ~8 actions.

**Friction:**
- The label is long (30 chars) and sits in the File menu between Export/Import Project Package and Check Project Portability, a block of five similar sounding items (`menu.go:333`: Export Project Package, Import Project Package, Import from C64 Studio..., Check Project Portability, Apply Portability Fixes) with no grouping labels.
- Result is a status-bar line; warnings are only in `IMPORT.md` which does not open automatically; user has to find it in the explorer.
- Destination dialog: no suggestion (like "next to the original"); the importer refuses a destination inside the source (`ErrTargetInSrc`, message exists) only after the user chose it.
**Proposal:** group into File > Import > (Project package, C64 Studio / CBM prg Studio) submenu; open `IMPORT.md` in a tab and show a toast "Imported with 3 warnings [Open report]"; default destination = sibling folder of the source named `<name>-pagezero`.
**New count:** C3 (submenu) + one native file dialog + Enter on the suggested folder = ~6 actions; no extra dialog. Effort S-M.
**Evidence:** import_foreign.go:13-37; menu.go:333; shots/menu_file.png; manual 8.12.

---

## 11. Close the project / switch to another

**Current path:** File > Close Folder (C2), or right-click the root row in the explorer (C1) > Close Folder (C2) (`explorer.go:590-592`). Unsaved question if needed (`shell.go:711+`). IDE returns to first-start state; `sess.Last` is cleared so the next start does not reopen it (`shell.go:727`). Switch: File > Open Recent > pick (C3), or Open Folder.

**Count:** C2, D0-1.

**Friction:** "Close Folder" cannot be undone but is silent and also erases the auto-reopen; it leaves the user in the bare first-start screen (task start-card proposal applies). Closing the folder when the user only wants to switch is unnecessary since Open Recent replaces it directly (`openFolderThen`). Disabled "Close Folder" item in File menu gives no reason (greyed; shots/menu_file.png).
**Proposal:** none needed beyond the start card listing recent projects (task 1) so that after Close Folder the user sees "Recent: A, B, C" buttons. Effort S (shared with start card).
**Evidence:** shell.go:711-733; explorer.go:590-592; shots/menu_file.png.

---

## 12. Change a simple setting (PAL/NTSC, warp at start, help on run errors)

**Current path:** File > Settings... [Mac: PageZero menu, Cmd+,] (C2/K1). Dialog (`settings_dialog.go:59`): 29 rows in a 12-row window: language, theme, motion, VICE video, VICE warp, fast guest boot, help on run errors, then 22 tool rows. Click the "VICE video" row (C1) - the value toggles on click (`settings_dialog.go:~365`). Close (C1) or Esc.
**Count:** C3 (menu, item, row) + Close = 4, D1. For a value that is in the tool rows (below row 12), arrow keys only: no mouse wheel (no Scroll handling in `settings_dialog.go`, only Esc/Up/Down keys).

**Friction:**
- Click on a row mutates it immediately, but selecting a row to read it does the same, so there is no safe way to just look (`settings_dialog.go:~345-349`: selecting a non-tool row calls `settingsToggle`).
- Value rows look like a list, not like toggles: no checkbox, no segmented control, no hint that a click changes the value; theme and language cycle through 7 and 2 values with one click each.
- Settings that matter day to day ([emulator] reuse, remember_window, confirm_on_exit, sound, [editor] word_wrap, vim, inlay hints, format options, ide_keys, trust folders) are not in the dialog at all, only in `settings.toml`; the dialog exposes about a quarter of them. Users must find the file (Help > Keyboard Shortcuts File opens `keymap.toml` only; there is no "Open settings.toml" item - unverified: `shell.go:195` opens the keymap file; settings path appears only inside status messages).
- Save button only saves the tool path field, but sits next to Close for every row, which is confusing when a toggle row is selected (it does nothing).
**Proposal:** rebuild as a categorised dialog (General, Editor, Emulator, Tools) with real toggles/dropdowns, search box, wheel scrolling, "Open settings.toml" link; tool rows move to the Tools window (task 13). Keep Esc to close.
**New count:** Cmd+, (K1) + toggle (C1) + Esc = 3. Effort L.
**Evidence:** settings_dialog.go:19-125,285-426; manual 6.1; shots n/a (no dialog screenshot in the given set; unverified visually).

---

## 13. Point PageZero at VICE (or any tool) by hand

**Current path A (Tools window):** Tools > Tools and Emulators... (C2) [or status bar/toast "Install or Locate..."], VICE row is first and selected (C0), Locate... (C1) -> native file dialog (D1) -> path written to `settings.toml` (`xt_saved`, `en.toml:3489`). Check Again verifies.
**Current path B (Settings):** File > Settings (C2), select row "VICE (C64)" (C1), type the full path in the field (T), Enter/Save (K1), or Detect (C1), which searches PATH and standard folders only (`settings.Detect`, `settings/dialog.go:51-60`). No Browse. No check that the path works (Tools window does that, Settings does not). After Save, note "Saved." Value column shows "(from PATH)" for an unset tool whether or not anything is found (`settings_dialog.go:262`).
**Count:** A = C3 + native dialog (~3) = ~6, D2. B = C4 + typing a long path, D1.

**Friction:**
- Two UIs for the same job with different abilities; Settings is a trap (no Browse, no validation, "(from PATH)" even when nothing is there).
- Run already auto-detects x64sc in PATH and standard folders (manual section 5), so "Detect" in Settings is nearly redundant, yet it is the most visible button.
- The status line and docs mention `vice.c64`, `x16`, `vice.vic20` keys; the Settings labels say "VICE (VIC-20)" and "x16emu (Commander X16)": naming differs from Tools ("VICE xvic (VIC-20)"). Terminology is inconsistent between three places (key, Settings label, Tools label).
**Proposal:** In Settings, replace the 22 tool rows with one row "External tools: N of M found" + button "Tools and Emulators..." (opens the Tools window); keep path override in the Tools window (add an editable path field + Locate). One terminology (Tools window labels).
**New count:** Tools > Locate = C3 + native dialog; unchanged for A but B disappears. Effort M.
**Evidence:** settings_dialog.go:128-160,262; settings/dialog.go:25-60; xtools.go:1-80; shots-a tools.png; manual 5, 6.1, 7.9.

---

## 14. Install or locate a missing assembler/compiler when a build fails

**Current path:** Build (C1) -> notification "Build could not run" with "Install or Locate..." (C2) (`xtools_missing.go` maps the failure to a tool id: acme, tass64, kickass, cc65, java, ...). Tools window on that tool; Install / Download / Command / Locate as in task 2 (C3-4); Check Again (C5). Close and rebuild (K1-2).
**Count:** about C6, D2. Kick Assembler and llvm-mos have no install method (Locate only; user must download by hand first).
**Friction:** same as task 2 (no replay); the Tools list is 12 rows high with 50+ entries (shots-a tools.png), selected row not necessarily scrolled into view (unverified); no search/filter box in the Tools window; no "required by this project" section; Java tools show a "Needs: Java" note only inside details.
**Proposal:** "Required for this project" group on top (from targets), a filter box, replay of the last job after install. **Effort:** M.
**Evidence:** xtools_missing.go:1-60; xtools.go:1-80; manual 7.9.

---

## 15. Explorer: create, rename, delete files and folders

**Current path:**
- New file: right-click a folder or the root (C1) > New File... (C2) -> in-window prompt (D1), type name (T), Enter (K1) -> file created and opened (`expNew`, `explorer.go:481-516`). From the keyboard: no shortcut found in `expKey` (keys handled: arrows, Enter/Space, Home/End, PageUp/Down, F2 rename, Delete, Esc; `explorer.go:414-470`).
- Rename: F2 on the row (K1) or context menu (C2); prompt prefilled with the name; Enter.
- Delete: Delete key (K1) or context menu (C2); modal "Move <name> to the trash?" with default button "Move to Trash" (`explorer.go:541`); Enter (K1). If no trash: second modal for permanent delete.
- Move: drag a row onto a folder (supported, `expDropMany`).
**Count:** New file C2 + T + K1, D1. Delete K2, D1.

**Friction:**
- No New File / New Folder icons in the explorer header (shots/1-explorer-tabs-menu.png shows only the word EXPLORER); no collapse-all; no filter/search in the tree; no duplicate / copy-paste of files (menu has no Duplicate; only Rename/Delete/Reveal/Copy Path/Refresh, `explorer.go:586-602`).
- File > New File (Cmd/Ctrl+N) creates an Untitled buffer not tied to the project, easily confused with the explorer's New File.
- The trash confirmation is an extra step for a reversible action. (Permanent delete deserves it.)
- New File prompt is a generic text prompt: no hint of the target folder; no "src/foo.asm" path creation (unverified whether `ide.CreateFile` accepts subpaths).
**Proposal:** header icons (New File, New Folder, Collapse All, Refresh); Delete to trash without a confirmation (toast with Undo for 8 s); Duplicate and Copy/Paste in the context menu; prompt shows "in src/".
**New count:** New file: click icon (C1) + T + K1; delete: K1, no dialog. **Effort:** M.
**Evidence:** explorer.go:414-470,481-602,685-690; shots/1-explorer-tabs-menu.png.

---

## 16. Tabs: switch, close, find an open file, many tabs

**Current path:** click tab; Ctrl+Tab / Ctrl+Shift+Tab (the manual lists these; many editors use MRU order - unverified here); middle-click or x to close; Mod+W close tab; right-click tab: only Close, Close Others, Split Right, Split Down (`tabs.go:974-995`). Overflow: strip scrolls with arrows `<` `>` at its ends (shots/tabstrip-scrolled.png); tabs shrink to equal width with ellipsis ("file_..." x6 in that shot, so tabs with the same prefix are indistinguishable until hovered).
**Count:** switch 1 click or 1 key; open file by name Mod+P (K1 + T + Enter).
**Friction:**
- Tab context menu lacks Close to the Right, Close Saved, Copy Path, Reveal in Explorer, Reopen Closed Tab; no "Reopen closed tab" at all (Ctrl+Shift+T is used for 6502 tests, `manual 19`).
- Truncated tab titles lose the distinguishing suffix (should truncate the middle or show the folder for duplicates; shots/tabstrip-scrolled.png).
- No tab list dropdown for 20 files.
**Proposal:** add the missing context items and a "Recent files" list at Mod+Tab/Mod+E; middle-truncate names; tooltip with full path (unverified whether tooltips exist). **Effort:** S-M.
**Evidence:** tabs.go:974-995; shots/tabstrip-scrolled.png, shots/tabs-narrow.png; manual 9, 19.

---

## 17. Find and replace in the current file

**Current path:** Mod+F (K1) opens the find bar, prefilled with selection/word at caret; type pattern (T); Enter/F3 next. Replace: Mod+H [Cmd+Alt+F] (K1) adds the replace row; type (T); Enter replaces one; "Replace All" (C1) one undo step. Options Aa / W / .* / In selection / Keep case are small toggle buttons (`en.toml:2099-2102`: "Aa", "W", ".*"). Esc closes.
**Count:** find: K1 + T + Enter; replace all: K2 + T2 + C1.
**Friction:**
- Option letters (`W`, `.*`, `Aa`) have tooltips (assumed per manual 6.2) but the match count text "3 of 17" is the only feedback; "Search wrapped" appears in the bar.
- The Mac replace key is Cmd+Alt+F (non-standard; Cmd+Option+F is the macOS convention, so OK).
- Options are not remembered between runs; no history (Up arrow in the find field recalling older patterns: unverified, no history code found).
- Find bar lives below the editors, not at the caret's top-right, which is far from where the user looks in a tall editor (shot n/a; layout per manual).
**Proposal:** remember options and keep a 20-entry history in session; keep as is otherwise. Effort S.
**Evidence:** manual 9 ("Find and replace in the editor"); en.toml:2094-2112; find.go.

---

## 18. Find where a label/constant is used

**Current path:** caret on the word (C1), Shift+F12 [Cmd+Alt+E] (K1) -> job runs in the background -> a list appears in the same overlay as the command palette (`openRefs`, `palette.go:71`), rows "text ... file:line"; type to filter; Up/Down; Enter jumps (K2-3). Description: stops at 2000 uses, comments and strings skipped (manual 9).
**Count:** C1 + K1 + K2 = 4 actions, D0 (overlay), 1 file switch.

**Friction:**
- The list closes after choosing one; to visit the next use the user presses Shift+F12 again and recomputes. No persistent results panel, no next/previous reference (F8 is problems only).
- Disabled/unknown cases give a status-bar line only ("no uses", "indexing") and no progress ("Reading the project files..." appears in status for a first query).
- Not available for BASIC line numbers through this command (`projectReferences` returns false for BASIC, `langprov.go:366-368`; BASIC uses the language provider or Go to BASIC Line; unverified full behaviour).
**Proposal:** show references in a bottom "References" panel (reuse the Find in Files results list) that stays; add F4-like Next/Previous reference. **Effort:** M.
**Evidence:** langprov.go:318-400; palette.go:71-82; manual 9 (Navigation).

---

## 19. Go to definition / symbol / file / line / address

**Current path:** F12 [Cmd+Alt+B or F12] on a word (K1) jumps, or opens a list when ambiguous (`langGoto`, `langprov.go:~300`). Go to Symbol in Project Mod+T (K1 + T + Enter), `@` to limit to the file (`en.toml:500`). Go to File Mod+P with `name:40` for a line. Go to Line Ctrl+G [Cmd+L]. Go to Address Ctrl+Shift+Y [Cmd+Alt+G]; Go to BASIC Line Ctrl+Shift+J.
**Count:** 1-3 keys each. Good.
**Friction:**
- Four separate quick-pick entries (commands Mod+Shift+P, files Mod+P, symbols Mod+T, line Ctrl+G) where VS Code lets a prefix switch mode (`>` `@` `:` `#`) inside one box. Here `@`and `:` work only inside symbols/files boxes (`palette.go:~170`, `splitLine`) and there is no `>` or `?` switching, so after typing in the wrong box the user must close it and open another.
- Go to Address uses Ctrl+Shift+Y in the default keymap, Ctrl+G is Go to Line, and on a Mac Cmd+L; both easy to confuse; Ctrl+Shift+G is the Git panel in the VS Code keymap (manual 9).
- Empty Go to Symbol query lists the symbols of the shown file; no recents.
**Proposal:** unify as one palette with prefixes (`>` commands, none files, `@` symbols in file, `#` project symbols, `:` line, `$` address) and show the mode hint in the empty box; Mod+Shift+O stays out of conflict. Effort M.
**Evidence:** palette.go:20-60,170-190; en.toml:494-501; manual 9, 19.

---

## 20. Rename a symbol across the project

**Current path (workaround, no command exists):**
1. Caret on the word (C1) - optional.
2. Mod+Shift+F (K1): the find bar opens in files mode prefilled with the word.
3. Toggle `W` (whole word) (C1) because plain search would hit `start2`; toggle `Aa` (C1) if case matters.
4. Enter (K1) to search; wait for the list.
5. Mod+H (K1) adds the replace row; type the new name (T).
6. Enter again to re-run the search (K1) - otherwise "Replace All..." answers "The pattern or the replacement changed: search again first." (`findfiles.go:319-323`, `en.toml:findfiles_stale`).
7. Replace All... (C1) -> confirm modal (D1) with counts and "N of them are open in the editor" (`en.toml:2111`) -> Enter (K1).
8. Files not open are written to disk and cannot be undone; open files are changed in memory (undo works).
**Count:** C3 + K5 + T2, D1. About 10 actions. Risky: comments and strings matching the word are changed too (the reference search skips them, the replace does not).

**Friction:** the missing command is a significant gap for an IDE that has Go to Definition and Find References (the symbol index already knows definitions, includes and components: `x.Component`). No preview of changed lines, except the "->" preview text in the results list; no scope restriction by language/file besides the glob field.
**Proposal:** add `Edit > Rename Symbol` (F2 on a word, Mod+F2 in JetBrains... choose F2 only if explorer F2 is unaffected since the explorer has its own focus) using the same engine as Find References (`ide.FindWordRefs`): inline prompt at the caret, list of N files/uses in a diff-like confirm, one undo group for open files and a backup note for the others. Until then: make Find in Files auto-rerun when the replacement text changes (removes step 6) and pre-enable `W` when started from a word.
**New count:** F2 (K1) + type new name (T) + Enter (K1) + confirm (K1) = 3 keys + T, D1. **Effort:** L (command), S (auto re-search).
**Evidence:** findfiles.go:315-345; en.toml:2103-2116; langprov.go:354-400; grep: no rename symbol in internal/.

---

## 21. Replace text in all files (non-symbol)

**Current path:** Edit > Replace in Files (C2) or Mod+Shift+F then Mod+H [Cmd+Alt+Shift+F on a Mac]; as in task 20 steps 2-8 minus the whole-word toggle; the file filter field (`Files: *.asm, !build/**`) narrows scope.
**Count:** K2-3 + T2 + K1 (re-search) + C1 + K1 = ~8 actions, D1.
**Friction:** re-search requirement; the filter field's placeholder is a mini-language ("`*.asm, !build/**`") with no help link; no "Replace in this file only" shortcut from the results (per-file or per-match replace buttons are absent; only Replace All...). Confirm text is long and in one paragraph (`en.toml:2111`). Disk-written files "cannot be undone" but no .bak or trash copy is kept.
**Proposal:** per-match and per-file replace buttons (JetBrains/VS Code), automatic re-search with 250 ms debounce, and keep a one-step "Undo last Replace in Files" (store originals in memory until next run, 2 MB limit exists). **Effort:** M.
**Evidence:** findfiles.go:315-345; en.toml:2094-2126; manual 9 (Find in files).

---

## 22. Command palette

**Current path:** Mod+Shift+P (K1), type words, Up/Down, Enter. Every command appears with its shortcut (`palette.go:20-26`); fuzzy subsequence match; at most 60 results; 12 rows visible.
**Friction:**
- Disabled commands are listed (greyed, shots/2-palette.png) among enabled ones and ranked purely by match; pressing Enter on one silently does nothing (`palette.go:197-199`, no message about why). In the screenshot, typing "spl" puts "SID: Play / Pause", "Show Profile So Far" (disabled) next to Split Right, because the subsequence match is loose.
- Empty query shows all commands in definition order, no "recently used" at the top; no category prefix in titles (e.g. "View: Split Right"), so identical-sounding commands cannot be told apart.
- The palette box covers the editor top; toast overlaps nothing; fine.
**Proposal:** recent-first ordering for the empty query (persist the last 10), hide disabled commands unless the query is an exact word, or show a reason in the status line when selected ("needs a running program"); prefix categories.
**New count:** same keys, better first hit. **Effort:** S-M.
**Evidence:** palette.go:20-60,170-215; shots/2-palette.png.

---

## 23. Multi-caret editing

**Current path:** Mod+D adds next occurrence, Mod+Shift+L all occurrences, Alt+Up/Down [Cmd+Alt+Up/Down] add carets, Alt+Enter in the find bar ("All" button) selects all matches, Esc returns to one caret, column selection (mouse + modifier unspecified in the manual). Alt+click for arbitrary carets: unverified.
**Count:** 1-3 keys. Good.
**Friction:** discoverability: items are in the Selection menu (assumed); no on-screen hint that N carets are active beyond the carets themselves (status bar "Ln 3, Col 9" says nothing of "3 carets" in shots/4-multicaret-fold-minimap.png). Esc clears carets but is also "close find bar"/"close notification": overloaded.
**Proposal:** status bar shows "N carets" (click = single caret); document Alt+click. **Effort:** S.
**Evidence:** shots/4-multicaret-fold-minimap.png; manual 9, 19.

---

## 24. Folding

**Current path:** click the triangle in the gutter (C1) or Mod+Shift+[ / ] ; Fold All Mod+K Mod+0 (a 2-chord sequence), Unfold All Mod+K Mod+J. Folded lines show a ` ... ` chip (shots/4-multicaret-fold-minimap.png). Folds are saved in the session per tab (`shell.go` `ts.Folds`).
**Friction:** the chord Mod+K Mod+0 is not discoverable except in the menu (View menu lists Fold All/Unfold All with a two-key glyph, shots/1-explorer-tabs-menu.png, legible). No "fold level N". Assembler folding is by label? (unverified: the screenshot shows folding on a plain text file with indentation; for .asm the fold unit is not stated in the manual).
**Proposal:** none critical; show a fold marker's tooltip with line count; "Fold All Comments". Effort S.
**Evidence:** shots/4-multicaret-fold-minimap.png, shots/1-explorer-tabs-menu.png; manual 9.

---

## 25. Split view (compare or edit two files)

**Current path:** View > Split Right (C2) or Mod+\ (K1); up to 4 groups in a 2x2 grid; Mod+1..4 focus groups; right-click tab > Split Right (C2). The same document may appear in two groups with its own caret. Close Editor Group (menu only, `View > Close Editor Group`, no key). Drag a tab to another group: unverified (no drag code read).
**Count:** K1 or C2; focusing groups K1.
**Friction:**
- Splitting puts the same or active file in the new group; there is no "open file in other group" (Mod+Enter in Go to File).
- Close Editor Group has no shortcut and no close button on a group.
- In the 2x2 shot (shots/3-split-2x2.png) each group has its own tab strip so the same tab names repeat (main.asm in two groups); the active group is shown by a coloured tab underline only, subtle.
- The hint toast covers the bottom right group.
**Proposal:** Mod+Enter in Go to File opens to the side; group close button; clearer active-group border. Effort S.
**Evidence:** shots/3-split-2x2.png, shots/1-explorer-tabs-menu.png; tabs.go:974-995.

---

## 26. Word wrap

**Current path:** View > Word Wrap (C2) or Alt+Z [Cmd+Alt+Z] (K1), per tab, remembered in session; new tabs follow `[editor] word_wrap = "text" | "on" | "off"` in `settings.toml` (default wraps only plain text and Markdown).
**Count:** K1. Good.
**Friction:** the default-per-language policy is invisible (a wrapped README next to a non-wrapped asm file is "by design" but unexplained); the global default exists only in the toml (not in Settings dialog). Mac chord Cmd+Alt+Z is awkward. **Proposal:** Settings entry "Wrap long lines: text only / all / none". Effort S.
**Evidence:** manual 9 (Word wrap); settings_dialog.go row list (no editor options).

---

## 27. Vim mode

**Current path:** Edit > Vim Mode (C2) or palette "Vim Mode" (K1 + T + Enter) or `:set vim`. Persists in `settings.toml`. Status bar shows mode.
**Count:** C2. Good; hidden behind Edit menu only.
**Friction:** Ctrl+letter keys are taken by Vim, and the IDE reroutes to Ctrl+Shift+letter or Alt+letter (manual 19): a big rule table for the user; no first-use notice listing the key changes; `ide_keys` in `vim.toml` is hand-edited with no UI. Turning it on is silent.
**Proposal:** a one-time toast on enabling: "Vim mode: IDE shortcuts moved to Ctrl+Shift+... [Show list]". Effort S.
**Evidence:** manual 9 (Vim mode), manual 19 (last paragraphs); vim.go (not read in depth: unverified).

---

## 28. Help on the word at the caret (F1 / hover)

**Current path:** F1 on a BASIC keyword, mnemonic, directive, or memory address (K1) -> help panel opens under the editor (shows summary, syntax, errors, example; header "Insert example" and "Encyclopedia" buttons). Hover shows a tooltip for opcodes and numbers. Memory cell help via context menu.
**Count:** K1. Good.
**Friction:** F1 on an unknown word gives only a status-bar message (unverified exact text: `help_none`); the panel takes 12 text rows of vertical space, shrinking the editor (`helppanel.go: helpRows = 12`) and is not remembered closed/open between sessions (unverified); Mac laptop users need Fn for F1 (the manual notes this for run/debug but Help has the `Help on the Word at the Caret` menu item `Help > Help on the Word`). **Proposal:** Cmd+/ alternative on Mac; remember panel height. Effort S.
**Evidence:** helppanel.go:1-60; manual 7.8; menu.go:413.

---

## 29. Use an Encyclopedia snippet in my project

**Current path:** Help > Encyclopedia (C2) -> window; type search (T), Up/Down, read; under a code block: Insert at cursor (C1; into the shown editor), Open step as project (C1 + native folder dialog), or Run step (C1; temp folder; needs VICE). Window closes with Esc.
**Count:** C2 + T + C1 = 4-5 actions to insert; D1.
**Friction:** the window is modal (covers the editor), so the user cannot compare the snippet with their code while reading (the manual says Insert at cursor goes to "the editor shown"); window state (search, entry) resets per open (unverified). **Proposal:** dock the encyclopedia as a side panel like the tutorials; keep last entry. Effort M.
**Evidence:** manual 7.8b; cmdtitles.go:398 (commands exist).

---

## 30. Change the colour theme

**Current path:** View > Theme > <name> (C3), or palette Mod+Shift+P + "theme" + Down + Enter (K1 + T + K2), or File > Settings > click the Theme row repeatedly (it cycles; up to 6 clicks) (`settings_dialog.go` kind setTheme). Applies at once, saved in `[ui] theme`.
**Count:** C3, D0. The View menu is 25+ rows; the Theme row sits near the bottom and the menu scrolls (small arrow at the bottom of shots/1-explorer-tabs-menu.png).
**Friction:**
- No live preview while arrowing through themes; no thumbnails.
- The View menu mixes panel toggles, folding, editor options, Language and Theme in one flat 25-row list that scrolls on a 800-px window (shots/1-explorer-tabs-menu.png).
- Theme does not follow the OS appearance (no "System" option; grep of theme.go/ui.go for dark mode/appearance found nothing), so a user on a light macOS gets a dark IDE until they change it.
**Proposal:** add "Follow system (light/dark)" as the first and default theme choice; palette list shows the active one with a check and previews on arrow; split View menu into View / Appearance (Theme, Language, Font, Minimap, Inlay hints). Effort M (system) / S (menu).
**Evidence:** shots/1-explorer-tabs-menu.png; settings_dialog.go:19-27; manual 6.2; cmdtitles.go.

---

## 31. Switch the interface language (English / Polski)

**Current path:** View > Language: Polski (C2). Applies at once, saved in `[ui] language`. Palette alternative. Default follows the system language (manual 20).
**Count:** C2. Good.
**Friction:** the items read "Language: English" / "Language: Polski" with a check mark on the current one, fine, but the item is buried among View items (same as theme); in Polish UI the same labels are in the same place; the Settings dialog cycles the value on click (2 values, ok). Tutorials, help and encyclopedia switch with the UI (good). Unknown: whether an open Tutorial or Encyclopedia entry re-renders after switching (unverified).
**Proposal:** none beyond moving it to an Appearance submenu. Effort S.
**Evidence:** shots/1-explorer-tabs-menu.png (View menu, "Language: English" with check); manual 20; en.toml:347-348.

---

## 32. Control the hints (toast) and find the next step

**Current path:** Hint appears at the bottom right with "Don't show again" and an x (`guide.go`). Help > Show Hints toggles; Help > Show Hidden Hints Again resets. A hint stays until closed.
**Friction:**
- Hints are text only; the "Start here: New Project..." hint, "Build it with Shift+Cmd+B", "Run it with Ctrl+F5" could each carry the action button (Run, Build) as the build-error toast does ("Show Problems").
- A permanent hint covers editor content (shots/3-split-2x2.png, 4-multicaret-fold-minimap.png) and duplicates the tutorial's own text (shots/tutorial-*.png).
- Hint ladder is driven by events (project, code, build, run, debug); there is no "Next step" command in the palette.
**Proposal:** add the action button to each ladder step; suppress while a tutorial runs; auto-dismiss after the action is done (it already stages forward). Effort S.
**Evidence:** guide.go:25-80; en.toml:3048-3058; shots/3-split-2x2.png.

---

## 33. Narrow window / responsive behaviour (supporting task)

**Current path:** shrink the window to 420 px. Menu bar shows File ... Git and then ends without an overflow chevron or "..." (shots-a/pagezero-dark-en-menubar420.png: the bar stops at "Git"; Tools, Music, Help are unreachable by mouse; unverified whether keyboard (Alt) reaches them or `menu_overflow_test.go` covers a different case). Toolbar collapses to icons; status bar drops items; explorer width fixed at about 210 px so the editor gets 210 px at 420 px.
**Friction:** items unreachable; explorer does not auto-collapse. **Proposal:** overflow menu "..." for the bar and auto-hide of the explorer under 600 px. Effort S-M.
**Evidence:** shots-a/pagezero-dark-en-menubar420.png, menubar600.png.

---

## Visual

Each item: observation, screenshot.

- Empty-state first start: the status bar carries a command-line tip ("Start PageZero with a file name: pagezero game.bas") that is wrong for a Dock/Finder launch; the explorer is nearly blank and the editor is an empty Untitled tab. Weak hierarchy, no call to action. shots/menu_file.png.
- Hint toast: no action button, not clickable, overlaps the editor/split groups and duplicates tutorial text. shots/menu_file.png, shots/3-split-2x2.png, shots/tutorial-first-1-en.png, shots/tutorial-en.png.
- Tutorial panel width (360 dp) clips the first line of source in the editor at 1280 px; the panel has large empty space between the step text and the goal checkbox (about 300 px of empty vertical space at the bottom of the panel). shots/tutorial-first-1-en.png.
- New Project dialog: the box overlaps the menu bar (its title bar starts at y=8, covering "Tools, Music, Help"); the template list is clipped mid-row at the bottom ("C128" header cut); the "Create in" path is middle-truncated with no way to read it; Create/Cancel are far from the fields. Template descriptions appear only for the selected row (single line at 13 sp). shots-a/pagezero-dark-en-newproject.png.
- Tools window: all rows say "checking..." for a moment, a flat 12-row list of 50+ entries with no group headers, state text column left-aligned far from names (large gap). Primary button colour is used for Install only; secondary buttons identical. shots-a/pagezero-dark-en-tools.png.
- View menu is 25+ items long and scrolls (down-arrow at the bottom edge); the separator groups are good but there is no section naming; shortcuts column is right aligned, fine. shots/1-explorer-tabs-menu.png.
- Command palette: disabled commands in grey are interleaved with enabled ones; selected row highlight is the only hierarchy; no category or description columns. shots/2-palette.png.
- Tab strip: equal-width tabs with ellipsis lose the unique part of the name ("file_..." x6); in the split view each group repeats the same tab names; active group marked only by an underline colour. shots/tabstrip-scrolled.png, shots/3-split-2x2.png.
- Explorer: header "EXPLORER" has no actions; file icons are letter chips (A, B, T) in blue/green/white boxes; the `.hidden` entry is dim, fine; folder icons in yellow vs chip squares give inconsistent icon styles (folders are glyphs, files letter chips). shots/1-explorer-tabs-menu.png.
- Narrow window: menu bar cut at "Git" with no overflow control. shots-a/pagezero-dark-en-menubar420.png.
- Import picture panel: huge empty area with a single caption and a lone input at the very bottom; Cancel at top right, input at bottom left, so the focus jumps 700 px. shots-a/pagezero-dark-en-import.png.
- Consistent good points worth keeping: toolbar Run/Debug/Build with icons and the machine selector; breakpoint row highlight and debug bar (shots/tabs-narrow.png); theme tokens keep contrast.

---

## Top 10 by impact

1. Start card / real empty state with New Project, Open Folder, Try an example, Tutorial and recent projects; replace the CLI-tip status line; make the hint toast actionable (tasks 1, 3, 32). Effort M. Affects every new user and every Close Folder.
2. Detect missing VICE early (banner on first start/project open), reword the "Set vice.c64 in ..." message, and replay the pending Run after install (tasks 2, 14). Effort M.
3. Merge Settings tool rows into the Tools window and fix the Settings dialog (wheel scroll, no accidental toggle on select, categories, expose editor/emulator options, "Open settings.toml") (tasks 12, 13). Effort L (dialog), M (merge).
4. Add Rename Symbol (F2) built on the existing reference index; until then make Replace in Files auto-search when the replacement changes (tasks 20, 21). Effort L / S.
5. Folder without `pagezero.toml`: offer "Create pagezero.toml" / "Build this file" instead of "Nothing to build..." (task 7). Effort M.
6. Collapse the five-dialog "Open .prg as Project" flow and the two-native-dialog imports into one options dialog with remembered defaults (tasks 9, 10). Effort M.
7. New Project: default parent `~/PageZero Projects`, remember template/parent, "built-in tools only" badges, asm demo as default, Tab navigation, shortcut (tasks 1, 5). Effort S-M.
8. Tutorial start without the folder dialog (default location), suppress the generic hint during tutorials, mark "Your first project" as recommended (task 4). Effort S.
9. Command palette: recent commands first, reasons for disabled commands, category prefixes, and unify prefix modes (`>`, `@`, `:`, `#`) across Go to File/Symbol/Line (tasks 19, 22). Effort M.
10. Theme: "Follow system" default and an Appearance group in View (theme, language, font); explorer header actions (new file/folder/collapse) and trash-delete without confirmation (tasks 15, 30, 31). Effort S-M.
