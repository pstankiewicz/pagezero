# Audit 60a: visual UX of the main window shell

Scope: welcome screen, menus, toolbar, status bar, tabs, explorer, dock layout,
palette, toasts and the dialogs (Settings with the emulator rows, New Project,
Tools and Emulators, Examples, question boxes). Dark and light themes, English
and Polish, 1280x800, 900x630 and 600 wide. Rules cited are from
`docs/ux-principles.md` as `UX x.y`.

Method: headless screenshots from the UI screenshot tests (`PZ_SHOTS`) and three
throwaway probe tests (deleted). Screenshots live in the session scratchpad
(`/private/tmp/claude-501/s/080986328533/scratchpad/{shots60a,p60a,p60b,p60c}`)
and are not committed. File names below are relative to those folders.

Severity: H = first 10 minutes, a user hits it; M = noticed soon; L = polish.

## Summary

- V60A-B: 3 (broken or wrong)
- V60A-P: 12 (confusing or inconsistent)
- V60A-R: 8 (improvements)

## V60A-B: broken or wrong

### V60A-B1 (H) Run chip and tooltip ignore the built-in emulator target
Shots: `shots60a/pagezero-dark-en-selector.png`, `p60a/pagezero-dark-en-1280-setemu.png`.
Settings > Emulator > "Run starts programs in" can be "Built-in emulator", and
then Run (toolbar, Cmd+R) starts the built-in C64 (`emu_panel.go:656`). The
toolbar chip still reads "C64 · VICE" and its menu offers only "Run on: VICE /
Ultimate (network)". `targetNames` (`toolbar.go:243-256`) knows only VICE and
Ultimate; the menu (`toolbar.go:400-408`) has no third entry. The chip lies
about where Run goes, and the target can only be changed by digging into
Settings.
Rule: UX 3.1 (feedback shows state), UX 1.1 (discoverable), UX 5.4 (one term).
Fix: `targetNames` returns "Built-in" when `Emulator.RunBuiltin()` and the
machine is a C64; add "Built-in emulator" as a third checked item under "Run on"
in `targetMenuItems` that writes `settings.SetEmulatorRunTarget`; tooltip says
"C64 in the built-in emulator".

### V60A-B2 (H) Examples dialog shows raw Markdown
Shot: `pagezero-dark-en-1280-examples.png`.
The right pane prints the README source: `# Raster bar`, backticked
`` `$d012` ``, `– ` list dashes, "What it teaches:" as plain text. The same title
is repeated three times (header line, subtitle, `# Raster bar`). `exwin.go:689`
wraps README lines as prose without rendering.
Rule: UX 5.1 (shared kit; the Help panel already renders Markdown), UX 5.4.
Fix: render the README through the same Markdown renderer as the Encyclopedia
and Help, and drop the leading `# ` heading line when it equals the title.

### V60A-B3 (M) Polish: untranslated "Run" in a settings label, and "Uruchom" used as a noun
Shot: `p60a/pagezero-light-pl-900-setemu.png`.
`pl.toml:2428` `settings_reuse = "Run używa działającego VICE"`; the toolbar says
"Uruchom" and the menu "Zbuduj i uruchom". `pl.toml:2371` starts a sentence with
the button name as a noun ("Uruchom wysyła program do ..."), and
`pl.toml:5738` "Uruchamiaj programy w" breaks off in the middle of a sentence
before the value ("... w | VICE").
Rule: UX 2.1, UX 2.3 (verbs are translated), UX 5.4.
Fix: "Uruchomienie używa działającego VICE"; "Program wysyłany przez Uruchom trafia do
już otwartego VICE ..."; "Uruchamiaj programy w:" is acceptable but prefer
"Cel uruchamiania" with values "VICE" / "Wbudowany emulator".

## V60A-P: confusing or inconsistent

### V60A-P1 (H) Settings: 60 rows in a 12-row window, no visible search box
Shots: `pagezero-dark-en-1280-settings.png`, `p60a/pagezero-dark-en-1280-setmore.png`.
`setVisible = 12` (`settings_dialog.go:125`) is fixed, so at 1280x800 the dialog
leaves about 250 px unused while the list scrolls. The search field is drawn
as a grey caption ("Type to search the settings") with no box, so it reads
as help text, and typing is the only way to find out. Categories are not
jump-able. The emulator rows sit in the middle of a 60-row scroll; nothing on
first open shows that they exist.
Rule: UX 5.3 (layouts use the window), UX 6.1, UX 5.1 (shared field).
Fix: size the list to the window (`max(12, availableHeight/rowH)`), draw the
search as the shared field with a search icon, and add category quick-links
(or a left category rail at 1280+).

### V60A-P2 (H) Settings "Emulator" category mixes VICE, built-in emulator, and general run behaviour
Shot: `p60a/pagezero-dark-en-1280-setemu.png`.
One heading holds "VICE video / warp / sound / reuse / remember window / asks
before it quits", "Fast boot of Logo, COMAL, Forth and Pascal" (an
any-emulator trick), "Run starts programs in", and the three ROM files that
only the built-in emulator uses. Rows have inconsistent prefixes ("VICE ...",
"Run ...", none). `settings_dialog.go:166-171`.
Rule: UX 5.4, UX 1.1.
Fix: split into "Run" (run target, reuse running VICE, fast boot), "VICE"
(video, warp, sound, remember window, confirm exit) and "Built-in emulator"
(KERNAL, BASIC, Character ROM). Show the ROM rows' state ("From VICE",
file name, "wrong size") in the value column, which they already do for
the VICE case.

### V60A-P3 (M) Same generic help sentence under every settings row
Shots: all settings shots.
Each row's help ends with "Enter, Space or a double click changes the value;
Left and Right step it." That is 60 percent of the help area on every row,
including rows that open a window or pick a file (Tools link, ROM files, "Test
1541 drive: run").
Rule: UX 5.1, UX 3.5 (help says what this row does).
Fix: show the key sentence once, as a footer hint (or only for the first
three rows), and keep per-row text for what the setting does.

### V60A-P4 (H) Toolbar says "Run", menu says "Build and Run", settings say "Run"
Shots: `p60b/menu-en-05.png`, toolbar in every shot.
Toolbar `tb_run = "Run"` fires `cmd_run = "Build and Run"` (`en.toml:539`,
`4267`); Debug menu has "Start Debugging / Continue" for the toolbar's
"Debug"; Build menu has "Run Tests"; the new Built-in submenu has "Build and
Run in Built-in Emulator". The same action has three names.
Rule: UX 5.4.
Fix: pick "Run" everywhere (menu: "Run" with the tooltip "Builds, then
starts"); keep "Build" separate.

### V60A-P5 (M) Build menu is a dumping ground
Shot: `p60b/menu-en-05.png`.
23 entries: build, run, stop, restart, apply, VICE sound toggle, Compare
Packers, three emulator/hardware submenus, tests (5 items), recording (3),
Machine, two exports. "Toggle VICE Sound" and "Machine" do not belong with
build; "Compare Packers..." is a tool. File menu has the same issue:
"Create vars.toml" and "Allocate Variables" (`shots60a/menu_file.png`), plus
three disabled portability items, make the File menu 28 rows long with 9
disabled when no project is open.
Rule: UX 1.1, UX 5.4.
Fix: move Machine and VICE sound to Run/Emulator submenu; Packers, vars
items and portability under Tools; hide (not grey) project-only items when
no project is open, or group them in a "Project" submenu.

### V60A-P6 (M) Help menu repeats a "Help:" prefix; essential entries missing
Shot: `p60b/menu-en-10.png`.
Items "Help: Tutorials...", "Help: Examples...", "Help: Show Hints" ... come
from palette titles (`en.toml:3542-3548`, `3510`, `5199`). Inside the Help
menu the prefix is noise. "Next Step" and "Keyboard Shortcuts File" have no
verb or object ("file" of what? it opens the keymap TOML); there is no
"Manual", "Keyboard shortcuts" viewer, "Report a problem" or "Check for
updates" entry.
Rule: UX 2.5, UX 5.4.
Fix: menu uses short titles (the palette keeps the prefix), rename to "Edit
Keyboard Shortcuts..." and add "Manual".

### V60A-P7 (M) Polish: "zakładka" is both tab and bookmark in the Go menu
Shot: `p60b/menu-pl-04.png`.
"Następna zakładka w kodzie" (bookmark), "Następna zakładka wg ostatniego
użycia" (tab, Ctrl+Tab), "Następna zakładka" (bookmark again): three
near-identical rows, two meanings.
Rule: UX 2.3, UX 5.4.
Fix: tabs "karta" ("Następna karta", "Następna karta wg ostatniego użycia");
bookmark keeps "zakładka" (or "zakładka kodu").

### V60A-P8 (M) Dialog title style and capitalisation differ
Shots: `pagezero-dark-en-confirm-unsaved-800.png` (bold title),
`...-1280-settings.png`, `...-newproject.png` (regular title), `...-tools.png`.
Question box titles are bold; Settings and New project titles are regular
weight. Titles mix "New project" (dialog) with "New Project..." (menu,
welcome), "Tools and Emulators" (title case) with "Tools and emulators"
(settings row `en.toml:2393`).
Rule: UX 5.1, UX 5.4.
Fix: one dialog-title token (semibold), Title Case for window titles to match
the menu, one spelling of the Tools window name.

### V60A-P9 (M) Welcome lacks keys for two actions and the ⌥⇧⌘D open-folder key is awkward
Shots: `pagezero-dark-en-noproject.png`, `shots60a/menu_file.png`.
"Open Folder..." (the most common first action) is Cmd+Alt+Shift+D, a
three-modifier chord, while "New File" has Cmd+N and "Open File" Cmd+O.
"Try an Example" and "Tutorial" show no key and no hint of the Help menu.
Rule: UX 1.3, UX 6.1.
Fix: keep the chord but add Cmd+Shift+O (free on all presets?) after a keymap
check, or show "Help > Examples" as the hint text. Needs an owner decision
(key map).

### V60A-P10 (M) Editor gutter shows empty address and cycle columns with no headers
Shot: `pagezero-dark-en-1280-main.png`.
`Address and cycles in the gutter` is on by default. On comment-heavy lines
the columns are blank, leaving a 140 px hole between line numbers and code;
the numbers ("2 1", "6 3") have no header, unit or tooltip on first sight.
Rule: UX 8.1 (C64 facts clear), UX 5.3.
Fix: tooltip on hover ("cycles / bytes"), draw only the used columns' width
(collapse when none is visible), or keep it off until the project has built.

### V60A-P11 (L) Find bar: cryptic toggle labels and "Keep case"
Shot: `pagezero-dark-en-1280-find.png`.
"Aa", "W", ".*", "In selection" and "Keep case" are bare text buttons with
no checked-state fill that survives the dark theme at a glance, and "Keep
case" (preserve case on replace) means nothing without a tooltip. The row
mixes text buttons with icon-only close.
Rule: UX 5.5, UX 5.1 (Lucide icons for toggles).
Fix: tooltips naming each toggle with its key; rename "Keep case" to
"Preserve case"; show on/off with the shared toggle state.

### V60A-P12 (L) Emulator panel: no title, duplicated status, ambiguous icon-only row
Shot: `p60b/emu-en.png`.
The built-in emulator panel has no header ("Built-in emulator" is missing, so
it looks like part of the editor), repeats "Starting the built-in C64..." twice
(status in the bar and inside the screen), cuts the editor mid-line (line 12),
and uses six icon-only buttons (run, reset, warp gauge, drive, folder) next to
a text button "Joystick: off". The "drive" and "folder" icons are
ambiguous (mount disk image / mount project).
Rule: UX 5.5, UX 3.5, UX 5.1.
Fix: panel header with title and close like other dock tabs; tooltips with
key on every icon; show the status once.

## V60A-R: improvements

### V60A-R1 (M) New Project list: no icons, unexplained badges, recommended item not first
Shots: `pagezero-dark-en-1280-newproject.png`, `-small.png`.
Only some rows carry "built-in" (meaning: needs no extra tool) and others
nothing (meaning: needs cc65, oscar64 ... installed). The recommended row
is third in the list, the list has no filter field and 40+ rows, group
headers use shouting case (`PLUS/4`, `COMMANDER X16`) while `C64`, `VIC-20`
do not look different.
Rule: UX 3.5, UX 4.3, UX 5.1.
Fix: show "Needs cc65 (not installed)" in the right column for tool-bound
templates with an "Install..." action; filter box at the top; pin the
recommended item first; consistent header case.

### V60A-R2 (M) Tools dialog: empty space and no summary
Shots: `pagezero-dark-en-1280-tools.png`, `p60a-` PL variant.
The state column stays empty until the checks finish (by design), the detail
pane leaves 60 px blank at the bottom, and there is no "n of m tools ready"
summary or "Install all missing for this project" button. Primary button
shows the package-manager action for the selected row only.
Rule: UX 3.5, UX 4.3.
Fix: a summary line under the filter; a "Required by this project" action
row.

### V60A-R3 (L) Toasts: raw tool text in Polish, odd secondary line
Shot: `pagezero-dark-pl-1280-toasts.png`.
"Instalacja nie powiodła się: checksum mismatch" mixes languages (tool text
is quoted by design, UX 2.6, but it should be in quotes and capped). The
second toast has a bare "320 x 200" sub-line with no meaning.
Fix: quote the tool detail; sub-line "Image size 320 x 200".

### V60A-R4 (L) Tabs: no file-type icons although the explorer has them; close button only on the active tab
Shot: `pagezero-dark-en-1280-dock-0.png`.
Explorer uses folder and "T" icons; tabs show only text and a dirty dot
"ship.spr •". `pagezero.toml` and `readme.md` share one generic "T" icon.
Fix: reuse the explorer icon at 12 px in tabs; distinct icon for TOML and
Markdown; close x on hover for inactive tabs (check it exists).

### V60A-R5 (L) Debug toolbar: two near-identical circular-arrow icons
Shot: `pagezero-dark-en-1280-dock-0.png`.
"Restart" and "Apply Changes" both use rotate arrows, and the Explorer
refresh button uses a third variant. The memmap toggle at far right is an
unlabelled filled blue square.
Rule: UX 5.5.
Fix: Apply Changes = "zap" or "upload" Lucide icon; tooltip on the memmap
toggle.

### V60A-R6 (L) View menu: language as two checkable items
Shot: `p60b/menu-en-03.png`.
"Language: English / Language: Polski" are two rows; the same choice is in
Settings. With more languages the menu grows. Also "Focus Notifications" and
"Dismiss Notifications" and "Focus Editor Group" are accessibility commands
that crowd the main View menu.
Fix: "Language" submenu; move focus commands to a "Focus" submenu.

### V60A-R7 (L) Debug menu greyed out wholesale with no visible reason
Shot: `p60b/menu-en-06.png`.
Eleven of the entries (Step, More Stepping, Reverse, Stop On, Snapshots,
Options, Panels...) are grey when idle. The reason exists in tooltips
(UX 1.5) but a user cannot see that "Debug > Panels" is unreachable until
debugging starts. Panels submenu should stay enabled (it only opens panels).
Fix: keep "Panels" and "Options" enabled; show the reason as a second line
on hover for disabled rows.

### V60A-R8 (L) Light theme: folder icon contrast
Shot: `p60a/pagezero-light-pl-900-main.png`.
Folder icons are dark brown on light grey, fine, but dimmed hidden folders
(`.pagezero`, `build`) in the dark theme sit close to the background
(`pagezero-dark-en-selector.png`).
Rule: UX 5.2.
Fix: check the dimmed-folder pair with the contrast test (4.5:1 for
icons is 3:1 minimum).

## Checked and fine

Welcome screen layout and focus ring, recent list, unsaved-changes box
(default Save, Escape cancels), command palette footer, narrow-window menu
overflow "..." at 600 wide, PL text lengths in menus and dialogs at 900 wide
(no clipping seen), light and dark dialog contrast, no missing PL keys
(en.toml and pl.toml have the same keys).

## Not verified here

Tooltips were checked for the Debug toolbar button only (`tip-debug`); other
icon-only buttons were not hovered. The built-in emulator screen was not
seen running (no ROMs in the test run).
